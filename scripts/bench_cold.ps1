# Cold-cache scan benchmark (CV-SCAN-4, known problem G3).
# Puts the benchmark fixture on its own fixed-size VHDX. Each round attaches the VHDX, runs the
# benchmark once (-benchtime 1x), and detaches it. A detach drops the file cache of that volume,
# so every round reads the disk cold. The VHDX stays in %TEMP% for the next call (-Fresh rebuilds it).
#
# Usage: scripts/bench_cold.ps1 [-Rounds 5] [-Bench 'BenchmarkScan_'] [-Binary path\to\x.test.exe]
#                                [-SizeMB 8192] [-DevDrive] [-Fresh]
#   -Rounds   number of cold rounds (default 5).
#   -Bench    regex for -test.bench (default 'BenchmarkScan_').
#   -Binary   test binary to run. Default: build one with `go test -c` from the repo root.
#   -SizeMB   VHDX size. Dev Drive needs at least 50 GB, so -DevDrive raises it to 51200.
#   -DevDrive format the volume as a Dev Drive (ReFS, Format-Volume -DevDrive). Defender then scans
#             it in performance mode (async). Without it: NTFS, Defender real-time scan (sync).
#   -Fresh    delete the VHDX and build the volume and the fixture again.
#
# The benchmark reads the fixture root from env var CLEANVIBE_BENCH_ROOT (here: <drive>\cleanvibe-bench-v1).
# It must build the fixture there if it is missing, and reuse it if it is there.
# Round 0 is a warm-up that builds the fixture. Its numbers are not cold and are not printed.
# Needs admin (VHDX attach and format). Exit codes: 0 pass, 1 fail, 2 not elevated.
param([int]$Rounds = 5, [string]$Bench = 'BenchmarkScan_', [string]$Binary, [int]$SizeMB = 8192,
    [switch]$DevDrive, [switch]$Fresh)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { Write-Host 'bench_cold: needs admin (VHDX attach, format). Run it in an elevated terminal.'; exit 2 }

if ($DevDrive -and $SizeMB -lt 51200) { $SizeMB = 51200 }
$kind = if ($DevDrive) { 'devdrive' } else { 'ntfs' }
$vhdx = Join-Path ([IO.Path]::GetTempPath()) "cleanvibe-benchcold-$kind.vhdx"
$label = 'CVBENCH'

function Invoke-DiskPart($lines) { # copied from twovol.ps1
    $f = New-TemporaryFile
    try {
        Set-Content -Path $f -Value $lines -Encoding ascii
        $out = diskpart /s $f 2>&1 | Out-String
        if ($LASTEXITCODE) { throw "diskpart failed:`n$out" }
        $out
    } finally { Remove-Item $f -Force -ErrorAction SilentlyContinue }
}

# Attach the VHDX and return its drive ("X:"). Gives the data partition a letter if it has none.
function Mount-Bench {
    $disk = Mount-DiskImage -ImagePath $vhdx -StorageType VHDX -PassThru | Get-Disk
    $part = $disk | Get-Partition | Where-Object { $_.Type -eq 'Basic' -or $_.Type -eq 'IFS' } | Select-Object -First 1
    if (-not $part.DriveLetter -or $part.DriveLetter -eq [char]0) {
        $part | Add-PartitionAccessPath -AssignDriveLetter
        $part = $part | Get-Partition
    }
    "$($part.DriveLetter):"
}

function Dismount-Bench { Dismount-DiskImage -ImagePath $vhdx -StorageType VHDX | Out-Null }

function Get-DefenderMode($drive) {
    $mode = if ($DevDrive) { 'Dev Drive (ReFS): Defender performance mode (async scan)' } else { 'NTFS: Defender real-time scan (sync)' }
    $ErrorActionPreference = 'Continue'
    if ($DevDrive) {
        $q = (fsutil devdrv query $drive 2>&1 | Out-String).Trim() -replace '\s+', ' '
        $mode += " | fsutil devdrv query: $q"
    }
    try { $mode += " | PerformanceModeStatus=$((Get-MpComputerStatus).PerformanceModeStatus)" } catch { }
    try { $mode += " | RealTimeProtectionEnabled=$((Get-MpComputerStatus).RealTimeProtectionEnabled)" } catch { }
    $mode
}

function Invoke-Bench($drive) {
    $ErrorActionPreference = 'Continue' # PS 5.1: a native stderr line under 2>&1 must not throw
    $env:CLEANVIBE_BENCH_ROOT = "$drive\cleanvibe-bench-v1"
    $out = & $Binary '-test.run' '^$' '-test.bench' $Bench '-test.benchtime' '1x' '-test.count' '1' '-test.benchmem' 2>&1 | Out-String
    if ($LASTEXITCODE) { throw "benchmark failed (exit $LASTEXITCODE):`n$out" }
    $lines = @($out -split "`r?`n" | Where-Object { $_ -match '^Benchmark' })
    if (-not $lines) { throw "no benchmark matched '$Bench':`n$out" }
    $lines
}

$code = 1
$mounted = $false
try {
    if (-not $Binary) {
        $Binary = Join-Path ([IO.Path]::GetTempPath()) 'cleanvibe-bench.test.exe'
        Write-Host "bench_cold: building $Binary"
        go test -c -o $Binary .
        if ($LASTEXITCODE) { throw 'go test -c failed' }
    }
    $Binary = (Resolve-Path $Binary).Path

    if ($Fresh -and (Test-Path $vhdx)) {
        try { Dismount-Bench } catch { }
        Remove-Item $vhdx -Force
    }
    if (-not (Test-Path $vhdx)) {
        Write-Host "bench_cold: creating $vhdx ($SizeMB MB, fixed, $kind). A fixed VHDX takes time to create."
        Invoke-DiskPart @("create vdisk file=`"$vhdx`" maximum=$SizeMB type=fixed") | Out-Null
        $disk = Mount-DiskImage -ImagePath $vhdx -StorageType VHDX -PassThru | Get-Disk
        $mounted = $true
        $disk | Initialize-Disk -PartitionStyle GPT
        $part = $disk | New-Partition -UseMaximumSize -AssignDriveLetter
        if ($DevDrive) {
            $part | Format-Volume -DevDrive -NewFileSystemLabel $label -Confirm:$false | Out-Null
        } else {
            $part | Format-Volume -FileSystem NTFS -NewFileSystemLabel $label -Confirm:$false | Out-Null
        }
        Dismount-Bench
        $mounted = $false
    }

    # Round 0: build (or check) the fixture. Its time is warm and not counted.
    $drive = Mount-Bench; $mounted = $true
    $mode = Get-DefenderMode $drive
    Write-Host "bench_cold: volume $drive, fixture root $drive\cleanvibe-bench-v1"
    Write-Host "bench_cold: mode: $mode"
    Write-Host 'bench_cold: round 0 (warm-up, builds the fixture if missing)'
    Invoke-Bench $drive | Out-Null
    Dismount-Bench; $mounted = $false

    $all = @()
    for ($r = 1; $r -le $Rounds; $r++) {
        $drive = Mount-Bench; $mounted = $true
        try { $lines = Invoke-Bench $drive } finally { Dismount-Bench; $mounted = $false }
        foreach ($l in $lines) { Write-Host "round $r [$kind] $l"; $all += "$r`t$l" }
    }

    Write-Host ''
    Write-Host "bench_cold: summary, $Rounds cold rounds, mode: $mode"
    Write-Host "bench_cold: bench=$Bench binary=$Binary vhdx=$vhdx"
    # One line per benchmark: ns/op of every round, then the median.
    $all | ForEach-Object { $f = $_ -split "`t"; $c = $f[1] -split '\s+'; [pscustomobject]@{ Name = $c[0]; Ns = [double]$c[2] } } |
        Group-Object Name | ForEach-Object {
            $ns = @($_.Group.Ns | Sort-Object)
            $median = $ns[[int][math]::Floor(($ns.Count - 1) / 2)]
            '{0}  median {1:N3} s  rounds {2}' -f $_.Name, ($median / 1e9), (($ns | ForEach-Object { '{0:N3}' -f ($_ / 1e9) }) -join ' ')
        } | Write-Host
    $code = 0
} catch {
    Write-Host "bench_cold: $_"
    $code = 1
} finally {
    if ($mounted) { try { Dismount-Bench } catch { Write-Host "bench_cold: detach: $_" } }
    Remove-Item Env:CLEANVIBE_BENCH_ROOT -ErrorAction SilentlyContinue
}
exit $code
