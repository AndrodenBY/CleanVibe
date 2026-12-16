# par clean (CV-PAR-4): remove finished worktrees and their merged branches, and nothing else.
# Usage: scripts/par.ps1 clean [-Apply] [-MainBranch main] [-Keep branch,branch]
#        scripts/par.ps1 clean -SelfTest
# Default is a dry run: it prints a table and changes nothing.
# -Apply removes only rows marked REMOVE (git worktree remove, never --force; git branch -d, never -D),
# runs git worktree prune, and deletes the branch of a pruned (hand-deleted) folder only if it is merged.
# CV-PAR-7: each row shows the branch kind and ticket from Get-BranchInfo ('unknown name' when Known is false).
# A tmp branch that is merged or has no commits of its own, with a clean tree, is a REMOVE candidate without a ledger entry.
# The tmp rule never applies to a branch with an unknown name. Every other gate is unchanged.
# CV-PAR-8: a second table lists local branches (not main) that have no worktree. REMOVE = merged into main, no worktree has it,
# no ledger entry in state planned, running, approved or working names it, and it is not in -Keep. -Apply runs git branch -d on those.
# CV-PAR-10: a worktree whose removal failed skips git worktree prune (so its entry stays), and its branch is KEEP, 'worktree removal failed'. Exit code 1.
# Never pushes. Never touches remote branches, tags or stashes. Works in Windows PowerShell 5.1 and 7.
param(
    [switch]$Apply,
    [string]$MainBranch = 'main',
    [string[]]$Keep = @(),  # branches that are never deleted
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
    $res = @{ Ok = $true; Error = $null; Paths = @{}; Branches = @{}; Active = @{} }
    foreach ($lp in ($LedgerPaths | Select-Object -Unique)) {
        $l = Read-Ledger -Path $lp
        if (-not $l.Ok) { $res.Ok = $false; $res.Error = $l.Error; continue }
        foreach ($k in $l.Entries.Keys) {
            $e = $l.Entries[$k]
            if ("$($e.state)" -in 'planned', 'running', 'approved', 'working' -and $e.branch) { $res.Active["$($e.branch)"] = "$($e.state)" }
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
        $row = [pscustomobject]@{ Decision = ''; Branch = $(if ($e.Branch) { $e.Branch } else { '(detached)' }); Path = $e.Path; Reason = ''; Action = 'KEEP'; BranchName = $e.Branch; Kind = '' }
        $bi = Get-BranchInfo $e.Branch
        $row.Kind = if (-not $bi.Known) { 'unknown name' } elseif ($bi.Key) { "$($bi.Kind) $($bi.Key)" } else { $bi.Kind }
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
            elseif ($bi.Known -and $bi.Kind -eq 'tmp') { & $set 'REMOVE' 'tmp branch, merged or no commits of its own, clean' 'REMOVE' }
            else { & $set 'REMOVE' 'merged, clean' 'REMOVE' }
        }
        $rows += $row
    }
    , $rows
}

function Get-BranchRows {
    # One row per local branch except main. REMOVE or KEEP, <why>. Reads only; changes nothing.
    param([string]$Dir, [string]$Main, [string[]]$Keep, $Working, $FailedBranches = @{})
    $entries = Get-WorktreeEntries $Dir
    $mainPath = $entries[0].Path
    $checked = @{}
    foreach ($e in $entries) { if ($e.Branch) { $checked[$e.Branch] = $e.Path } }
    $r = Invoke-Git $Dir @('for-each-ref', '--format=%(refname:short)', 'refs/heads')
    if ($r.Code -ne 0) { throw "git for-each-ref failed: $($r.Out -join ' ')" }
    $rows = @()
    foreach ($b in ($r.Out | Where-Object { $_ -and $_ -ne $Main })) {
        $bi = Get-BranchInfo $b
        $kind = if (-not $bi.Known) { 'unknown name' } elseif ($bi.Key) { "$($bi.Kind) $($bi.Key)" } else { $bi.Kind }
        $merged = Get-MergedState $mainPath $b $Main
        if ($Keep -contains $b) { $d = 'KEEP, listed'; $why = 'named in -Keep' }
        elseif ($FailedBranches.ContainsKey($b)) { $d = 'KEEP, worktree'; $why = "worktree removal failed: $($FailedBranches[$b])" }
        elseif ($checked.ContainsKey($b)) { $d = 'KEEP, worktree'; $why = "checked out in $($checked[$b])" }
        elseif ($Working.Active.ContainsKey($b)) { $d = 'KEEP, ledger'; $why = "ledger state is $($Working.Active[$b])" }
        elseif ($merged -eq 'no') { $d = 'KEEP, unmerged'; $why = "has commits that are not in $Main" }
        elseif ($merged -ne 'yes') { $d = 'KEEP, unknown'; $why = 'cannot read merge state' }
        else { $d = 'REMOVE'; $why = 'merged, no worktree, no active ledger entry' }
        $rows += [pscustomobject]@{ Decision = $d; Branch = $b; Kind = $kind; Reason = $why; Action = $(if ($d -eq 'REMOVE') { 'REMOVE' } else { 'KEEP' }) }
    }
    , $rows
}

function Backup-WorktreeLink {
    # Copies the admin folder of a linked worktree (.git/worktrees/<id>) and reads its .git file. Returns $null if it cannot.
    param([string]$Path)
    $gf = Join-Path $Path '.git'
    if (-not (Test-Path -LiteralPath $gf -PathType Leaf)) { return $null }
    $line = (Get-Content -LiteralPath $gf -TotalCount 1)
    if ("$line" -notlike 'gitdir: *') { return $null }
    $admin = $line.Substring(8).Trim()
    if (-not (Test-Path -LiteralPath $admin -PathType Container)) { return $null }
    $copy = Join-Path ([IO.Path]::GetTempPath()) ('par-wt-' + [guid]::NewGuid().ToString('N'))
    Copy-Item -LiteralPath $admin -Destination $copy -Recurse
    @{ Line = $line; Admin = $admin; Copy = $copy }
}

function Restore-WorktreeLink {
    # After a failed git worktree remove: puts back the admin folder and the .git file if git deleted them.
    param($Backup, [string]$Path)
    if (-not $Backup) { return }
    try {
        if (-not (Test-Path -LiteralPath $Backup.Admin)) { Copy-Item -LiteralPath $Backup.Copy -Destination $Backup.Admin -Recurse }
        if ((Test-Path -LiteralPath $Path -PathType Container) -and -not (Test-Path -LiteralPath (Join-Path $Path '.git'))) {
            Set-Content -LiteralPath (Join-Path $Path '.git') -Value $Backup.Line -Encoding ASCII
        }
    } catch { Write-Host "FAILED to restore worktree link $Path`: $($_.Exception.Message)" }
    finally { Remove-Item -LiteralPath $Backup.Copy -Recurse -Force -ErrorAction SilentlyContinue }
}

function Invoke-Clean {
    # Returns @{ Rows; BranchRows; Failures; Refused }. Prints actions with Write-Host.
    param([string]$Dir, [string]$Main, [bool]$DoApply, [string[]]$ProtectPaths, [string[]]$Keep = @())
    $res = @{ Rows = @(); BranchRows = @(); Failures = 0; Refused = $null; FailedRemovals = @() }
    $failedBranches = @{}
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
    $res.BranchRows = Get-BranchRows $Dir $Main $Keep $working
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
        # CV-PAR-10: git can unregister the worktree and delete its .git link before it fails on a held folder. Back them up to restore them.
        $bk = Backup-WorktreeLink $row.Path
        $r = Invoke-Git $mainPath @('worktree', 'remove', $row.Path)
        if ($r.Code -ne 0) { Restore-WorktreeLink $bk $row.Path; Write-Host "FAILED worktree remove $($row.Path): $($r.Out -join ' ')"; $res.Failures++; $res.FailedRemovals += @{ Path = $row.Path; Branch = $row.BranchName }; $failedBranches[$row.BranchName] = $row.Path; continue }
        if ($bk) { Remove-Item -LiteralPath $bk.Copy -Recurse -Force -ErrorAction SilentlyContinue }
        Write-Host "removed worktree $($row.Path)"
        $b = Invoke-Git $mainPath @('branch', '-d', $row.BranchName)
        if ($b.Code -ne 0) { Write-Host "FAILED branch -d $($row.BranchName): $($b.Out -join ' ')"; $res.Failures++ }
        else { Write-Host "deleted branch $($row.BranchName)" }
    }
    # CV-PAR-10: git may delete the .git link of a worktree it could not remove, and prune would then unregister it.
    # The link is restored above. As a second guard, after any failed removal the prune and the branch deletes that depend on it wait for the next run.
    $skipPrune = $res.FailedRemovals.Count -gt 0
    if ($skipPrune) { Write-Host 'skipped git worktree prune: a worktree removal failed' }
    else {
        $p = Invoke-Git $mainPath @('worktree', 'prune')
        if ($p.Code -ne 0) { Write-Host "FAILED worktree prune: $($p.Out -join ' ')"; $res.Failures++ } else { Write-Host 'ran git worktree prune' }
    }
    foreach ($row in $res.Rows) {
        if ($skipPrune) { break }
        if ($row.Action -ne 'PRUNE' -or -not ($row.PSObject.Properties.Name -contains 'DeleteBranch')) { continue }
        if ((Get-MergedState $mainPath $row.BranchName $Main) -ne 'yes') { continue }
        $b = Invoke-Git $mainPath @('branch', '-d', $row.BranchName)
        if ($b.Code -ne 0) { Write-Host "FAILED branch -d $($row.BranchName): $($b.Out -join ' ')"; $res.Failures++ }
        else { Write-Host "deleted branch $($row.BranchName)" }
    }
    # CV-PAR-8: branches without a worktree. Build the table again: the steps above freed some branches.
    $res.BranchRows = Get-BranchRows $Dir $Main $Keep $working $failedBranches
    foreach ($row in $res.BranchRows) {
        if ($row.Action -ne 'REMOVE') { continue }
        $b = Invoke-Git $mainPath @('branch', '-d', $row.Branch)
        if ($b.Code -ne 0) { Write-Host "FAILED branch -d $($row.Branch): $($b.Out -join ' ')"; $res.Failures++ }
        else { Write-Host "deleted branch $($row.Branch)" }
    }
    $res
}

function Show-BranchRows($rows) {
    Write-Host ''
    if (-not $rows -or @($rows).Count -eq 0) { Write-Host 'No other local branches.'; return }
    ($rows | Format-Table Decision, Branch, Kind, Reason -AutoSize | Out-String -Width 400).TrimEnd() | Write-Host
}

function Show-Rows($rows) {
    if (-not $rows -or @($rows).Count -eq 0) { Write-Host 'No linked worktrees.'; return }
    ($rows | Format-Table Decision, Branch, Kind, Path, Reason -AutoSize | Out-String -Width 400).TrimEnd() | Write-Host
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

        # CV-PAR-7: names from Get-BranchInfo. Known=$false is listed as 'unknown name'. The tmp rule needs Known and kind tmp.
        foreach ($n in 'tmp-empty-aaaaaa', 'tmp-merged-bbbbbb', 'tmp-unmerged-cccccc', 'tmp-dirty-dddddd', 't-cv-par-9-eeeeee', 'tmp-x', 'keen-taussig-ffffff') {
            & $g $m @('worktree', 'add', '-q', '-b', "claude/$n", (Join-Path $tmp "wt7-$n"), 'main')
        }
        $w7 = { param($n) Join-Path $tmp "wt7-$n" }
        foreach ($n in 'tmp-merged-bbbbbb', 'tmp-unmerged-cccccc', 'tmp-x') {
            Set-Content (Join-Path (& $w7 $n) "$n.txt") 'x'
            & $g (& $w7 $n) @('add', "$n.txt"); & $g (& $w7 $n) @('commit', '-q', '-m', 'work')
        }
        & $g $m @('merge', '-q', '--no-edit', 'claude/tmp-merged-bbbbbb')
        Set-Content (Join-Path (& $w7 'tmp-dirty-dddddd') 'untracked.txt') 'x'
        $r = Invoke-Clean -Dir $m -Main 'main' -DoApply $false -ProtectPaths @($m)
        $rE = & $row $r.Rows 'claude/tmp-empty-aaaaaa'; $rM = & $row $r.Rows 'claude/tmp-merged-bbbbbb'
        Check 'PAR-7 empty tmp branch is REMOVE by the tmp rule' ($rE.Action -eq 'REMOVE' -and $rE.Reason -like 'tmp branch*')
        Check 'PAR-7 merged tmp branch is REMOVE by the tmp rule' ($rM.Action -eq 'REMOVE' -and $rM.Reason -like 'tmp branch*')
        Check 'PAR-7 tmp branch with unmerged commits is KEEP, unmerged' ((& $row $r.Rows 'claude/tmp-unmerged-cccccc').Decision -eq 'KEEP, unmerged')
        Check 'PAR-7 dirty tmp branch is KEEP, dirty' ((& $row $r.Rows 'claude/tmp-dirty-dddddd').Decision -eq 'KEEP, dirty')
        Check 'PAR-7 kind and ticket shown' ((& $row $r.Rows 'claude/t-cv-par-9-eeeeee').Kind -eq 't CV-PAR-9')
        Check 'PAR-7 tmp without a suffix is unknown name' ((& $row $r.Rows 'claude/tmp-x').Kind -eq 'unknown name')
        $unk = @($r.Rows | Where-Object { $_.Kind -eq 'unknown name' })
        Check 'PAR-7 unknown names are listed' ($unk.Count -ge 3)
        Check 'PAR-7 the tmp rule never applies to an unknown name' (@($unk | Where-Object { $_.Reason -like 'tmp branch*' }).Count -eq 0)
        Check 'PAR-7 unknown name with unmerged commits is KEEP' ((& $row $r.Rows 'b-unmerged').Action -eq 'KEEP')
        $r = Invoke-Clean -Dir $m -Main 'main' -DoApply $true -ProtectPaths @($m)
        $branches = @(& $g $m @('branch', '--format=%(refname:short)'))
        Check 'PAR-7 -Apply removed the merged and the empty tmp branch' (($branches -notcontains 'claude/tmp-empty-aaaaaa') -and ($branches -notcontains 'claude/tmp-merged-bbbbbb') -and -not (Test-Path -LiteralPath (& $w7 'tmp-empty-aaaaaa')))
        Check 'PAR-7 -Apply kept the unmerged, dirty and unknown-name tmp branches' (($branches -contains 'claude/tmp-unmerged-cccccc') -and ($branches -contains 'claude/tmp-dirty-dddddd') -and ($branches -contains 'claude/tmp-x') -and (Test-Path -LiteralPath (& $w7 'tmp-unmerged-cccccc')))

        # CV-PAR-8: branches without a worktree
        $tree = @(& $g $m @('rev-parse', 'main^{tree}'))[0]
        $unm = @(& $g $m @('commit-tree', $tree, '-p', 'main', '-m', 'only here'))[0]
        foreach ($n in 'nw-merged', 'nw-ledger-planned', 'nw-ledger-running', 'nw-ledger-approved', 'nw-keep') { & $g $m @('branch', "b-$n", 'main') }
        & $g $m @('branch', 'b-nw-unmerged', $unm)
        Write-Ledger -Path (Join-Path $m '.par/state.json') -Entries ([ordered]@{
            'CV-T-1' = @{ state = 'working'; branch = 'b-working'; worktree = (& $wt 'working') }
            'CV-T-2' = @{ state = 'planned'; branch = 'b-nw-ledger-planned' }
            'CV-T-3' = @{ state = 'running'; branch = 'b-nw-ledger-running' }
            'CV-T-4' = @{ state = 'approved'; branch = 'b-nw-ledger-approved' } })
        $before = & $snapshot
        $r = Invoke-Clean -Dir $m -Main 'main' -DoApply $false -ProtectPaths @($m) -Keep @('b-nw-keep')
        Check 'PAR-8 AC1 merged branch without worktree is REMOVE' ((& $row $r.BranchRows 'b-nw-merged').Decision -eq 'REMOVE')
        Check 'PAR-8 AC1 dry run deleted nothing' ((& $snapshot) -eq $before)
        Check 'PAR-8 AC3 unmerged branch is KEEP, unmerged' ((& $row $r.BranchRows 'b-nw-unmerged').Decision -eq 'KEEP, unmerged')
        Check 'PAR-8 AC4 merged branch with a worktree is KEEP, with reason' (((& $row $r.BranchRows 'b-dirty').Decision -eq 'KEEP, worktree') -and (& $row $r.BranchRows 'b-dirty').Reason)
        Check 'PAR-8 AC4 planned, running, approved ledger entries are KEEP, ledger' (@('planned', 'running', 'approved' | Where-Object { (& $row $r.BranchRows "b-nw-ledger-$_").Decision -ne 'KEEP, ledger' }).Count -eq 0)
        Check 'PAR-8 AC5 -Keep branch is KEEP' ((& $row $r.BranchRows 'b-nw-keep').Action -eq 'KEEP')
        Check 'PAR-8 AC5 main is not listed' (@($r.BranchRows | Where-Object { $_.Branch -eq 'main' }).Count -eq 0)
        $r = Invoke-Clean -Dir $m -Main 'main' -DoApply $true -ProtectPaths @($m) -Keep @('b-nw-keep')
        $branches = @(& $g $m @('branch', '--format=%(refname:short)'))
        Check 'PAR-8 AC2 -Apply deleted the merged branch' (($branches -notcontains 'b-nw-merged') -and $r.Failures -eq 0)
        Check 'PAR-8 AC3 -Apply kept the unmerged branch' ($branches -contains 'b-nw-unmerged')
        Check 'PAR-8 AC4 -Apply kept worktree and ledger branches' (($branches -contains 'b-dirty') -and ($branches -contains 'b-nw-ledger-planned') -and ($branches -contains 'b-nw-ledger-running') -and ($branches -contains 'b-nw-ledger-approved'))
        Check 'PAR-8 AC5 -Apply kept -Keep branch and main' (($branches -contains 'b-nw-keep') -and ($branches -contains 'main'))

        # CV-PAR-10: an open file makes git worktree remove fail. The branch and the entry must stay.
        foreach ($n in 'fail', 'ok') { & $g $m @('worktree', 'add', '-q', '-b', "b-p10-$n", (Join-Path $tmp "wt-p10-$n"), 'main') }
        $failDir = Join-Path $tmp 'wt-p10-fail'
        Set-Content (Join-Path $failDir 'held.txt') 'x'
        & $g $failDir @('add', 'held.txt'); & $g $failDir @('commit', '-q', '-m', 'held'); & $g $m @('merge', '-q', '--no-edit', 'b-p10-fail')
        $fs = [IO.File]::Open((Join-Path $failDir 'held.txt'), 'Open', 'Read', 'Read')
        try {
            $r = Invoke-Clean -Dir $m -Main 'main' -DoApply $true -ProtectPaths @($m)
        } finally { $fs.Dispose() }
        $branches = @(& $g $m @('branch', '--format=%(refname:short)'))
        $list = (& $g $m @('worktree', 'list', '--porcelain')) -join '|'
        $br = & $row $r.BranchRows 'b-p10-fail'
        Check 'PAR-10 AC1 failed worktree: branch kept, KEEP with reason' (($branches -contains 'b-p10-fail') -and $br.Action -eq 'KEEP' -and $br.Reason -like '*worktree removal failed*')
        Check 'PAR-10 AC2 failed worktree stays registered, folder kept' (($list -like '*wt-p10-fail*') -and (Test-Path -LiteralPath $failDir))
        Check 'PAR-10 AC2 entry is not left locked' ($list -notmatch 'wt-p10-fail[^|]*(\|[^|]*)*\|locked')
        Check 'PAR-10 AC3 other worktree and its merged branch removed' (($list -notlike '*wt-p10-ok*') -and ($branches -notcontains 'b-p10-ok'))
        Check 'PAR-10 AC4 no commit lost' ((& $g $m @('log', '--format=%s', 'b-p10-fail')) -contains 'held')
        Check 'PAR-10 AC5 failure counted and listed' ($r.Failures -ge 1 -and $r.FailedRemovals.Count -eq 1 -and $r.FailedRemovals[0].Branch -eq 'b-p10-fail' -and $r.FailedRemovals[0].Path -like '*wt-p10-fail')

        # damaged ledger: dry run shows the table, -Apply refuses and removes nothing
        & $g $m @('worktree', 'add', '-q', '-b', 'b-late', (Join-Path $tmp 'wt-late'), 'main')
        Set-Content (Join-Path $m '.par/state.json') '{ not json'
        $r = Invoke-Clean -Dir $m -Main 'main' -DoApply $true -ProtectPaths @($m)
        & $g $m @('branch', 'b-nw-late', 'main')
        Check 'damaged ledger: -Apply refused' ([bool]$r.Refused -and (Test-Path -LiteralPath (Join-Path $tmp 'wt-late')) -and (@(& $g $m @('branch', '--format=%(refname:short)')) -contains 'b-nw-late'))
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
$result = Invoke-Clean -Dir $dir -Main $MainBranch -DoApply $Apply.IsPresent -ProtectPaths $protect -Keep $Keep
Show-Rows $result.Rows
Show-BranchRows $result.BranchRows
if ($result.Refused) {
    if ($Apply) { Write-Host "Nothing removed: $($result.Refused)"; exit 2 }
    Write-Host "Warning: $($result.Refused)"
}
if (-not $Apply) { Write-Host 'Dry run: nothing was changed. Use -Apply to remove the REMOVE rows.' }
if ($result.FailedRemovals.Count) {
    Write-Host 'Worktree removal failed for:'
    foreach ($f in $result.FailedRemovals) { Write-Host "  $($f.Path)  (branch $($f.Branch) kept)" }
    Write-Host 'Delete the owning session first, then run par clean -Apply again.'
}
if ($result.Failures) { exit 1 }
exit 0
