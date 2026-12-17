# Two-volume integration tests (CV-CI-6): real move, undo, hard links, mount point, Recycle Bin quota.
# Creates a temporary VHDX with diskpart, mounts it on a free drive letter, runs the tests with
# `-tags twovol`, and always detaches and deletes the VHDX (finally block, also on Ctrl+C).
# With -Drive X: it uses that existing NTFS fixed drive instead and creates nothing.
# Usage: scripts/twovol.ps1 [-Drive D:] [-SizeMB 256]
# Exit codes: 0 pass, 1 fail, 2 skipped (not elevated: "needs admin").
param([string]$Drive, [int]$SizeMB = 256)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { Write-Host 'twovol: needs admin (run in an elevated terminal). Skipped.'; exit 2 }

function Invoke-DiskPart($lines) {
    $f = New-TemporaryFile
    try {
        Set-Content -Path $f -Value $lines -Encoding ascii
        $out = diskpart /s $f 2>&1 | Out-String
        if ($LASTEXITCODE) { throw "diskpart failed:`n$out" }
        $out
    } finally { Remove-Item $f -Force -ErrorAction SilentlyContinue }
}

# A run that was killed (window closed) skips its finally block: detach and delete what it left.
foreach ($old in Get-ChildItem (Join-Path ([IO.Path]::GetTempPath()) 'cleanvibe-twovol-*.vhdx') -ErrorAction SilentlyContinue) {
    Write-Host "twovol: removing leftover $($old.FullName)"
    try { Invoke-DiskPart @("select vdisk file=`"$($old.FullName)`"", 'detach vdisk') | Out-Null } catch { Write-Host "twovol: detach: $_" }
    Remove-Item $old.FullName -Force -ErrorAction SilentlyContinue
}

$vhdx = $null
$code = 1
try {
    if ($Drive) {
        $Drive = $Drive.TrimEnd('\').ToUpper()
        $v = Get-Volume -DriveLetter $Drive[0]
        if ($v.FileSystem -ne 'NTFS' -or $v.DriveType -ne 'Fixed') { throw "$Drive is not an NTFS fixed drive" }
        if ($Drive -eq ($env:SystemDrive)) { throw "$Drive is the system drive" }
    } else {
        $used = (Get-PSDrive -PSProvider FileSystem).Name
        $letter = [char[]]'ZYXWVUTSRQPONMLKJIHGFED' | Where-Object { $used -notcontains "$_" } | Select-Object -First 1
        if (-not $letter) { throw 'no free drive letter' }
        $Drive = "${letter}:"
        $vhdx = Join-Path ([IO.Path]::GetTempPath()) "cleanvibe-twovol-$PID.vhdx"
        Write-Host "twovol: creating $vhdx ($SizeMB MB) as $Drive"
        # Set before the diskpart run, so a failure half way still detaches and deletes.
        Invoke-DiskPart @("create vdisk file=`"$vhdx`" maximum=$SizeMB type=expandable", "attach vdisk",
            'create partition primary', 'format fs=ntfs quick label=CVTWOVOL', "assign letter=$letter") | Out-Null
        if (-not (Test-Path "$Drive\")) { throw "drive $Drive did not appear" }
    }
    Write-Host "twovol: second volume is $Drive"
    $env:CLEANVIBE_TWOVOL = $Drive
    go test -tags twovol -count=1 -run 'TwoVol' -v .
    $code = $LASTEXITCODE
} catch {
    Write-Host "twovol: $_"
    $code = 1
} finally {
    if ($vhdx -and (Test-Path $vhdx)) {
        Write-Host 'twovol: detaching and deleting the VHDX'
        try { Invoke-DiskPart @("select vdisk file=`"$vhdx`"", 'detach vdisk') | Out-Null } catch { Write-Host "twovol: detach: $_" }
        Remove-Item $vhdx -Force -ErrorAction SilentlyContinue
        if (Test-Path $vhdx) { Write-Host "twovol: could not delete $vhdx"; $code = 1 }
    }
    Remove-Item Env:CLEANVIBE_TWOVOL -ErrorAction SilentlyContinue
}
exit $code
