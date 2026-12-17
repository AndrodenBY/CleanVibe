# Install the writer-guard Git hooks (CV-PAR-20). Run it as: scripts/par.ps1 install-hooks
# Usage: scripts/par/install-hooks.ps1 [-RepoPath <dir>]
#        scripts/par/install-hooks.ps1 -SelfTest   (temp repo: the real .git/hooks is never touched)
# Writes pre-commit, pre-merge-commit and reference-transaction into the common hooks folder (git-common-dir/hooks).
# From a worktree git dir (*/.git/worktrees/*) they block a commit and any update of refs/heads/main,
# unless PAR_APPROVED=1. done.ps1 -Approved sets PAR_APPROVED=1 for its own git commit only.
# The main checkout is not affected, so par merge works. A git -C <main checkout> ... call from a writer
# runs as the main checkout: the Claude Code hook (.claude/hooks/block-writer-git.ps1) catches that case.
# An existing hook that is not ours stops the install: nothing is written and the file is named.
# Known limits: --no-verify skips pre-commit and pre-merge-commit (not reference-transaction). Hooks can be deleted.
# Exit code: 0 installed, 1 refused (existing hook or core.hooksPath), 2 usage error.
param(
    [string]$RepoPath,
    [switch]$SelfTest
)
$ErrorActionPreference = 'Continue'
$marker = 'par-guard (CV-PAR-20)'

$guard = @'
#!/bin/sh
# MARKER: written by scripts/par/install-hooks.ps1. A writer worktree may not commit or move main.
in_worktree() {
    case "$(git rev-parse --absolute-git-dir 2>/dev/null)" in
        */.git/worktrees/*) [ "$PAR_APPROVED" != 1 ] ;;
        *) return 1 ;;
    esac
}
'@ -replace 'MARKER', $marker
$guard += "`n"

$hooks = [ordered]@{
    'pre-commit'            = $guard + @'
if in_worktree; then
    echo "BLOCKED (CV-PAR-20): no commit from a writer worktree. Hand back to the coordinator, or run scripts/par.ps1 done <ticket> -Approved." >&2
    exit 1
fi
exit 0
'@
    'pre-merge-commit'      = $guard + @'
if in_worktree; then
    echo "BLOCKED (CV-PAR-20): no merge commit from a writer worktree. Hand back to the coordinator." >&2
    exit 1
fi
exit 0
'@
    'reference-transaction' = $guard + @'
[ "$1" = prepared ] || { cat >/dev/null; exit 0; }
hit=
while read -r old new ref; do
    [ "$ref" = refs/heads/main ] && hit=1
done
if [ -n "$hit" ] && in_worktree; then
    echo "BLOCKED (CV-PAR-20): refs/heads/main may not change from a writer worktree. Hand back to the coordinator." >&2
    exit 1
fi
exit 0
'@
}

function Install-ParHooks([string]$repo) {
    $common = (& git -C $repo rev-parse --path-format=absolute --git-common-dir 2>$null) | Select-Object -First 1
    if ($LASTEXITCODE -or -not $common) { Write-Host "Not a git repository: $repo"; return 2 }
    $hp = (& git -C $repo config --get core.hooksPath) | Select-Object -First 1
    if ($hp) { Write-Host "REFUSED: core.hooksPath is set ($hp), so Git does not read $common/hooks. Nothing written."; return 1 }
    $dir = Join-Path $common 'hooks'
    $taken = @($hooks.Keys | ForEach-Object { Join-Path $dir $_ } |
        Where-Object { (Test-Path -LiteralPath $_) -and -not ((Get-Content -LiteralPath $_ -Raw) -match [regex]::Escape($marker)) })
    if ($taken.Count) {
        Write-Host 'REFUSED: a hook that par did not write already exists. Nothing written. Merge it by hand:'
        $taken | ForEach-Object { Write-Host "  $_" }
        return 1
    }
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
    $utf8 = New-Object System.Text.UTF8Encoding $false
    foreach ($name in $hooks.Keys) {
        [IO.File]::WriteAllText((Join-Path $dir $name), ($hooks[$name] -replace "`r`n", "`n"), $utf8)   # sh needs LF, no BOM
        Write-Host "installed $dir/$name"
    }
    0
}

if ($SelfTest) {
    $fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $base = Join-Path ([IO.Path]::GetTempPath()) ('par-hooks-selftest-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $base | Out-Null
    $savedApproved = $env:PAR_APPROVED; $env:PAR_APPROVED = $null
    try {
        $base = (Get-Item -LiteralPath $base).FullName
        $main = Join-Path $base 'main'; $wt = Join-Path $base 'wt'
        New-Item -ItemType Directory -Path $main | Out-Null
        $gm = { & git -C $main @args 2>&1 | Out-String }
        $gw = { & git -C $wt @args 2>&1 | Out-String }
        & $gm init -q -b main | Out-Null
        foreach ($kv in @(@('user.name', 'selftest'), @('user.email', 'selftest@example.invalid'), @('commit.gpgsign', 'false'), @('core.autocrlf', 'false'))) { & $gm config $kv[0] $kv[1] | Out-Null }
        New-Item -ItemType Directory -Path (Join-Path $main 'tickets') | Out-Null
        Set-Content (Join-Path $main 'a.txt') 'one'
        Set-Content (Join-Path $main 'tickets/CV-T-1.md') "# CV-T-1 - Demo`n`n| **Key** | CV-T-1 |`n| **Status** | To Do |`n| **Files** | ``a.txt`` |`n| **Wave** | 1 |`n`n- [ ] **AC1** x"
        & $gm add -A | Out-Null; & $gm commit -q -m init | Out-Null
        & $gm worktree add -q -b claude/t-cv-t-1-aaaaaa $wt | Out-Null
        $hooksDir = Join-Path ((& git -C $main rev-parse --path-format=absolute --git-common-dir) | Select-Object -First 1) 'hooks'
        $mainSha = { ((& git -C $main rev-parse refs/heads/main) | Select-Object -First 1) }
        $wtSha = { ((& git -C $wt rev-parse HEAD) | Select-Object -First 1) }
        $psExe = (Get-Process -Id $PID).Path
        $inst = { $o = (& $psExe -NoProfile -File $PSCommandPath -RepoPath $wt 2>&1 | Out-String); @{ Code = $LASTEXITCODE; Out = $o } }

        # AC6 a custom hook stops the install
        $custom = Join-Path $hooksDir 'pre-commit'
        Set-Content -LiteralPath $custom '#!/bin/sh
echo mine'
        $before = Get-Content -LiteralPath $custom -Raw
        $r = & $inst
        Check 'AC6 custom pre-commit: exit 1 and the file is named' ($r.Code -eq 1 -and $r.Out -match [regex]::Escape('pre-commit') -and $r.Out -match 'REFUSED')
        Check 'AC6 nothing changed' ((Get-Content -LiteralPath $custom -Raw) -eq $before -and -not (Test-Path (Join-Path $hooksDir 'pre-merge-commit')) -and -not (Test-Path (Join-Path $hooksDir 'reference-transaction')))
        Remove-Item -LiteralPath $custom
        & $gm config core.hooksPath x | Out-Null
        $r = & $inst
        Check 'core.hooksPath set: refused, nothing written' ($r.Code -eq 1 -and -not (Test-Path $custom))
        & $gm config --unset core.hooksPath | Out-Null

        $r = & $inst
        Check 'install exits 0 and writes the three hooks' ($r.Code -eq 0 -and @('pre-commit', 'pre-merge-commit', 'reference-transaction' | Where-Object { Test-Path (Join-Path $hooksDir $_) }).Count -eq 3)
        Check 'hooks are LF only, no BOM' (-not ([IO.File]::ReadAllText($custom)).Contains("`r") -and [IO.File]::ReadAllBytes($custom)[0] -eq [byte][char]'#')
        $r = & $inst
        Check 'a second install replaces our own hooks' ($r.Code -eq 0)

        # AC3 worktree without PAR_APPROVED
        $m0 = & $mainSha; $w0 = & $wtSha
        Set-Content (Join-Path $wt 'a.txt') 'two'
        $o = & $gw commit -q -am direct
        Check 'AC3 git commit in a worktree fails' ($LASTEXITCODE -ne 0 -and $o -match 'CV-PAR-20' -and (& $wtSha) -eq $w0)
        & $gw checkout -q -- a.txt | Out-Null
        $o = & $gw commit -q --allow-empty --no-verify -m skip   # --no-verify skips pre-commit: a known limit
        & $gm config receive.denyCurrentBranch ignore | Out-Null   # so the hook, not this Git default, must stop the push
        $o = & $gw push . HEAD:main
        Check 'AC3 git push . HEAD:main fails, main unchanged' ($LASTEXITCODE -ne 0 -and $o -match 'CV-PAR-20' -and (& $mainSha) -eq $m0)
        $o = & $gw update-ref refs/heads/main HEAD
        Check 'AC3 git update-ref refs/heads/main fails' ($LASTEXITCODE -ne 0 -and (& $mainSha) -eq $m0)
        $o = & $gw branch -f main HEAD
        Check 'AC3 git branch -f main fails' ($LASTEXITCODE -ne 0 -and (& $mainSha) -eq $m0)
        & $gw reset -q --hard $w0 | Out-Null

        # AC4 par done -Approved commits through the hook (go is a stub, the ledger is in the temp folder)
        $led = Join-Path $base 'ledger/state.json'
        New-Item -ItemType Directory -Path (Split-Path $led) | Out-Null
        . (Join-Path $PSScriptRoot 'common.ps1')
        Write-Ledger -Entries ([ordered]@{ 'CV-T-1' = @{ approval = 'wave 1, self-test: I approve par done auto-commit for wave 1' } }) -Path $led
        $goStub = Join-Path $base 'gostub.ps1'; Set-Content $goStub 'exit 0'
        Set-Content (Join-Path $wt 'a.txt') 'two'
        Set-Content (Join-Path $wt 'tickets/CV-T-1.md') "# CV-T-1 - Demo`n`n| **Key** | CV-T-1 |`n| **Status** | Done |`n| **Files** | ``a.txt`` |`n| **Wave** | 1 |`n`n- [x] **AC1** x"
        $o = (& $psExe -NoProfile -File (Join-Path $PSScriptRoot 'done.ps1') CV-T-1 -Approved -RepoPath $wt -LedgerPath $led -GoCommand $goStub 2>&1 | Out-String)
        Check 'AC4 par done -Approved commits with the hooks on' ($LASTEXITCODE -eq 0 -and (& $wtSha) -ne $w0 -and $o -notmatch 'git commit failed')
        Check 'AC4 PAR_APPROVED does not leak to the caller' (-not $env:PAR_APPROVED)
        Check 'AC4 main unchanged by par done' ((& $mainSha) -eq $m0)

        # AC5 par merge in the main checkout: the same git calls as merge.ps1 steps 3 and 5
        $o = & $gm merge --no-ff --no-commit -m 'Merge CV-T-1' claude/t-cv-t-1-aaaaaa
        $ok3 = $LASTEXITCODE -eq 0
        $o = & $gm commit --no-edit -q
        Check 'AC5 merge commit in the main checkout succeeds' ($ok3 -and $LASTEXITCODE -eq 0 -and (& $mainSha) -ne $m0 -and ((& git -C $main rev-list --parents -n 1 main) -split ' ').Count -eq 3)
        Check 'main checkout direct commit is allowed' (((& $gm commit -q --allow-empty -m owner) -notmatch 'BLOCKED') -and $LASTEXITCODE -eq 0)
    } finally {
        $env:PAR_APPROVED = $savedApproved
        Remove-Item -LiteralPath $base -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($fails) { Write-Host "SELF-TEST FAILED: $fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'; exit 0
}

if (-not $RepoPath) { $RepoPath = (Get-Location).Path }
exit (Install-ParHooks $RepoPath)
