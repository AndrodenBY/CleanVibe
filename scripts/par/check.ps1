# par.ps1 runs scripts/par/<command>.ps1, so the command `check` needs this file. The logic is in verify.ps1.
& (Join-Path $PSScriptRoot 'verify.ps1') @args
exit $LASTEXITCODE
