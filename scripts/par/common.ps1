# Shared helpers for scripts/par/*.ps1 (CV-PAR-1). Dot-source it: . "$PSScriptRoot\common.ps1"
# Works in Windows PowerShell 5.1 and PowerShell 7. Keep this interface stable: CV-PAR-2, -3, -4 use it.
#
# Get-RepoRoot [-From <path>]
#     Returns the absolute path of the folder that holds .git (a folder or a worktree file).
#     Walks up from -From (default: this script's folder). Throws if there is none.
#
# Get-TicketField -Text <string> -Name <string>
#     Returns the value of the table row "| **Name** | value |" as a trimmed string.
#     Returns $null when the row is missing. Name match ignores case.
#
# Read-Ticket -Path <file>
#     Returns a hashtable: Path, Key (e.g. CV-PAR-1), Status ('To Do', 'In Progress', ...),
#     Component, DependsOn (string[] of ticket keys, empty for 'none'), Files (string[] of
#     paths with '/' separators, empty when the field is empty or missing), Wave ([int] or $null).
#     Files: backtick-quoted tokens that look like a path (contain '.' or '/', or are an
#     all-caps root file name such as LICENSE); with no
#     backticks, the comma or line separated tokens. Never throws on a bad ticket: the
#     missing fields are $null or empty and the caller reports "not plannable".
#
# Get-LedgerPath [-From <path>]
#     Returns <main checkout>/.par/state.json, also when -From (default: this script's folder) is in a
#     worktree. All worktrees share this one ledger (CV-PAR-21).
#
# Read-Ledger [-Path <file>]
#     Default path: Get-LedgerPath. Returns a hashtable:
#       Ok (bool), Missing (bool), Error (string or $null),
#       Entries (ordered hashtable: ticket key -> hashtable of fields,
#                fields such as session, branch, worktree, state, approved).
#     A missing file gives Ok=$true, Missing=$true, empty Entries. A damaged file gives
#     Ok=$false, Error=<reason>, empty Entries. It never throws.
#
# Write-Ledger -Entries <hashtable> [-Path <file>]
#     Writes {"version":1,"entries":{...}} to a temp file in the same folder, then renames
#     it over the target. Creates the folder. It overwrites without a check: callers read
#     with Read-Ledger first and stop when Ok is $false, so a damaged file is not lost silently.
#
# Get-BranchInfo -Branch <name>     (CV-PAR-5, naming scheme: docs/parallel-work/naming.md)
#     Parses a branch name "claude/<slug>-<6 hex>" into a hashtable:
#       Branch (the input), Kind ('t','fix','test','spike','merge','docs','tmp' or $null),
#       Key (upper case ticket key such as CV-PAR-2, or $null), Detail (string or $null),
#       Suffix (the 6 hex digits or $null), Known (bool).
#     Slug grammar: <kind>-<key>[-<detail>]  or, for merge, docs and tmp, <kind>[-<key>][-<detail>].
#     Kinds t, fix, test and spike need a key. Known is $false (and the other fields are $null)
#     for every other name: old random names, 'main', 'merge/wave3', an empty or null input.
#     It never throws.
#
# ConvertTo-BranchSlug -Text <string> [-MaxLength <int>]
#     Lower-cases the text, turns every run of characters outside a-z0-9 into one hyphen,
#     removes edge hyphens, cuts to -MaxLength (default 40) and removes a trailing hyphen
#     left by the cut. Returns '' when nothing is left. Never throws.

function Get-RepoRoot {
    param([string]$From = $PSScriptRoot)
    $d = (Resolve-Path -LiteralPath $From).Path
    while ($d) {
        if (Test-Path -LiteralPath (Join-Path $d '.git')) { return $d }
        $parent = Split-Path $d -Parent
        if (-not $parent -or $parent -eq $d) { break }
        $d = $parent
    }
    throw "No git repository found above '$From'."
}

function Get-TicketField {
    param([Parameter(Mandatory)][string]$Text, [Parameter(Mandatory)][string]$Name)
    $re = '(?im)^\|\s*\*\*' + [regex]::Escape($Name) + '\*\*\s*\|\s*(.*?)\s*\|?\s*$'
    $m = [regex]::Match($Text, $re)
    if ($m.Success) { return $m.Groups[1].Value.Trim() }
    return $null
}

function Read-Ticket {
    param([Parameter(Mandatory)][string]$Path)
    $text = Get-Content -LiteralPath $Path -Raw -Encoding UTF8   # PS 5.1 reads a file without BOM as ANSI
    $keyRaw = Get-TicketField $text 'Key'
    $key = $null
    if ($keyRaw -match 'CV-[A-Z]+-[A-Za-z]?\d+') { $key = $Matches[0] }
    $dep = Get-TicketField $text 'Depends on'
    $deps = @()
    if ($dep) { $deps = @([regex]::Matches($dep, 'CV-[A-Z]+-[A-Za-z]?\d+') | ForEach-Object { $_.Value }) }
    $files = @()
    $f = Get-TicketField $text 'Files'
    if ($f) {
        $ticks = @([regex]::Matches($f, '`([^`]+)`') | ForEach-Object { $_.Groups[1].Value })
        if ($ticks.Count) { $cand = $ticks | Where-Object { $_ -cmatch '[./\\]|^[A-Z][A-Z0-9_-]*$' } }
        else { $cand = $f -split '[,;\r\n]' }
        $files = @($cand | ForEach-Object { ($_.Trim() -replace '\\', '/') } | Where-Object { $_ -and $_ -notmatch '^(none|n/a|-)$' })
    }
    $wave = $null
    $w = Get-TicketField $text 'Wave'
    if ($w -match '^\d+$') { $wave = [int]$w }
    @{
        Path = $Path; Key = $key
        Status = (Get-TicketField $text 'Status'); Component = (Get-TicketField $text 'Component')
        DependsOn = $deps; Files = $files; Wave = $wave
    }
}

function Get-LedgerPath {
    param([string]$From = $PSScriptRoot)
    $common = (& git -C (Get-RepoRoot -From $From) rev-parse --path-format=absolute --git-common-dir) | Select-Object -First 1
    if (-not $common) { throw "git cannot find the main checkout from '$From'." }
    Join-Path (Split-Path $common -Parent) '.par/state.json'
}

function Read-Ledger {
    param([string]$Path)
    if (-not $Path) { $Path = Get-LedgerPath }
    $r = @{ Ok = $true; Missing = $false; Error = $null; Entries = [ordered]@{} }
    if (-not (Test-Path -LiteralPath $Path)) { $r.Missing = $true; return $r }
    try {
        $o = Get-Content -LiteralPath $Path -Raw -Encoding UTF8 | ConvertFrom-Json -ErrorAction Stop
        if ($null -eq $o -or $null -eq $o.entries) { throw "no 'entries' object" }
        foreach ($p in $o.entries.PSObject.Properties) {
            $h = @{}
            foreach ($q in $p.Value.PSObject.Properties) { $h[$q.Name] = $q.Value }
            $r.Entries[$p.Name] = $h
        }
    } catch {
        $r.Ok = $false; $r.Error = "ledger '$Path' is damaged: $($_.Exception.Message)"; $r.Entries = [ordered]@{}
    }
    return $r
}

function Write-Ledger {
    param([Parameter(Mandatory)][System.Collections.IDictionary]$Entries, [string]$Path)
    if (-not $Path) { $Path = Get-LedgerPath }
    $dir = Split-Path $Path -Parent
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
    $json = ([ordered]@{ version = 1; entries = $Entries } | ConvertTo-Json -Depth 6)
    $tmp = "$Path.$PID.tmp"
    [System.IO.File]::WriteAllText($tmp, $json, (New-Object System.Text.UTF8Encoding($false)))
    Move-Item -LiteralPath $tmp -Destination $Path -Force
}

function ConvertTo-BranchSlug {
    param([AllowNull()][AllowEmptyString()][string]$Text, [int]$MaxLength = 40)
    if (-not $Text) { return '' }
    $s = ($Text.ToLowerInvariant() -replace '[^a-z0-9]+', '-').Trim('-')
    if ($MaxLength -lt 1) { return '' }
    if ($s.Length -gt $MaxLength) { $s = $s.Substring(0, $MaxLength).TrimEnd('-') }
    return $s
}

function Get-BranchInfo {
    param([AllowNull()][AllowEmptyString()][string]$Branch)
    $info = @{ Branch = $Branch; Kind = $null; Key = $null; Detail = $null; Suffix = $null; Known = $false }
    if (-not $Branch) { return $info }
    $m = [regex]::Match($Branch, '^claude/(?<slug>[a-z0-9]+(?:-[a-z0-9]+)*)-(?<suffix>[0-9a-f]{6})$')
    if (-not $m.Success) { return $info }
    $k = [regex]::Match($m.Groups['slug'].Value, '^(?<kind>t|fix|test|spike|merge|docs|tmp)(?:-(?<rest>.+))?$')
    if (-not $k.Success) { return $info }
    $kind = $k.Groups['kind'].Value
    $rest = $k.Groups['rest'].Value
    $key = $null
    $kr = [regex]::Match($rest, '^(?<key>cv-[a-z]+-\d+)(?:-(?<detail>.+))?$')
    if ($kr.Success) { $key = $kr.Groups['key'].Value.ToUpperInvariant(); $rest = $kr.Groups['detail'].Value }
    if (-not $key -and $kind -in 't', 'fix', 'test', 'spike') { return $info }
    $info.Kind = $kind; $info.Key = $key
    $info.Detail = $(if ($rest) { $rest } else { $null })
    $info.Suffix = $m.Groups['suffix'].Value
    $info.Known = $true
    return $info
}
