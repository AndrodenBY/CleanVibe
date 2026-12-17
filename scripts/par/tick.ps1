# par tick (CV-PAR-17): one read-only command per coordinator loop step. It prints one ordered action list.
# Usage: scripts/par.ps1 tick [-Sessions <file>] [-Capacity 5] [-Json]
#        scripts/par/tick.ps1 -SelfTest
# It runs 'par status', 'par next' and 'par sessions' (all read-only) and reads the ledger. It runs none of the calls it prints:
# only the coordinator runs them. It changes no branch, worktree, ledger, ticket file or session. Docs: docs/parallel-work/tick.md.
# Lines, in this order: SEND <session> "<failure text>", ASK <reason>, DONE <ticket> [-Approved], MERGE <ticket>,
# DELETE <ids>, CLEAN, START <brief as one JSON line>.
# Ledger fields (CV-PAR-15), all optional: state 'failed' or 'ready', 'rounds' (number, missing = 0), 'approval' (text), 'failure' (text).
# Exit codes: 0 ok (the list may be empty), 1 damaged ledger or sessions file or a sub-command failed (no action line), 2 bad usage.
param(
    [string]$Sessions,
    [int]$Capacity = 5,
    [switch]$Json,
    [string]$MainBranch = 'main',
    [string]$Root,          # repo to inspect (default: the repo of the current folder). Used by the self-test.
    [string]$Dir,           # ticket folder (default: <main checkout>/tickets). Used by the self-test.
    [string]$LedgerPath,    # ledger file (default: <main checkout>/.par/state.json). Used by the self-test.
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'common.ps1')

$script:MaxRounds = 2       # a ticket with this many hand-back rounds goes to the user

function Invoke-Git([string]$Dir, [string[]]$GitArgs) {
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = & git -C $Dir @GitArgs 2>&1 | ForEach-Object { "$_" }; $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $old }
    @{ Code = $code; Out = @($out) }
}

# Runs a sibling script in a new process. Returns @{ Code; Out }.
function Invoke-Par([string]$Script, [string[]]$ScriptArgs) {
    $psExe = (Get-Process -Id $PID).Path
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = @(& $psExe -NoProfile -File (Join-Path $PSScriptRoot $Script) @ScriptArgs 2>&1 | ForEach-Object { "$_" }); $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $old }
    @{ Code = $code; Out = $out }
}

function Get-Rounds($Entry) { $n = 0; if ($Entry -and $null -ne $Entry.rounds -and [int]::TryParse("$($Entry.rounds)", [ref]$n)) { return $n }; 0 }

function Get-Tick {
    $r = @{ Code = 0; Error = $null; Actions = @() }
    $fail = { param($c, $m) $r.Code = $c; $r.Error = $m; $r.Actions = @(); $r }
    $dir0 = if ($Root) { $Root } else { Get-RepoRoot -From (Get-Location).Path }
    $wl = Invoke-Git $dir0 @('worktree', 'list', '--porcelain')
    if ($wl.Code -ne 0 -or -not ($wl.Out | Where-Object { $_ -like 'worktree *' })) { return (& $fail 2 "Not a git repository: $dir0") }
    $mainPath = (@($wl.Out | Where-Object { $_ -like 'worktree *' })[0]).Substring(9)
    $lp = if ($LedgerPath) { $LedgerPath } else { Join-Path $mainPath '.par/state.json' }
    $led = Read-Ledger $lp
    if (-not $led.Ok) { return (& $fail 1 $led.Error) }
    $entries = $led.Entries
    $common = @('-Root', $mainPath, '-LedgerPath', $lp, '-MainBranch', $MainBranch)
    $sessArgs = @(); if ($Sessions) { $sessArgs = @('-Sessions', $Sessions) }

    $st = Invoke-Par 'status.ps1' ($common + $sessArgs)
    if ($st.Code -ne 0) { return (& $fail 1 ("par status failed (exit $($st.Code)): " + ($st.Out -join ' '))) }
    $nargs = $common + $sessArgs + @('-Json', '-Capacity', "$Capacity"); if ($Dir) { $nargs += @('-Dir', $Dir) }
    $nx = Invoke-Par 'next.ps1' $nargs
    if ($nx.Code -ne 0) { return (& $fail 1 ("par next failed (exit $($nx.Code)): " + ($nx.Out -join ' '))) }
    try { $next = ($nx.Out -join "`n") | ConvertFrom-Json -ErrorAction Stop } catch { return (& $fail 1 "par next printed no valid JSON: $($_.Exception.Message)") }
    $del = @()
    if (-not $led.Missing) {
        $se = Invoke-Par 'sessions.ps1' @('-Root', $mainPath, '-LedgerPath', $lp, '-MainBranch', $MainBranch)
        if ($se.Code -ne 0) { return (& $fail 1 ("par sessions failed (exit $($se.Code)): " + ($se.Out -join ' '))) }
        foreach ($l in $se.Out) { $m = [regex]::Match($l, '^DELETE\s+\S+\s+(\S+)'); if ($m.Success) { $del += $m.Groups[1].Value } }
    }

    $send = @(); $ask = @(); $done = @(); $merge = @(); $clean = @(); $start = @()
    $blocked = @{}                                   # tickets that wait for a hand-back or the user: no DONE or MERGE
    foreach ($k in $entries.Keys) {
        $e = $entries[$k]; $rounds = Get-Rounds $e
        if ($rounds -ge $script:MaxRounds) { $blocked[$k] = $true; $ask += "$k failed $rounds rounds; the user decides" }
        elseif ("$($e.state)" -eq 'failed') {
            $blocked[$k] = $true
            $txt = if ($e.failure) { "$($e.failure)" } else { 'The gates failed. Fix the failure, then run the gates again.' }
            $txt = ($txt -replace '\s+', ' ' -replace '"', "'").Trim()
            if ($e.session) { $send += "SEND $($e.session) ""$txt""" } else { $ask += "$k failed but has no session id" }
        }
    }
    $merged = @{}
    foreach ($line in $st.Out) {
        $m = [regex]::Match($line, '^(?<a>COMMIT|MERGE|REMOVE|ASK)\s+(?<b>\S+)\s+(?<t>\S+)\s+\S+(?: \([^)]*\))?\s+(?<r>.*)$')
        if (-not $m.Success) { continue }
        $a = $m.Groups['a'].Value; $t = $m.Groups['t'].Value; $reason = $m.Groups['r'].Value.Trim()
        if ($a -eq 'REMOVE') { $clean = @('CLEAN'); continue }
        if ($a -eq 'ASK') { $ask += "$($m.Groups['b'].Value): $reason"; continue }
        if ($t -eq '-') { $ask += "$($m.Groups['b'].Value): $a row has no ticket"; continue }
        if ($blocked[$t]) { continue }
        if ($a -eq 'COMMIT') { $done += $t } else { $merge += $t }
    }
    foreach ($k in $entries.Keys) { if ("$($entries[$k].state)" -eq 'ready' -and -not $blocked[$k]) { $merge += $k } }
    foreach ($b in @($next.Briefs)) { $start += "START $($b | ConvertTo-Json -Compress -Depth 4)" }

    $acts = @()
    foreach ($s in $send) { $acts += , @{ Action = 'SEND'; Line = $s } }
    foreach ($s in ($ask | Select-Object -Unique)) { $acts += , @{ Action = 'ASK'; Line = "ASK $s" } }
    foreach ($t in ($done | Select-Object -Unique)) { $acts += , @{ Action = 'DONE'; Line = "DONE $t$(if ($entries[$t] -and $entries[$t].approval) { ' -Approved' })" } }
    foreach ($t in ($merge | Select-Object -Unique)) { $acts += , @{ Action = 'MERGE'; Line = "MERGE $t" } }
    if ($del.Count) { $acts += , @{ Action = 'DELETE'; Line = "DELETE $($del -join ' ')" } }
    foreach ($c in $clean) { $acts += , @{ Action = 'CLEAN'; Line = $c } }
    foreach ($s in $start) { $acts += , @{ Action = 'START'; Line = $s } }
    $r.Actions = $acts
    $r
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-tick-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $psExe = (Get-Process -Id $PID).Path
    $repo = Join-Path $tmp 'repo'
    try {
        function G([string]$d, [string[]]$a) { $x = Invoke-Git $d (@('-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'commit.gpgsign=false') + $a); if ($x.Code -ne 0) { throw "git $($a -join ' '): $($x.Out -join ' ')" } }
        New-Item -ItemType Directory -Path $repo | Out-Null
        G $repo @('init', '-q', '-b', 'main'); G $repo @('commit', '-q', '--allow-empty', '-m', 'init')
        function Add-Wt([string]$name) { $p = Join-Path $tmp $name; G $repo @('worktree', 'add', '-q', '-b', "claude/$name", $p); $p }
        $wtReady = Add-Wt 't-cv-t-10-aaaaaa'; G $wtReady @('commit', '-q', '--allow-empty', '-m', 'ahead')   # ready, ahead of main
        $wtDirty = Add-Wt 't-cv-t-14-eeeeee'; Set-Content (Join-Path $wtDirty 'f.txt') 'x'                    # dirty, idle session
        G $repo @('branch', 'claude/t-cv-t-13-bbbbbb')                                                      # merged, idle session
        $td = Join-Path $tmp 'tickets'; New-Item -ItemType Directory -Path $td | Out-Null
        foreach ($k in 'CV-T-1', 'CV-T-2', 'CV-T-3') {
            Set-Content -LiteralPath (Join-Path $td "$k.md") "# $k - Title of $k`n`n| Field | Value |`n|---|---|`n| **Key** | $k |`n| **Priority** | Medium |`n| **Status** | To Do |`n| **Depends on** | none |`n| **Files** | ``$($k.ToLower()).go`` |`n"
        }
        $lp = Join-Path $tmp 'led/state.json'; $sp = Join-Path $tmp 'sessions.json'
        $S = { param($id, $state, $br) [ordered]@{ id = $id; state = $state; branch = "claude/$br"; folder = (Join-Path $tmp $br) } }
        Set-Content $sp (ConvertTo-Json -InputObject @((& $S 's10' 'idle' 't-cv-t-10-aaaaaa'), (& $S 's14' 'idle' 't-cv-t-14-eeeeee'), (& $S 's13' 'idle' 't-cv-t-13-bbbbbb')))
        $ent = [ordered]@{
            'CV-T-10' = @{ session = 's10'; branch = 'claude/t-cv-t-10-aaaaaa'; worktree = $wtReady; state = 'ready' }
            'CV-T-11' = @{ session = 's11'; state = 'failed'; rounds = 1; failure = 'go vet failed: x.go:3' }
            'CV-T-12' = @{ session = 's12'; state = 'failed'; rounds = 2; failure = 'again' }
            'CV-T-13' = @{ session = 's13'; branch = 'claude/t-cv-t-13-bbbbbb'; state = 'merged' }
            'CV-T-14' = @{ session = 's14'; branch = 'claude/t-cv-t-14-eeeeee'; worktree = $wtDirty; state = 'working'; approval = 'I approve wave 3' }
        }
        Write-Ledger -Entries $ent -Path $lp
        function Run([string[]]$extra) { $script:o = & $psExe -NoProfile -File $PSCommandPath -Root $repo -Dir $td -LedgerPath $lp @extra 2>&1 | Out-String; $script:code = $LASTEXITCODE; $script:lines = @($script:o -split "`r?`n" | Where-Object { $_ }) }
        function Idx($re) { for ($i = 0; $i -lt $script:lines.Count; $i++) { if ($script:lines[$i] -match $re) { return $i } }; -1 }
        function Count($re) { @($script:lines | Where-Object { $_ -match $re }).Count }
        function Snapshot { (Get-FileHash $lp).Hash + '|' + (Get-FileHash $sp).Hash + '|' + (@(Get-ChildItem $td | ForEach-Object { (Get-FileHash $_.FullName).Hash }) -join '') + '|' + ((Invoke-Git $repo @('branch', '-a', '-v')).Out -join ';') + '|' + ((Invoke-Git $repo @('worktree', 'list', '--porcelain')).Out -join ';') + '|' + ((Invoke-Git $repo @('status', '--short')).Out -join ';') + '|' + (Test-Path (Join-Path $wtDirty 'f.txt')) }
        $before = Snapshot
        Run @('-Sessions', $sp, '-Capacity', '3')
        Check 'exit 0' ($code -eq 0)
        Check 'AC1 ready ticket has one MERGE line' ((Count '^MERGE CV-T-10$') -eq 1)
        Check 'AC2 one working, capacity 3: two START lines with briefs' ((Count '^START \{') -eq 2 -and $o -match '"branch_name":"t-cv-t-\d"' -and $o -match '"prompt":"Implement ticket CV-T-1')
        Check 'AC3 failed ticket, rounds 1: SEND with failure text' ((Count '^SEND s11 "go vet failed: x\.go:3"$') -eq 1)
        Check 'AC4 rounds 2: ASK line, no SEND' ((Count '^ASK CV-T-12 ') -eq 1 -and (Count '^SEND s12') -eq 0)
        Check 'AC5 DELETE before CLEAN' ((Idx '^DELETE s13$') -ge 0 -and (Idx '^DELETE') -lt (Idx '^CLEAN$') -and (Idx '^CLEAN$') -ge 0)
        Check 'dirty ticket with approval: DONE -Approved' ((Count '^DONE CV-T-14 -Approved$') -eq 1)
        Check 'order: SEND, ASK, DONE, MERGE, DELETE, CLEAN, START' ((Idx '^SEND') -lt (Idx '^ASK') -and (Idx '^ASK') -lt (Idx '^DONE') -and (Idx '^DONE') -lt (Idx '^MERGE') -and (Idx '^MERGE') -lt (Idx '^DELETE') -and (Idx '^CLEAN') -lt (Idx '^START'))
        Run @('-Sessions', $sp, '-Capacity', '3', '-Json')
        $j = $null; try { $j = $o | ConvertFrom-Json } catch { }
        Check '-Json is valid with an action list' ($j -and @($j.actions).Count -ge 7 -and $j.actions[0].action -eq 'SEND')
        # AC6 damaged files: no action line, non-zero
        $pat = '(?m)^(SEND|ASK|DONE|MERGE|DELETE|CLEAN|START)\b'
        Set-Content $sp '{ not json' ; $spBad = Get-Content $sp -Raw
        Run @('-Sessions', $sp)
        Check 'AC6 damaged sessions file: message, no action line, non-zero' ($code -ne 0 -and $o -match 'damaged' -and $o -notmatch $pat)
        Check 'AC6 damaged sessions file is not changed' ((Get-Content $sp -Raw) -eq $spBad)
        $good = Get-Content $lp -Raw; Set-Content $lp '{ not json'
        Run @()
        Check 'AC6 damaged ledger: message, no action line, non-zero' ($code -ne 0 -and $o -match 'damaged' -and $o -notmatch $pat)
        Check 'AC6 damaged ledger is not changed' ((Get-Content $lp -Raw) -match 'not json')
        Set-Content $lp $good -NoNewline
        # AC7 nothing changed (the test rewrote the sessions file, so restore it and take a new snapshot)
        Set-Content $sp (ConvertTo-Json -InputObject @((& $S 's10' 'idle' 't-cv-t-10-aaaaaa'), (& $S 's14' 'idle' 't-cv-t-14-eeeeee'), (& $S 's13' 'idle' 't-cv-t-13-bbbbbb')))
        $before = Snapshot
        Run @('-Sessions', $sp); Run @(); Run @('-Json', '-Sessions', $sp)
        Check 'AC7 no change to ledger, sessions file, tickets, branches, worktrees, files' ($before -eq (Snapshot))
    } finally {
        $null = & git -C $repo worktree prune 2>&1
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }
$res = Get-Tick
if ($res.Error) { Write-Host $res.Error; if ($res.Code -eq 1) { Write-Host 'No action line is printed. Fix the problem first.' } }
elseif ($Json) { ([ordered]@{ actions = @($res.Actions | ForEach-Object { [ordered]@{ action = $_.Action; line = $_.Line } }) } | ConvertTo-Json -Depth 4) }
else { foreach ($a in $res.Actions) { [Console]::Out.WriteLine($a.Line) } }   # not Write-Host: it wraps long lines
exit $res.Code
