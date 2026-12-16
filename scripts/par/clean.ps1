# par clean (CV-PAR-4): remove finished worktrees and their merged branches, and nothing else.
# Usage: scripts/par.ps1 clean [-Apply] [-MainBranch main]
#        scripts/par.ps1 clean -SelfTest
# Default is a dry run: it prints a table and changes nothing.
# -Apply removes only rows marked REMOVE (git worktree remove, never --force; git branch -d, never -D),
# runs git worktree prune, and deletes the branch of a pruned (hand-deleted) folder only if it is merged.
# Never pushes. Never touches remote branches, tags or stashes. Works in Windows PowerShell 5.1 and 7.
param(
    [switch]$Apply,
    [string]$MainBranch = 'main',
    [string]$Root,          # repo to inspect (default: the repo of the current folder, else this script's repo). Used by the self-test.
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'common.ps1')

function Invoke-Git {
    # Runs git in a folder. Returns @{ Code; Out (string[]) }. Never throws on a non-zero exit.
    param([Parameter(Mandatory)][string]$Dir, [Parameter(Mandatory)][string[]]$GitArgs)
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try {
        $out = & git -C $Dir @GitArgs 2>&1 | ForEach-Object { "$_" }
        $code = $LASTEXITCODE
    } finally { $ErrorActionPreference = $old }
    @{ Code = $code; Out = @($out) }
}

function Get-NormPath([string]$p) {
    if (-not $p) { return '' }
    try { $p = [IO.Path]::GetFullPath($p) } catch { }
    ($p -replace '\\', '/').TrimEnd('/').ToLowerInvariant()
}

function Get-WorktreeEntries {
    # Parses git worktree list --porcelain. The first entry is the main checkout.
    param([Parameter(Mandatory)][string]$Dir)
    $r = Invoke-Git $Dir @('worktree', 'list', '--porcelain')
    if ($r.Code -ne 0) { throw "git worktree list failed: $($r.Out -join ' ')" }
    $list = @(); $cur = $null
    foreach ($line in @($r.Out) + @('')) {
        if ($line -eq '') { if ($cur) { $list += , $cur; $cur = $null }; continue }
        if ($line -like 'worktree *') { $cur = @{ Path = $line.Substring(9); Branch = $null; Detached = $false; Locked = $false; Prunable = $false; Bare = $false }; continue }
        if (-not $cur) { continue }
        if ($line -like 'branch refs/heads/*') { $cur.Branch = $line.Substring(18) }
        elseif ($line -eq 'detached') { $cur.Detached = $true }
        elseif ($line -eq 'bare') { $cur.Bare = $true }
        elseif ($line -eq 'locked' -or $line -like 'locked *') { $cur.Locked = $true }
        elseif ($line -eq 'prunable' -or $line -like 'prunable *') { $cur.Prunable = $true }
    }
    , $list
}

function Get-MergedState {
    # 'yes' | 'no' | 'unknown' for: branch is an ancestor of the main branch.
    param([string]$Dir, [string]$Branch, [string]$Main)
    $r = Invoke-Git $Dir @('merge-base', '--is-ancestor', "refs/heads/$Branch", "refs/heads/$Main")
    if ($r.Code -eq 0) { return 'yes' }
    if ($r.Code -eq 1) { return 'no' }
    'unknown'
}

function Get-WorkingSet {
    # Returns @{ Ok; Error; Paths (normalized); Branches } for ledger entries with state 'working'.
    param([string[]]$LedgerPaths, [string]$MainPath)
    $res = @{ Ok = $true; Error = $null; Paths = @{}; Branches = @{} }
    foreach ($lp in ($LedgerPaths | Select-Object -Unique)) {
        $l = Read-Ledger -Path $lp
        if (-not $l.Ok) { $res.Ok = $false; $res.Error = $l.Error; continue }
        foreach ($k in $l.Entries.Keys) {
            $e = $l.Entries[$k]
            if ("$($e.state)" -ne 'working') { continue }
            if ($e.worktree) {
                $wt = "$($e.worktree)"
                if (-not [IO.Path]::IsPathRooted($wt)) { $wt = Join-Path $MainPath $wt }
                $res.Paths[(Get-NormPath $wt)] = $k
            }
            if ($e.branch) { $res.Branches["$($e.branch)"] = $k }
        }
    }
    $res
}

function Get-CleanRows {
    # One row per linked worktree. Decision text: REMOVE, PRUNE, or KEEP, <why>. Reads only; changes nothing.
    param([string]$Dir, [string]$Main, [string[]]$ProtectPaths, $Working)
    $entries = Get-WorktreeEntries $Dir
    $mainPath = $entries[0].Path
    $protect = @($ProtectPaths | Where-Object { $_ } | ForEach-Object { Get-NormPath $_ })
    $rows = @()
    foreach ($e in ($entries | Select-Object -Skip 1)) {
        $np = Get-NormPath $e.Path
        $row = [pscustomobject]@{ Decision = ''; Branch = $(if ($e.Branch) { $e.Branch } else { '(detached)' }); Path = $e.Path; Reason = ''; Action = 'KEEP'; BranchName = $e.Branch }
        $set = { param($d, $reason, $act) $row.Decision = $d; $row.Reason = $reason; $row.Action = $act }
        $exists = Test-Path -LiteralPath $e.Path
        $merged = if ($e.Branch) { Get-MergedState $mainPath $e.Branch $Main } else { 'unknown' }
        $isWorking = $Working.Paths.ContainsKey($np) -or ($e.Branch -and $Working.Branches.ContainsKey($e.Branch))
        if ($protect -contains $np) { & $set 'KEEP, current' 'this is the worktree you run from' 'KEEP' }
        elseif ($e.Branch -eq $Main) { & $set 'KEEP, main' "branch $Main" 'KEEP' }
        elseif ($e.Bare) { & $set 'KEEP, unknown' 'bare entry' 'KEEP' }
        elseif ($isWorking) {
            if (-not $exists) { & $set 'PRUNE, keep branch' 'folder is gone, ledger says working' 'PRUNE' }
            else { & $set 'KEEP, working' 'ledger state is working' 'KEEP' }
        }
        elseif ($e.Locked) { & $set 'KEEP, locked' 'worktree is locked' 'KEEP' }
        elseif (-not $exists) {
            if ($e.Branch -and $merged -eq 'yes') { & $set 'PRUNE, delete branch' 'folder is gone, branch is merged' 'PRUNE'; $row | Add-Member DeleteBranch $true }
            else { & $set 'PRUNE, keep branch' "folder is gone, branch merge state: $merged" 'PRUNE' }
        }
        elseif (-not $e.Branch) { & $set 'KEEP, unknown' 'detached HEAD' 'KEEP' }
        elseif ($merged -eq 'no') { & $set 'KEEP, unmerged' "has commits that are not in $Main" 'KEEP' }
        elseif ($merged -ne 'yes') { & $set 'KEEP, unknown' 'cannot read merge state' 'KEEP' }
        else {
            $st = Invoke-Git $e.Path @('status', '--porcelain', '--untracked-files=all')
            if ($st.Code -ne 0) { & $set 'KEEP, unknown' 'cannot read tree state' 'KEEP' }
            elseif (@($st.Out | Where-Object { $_ }).Count -gt 0) { & $set 'KEEP, dirty' 'uncommitted or untracked files' 'KEEP' }
            else { & $set 'REMOVE' 'merged, clean' 'REMOVE' }
        }
        $rows += $row
    }
    , $rows
}

function Invoke-Clean {
    # Returns @{ Rows; Failures; Refused }. Prints actions with Write-Host.
    param([string]$Dir, [string]$Main, [bool]$DoApply, [string[]]$ProtectPaths)
    $res = @{ Rows = @(); Failures = 0; Refused = $null }
    if ((Invoke-Git $Dir @('rev-parse', '--verify', '--quiet', "refs/heads/$Main")).Code -ne 0) {
        $res.Refused = "Branch '$Main' does not exist."; return $res
    }
    $entries = Get-WorktreeEntries $Dir
    $mainPath = $entries[0].Path
    $ledgers = @((Join-Path $mainPath '.par/state.json'), (Join-Path (Get-RepoRoot -From $Dir) '.par/state.json'))
    $working = Get-WorkingSet $ledgers $mainPath
    if (-not $working.Ok) {
        # A damaged ledger hides 'working' sessions. The dry run still shows the table, -Apply stops.
        $res.Refused = $working.Error
    }
    $res.Rows = Get-CleanRows $Dir $Main $ProtectPaths $working
    if (-not $DoApply -or $res.Refused) { return $res }

    foreach ($row in $res.Rows) {
        if ($row.Action -ne 'REMOVE') { continue }
        # Look again right before the change: the tree may have changed since the table was built.
        $all = Get-CleanRows $Dir $Main $ProtectPaths $working
        $now = @($all | Where-Object { $_.Path -eq $row.Path })
        if ($now.Count -ne 1 -or $now[0].Action -ne 'REMOVE') {
            $why = if ($now.Count -eq 1) { $now[0].Decision } else { 'entry gone' }
            Write-Host "skip   $($row.Branch): state changed, now '$why'"; continue
        }
        $r = Invoke-Git $mainPath @('worktree', 'remove', $row.Path)
        if ($r.Code -ne 0) { Write-Host "FAILED worktree remove $($row.Path): $($r.Out -join ' ')"; $res.Failures++; continue }
        Write-Host "removed worktree $($row.Path)"
        $b = Invoke-Git $mainPath @('branch', '-d', $row.BranchName)
        if ($b.Code -ne 0) { Write-Host "FAILED branch -d $($row.BranchName): $($b.Out -join ' ')"; $res.Failures++ }
        else { Write-Host "deleted branch $($row.BranchName)" }
    }
    $p = Invoke-Git $mainPath @('worktree', 'prune')
    if ($p.Code -ne 0) { Write-Host "FAILED worktree prune: $($p.Out -join ' ')"; $res.Failures++ } else { Write-Host 'ran git worktree prune' }
    foreach ($row in $res.Rows) {
        if ($row.Action -ne 'PRUNE' -or -not ($row.PSObject.Properties.Name -contains 'DeleteBranch')) { continue }
        if ((Get-MergedState $mainPath $row.BranchName $Main) -ne 'yes') { continue }
        $b = Invoke-Git $mainPath @('branch', '-d', $row.BranchName)
        if ($b.Code -ne 0) { Write-Host "FAILED branch -d $($row.BranchName): $($b.Out -join ' ')"; $res.Failures++ }
        else { Write-Host "deleted branch $($row.BranchName)" }
    }
    $res
}

function Show-Rows($rows) {
    if (-not $rows -or @($rows).Count -eq 0) { Write-Host 'No linked worktrees.'; return }
    ($rows | Format-Table Decision, Branch, Path, Reason -AutoSize | Out-String -Width 400).TrimEnd() | Write-Host
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-clean-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $tmp = (Get-Item -LiteralPath $tmp).FullName
    try {
        $m = Join-Path $tmp 'main'
        New-Item -ItemType Directory -Path $m | Out-Null
        $g = { param($d, [string[]]$a) $r = Invoke-Git $d $a; if ($r.Code -ne 0) { throw "git $($a -join ' ') failed: $($r.Out -join ' ')" }; $r.Out }
        & $g $m @('init', '-q', '-b', 'main')
        foreach ($kv in @(@('user.name', 'selftest'), @('user.email', 'selftest@example.invalid'), @('commit.gpgsign', 'false'), @('core.autocrlf', 'false'))) { & $g $m @('config', $kv[0], $kv[1]) }
        Set-Content (Join-Path $m 'f.txt') 'one'
        & $g $m @('add', 'f.txt'); & $g $m @('commit', '-q', '-m', 'init')
        foreach ($n in 'merged', 'unmerged', 'dirty', 'gone', 'gone-unmerged', 'working', 'current', 'locked') {
            & $g $m @('worktree', 'add', '-q', '-b', "b-$n", (Join-Path $tmp "wt-$n"), 'main')
        }
        $wt = { param($n) Join-Path $tmp "wt-$n" }
        Set-Content (& $wt 'unmerged' | ForEach-Object { Join-Path $_ 'u.txt' }) 'x'
        & $g (& $wt 'unmerged') @('add', 'u.txt'); & $g (& $wt 'unmerged') @('commit', '-q', '-m', 'unmerged work')
        Set-Content (Join-Path (& $wt 'dirty') 'untracked.txt') 'x'
        Set-Content (Join-Path (& $wt 'gone-unmerged') 'g.txt') 'x'
        & $g (& $wt 'gone-unmerged') @('add', 'g.txt'); & $g (& $wt 'gone-unmerged') @('commit', '-q', '-m', 'work')
        & $g $m @('worktree', 'lock', (& $wt 'locked'))
        Remove-Item -LiteralPath (& $wt 'gone') -Recurse -Force
        Remove-Item -LiteralPath (& $wt 'gone-unmerged') -Recurse -Force
        Write-Ledger -Path (Join-Path $m '.par/state.json') -Entries ([ordered]@{ 'CV-T-1' = @{ state = 'working'; branch = 'b-working'; worktree = (& $wt 'working') } })

        $snapshot = { ((& $g $m @('worktree', 'list', '--porcelain')) -join '|') + '#' + ((& $g $m @('branch', '--format=%(refname:short)')) -join ',') }
        $before = & $snapshot
        $row = { param($rows, $b) @($rows | Where-Object { $_.Branch -eq $b })[0] }

        # AC1, AC6, AC7: dry run from the main checkout changes nothing
        $r = Invoke-Clean -Dir $m -Main 'main' -DoApply $false -ProtectPaths @($m)
        Check 'AC1 merged+clean is REMOVE' ((& $row $r.Rows 'b-merged').Decision -eq 'REMOVE')
        Check 'AC1 dry run deleted nothing' ((& $snapshot) -eq $before)
        Check 'AC3 unmerged is KEEP, unmerged' ((& $row $r.Rows 'b-unmerged').Decision -eq 'KEEP, unmerged')
        Check 'AC4 untracked file is KEEP, dirty' ((& $row $r.Rows 'b-dirty').Decision -eq 'KEEP, dirty')
        Check 'AC5 missing folder, merged: PRUNE delete branch' ((& $row $r.Rows 'b-gone').Decision -eq 'PRUNE, delete branch')
        Check 'AC5 missing folder, unmerged: PRUNE keep branch' ((& $row $r.Rows 'b-gone-unmerged').Decision -eq 'PRUNE, keep branch')
        Check 'AC7 ledger working is KEEP, working' ((& $row $r.Rows 'b-working').Decision -eq 'KEEP, working')
        Check 'locked is KEEP, locked' ((& $row $r.Rows 'b-locked').Decision -eq 'KEEP, locked')
        Check 'AC6 main checkout is not listed' (@($r.Rows | Where-Object { (Get-NormPath $_.Path) -eq (Get-NormPath $m) }).Count -eq 0)

        # AC6: run from the worktree b-current. It is protected, main is never a row.
        $cur = & $wt 'current'
        $r = Invoke-Clean -Dir $cur -Main 'main' -DoApply $true -ProtectPaths @($cur)
        Check 'AC6 current worktree is KEEP, current' ((& $row $r.Rows 'b-current').Decision -eq 'KEEP, current')
        Check 'AC6 nothing marked REMOVE except b-merged' ((@($r.Rows | Where-Object { $_.Action -eq 'REMOVE' } | ForEach-Object { $_.Branch }) -join ',') -eq 'b-merged')
        Check 'no failures' ($r.Failures -eq 0)
        $list = (& $g $m @('worktree', 'list', '--porcelain')) -join '|'
        $branches = @(& $g $m @('branch', '--format=%(refname:short)'))
        Check 'AC2 merged worktree folder is gone' (-not (Test-Path -LiteralPath (& $wt 'merged')))
        Check 'AC2 merged worktree not listed' ($list -notlike '*wt-merged*')
        Check 'AC2 merged branch deleted' ($branches -notcontains 'b-merged')
        Check 'AC3 unmerged folder and branch intact' ((Test-Path -LiteralPath (& $wt 'unmerged')) -and ($branches -contains 'b-unmerged'))
        Check 'AC4 dirty folder, file and branch intact' ((Test-Path -LiteralPath (Join-Path (& $wt 'dirty') 'untracked.txt')) -and ($branches -contains 'b-dirty'))
        Check 'AC5 stale entries pruned' ($list -notlike '*wt-gone*')
        Check 'AC5 merged stale branch deleted' ($branches -notcontains 'b-gone')
        Check 'AC5 unmerged stale branch kept' ($branches -contains 'b-gone-unmerged')
        Check 'AC7 working worktree and branch intact' ((Test-Path -LiteralPath (& $wt 'working')) -and ($branches -contains 'b-working'))
        Check 'AC6 current worktree and branch intact' ((Test-Path -LiteralPath $cur) -and ($branches -contains 'b-current'))
        Check 'locked worktree intact' ((Test-Path -LiteralPath (& $wt 'locked')) -and ($branches -contains 'b-locked'))
        Check 'main branch intact' ($branches -contains 'main')

        # damaged ledger: dry run shows the table, -Apply refuses and removes nothing
        & $g $m @('worktree', 'add', '-q', '-b', 'b-late', (Join-Path $tmp 'wt-late'), 'main')
        Set-Content (Join-Path $m '.par/state.json') '{ not json'
        $r = Invoke-Clean -Dir $m -Main 'main' -DoApply $true -ProtectPaths @($m)
        Check 'damaged ledger: -Apply refused' ([bool]$r.Refused -and (Test-Path -LiteralPath (Join-Path $tmp 'wt-late')))
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }

# Folder to inspect, and the worktrees that must never be removed (where the user runs from).
$protect = @()
if ($Root) { $dir = (Resolve-Path -LiteralPath $Root).Path; $protect += $dir }
else {
    $dir = Get-RepoRoot
    foreach ($f in @((Get-Location).Path, $dir)) {
        $t = Invoke-Git $f @('rev-parse', '--show-toplevel')
        if ($t.Code -eq 0 -and $t.Out.Count) { $protect += $t.Out[0] }
    }
}
$result = Invoke-Clean -Dir $dir -Main $MainBranch -DoApply $Apply.IsPresent -ProtectPaths $protect
Show-Rows $result.Rows
if ($result.Refused) {
    if ($Apply) { Write-Host "Nothing removed: $($result.Refused)"; exit 2 }
    Write-Host "Warning: $($result.Refused)"
}
if (-not $Apply) { Write-Host 'Dry run: nothing was changed. Use -Apply to remove the REMOVE rows.' }
if ($result.Failures) { exit 1 }
exit 0
