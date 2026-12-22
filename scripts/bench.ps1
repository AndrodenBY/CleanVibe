# Reliable benchmark comparison (CV-SCAN-4, known problem G3). See docs/benchmarking.md.
# Usage: scripts/bench.ps1 [-Base <git ref>] [-Bench <regex>] [-Count 6] [-BenchTime 1s]
#                          [-Affinity <mask>] [-AllCores] [-BinDir <dir>]
#        scripts/bench.ps1 -SelfTest
# Builds fixed test binaries (new = current tree, base = -Base ref in a temporary git worktree),
# pins them to the P-cores, does one discarded warm-up round, then runs base and new interleaved
# (A B A B ...) and calls benchstat. Raw output and a metadata header go to reports/bench-<timestamp>/.
param(
    [string]$Base,
    [string]$Bench = '^BenchmarkScan_|^BenchmarkDenied$',
    [int]$Count = 6,
    [string]$BenchTime,                  # passed as -test.benchtime when set
    [string]$Affinity,                   # mask override, hex (0xF) or decimal; default = detected P-cores
    [switch]$AllCores,                   # no pinning
    [string]$BinDir = (Join-Path $env:LOCALAPPDATA 'cleanvibe-bench'),   # fixed path: one Defender exclusion
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent

# ---- pure helpers (covered by -SelfTest) ----

# Parses a GetLogicalProcessorInformationEx(RelationProcessorCore) buffer into
# records @{ Class = <EfficiencyClass>; Mask = <uint64 group-0 mask> }. Cores outside group 0 are skipped.
function ConvertFrom-ProcInfoBuffer([byte[]]$buf) {
    $out = @(); $off = 0
    while ($off + 8 -le $buf.Length) {
        $rel = [BitConverter]::ToUInt32($buf, $off)
        $size = [BitConverter]::ToUInt32($buf, $off + 4)
        if ($size -eq 0) { break }
        if ($rel -eq 0) {   # RelationProcessorCore
            $cls = $buf[$off + 9]
            $groups = [BitConverter]::ToUInt16($buf, $off + 30)
            for ($g = 0; $g -lt $groups; $g++) {
                $ga = $off + 32 + 16 * $g   # GROUP_AFFINITY: Mask (8 bytes), Group (2), Reserved (6)
                if ([BitConverter]::ToUInt16($buf, $ga + 8) -eq 0) {
                    $out += @{ Class = [int]$cls; Mask = [BitConverter]::ToUInt64($buf, $ga) }
                }
            }
        }
        $off += $size
    }
    , $out
}

# OR of the masks of the cores with the highest EfficiencyClass (the P-cores on a hybrid CPU;
# all cores on a non-hybrid CPU, where every class is 0).
function Get-PCoreMask($cores) {
    if (-not $cores -or $cores.Count -eq 0) { return [uint64]0 }
    $max = ($cores | ForEach-Object { $_.Class } | Measure-Object -Maximum).Maximum
    $m = [uint64]0
    foreach ($c in $cores) { if ($c.Class -eq $max) { $m = $m -bor [uint64]$c.Mask } }
    $m
}

# '0xF', 'F0' with 0x, or '15' -> uint64. Throws on junk or 0.
function ConvertTo-Mask([string]$s) {
    $t = $s.Trim()
    if ($t -match '^0[xX]([0-9a-fA-F]+)$') { $v = [Convert]::ToUInt64($Matches[1], 16) }
    elseif ($t -match '^[0-9]+$') { $v = [uint64]$t }
    else { throw "Bad affinity mask '$s': use hex like 0xF or decimal like 15." }
    if ($v -eq 0) { throw 'Affinity mask is 0.' }
    $v
}

function Get-BitCount([uint64]$m) { $n = 0; while ($m -ne 0) { $n += [int]($m -band 1); $m = $m -shr 1 }; $n }

function Format-Mask([uint64]$m) { '0x' + $m.ToString('X') }

# Round order. Round 0 is the warm-up (discarded). With a base: A B A B ... (base first), never all A then all B.
function Get-RunOrder([int]$count, [bool]$hasBase) {
    $order = @()
    for ($r = 0; $r -le $count; $r++) {
        if ($hasBase) { $order += @{ Round = $r; Label = 'base' } }
        $order += @{ Round = $r; Label = 'new' }
    }
    , $order
}

# Test binary arguments. -test.run=^$ skips the tests, so only benchmarks run.
function Get-BenchArgs([string]$bench, [string]$benchTime) {
    $a = @('-test.run=^$', "-test.bench=$bench", '-test.benchmem', '-test.count=1')
    if ($benchTime) { $a += "-test.benchtime=$benchTime" }
    , $a
}

# ---- native: CPU topology and AC power ----

function Initialize-Native {
    if ('CvBench.Native' -as [type]) { return }
    Add-Type -Namespace CvBench -Name Native -MemberDefinition @'
[DllImport("kernel32.dll", SetLastError = true)]
public static extern bool GetLogicalProcessorInformationEx(int relation, byte[] buffer, ref uint length);
[StructLayout(LayoutKind.Sequential)]
public struct PowerStatus { public byte ACLineStatus; public byte BatteryFlag; public byte BatteryLifePercent; public byte SystemStatusFlag; public uint BatteryLifeTime; public uint BatteryFullLifeTime; }
[DllImport("kernel32.dll")]
public static extern bool GetSystemPowerStatus(out PowerStatus status);
'@
}

function Get-CoreRecords {
    Initialize-Native
    [uint32]$len = 0
    [void][CvBench.Native]::GetLogicalProcessorInformationEx(0, $null, [ref]$len)
    $buf = New-Object byte[] $len
    if (-not [CvBench.Native]::GetLogicalProcessorInformationEx(0, $buf, [ref]$len)) { throw 'GetLogicalProcessorInformationEx failed.' }
    ConvertFrom-ProcInfoBuffer $buf
}

# 'AC', 'battery' or 'unknown'.
function Get-PowerSource {
    Initialize-Native
    $s = New-Object CvBench.Native+PowerStatus
    if (-not [CvBench.Native]::GetSystemPowerStatus([ref]$s)) { return 'unknown' }
    switch ($s.ACLineStatus) { 1 { 'AC' } 0 { 'battery' } default { 'unknown' } }
}

# ---- self-test ----

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }

    # Synthetic i5-1235U-like buffer: 2 P-cores (class 1, 2 threads each), 2 E-cores (class 0).
    function New-CoreEntry([int]$cls, [uint64]$mask, [int]$group) {
        $e = New-Object byte[] 48
        [BitConverter]::GetBytes([uint32]0).CopyTo($e, 0); [BitConverter]::GetBytes([uint32]48).CopyTo($e, 4)
        $e[9] = [byte]$cls
        [BitConverter]::GetBytes([uint16]1).CopyTo($e, 30)
        [BitConverter]::GetBytes($mask).CopyTo($e, 32); [BitConverter]::GetBytes([uint16]$group).CopyTo($e, 40)
        , $e
    }
    $other = New-Object byte[] 24   # another relation type: must be skipped
    [BitConverter]::GetBytes([uint32]2).CopyTo($other, 0); [BitConverter]::GetBytes([uint32]24).CopyTo($other, 4)
    $buf = (New-CoreEntry 1 0x3 0) + (New-CoreEntry 1 0xC 0) + $other + (New-CoreEntry 0 0x10 0) + (New-CoreEntry 0 0x20 0) + (New-CoreEntry 1 0x1 1)
    $cores = ConvertFrom-ProcInfoBuffer ([byte[]]$buf)
    Check 'buffer parse: 4 group-0 cores, other relation and group 1 skipped' ($cores.Count -eq 4)
    Check 'P-core mask is 0xF on hybrid' ((Get-PCoreMask $cores) -eq 0xF)
    $flat = @(@{ Class = 0; Mask = [uint64]1 }, @{ Class = 0; Mask = [uint64]2 })
    Check 'non-hybrid: all cores' ((Get-PCoreMask $flat) -eq 3)
    Check 'empty list: mask 0' ((Get-PCoreMask @()) -eq 0)
    Check 'mask hex parse' ((ConvertTo-Mask '0xF') -eq 15)
    Check 'mask decimal parse' ((ConvertTo-Mask '48') -eq 48)
    $bad = 0; foreach ($s in @('zz', '0', '0x')) { try { [void](ConvertTo-Mask $s) } catch { $bad++ } }
    Check 'mask junk and 0 throw' ($bad -eq 3)
    Check 'bit count' ((Get-BitCount 0xF) -eq 4 -and (Get-BitCount 0) -eq 0)
    Check 'format mask' ((Format-Mask 255) -eq '0xFF')
    $o = Get-RunOrder 2 $true
    Check 'interleave with base: warm-up then A B A B' ((($o | ForEach-Object { "$($_.Round)$($_.Label[0])" }) -join ' ') -eq '0b 0n 1b 1n 2b 2n')
    $o = Get-RunOrder 3 $false
    Check 'no base: warm-up plus count rounds' ($o.Count -eq 4 -and ($o | Where-Object { $_.Label -ne 'new' }).Count -eq 0)
    $a = Get-BenchArgs 'x|y' '2s'
    Check 'bench args' (($a -join ' ') -eq '-test.run=^$ -test.bench=x|y -test.benchmem -test.count=1 -test.benchtime=2s')
    $real = Get-CoreRecords
    Check 'real topology: P-core mask is not 0' ((Get-PCoreMask $real) -ne 0)
    Write-Host ("     this machine: P-core mask {0}, logical CPUs {1}, power {2}" -f (Format-Mask (Get-PCoreMask $real)), [Environment]::ProcessorCount, (Get-PowerSource))

    # Windows PowerShell 5.1 reads BOM-less files as ANSI: this script must parse there (keep it ASCII).
    $self = Join-Path $PSScriptRoot 'bench.ps1'
    Check 'script is ASCII' (-not ([IO.File]::ReadAllBytes($self) | Where-Object { $_ -gt 127 }))
    $ps51 = Get-Command powershell.exe -ErrorAction SilentlyContinue
    if (-not $ps51) { Write-Host 'skip PS 5.1 parse check: powershell.exe not found' } else {
        $parse = { $e = $null; [void][System.Management.Automation.Language.Parser]::ParseFile($args[0], [ref]$null, [ref]$e); foreach ($x in $e) { "$($x.Extent.StartLineNumber): $($x.Message)" } }
        $errs = @(& $ps51.Source -NoProfile -Command $parse -args $self 2>&1)
        $errs | ForEach-Object { Write-Host "  $_" }
        Check 'parses in PS 5.1' ($LASTEXITCODE -eq 0 -and $errs.Count -eq 0)
    }
    if ($script:fails) { Write-Host "$($script:fails) check(s) failed"; exit 1 }
    Write-Host 'all checks passed'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }

# ---- main ----

if ($Count -lt 1) { throw '-Count must be 1 or more.' }
Set-Location $root
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$outDir = Join-Path $root "reports\bench-$stamp"
New-Item -ItemType Directory -Force -Path $outDir, $BinDir | Out-Null
$newExe = Join-Path $BinDir 'new.test.exe'
$baseExe = Join-Path $BinDir 'base.test.exe'

# Affinity
$logical = [Environment]::ProcessorCount
$allMask = if ($logical -ge 64) { [uint64]::MaxValue } else { ([uint64]1 -shl $logical) - 1 }
if ($AllCores) { $mask = $allMask; $maskWhy = 'all cores (-AllCores)' }
elseif ($Affinity) { $mask = ConvertTo-Mask $Affinity; $maskWhy = 'override (-Affinity)' }
else { $mask = Get-PCoreMask (Get-CoreRecords); $maskWhy = 'detected P-cores (highest EfficiencyClass)' }
if (($mask -band $allMask) -ne $mask) { throw "Affinity mask $(Format-Mask $mask) names CPUs this machine does not have ($logical logical)." }

# Metadata
$power = Get-PowerSource
$cpu = (Get-CimInstance Win32_Processor | Select-Object -First 1).Name.Trim()
$scheme = ((powercfg /getactivescheme) -join ' ') -replace '^.*GUID:\s*', ''
$defender = try { $mp = Get-MpComputerStatus; "real-time protection $(if ($mp.RealTimeProtectionEnabled) { 'ON' } else { 'off' })" } catch { "unknown ($($_.Exception.Message))" }
$excluded = try { $p = @((Get-MpPreference).ExclusionPath); if ($p | Where-Object { $_ -and $BinDir.StartsWith($_.TrimEnd('\'), 'OrdinalIgnoreCase') }) { 'yes' } else { 'no' } } catch { 'unknown' }
$head = (git rev-parse --short HEAD).Trim()
$dirty = if (git status --porcelain) { ' + uncommitted changes' } else { '' }
$meta = [ordered]@{
    'date'          = (Get-Date -Format 'yyyy-MM-dd HH:mm:ss zzz')
    'new'           = "current tree: $head$dirty"
    'base'          = $(if ($Base) { "$Base" } else { '(none)' })
    'bench'         = $Bench
    'count'         = "$Count rounds + 1 warm-up (discarded)"
    'benchtime'     = $(if ($BenchTime) { $BenchTime } else { '(go default 1s)' })
    'affinity'      = "$(Format-Mask $mask) = $(Get-BitCount $mask) of $logical logical CPUs, $maskWhy"
    'gomaxprocs'    = "$(Get-BitCount $mask) (Go reads the inherited affinity at start)"
    'cpu'           = $cpu
    'power source'  = $power
    'power scheme'  = $scheme
    'defender'      = $defender
    'bin dir'       = "$BinDir (Defender exclusion: $excluded)"
    'go'            = (go version)
    'os'            = [Environment]::OSVersion.VersionString
    'shell'         = "PowerShell $($PSVersionTable.PSVersion)"
}
$metaText = ($meta.GetEnumerator() | ForEach-Object { '{0,-13} {1}' -f ($_.Key + ':'), $_.Value }) -join "`r`n"
Write-Host $metaText
if ($power -ne 'AC') { Write-Warning "Power source is '$power', not AC. Laptops throttle on battery: results are not comparable." }
if ($excluded -eq 'no') { Write-Host "hint: an admin shell can exclude the binaries from Defender scans: Add-MpPreference -ExclusionPath '$BinDir'" }

$baseTree = $null
$selfProc = [Diagnostics.Process]::GetCurrentProcess()
$oldAffinity = $selfProc.ProcessorAffinity
try {
    Write-Host "build new  -> $newExe"
    go test -c -o $newExe .
    if ($LASTEXITCODE -ne 0) { throw 'go test -c failed for the current tree.' }
    if ($Base) {
        $sha = (git rev-parse --verify "$Base^{commit}").Trim()
        if ($LASTEXITCODE -ne 0) { throw "Unknown git ref '$Base'." }
        $meta['base'] = "$Base = $($sha.Substring(0, 7))"
        $metaText = $metaText -replace '(?m)^base:\s+.*$', ('base:         ' + $meta['base'])
        $baseTree = Join-Path ([IO.Path]::GetTempPath()) ("cleanvibe-bench-base-" + [guid]::NewGuid().ToString('N').Substring(0, 8))
        git worktree add --detach --quiet $baseTree $sha
        if ($LASTEXITCODE -ne 0) { throw 'git worktree add failed.' }
        Write-Host "build base -> $baseExe ($($meta['base']))"
        Push-Location $baseTree
        try { go test -c -o $baseExe . } finally { Pop-Location }
        if ($LASTEXITCODE -ne 0) { throw "go test -c failed for $Base." }
    }
    Set-Content -Path (Join-Path $outDir 'meta.txt') -Value $metaText -Encoding Ascii

    # Child processes inherit this process's affinity, so the test binary starts pinned and
    # the Go runtime sizes GOMAXPROCS from it. Setting it after start would leave GOMAXPROCS at all CPUs.
    $selfProc.ProcessorAffinity = [IntPtr][int64]$mask
    $argList = Get-BenchArgs $Bench $BenchTime   # assign first: piping the call would pass the array as one item
    $benchArgs = ($argList | ForEach-Object { '"' + $_ + '"' }) -join ' '
    $order = Get-RunOrder $Count ([bool]$Base)
    $i = 0
    foreach ($step in $order) {
        $i++
        $exe = if ($step.Label -eq 'base') { $baseExe } else { $newExe }
        $dir = if ($step.Label -eq 'base') { $baseTree } else { $root }   # tests read files relative to their tree
        $what = if ($step.Round -eq 0) { 'warm-up' } else { "round $($step.Round)/$Count" }
        Write-Host ("[{0}/{1}] {2,-4} {3}" -f $i, $order.Count, $step.Label, $what)
        $raw = Join-Path $outDir ("raw-{0}-{1:D2}.txt" -f $step.Label, $step.Round)
        $p = Start-Process -FilePath $exe -ArgumentList $benchArgs -WorkingDirectory $dir -NoNewWindow -Wait -PassThru `
            -RedirectStandardOutput $raw -RedirectStandardError "$raw.err"
        if ($p.ExitCode -ne 0) { Get-Content "$raw.err", $raw | Write-Host; throw "$($step.Label) binary failed (exit $($p.ExitCode))." }
        if ((Get-Item "$raw.err").Length -eq 0) { Remove-Item "$raw.err" }
        if (-not (Select-String -Path $raw -Pattern '^Benchmark' -Quiet)) { throw "No benchmark matched '$Bench' in the $($step.Label) binary (see $raw)." }
        if ($step.Round -gt 0) { Get-Content $raw | Add-Content -Path (Join-Path $outDir "$($step.Label).txt") -Encoding Ascii }
    }
}
finally {
    $selfProc.ProcessorAffinity = $oldAffinity
    if ($baseTree) { git worktree remove --force $baseTree; if (Test-Path $baseTree) { Remove-Item -Recurse -Force $baseTree } }
}

# benchstat
$bs = Get-Command benchstat -ErrorAction SilentlyContinue
if ($bs) { $bs = $bs.Source } else {
    $cand = Join-Path (go env GOPATH) 'bin\benchstat.exe'
    if (Test-Path $cand) { $bs = $cand }
}
$files = @(); if ($Base) { $files += 'base.txt' }; $files += 'new.txt'
if (-not $bs) {
    Write-Host 'benchstat not found. Install it: go install golang.org/x/perf/cmd/benchstat@latest'
    Write-Host "Then run: cd '$outDir'; benchstat $($files -join ' ')"
} else {
    # benchstat prints UTF-8 box characters: capture the raw bytes, not PowerShell's decoded text.
    $tmp = Join-Path $outDir 'benchstat.tmp'
    $p = Start-Process -FilePath $bs -ArgumentList ($files -join ' ') -WorkingDirectory $outDir -NoNewWindow -Wait -PassThru -RedirectStandardOutput $tmp
    $utf8 = New-Object System.Text.UTF8Encoding $false
    $table = $utf8.GetString([IO.File]::ReadAllBytes($tmp)); Remove-Item $tmp
    [IO.File]::WriteAllText((Join-Path $outDir 'benchstat.txt'), $metaText + "`r`n`r`n" + $table, $utf8)
    if ($p.ExitCode -ne 0) { Write-Warning "benchstat exit $($p.ExitCode)" }
    Write-Host ''
    Write-Host $table
}
Write-Host "saved: $outDir"
