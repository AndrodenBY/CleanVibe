# Build cleanvibe.exe with the version from git. Usage: .\scripts\build.ps1 [-Out cleanvibe.exe]
param([string]$Out = "cleanvibe.exe")
$ErrorActionPreference = "Stop"
Set-Location (Split-Path $PSScriptRoot -Parent)
$version = (git describe --tags --always --dirty).Trim()
if ($LASTEXITCODE -ne 0 -or -not $version) { throw "git describe failed" }
go build -ldflags "-X main.version=$version" -o $Out .
if ($LASTEXITCODE -ne 0) { throw "go build failed" }
Write-Host "built $Out ($version)"
