# Merged coverage: unit tests plus child-process tests against a -cover binary.
# Usage: scripts/coverage.ps1 [-Threshold 80]
param([int]$Threshold = 80)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("cvcov" + [guid]::NewGuid().ToString('N').Substring(0, 8))
$unit = "$tmp\unit"; $bin = "$tmp\bin"; $kids = "$tmp\kids"
New-Item -ItemType Directory $unit, $bin, $kids | Out-Null
try {
    $exe = "$bin\cleanvibe.exe"
    go build -cover -o $exe .
    if ($LASTEXITCODE) { throw 'build failed' }
    # 1. unit tests (the go test binary writes covdata when -args -test.gocoverdir is set)
    go test -count=1 -cover . -args "-test.gocoverdir=$unit" | Out-Null
    # 2. command tests against the -cover binary; each child run writes to $kids
    $env:CV_TEST_BIN = $exe; $env:GOCOVERDIR = $kids
    go test -count=1 -run 'TestCLI_' . | Out-Null
    Remove-Item Env:CV_TEST_BIN, Env:GOCOVERDIR
    # 3. merge
    $merged = "$tmp\merged"; New-Item -ItemType Directory $merged | Out-Null
    go tool covdata merge "-i=$unit,$kids" "-o=$merged"
    go tool covdata textfmt "-i=$merged" "-o=$tmp\cover.txt"
    $func = go tool cover "-func=$tmp\cover.txt"
    "Merged total: " + ($func | Select-Object -Last 1)
    "Functions under ${Threshold}%:"
    $func | Select-Object -SkipLast 1 | ForEach-Object {
        if ($_ -match '(\d+\.\d)%\s*$' -and [double]$Matches[1] -lt $Threshold) { $_ }
    }
} finally { Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue }
