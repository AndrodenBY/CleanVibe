# Merge one ticket's branch into the current integration branch, after the gate (CV-PAR-3).
# Usage: scripts/par.ps1 merge <CV-KEY-n> [-Base main] [-Branch <name>]
#        scripts/par.ps1 merge -Final      (full suite once, after the last merge of a wave)
#        scripts/par/merge.ps1 -SelfTest   (temporary repo and fake go: seconds, no real repo touched)
# Steps for a ticket:
#   1. Refuse when the current branch is main/master/-Base, is detached, or the tree has tracked changes.
#   2. Run verify.ps1 (the `check` command). A finding stops here: nothing is merged.
#   3. git merge --no-ff --no-commit <branch>. On a conflict: list the files, git merge --abort, stop.
#   4. go test -count=1 -short ./... on the merged tree, under the gate lock (CV-PAR-16). On a failure: git merge --abort, stop.
#   5. git commit --no-edit: the merge commit, nothing else.
# It never pushes, never uses `git add -A`, never moves main. Fast-forwarding main is a manual, approved step.
# Gate lock (CV-PAR-16): every go test run takes .par/gate.lock. A second run waits -WaitMinutes, then exits 2.
# A failing test is run once more by name. If it passes the second time, it is reported as flaky.
# Exit code: 0 done, 1 a finding or a failed step (tree restored), 2 a usage or setup error (also: lock wait timeout).
param(
    [Parameter(Position = 0)][string]$Ticket,
    [switch]$Final,
    [string]$Base = 'main',
    [string]$Branch,
    [string]$RepoPath,
    [string]$LedgerPath,
    [string]$GoCommand = 'go',
    [string]$GofmtCommand = 'gofmt',
    [double]$WaitMinutes = 30,
    [switch]$SelfTest
)
$ErrorActionPreference = 'Continue'
. (Join-Path $PSScriptRoot 'common.ps1')
$psExe = (Get-Process -Id $PID).Path

function Stop-Par([string]$msg, [int]$code = 2) { Write-Host $msg; exit $code }

function Invoke-SelfTest {
    $script:fail = 0
    function Check($name, [bool]$ok) {
        if ($ok) { Write-Host "  ok   $name" } else { Write-Host "  FAIL $name"; $script:fail++; if ($script:last) { Write-Host ('       last output: ' + ($script:last -replace '\s+', ' ')) } }
    }
    $self = $PSCommandPath
    $verify = Join-Path $PSScriptRoot 'verify.ps1'
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('par-merge-selftest-' + [guid]::NewGuid().ToString('N').Substring(0, 12))
    $repo = Join-Path $tmp 'repo'
    New-Item -ItemType Directory -Path $repo | Out-Null
    $env:PAR_FAKE_DIR = $tmp
    $log = Join-Path $tmp 'calls.log'
    function G { & git -C $repo @args 2>&1 }
    function Commit-File($rel, $text, $msg) {
        $p = Join-Path $repo $rel
        $d = Split-Path $p -Parent
        if (-not (Test-Path $d)) { New-Item -ItemType Directory -Path $d | Out-Null }
        [IO.File]::WriteAllText($p, $text)
        G add -- $rel | Out-Null
        G commit -q -m $msg | Out-Null
    }
    function Ticket-Text($key, $comp, $files) {
        "# $key - demo`n`n| Field | Value |`n|---|---|`n| **Key** | $key |`n| **Status** | To Do |`n| **Component** | $comp |`n| **Files** | $files |`n"
    }
    function Run-Par($script, [string[]]$a) {
        $o = & $psExe -NoProfile -File $script @a -RepoPath $repo -LedgerPath (Join-Path $tmp 'state.json') `
            -GoCommand (Join-Path $tmp 'fakego.cmd') -GofmtCommand (Join-Path $tmp 'fakefmt.cmd') 2>&1 | Out-String
        $script:last = "[exit $LASTEXITCODE] $o"
        @{ Out = $o; Code = $LASTEXITCODE }
    }
    function Calls { if (Test-Path $log) { @(Get-Content $log) } else { @() } }
    function Flag($name, [bool]$on) {
        $f = Join-Path $tmp "$name.flag"
        if ($on) { Set-Content $f 'x' } else { Remove-Item $f -ErrorAction SilentlyContinue }
    }
    try {
        # fakes
        Set-Content (Join-Path $tmp 'fakego.cmd') @'
@echo off
echo go %* >>"%~dp0calls.log"
if exist "%~dp0repo\.par\gate.lock" echo lock-seen >>"%~dp0calls.log"
echo %* | findstr /c:"-run" >nul && (if exist "%~dp0retry-fail.flag" (echo --- FAIL: TestFlaky ^(0.00s^)& exit /b 1) else (echo ok  example/pkg 0.01s& exit /b 0))
if exist "%~dp0fail-names.flag" (echo %* | findstr /b /c:"test " >nul && (echo --- FAIL: TestFlaky ^(0.00s^)& exit /b 1))
if exist "%~dp0fail-short.flag" (echo %* | findstr /c:"-short" >nul && exit /b 1)
if exist "%~dp0fail-vet.flag" (echo %* | findstr /c:"vet" >nul && exit /b 1)
exit /b 0
'@ -Encoding ASCII
        Set-Content (Join-Path $tmp 'fakefmt.cmd') @'
@echo off
if exist "%~dp0fail-fmt.flag" echo a.go
exit /b 0
'@ -Encoding ASCII
        # repo
        G init -q -b main | Out-Null
        G config user.name 'Par Test' | Out-Null
        G config user.email 'par@test.invalid' | Out-Null
        G config core.autocrlf false | Out-Null
        Commit-File 'a.go' "line1`nline2`nline3`n" 'base a'
        Commit-File 'b.go' "package b`n" 'base b'
        Commit-File 'scripts/test.ps1' @'
param([string]$Feature)
Add-Content (Join-Path $env:PAR_FAKE_DIR 'calls.log') "test.ps1 -Feature $Feature"
if (Test-Path (Join-Path $env:PAR_FAKE_DIR 'fail-test.flag')) { exit 1 }
exit 0
'@ 'fake test.ps1'
        Commit-File 'tickets/CV-T-1.md' (Ticket-Text 'CV-T-1' 'move' '`a.go`') 'tickets 1'
        Commit-File 'tickets/CV-T-2.md' (Ticket-Text 'CV-T-2' 'move' '`a.go`') 'tickets 2'
        Commit-File 'tickets/CV-T-3.md' (Ticket-Text 'CV-T-3' 'move' '`a.go`') 'tickets 3'
        Commit-File 'tickets/CV-T-4.md' (Ticket-Text 'CV-T-4' 'move' '`b.go`') 'tickets 4'
        Commit-File 'tickets/CV-T-5.md' (Ticket-Text 'CV-T-5' 'move' '`d.go`') 'tickets 5'
        # branches: ok (T-1), out of scope (T-2), conflicting with ok (T-3), not approved (T-4), -short fails (T-5)
        G checkout -q -b feat-ok main | Out-Null;   Commit-File 'a.go' "line1 OK`nline2`nline3`n" 'ok'
        $shaOk = (G rev-parse HEAD)
        G checkout -q -b feat-out main | Out-Null;  Commit-File 'a.go' "line1`nline2 OUT`nline3`n" 'out'; Commit-File 'z.go' "package z`n" 'out z'
        $shaOut = (G rev-parse HEAD)
        G checkout -q -b feat-conf main | Out-Null; Commit-File 'a.go' "line1 CONFLICT`nline2`nline3`n" 'conf'
        $shaConf = (G rev-parse HEAD)
        G checkout -q -b feat-unapp main | Out-Null; Commit-File 'b.go' "package b2`n" 'unapproved'
        G checkout -q -b feat-short main | Out-Null; Commit-File 'd.go' "package d`n" 'short'
        $shaShort = (G rev-parse HEAD)
        G checkout -q -b integ main | Out-Null
        Write-Ledger -Path (Join-Path $tmp 'state.json') -Entries ([ordered]@{
                'CV-T-1' = @{ branch = 'feat-ok'; approved = @($shaOk) }
                'CV-T-2' = @{ branch = 'feat-out'; approved = @($shaOut) }
                'CV-T-3' = @{ branch = 'feat-conf'; approved = $shaConf.Substring(0, 8) }
                'CV-T-4' = @{ branch = 'feat-unapp'; approved = @() }
                'CV-T-5' = @{ branch = 'feat-short'; approved = @($shaShort) }
            })

        Write-Host '-- check'
        $r = Run-Par $verify @('CV-T-1')
        Check 'AC1 in-scope branch passes' ($r.Code -eq 0 -and $r.Out -match 'CHECK PASSED' -and $r.Out -notmatch 'out of scope')
        $c = Calls
        Check 'AC1 runs vet, vet crashtest and the feature tests' (($c -contains 'go vet ./... ') -and ($c -contains 'go vet -tags crashtest ./... ') -and ($c -contains 'test.ps1 -Feature move'))
        $r = Run-Par $verify @('CV-T-2')
        Check 'AC2 out-of-scope file is listed, exit non-zero' ($r.Code -eq 1 -and $r.Out -match 'out of scope: z\.go' -and $r.Out -notmatch 'out of scope: a\.go')
        $r = Run-Par $verify @('CV-T-4')
        Check 'AC3 unapproved commit is a finding' ($r.Code -eq 1 -and $r.Out -match 'commit not approved in the ledger')
        $r = Run-Par $verify @('CV-T-1', '-Branch', 'nope')
        Check 'unknown branch is a setup error' ($r.Code -eq 2)
        Flag 'fail-vet' $true
        $r = Run-Par $verify @('CV-T-1')
        Check 'failing go vet is a finding' ($r.Code -eq 1 -and $r.Out -match 'go vet failed')
        Flag 'fail-vet' $false
        Flag 'fail-fmt' $true
        $r = Run-Par $verify @('CV-T-1')
        Check 'gofmt output is a finding' ($r.Code -eq 1 -and $r.Out -match 'gofmt: a\.go')
        Flag 'fail-fmt' $false
        Flag 'fail-test' $true
        $r = Run-Par $verify @('CV-T-1')
        Check 'failing feature tests are a finding' ($r.Code -eq 1 -and $r.Out -match 'tests failed')
        Flag 'fail-test' $false
        Check 'check leaves no temporary worktree' (@(G worktree list).Count -eq 1)

        Write-Host '-- merge'
        $headBefore = (G rev-parse HEAD)
        Remove-Item $log -ErrorAction SilentlyContinue
        $r = Run-Par $self @('CV-T-1')
        $parents = @((G log -1 --format=%P) -split ' ' | Where-Object { $_ }).Count
        Check 'AC4 merge exits 0 and makes a merge commit' ($r.Code -eq 0 -and $parents -eq 2)
        Check 'AC4 -short test ran' ((Calls) -contains 'go test -count=1 -short ./... ')
        Check 'AC4 the change is in the tree' ((Get-Content (Join-Path $repo 'a.go') -Raw) -match 'line1 OK')

        $head = (G rev-parse HEAD)
        $r = Run-Par $self @('CV-T-3')
        Check 'AC5 conflict: exit 1 and the file is listed' ($r.Code -eq 1 -and $r.Out -match 'a\.go')
        Check 'AC5 conflict: HEAD unchanged, tree clean, no merge in progress' (((G rev-parse HEAD) -eq $head) -and -not (G status --porcelain) -and -not (Test-Path (Join-Path $repo '.git/MERGE_HEAD')))

        Remove-Item $log -ErrorAction SilentlyContinue
        $r = Run-Par $self @('CV-T-2')
        Check 'AC7 failing check: exit 1, nothing merged' ($r.Code -eq 1 -and ((G rev-parse HEAD) -eq $head) -and -not (Test-Path (Join-Path $repo 'z.go')))
        Check 'AC7 failing check: no -short run' (-not ((Calls) -contains 'go test -count=1 -short ./... '))

        Flag 'fail-short' $true
        $r = Run-Par $self @('CV-T-5')
        Flag 'fail-short' $false
        Check 'failing -short after a good check: exit 1, merge aborted' ($r.Code -eq 1 -and ((G rev-parse HEAD) -eq $head) -and -not (Test-Path (Join-Path $repo 'd.go')) -and -not (G status --porcelain) -and -not (Test-Path (Join-Path $repo '.git/MERGE_HEAD')))

        G checkout -q main | Out-Null
        $mainHead = (G rev-parse HEAD)
        $r = Run-Par $self @('CV-T-1')
        Check 'AC6 on main: refuses, exit 2, nothing changed' ($r.Code -eq 2 -and ((G rev-parse HEAD) -eq $mainHead) -and -not (G status --porcelain))
        G checkout -q integ | Out-Null
        Set-Content (Join-Path $repo 'a.go') 'dirty'
        $r = Run-Par $self @('CV-T-5')
        Check 'dirty tree: refuses, exit 2' ($r.Code -eq 2 -and $r.Out -match 'changes')
        G checkout -q -- a.go | Out-Null

        Write-Host '-- final'
        Remove-Item $log -ErrorAction SilentlyContinue
        $r = Run-Par $self @('-Final')
        $c = Calls
        Check 'AC8 -Final runs the full suite without -short' ($r.Code -eq 0 -and ($c -contains 'go test -count=1 ./... ') -and -not ($c -match '-short'))
        Check 'AC8 -Final prints the total time' ($r.Out -match 'Total time: \d+:\d\d')
        Flag 'fail-vet' $false

        Write-Host '-- gate lock'
        $lock = Join-Path $repo '.par/gate.lock'
        Remove-Item $log -ErrorAction SilentlyContinue
        $r = Run-Par $self @('-Final')
        Check 'AC1 lock exists during the gate and is gone after' ($r.Code -eq 0 -and ((Calls) -contains 'lock-seen ') -and -not (Test-Path $lock))
        Flag 'fail-names' $true
        Flag 'retry-fail' $true
        $r = Run-Par $self @('-Final')
        Check 'AC1 lock is gone after a failure' ($r.Code -eq 1 -and -not (Test-Path $lock))
        Check 'AC5 test failing twice: gate fails and names the test' ($r.Code -eq 1 -and $r.Out -match 'FAILED TESTS: TestFlaky' -and $r.Out -cnotmatch 'FLAKY')
        Flag 'retry-fail' $false
        Remove-Item $log -ErrorAction SilentlyContinue
        $r = Run-Par $self @('-Final')
        Check 'AC4 test failing once: gate passes, report says flaky with the name' ($r.Code -eq 0 -and $r.Out -match 'FLAKY: TestFlaky' -and (@(Calls) -match 'go test -count=1 -run .*TestFlaky'))
        Check 'flaky retry output is shown, -Final passes' ($r.Out -match 'ok  example/pkg' -and $r.Out -match 'FINAL PASSED' -and $r.Out -notmatch 'FINAL FAILED')
        $r = Run-Par $self @('CV-T-5')
        Check 'flaky -short test on merge: exit 0, merge commit made' ($r.Code -eq 0 -and $r.Out -match 'FLAKY: TestFlaky' -and (Test-Path (Join-Path $repo 'd.go')) -and @((G log -1 --format=%P) -split ' ' | Where-Object { $_ }).Count -eq 2)
        Flag 'fail-names' $false
        New-Item -ItemType Directory -Path (Split-Path $lock) -Force | Out-Null
        Set-Content $lock "$PID`n2000-01-01T00:00:00"
        $before = Get-Content $lock -Raw
        $r = Run-Par $self @('-Final', '-WaitMinutes', '0.02')
        Check 'AC2 live lock: waits, exits 2, leaves the lock alone' ($r.Code -eq 2 -and (Get-Content $lock -Raw) -eq $before)
        Set-Content $lock "2147483000`n2000-01-01T00:00:00"
        $r = Run-Par $self @('-Final', '-WaitMinutes', '0.02')
        Check 'AC3 stale lock: replaced with a warning, gate runs' ($r.Code -eq 0 -and $r.Out -match 'stale' -and -not (Test-Path $lock))
    } finally {
        Remove-Item Env:PAR_FAKE_DIR -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fail) { Write-Host "SELF-TEST FAILED ($script:fail)"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }

if (-not $RepoPath) { $RepoPath = (Get-Location).Path }
try { $root = Get-RepoRoot -From $RepoPath } catch { Stop-Par $_.Exception.Message }
function Invoke-Git { & git -C $root @args }

# Gate lock + one retry for a load failure (CV-PAR-16). Returns the exit code, or -1 on a lock timeout.
# ponytail: stale-lock removal is not atomic (two waiters may both replace it); PID reuse is not checked.
function Invoke-Gate([string[]]$GoArgs) {
    $lockDir = Join-Path $root '.par'
    $lock = Join-Path $lockDir 'gate.lock'
    New-Item -ItemType Directory -Path $lockDir -Force | Out-Null
    $deadline = (Get-Date).AddMinutes($WaitMinutes)
    $fs = $null
    while (-not $fs) {
        try { $fs = [IO.File]::Open($lock, 'CreateNew', 'Write', 'Read') } catch [IO.IOException] {
            $pidTxt = try { (Get-Content -LiteralPath $lock -TotalCount 1 -ErrorAction Stop) } catch { $null }
            if ($pidTxt -match '^\d+$' -and -not (Get-Process -Id ([int]$pidTxt) -ErrorAction SilentlyContinue)) {
                Write-Host "WARNING: stale gate lock (PID $pidTxt is not running). Replacing it."
                Remove-Item -LiteralPath $lock -Force -ErrorAction SilentlyContinue
                continue
            }
            if ((Get-Date) -ge $deadline) { Write-Host "LOCK TIMEOUT: another gate holds $lock (PID $pidTxt) after $WaitMinutes min."; return -1 }
            Write-Host "== waiting for the gate lock (PID $pidTxt)"
            Start-Sleep -Seconds 1
        }
    }
    try {
        $w = New-Object IO.StreamWriter($fs)
        $w.WriteLine($PID); $w.WriteLine((Get-Date -Format o)); $w.Flush(); $w.Dispose()
        Push-Location -LiteralPath $root
        try {
            $lines = New-Object 'System.Collections.Generic.List[string]'
            & $GoCommand test -count=1 @GoArgs 2>&1 | ForEach-Object { Write-Host "$_"; $lines.Add("$_") }
            $code = $LASTEXITCODE
            if (-not $code) { return 0 }
            $names = @($lines | ForEach-Object { if ($_ -match '^\s*--- FAIL: ([^\s/]+)') { $Matches[1] } } | Select-Object -Unique)
            if (-not $names.Count) { return $code }
            Write-Host "== retrying once: $($names -join ', ')"
            # Everything not sent to Write-Host becomes part of the return value (wave 2: FLAKY then FINAL FAILED).
            & $GoCommand test -count=1 -run ('^(' + ($names -join '|') + ')$') ./... 2>&1 | ForEach-Object { Write-Host "$_" }
            if ($LASTEXITCODE) { Write-Host "FAILED TESTS: $($names -join ', ')"; return $LASTEXITCODE }
            Write-Host "FLAKY: $($names -join ', ') failed once and passed on retry."
            return 0
        } finally { Pop-Location }
    } finally {
        $fs.Dispose()
        Remove-Item -LiteralPath $lock -Force -ErrorAction SilentlyContinue
    }
}

# -Final: the full suite once, with the total time.
if ($Final) {
    Write-Host '== final: full suite (no -short)'
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $code = Invoke-Gate @('./...')
    $sw.Stop()
    if ($code -eq -1) { Stop-Par 'FINAL STOPPED: the gate lock is held. Nothing ran.' 2 }
    Write-Host ('Total time: {0}:{1:00}' -f [int][math]::Floor($sw.Elapsed.TotalMinutes), $sw.Elapsed.Seconds)
    if ($code) { Stop-Par 'FINAL FAILED: the full suite has a failure.' 1 }
    Write-Host 'FINAL PASSED'
    exit 0
}

if (-not $Ticket) { Stop-Par 'Usage: par.ps1 merge <CV-KEY-n> [-Base main] [-Branch <name>]   |   par.ps1 merge -Final' }

# 1. target branch
$cur = (Invoke-Git symbolic-ref -q --short HEAD)
if (-not $cur) { Stop-Par 'REFUSED: HEAD is detached. Check out an integration branch first. Nothing changed.' }
if ($cur -in @('main', 'master', $Base)) { Stop-Par "REFUSED: the current branch is '$cur'. Merge into an integration branch, never into main. Nothing changed." }
if (@(Invoke-Git status --porcelain --untracked-files=no).Count) { Stop-Par 'REFUSED: the working tree has changes. Commit or remove them first. Nothing changed.' }

# the branch name, for the merge call (verify.ps1 finds it the same way)
if (-not $LedgerPath) { $LedgerPath = Join-Path $root '.par/state.json' }
if (-not $Branch) {
    $led = Read-Ledger -Path $LedgerPath
    if (-not $led.Ok) { Stop-Par $led.Error }
    $e = $led.Entries[$Ticket]
    if (-not $e -or -not $e.branch) { Stop-Par "No branch for $Ticket in the ledger. Use -Branch <name>." }
    $Branch = [string]$e.branch
}
if ($Branch -eq $cur) { Stop-Par "REFUSED: '$Branch' is the current branch. Nothing changed." }

# 2. the gate
$va = @($Ticket, '-Base', $Base, '-Branch', $Branch, '-RepoPath', $root, '-LedgerPath', $LedgerPath, '-GoCommand', $GoCommand, '-GofmtCommand', $GofmtCommand)
& $psExe -NoProfile -File (Join-Path $PSScriptRoot 'verify.ps1') @va
if ($LASTEXITCODE) { Stop-Par "MERGE STOPPED: check failed (exit $LASTEXITCODE). Nothing merged." 1 }

# 3. merge without a commit
$head = (Invoke-Git rev-parse HEAD)
$msg = "[$Ticket]: Merge branch '$Branch'"
Write-Host "== merge '$Branch' into '$cur'"
$mo = Invoke-Git merge --no-ff --no-commit -m $msg $Branch 2>&1 | Out-String
$mcode = $LASTEXITCODE
function Restore-Tree {
    Invoke-Git merge --abort *> $null
    if ((Invoke-Git rev-parse HEAD) -ne $head -or @(Invoke-Git status --porcelain --untracked-files=no).Count) {
        Write-Host "WARNING: the tree is not as before. Run: git -C `"$root`" reset --merge  (HEAD was $head)"
    } else { Write-Host 'Merge aborted. The tree is as it was.' }
}
if ($mcode) {
    $conf = @(Invoke-Git diff --name-only --diff-filter=U)
    Write-Host $mo
    if ($conf.Count) { Write-Host 'Conflicting files:'; $conf | ForEach-Object { Write-Host "  $_" } }
    Restore-Tree
    Stop-Par "MERGE STOPPED: '$Branch' does not merge cleanly. Resolve it by hand." 1
}
Invoke-Git rev-parse -q --verify MERGE_HEAD *> $null
if ($LASTEXITCODE) { Stop-Par "MERGE STOPPED: nothing to merge ('$Branch' is already in '$cur')." 1 }

# 4. the -short gate on the merged tree
Write-Host '== go test -short ./... on the merged tree'
$tcode = Invoke-Gate @('-short', './...')
if ($tcode -eq -1) { Restore-Tree; Stop-Par 'MERGE STOPPED: the gate lock is held. Nothing merged.' 2 }
if ($tcode) {
    Restore-Tree
    Stop-Par 'MERGE STOPPED: go test -short failed on the merged tree. Nothing merged.' 1
}

# 5. the merge commit
Invoke-Git commit --no-edit -q *> $null
if ($LASTEXITCODE) { Restore-Tree; Stop-Par 'MERGE STOPPED: git commit failed. Nothing merged.' 1 }
Write-Host "MERGED $Ticket as $((Invoke-Git rev-parse --short HEAD)) on '$cur'. Not pushed."
exit 0
