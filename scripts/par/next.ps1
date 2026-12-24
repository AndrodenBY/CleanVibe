# par next (CV-PAR-13): pick the next ready tickets for the free session slots and print their session briefs.
# Usage: scripts/par.ps1 next [-Capacity 5] [-Sessions <file>] [-Json]
#        scripts/par/next.ps1 -SelfTest
# It only reports. A script cannot start a session: the coordinator reads the briefs and calls start_session.
# It changes no branch, worktree, ledger, ticket file or session. Docs: docs/parallel-work/next.md.
# Working sessions = distinct tickets or branches from the sessions file (state working), the ledger (state working)
# and the WORKING rows of 'par status'. Free slots = Capacity - working.
# A ticket is ready when: Status To Do, Key and Files set, every dependency Done and merged into main,
# no ledger or session activity of its own, and its Files overlap no active ticket and no ticket picked before it.
# Order: Priority (Critical, High, Medium, Low), then key.
# Exit codes: 0 ok, 1 damaged ledger or sessions file or status failure (no briefs), 2 bad usage.
param(
    [int]$Capacity = 5,
    [string]$Sessions,
    [switch]$Json,
    [string]$MainBranch = 'main',
    [string]$Root,          # repo to inspect (default: the repo of the current folder). Used by the self-test.
    [string]$Dir,           # ticket folder (default: <main checkout>/tickets). Used by the self-test.
    [string]$LedgerPath,    # ledger file (default: <main checkout>/.par/state.json). Used by the self-test.
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'common.ps1')

$script:ActiveStates = @('working', 'ready')
$script:PriorityRank = @{ critical = 0; highest = 0; high = 1; medium = 2; low = 3 }

function Invoke-Git([string]$Dir, [string[]]$GitArgs) {
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = & git -C $Dir @GitArgs 2>&1 | ForEach-Object { "$_" }; $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $old }
    @{ Code = $code; Out = @($out) }
}

# Same file format as status.ps1 (status.ps1 runs on load, so it cannot be dot-sourced).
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

function Test-FilesOverlap([string[]]$A, [string[]]$B) {
    foreach ($x in $A) { foreach ($y in $B) { if ($x -eq $y -or $x -like $y -or $y -like $x) { return $true } } }
    $false
}

function Get-NaturalKey([string]$Key) {
    $m = [regex]::Match($Key, '^CV-([A-Z]+)-([A-Za-z]?)(\d+)$')
    if ($m.Success) { return ('{0}-{1}-{2:D6}' -f $m.Groups[1].Value, $m.Groups[2].Value, [int]$m.Groups[3].Value) }
    $Key
}

# Returns @{ Merged; Why } for a dependency ticket. Git evidence first, then the ledger state.
function Test-DepMerged([string]$Dep, $Entries, [string[]]$Branches, [string]$MainPath, [string]$Main) {
    $e = $Entries[$Dep]
    if ($e -and "$($e.state)" -eq 'merged') { return @{ Merged = $true; Why = $null } }
    $names = @($Branches | Where-Object { (Get-BranchInfo $_).Key -eq $Dep })
    if ($e -and $e.branch) { $names += "$($e.branch)" }
    foreach ($b in ($names | Select-Object -Unique)) {
        $c = Invoke-Git $MainPath @('rev-list', '--count', "refs/heads/$Main..refs/heads/$b")
        if ($c.Code -eq 0 -and [int]$c.Out[0] -gt 0) { return @{ Merged = $false; Why = "$Dep is Done but branch $b is not merged into $Main" } }
    }
    if ($e -and $script:ActiveStates + 'planned' -contains "$($e.state)") { return @{ Merged = $false; Why = "$Dep is Done but its ledger state is $($e.state)" } }
    @{ Merged = $true; Why = $null }
}

# Naming report: local branches (not main, not merge/*) that do not follow the scheme, with a suggested slug.
function Get-NamingReport([string]$MainPath, [string]$Main, $Entries) {
    $rows = @()
    $wt = @{}
    $cur = $null
    foreach ($line in @((Invoke-Git $MainPath @('worktree', 'list', '--porcelain')).Out) + @('')) {
        if ($line -eq '') { $cur = $null; continue }
        if ($line -like 'worktree *') { $cur = $line.Substring(9); continue }
        if ($cur -and $line -like 'branch refs/heads/*') { $wt[$line.Substring(18)] = $cur }
    }
    foreach ($b in (Invoke-Git $MainPath @('for-each-ref', '--format=%(refname:short)', 'refs/heads')).Out) {
        if (-not $b -or $b -eq $Main -or $b -like 'merge/*' -or (Get-BranchInfo $b).Known) { continue }
        $key = $null
        foreach ($t in $Entries.Keys) { if ("$($Entries[$t].branch)" -eq $b) { $key = $t; break } }
        if (-not $key) { $m = [regex]::Match($b, '(?i)\b(?:cv-)?([a-z]+-\d+)(?=-[0-9a-f]{6}$|$)'); if ($m.Success -and $b -match '(?i)cv-[a-z]+-\d+|audit-[a-z]+-\d+') { $key = 'CV-' + $m.Groups[1].Value.ToUpperInvariant() } }
        if ($key) { $sug = "t-$($key.ToLowerInvariant())"; $cmd = "scripts/par.ps1 name t $key" }
        else {
            $d = ConvertTo-BranchSlug (($b -replace '^claude/', '') -replace '-[0-9a-f]{6}$', '') -MaxLength 30
            $sug = $(if ($d) { "tmp-$d" } else { 'tmp-unnamed' }); $cmd = "scripts/par.ps1 name tmp -Detail $d"
        }
        $rows += , [ordered]@{ Branch = $b; Worktree = $(if ($wt[$b]) { $wt[$b] } else { $null }); Suggested = $sug; Command = $cmd }
    }
    $rows
}

function Get-Next {
    $r = @{ Code = 0; Error = $null; Capacity = $Capacity; Working = @(); Free = 0; Briefs = @(); Skipped = @(); Naming = @() }
    $dir0 = if ($Root) { $Root } else { Get-RepoRoot -From (Get-Location).Path }
    $wl = Invoke-Git $dir0 @('worktree', 'list', '--porcelain')
    if ($wl.Code -ne 0 -or -not ($wl.Out | Where-Object { $_ -like 'worktree *' })) { $r.Code = 2; $r.Error = "Not a git repository: $dir0"; return $r }
    $mainPath = (@($wl.Out | Where-Object { $_ -like 'worktree *' })[0]).Substring(9)
    $lp = if ($LedgerPath) { $LedgerPath } else { Join-Path $mainPath '.par/state.json' }
    $td = if ($Dir) { $Dir } else { Join-Path $mainPath 'tickets' }
    if ($Capacity -lt 0) { $r.Code = 2; $r.Error = '-Capacity must be 0 or more.'; return $r }
    if (-not (Test-Path -LiteralPath $td)) { $r.Code = 2; $r.Error = "No ticket folder: $td"; return $r }
    $led = Read-Ledger $lp
    if (-not $led.Ok) { $r.Code = 1; $r.Error = $led.Error; return $r }
    $list = @()
    if ($Sessions) {
        $sf = Read-SessionsFile $Sessions
        if (-not $sf.Ok) { $r.Code = 1; $r.Error = $sf.Error; return $r }
        $list = $sf.List
    }
    $entries = $led.Entries

    # 1. working sessions: distinct tickets (or branches / ids when there is no ticket)
    $work = [ordered]@{}
    foreach ($s in $list) {
        if ($s.State -ine 'working') { continue }
        $k = (Get-BranchInfo $s.Branch).Key
        if (-not $k) { foreach ($t in $entries.Keys) { if ($s.Branch -and "$($entries[$t].branch)" -eq $s.Branch) { $k = $t; break } } }
        if (-not $k) { $k = $(if ($s.Branch) { $s.Branch } else { $s.Id }) }
        $work[$k] = $true
    }
    foreach ($t in $entries.Keys) { if ("$($entries[$t].state)" -eq 'working') { $work[$t] = $true } }
    $stArgs = @('-NoProfile', '-File', (Join-Path $PSScriptRoot 'status.ps1'), '-Root', $mainPath, '-LedgerPath', $lp, '-MainBranch', $MainBranch)
    if ($Sessions) { $stArgs += @('-Sessions', $Sessions) }
    $psExe = (Get-Process -Id $PID).Path
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $stOut = @(& $psExe @stArgs 2>&1 | ForEach-Object { "$_" }); $stCode = $LASTEXITCODE } finally { $ErrorActionPreference = $old }
    if ($stCode -ne 0) { $r.Code = 1; $r.Error = "par status failed (exit $stCode): " + ($stOut -join ' '); return $r }
    foreach ($line in $stOut) {
        $m = [regex]::Match($line, '^WORKING\s+(?<b>\S+)\s+(?<t>\S+)\s')
        if ($m.Success) { $work[$(if ($m.Groups['t'].Value -ne '-') { $m.Groups['t'].Value } else { $m.Groups['b'].Value })] = $true }
    }
    $r.Working = @($work.Keys)
    $r.Free = [Math]::Max(0, $Capacity - $work.Count)
    $branches = @((Invoke-Git $mainPath @('for-each-ref', '--format=%(refname:short)', 'refs/heads')).Out | Where-Object { $_ })
    $r.Naming = @(Get-NamingReport $mainPath $MainBranch $entries)

    # 2. tickets
    $byKey = @{}; $texts = @{}; $prio = @{}
    foreach ($f in (Get-ChildItem -LiteralPath $td -Filter '*.md' | Where-Object { $_.BaseName -ne 'TEMPLATE' })) {
        $t = Read-Ticket $f.FullName
        if (-not $t.Key) { continue }
        $byKey[$t.Key] = $t
        $texts[$t.Key] = Get-Content -LiteralPath $f.FullName -Raw -Encoding UTF8
    }
    $activeFiles = [ordered]@{}                      # ticket -> files, for tickets that are active now
    foreach ($k in (@($work.Keys) + @($entries.Keys | Where-Object { $script:ActiveStates -contains "$($entries[$_].state)" }))) {
        if ($k -match '^CV-' -and -not $activeFiles.Contains($k)) { $activeFiles[$k] = $(if ($byKey[$k]) { @($byKey[$k].Files) } else { @() }) }
    }
    $cands = @()
    foreach ($k in $byKey.Keys) {
        $t = $byKey[$k]
        if ($t.Status -ne 'To Do') { continue }
        $p = Get-TicketField $texts[$k] 'Priority'
        $rank = 4; if ($p -and $script:PriorityRank.ContainsKey($p.ToLowerInvariant())) { $rank = $script:PriorityRank[$p.ToLowerInvariant()] }
        $cands += , @{ Key = $k; Rank = $rank; Nat = (Get-NaturalKey $k) }
    }
    $cands = @($cands | Sort-Object { $_.Rank }, { $_.Nat })
    $picked = [ordered]@{}                           # ticket -> files, picked in this run
    $self = Join-Path $PSScriptRoot 'name.ps1'
    foreach ($c in $cands) {
        $k = $c.Key; $t = $byKey[$k]
        $skip = { param($why) $r.Skipped += , [ordered]@{ Ticket = $k; Reason = $why } }
        if (-not $t.Files -or $t.Files.Count -eq 0) { & $skip 'Files field is empty or missing'; continue }
        if ($activeFiles.Contains($k)) { & $skip 'already active (ledger state or working session)'; continue }
        $why = $null
        foreach ($d in $t.DependsOn) {
            if (-not $byKey.ContainsKey($d)) { $why = "depends on $d, which has no ticket file"; break }
            if ($byKey[$d].Status -notmatch '^Done') { $why = "depends on $d, which is '$($byKey[$d].Status)'"; break }
            $dm = Test-DepMerged $d $entries $branches $mainPath $MainBranch
            if (-not $dm.Merged) { $why = $dm.Why; break }
        }
        if ($why) { & $skip $why; continue }
        foreach ($a in $activeFiles.Keys) { if (Test-FilesOverlap $t.Files $activeFiles[$a]) { $why = "files overlap with active ticket $a"; break } }
        if (-not $why) { foreach ($a in $picked.Keys) { if (Test-FilesOverlap $t.Files $picked[$a]) { $why = "files overlap with $a (higher priority, picked first)"; break } } }
        if ($why) { & $skip $why; continue }
        if ($r.Briefs.Count -ge $r.Free) { & $skip 'no free slot'; continue }
        $nm = @(& $psExe -NoProfile -File $self t $k -RepoRoot $mainPath -LedgerPath $lp 2>&1 | ForEach-Object { "$_" })
        $nmCode = $LASTEXITCODE
        $bn = [regex]::Match(($nm -join "`n"), '(?m)^branch_name: (\S+)'); $sn = [regex]::Match(($nm -join "`n"), '(?m)^name: (\S+)')
        if ($nmCode -ne 0 -or -not $bn.Success -or -not $sn.Success) { & $skip ('name.ps1 refused: ' + (($nm | Where-Object { $_ }) -join ' ')); continue }
        $picked[$k] = @($t.Files)
        $title = [regex]::Match($texts[$k], '(?m)^#\s+(.+?)\s*$').Groups[1].Value
        $prompt = @(
            "Implement ticket $k. Read tickets/$k.md first. If the file is not in your worktree, copy it from the main checkout.",
            'Touch only the files in the ticket''s Files field. Do not edit other files.',
            'Do not commit, push or merge unless the ticket or the user says so.',
            "When the ACs are met, run ``scripts/par.ps1 done $k -Approved``, then report the changed files and the check results."
        )
        $r.Briefs += , [ordered]@{
            Ticket = $k; title = $(if ($title) { $title } else { $k }); name = $sn.Groups[1].Value; branch_name = $bn.Groups[1].Value
            use_worktree = $true; source_branch = $MainBranch; prompt = ($prompt -join "`n")
            ledger_command = "scripts/par.ps1 plan -Note $k session <id>"
        }
    }
    $r
}

function Write-Next($r) {
    if ($r.Error) { Write-Host $r.Error; if ($r.Code -eq 1) { Write-Host 'No briefs are printed. Fix the problem first.' }; return }
    Write-Host "Capacity $($r.Capacity), working $($r.Working.Count) ($($r.Working -join ', ')), free $($r.Free)."
    if ($r.Free -eq 0) { Write-Host 'No free slot: no briefs.' }
    foreach ($b in $r.Briefs) {
        Write-Host ''
        Write-Host "=== Brief for $($b.Ticket) ==="
        Write-Host "title: $($b.title)"; Write-Host "name: $($b.name)"; Write-Host "branch_name: $($b.branch_name)"
        Write-Host "use_worktree: true"; Write-Host "source_branch: $($b.source_branch)"
        Write-Host 'prompt:'; foreach ($l in ($b.prompt -split "`n")) { Write-Host "  $l" }
        Write-Host "after the start, run: $($b.ledger_command)"
    }
    if ($r.Skipped.Count) { Write-Host ''; Write-Host 'Skipped:'; foreach ($s in $r.Skipped) { Write-Host "  $($s.Ticket): $($s.Reason)" } }
    Write-Host ''
    if ($r.Naming.Count) {
        Write-Host 'Naming report (branches outside the scheme):'
        foreach ($n in $r.Naming) { Write-Host "  $($n.Branch) -> suggested $($n.Suggested)  ($($n.Command))$(if ($n.Worktree) { "  worktree: $($n.Worktree)" })" }
    } else { Write-Host 'Naming report: every branch follows the scheme.' }
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-next-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $psExe = (Get-Process -Id $PID).Path
    $repo = Join-Path $tmp 'repo'
    try {
        function G([string]$d, [string[]]$a) { $x = Invoke-Git $d (@('-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'commit.gpgsign=false') + $a); if ($x.Code -ne 0) { throw "git $($a -join ' '): $($x.Out -join ' ')" } }
        New-Item -ItemType Directory -Path $repo | Out-Null
        G $repo @('init', '-q', '-b', 'main'); G $repo @('commit', '-q', '--allow-empty', '-m', 'init')
        G $repo @('branch', 'claude/t-cv-t-8-bbbbbb')                                      # merged dependency
        G $repo @('branch', 'claude/t-cv-t-9-aaaaaa'); G $repo @('worktree', 'add', '-q', (Join-Path $tmp 'w9'), 'claude/t-cv-t-9-aaaaaa')
        G (Join-Path $tmp 'w9') @('commit', '-q', '--allow-empty', '-m', 'ahead')           # unmerged dependency
        G $repo @('branch', 'claude/old-random-name'); G $repo @('branch', 'claude/audit-move-11-20750f'); G $repo @('branch', 'merge/wave3')
        $lp = Join-Path $tmp 'led/state.json'; $sp = Join-Path $tmp 'sessions.json'
        function New-Tickets($sub, $specs) {
            $d = Join-Path $tmp $sub; New-Item -ItemType Directory -Path $d | Out-Null
            foreach ($s in $specs) {
                $x = "# $($s.K) - Title of $($s.K)`n`n| Field | Value |`n|---|---|`n| **Key** | $($s.K) |`n| **Priority** | $(if ($s.P) { $s.P } else { 'Medium' }) |`n| **Status** | $(if ($s.S) { $s.S } else { 'To Do' }) |`n| **Depends on** | $(if ($s.D) { $s.D } else { 'none' }) |`n| **Files** | $($s.F) |`n"
                Set-Content -LiteralPath (Join-Path $d "$($s.K).md") $x
            }
            $d
        }
        function Run([string]$d, [string[]]$extra) { $script:o = & $psExe -NoProfile -File $PSCommandPath -Root $repo -Dir $d -LedgerPath $lp @extra 2>&1 | Out-String; $script:code = $LASTEXITCODE }
        function Briefs { @([regex]::Matches($script:o, '(?m)^branch_name: (\S+)') | ForEach-Object { $_.Groups[1].Value }) }
        Write-Ledger -Entries ([ordered]@{ 'CV-T-90' = @{ state = 'working' }; 'CV-T-91' = @{ state = 'working' }; 'CV-T-92' = @{ state = 'working' } }) -Path $lp

        # AC1, AC5: 3 working, capacity 5 -> 2 briefs, by priority; name and branch_name from name.ps1; prompt has par done
        $d1 = New-Tickets 'd1' @(@{K='CV-T-1';F='`a.go`'}, @{K='CV-T-2';F='`b.go`'}, @{K='CV-T-3';F='`c.go`'}, @{K='CV-T-4';P='High';F='`d.go`'})
        Run $d1 @()
        $bs = Briefs
        Check 'AC1 two briefs for two free slots' ($code -eq 0 -and $bs.Count -eq 2)
        Check 'AC1 priority then key order' ($bs -contains 't-cv-t-4' -and $bs -contains 't-cv-t-1')
        Check 'AC5 name, branch_name and scheme' ($o -match '(?m)^name: t-cv-t-4\r?$' -and (Get-BranchInfo 'claude/t-cv-t-4-aaaaaa').Known -and $o -match 'scripts/par\.ps1 done CV-T-4 -Approved' -and $o -match 'plan -Note CV-T-4 session')
        Check 'AC1 skipped ticket has "no free slot"' ($o -match 'CV-T-\d: no free slot')
        # AC2 dependencies
        Write-Ledger -Entries ([ordered]@{}) -Path $lp
        $d2 = New-Tickets 'd2' @(@{K='CV-T-8';S='Done';F='`z8.go`'}, @{K='CV-T-9';S='Done';F='`z9.go`'}, @{K='CV-T-7';F='`z7.go`'}, @{K='CV-T-20';D='CV-T-8';F='`e.go`'}, @{K='CV-T-21';D='CV-T-9';F='`f.go`'}, @{K='CV-T-22';D='CV-T-7';F='`g.go`'}, @{K='CV-T-23';D='CV-T-77';F='`h.go`'})
        Run $d2 @('-Capacity', '9')
        $bs = Briefs
        Check 'AC2 merged Done dependency is selected' ($bs -contains 't-cv-t-20')
        Check 'AC2 Done but unmerged dependency is skipped with reason' ($bs -notcontains 't-cv-t-21' -and $o -match 'CV-T-21: .*not merged')
        Check 'AC2 To Do dependency is skipped with reason' ($bs -notcontains 't-cv-t-22' -and $o -match "CV-T-22: depends on CV-T-7, which is 'To Do'")
        Check 'AC2 missing dependency file is skipped' ($o -match 'CV-T-23: depends on CV-T-77, which has no ticket file')
        # AC3 overlap between two ready tickets
        $d3 = New-Tickets 'd3' @(@{K='CV-T-30';F='`x.go`, `y.go`'}, @{K='CV-T-31';P='High';F='`y.go`'}, @{K='CV-T-32';F='`w.go`'})
        Run $d3 @('-Capacity', '9')
        $bs = Briefs
        Check 'AC3 higher priority wins, the other is skipped as overlap' ($bs -contains 't-cv-t-31' -and $bs -notcontains 't-cv-t-30' -and $bs -contains 't-cv-t-32' -and $o -match 'CV-T-30: files overlap')
        # AC4 overlap with an active ledger ticket
        Write-Ledger -Entries ([ordered]@{ 'CV-T-50' = @{ state = 'ready'; branch = 'claude/t-cv-t-50-ffffff' } }) -Path $lp
        $d4 = New-Tickets 'd4' @(@{K='CV-T-50';S='In Progress';F='`p.go`'}, @{K='CV-T-51';F='`p.go`'}, @{K='CV-T-52';F='`q.go`'})
        Run $d4 @('-Capacity', '9')
        $bs = Briefs
        Check 'AC4 overlap with an active ledger ticket is skipped' ($bs -notcontains 't-cv-t-51' -and $bs -contains 't-cv-t-52' -and $o -match 'CV-T-51: files overlap with active ticket CV-T-50')
        # AC6 no briefs: zero free slots, damaged files
        Write-Ledger -Entries ([ordered]@{}) -Path $lp
        Run $d1 @('-Capacity', '0')
        Check 'AC6 capacity 0: no briefs, exit 0' ($code -eq 0 -and (Briefs).Count -eq 0)
        $recs = @(1..5 | ForEach-Object { [ordered]@{ id = "s$_"; state = 'working'; branch = "claude/t-cv-w-$_-111111"; folder = "x$_" } })
        Set-Content $sp (ConvertTo-Json -InputObject $recs)
        Run $d1 @('-Sessions', $sp)
        Check 'AC6 five working sessions: no briefs' ($code -eq 0 -and (Briefs).Count -eq 0 -and $o -match 'free 0')
        Run $d1 @('-Sessions', $sp, '-Capacity', '6')
        Check 'AC1 sessions file counts working sessions (6 - 5 = 1 brief)' ($code -eq 0 -and (Briefs).Count -eq 1)
        Set-Content $sp '{ not json'
        Run $d1 @('-Sessions', $sp)
        Check 'AC6 damaged sessions file: message, no briefs, non-zero' ($code -ne 0 -and $o -match 'damaged' -and (Briefs).Count -eq 0)
        $lpGood = Get-Content $lp -Raw; Set-Content $lp '{ not json'
        Run $d1 @()
        Check 'AC6 damaged ledger: message, no briefs, non-zero' ($code -ne 0 -and $o -match 'damaged' -and (Briefs).Count -eq 0)
        Check 'AC6 damaged ledger is not changed' ((Get-Content $lp -Raw) -match 'not json')
        Set-Content $lp $lpGood -NoNewline
        # AC7 naming report
        Run $d1 @()
        Check 'AC7 old names are listed with a suggestion' ($o -match 'claude/old-random-name -> suggested tmp-old-random-name' -and $o -match 'claude/audit-move-11-20750f -> suggested t-cv-move-11')
        Check 'AC7 main, merge/*, scheme names are not listed' ($o -notmatch '(?m)^\s+main ->' -and $o -notmatch 'merge/wave3 ->' -and $o -notmatch 'claude/t-cv-t-9-aaaaaa ->' -and $o -notmatch 'claude/t-cv-t-8-bbbbbb ->')
        # -Json
        Run $d1 @('-Json', '-Capacity', '2')
        $j = $null; try { $j = $o | ConvertFrom-Json } catch { }
        Check '-Json is valid and has briefs' ($j -and @($j.briefs).Count -eq 2 -and $j.briefs[0].branch_name -and $j.briefs[0].source_branch -eq 'main' -and @($j.naming).Count -eq 2)
        # AC8 nothing changed
        Set-Content $sp (ConvertTo-Json -InputObject $recs)
        function Snap { (Get-FileHash $lp).Hash + (Get-FileHash $sp).Hash + (@(Get-ChildItem $d1, $d2, $d3, $d4 | ForEach-Object { (Get-FileHash $_.FullName).Hash }) -join '') + ((Invoke-Git $repo @('branch', '-a', '-v')).Out -join ';') + ((Invoke-Git $repo @('worktree', 'list', '--porcelain')).Out -join ';') + ((Invoke-Git $repo @('status', '--short')).Out -join ';') }
        $before = Snap
        Run $d1 @('-Sessions', $sp, '-Capacity', '9'); Run $d2 @(); Run $d3 @('-Json')
        Check 'AC8 no change to ledger, sessions file, tickets, branches, worktrees' ($before -eq (Snap))
    } finally {
        $null = & git -C $repo worktree prune 2>&1
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }
$res = Get-Next
if ($Json) {
    $res | ConvertTo-Json -Depth 6
} else { Write-Next $res }
exit $res.Code
