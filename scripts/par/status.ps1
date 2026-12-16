# par status (CV-PAR-11): one report that gives every worktree and branch one action. It only reports.
# Usage: scripts/par.ps1 status [-Sessions <file>] [-MainBranch main]
#        scripts/par.ps1 status -SelfTest
# Sources: git (worktrees, status, commits ahead of main, merged), the ledger (.par/state.json) and the optional
# sessions file. A script cannot read the app's session list: the coordinator saves the list call's JSON to a file.
# Sessions file: a JSON array (or an object with a 'sessions' array) of records with id, state, branch, folder.
# Without -Sessions the session column is "unknown". Changes no branch, worktree, ledger, ticket file or session.
# Actions: WORKING, COMMIT, MERGE, REMOVE, ASK (see docs/parallel-work/status.md).
# Exit codes: 0 ok, 1 damaged ledger or sessions file (no action rows are printed), 2 bad usage.
param(
    [string]$Sessions,
    [string]$MainBranch = 'main',
    [string]$Root,          # repo to inspect (default: the repo of the current folder). Used by the self-test.
    [string]$LedgerPath,    # ledger file (default: <main checkout>/.par/state.json). Used by the self-test.
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'common.ps1')

# Runs git in a folder. Returns @{ Code; Out }. Never throws on a non-zero exit. Callers pass read-only commands only.
function Invoke-Git([string]$Dir, [string[]]$GitArgs) {
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = & git -C $Dir @GitArgs 2>&1 | ForEach-Object { "$_" }; $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $old }
    @{ Code = $code; Out = @($out) }
}

function Get-NormPath([string]$p) {
    if (-not $p) { return '' }
    try { $p = [IO.Path]::GetFullPath($p) } catch { }
    ($p -replace '\\', '/').TrimEnd('/').ToLowerInvariant()
}

# Reads the sessions file. Returns @{ Ok; Error; List } (List: hashtables with Id, State, Branch, Folder).
function Read-SessionsFile([string]$Path) {
    $r = @{ Ok = $true; Error = $null; List = @() }
    try {
        if (-not (Test-Path -LiteralPath $Path)) { throw 'file not found' }
        $o = Get-Content -LiteralPath $Path -Raw | ConvertFrom-Json -ErrorAction Stop
        if ($o -and $o.PSObject.Properties['sessions']) { $o = $o.sessions }
        if ($null -eq $o) { throw 'no session records' }
        foreach ($s in @($o)) {
            if ($s -isnot [pscustomobject] -or -not $s.id) { throw "a record has no 'id'" }
            $r.List += , @{ Id = "$($s.id)"; State = "$($s.state)"; Branch = "$($s.branch)"; Folder = "$($s.folder)" }
        }
    } catch { $r.Ok = $false; $r.Error = "sessions file '$Path' is damaged: $($_.Exception.Message)" }
    $r
}

# Ticket key of a branch: from its name, else from a ledger entry that lists the branch.
function Get-RowTicket([string]$Branch, $Entries) {
    $k = (Get-BranchInfo $Branch).Key
    if ($k) { return $k }
    foreach ($t in $Entries.Keys) { if ($Branch -and "$($Entries[$t].branch)" -eq $Branch) { return $t } }
    $null
}

function Get-StatusRows([string]$MainPath, $Ledger, $SessionList, [bool]$HaveSessions, [string]$Main) {
    $wl = Invoke-Git $MainPath @('worktree', 'list', '--porcelain')
    $trees = @(); $cur = $null
    foreach ($line in @($wl.Out) + @('')) {
        if ($line -eq '') { if ($cur) { $trees += , $cur; $cur = $null }; continue }
        if ($line -like 'worktree *') { $cur = @{ Path = $line.Substring(9); Branch = $null; Detached = $false }; continue }
        if (-not $cur) { continue }
        if ($line -like 'branch refs/heads/*') { $cur.Branch = $line.Substring(18) } elseif ($line -eq 'detached') { $cur.Detached = $true }
    }
    $targets = @()                                   # one per non-main worktree, then one per branch with no worktree
    $withTree = @{}
    foreach ($t in $trees) { if ($t.Branch) { $withTree[$t.Branch] = $true } }
    foreach ($t in @($trees | Select-Object -Skip 1)) { $targets += , @{ Path = $t.Path; Branch = $t.Branch; Detached = $t.Detached } }
    foreach ($b in (Invoke-Git $MainPath @('for-each-ref', '--format=%(refname:short)', 'refs/heads')).Out) {
        if ($b -and $b -ne $Main -and -not $withTree[$b]) { $targets += , @{ Path = $null; Branch = $b; Detached = $false } }
    }
    # session id -> ticket key, to find a ticket with two sessions
    $tickets = @{}
    foreach ($s in $SessionList) {
        $k = Get-RowTicket $s.Branch $Ledger.Entries
        if ($k) { if (-not $tickets[$k]) { $tickets[$k] = @{} }; $tickets[$k][$s.Id] = $true }
    }
    $rows = @()
    foreach ($t in $targets) {
        $row = [ordered]@{ Action = 'ASK'; Branch = $(if ($t.Branch) { $t.Branch } else { '(detached)' }); Ticket = '-'; Session = 'unknown'; State = ''; Reason = '' }
        $ticket = Get-RowTicket $t.Branch $Ledger.Entries
        if ($ticket) { $row.Ticket = $ticket }
        $entry = $null
        foreach ($k in $Ledger.Entries.Keys) {
            $e = $Ledger.Entries[$k]
            if (($t.Branch -and "$($e.branch)" -eq $t.Branch) -or ($t.Path -and $e.worktree -and (Get-NormPath "$($e.worktree)") -eq (Get-NormPath $t.Path))) { $entry = $e; if (-not $ticket) { $row.Ticket = $k }; break }
        }
        $sess = $null                                # matched session record (by branch or folder)
        if ($HaveSessions) {
            $row.Session = 'none'
            foreach ($s in $SessionList) {
                if (($t.Branch -and $s.Branch -eq $t.Branch) -or ($t.Path -and $s.Folder -and (Get-NormPath $s.Folder) -eq (Get-NormPath $t.Path))) { $sess = $s; break }
            }
            if ($sess) { $row.Session = $sess.Id; $row.State = $sess.State }
        }
        $dirty = 0; $ahead = 0; $merged = $false; $known = $true
        if ($t.Path) {
            $st = Invoke-Git $t.Path @('status', '--porcelain', '--untracked-files=all')
            if ($st.Code -ne 0) { $known = $false } else { $dirty = @($st.Out | Where-Object { $_ }).Count }
        }
        if ($t.Branch) {
            $cnt = Invoke-Git $MainPath @('rev-list', '--count', "refs/heads/$Main..refs/heads/$($t.Branch)")
            if ($cnt.Code -eq 0) { $ahead = [int]$cnt.Out[0]; $merged = ($ahead -eq 0) } else { $known = $false }
        }
        $isWorking = $sess -and $sess.State -ieq 'working'
        $ledgerWorking = (-not $sess) -and (-not $HaveSessions) -and $entry -and "$($entry.state)" -eq 'working'
        $set = { param($a, $r) $row.Action = $a; $row.Reason = $r }
        if ($ticket -and $tickets[$ticket] -and $tickets[$ticket].Count -gt 1) { & $set 'ASK' 'duplicate session for the ticket' }
        elseif ($t.Detached -or -not $t.Branch) { & $set 'ASK' 'detached HEAD' }
        elseif ($isWorking -or $ledgerWorking) { & $set 'WORKING' $(if ($isWorking) { 'session is working' } else { 'ledger state is working' }) }
        elseif (-not (Get-BranchInfo $t.Branch).Known) { & $set 'ASK' 'unknown branch name' }
        elseif (-not $known) { & $set 'ASK' 'git state unknown' }
        elseif ($dirty -gt 0) {
            if ($sess) { & $set 'COMMIT' "$dirty uncommitted file(s), session is not working" } else { & $set 'ASK' "$dirty uncommitted file(s), no known session" }
        } elseif ($ahead -gt 0) {
            if ($sess) { & $set 'MERGE' "$ahead commit(s) ahead of $Main, clean, session is not working" } else { & $set 'ASK' "$ahead commit(s) ahead of $Main, no known session" }
        } elseif ($HaveSessions) { & $set 'REMOVE' "merged into $Main, clean, session $(if ($sess) { 'idle' } else { 'gone' })" }
        else { & $set 'ASK' "merged into $Main, clean, session unknown" }
        $rows += , $row
    }
    $rows
}

function Invoke-Status {
    $dir = if ($Root) { $Root } else { Get-RepoRoot -From (Get-Location).Path }
    $wl = Invoke-Git $dir @('worktree', 'list', '--porcelain')
    if ($wl.Code -ne 0 -or -not ($wl.Out | Where-Object { $_ -like 'worktree *' })) { Write-Host "Not a git repository: $dir"; return 2 }
    $mainPath = (@($wl.Out | Where-Object { $_ -like 'worktree *' })[0]).Substring(9)
    $path = if ($LedgerPath) { $LedgerPath } else { Join-Path $mainPath '.par/state.json' }
    $l = Read-Ledger $path
    if (-not $l.Ok) { Write-Host $l.Error; Write-Host 'No action rows are printed. Fix or remove the ledger first.'; return 1 }
    $list = @()
    if ($Sessions) {
        $sf = Read-SessionsFile $Sessions
        if (-not $sf.Ok) { Write-Host $sf.Error; Write-Host 'No action rows are printed. Fix the sessions file first.'; return 1 }
        $list = $sf.List
    }
    $rows = @(Get-StatusRows $mainPath $l $list ([bool]$Sessions) $MainBranch)
    $fmt = '{0,-8} {1,-40} {2,-11} {3,-40} {4}'
    Write-Host ($fmt -f 'ACTION', 'BRANCH', 'TICKET', 'SESSION', 'REASON')
    foreach ($r in $rows) {
        $s = if ($r.State) { "$($r.Session) ($($r.State))" } else { $r.Session }
        Write-Host ($fmt -f $r.Action, $r.Branch, $r.Ticket, $s, $r.Reason)
    }
    Write-Host ''
    foreach ($a in 'WORKING', 'COMMIT', 'MERGE', 'REMOVE', 'ASK') { Write-Host ('{0,-8} {1}' -f $a, @($rows | Where-Object { $_.Action -eq $a }).Count) }
    return 0
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-status-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $psExe = (Get-Process -Id $PID).Path
    $repo = Join-Path $tmp 'repo'
    try {
        $lp = Join-Path $tmp 'led/state.json'; $sp = Join-Path $tmp 'sessions.json'
        function G([string]$d, [string[]]$a) { $x = Invoke-Git $d (@('-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'commit.gpgsign=false') + $a); if ($x.Code -ne 0) { throw "git $($a -join ' '): $($x.Out -join ' ')" } }
        New-Item -ItemType Directory -Path $repo | Out-Null
        G $repo @('init', '-q', '-b', 'main'); G $repo @('commit', '-q', '--allow-empty', '-m', 'init')
        function Add-Wt([string]$name) { $p = Join-Path $tmp $name; G $repo @('worktree', 'add', '-q', '-b', "claude/$name", $p); $p }
        $null = Add-Wt 't-cv-t-1-aaaaaa'                                                          # merged, clean
        $wtDirty = Add-Wt 't-cv-t-2-bbbbbb'; Set-Content (Join-Path $wtDirty 'f.txt') 'x'         # dirty
        $wtAhead = Add-Wt 't-cv-t-3-cccccc'; G $wtAhead @('commit', '-q', '--allow-empty', '-m', 'x')   # ahead
        $wtDet = Add-Wt 't-cv-t-4-dddddd'; G $wtDet @('checkout', '-q', '--detach')               # detached
        $null = Add-Wt 't-cv-t-5-eeeeee'                                                          # working session
        G $repo @('branch', 'claude/t-cv-t-6-ffffff')                                             # branch only, merged
        $wtDup1 = Add-Wt 't-cv-t-7-aaaaa1'; $null = Add-Wt 't-cv-t-7-aaaaa2'                      # two sessions, one ticket
        $null = Add-Wt 'old-random-name'                                                          # unknown name
        $S = { param($id, $state, $br) [ordered]@{ id = $id; state = $state; branch = "claude/$br"; folder = (Join-Path $tmp $br) } }
        $recs = @(
            (& $S 's_dirty' 'idle' 't-cv-t-2-bbbbbb'), (& $S 's_ahead' 'unread' 't-cv-t-3-cccccc'), (& $S 's_work' 'working' 't-cv-t-5-eeeeee'),
            (& $S 's_dup1' 'idle' 't-cv-t-7-aaaaa1'), (& $S 's_dup2' 'idle' 't-cv-t-7-aaaaa2'))
        Set-Content $sp (ConvertTo-Json -InputObject $recs)
        Write-Ledger -Entries ([ordered]@{ 'CV-T-5' = @{ session = 's_work'; branch = 'claude/t-cv-t-5-eeeeee'; state = 'working' } }) -Path $lp
        function Snapshot { (Get-FileHash $lp).Hash + '|' + (Get-FileHash $sp).Hash + '|' + ((Invoke-Git $repo @('branch', '-a', '-v')).Out -join ';') + '|' + ((Invoke-Git $repo @('worktree', 'list', '--porcelain')).Out -join ';') + '|' + (Test-Path (Join-Path $wtDirty 'f.txt')) + '|' + ((Invoke-Git $repo @('status', '--short')).Out -join ';') }
        function Run([string[]]$extra) { $script:o = & $psExe -NoProfile -File $PSCommandPath -Root $repo -LedgerPath $lp @extra 2>&1 | Out-String; $script:code = $LASTEXITCODE; $script:lines = @($script:o -split "`r?`n") }
        function Row($b) { @($script:lines | Where-Object { $_ -match [regex]::Escape($b) })[0] }
        $before = Snapshot
        Run @('-Sessions', $sp)
        Check 'AC1 merged clean worktree is REMOVE' ((Row 't-cv-t-1-aaaaaa') -match '^REMOVE')
        Check 'AC1 dirty worktree is COMMIT' ((Row 't-cv-t-2-bbbbbb') -match '^COMMIT')
        Check 'AC1 branch ahead of main is MERGE' ((Row 't-cv-t-3-cccccc') -match '^MERGE')
        Check 'AC1 detached worktree is ASK' ((Row '(detached)') -match '^ASK.*detached' -or (Row 't-cv-t-4-dddddd') -match '^ASK')
        Check 'AC1 working session is WORKING' ((Row 't-cv-t-5-eeeeee') -match '^WORKING')
        Check 'AC1 branch without worktree, merged, is REMOVE' ((Row 't-cv-t-6-ffffff') -match '^REMOVE')
        Check 'unknown branch name is ASK' ((Row 'old-random-name') -match '^ASK.*unknown branch name')
        Check 'AC2 row shows session id and state' ((Row 't-cv-t-2-bbbbbb') -match 's_dirty \(idle\)' -and (Row 't-cv-t-3-cccccc') -match 's_ahead \(unread\)')
        Check 'AC5 duplicate sessions: both rows ASK with reason' ((Row 't-cv-t-7-aaaaa1') -match '^ASK.*duplicate session for the ticket' -and (Row 't-cv-t-7-aaaaa2') -match '^ASK.*duplicate session for the ticket')
        Check 'exit 0 and summary counts' ($code -eq 0 -and $o -match '(?m)^WORKING\s+1' -and $o -match '(?m)^COMMIT\s+1' -and $o -match '(?m)^MERGE\s+1')
        # AC2 match by folder when the branch is missing in the record
        $r2 = @([ordered]@{ id = 's_byfolder'; state = 'idle'; folder = $wtDirty })
        Set-Content $sp (ConvertTo-Json -InputObject $r2 -Depth 3)
        Run @('-Sessions', $sp)
        Check 'AC2 match by folder' ((Row 't-cv-t-2-bbbbbb') -match '^COMMIT.*s_byfolder')
        # AC3 no sessions file
        Run @()
        Check 'AC3 no file: exit 0, session unknown' ($code -eq 0 -and (Row 't-cv-t-2-bbbbbb') -match 'unknown')
        Check 'AC3 no file: dirty and ahead rows are ASK' ((Row 't-cv-t-2-bbbbbb') -match '^ASK' -and (Row 't-cv-t-3-cccccc') -match '^ASK')
        Check 'AC3 no file: merged clean row is ASK, not REMOVE' ((Row 't-cv-t-1-aaaaaa') -match '^ASK')
        # AC4 damaged sessions file, damaged ledger
        $sp2 = Join-Path $tmp 'bad.json'; Set-Content $sp2 '{ not json'
        Run @('-Sessions', $sp2)
        Check 'AC4 damaged sessions file: message, no rows, non-zero' ($code -ne 0 -and $o -match 'damaged' -and $o -notmatch '(?m)^(WORKING|COMMIT|MERGE|REMOVE|ASK)\s')
        Run @('-Sessions', (Join-Path $tmp 'missing.json'))
        Check 'AC4 missing sessions file is an error' ($code -ne 0 -and $o -match 'damaged')
        $lpGood = Get-Content $lp -Raw; Set-Content $lp '{ not json'
        Run @()
        Check 'AC4 damaged ledger: message, no rows, non-zero' ($code -ne 0 -and $o -match 'damaged' -and $o -notmatch '(?m)^(WORKING|COMMIT|MERGE|REMOVE|ASK)\s')
        Check 'AC4 damaged ledger is not changed' ((Get-Content $lp -Raw) -match 'not json')
        Set-Content $lp $lpGood -NoNewline
        # AC6 nothing changed (sessions file was rewritten by the test itself, so restore it first)
        Set-Content $sp (ConvertTo-Json -InputObject $recs); $before = Snapshot
        Run @('-Sessions', $sp); Run @()
        Check 'AC6 no change to ledger, sessions file, branches, worktrees, files' ($before -eq (Snapshot))
    } finally {
        $null = & git -C $repo worktree prune 2>&1
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }
exit (Invoke-Status)
