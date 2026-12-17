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
    # tracked files only: `gofmt -l .` also walks .claude\worktrees and .tools
    $files = @(git ls-files '*.go')
    if ($LASTEXITCODE) { return }
    $bad = if ($files) { gofmt -l $files }
    if ($bad) { Write-Host "not formatted:`n$bad"; $global:LASTEXITCODE = 1 } else { $global:LASTEXITCODE = 0 }
}
# staticcheck and govulncheck live in .tools (not on the global PATH)
$tools = Join-Path (Get-Location) '.tools'
foreach ($t in @(@('staticcheck', 'honnef.co/go/tools/cmd/staticcheck@latest'), @('govulncheck', 'golang.org/x/vuln/cmd/govulncheck@latest'))) {
    if (-not (Test-Path "$tools\$($t[0]).exe")) { $env:GOBIN = $tools; go install $t[1]; Remove-Item Env:GOBIN }
}
Step 'staticcheck' { & "$tools\staticcheck.exe" ./... }
Step 'govulncheck' { & "$tools\govulncheck.exe" ./... }
Step 'go test' { go test -count=1 ./... }
if (-not $SkipRace) {
    # -race needs cgo and gcc on PATH
    Step 'go test -race' { $env:CGO_ENABLED = '1'; go test -race -count=1 ./... }
}
Step "go test -count=$Runs (flaky run)" { go test "-count=$Runs" -timeout 60m ./... }
# Two-volume tests (CV-CI-6): need admin, exit code 2 means skipped
Write-Host '== two-volume tests (scripts/twovol.ps1)'
& "$PSScriptRoot\twovol.ps1"
if ($LASTEXITCODE -eq 2) { Write-Host 'SKIPPED: two-volume tests (not elevated)' }
elseif ($LASTEXITCODE) { Write-Host 'FAILED: two-volume tests'; exit 1 }
Write-Host 'ALL CHECKS PASSED'
