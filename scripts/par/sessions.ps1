# par sessions (CV-PAR-9): list finished sessions that are safe to delete in the app. It only lists.
# Usage: scripts/par.ps1 sessions [-MainBranch main]
#        scripts/par.ps1 sessions -SelfTest
# Reads the ledger (.par/state.json, field 'session') and git. Changes no branch, worktree, ledger or ticket file.
# A script cannot delete a session: only the app's session tools can, and the user approves each delete.
# A ledger entry is DELETE when: session id is set, branch exists and is merged into main, the worktree is clean
# or gone, and state is merged, cleaned or done. Everything else is KEEP with a reason.
# Output: one line per session (DECISION ticket session reason), then a last line with only the DELETE ids
# (space separated; an empty line when there are none).
# Exit codes: 0 ok, 1 ledger missing or damaged (no DELETE row is printed), 2 bad usage.
param(
    [string]$MainBranch = 'main',
    [string]$Root,          # repo to inspect (default: the repo of the current folder). Used by the self-test.
    [string]$LedgerPath,    # ledger file (default: <main checkout>/.par/state.json). Used by the self-test.
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'common.ps1')

$script:DoneStates = @('merged', 'cleaned', 'done')

# Runs git in a folder. Returns @{ Code; Out }. Never throws on a non-zero exit. Callers pass read-only commands only.
function Invoke-Git([string]$Dir, [string[]]$GitArgs) {
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = & git -C $Dir @GitArgs 2>&1 | ForEach-Object { "$_" }; $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $old }
    @{ Code = $code; Out = @($out) }
}

# Decides one ledger entry. Returns @{ Decision = 'DELETE'|'KEEP'; Reason }.
function Get-SessionDecision($Entry, [string]$MainPath, [string]$Main) {
    $keep = { param($r) @{ Decision = 'KEEP'; Reason = $r } }
    if (-not $Entry.session) { return (& $keep 'no session id') }
    $branch = "$($Entry.branch)"
    if (-not $branch) { return (& $keep 'branch unknown') }
    $state = "$($Entry.state)"
    if ($script:DoneStates -notcontains $state) { return (& $keep "state still active ($(if ($state) { $state } else { 'not set' }))") }
    if ((Invoke-Git $MainPath @('rev-parse', '--verify', '--quiet', "refs/heads/$branch")).Code -ne 0) { return (& $keep 'branch unknown (not in this repo)') }
    $m = Invoke-Git $MainPath @('merge-base', '--is-ancestor', "refs/heads/$branch", "refs/heads/$Main")
    if ($m.Code -eq 1) { return (& $keep "unmerged (commits not in $Main)") }
    if ($m.Code -ne 0) { return (& $keep 'merge state unknown') }
    if ($Entry.worktree) {
        $wt = "$($Entry.worktree)"
        if (-not [IO.Path]::IsPathRooted($wt)) { $wt = Join-Path $MainPath $wt }
        if (Test-Path -LiteralPath $wt) {
            $st = Invoke-Git $wt @('status', '--porcelain', '--untracked-files=all')
            if ($st.Code -ne 0) { return (& $keep 'worktree state unknown') }
            if (@($st.Out | Where-Object { $_ }).Count) { return (& $keep 'dirty worktree') }
            return @{ Decision = 'DELETE'; Reason = "$state, branch merged, worktree clean" }
        }
    }
    @{ Decision = 'DELETE'; Reason = "$state, branch merged, worktree gone" }
}

function Invoke-Sessions {
    $dir = if ($Root) { $Root } else { Get-RepoRoot -From (Get-Location).Path }
    $wl = Invoke-Git $dir @('worktree', 'list', '--porcelain')
    if ($wl.Code -ne 0 -or -not ($wl.Out | Where-Object { $_ -like 'worktree *' })) { Write-Host "Not a git repository: $dir"; return 2 }
    $mainPath = (@($wl.Out | Where-Object { $_ -like 'worktree *' })[0]).Substring(9)
    $path = if ($LedgerPath) { $LedgerPath } else { Join-Path $mainPath '.par/state.json' }
    $r = Read-Ledger $path
    if (-not $r.Ok) { Write-Host $r.Error; Write-Host 'No sessions are listed. Fix or remove the ledger first.'; return 1 }
    if ($r.Missing) { Write-Host "No ledger ($path). No sessions are listed. 'plan -Note <ticket> session <id>' creates it."; return 1 }
    $ids = @()
    foreach ($k in $r.Entries.Keys) {
        $e = $r.Entries[$k]
        $d = Get-SessionDecision $e $mainPath $MainBranch
        $sid = if ($e.session) { "$($e.session)" } else { '-' }
        Write-Host ('{0,-6} {1,-12} {2,-45} {3}' -f $d.Decision, $k, $sid, $d.Reason)
        if ($d.Decision -eq 'DELETE') { $ids += $sid }
    }
    Write-Host ($ids -join ' ')
    return 0
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-sessions-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $psExe = (Get-Process -Id $PID).Path
    try {
        $repo = Join-Path $tmp 'repo'; $lp = Join-Path $tmp 'led/state.json'
        function G([string]$d, [string[]]$a) { $x = Invoke-Git $d (@('-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'commit.gpgsign=false') + $a); if ($x.Code -ne 0) { throw "git $($a -join ' '): $($x.Out -join ' ')" } }
        New-Item -ItemType Directory -Path $repo | Out-Null
        G $repo @('init', '-q', '-b', 'main'); G $repo @('commit', '-q', '--allow-empty', '-m', 'init')
        function Add-Wt([string]$name) { $p = Join-Path $tmp $name; G $repo @('worktree', 'add', '-q', '-b', $name, $p); $p }
        $wtOk = Add-Wt 'b-ok'                                   # merged, clean
        $null = Add-Wt 'b-gone'; G $repo @('worktree', 'remove', (Join-Path $tmp 'b-gone'))   # merged, worktree gone
        $wtAhead = Add-Wt 'b-ahead'; G $wtAhead @('commit', '-q', '--allow-empty', '-m', 'x')  # unmerged
        $wtDirty = Add-Wt 'b-dirty'; Set-Content (Join-Path $wtDirty 'f.txt') 'x'              # dirty
        $null = Add-Wt 'b-work'; $null = Add-Wt 'b-nosid'
        $ent = [ordered]@{
            'CV-T-1' = @{ session = 'local_ok';    branch = 'b-ok';    worktree = $wtOk;    state = 'merged' }
            'CV-T-2' = @{ session = 'local_gone';  branch = 'b-gone';  worktree = (Join-Path $tmp 'b-gone'); state = 'cleaned' }
            'CV-T-3' = @{ session = 'local_ahead'; branch = 'b-ahead'; worktree = $wtAhead; state = 'merged' }
            'CV-T-4' = @{ session = 'local_dirty'; branch = 'b-dirty'; worktree = $wtDirty; state = 'merged' }
            'CV-T-5' = @{ session = 'local_work';  branch = 'b-work';  worktree = (Join-Path $tmp 'b-work'); state = 'working' }
            'CV-T-6' = @{ branch = 'b-nosid'; worktree = (Join-Path $tmp 'b-nosid'); state = 'merged' }
            'CV-T-7' = @{ session = 'local_nobr';  state = 'merged' }
        }
        Write-Ledger -Entries $ent -Path $lp
        function Snapshot { (Get-FileHash $lp).Hash + '|' + ((Invoke-Git $repo @('branch', '-a', '-v')).Out -join ';') + '|' + ((Invoke-Git $repo @('worktree', 'list', '--porcelain')).Out -join ';') + '|' + (Test-Path (Join-Path $wtDirty 'f.txt')) }
        $before = Snapshot
        $o = & $psExe -NoProfile -File $PSCommandPath -Root $repo -LedgerPath $lp 2>&1 | Out-String; $code = $LASTEXITCODE
        $lines = @($o -split "`r?`n"); if ($lines[-1] -eq '') { $lines = $lines[0..($lines.Count - 2)] }
        $last = $lines[-1]
        function Row($k) { @($lines | Where-Object { $_ -match "\b$k\b" })[0] }
        Check 'AC1 merged + clean is DELETE with ticket and id' ((Row 'CV-T-1') -match '^DELETE\s+CV-T-1\s+local_ok')
        Check 'AC1 merged + worktree gone is DELETE' ((Row 'CV-T-2') -match '^DELETE\s+CV-T-2\s+local_gone')
        Check 'AC1 last line holds only the DELETE ids' ($code -eq 0 -and $last -eq 'local_ok local_gone')
        Check 'AC2 unmerged is KEEP with reason' ((Row 'CV-T-3') -match '^KEEP.*unmerged')
        Check 'AC2 dirty is KEEP with reason' ((Row 'CV-T-4') -match '^KEEP.*dirty')
        Check 'AC2 active state is KEEP with reason' ((Row 'CV-T-5') -match '^KEEP.*state still active \(working\)')
        Check 'AC2 KEEP ids are not on the last line' ($last -notmatch 'local_ahead|local_dirty|local_work')
        Check 'AC3 no session id is KEEP, no failure' ((Row 'CV-T-6') -match '^KEEP.*no session id' -and $code -eq 0)
        Check 'branch unknown is KEEP' ((Row 'CV-T-7') -match '^KEEP.*branch unknown')
        Check 'AC5 nothing changed (ledger, branches, worktrees, files)' ($before -eq (Snapshot))
        # none to delete: empty last line
        $lp2 = Join-Path $tmp 'led2/state.json'
        Write-Ledger -Entries ([ordered]@{ 'CV-T-3' = $ent['CV-T-3'] }) -Path $lp2
        $o = & $psExe -NoProfile -File $PSCommandPath -Root $repo -LedgerPath $lp2 2>&1 | Out-String
        Check 'no DELETE gives an empty last line' ($LASTEXITCODE -eq 0 -and $o -match 'KEEP' -and $o -notmatch 'DELETE' -and ($o -split "`r?`n")[-2] -eq '')
        # AC4 damaged and missing ledger
        Set-Content $lp '{ not json'
        $o = & $psExe -NoProfile -File $PSCommandPath -Root $repo -LedgerPath $lp 2>&1 | Out-String
        Check 'AC4 damaged ledger: no DELETE row, non-zero, message' ($LASTEXITCODE -ne 0 -and $o -notmatch 'DELETE' -and $o -match 'damaged')
        Check 'AC5 damaged ledger is not changed' ((Get-Content $lp -Raw) -match 'not json')
        $o = & $psExe -NoProfile -File $PSCommandPath -Root $repo -LedgerPath (Join-Path $tmp 'none/state.json') 2>&1 | Out-String
        Check 'AC4 missing ledger: no DELETE row, non-zero, message' ($LASTEXITCODE -ne 0 -and $o -notmatch 'DELETE' -and $o -match 'No ledger')
        Check 'AC5 missing ledger is not created' (-not (Test-Path (Join-Path $tmp 'none')))
    } finally {
        $null = & git -C $repo worktree prune 2>&1
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }
exit (Invoke-Sessions)
