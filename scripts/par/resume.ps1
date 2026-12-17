# par resume (CV-PAR-18): one page of state for a fresh coordinator after /handoff. It only reports.
# Usage: scripts/par.ps1 resume [-Sessions <file>] [-Capacity 5]
#        scripts/par/resume.ps1 -SelfTest
# Page: waves, approvals, ledger table (ticket, branch, session, state, rounds), open ASK items, the last 'par tick' list
# (run as a sub-process, read-only) and the sentence to paste into the new coordinator.
# Changes no branch, worktree, ledger, ticket file or session. Docs: docs/parallel-work/resume.md.
# Ledger fields (CV-PAR-15), all optional: 'rounds' (missing = 0), 'approval' (text), 'failure'.
# Exit codes: 0 ok, 1 damaged ledger or sessions file or 'par tick' failed (no table is printed), 2 bad usage.
param(
    [string]$Sessions,
    [int]$Capacity = 5,
    [string]$MainBranch = 'main',
    [string]$Root,          # repo to inspect (default: the repo of the current folder). Used by the self-test.
    [string]$Dir,           # ticket folder (default: <main checkout>/tickets). Used by the self-test.
    [string]$LedgerPath,    # ledger file (default: <main checkout>/.par/state.json). Used by the self-test.
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'common.ps1')

function Invoke-Git([string]$Dir, [string[]]$GitArgs) {
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = & git -C $Dir @GitArgs 2>&1 | ForEach-Object { "$_" }; $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $old }
    @{ Code = $code; Out = @($out) }
}

function Get-Rounds($Entry) { $n = 0; if ($Entry -and $null -ne $Entry.rounds -and [int]::TryParse("$($Entry.rounds)", [ref]$n)) { return $n }; 0 }
function Get-Val($Entry, [string]$Name) { if ($Entry.ContainsKey($Name) -and "$($Entry[$Name])".Trim()) { ("$($Entry[$Name])" -replace '\s+', ' ').Trim() } else { '-' } }

# Returns @{ Code; Error; Page } . Page is a list of lines, only when Code is 0.
function Get-Resume {
    $fail = { param($c, $m) @{ Code = $c; Error = $m; Page = @() } }
    $dir0 = if ($Root) { $Root } else { Get-RepoRoot -From (Get-Location).Path }
    $wl = Invoke-Git $dir0 @('worktree', 'list', '--porcelain')
    if ($wl.Code -ne 0 -or -not ($wl.Out | Where-Object { $_ -like 'worktree *' })) { return (& $fail 2 "Not a git repository: $dir0") }
    $mainPath = (@($wl.Out | Where-Object { $_ -like 'worktree *' })[0]).Substring(9)
    $lp = if ($LedgerPath) { $LedgerPath } else { Join-Path $mainPath '.par/state.json' }
    $led = Read-Ledger $lp
    if (-not $led.Ok) { return (& $fail 1 $led.Error) }
    $td = if ($Dir) { $Dir } else { Join-Path $mainPath 'tickets' }

    # last tick list: a sub-process, so a damaged sessions file or a failing sub-command stops the page too
    $targs = @('tick', '-Root', $mainPath, '-LedgerPath', $lp, '-MainBranch', $MainBranch, '-Capacity', "$Capacity", '-Dir', $td)
    if ($Sessions) { $targs += @('-Sessions', $Sessions) }
    $psExe = (Get-Process -Id $PID).Path
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $tick = @(& $psExe -NoProfile -File (Join-Path $PSScriptRoot 'tick.ps1') @($targs | Select-Object -Skip 1) 2>&1 | ForEach-Object { "$_" }); $tcode = $LASTEXITCODE }
    finally { $ErrorActionPreference = $old }
    if ($tcode -ne 0) { return (& $fail 1 ("par tick failed (exit $tcode): " + (($tick | Where-Object { $_ }) -join ' '))) }
    $tick = @($tick | Where-Object { $_ })

    $waveOf = @{}
    if (Test-Path -LiteralPath $td) {
        foreach ($f in Get-ChildItem -LiteralPath $td -Filter '*.md' | Where-Object { $_.BaseName -ne 'TEMPLATE' }) {
            $t = Read-Ticket $f.FullName
            if ($t.Key -and $null -ne $t.Wave) { $waveOf[$t.Key] = $t.Wave }
        }
    }
    $w = { param($k) if ($waveOf.ContainsKey($k)) { "$($waveOf[$k])" } else { '-' } }
    $E = $led.Entries
    $p = New-Object System.Collections.Generic.List[string]

    $p.Add('== Waves ==')
    $groups = $E.Keys | Group-Object { & $w $_ } | Sort-Object { if ($_.Name -eq '-') { [int]::MaxValue } else { [int]$_.Name } }
    foreach ($g in $groups) { $p.Add("Wave $($g.Name): " + (($g.Group | ForEach-Object { "$_ ($(Get-Val $E[$_] 'state'))" }) -join ', ')) }
    if (-not $E.Count) { $p.Add('(no ledger entries)') }

    $p.Add(''); $p.Add('== Approvals ==')
    $ap = @($E.Keys | Where-Object { (Get-Val $E[$_] 'approval') -ne '-' })
    foreach ($k in $ap) { $p.Add("$k (wave $(& $w $k)): $(Get-Val $E[$k] 'approval')") }
    if (-not $ap.Count) { $p.Add('(none)') }

    $p.Add(''); $p.Add('== Ledger ==')
    $fmt = '{0,-12} {1,-40} {2,-24} {3,-8} {4}'
    $p.Add(($fmt -f 'TICKET', 'BRANCH', 'SESSION', 'STATE', 'ROUNDS'))
    foreach ($k in $E.Keys) { $p.Add(($fmt -f $k, (Get-Val $E[$k] 'branch'), (Get-Val $E[$k] 'session'), (Get-Val $E[$k] 'state'), (Get-Rounds $E[$k]))) }

    $p.Add(''); $p.Add('== Open ASK items ==')
    $asks = @($tick | Where-Object { $_ -like 'ASK *' })
    foreach ($a in $asks) { $p.Add($a) }
    if (-not $asks.Count) { $p.Add('(none)') }

    $p.Add(''); $p.Add('== Last par tick ==')
    foreach ($l in $tick) { $p.Add($l) }
    if (-not $tick.Count) { $p.Add('(empty: nothing to do)') }

    $p.Add(''); $p.Add('== Paste into the new coordinator ==')
    $p.Add("You are the new coordinator. Read docs/parallel-work.md, docs/parallel-work/tick.md and docs/parallel-work/handback.md. State: $($E.Count) ledger entries, $($asks.Count) open ASK items. Run scripts/par.ps1 resume, tell the user the state, then run the loop only when the user says 'run the loop'.")
    @{ Code = 0; Error = $null; Page = $p.ToArray() }
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-resume-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $psExe = (Get-Process -Id $PID).Path
    $repo = Join-Path $tmp 'repo'
    try {
        function G([string]$d, [string[]]$a) { $x = Invoke-Git $d (@('-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'commit.gpgsign=false') + $a); if ($x.Code -ne 0) { throw "git $($a -join ' '): $($x.Out -join ' ')" } }
        New-Item -ItemType Directory -Path $repo | Out-Null
        G $repo @('init', '-q', '-b', 'main'); G $repo @('commit', '-q', '--allow-empty', '-m', 'init')
        $wt = Join-Path $tmp 't-cv-t-10-aaaaaa'; G $repo @('worktree', 'add', '-q', '-b', 'claude/t-cv-t-10-aaaaaa', $wt)
        $td = Join-Path $tmp 'tickets'; New-Item -ItemType Directory -Path $td | Out-Null
        foreach ($k in 'CV-T-10', 'CV-T-11', 'CV-T-12') {
            $wave = if ($k -eq 'CV-T-12') { 3 } else { 2 }
            Set-Content -LiteralPath (Join-Path $td "$k.md") "# $k - Title`n`n| Field | Value |`n|---|---|`n| **Key** | $k |`n| **Priority** | Medium |`n| **Status** | To Do |`n| **Depends on** | none |`n| **Files** | ``$($k.ToLower()).go`` |`n| **Wave** | $wave |`n"
        }
        $lp = Join-Path $tmp 'led/state.json'; $sp = Join-Path $tmp 'sessions.json'
        Set-Content $sp (ConvertTo-Json -InputObject @([ordered]@{ id = 's10'; state = 'idle'; branch = 'claude/t-cv-t-10-aaaaaa'; folder = $wt }))
        Write-Ledger -Path $lp -Entries ([ordered]@{
            'CV-T-10' = @{ session = 's10'; branch = 'claude/t-cv-t-10-aaaaaa'; worktree = $wt; state = 'ready'; approval = '2026-12-16 I approve par done auto-commit for wave 2' }
            'CV-T-11' = @{ session = 's11'; branch = 'claude/t-cv-t-11-bbbbbb'; state = 'failed'; rounds = 2; failure = 'x' }
            'CV-T-12' = @{ state = 'planned' }
        })
        function Run([string[]]$extra) { $script:o = & $psExe -NoProfile -File $PSCommandPath -Root $repo -Dir $td -LedgerPath $lp @extra 2>&1 | Out-String; $script:code = $LASTEXITCODE }
        function Snapshot { (Get-FileHash $lp).Hash + '|' + (Get-FileHash $sp).Hash + '|' + (@(Get-ChildItem $td | ForEach-Object { (Get-FileHash $_.FullName).Hash }) -join '') + '|' + ((Invoke-Git $repo @('branch', '-a', '-v')).Out -join ';') + '|' + ((Invoke-Git $repo @('worktree', 'list', '--porcelain')).Out -join ';') + '|' + ((Invoke-Git $repo @('status', '--short')).Out -join ';') }
        $before = Snapshot
        Run @('-Sessions', $sp)
        Check 'exit 0' ($code -eq 0)
        Check 'AC1 every entry is listed with state and rounds' ($o -match '(?m)^CV-T-10\s+\S+\s+s10\s+ready\s+0\s*$' -and $o -match '(?m)^CV-T-11\s+\S+\s+s11\s+failed\s+2\s*$' -and $o -match '(?m)^CV-T-12\s+-\s+-\s+planned\s+0\s*$')
        Check 'AC2 approval shows wave and text' ($o -match 'CV-T-10 \(wave 2\): 2026-12-16 I approve par done auto-commit for wave 2')
        Check 'waves are grouped' ($o -match 'Wave 2: CV-T-10 \(ready\), CV-T-11 \(failed\)' -and $o -match 'Wave 3: CV-T-12')
        Check 'ASK item and last tick list are printed' ($o -match '(?m)^ASK CV-T-11 failed 2 rounds' -and $o -match '(?m)^MERGE CV-T-10\r?$')
        Check 'handoff sentence is printed' ($o -match 'You are the new coordinator')
        Run @('-Sessions', (Join-Path $tmp 'missing.json'))
        Check 'damaged sessions file: exit 1, no table' ($code -eq 1 -and $o -match 'damaged' -and $o -notmatch 'TICKET')
        $good = Get-Content $lp -Raw; Set-Content $lp '{ not json'
        Run @('-Sessions', $sp)
        Check 'AC3 damaged ledger: exit 1, reason, no table' ($code -eq 1 -and $o -match 'damaged' -and $o -notmatch 'TICKET|== Ledger')
        Check 'AC3 damaged ledger is not changed' ((Get-Content $lp -Raw) -match 'not json')
        Set-Content $lp $good -NoNewline
        $before = Snapshot
        Run @('-Sessions', $sp); Run @()
        Check 'AC4 no change to ledger, sessions file, tickets, branches, worktrees, files' ($before -eq (Snapshot))
    } finally {
        $null = & git -C $repo worktree prune 2>&1
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }
$res = Get-Resume
if ($res.Error) { Write-Host $res.Error; if ($res.Code -eq 1) { Write-Host 'No table is printed. Fix the problem first.' } }
else { foreach ($l in $res.Page) { [Console]::Out.WriteLine($l) } }
exit $res.Code
