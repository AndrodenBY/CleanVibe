# Plan waves from ticket files and keep the session ledger (CV-PAR-2). Run through the dispatcher:
#   scripts/par.ps1 plan [-Max 4] [-Dir tickets]      print the waves (changes no file)
#   scripts/par.ps1 plan -Ledger                      show .par/state.json
#   scripts/par.ps1 plan -Note <ticket> <field> <value>   set one field of one ledger entry
#   scripts/par.ps1 plan -SelfTest                    run the self-test (fixtures in a temp folder)
# Fields for -Note: session, branch, worktree, state, approval, rounds, failure. state is planned|working|ready|merged|failed.
#   approval: text (wave, date, the user's exact words; 'par done' needs 'wave N'). rounds: whole number. failure: failing gate output.
# Exit codes: 0 ok, 1 dependency cycle / damaged ledger / bad -Note input, 2 bad usage.
[CmdletBinding(PositionalBinding = $false)]
param(
    [int]$Max = 4,
    [string]$Dir,                 # ticket folder; default <repo root>/tickets
    [string]$LedgerPath,          # ledger file; default <main checkout>/.par/state.json (used by -SelfTest)
    [switch]$Ledger,
    [string]$Note,                # ticket key; the next two arguments are the field and the value
    [Parameter(ValueFromRemainingArguments = $true)][string[]]$Rest,
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'common.ps1')

$script:States = @('planned', 'working', 'ready', 'merged', 'failed')
$script:NoteFields = @('session', 'branch', 'worktree', 'state', 'approval', 'rounds', 'failure')

# Expands glob tokens (* or ?) against a list of repo-relative paths. A token without '/' matches the
# file name in any folder. A token with no match stays as it is. Other tokens are compared as exact strings.
function Expand-FileTokens([string[]]$Tokens, [string[]]$RepoFiles) {
    $out = New-Object System.Collections.Generic.List[string]
    foreach ($t in $Tokens) {
        if ($t -notmatch '[*?]') { $out.Add($t); continue }
        $hit = @($RepoFiles | Where-Object {
            if ($t -match '/') { $_ -like $t } else { ($_ -split '/')[-1] -like $t }
        })
        if ($hit.Count) { foreach ($h in $hit) { $out.Add($h) } } else { $out.Add($t) }
    }
    @($out | Select-Object -Unique)
}

# Input: ticket hashtables from Read-Ticket. Output: Waves (array of key arrays), NotPlannable
# (array of @{Key; Reason}), Cycle (key array, empty when none).
function Get-Plan($Tickets, [int]$Max, [string[]]$RepoFiles) {
    $byKey = @{}
    foreach ($t in $Tickets) { if ($t.Key) { $byKey[$t.Key] = $t } }
    $notPlan = @()
    $cand = @{}
    foreach ($t in ($Tickets | Where-Object { $_.Status -eq 'To Do' })) {
        $label = if ($t.Key) { $t.Key } else { [IO.Path]::GetFileNameWithoutExtension($t.Path) }
        if (-not $t.Key) { $notPlan += ,@{ Key = $label; Reason = 'no Key field' }; continue }
        if (-not $t.Files -or $t.Files.Count -eq 0) { $notPlan += ,@{ Key = $label; Reason = 'Files field is empty or missing' }; continue }
        $cand[$t.Key] = $t
    }
    # Blocked by a dependency that is neither Done nor plannable. Repeat until nothing changes.
    $changed = $true
    while ($changed) {
        $changed = $false
        foreach ($k in @($cand.Keys | Sort-Object)) {
            foreach ($d in $cand[$k].DependsOn) {
                $reason = $null
                if ($byKey.ContainsKey($d)) {
                    if ($byKey[$d].Status -match '^Done') { continue }
                    if ($cand.ContainsKey($d)) { continue }
                    $reason = "depends on $d, which is '$($byKey[$d].Status)' and not plannable"
                } else { $reason = "depends on $d, which has no ticket file" }
                $notPlan += ,@{ Key = $k; Reason = $reason }; $cand.Remove($k); $changed = $true; break
            }
        }
    }
    $deps = @{}
    foreach ($k in $cand.Keys) { $deps[$k] = @($cand[$k].DependsOn | Where-Object { $cand.ContainsKey($_) -and $_ -ne $k } | Select-Object -Unique) }
    foreach ($k in $cand.Keys) { if ($cand[$k].DependsOn -contains $k) { $deps[$k] += $k } }
    $files = @{}
    foreach ($k in $cand.Keys) { $files[$k] = @(Expand-FileTokens $cand[$k].Files $RepoFiles) }

    # Topological order (Kahn, sorted for a stable result). What is left is on a cycle or below one.
    $order = New-Object System.Collections.Generic.List[string]
    $left = @{}; foreach ($k in $cand.Keys) { $left[$k] = $true }
    do {
        $ready = @($left.Keys | Where-Object { $k = $_; -not @($deps[$k] | Where-Object { $left.ContainsKey($_) }) } | Sort-Object)
        foreach ($k in $ready) { $order.Add($k); $left.Remove($k) }
    } while ($ready.Count -and $left.Count)
    $cycle = @()
    if ($left.Count) {
        # Prune the tickets that nothing left depends on: the rest are the cycle members.
        do {
            $drop = @($left.Keys | Where-Object { $k = $_; -not @($left.Keys | Where-Object { $deps[$_] -contains $k }) })
            foreach ($k in $drop) { $left.Remove($k) }
        } while ($drop.Count -and $left.Count)
        $cycle = @($left.Keys | Sort-Object)
        return @{ Waves = @(); NotPlannable = $notPlan; Cycle = $cycle }
    }

    $waveOf = @{}; $waves = New-Object System.Collections.Generic.List[object]
    foreach ($k in $order) {
        $w = 0
        foreach ($d in $deps[$k]) { if ($waveOf[$d] -gt $w) { $w = $waveOf[$d] } }
        $w++
        while ($true) {
            while ($waves.Count -lt $w) { $waves.Add((New-Object System.Collections.Generic.List[string])) }
            $cur = $waves[$w - 1]
            $clash = $false
            foreach ($o in $cur) { if (@($files[$o] | Where-Object { $files[$k] -contains $_ }).Count) { $clash = $true; break } }
            if ($cur.Count -lt $Max -and -not $clash) { break }
            $w++
        }
        $waves[$w - 1].Add($k); $waveOf[$k] = $w
    }
    $out = @()
    foreach ($w in $waves) { $out += , ([string[]]$w.ToArray()) }
    @{ Waves = $out; NotPlannable = $notPlan; Cycle = @() }
}

function Get-RepoFileList {
    try { @(& git -C (Get-RepoRoot) ls-files 2>$null) } catch { @() }
}

function Invoke-PlanCommand {
    $td = if ($Dir) { $Dir } else { Join-Path (Get-RepoRoot) 'tickets' }
    if (-not (Test-Path -LiteralPath $td)) { Write-Host "No ticket folder: $td"; return 2 }
    if ($Max -lt 1) { Write-Host '-Max must be 1 or more.'; return 2 }
    $tickets = @(Get-ChildItem -LiteralPath $td -Filter '*.md' | Where-Object { $_.BaseName -ne 'TEMPLATE' } | ForEach-Object { Read-Ticket $_.FullName })
    $repoFiles = Get-RepoFileList
    $p = Get-Plan $tickets $Max $repoFiles
    if ($p.Cycle.Count) {
        Write-Host ('Dependency cycle among: ' + ($p.Cycle -join ', '))
        return 1
    }
    $n = 0
    foreach ($w in $p.Waves) {
        $n++
        Write-Host "Wave ${n}: $($w -join ', ')"
    }
    if (-not $p.Waves.Count) { Write-Host 'No plannable tickets with Status "To Do".' }
    if ($p.NotPlannable.Count) {
        Write-Host 'Not plannable:'
        foreach ($x in ($p.NotPlannable | Sort-Object { $_.Key })) { Write-Host "  $($x.Key): $($x.Reason)" }
    }
    return 0
}

function Invoke-LedgerShow {
    $path = if ($LedgerPath) { $LedgerPath } else { Get-LedgerPath }
    $r = Read-Ledger $path
    if (-not $r.Ok) { Write-Host $r.Error; return 1 }
    if ($r.Missing) { Write-Host "No ledger yet ($path). 'plan -Note <ticket> <field> <value>' creates it."; return 0 }
    if (-not $r.Entries.Count) { Write-Host 'Ledger is empty.'; return 0 }
    foreach ($k in $r.Entries.Keys) {
        $e = $r.Entries[$k]
        $v = { param($f) if ($e.ContainsKey($f) -and $e[$f]) { $e[$f] } else { '-' } }
        Write-Host ("{0,-12} {1,-8} session={2} branch={3} worktree={4} rounds={5} approval={6}" -f $k, (& $v 'state'), (& $v 'session'), (& $v 'branch'), (& $v 'worktree'), (& $v 'rounds'), (& $v 'approval'))
        if ($e.ContainsKey('failure') -and $e['failure']) { Write-Host "             failure: $($e['failure'])" }
    }
    return 0
}

function Invoke-NoteSet([string]$Ticket, [string[]]$Args2) {
    if ($Ticket -notmatch '^CV-[A-Z]+-[A-Za-z]?\d+$') { Write-Host "Bad ticket key: '$Ticket'"; return 2 }
    if (@($Args2).Count -lt 2) { Write-Host 'Usage: plan -Note <ticket> <field> <value>'; return 2 }
    $field = $Args2[0].ToLower(); $value = ($Args2[1..($Args2.Count - 1)] -join ' ')
    if ($script:NoteFields -notcontains $field) { Write-Host "Unknown field '$field'. Use: $($script:NoteFields -join ', ')"; return 2 }
    if ($field -eq 'state' -and $script:States -notcontains $value) { Write-Host "Bad state '$value'. Use: $($script:States -join ', ')"; return 2 }
    if ($field -eq 'rounds') {
        if ($value -notmatch '^\d+$') { Write-Host "Bad rounds '$value'. Use a whole number."; return 2 }
        $value = [int]$value
    }
    $path = if ($LedgerPath) { $LedgerPath } else { Get-LedgerPath }
    $r = Read-Ledger $path
    if (-not $r.Ok) { Write-Host $r.Error; Write-Host 'The ledger is not changed. Fix or remove the file first.'; return 1 }
    if (-not $r.Entries.Contains($Ticket)) { $r.Entries[$Ticket] = @{} }
    $r.Entries[$Ticket][$field] = $value
    Write-Ledger -Entries $r.Entries -Path $path
    Write-Host "$Ticket ${field}: $value"
    return 0
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-plan-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $psExe = (Get-Process -Id $PID).Path
    try {
        function New-Fixture($sub, $specs) {
            $d = Join-Path $tmp $sub; New-Item -ItemType Directory -Path $d | Out-Null
            foreach ($s in $specs) {
                $text = "# $($s.K)`n`n| Field | Value |`n|---|---|`n| **Key** | $($s.K) |`n| **Status** | $(if ($s.S) { $s.S } else { 'To Do' }) |`n"
                if ($null -ne $s.D) { $text += "| **Depends on** | $($s.D) |`n" }
                if ($null -ne $s.F) { $text += "| **Files** | $($s.F) |`n" }
                Set-Content -LiteralPath (Join-Path $d "$($s.K).md") $text
            }
            $d
        }
        function Run-Plan($d, $extra) { $o = & $psExe -NoProfile -File $PSCommandPath -Dir $d @extra 2>&1 | Out-String; @{ Out = $o; Code = $LASTEXITCODE } }
        function Wave-Of($out, $k) { $m = [regex]::Match($out, "Wave (\d+): [^\r\n]*\b$k\b"); if ($m.Success) { [int]$m.Groups[1].Value } else { 0 } }

        # AC1 disjoint Files share a wave
        $d = New-Fixture 'ac1' @(@{K='CV-T-1';D='none';F='`a.go`'}, @{K='CV-T-2';D='none';F='`b.go`'})
        $r = Run-Plan $d @()
        Check 'AC1 disjoint tickets share wave 1' ((Wave-Of $r.Out 'CV-T-1') -eq 1 -and (Wave-Of $r.Out 'CV-T-2') -eq 1 -and $r.Code -eq 0)
        # AC2 same file, different waves
        $d = New-Fixture 'ac2' @(@{K='CV-T-1';D='none';F='`move.go`, `x.go`'}, @{K='CV-T-2';D='none';F='`move.go`'})
        $r = Run-Plan $d @()
        Check 'AC2 shared move.go splits waves' ((Wave-Of $r.Out 'CV-T-1') -eq 1 -and (Wave-Of $r.Out 'CV-T-2') -eq 2)
        # AC3 dependency later; Done dependency does not delay
        $d = New-Fixture 'ac3' @(@{K='CV-T-1';D='none';F='`a.go`'}, @{K='CV-T-2';D='CV-T-1';F='`b.go`'}, @{K='CV-T-3';D='CV-T-9';F='`c.go`'}, @{K='CV-T-9';S='Done';F='`z.go`'})
        $r = Run-Plan $d @()
        Check 'AC3 dependent is in a later wave' ((Wave-Of $r.Out 'CV-T-2') -gt (Wave-Of $r.Out 'CV-T-1') -and (Wave-Of $r.Out 'CV-T-1') -eq 1)
        Check 'AC3 Done dependency does not delay' ((Wave-Of $r.Out 'CV-T-3') -eq 1)
        # AC4 max per wave
        $d = New-Fixture 'ac4' @(1..6 | ForEach-Object { @{K="CV-T-$_";D='none';F="``f$_.go``"} })
        $r = Run-Plan $d @('-Max', '4')
        $w1 = [regex]::Match($r.Out, 'Wave 1: ([^\r\n]*)').Groups[1].Value -split ', '
        $w2 = [regex]::Match($r.Out, 'Wave 2: ([^\r\n]*)').Groups[1].Value -split ', '
        Check 'AC4 wave 1 has 4 and wave 2 has 2' ($w1.Count -eq 4 -and $w2.Count -eq 2 -and $r.Out -notmatch 'Wave 3')
        # AC5 not plannable
        $d = New-Fixture 'ac5' @(@{K='CV-T-1';D='none';F=''}, @{K='CV-T-2';D='none'}, @{K='CV-T-3';D='none';F='`a.go`'})
        $r = Run-Plan $d @()
        Check 'AC5 empty and missing Files are not plannable with reason' ($r.Out -match 'Not plannable' -and $r.Out -match 'CV-T-1: Files field' -and $r.Out -match 'CV-T-2: Files field' -and (Wave-Of $r.Out 'CV-T-1') -eq 0 -and (Wave-Of $r.Out 'CV-T-2') -eq 0 -and (Wave-Of $r.Out 'CV-T-3') -eq 1)
        # AC6 cycle
        $d = New-Fixture 'ac6' @(@{K='CV-T-1';D='CV-T-2';F='`a.go`'}, @{K='CV-T-2';D='CV-T-1';F='`b.go`'}, @{K='CV-T-3';D='none';F='`c.go`'})
        $r = Run-Plan $d @()
        Check 'AC6 cycle names tickets and exits non-zero' ($r.Code -ne 0 -and $r.Out -match 'CV-T-1' -and $r.Out -match 'CV-T-2' -and $r.Out -notmatch 'CV-T-3')
        # glob expansion
        $g = Get-Plan @(@{Path='a';Key='CV-G-1';Status='To Do';DependsOn=@();Files=@('*_test.go')}, @{Path='b';Key='CV-G-2';Status='To Do';DependsOn=@();Files=@('pkg/x_test.go')}) 4 @('pkg/x_test.go', 'y.go')
        Check 'glob *_test.go overlaps the file it expands to' ($g.Waves.Count -eq 2)
        # AC7 ledger
        $lp = Join-Path $tmp 'led/state.json'
        $o = & $psExe -NoProfile -File $PSCommandPath -Ledger -LedgerPath $lp 2>&1 | Out-String
        Check 'AC7 missing ledger is reported, no crash' ($LASTEXITCODE -eq 0 -and $o -match 'No ledger')
        $o = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 state working 2>&1 | Out-String
        Check 'AC7 note creates the missing file' ($LASTEXITCODE -eq 0 -and (Read-Ledger $lp).Entries['CV-T-1'].state -eq 'working')
        $null = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 branch my-branch 2>&1
        $e = (Read-Ledger $lp).Entries['CV-T-1']
        Check 'note updates one field and keeps the others' ($e.branch -eq 'my-branch' -and $e.state -eq 'working')
        $o = & $psExe -NoProfile -File $PSCommandPath -Ledger -LedgerPath $lp 2>&1 | Out-String
        Check 'ledger shows the entry' ($o -match 'CV-T-1' -and $o -match 'working' -and $o -match 'my-branch')
        $null = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 state bogus 2>&1
        Check 'bad state is refused' ($LASTEXITCODE -ne 0 -and (Read-Ledger $lp).Entries['CV-T-1'].state -eq 'working')
        Set-Content $lp '{ not json'
        $o = & $psExe -NoProfile -File $PSCommandPath -Ledger -LedgerPath $lp 2>&1 | Out-String
        Check 'AC7 damaged ledger is reported, no crash' ($LASTEXITCODE -ne 0 -and $o -match 'damaged')
        $null = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 state ready 2>&1
        Check 'note does not overwrite a damaged ledger' ($LASTEXITCODE -ne 0 -and (Get-Content $lp -Raw) -match 'not json')
        # PAR-15 AC1 approval, rounds, failure (fresh ledger: the one above is damaged on purpose)
        $lp = Join-Path $tmp 'led15/state.json'
        $null = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 state working 2>&1
        $null = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 approval 'wave 2, 2026-12-17: I approve par done auto-commit for wave 2' 2>&1
        $o = & $psExe -NoProfile -File $PSCommandPath -Ledger -LedgerPath $lp 2>&1 | Out-String
        Check 'PAR-15 AC1 approval is stored and shown' ($LASTEXITCODE -eq 0 -and (Read-Ledger $lp).Entries['CV-T-1'].approval -match '^wave 2' -and $o -match 'auto-commit for wave 2')
        $null = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 rounds 2 2>&1
        $rv = (Read-Ledger $lp).Entries['CV-T-1'].rounds
        Check 'PAR-15 rounds is stored as a number' ($rv -eq 2 -and $rv -isnot [string])
        $null = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 failure 'gate 4: go vet failed' 2>&1
        Check 'PAR-15 failure is stored' ((Read-Ledger $lp).Entries['CV-T-1'].failure -eq 'gate 4: go vet failed')
        $h = (Get-FileHash $lp).Hash
        $null = & $psExe -NoProfile -File $PSCommandPath -LedgerPath $lp -Note CV-T-1 rounds abc 2>&1
        Check 'PAR-15 AC2 rounds abc exits 2 and changes nothing' ($LASTEXITCODE -eq 2 -and $h -eq (Get-FileHash $lp).Hash)
        # PAR-21 the default ledger is the one of the main checkout, also from a worktree
        $m21 = Join-Path $tmp 'main21'; $w21 = Join-Path $tmp 'wt21'
        New-Item -ItemType Directory -Path (Join-Path $m21 'scripts/par') -Force | Out-Null
        Copy-Item -LiteralPath $PSCommandPath, (Join-Path $PSScriptRoot 'common.ps1') -Destination (Join-Path $m21 'scripts/par')
        $null = & git -C $m21 init -q -b main
        $null = & git -C $m21 -c core.autocrlf=false add -A
        $null = & git -C $m21 -c user.name=selftest -c user.email=selftest@example.invalid -c commit.gpgsign=false commit -q -m init
        $null = & git -C $m21 worktree add -q -b w21 $w21
        $null = & $psExe -NoProfile -File (Join-Path $w21 'scripts/par/plan.ps1') -Note CV-T-1 state working 2>&1
        $led21 = Join-Path $m21 '.par/state.json'
        Check 'PAR-21 note from a worktree writes the main ledger' ((Test-Path -LiteralPath $led21) -and (Read-Ledger $led21).Entries['CV-T-1'].state -eq 'working')
        Check 'PAR-21 the worktree gets no ledger of its own' (-not (Test-Path -LiteralPath (Join-Path $w21 '.par')))
        # no ticket file changed
        $before = (Get-FileHash (Join-Path $tmp 'ac1/CV-T-1.md')).Hash
        $null = Run-Plan (Join-Path $tmp 'ac1') @()
        Check 'plan changes no ticket file' ($before -eq (Get-FileHash (Join-Path $tmp 'ac1/CV-T-1.md')).Hash)
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }
if ($Note) { exit (Invoke-NoteSet $Note $Rest) }
if ($Ledger) { exit (Invoke-LedgerShow) }
exit (Invoke-PlanCommand)
