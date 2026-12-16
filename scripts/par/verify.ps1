# Gate for one ticket's branch (CV-PAR-3). Run it as: scripts/par.ps1 check <ticket>
# Usage: scripts/par/verify.ps1 <CV-KEY-n> [-Base main] [-Branch <name>] [-ScopeOnly]
# Steps:
#   1. Find the branch (ledger entry 'branch', or -Branch) and the ticket (tickets/<key>.md).
#   2. Scope: every file in `git diff --name-only <base>...<branch>` must be in the ticket's Files
#      (a Files entry that ends with '/' covers the folder). The ticket file itself is always in scope.
#   3. Commits: every commit in <base>..<branch> must be listed in the ledger entry 'approved'
#      (a list or a comma/space separated string of SHAs, at least 7 characters each).
#   4. Go checks in a temporary detached worktree of the branch tip (your checkout is not touched):
#      go vet ./..., go vet -tags crashtest ./..., gofmt -l ., scripts/test.ps1 -Feature <component>.
#      -ScopeOnly skips this step.
# Exit code: 0 pass, 1 a finding, 2 a usage or setup error. It never changes a branch, never pushes.
# -GoCommand / -GofmtCommand replace the tools (the self-test in merge.ps1 uses fakes).
param(
    [Parameter(Position = 0)][string]$Ticket,
    [string]$Base = 'main',
    [string]$Branch,
    [string]$RepoPath,
    [string]$LedgerPath,
    [string]$GoCommand = 'go',
    [string]$GofmtCommand = 'gofmt',
    [switch]$ScopeOnly,
    [switch]$SelfTest
)
$ErrorActionPreference = 'Continue'
. (Join-Path $PSScriptRoot 'common.ps1')

function Stop-Par([string]$msg) { Write-Host $msg; exit 2 }

# CV-PAR-7: the branch name as kind and ticket (Get-BranchInfo), or 'unknown name'.
function Get-BranchLabel([string]$Name) {
    $bi = Get-BranchInfo $Name
    if (-not $bi.Known) { return 'unknown name' }
    if ($bi.Key) { return "kind $($bi.Kind), ticket $($bi.Key)" }
    "kind $($bi.Kind)"
}

if ($SelfTest) {
    $fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('par-check-selftest-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        $tmp = (Get-Item -LiteralPath $tmp).FullName
        $g = { & git -C $tmp @args *> $null; if ($LASTEXITCODE) { throw "git $args failed" } }
        & $g init -q -b main
        foreach ($kv in @(@('user.name', 'selftest'), @('user.email', 'selftest@example.invalid'), @('commit.gpgsign', 'false'))) { & $g config $kv[0] $kv[1] }
        New-Item -ItemType Directory -Path (Join-Path $tmp 'tickets') | Out-Null
        Set-Content (Join-Path $tmp 'tickets/CV-T-1.md') "| **Component** | shared |`n| **Files** | a.txt |"
        Set-Content (Join-Path $tmp 'a.txt') 'one'
        & $g add -A; & $g commit -q -m init
        $names = 'claude/t-cv-t-1-aaaaaa', 'claude/tmp-x-bbbbbb', 'claude/keen-taussig-cccccc'
        foreach ($n in $names) { & $g branch $n main }
        $before = (& git -C $tmp branch --format='%(refname:short)') -join ','
        $psExe = (Get-Process -Id $PID).Path
        $run = { param($b) ((& $psExe -NoProfile -File $PSCommandPath CV-T-1 -ScopeOnly -Branch $b -RepoPath $tmp -LedgerPath (Join-Path $tmp 'none.json') 2>&1) | Out-String) }
        Check 'known ticket branch shows kind and ticket' ((& $run $names[0]) -match 'branch name: kind t, ticket CV-T-1')
        Check 'known tmp branch shows kind' ((& $run $names[1]) -match 'branch name: kind tmp\r?\n')
        Check 'unknown name is reported, not an error' ((& $run $names[2]) -match 'branch name: unknown name')
        Check 'check changed no branch' (((& git -C $tmp branch --format='%(refname:short)') -join ',') -eq $before)
    } finally { Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue }
    if ($fails) { Write-Host "SELF-TEST FAILED: $fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'; exit 0
}

if (-not $Ticket -or $Ticket -notmatch '^CV-[A-Z]+-[A-Za-z]?\d+$') { Stop-Par 'Usage: par.ps1 check <CV-KEY-n> [-Base main] [-Branch <name>] [-ScopeOnly]' }
if (-not $RepoPath) { $RepoPath = (Get-Location).Path }
try { $root = Get-RepoRoot -From $RepoPath } catch { Stop-Par $_.Exception.Message }
function Invoke-Git { & git -C $root @args }

# ticket
$ticketRel = "tickets/$Ticket.md"
$ticketFile = Join-Path $root $ticketRel
if (-not (Test-Path -LiteralPath $ticketFile)) { Stop-Par "Ticket file not found: $ticketRel" }
$tk = Read-Ticket -Path $ticketFile
if (-not $tk.Files.Count) { Stop-Par "Ticket $Ticket has no Files field: not checkable." }

# ledger entry
if (-not $LedgerPath) { $LedgerPath = Join-Path $root '.par/state.json' }
$led = Read-Ledger -Path $LedgerPath
if (-not $led.Ok) { Stop-Par $led.Error }
$entry = $led.Entries[$Ticket]
if (-not $Branch) {
    if (-not $entry -or -not $entry.branch) { Stop-Par "No branch for ${Ticket}: the ledger has no entry. Use -Branch <name>." }
    $Branch = [string]$entry.branch
}
Invoke-Git rev-parse --verify --quiet "refs/heads/$Branch" *> $null
if ($LASTEXITCODE) { Stop-Par "Branch '$Branch' does not exist." }
Invoke-Git rev-parse --verify --quiet "refs/heads/$Base" *> $null
if ($LASTEXITCODE) { Stop-Par "Base branch '$Base' does not exist." }

$findings = New-Object System.Collections.ArrayList
function Add-Finding([string]$msg) { [void]$findings.Add($msg); Write-Host "  FINDING $msg" }

Write-Host "== check $Ticket on branch '$Branch' (base '$Base')"
Write-Host "-- branch name: $(Get-BranchLabel $Branch)"

# scope
$commits = @(Invoke-Git rev-list --reverse "$Base..$Branch")
$changed = @(Invoke-Git diff --name-only --no-renames "$Base...$Branch" | Where-Object { $_ })
function Test-InScope([string]$f) {
    if ($f -ieq $ticketRel) { return $true }
    foreach ($p in $tk.Files) {
        if ($p.EndsWith('/')) { if ($f.StartsWith($p, [StringComparison]::OrdinalIgnoreCase)) { return $true } }
        elseif ($f -ieq $p) { return $true }
    }
    $false
}
Write-Host "-- scope: $($changed.Count) changed file(s)"
if (-not $commits.Count) { Add-Finding "no commits on '$Branch' beyond '$Base': nothing to merge" }
foreach ($f in $changed) {
    if (-not (Test-InScope $f)) { Add-Finding "out of scope: $f" }
}

# commits
Write-Host "-- commits: $($commits.Count) commit(s)"
$approved = @()
if ($entry -and $entry.approved) {
    $approved = @(@($entry.approved) | ForEach-Object { "$_" -split '[,\s]+' } | Where-Object { $_.Length -ge 7 })
}
foreach ($c in $commits) {
    $ok = $false
    foreach ($a in $approved) { if ($c.StartsWith($a, [StringComparison]::OrdinalIgnoreCase)) { $ok = $true; break } }
    if (-not $ok) {
        $subj = (Invoke-Git log -1 --format=%s $c)
        Add-Finding "commit not approved in the ledger: $($c.Substring(0, 9)) $subj"
    }
}

# go checks
if ($ScopeOnly) {
    Write-Host '-- go checks: skipped (-ScopeOnly)'
} elseif (-not $commits.Count) {
    Write-Host '-- go checks: skipped (no commits)'
} else {
    $wt = Join-Path ([IO.Path]::GetTempPath()) ('par-check-' + [guid]::NewGuid().ToString('N').Substring(0, 12))
    Invoke-Git worktree add --detach --quiet $wt $Branch *> $null
    if ($LASTEXITCODE -or -not (Test-Path -LiteralPath $wt)) {
        Add-Finding 'could not make a temporary worktree for the Go checks'
    } else {
        Push-Location -LiteralPath $wt
        try {
            Write-Host "-- go checks in a temporary worktree of '$Branch'"
            & $GoCommand vet ./...
            if ($LASTEXITCODE) { Add-Finding 'go vet failed' }
            & $GoCommand vet -tags crashtest ./...
            if ($LASTEXITCODE) { Add-Finding 'go vet -tags crashtest failed' }
            $fmt = @(& $GofmtCommand -l . | Where-Object { $_ })
            if ($fmt.Count) { $fmt | ForEach-Object { Add-Finding "gofmt: $_" } }
            $feature = $tk.Component
            $ts = Join-Path $wt 'scripts/test.ps1'
            if (-not $feature) {
                Add-Finding 'ticket has no Component: no feature to test'
            } elseif (-not (Test-Path -LiteralPath $ts)) {
                Add-Finding 'scripts/test.ps1 not found on the branch'
            } else {
                $psExe = (Get-Process -Id $PID).Path
                & $psExe -NoProfile -File $ts -Feature $feature
                $code = $LASTEXITCODE
                if ($code -eq 2) {
                    # test.ps1 has no feature of this name: fall back to the -short gate for everything
                    Write-Host "   no feature '$feature' in test.ps1: running go test -short ./... instead"
                    & $GoCommand test -count=1 -short ./...
                    $code = $LASTEXITCODE
                }
                if ($code) { Add-Finding "tests failed (feature $feature)" }
            }
        } finally {
            Pop-Location
            Invoke-Git worktree remove --force $wt *> $null
            if (Test-Path -LiteralPath $wt) { Remove-Item -LiteralPath $wt -Recurse -Force -ErrorAction SilentlyContinue }
            Invoke-Git worktree prune *> $null
        }
    }
}

if ($findings.Count) { Write-Host "CHECK FAILED: $($findings.Count) finding(s)"; exit 1 }
Write-Host 'CHECK PASSED'
exit 0
