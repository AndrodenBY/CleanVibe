# Commit a finished ticket when every gate passes (CV-PAR-12). Run it as: scripts/par.ps1 done <ticket> -Approved
# Usage: scripts/par/done.ps1 <CV-KEY-n> -Approved [-DryRun] [-Full]
#        scripts/par/done.ps1 -SelfTest
# Run it in the writer's worktree, as the last step. Details: docs/parallel-work/done.md
# Gates, in order:
#   1. The branch is not main and the worktree is not the main checkout.
#   2. The ticket has no unticked "- [ ]" line and its Status is Done.
#   3. Every changed or untracked file is in the ticket's Files field, or is the ticket file.
#   4. gofmt (changed .go files), go vet, go vet -tags crashtest, go test -short, and the -SelfTest of every
#      changed .ps1 file that has one. -Full adds the full go test suite.
#   5. The git index is not locked.
# All pass: stage the allowed files by path and commit "[CV-KEY-n]: <ticket title>". Nothing else.
# It never pushes, merges, rebases, resets or amends, adds no Co-Authored-By line, and keeps the repo's git identity.
# -Approved is the standing approval of the user. Without it only -DryRun runs (it commits nothing).
# Without -DryRun the ledger field 'approval' of the ticket must say "wave N", the ticket's Wave (CV-PAR-15).
# One approval covers one wave. A merge into main is never covered.
# After the commit it records the full SHA in the ledger field 'approved' (appended) and sets state ready (CV-PAR-14).
# A damaged ledger leaves the commit in place, prints the error and exits 1.
# Exit code: 0 done (or dry run passed), 1 a gate failed or the ledger could not be updated, 2 refused or usage error.
param(
    [Parameter(Position = 0)][string]$Ticket,
    [switch]$Approved,
    [switch]$DryRun,
    [switch]$Full,
    [string]$RepoPath,
    [string]$LedgerPath,          # ledger file; default <main checkout>/.par/state.json (used by -SelfTest)
    [string]$GoCommand = 'go',
    [string]$GofmtCommand = 'gofmt',
    [switch]$SelfTest
)
$ErrorActionPreference = 'Continue'
. (Join-Path $PSScriptRoot 'common.ps1')

function Stop-Par([string]$msg) { Write-Host $msg; exit 2 }

$authRule = 'par done commits only with -Approved. The user gives that approval in chat ("the user approved par done auto-commit on this branch for <ticket>"). Without it, no commit is allowed (global rule: no commit without approval). Use -DryRun to see the gates.'

if ($SelfTest) {
    $fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $base = Join-Path ([IO.Path]::GetTempPath()) ('par-done-selftest-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $base | Out-Null
    try {
        $base = (Get-Item -LiteralPath $base).FullName
        $main = Join-Path $base 'main'; $wt = Join-Path $base 'wt'
        New-Item -ItemType Directory -Path $main | Out-Null
        $gm = { & git -C $main @args *> $null; if ($LASTEXITCODE) { throw "git $args failed" } }
        $gw = { & git -C $wt @args }
        & $gm init -q -b main
        foreach ($kv in @(@('user.name', 'selftest'), @('user.email', 'selftest@example.invalid'), @('commit.gpgsign', 'false'))) { & $gm config $kv[0] $kv[1] }
        # stubs: the real go and gofmt are never run
        Set-Content (Join-Path $base 'gostub.ps1') 'if ($env:PAR_STUB_FAIL) { Write-Host "stub go failing: $args"; exit 1 }; exit 0'
        Set-Content (Join-Path $base 'fmtstub.ps1') 'if ($env:PAR_STUB_FMT) { "x.go" }'
        $goStub = Join-Path $base 'gostub.ps1'; $fmtStub = Join-Path $base 'fmtstub.ps1'
        New-Item -ItemType Directory -Path (Join-Path $main 'tickets') | Out-Null
        $tPath = 'tickets/CV-T-1.md'
        # UTF-8 without BOM, like the real tickets: Set-Content in PS 5.1 writes ANSI and hides a wrong read (CV-PAR-21)
        $setT = { param($status, $box) [IO.File]::WriteAllText((Join-Path $wt $tPath), "# CV-T-1 $([char]0x2014) Demo title`n`n| **Key** | CV-T-1 |`n| **Status** | $status |`n| **Files** | ``a.txt``, ``x.go``, ``s.ps1`` |`n| **Wave** | 2 |`n`n- [$box] **AC1** thing") }
        Set-Content (Join-Path $main $tPath) "# CV-T-1 $([char]0x2014) Demo title`n`n| **Key** | CV-T-1 |`n| **Status** | To Do |`n| **Files** | ``a.txt``, ``x.go``, ``s.ps1`` |`n`n- [ ] **AC1** thing"
        Set-Content (Join-Path $main 'a.txt') 'one'; Set-Content (Join-Path $main 'x.go') 'package x'
        & $gm add -A; & $gm commit -q -m init
        & $gm worktree add -q -b claude/t-cv-t-1-aaaaaa $wt
        $psExe = (Get-Process -Id $PID).Path
        $run = { param($repo, [string[]]$more) $o = (& $psExe -NoProfile -File $PSCommandPath CV-T-1 -RepoPath $repo -GoCommand $goStub -GofmtCommand $fmtStub @more 2>&1 | Out-String); @{ Code = $LASTEXITCODE; Out = $o } }
        $head = { (& $gw rev-parse HEAD) }
        $led = Join-Path $base 'ledger/state.json'   # never the real ledger
        $run0 = $run; $run = { param($repo, [string[]]$more) & $run0 $repo (@('-LedgerPath', $led) + $more) }
        $h0 = & $head
        Set-Content (Join-Path $wt 'a.txt') 'two'

        # AC6 approval
        & $setT 'Done' 'x'
        $r = & $run $wt @()
        Check 'AC6 no -Approved is refused with the rule' ($r.Code -ne 0 -and $r.Out -match 'standing|-Approved' -and $r.Out -match 'no commit without approval')
        $r = & $run $wt @('-DryRun')
        Check 'AC6 -DryRun works without -Approved' ($r.Code -eq 0 -and $r.Out -match '\[CV-T-1\]: Demo title')
        Check 'AC6 dry run commits nothing' ((& $head) -eq $h0)

        # AC2 ticket gate
        & $setT 'Done' ' '
        $r = & $run $wt @('-Approved')
        Check 'AC2 unticked AC names gate 2' ($r.Code -eq 1 -and $r.Out -match 'gate 2' -and $r.Out -match 'unticked')
        & $setT 'In Progress' 'x'
        $r = & $run $wt @('-Approved')
        Check 'AC2 Status not Done names gate 2' ($r.Code -eq 1 -and $r.Out -match 'gate 2' -and $r.Out -match 'Status')
        Check 'AC2 nothing committed' ((& $head) -eq $h0)
        Check 'PAR-14 AC2 failed gate leaves no ledger' (-not (Test-Path -LiteralPath $led))
        & $setT 'Done' 'x'

        # PAR-15 approval per wave
        $r = & $run $wt @('-Approved')
        Check 'PAR-15 AC3 no approval in the ledger is refused and named' ($r.Code -eq 2 -and $r.Out -match 'no approval' -and (& $head) -eq $h0 -and -not (& $gw diff --cached --name-only))
        New-Item -ItemType Directory -Path (Split-Path $led) | Out-Null
        $setA = { param($text) Write-Ledger -Entries ([ordered]@{ 'CV-T-1' = @{ approval = $text } }) -Path $led }
        & $setA 'wave 3, 2026-12-17: I approve par done auto-commit for wave 3'
        $r = & $run $wt @('-Approved')
        Check 'PAR-15 AC4 approval for wave 3 does not cover a wave 2 ticket' ($r.Code -eq 2 -and $r.Out -match 'wave 3' -and $r.Out -match 'wave 2' -and (& $head) -eq $h0)
        $r = & $run $wt @('-DryRun')
        Check 'PAR-15 dry run needs no approval' ($r.Code -eq 0)
        $good = 'wave 2, 2026-12-17: I approve par done auto-commit for wave 2'
        & $setA $good

        # AC3 stray file
        Set-Content (Join-Path $wt 'full_test.log') 'noise'
        $r = & $run $wt @('-Approved')
        Check 'AC3 stray file stops and is listed' ($r.Code -eq 1 -and $r.Out -match 'gate 3' -and $r.Out -match 'full_test\.log')
        Check 'AC3 nothing committed or staged' ((& $head) -eq $h0 -and -not (& $gw diff --cached --name-only))
        Remove-Item (Join-Path $wt 'full_test.log')

        # AC4 failing checks
        $env:PAR_STUB_FAIL = '1'
        $r = & $run $wt @('-Approved')
        Check 'AC4 failing go check is shown' ($r.Code -eq 1 -and $r.Out -match 'gate 4' -and $r.Out -match 'go vet')
        $env:PAR_STUB_FAIL = $null
        $env:PAR_STUB_FMT = '1'
        Set-Content (Join-Path $wt 'x.go') 'package  x'
        $r = & $run $wt @('-Approved')
        Check 'AC4 gofmt finding is shown' ($r.Code -eq 1 -and $r.Out -match 'gate 4' -and $r.Out -match 'gofmt')
        $env:PAR_STUB_FMT = $null
        Set-Content (Join-Path $wt 'x.go') 'package x'
        Set-Content (Join-Path $wt 's.ps1') 'param([switch]$SelfTest); if ($SelfTest) { exit 1 }'
        $r = & $run $wt @('-Approved')
        Check 'AC4 failing .ps1 self-test is shown' ($r.Code -eq 1 -and $r.Out -match 'gate 4' -and $r.Out -match 's\.ps1')
        Check 'AC4 nothing committed' ((& $head) -eq $h0)
        Set-Content (Join-Path $wt 's.ps1') 'param([switch]$SelfTest); if ($SelfTest) { exit 0 }'

        # gate 5 lock
        $lock = Join-Path ((& $gw rev-parse --absolute-git-dir)) 'index.lock'
        Set-Content $lock ''
        $r = & $run $wt @('-Approved')
        Check 'gate 5 locked index stops' ($r.Code -eq 1 -and $r.Out -match 'gate 5')
        Remove-Item $lock

        # AC5 main checkout
        Set-Content (Join-Path $main 'a.txt') 'edited'
        $r = & $run $main @('-Approved')
        Check 'AC5 main checkout is refused' ($r.Code -ne 0 -and $r.Out -match 'gate 1')
        Remove-Item (Join-Path $main 'a.txt'); & $gm checkout -q -- a.txt

        # PAR-15 damaged ledger: approval cannot be read, so refuse before any commit
        Set-Content $led '{ not json'
        $r = & $run $wt @('-Approved')
        Check 'PAR-15 damaged ledger refuses and commits nothing' ($r.Code -eq 2 -and (& $head) -eq $h0)
        & $setA $good

        # AC1 success + AC7
        $r = & $run $wt @('-Approved')
        Check 'AC1 exits 0' ($r.Code -eq 0)
        $e = (Read-Ledger $led).Entries['CV-T-1']
        Check 'PAR-14 AC1 ledger approved is the new SHA, state ready' ($e.approved -eq (& $head) -and $e.state -eq 'ready')
        $v = (& $psExe -NoProfile -File (Join-Path $PSScriptRoot 'verify.ps1') CV-T-1 -ScopeOnly -Branch claude/t-cv-t-1-aaaaaa -RepoPath $main -LedgerPath $led 2>&1 | Out-String)
        Check 'PAR-14 AC4 par check commits step passes with no manual edit' ($v -notmatch 'commit not approved')
        Check 'AC1 one commit on top' (((& $gw rev-list "$h0..HEAD") | Measure-Object).Count -eq 1)
        Check 'AC1 message' ((& $gw log -1 --format=%s) -eq '[CV-T-1]: Demo title')
        $files = @(& $gw show --name-only --format= HEAD | Sort-Object)
        Check 'AC1 only the changed files' (($files -join ',') -eq 'a.txt,s.ps1,tickets/CV-T-1.md')
        Check 'AC1 tree is clean after' (-not (& $gw status --porcelain))
        $msg = (& $gw log -1 --format=%B) -join "`n"
        Check 'AC7 no Co-Authored-By' ($msg -notmatch '(?i)co-authored-by')
        Check 'AC7 repo identity' ((& $gw log -1 --format='%an <%ae>') -eq 'selftest <selftest@example.invalid>')
        Check 'AC7 main untouched' ((& git -C $main rev-parse main) -eq $h0)
    } finally {
        $env:PAR_STUB_FAIL = $null; $env:PAR_STUB_FMT = $null
        Remove-Item -LiteralPath $base -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($fails) { Write-Host "SELF-TEST FAILED: $fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'; exit 0
}

if (-not $Ticket -or $Ticket -notmatch '^CV-[A-Z]+-[A-Za-z]?\d+$') { Stop-Par 'Usage: par.ps1 done <CV-KEY-n> -Approved [-DryRun] [-Full]' }
if (-not $Approved -and -not $DryRun) { Stop-Par "REFUSED. $authRule" }
if (-not $RepoPath) { $RepoPath = (Get-Location).Path }
try { $root = Get-RepoRoot -From $RepoPath } catch { Stop-Par $_.Exception.Message }
function Invoke-Git { & git -C $root @args }

$failed = New-Object System.Collections.ArrayList
function Add-Fail([int]$gate, [string]$msg) { [void]$failed.Add("gate ${gate}: $msg"); Write-Host "  FAILED gate ${gate}: $msg" }
function Stop-Gates { Write-Host "DONE REFUSED: $($failed.Count) gate problem(s), nothing committed"; exit 1 }

Write-Host "== done $Ticket$(if ($DryRun) { ' (dry run)' })"

# gate 1: branch and worktree
$branch = (Invoke-Git rev-parse --abbrev-ref HEAD) | Select-Object -First 1
$gitDir = (Invoke-Git rev-parse --absolute-git-dir) | Select-Object -First 1
$common = (Invoke-Git rev-parse --path-format=absolute --git-common-dir) | Select-Object -First 1
if ($branch -eq 'main' -or $branch -eq 'HEAD') { Add-Fail 1 "branch is '$branch'" }
if ((Resolve-Path -LiteralPath $gitDir).Path -eq (Resolve-Path -LiteralPath $common).Path) { Add-Fail 1 'this is the main checkout, not a worktree' }
if ($failed.Count) { Stop-Gates }
Write-Host "-- gate 1 ok: branch '$branch' in a worktree"

# gate 2: ticket
$ticketRel = "tickets/$Ticket.md"
$ticketFile = Join-Path $root $ticketRel
if (-not (Test-Path -LiteralPath $ticketFile)) { Add-Fail 2 "ticket file not found: $ticketRel"; Stop-Gates }
$text = Get-Content -LiteralPath $ticketFile -Raw -Encoding UTF8
$tk = Read-Ticket -Path $ticketFile
if ($tk.Key -ne $Ticket) { Add-Fail 2 "ticket Key is '$($tk.Key)', not $Ticket" }
$open = @([regex]::Matches($text, '(?m)^\s*- \[ \].*$') | ForEach-Object { $_.Value.Trim() })
if ($open.Count) { Add-Fail 2 "$($open.Count) unticked acceptance criteria:"; $open | ForEach-Object { Write-Host "    $_" } }
if ($tk.Status -ne 'Done') { Add-Fail 2 "Status is '$($tk.Status)', not Done" }
if (-not $tk.Files.Count) { Add-Fail 2 'ticket has no Files field' }
$title = ''
$m = [regex]::Match($text, '(?m)^#\s+CV-\S+\s*[\u2014\u2013-]+\s*(.+?)\s*$')
if ($m.Success) { $title = $m.Groups[1].Value } else { Add-Fail 2 ('no "# CV-KEY ' + [char]0x2014 + ' title" heading in the ticket') }
if ($failed.Count) { Stop-Gates }
Write-Host '-- gate 2 ok: all criteria ticked, Status Done'

# approval: one recorded approval per wave (CV-PAR-15). A dry run commits nothing, so it needs none.
if (-not $LedgerPath) { $LedgerPath = Join-Path (Split-Path $common -Parent) '.par/state.json' }   # the main checkout holds .par/
if (-not $DryRun) {
    $apLed = Read-Ledger -Path $LedgerPath
    if (-not $apLed.Ok) { Stop-Par "REFUSED. The ledger is damaged, so the approval for $Ticket cannot be read: $($apLed.Error)" }
    $ap = if ($apLed.Entries.Contains($Ticket)) { "$($apLed.Entries[$Ticket].approval)".Trim() } else { '' }
    if (-not $ap) { Stop-Par "REFUSED. no approval in the ledger for $Ticket. The user approves per wave. Record it first: par plan -Note $Ticket approval '<wave N, date, the user words>'. Nothing is committed." }
    if ($null -eq $tk.Wave) { Stop-Par "REFUSED. $Ticket has no Wave number in its ticket file, so the approval cannot be matched to a wave. Nothing is committed." }
    $apWave = [regex]::Match($ap, '(?i)\bwave\s*(\d+)\b')
    if (-not $apWave.Success -or [int]$apWave.Groups[1].Value -ne $tk.Wave) { Stop-Par "REFUSED. the approval for $Ticket is not for wave $($tk.Wave) (it says: $ap). One approval covers one wave. Nothing is committed." }
    Write-Host "-- approval ok: wave $($tk.Wave)"
}

# gate 3: scope
$changed = @(@(Invoke-Git diff --name-only --no-renames HEAD) + @(Invoke-Git ls-files --others --exclude-standard) | Where-Object { $_ } | Sort-Object -Unique)
function Test-InScope([string]$f) {
    if ($f -ieq $ticketRel) { return $true }
    foreach ($p in $tk.Files) {
        if ($p.EndsWith('/')) { if ($f.StartsWith($p, [StringComparison]::OrdinalIgnoreCase)) { return $true } }
        elseif ($f -ieq $p) { return $true }
    }
    $false
}
foreach ($f in $changed) { if (-not (Test-InScope $f)) { Add-Fail 3 "file is not in Files: $f" } }
if (-not $changed.Count) { Add-Fail 3 'no changed files: nothing to commit' }
if ($failed.Count) { Stop-Gates }
Write-Host "-- gate 3 ok: $($changed.Count) file(s) in scope"

# gate 4: checks
Push-Location -LiteralPath $root
try {
    $goFiles = @($changed | Where-Object { $_ -like '*.go' -and (Test-Path -LiteralPath (Join-Path $root $_)) })
    if ($goFiles.Count) {
        $fmt = @(& $GofmtCommand -l @goFiles | Where-Object { $_ })
        foreach ($f in $fmt) { Add-Fail 4 "gofmt: $f" }
    }
    foreach ($cmd in @(@('vet', './...'), @('vet', '-tags', 'crashtest', './...'), @('test', '-short', '-count=1', './...'))) {
        & $GoCommand @cmd
        if ($LASTEXITCODE) { Add-Fail 4 "go $($cmd -join ' ') failed" }
    }
    if ($Full) {
        & $GoCommand test -count=1 ./...
        if ($LASTEXITCODE) { Add-Fail 4 'go test -count=1 ./... (full) failed' }
    }
    $psExe = (Get-Process -Id $PID).Path
    foreach ($f in ($changed | Where-Object { $_ -like '*.ps1' })) {
        $p = Join-Path $root $f
        if ((Test-Path -LiteralPath $p) -and ((Get-Content -LiteralPath $p -Raw) -match '\[switch\]\s*\$SelfTest')) {
            & $psExe -NoProfile -File $p -SelfTest
            if ($LASTEXITCODE) { Add-Fail 4 "$f -SelfTest failed" }
        }
    }
} finally { Pop-Location }
if ($failed.Count) { Stop-Gates }
Write-Host '-- gate 4 ok: checks pass'

# gate 5: commit lock
if (Test-Path -LiteralPath (Join-Path $gitDir 'index.lock')) { Add-Fail 5 'git index is locked (index.lock exists): another git process may run'; Stop-Gates }
Write-Host '-- gate 5 ok: index is free'

$msg = "[${Ticket}]: $title"
if ($DryRun) {
    Write-Host "DRY RUN: would commit $($changed.Count) file(s) as '$msg':"
    $changed | ForEach-Object { Write-Host "  $_" }
    exit 0
}
# ponytail: add -A with a path stages deletions too; only allowed paths are named.
Invoke-Git add -A -- @changed
if ($LASTEXITCODE) { Write-Host 'git add failed'; exit 1 }
$env:PAR_APPROVED = '1'   # the writer-guard Git hooks (install-hooks.ps1) let this one commit through
Invoke-Git commit -q -m $msg
$commitCode = $LASTEXITCODE
$env:PAR_APPROVED = $null
if ($commitCode) { Write-Host "git commit failed (exit $commitCode)"; exit 1 }
Write-Host "DONE: committed '$msg' ($((Invoke-Git rev-parse --short HEAD)))"

# ledger: the main checkout holds .par/ (the worktree has its own copy that nobody reads)
$sha = (Invoke-Git rev-parse HEAD) | Select-Object -First 1
$led = Read-Ledger -Path $LedgerPath
if (-not $led.Ok) { Write-Host "LEDGER ERROR: $($led.Error)"; Write-Host "The commit $sha stays. The ledger is not changed. Fix or remove $LedgerPath, then set 'approved' to the SHA and state to ready."; exit 1 }
try {
    if (-not $led.Entries.Contains($Ticket)) { $led.Entries[$Ticket] = @{} }
    $e = $led.Entries[$Ticket]
    $prev = @(@($e.approved) | ForEach-Object { "$_" -split '[,\s]+' } | Where-Object { $_ })
    $e.approved = (@($prev) + $sha) -join ','   # ponytail: one string; verify.ps1 splits on commas
    $e.state = 'ready'
    Write-Ledger -Entries $led.Entries -Path $LedgerPath
} catch { Write-Host "LEDGER ERROR: $($_.Exception.Message)"; Write-Host "The commit $sha stays."; exit 1 }
Write-Host "Ledger: $Ticket approved $sha, state ready"
exit 0
