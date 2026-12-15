# Full local check: vet, gofmt, tests, race, flaky run. Stops at the first failure.
# Usage: scripts/check.ps1 [-Runs 5] [-SkipRace]
param([int]$Runs = 5, [switch]$SkipRace)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

function Step($name, [scriptblock]$body) {
    Write-Host "== $name"
    & $body
    if ($LASTEXITCODE) { Write-Host "FAILED: $name"; exit 1 }
}

Step 'go vet' { go vet ./... }
Step 'go vet -tags crashtest' { go vet -tags crashtest ./... }
Step 'gofmt' {
    $bad = gofmt -l .
    if ($bad) { Write-Host "not formatted:`n$bad"; $global:LASTEXITCODE = 1 } else { $global:LASTEXITCODE = 0 }
}
Step 'go test' { go test -count=1 ./... }
if (-not $SkipRace) {
    # -race needs cgo and gcc on PATH
    Step 'go test -race' { $env:CGO_ENABLED = '1'; go test -race -count=1 ./... }
}
Step "go test -count=$Runs (flaky run)" { go test -count=$Runs -timeout 60m ./... }
Write-Host 'ALL CHECKS PASSED'
