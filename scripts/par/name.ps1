# Print the branch slug and the session name for a parallel task (CV-PAR-5).
# Usage: scripts/par.ps1 name <kind> <ticket> [-Detail text]
#        scripts/par.ps1 name merge -Detail wave4
#        scripts/par.ps1 name -SelfTest
# Kinds: t, fix, test, spike (a ticket key is required), merge, docs, tmp (the key is optional,
# but a ticket or a detail is required). Scheme: docs/parallel-work/naming.md.
# Output: two lines, "branch_name: <slug>" and "name: <session name>". Pass them to start_session.
# Exit codes: 0 ok, 2 invalid input, 3 duplicate (a local branch or a ledger entry has it).
# It only reads: it creates no branch, no worktree and no ledger entry.
# -RepoRoot and -LedgerPath exist for the self-test (a temporary repo and ledger).
param(
    [Parameter(Position = 0)][string]$Kind,
    [Parameter(Position = 1)][string]$Ticket,
    [string]$Detail,
    [string]$RepoRoot,
    [string]$LedgerPath,
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'common.ps1')

$script:Kinds = @('t', 'fix', 'test', 'spike', 'merge', 'docs', 'tmp')
$script:KeyKinds = @('t', 'fix', 'test', 'spike')
$script:MaxSlug = 40
# Ledger states that mean the work is over: such an entry does not block a new name.
$script:EndStates = @('merged', 'cleaned', 'done', 'abandoned')

# Returns @{ Ok; Error; Branch; Session; Kind; Key; Detail }. Pure: no git, no files.
function New-ParName {
    param([string]$Kind, [string]$Ticket, [string]$Detail)
    $r = @{ Ok = $false; Error = $null; Branch = $null; Session = $null; Kind = $null; Key = $null; Detail = $null }
    $k = if ($Kind) { $Kind.Trim().ToLowerInvariant() } else { '' }
    if ($k -notin $script:Kinds) { $r.Error = "Unknown kind '$Kind'."; return $r }
    $key = $null
    if ($Ticket) {
        if ($Ticket.Trim() -notmatch '^(?i)CV-[A-Z]+-\d+$') { $r.Error = "Invalid ticket key '$Ticket'. Expected CV-<AREA>-<n>, for example CV-PAR-2."; return $r }
        $key = $Ticket.Trim().ToUpperInvariant()
    } elseif ($k -in $script:KeyKinds) {
        $r.Error = "Kind '$k' needs a ticket key (CV-<AREA>-<n>)."; return $r
    }
    $prefix = $k
    if ($key) { $prefix = "$k-" + $key.ToLowerInvariant() }
    if ($prefix.Length -gt $script:MaxSlug) { $r.Error = "'$prefix' is longer than $($script:MaxSlug) characters."; return $r }
    $d = ''
    if ($Detail) {
        $room = $script:MaxSlug - $prefix.Length - 1
        $d = ConvertTo-BranchSlug -Text $Detail -MaxLength $room
        if (-not $d) { $r.Error = "Detail '$Detail' leaves no usable characters (or no room after '$prefix')."; return $r }
    }
    if (-not $key -and -not $d) { $r.Error = "Kind '$k' needs a ticket key or a detail. The slug would be empty."; return $r }
    $slug = $prefix
    if ($d) { $slug = "$prefix-$d" }
    $r.Ok = $true; $r.Branch = $slug; $r.Kind = $k; $r.Key = $key; $r.Detail = $(if ($d) { $d } else { $null })
    # The session name is <kind>-<key>. Without a key it is the whole slug.
    $r.Session = $(if ($key) { $prefix } else { $slug })
    return $r
}

# Returns the list of existing things that use the same kind and ticket (or the same kind and
# detail when there is no key). Each item: @{ Source; Branch; Session }.
function Find-ParDuplicate {
    param([hashtable]$Name, [string]$RepoRoot, [string]$LedgerPath)
    $found = @()
    $same = {
        param($info)
        if (-not $info.Known -or $info.Kind -ne $Name.Kind) { return $false }
        if ($Name.Key) { return ($info.Key -eq $Name.Key) }
        return ($null -eq $info.Key -and $info.Detail -eq $Name.Detail)
    }
    $lines = @(& git -C $RepoRoot for-each-ref '--format=%(refname:short)' refs/heads 2>$null)
    if ($LASTEXITCODE -ne 0) { throw "git could not list the branches of '$RepoRoot'." }
    foreach ($b in $lines) {
        if (& $same (Get-BranchInfo $b)) { $found += @{ Source = 'branch'; Branch = $b; Session = $null } }
    }
    $led = Read-Ledger $LedgerPath
    if (-not $led.Ok) { throw $led.Error }
    foreach ($id in $led.Entries.Keys) {
        $e = $led.Entries[$id]
        if ($e.state -and ($script:EndStates -contains ([string]$e.state).ToLowerInvariant())) { continue }
        if ($e.branch -and (& $same (Get-BranchInfo ([string]$e.branch)))) {
            $found += @{ Source = "ledger entry $id"; Branch = [string]$e.branch; Session = $(if ($e.session) { [string]$e.session } else { $null }) }
        }
    }
    return $found
}

function Invoke-SelfTest {
    $script:fails = 0
    function Check($name, $ok) { if ($ok) { Write-Host "ok   $name" } else { Write-Host "FAIL $name"; $script:fails++ } }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("par-name-selftest-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    $psExe = (Get-Process -Id $PID).Path
    $self = $PSCommandPath
    try {
        # AC1, AC2 (pure)
        $r = New-ParName 't' 'CV-PAR-2' ''
        Check 'AC1 branch slug' ($r.Ok -and $r.Branch -eq 't-cv-par-2')
        Check 'AC1 session name' ($r.Session -eq 't-cv-par-2')
        $r = New-ParName 'fix' 'cv-move-9' '  Lock  Fix!! (v2) '
        Check 'AC2 slug is clean' ($r.Ok -and $r.Branch -eq 'fix-cv-move-9-lock-fix-v2')
        Check 'AC2 session ignores detail' ($r.Session -eq 'fix-cv-move-9')
        $r = New-ParName 'docs' '' ('A' * 30 + ' --- ' + 'b' * 30)
        Check 'AC2 cut to 40' ($r.Ok -and $r.Branch.Length -le 40 -and $r.Branch -match '^[a-z0-9]+(-[a-z0-9]+)*$')
        $r = New-ParName 'docs' '' ('x' * 34 + ' yyyy')
        Check 'AC2 cut leaves no trailing hyphen' ($r.Ok -and $r.Branch -notmatch '-$' -and $r.Branch.Length -le 40)
        Check 'slug helper' ((ConvertTo-BranchSlug '--Hello,  World--') -eq 'hello-world' -and (ConvertTo-BranchSlug '!!!') -eq '' -and (ConvertTo-BranchSlug $null) -eq '')
        # AC3 (pure)
        Check 'AC3 unknown kind' (-not (New-ParName 'zzz' 'CV-PAR-2' '').Ok)
        Check 'AC3 empty kind' (-not (New-ParName '' 'CV-PAR-2' '').Ok)
        Check 'AC3 bad key' (-not (New-ParName 't' 'PAR-2' '').Ok -and -not (New-ParName 't' 'CV-PAR-X' '').Ok -and -not (New-ParName 't' 'CV-PAR-2-x' '').Ok)
        Check 'AC3 key kind without key' (-not (New-ParName 't' '' 'detail').Ok)
        Check 'AC3 empty slug' (-not (New-ParName 'merge' '' '').Ok -and -not (New-ParName 'tmp' '' '???').Ok)
        # AC6 (pure)
        $r = New-ParName 'merge' '' 'wave4'
        Check 'AC6 merge needs no key' ($r.Ok -and $r.Branch -eq 'merge-wave4' -and $r.Session -eq 'merge-wave4' -and $null -eq $r.Key)
        Check 'AC6 merge second round' ((New-ParName 'merge' '' 'Wave4 2').Branch -eq 'merge-wave4-2')

        # AC5 Get-BranchInfo, including real names of this repo
        $i = Get-BranchInfo 'claude/t-cv-par-2-1a2b3c'
        Check 'AC5 parses the app form' ($i.Known -and $i.Kind -eq 't' -and $i.Key -eq 'CV-PAR-2' -and $i.Suffix -eq '1a2b3c' -and $null -eq $i.Detail)
        $i = Get-BranchInfo 'claude/fix-cv-move-9-lock-fix-v2-0123ab'
        Check 'AC5 detail with hyphens' ($i.Known -and $i.Kind -eq 'fix' -and $i.Key -eq 'CV-MOVE-9' -and $i.Detail -eq 'lock-fix-v2')
        foreach ($old in 'claude/keen-taussig-21e4bb', 'claude/cv-par-1-20c86a', 'claude/audit-move-11-20750f', 'main', 'merge/wave3', '', $null, 'claude/t-cv-par-2', 'claude/t-nokey-1a2b3c', 'claude/t-cv-par-2-1a2b3g') {
            $i = Get-BranchInfo $old
            Check "AC5 not known: '$old'" ((-not $i.Known) -and $null -eq $i.Kind -and $null -eq $i.Key)
        }
        # AC6 Get-BranchInfo
        $i = Get-BranchInfo 'claude/merge-wave4-abcdef'
        Check 'AC6 merge info' ($i.Known -and $i.Kind -eq 'merge' -and $null -eq $i.Key -and $i.Detail -eq 'wave4')
        $i = Get-BranchInfo 'claude/tmp-flaky-run-000fff'
        Check 'tmp info' ($i.Known -and $i.Kind -eq 'tmp' -and $i.Detail -eq 'flaky-run')
        $i = Get-BranchInfo 'claude/docs-cv-par-5-aaaaaa'
        Check 'docs with key' ($i.Known -and $i.Kind -eq 'docs' -and $i.Key -eq 'CV-PAR-5' -and $null -eq $i.Detail)
        # every name that New-ParName builds parses back to the same parts
        $round = $true
        foreach ($k in $script:Kinds) {
            $n = New-ParName $k $(if ($k -in $script:KeyKinds) { 'CV-QA-7' } else { '' }) 'some detail'
            $p = Get-BranchInfo "claude/$($n.Branch)-a1b2c3"
            if (-not ($n.Ok -and $p.Known -and $p.Kind -eq $n.Kind -and $p.Key -eq $n.Key -and $p.Detail -eq $n.Detail)) { $round = $false }
        }
        Check 'round trip for all kinds' $round

        # AC3 and AC4 end to end: temporary repo and ledger
        $repo = Join-Path $tmp 'repo'
        New-Item -ItemType Directory -Path $repo | Out-Null
        $env:GIT_AUTHOR_NAME = 'selftest'; $env:GIT_AUTHOR_EMAIL = 'selftest@example.invalid'
        $env:GIT_COMMITTER_NAME = 'selftest'; $env:GIT_COMMITTER_EMAIL = 'selftest@example.invalid'
        & git -C $repo init -q 2>&1 | Out-Null
        & git -C $repo commit -q --allow-empty --no-verify -m init 2>&1 | Out-Null
        & git -C $repo branch 'claude/t-cv-par-2-1a2b3c' 2>&1 | Out-Null
        & git -C $repo branch 'claude/keen-taussig-21e4bb' 2>&1 | Out-Null
        & git -C $repo branch 'claude/merge-wave4-abcdef' 2>&1 | Out-Null
        $led = Join-Path $tmp 'led/state.json'
        Write-Ledger -Path $led -Entries ([ordered]@{
            'CV-QA-7'  = @{ state = 'working'; branch = 'claude/test-cv-qa-7-ffffff'; session = 'local_abc' }
            'CV-QA-8'  = @{ state = 'merged'; branch = 'claude/t-cv-qa-8-ffffff'; session = 'local_old' }
        })
        $ledBefore = Get-Content -LiteralPath $led -Raw
        $branchesBefore = (& git -C $repo for-each-ref refs/heads) -join "`n"
        function Run-Name { param([string[]]$A) $o = & $psExe -NoProfile -File $self @A -RepoRoot $repo -LedgerPath $led 2>&1; @{ Code = $LASTEXITCODE; Out = ($o -join "`n") } }

        $x = Run-Name @('t', 'CV-PAR-3')
        Check 'AC1 end to end' ($x.Code -eq 0 -and $x.Out -match 'branch_name: t-cv-par-3' -and $x.Out -match 'name: t-cv-par-3')
        $x = Run-Name @('merge', '-Detail', 'wave5')
        Check 'AC6 end to end' ($x.Code -eq 0 -and $x.Out -match 'branch_name: merge-wave5')
        $x = Run-Name @('zzz', 'CV-PAR-3')
        Check 'AC3 unknown kind lists valid kinds' ($x.Code -ne 0 -and $x.Out -match 'spike' -and $x.Out -match 'tmp')
        $x = Run-Name @('t', 'PAR-3')
        Check 'AC3 bad key exits non-zero' ($x.Code -ne 0 -and $x.Out -match 'Invalid ticket key')
        $x = Run-Name @('merge')
        Check 'AC3 empty slug exits non-zero' ($x.Code -ne 0)
        $x = Run-Name @('t', 'CV-PAR-2')
        Check 'AC4 branch duplicate' ($x.Code -ne 0 -and $x.Out -match 'claude/t-cv-par-2-1a2b3c')
        $x = Run-Name @('t', 'CV-PAR-2', '-Detail', 'other')
        Check 'AC4 duplicate ignores detail' ($x.Code -ne 0)
        $x = Run-Name @('merge', '-Detail', 'wave4')
        Check 'AC4 merge duplicate by detail' ($x.Code -ne 0)
        $x = Run-Name @('merge', '-Detail', 'wave4-2')
        Check 'merge-wave4-2 is not a duplicate of merge-wave4' ($x.Code -eq 0)
        $x = Run-Name @('test', 'CV-QA-7')
        Check 'AC4 ledger duplicate shows branch and session' ($x.Code -ne 0 -and $x.Out -match 'ledger entry CV-QA-7' -and $x.Out -match 'local_abc' -and $x.Out -match 'claude/test-cv-qa-7-ffffff')
        $x = Run-Name @('t', 'CV-QA-8')
        Check 'ledger entry in end state does not block' ($x.Code -eq 0)
        $x = Run-Name @('fix', 'CV-PAR-2')
        Check 'other kind with same ticket is allowed' ($x.Code -eq 0)
        Check 'name.ps1 changed no branch and no ledger' (((& git -C $repo for-each-ref refs/heads) -join "`n") -eq $branchesBefore -and (Get-Content -LiteralPath $led -Raw) -eq $ledBefore)
        Set-Content -LiteralPath $led '{ not json'
        $x = Run-Name @('t', 'CV-PAR-9')
        Check 'damaged ledger stops with non-zero' ($x.Code -ne 0 -and $x.Out -match 'damaged')
    } finally {
        'GIT_AUTHOR_NAME', 'GIT_AUTHOR_EMAIL', 'GIT_COMMITTER_NAME', 'GIT_COMMITTER_EMAIL' | ForEach-Object { Remove-Item "Env:$_" -ErrorAction SilentlyContinue }
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($script:fails) { Write-Host "SELF-TEST FAILED: $script:fails"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }

function Stop-Par([string]$msg, [int]$code) {
    Write-Host $msg
    Write-Host ('Valid kinds: ' + ($script:Kinds -join ', ') + '. Kinds ' + ($script:KeyKinds -join ', ') + ' need a ticket key CV-<AREA>-<n>.')
    Write-Host 'Usage: scripts/par.ps1 name <kind> <ticket> [-Detail text]   or   scripts/par.ps1 name merge -Detail wave4'
    exit $code
}

$n = New-ParName -Kind $Kind -Ticket $Ticket -Detail $Detail
if (-not $n.Ok) { Stop-Par $n.Error 2 }
if (-not $RepoRoot) { $RepoRoot = Get-RepoRoot }
$dups = @()
try { $dups = @(Find-ParDuplicate -Name $n -RepoRoot $RepoRoot -LedgerPath $LedgerPath) }
catch { Write-Host "Cannot check for duplicates: $($_.Exception.Message)"; exit 2 }
if ($dups.Count) {
    Write-Host "Duplicate: kind '$($n.Kind)' with $(if ($n.Key) { "ticket $($n.Key)" } else { "detail '$($n.Detail)'" }) already exists:"
    foreach ($d in $dups) {
        Write-Host ("  {0}: branch {1}{2}" -f $d.Source, $d.Branch, $(if ($d.Session) { ", session $($d.Session)" } else { '' }))
    }
    exit 3
}
Write-Host "branch_name: $($n.Branch)"
Write-Host "name: $($n.Session)"
exit 0
