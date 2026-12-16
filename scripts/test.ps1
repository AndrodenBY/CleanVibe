# Test one feature, then prove that no other feature broke (CV-QA-8).
# Usage: scripts/test.ps1 -Feature move [-Full] [-DryRun]
#        scripts/test.ps1 -SelfTest
# Stage 1 scope: only the tests named Test<Feature>_ / Fuzz<Feature>_ (with a coverage profile).
# Stage 2 gate:  all other tests with -short.
# Stage 3 touch report: files outside the feature that the scoped tests ran, and changed files
#                       that belong to another feature. A hint, not a proof (flat package).
# -Full runs the whole suite (no -short) after the stages. Exit code is not 0 when a stage fails.
# Never run a real clean, orphans --clean or move here. The tests use temp folders and CLEANVIBE_HOME.
param(
    [string]$Feature,
    [switch]$Full,
    [switch]$DryRun,                 # print the go commands, run nothing
    [string[]]$Changed,              # replaces the git list of changed files (used by -SelfTest)
    [switch]$SelfTest
)
$ErrorActionPreference = 'Stop'
if ($Changed) { $Changed = @($Changed | ForEach-Object { $_ -split ',' }) }   # pwsh -File passes a comma list as one string
$root = Split-Path $PSScriptRoot -Parent
Set-Location $root

# Feature -> file name patterns (by name prefix). A file may belong to several features.
# Keep in step with the test-name features in docs/testing.md.
$FeatureFiles = [ordered]@{
    Move    = @('move*.go', 'e2e_*.go', 'journal_guard_test.go', 'qa_mutation_test.go')
    Clean   = @('clean*.go')
    Apps    = @('apps*.go')
    Orphans = @('orphans*.go')
    Corral  = @('corral*.go')
    Scan    = @('clean.go', 'clean_test.go')                 # scan code lives in clean.go
    Rules   = @('clean_rules*.go', 'docs_rules_test.go', 'rules.json', 'docs/rules.md')
    CLI     = @('main*.go', 'version*.go')
    Shared  = @('util.go', 'fuzz_*_test.go', 'naming_test.go', 'go.mod', 'go.sum')
}

# The features that own a repo-relative file. Not a .go, .json or .md file of a feature: none.
function Get-FileFeature([string]$path) {
    $p = $path -replace '\\', '/'
    $own = @()
    foreach ($f in $FeatureFiles.Keys) {
        foreach ($pat in $FeatureFiles[$f]) {
            if ($p -like $pat) { $own += $f; break }
        }
    }
    # clean_rules*.go belongs to Rules, not to Clean
    if ($own -contains 'Rules' -and $p -like 'clean_rules*') { $own = @($own | Where-Object { $_ -ne 'Clean' }) }
    , $own
}

function Get-FeatureName([string]$name) {
    foreach ($f in $FeatureFiles.Keys) { if ($f -ieq $name) { return $f } }
    return $null
}

# The go commands of each stage, as argument arrays (one place, so -DryRun and -SelfTest see the same).
function Get-Stages([string]$feat, [string]$profile) {
    $re = "^(Test|Fuzz)${feat}_"
    @{
        Scope = @('test', '-count=1', '-run', $re, "-coverprofile=$profile", '.')
        Gate  = @('test', '-count=1', '-short', '-skip', $re, '.')
        Full  = @('test', '-count=1', '.')
    }
}

# Files with a statement that ran in the coverage profile.
function Get-CoveredFiles([string]$profile) {
    if (-not (Test-Path $profile)) { return @() }
    Get-Content $profile | Select-Object -Skip 1 | ForEach-Object {
        if ($_ -match '^(?:[^/]+/)*([^/:]+):\S+ \d+ (\d+)$' -and [int]$Matches[2] -gt 0) { $Matches[1] }
    } | Sort-Object -Unique
}

function Get-ChangedFiles {
    if ($Changed) { return $Changed }
    $a = git diff --name-only HEAD
    $b = git ls-files --others --exclude-standard
    @($a) + @($b) | Where-Object { $_ } | Sort-Object -Unique
}

function Invoke-SelfTest {
    $script:fail = 0
    function Check($name, [bool]$ok) {
        if ($ok) { Write-Host "  ok   $name" } else { Write-Host "  FAIL $name"; $script:fail++ }
    }
    $self = $PSCommandPath
    $pw = (Get-Process -Id $PID).Path
    # AC4: unknown feature -> list of names, non-zero exit, no test run
    $out = & $pw -NoProfile -File $self -Feature nope 2>&1 | Out-String
    Check 'unknown feature exits non-zero' ($LASTEXITCODE -ne 0)
    Check 'unknown feature lists valid names' (($FeatureFiles.Keys | Where-Object { $out -notmatch $_ }).Count -eq 0)
    Check 'unknown feature runs no test' ($out -notmatch '== Stage')
    # AC1, AC5: stage commands (dry run)
    $out = & $pw -NoProfile -File $self -Feature move -DryRun 2>&1 | Out-String
    Check 'stage 1 runs only TestMove_ tests' ($out -match "(?m)^go test .*-run '\^\(Test\|Fuzz\)Move_' ")
    Check 'stage 2 skips Move and uses -short' ($out -match "(?m)^go test .*-short -skip '\^\(Test\|Fuzz\)Move_' ")
    Check 'no -Full: no full-suite stage' ($out -notmatch 'Stage 4')
    $out = & $pw -NoProfile -File $self -Feature move -Full -DryRun 2>&1 | Out-String
    Check '-Full adds a full suite stage without -short' ($out -match "(?m)^go test -count=1 \.\s*$")
    # AC3: a changed clean file is outside the feature Move
    $out = & $pw -NoProfile -File $self -Feature move -DryRun -Changed clean_safe.go, move_copy.go 2>&1 | Out-String
    Check 'changed clean_safe.go listed as outside the feature' ($out -match 'clean_safe\.go')
    Check 'changed move_copy.go not listed as outside' ($out -notmatch 'outside the feature[^\r\n]*\r?\n(.*\r?\n)*\s+move_copy\.go')
    # map: every feature has tests, and every non-test root .go file has an owner
    foreach ($f in $FeatureFiles.Keys) {
        $n = @(go test -list "^(Test|Fuzz)${f}_" . | Where-Object { $_ -match '^(Test|Fuzz)' }).Count
        Check "feature $f has tests ($n)" ($n -gt 0)
    }
    $orphans = Get-ChildItem -File *.go | Where-Object { -not (Get-FileFeature $_.Name).Count }
    Check 'every .go file has a feature' (-not $orphans)
    if ($orphans) { $orphans | ForEach-Object { Write-Host "       no feature: $($_.Name)" } }
    if ($script:fail) { Write-Host "SELF-TEST FAILED ($script:fail)"; exit 1 }
    Write-Host 'SELF-TEST PASSED'
    exit 0
}

if ($SelfTest) { Invoke-SelfTest }

$feat = if ($Feature) { Get-FeatureName $Feature }
if (-not $feat) {
    if ($Feature) { Write-Host "Unknown feature: '$Feature'" } else { Write-Host 'Missing -Feature.' }
    Write-Host ('Valid features: ' + ($FeatureFiles.Keys -join ', '))
    exit 2
}

$profile = Join-Path ([IO.Path]::GetTempPath()) ("cvtest-$feat-" + [guid]::NewGuid().ToString('N').Substring(0, 8) + '.cover')
$st = Get-Stages $feat $profile
function Show-Cmd($a) { 'go ' + (($a | ForEach-Object { if ($_ -match '[|^]') { "'$_'" } else { $_ } }) -join ' ') }

if ($DryRun) {
    Write-Host "== Stage 1 scope"; Show-Cmd $st.Scope
    Write-Host "== Stage 2 gate"; Show-Cmd $st.Gate
} else {
    $failed = @()
    Write-Host "== Stage 1 scope: $feat tests"
    go @($st.Scope)
    if ($LASTEXITCODE) { $failed += 'scope' }
    Write-Host "== Stage 2 gate: all other tests (-short)"
    go @($st.Gate)
    if ($LASTEXITCODE) { $failed += 'gate' }
}

Write-Host "== Stage 3 touch report ($feat)"
$covered = if ($DryRun) { @() } else { @(Get-CoveredFiles $profile) }
$outside = @($covered | Where-Object { (Get-FileFeature $_) -notcontains $feat -and (Get-FileFeature $_).Count })
$shared = @($covered | Where-Object { (Get-FileFeature $_) -contains 'Shared' -and (Get-FileFeature $_) -notcontains $feat })
Write-Host 'Files outside the feature that the scoped tests ran:'
if ($outside) { $outside | ForEach-Object { Write-Host "  $_  [$((Get-FileFeature $_) -join ',')]" } } else { Write-Host '  none' }
$chg = @(Get-ChangedFiles | Where-Object {
        $o = Get-FileFeature $_
        $o.Count -and $o -notcontains $feat
    })
Write-Host 'Changed files outside the feature (git diff + new files):'
if ($chg) { $chg | ForEach-Object { Write-Host "  $_  [$((Get-FileFeature $_) -join ',')]" } } else { Write-Host '  none' }
Write-Host '(A hint, not a proof: a flat package can share state through package variables.)'
Remove-Item $profile -ErrorAction SilentlyContinue

if ($Full -and $DryRun) { Write-Host '== Stage 4 full suite'; Show-Cmd $st.Full }
if (-not $DryRun -and $Full) {
    Write-Host '== Stage 4 full suite'
    go @($st.Full)
    if ($LASTEXITCODE) { $failed += 'full' }
}
if (-not $DryRun -and $failed) { Write-Host "FAILED stages: $($failed -join ', ')"; exit 1 }
Write-Host 'OK'
exit 0
