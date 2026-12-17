# Claude Code PreToolUse hook (CV-PAR-20): a writer session must not commit, merge or push.
# Input: the hook JSON on stdin (cwd, tool_name, tool_input.command). Set in .claude/settings.json for Bash|PowerShell.
# When cwd is under .claude/worktrees/, a command segment that runs git commit, merge, push, update-ref, rebase,
# cherry-pick, revert or am, or git reset on main or with -C, is blocked: exit 2, the reason on stderr.
# A segment that calls scripts/par.ps1 is allowed (par done -Approved commits under its own gates).
# Usage: .claude/hooks/block-writer-git.ps1 -SelfTest
# Known limits: a text match, not a shell parser. Aliases, variables or scripts that run git hide the command.
# ponytail: one powershell.exe start per Bash/PowerShell call (about 0.3 s); a native hook if that hurts.
param([switch]$SelfTest)

$blockMsg = 'BLOCKED (CV-PAR-20): a writer session does not commit, merge, push, rebase or move main. Leave the changes in the worktree and hand back to the coordinator. With a recorded approval, use: scripts/par.ps1 done <ticket> -Approved'

# Returns the reason to block, or $null.
function Test-WriterGit([string]$cwd, [string]$command) {
    if (-not $cwd -or -not $command) { return $null }
    if (($cwd -replace '\\', '/') -notmatch '(?i)/\.claude/worktrees/') { return $null }
    $globalOpt = '(?:\s+(?:-C\s+(?:"[^"]*"|''[^'']*''|\S+)|-c\s+\S+|--[\w-]+(?:=\S+)?|-[pP]))*'
    $git = '(?i)(?:^|[\s&(;|''"/\\])git(?:\.exe)?["'']?' + $globalOpt + '\s+'
    foreach ($seg in ($command -split '&&|\|\||[;|\r\n]')) {
        if ($seg -match '(?i)scripts[/\\]par\.ps1') { continue }
        if ($seg -match ($git + '(?:commit|merge|push|update-ref|rebase|cherry-pick|revert|am)(?![\w-])')) { return $blockMsg }
        if ($seg -match ($git + 'reset(?![\w-])') -and ($seg -match '(?i)\bmain\b' -or $seg -match '(?i)\bgit(?:\.exe)?["'']?\s+(?:\S+\s+)*?-C\s')) { return $blockMsg }
    }
    $null
}

if ($SelfTest) {
    $fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $wt = 'C:\Users\User\CleanVibe\.claude\worktrees\x'
    $root = 'C:\Users\User\CleanVibe'
    foreach ($c in @('git commit -m a', "git -C $root merge b", "git -C `"$root`" merge --no-ff b", 'git push . HEAD:main',
            'git update-ref refs/heads/main HEAD', 'git rebase main', "git -C $root reset --hard HEAD~1", 'git reset --hard main',
            'cd x && git commit -am "y"', 'git -c user.name=a commit -m b', 'git.exe merge b', '& git commit -m a',
            "echo hi`ngit push origin x", 'scripts/par.ps1 done CV-X-1 -Approved; git commit -m a', 'git cherry-pick abc')) {
        Check "AC1 blocked: $($c -replace '\n', ' \n ')"($null -ne (Test-WriterGit $wt $c))
    }
    foreach ($c in @('git status', 'git log --oneline main', 'git diff main', 'git merge-base main HEAD', 'git add -A',
            'git reset --soft HEAD~1', 'git commit-tree x', 'scripts/par.ps1 done CV-X-1 -Approved', 'pwsh scripts\par.ps1 merge CV-X-1',
            'go test ./...', 'git show HEAD:scripts/commit.ps1')) {
        Check "allowed in worktree: $c" ($null -eq (Test-WriterGit $wt $c))
    }
    Check 'AC2 main checkout git commit is allowed' ($null -eq (Test-WriterGit $root 'git commit -m a'))
    Check 'AC2 main checkout merge is allowed' ($null -eq (Test-WriterGit "$root\scripts" 'git merge b'))
    Check 'forward-slash cwd is a worktree' ($null -ne (Test-WriterGit 'C:/Users/User/CleanVibe/.claude/worktrees/x/sub' 'git commit -m a'))

    # end to end: the script reads stdin JSON and exits 2 with the reason on stderr
    $psExe = (Get-Process -Id $PID).Path
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('par-hook-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        $feed = {
            param($cwd, $tool, $cmd)
            $in = Join-Path $tmp 'in.json'; $err = Join-Path $tmp 'err.txt'
            @{ session_id = 's'; cwd = $cwd; hook_event_name = 'PreToolUse'; tool_name = $tool; tool_input = @{ command = $cmd } } | ConvertTo-Json | Set-Content -LiteralPath $in
            $p = Start-Process -FilePath $psExe -ArgumentList @('-NoProfile', '-File', "`"$PSCommandPath`"") -RedirectStandardInput $in -RedirectStandardError $err -NoNewWindow -Wait -PassThru
            @{ Code = $p.ExitCode; Err = (Get-Content -LiteralPath $err -Raw) }
        }
        $r = & $feed $wt 'Bash' 'git commit -m a'
        Check 'AC1 stdin JSON (Bash): exit 2 and hand-back message' ($r.Code -eq 2 -and $r.Err -match 'hand back to the coordinator')
        $r = & $feed $wt 'PowerShell' "git -C $root merge b"
        Check 'AC1 stdin JSON (PowerShell, -C root): exit 2' ($r.Code -eq 2)
        $r = & $feed $root 'Bash' 'git commit -m a'
        Check 'AC2 stdin JSON main checkout: exit 0' ($r.Code -eq 0)
    } finally { Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue }
    if ($fails) { Write-Host "SELF-TEST FAILED: $fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'; exit 0
}

# A hook error must not block every tool call: bad input lets the call run.
try { $in = [Console]::In.ReadToEnd() | ConvertFrom-Json } catch { exit 0 }
$reason = Test-WriterGit "$($in.cwd)" "$($in.tool_input.command)"
if ($reason) { [Console]::Error.WriteLine($reason); exit 2 }
exit 0
