# Kernel trace of one scan benchmark run (CV-SCAN-4, known problem G3).
# pprof shows only Go user time. This trace also shows kernel, NTFS, filter-driver and Defender
# (MsMpEng.exe) time, so the gap between a bare WalkDir and clDetectItems can be attributed.
#
# Usage: scripts/bench_trace.ps1 [-Bench 'BenchmarkScan_'] [-Binary path\to\x.test.exe]
#                                 [-BenchTime 1x] [-Etl path\to\out.etl] [-Minifilter]
#   -Bench      regex for -test.bench (default 'BenchmarkScan_'). Pick one benchmark for a clean trace.
#   -Binary     test binary to run. Default: build one with `go test -c` from the repo root.
#   -BenchTime  value for -test.benchtime (default 1x).
#   -Etl        trace file (default %TEMP%\cleanvibe-bench-<time>.etl).
#   -Minifilter also record the Minifilter profile (Mini-Filter Delays table). It adds overhead.
# The fixture root comes from env var CLEANVIBE_BENCH_ROOT if set (see bench_cold.ps1), else the
# benchmark default. Needs admin (wpr). Exit codes: 0 pass, 1 fail, 2 not elevated.
param([string]$Bench = 'BenchmarkScan_', [string]$Binary, [string]$BenchTime = '1x', [string]$Etl,
    [switch]$Minifilter)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { Write-Host 'bench_trace: needs admin (wpr). Run it in an elevated terminal.'; exit 2 }

if (-not $Etl) { $Etl = Join-Path ([IO.Path]::GetTempPath()) ("cleanvibe-bench-{0:yyyyMMdd-HHmmss}.etl" -f (Get-Date)) }
$Etl = [IO.Path]::GetFullPath($Etl)

$code = 1
$tracing = $false
try {
    if (-not $Binary) {
        $Binary = Join-Path ([IO.Path]::GetTempPath()) 'cleanvibe-bench.test.exe'
        Write-Host "bench_trace: building $Binary"
        go test -c -o $Binary .
        if ($LASTEXITCODE) { throw 'go test -c failed' }
    }
    $Binary = (Resolve-Path $Binary).Path

    # A trace left running by a killed run blocks -start. Cancel it; an error here means none ran.
    try { wpr -cancel 2>&1 | Out-Null } catch { }
    $start = @('-start', 'GeneralProfile', '-start', 'FileIO')
    if ($Minifilter) { $start += @('-start', 'Minifilter') }
    # -filemode writes to disk, so a long run does not wrap the memory buffer and lose events.
    wpr @start -filemode
    if ($LASTEXITCODE) { throw "wpr -start failed (exit $LASTEXITCODE)" }
    $tracing = $true

    Write-Host "bench_trace: running $Bench (benchtime $BenchTime), binary $([IO.Path]::GetFileName($Binary))"
    & $Binary '-test.run' '^$' '-test.bench' $Bench '-test.benchtime' $BenchTime '-test.count' '1' '-test.benchmem'
    $benchCode = $LASTEXITCODE

    Write-Host "bench_trace: stopping trace, writing $Etl"
    wpr -stop $Etl
    if ($LASTEXITCODE) { throw "wpr -stop failed (exit $LASTEXITCODE)" }
    $tracing = $false
    if ($benchCode) { throw "benchmark failed (exit $benchCode). The trace is still written." }
    $code = 0
} catch {
    Write-Host "bench_trace: $_"
    $code = 1
} finally {
    if ($tracing) { try { wpr -cancel 2>&1 | Out-Null } catch { } }
}

if (Test-Path $Etl) {
    $exe = [IO.Path]::GetFileName($Binary)
    @"

How to read the trace
---------------------
Open it in Windows Performance Analyzer (Microsoft Store "Windows Performance Analyzer", or the
Windows ADK "Windows Performance Toolkit"):
    wpa "$Etl"
Load symbols first: Trace > Configure Symbol Paths (srv*C:\symbols*https://msdl.microsoft.com/download/symbols),
then Trace > Load Symbols. Without them kernel stacks show only module names, which is often enough.

1. Defender time (MsMpEng.exe)
   Computation > CPU Usage (Sampled), preset "Utilization by Process".
   Find MsMpEng.exe and compare its weight with $exe.
   Computation > CPU Usage (Precise), "Timeline by Process, Thread": shows when MsMpEng runs
   in step with the scan, and the Ready/Wait time of $exe threads.

2. NTFS and filter-driver time inside the scan
   Computation > CPU Usage (Sampled), preset "Utilization by Process, Stack".
   Expand $exe, then the Stack column. Look for ntfs.sys (or refs.sys on a Dev Drive),
   fltmgr.sys, and WdFilter.sys (the Defender minifilter). Add the "Module" column to group by driver.

3. File I/O per file and per process
   Storage > File I/O, preset "Count by Type" or "Duration by Process, Thread".
   Filter Process = $exe. Create and QueryInformation rows are the directory walk.
   Duration shows the time each operation took, filter drivers included.

4. Minifilter delays (only with -Minifilter)
   Storage > Mini-Filter Delays: time per minifilter driver. WdFilter.sys there is the
   Defender cost on each file open that the scan pays in-line (sync mode on NTFS).

Compare a run on the bench_cold.ps1 NTFS volume with one on the -DevDrive volume:
on a Dev Drive the WdFilter.sys share should drop (Defender scans asynchronously).
"@ | Write-Host
}
exit $code
