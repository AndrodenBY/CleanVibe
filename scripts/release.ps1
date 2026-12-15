# Build zips for windows/amd64 and windows/arm64 plus SHA256SUMS.txt in dist\.
# It does not tag, push or publish anything.
$ErrorActionPreference = "Stop"
Set-Location (Split-Path $PSScriptRoot -Parent)
$version = (git describe --tags --always --dirty).Trim()
if ($LASTEXITCODE -ne 0 -or -not $version) { throw "git describe failed" }
$dist = Join-Path (Get-Location) "dist"
Remove-Item $dist -Recurse -Force -ErrorAction SilentlyContinue
New-Item -ItemType Directory $dist | Out-Null
$sums = @()
foreach ($arch in "amd64", "arm64") {
    $stage = Join-Path $dist "stage-$arch"
    New-Item -ItemType Directory $stage | Out-Null
    $env:GOOS = "windows"; $env:GOARCH = $arch
    try { go build -ldflags "-X main.version=$version" -o (Join-Path $stage "cleanvibe.exe") . }
    finally { Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue }
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $arch" }
    Copy-Item README.md $stage
    $zip = "cleanvibe-$version-windows-$arch.zip"
    Compress-Archive -Path (Join-Path $stage "*") -DestinationPath (Join-Path $dist $zip)
    Remove-Item $stage -Recurse -Force
    $sums += "$((Get-FileHash (Join-Path $dist $zip) -Algorithm SHA256).Hash.ToLower())  $zip"
}
$sums | Set-Content (Join-Path $dist "SHA256SUMS.txt") -Encoding ascii
Write-Host "release files are in $dist"
$sums
