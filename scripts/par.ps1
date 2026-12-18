# Dispatcher for parallel-work commands (CV-PAR-1). Runs scripts/par/<command>.ps1 with the other arguments.
# Usage: scripts/par.ps1 <command> [args...]
#        scripts/par.ps1 -SelfTest              (dispatcher self-test)
#        scripts/par.ps1 <command> -SelfTest    (that command's self-test; fails if it has no -SelfTest)
# Known commands are the files in scripts/par/ (common.ps1 is not a command).
param(
    [Parameter(Position = 0)][string]$Command,
    [Parameter(ValueFromRemainingArguments = $true)][string[]]$Rest,
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
$dir = Join-Path $PSScriptRoot 'par'

function Get-ParCommands([string]$d) {
    @(Get-ChildItem -LiteralPath $d -Filter '*.ps1' -ErrorAction SilentlyContinue |
        Where-Object { $_.BaseName -ne 'common' } | ForEach-Object { $_.BaseName } | Sort-Object)
}

# Returns the script path for a command name, or $null. Rejects names with path characters.
function Resolve-ParCommand([string]$d, [string]$name) {
    if ($name -notmatch '^[A-Za-z][A-Za-z0-9-]*$' -or $name -eq 'common') { return $null }
    $p = Join-Path $d "$name.ps1"
    if (Test-Path -LiteralPath $p) { return $p }
    $null
}

# True when the script's param block declares -SelfTest. Read, not run: -File with an unknown switch can run the body.
function Test-HasSelfTest([string]$p) {
    $ast = [System.Management.Automation.Language.Parser]::ParseFile($p, [ref]$null, [ref]$null)
    $ast.ParamBlock -and (@($ast.ParamBlock.Parameters | ForEach-Object { $_.Name.VariablePath.UserPath }) -contains 'SelfTest')
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        . (Join-Path $dir 'common.ps1')
        # dispatcher: known, unknown, path-like name, common is not a command
        Set-Content (Join-Path $tmp 'hello.ps1') 'param([string[]]$a) "got:$($a -join ",")"'
        Set-Content (Join-Path $tmp 'common.ps1') '# x'
        Check 'known command resolves' ((Resolve-ParCommand $tmp 'hello') -like '*hello.ps1')
        Check 'unknown command is null' ($null -eq (Resolve-ParCommand $tmp 'nope'))
        Check 'path-like name is refused' ($null -eq (Resolve-ParCommand $tmp '..\hello'))
        Check 'common is not a command' ($null -eq (Resolve-ParCommand $tmp 'common'))
        Check 'list skips common' ((Get-ParCommands $tmp) -join ',' -eq 'hello')
        $self = Join-Path $PSScriptRoot 'par.ps1'
        $psExe = (Get-Process -Id $PID).Path
        & $psExe -NoProfile -File $self zzz-unknown *> $null
        Check 'dispatcher exits non-zero on unknown name' ($LASTEXITCODE -ne 0)
        Check 'tick is a command' ((Get-ParCommands $dir) -contains 'tick')

        # CV-PAR-6: -SelfTest pass-through, on a copy of the dispatcher with fixture commands
        $fx = Join-Path $tmp 'fx'
        New-Item -ItemType Directory -Path (Join-Path $fx 'par') | Out-Null
        Copy-Item $self (Join-Path $fx 'par.ps1')
        Copy-Item (Join-Path $dir 'common.ps1') (Join-Path $fx 'par/common.ps1')
        $mark = Join-Path $tmp 'ran.txt'
        Set-Content (Join-Path $fx 'par/st.ps1') 'param([switch]$SelfTest); if ($SelfTest) { "selftest-ran"; exit 7 }; exit 0'
        Set-Content (Join-Path $fx 'par/nost.ps1') "param([string]`$X); Set-Content '$mark' 'ran'; exit 0"
        Check 'fixture with -SelfTest is detected' (Test-HasSelfTest (Join-Path $fx 'par/st.ps1'))
        Check 'fixture without -SelfTest is detected' (-not (Test-HasSelfTest (Join-Path $fx 'par/nost.ps1')))
        $out = & $psExe -NoProfile -File (Join-Path $fx 'par.ps1') st -SelfTest 2>&1
        Check 'AC2 <cmd> -SelfTest runs its self-test, exit code passes through' ($LASTEXITCODE -eq 7 -and "$out" -match 'selftest-ran')
        $out = & $psExe -NoProfile -File (Join-Path $fx 'par.ps1') zzz -SelfTest 2>&1
        Check 'AC3 unknown name with -SelfTest fails' ($LASTEXITCODE -ne 0 -and "$out" -match 'Unknown command' -and "$out" -notmatch 'SELF-TEST')
        $out = & $psExe -NoProfile -File (Join-Path $fx 'par.ps1') nost -SelfTest 2>&1
        Check 'AC4 command without -SelfTest fails and does not run' ($LASTEXITCODE -ne 0 -and "$out" -match 'no -SelfTest' -and -not (Test-Path $mark))
        # AC1 is this run itself: 'par.ps1 -SelfTest' with no command reached the dispatcher self-test.

        # Windows PowerShell 5.1 reads BOM-less files as ANSI: every par script must parse there (keep them ASCII).
        $ps51 = Get-Command powershell.exe -ErrorAction SilentlyContinue
        if (-not $ps51) { Write-Host 'skip PS 5.1 parse check: powershell.exe not found' } else {
            $files = @($self) + @(Get-ChildItem -LiteralPath $dir -Filter '*.ps1' | ForEach-Object { $_.FullName })
            $parse = { foreach ($f in $args) { $e = $null; [void][System.Management.Automation.Language.Parser]::ParseFile($f, [ref]$null, [ref]$e); foreach ($x in $e) { "$f($($x.Extent.StartLineNumber)): $($x.Message)" } } }
            $errs = @(& $ps51.Source -NoProfile -Command $parse -args $files 2>&1)
            $errs | ForEach-Object { Write-Host "  $_" }
            Check 'all par scripts parse in PS 5.1' ($LASTEXITCODE -eq 0 -and $errs.Count -eq 0)
        }

        # Get-TicketField / Read-Ticket
        $t = Join-Path $tmp 'CV-X-1.md'
        Set-Content $t @'
# CV-X-1 - Demo

| Field | Value |
|---|---|
| **Key** | CV-X-1 (AREA = X) |
| **Status** | To Do |
| **Component** | move |
| **Depends on** | CV-X-0, CV-Y-3 (note) |
| **Files** | `a.go`, `docs/b.md` (new) |
| **Wave** | 2 |
'@
        $tk = Read-Ticket $t
        Check 'ticket key' ($tk.Key -eq 'CV-X-1')
        Check 'ticket status' ($tk.Status -eq 'To Do')
        Check 'ticket component' ($tk.Component -eq 'move')
        Check 'ticket depends' (($tk.DependsOn -join ',') -eq 'CV-X-0,CV-Y-3')
        Check 'ticket files' (($tk.Files -join ',') -eq 'a.go,docs/b.md')
        Check 'ticket wave' ($tk.Wave -eq 2)
        Check 'missing field is null' ($null -eq (Get-TicketField (Get-Content $t -Raw) 'Nope'))
        Set-Content $t "| **Depends on** | none |`n| **Files** | a.go, b.go |"
        $tk = Read-Ticket $t
        Check 'depends none is empty' ($tk.DependsOn.Count -eq 0)
        Check 'plain comma files' (($tk.Files -join ',') -eq 'a.go,b.go')
        Check 'no Files row is empty' ((Read-Ticket (Join-Path $tmp 'common.ps1')).Files.Count -eq 0)

        # ledger
        $lp = Join-Path $tmp 'sub/state.json'
        $r = Read-Ledger $lp
        Check 'missing ledger is ok and empty' ($r.Ok -and $r.Missing -and $r.Entries.Count -eq 0)
        $e = [ordered]@{ 'CV-X-1' = @{ state = 'working'; branch = 'b1' } }
        Write-Ledger -Entries $e -Path $lp
        $r = Read-Ledger $lp
        Check 'ledger round trip' ($r.Ok -and $r.Entries['CV-X-1'].state -eq 'working' -and $r.Entries['CV-X-1'].branch -eq 'b1')
        Check 'no temp file left' (@(Get-ChildItem (Split-Path $lp) -Filter '*.tmp').Count -eq 0)
        Set-Content $lp '{ not json'
        $r = Read-Ledger $lp
        Check 'damaged ledger is reported, not thrown' ((-not $r.Ok) -and $r.Error -and $r.Entries.Count -eq 0)
        Set-Content $lp '{"x":1}'
        Check 'ledger without entries is damaged' (-not (Read-Ledger $lp).Ok)

        # AC-T: repo files
        $root = Get-RepoRoot
        Check 'repo root found' (Test-Path (Join-Path $root 'scripts/par.ps1'))
        Check 'docs/parallel-work.md exists' (Test-Path (Join-Path $root 'docs/parallel-work.md'))
        $tpl = Get-Content (Join-Path $root 'tickets/TEMPLATE.md') -Raw
        Check 'template has Files field' ($null -ne (Get-TicketField $tpl 'Files'))
        Check 'template has Wave field' ($null -ne (Get-TicketField $tpl 'Wave'))
        $gi = @(Get-Content (Join-Path $root '.gitignore'))
        Check '.gitignore has .par/' ($gi -contains '.par/')
        $doc = Get-Content (Join-Path $root 'docs/parallel-work.md') -Raw
        Check 'doc has brief checklist and no-commit rule' ($doc -match 'Checklist for briefs' -and $doc -match '(?i)never commit')
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest -and -not $Command) { Invoke-SelfTest }
if ($SelfTest) { $Rest += '-SelfTest' }   # 'par.ps1 tick -SelfTest' runs tick's self-test, not this one

$script = if ($Command) { Resolve-ParCommand $dir $Command }
if (-not $script) {
    if ($Command) { Write-Host "Unknown command: '$Command'" } else { Write-Host 'Missing command.' }
    Write-Host 'Usage: scripts/par.ps1 <command> [args...]'
    $cmds = Get-ParCommands $dir
    Write-Host ('Known commands: ' + $(if ($cmds) { $cmds -join ', ' } else { '(none yet)' }))
    exit 2
}
if ($SelfTest -and -not (Test-HasSelfTest $script)) {
    Write-Host "Command '$Command' has no -SelfTest parameter. Nothing was run."
    exit 2
}
# A child process, so that named parameters (-Max 4) bind by name. Array splatting would bind them by position.
# No policy flag here: a parent run with -ExecutionPolicy passes it on through the environment.
$psExe = (Get-Process -Id $PID).Path
& $psExe -NoProfile -File $script @Rest
exit $LASTEXITCODE
