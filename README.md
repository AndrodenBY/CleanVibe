# CleanVibe

CleanVibe is a command line tool for Windows. It frees space on the C: drive. It is written in Go and has one dependency (`golang.org/x/sys`).

It has these commands:

| Command | Job | Changes data? |
|---|---|---|
| `scan` | List cleanable folders with their sizes | No |
| `clean` | Delete caches, temp files, logs | **Only with `--yes`** |
| `apps` | List installed apps that live on C: | No. `--snapshot <file>` writes that file |
| `inspect` | Show every folder of one app by role and size | No |
| `orphans` | Report AppData folders with no installed app | No. `--clean --yes` sends them to the Recycle Bin |
| `rules` | List the cleaning rules and check a rules file | No |
| `report` | Print one Markdown page of all findings | No |
| `move` | Move an app folder to another drive and leave a junction | **Yes, at once.** `--dry-run` changes nothing |
| `undo` | Undo a move, or repair a move that stopped half way | **Yes, at once.** No dry run |
| `doctor` | Check finished moves and corrals against the disk, resolve a replaced junction | Only `--purge-old --yes` and `--resolve ... --yes` |
| `corral` | Collect loose files of one app in an app root into a folder | Only `--cluster ... --yes`, `--heal` and `--undo` |
| `version` | Print the version | No |

## Safety model

- **Dry run by default.** `clean`, `orphans --clean` and `corral --cluster` only show what they would do. They change nothing without `--yes`. `move`, `undo`, `corral --heal` and `corral --undo` act at once. `move` has `--dry-run`.
- **Deny list.** CleanVibe never deletes a protected folder itself or a folder above it. There are two groups:
  - **The folder and its parents, not each path inside it:** drive roots, the user profile, `Documents`, `Desktop`, `Downloads`, `Pictures`, `Videos`, `Music`, `OneDrive`, `AppData` with its `Local` and `Roaming` folders, `ProgramData` and the Public profile. A rule that names every child of such a folder (for example `Documents\*`) is refused. A rule that names something inside it (for example `Downloads\*.tmp`) works. So your own rules can delete files in `Documents`.
  - **The whole tree:** `Program Files` (all variants), `%USERPROFILE%\.ssh` and `Windows`. Inside `Windows` only a short allow list is cleanable (`Temp`, `SoftwareDistribution`, `SoftwareDistribution.old`, `Minidump`, `Prefetch`, `Logs`, `LiveKernelReports`, `memory.dmp`).
  - **Not covered:** user folders that you moved to another place (for example `D:\Docs`) and the profiles of other users. Put such paths in the keep list.
- **Links are never followed.** A junction or symlink is removed as a link. CleanVibe never goes through it. `move` refuses an app folder that contains a link.
- **Running apps are skipped.** A rule that lists programs (for example `chrome.exe`) is skipped while one of them runs.
- **Keep list.** Paths in `%APPDATA%\CleanVibe\keep.txt` are never deleted.
- **Recent files stay.** Some rules keep files younger than a set age (`min_age_hours`).
- **`move` is reversible.** Every step of a move and of an undo is written to a journal. `cleanvibe undo <appdir>` puts the folder back. After a crash, the next `move` or `undo` repairs the unfinished work.
- **`orphans` is a report.** It deletes nothing. `orphans --clean --yes` is the only way to act, and it uses the Recycle Bin.

See [docs/move.md](docs/move.md) for how `move` stays safe.

## Install and build

Requirements: Windows 10 or 11, Go (see `go.mod` for the version). `move` uses `robocopy`, which ships with Windows.

```powershell
go build -o cleanvibe.exe .
.\cleanvibe.exe
```

Run `cleanvibe` with no argument to see the usage text. `cleanvibe --version` (or `cleanvibe version`) prints the version.

`scripts\build.ps1` builds `cleanvibe.exe` with the version from `git describe`. `scripts\release.ps1` writes zips for amd64 and arm64 and a `SHA256SUMS.txt` file to `dist\`. It publishes nothing. There is no installer.

Some actions need an elevated terminal: rules marked `admin` (Windows Temp, Windows Update, system crash dumps), and the registry update in `move` for machine-wide apps.

## Commands

All examples below are dry runs or read-only commands. Numbers come from one machine and differ on yours. `<you>` stands for the user name.

`--json` prints one JSON value to stdout. These commands have it: `scan`, `clean`, `apps --on-c`, `orphans`, `rules`, `move`, `undo`, `doctor` and `corral`.

### scan

```text
cleanvibe scan [--json] [--details] [--only <ids>] [--skip <ids>]
```

Lists every rule with its size, plus folders found by name (`Cache`, `Logs`, `Temp` and similar) under `%LOCALAPPDATA%` and `%APPDATA%`. Kind `safe` and `unsafe` come from the rules file. Kind `detected` is a name match, not a rule. Nothing is deleted.

```text
    5.8 GB   12272 files  safe      User Temp files  [1 locked, 1064 recent kept]  owner: -
    5.7 GB  119861 files  safe      npm cache  [1 links]  owner: -
    2.0 GB   63881 files  detected  C:\Users\you\AppData\Local\uv\cache  owner: -
    1.0 GB    8982 files  safe      Google Chrome cache (all profiles)  owner: Google Chrome
```

`owner:` names the installed app that owns the folder. `-` means no owner was found. The first path of an item that has an owner decides.

Sizes are the space on the disk. A sparse or compressed file counts with the space that it really uses.

`--details` lists up to three largest parts of each item of 1 GB or more:

```text
    5.9 GB  122480 files  safe      npm cache  [1 links]  owner: npx (on PATH)
        5.0 GB  C:\Users\you\AppData\Local\npm-cache\_cacache
```

`--only <ids>` and `--skip <ids>` select items. See [clean](#clean). Items that you leave out are not measured, so `scan --only npm-cache` is fast.

`--json` prints one JSON object: `{"items":[...]}`. An item with an owner has an `owner` field. An item without an owner has none. With `--details`, a large item has a `largest` list of `path` and `bytes`.

### clean

```text
cleanvibe clean [--all] [--yes] [--json] [--verbose] [--only <ids>] [--skip <ids>] [--recycle] [--reclaim] [--on-reboot]
```

| Flag | Effect |
|---|---|
| (none) | Dry run. Only `safe` rules. |
| `--yes` | Really delete. Without it nothing is deleted. |
| `--all` | Also run `unsafe` rules (they cost re-download time) and the `detected` folders. |
| `--only <ids>` | Run only these rules. The ids are separated by commas. `cleanvibe rules` lists them. The id `detected` stands for all detected folders. A not-safe rule still needs `--all`. |
| `--skip <ids>` | Leave these rules out. `--skip` is applied after `--only`. |
| `--recycle` | Send `detected` folders to the Recycle Bin instead of deleting them. Rules always delete. Needs `--all`. |
| `--reclaim` | With `--yes`: truncate a locked log-like file to zero bytes. This frees its space while the program keeps the file open. Only names that end in `.log`, `.txt`, `.out`, `.old` or `.etl`, or rotated logs such as `x.log.1`, are truncated. Other locked files (databases, caches) are only counted as `locked`. |
| `--on-reboot` | With `--yes`: queue a locked file for deletion at the next restart. Needs admin. In a normal terminal the command stops with `--on-reboot needs admin: run in an elevated terminal. Nothing was deleted or queued` and exit code 1. |
| `--verbose` | Print the paths of each item. |
| `--json` | Print the report as JSON. |

An unknown, missing or empty id stops the command with exit code 2, and nothing is deleted. Ids are case-sensitive. `--recycle` stops with exit code 2 when `--only` or `--skip` leaves out the detected folders. Without `--yes`, `--only` and `--skip` only show what the selected rules would free:

```text
> cleanvibe clean --only gradle-caches
skipped                -  Gradle caches (re-download cost): not safe, needs --all
```

`--reclaim` and `--on-reboot` change nothing in a dry run. Without them a locked file is only counted as `locked`. The deny list and the keep list still apply to locked files. A dry run with these flags looks the same as a normal one:

```text
Total: would free 14.4 GB in 144904 files. Locked: 1. Errors: 0. Skipped: 6.
5 not-safe rules and all detected folders are not included. Use --all.
Dry run, nothing deleted. Use --yes to clean.
```

Example dry run:

```text
would free        5.8 GB   12210 files  User Temp files  [1 locked, 118 recent kept]
would free        1.0 GB    8982 files  Google Chrome cache (all profiles)
skipped                -  Claude desktop (Electron cache): Claude.exe is running, close it and try again

Total: would free 14.4 GB in 144801 files. Locked: 1. Errors: 0. Skipped: 6.
5 not-safe rules and all detected folders are not included. Use --all.
Dry run, nothing deleted. Use --yes to clean.
```

Notes after a name: `locked` (file in use), `recent kept` (too young), `whitelisted` (keep list), `denied` (deny list), `links` (removed as a link, not followed).

Keep list: `%APPDATA%\CleanVibe\keep.txt`. One path per line. `#` starts a comment. `%VARS%` work.

### apps

```text
cleanvibe apps [--details] [--drives] [--snapshot <file>]
cleanvibe apps --recent [N] [--days D]
cleanvibe apps --on-c [--json]
```

Lists installed apps that live on C:. Sources: the registry uninstall keys, folders in `Program Files`, and Steam libraries. The columns are size, name, source (`registry`, `uninstaller`, `icon`, `msi`, `folder`, `steam`), a `service` marker and the folder.

`apps --drives` adds the standard folders (`Apps`, `Games`, `Programs`, `Portable`) of every other fixed drive (removable and network drives are skipped) and every path in the roots file `%APPDATA%\CleanVibe\roots.txt` (one path per line, `#` comments, `%VAR%` allowed). A drive root, `Program Files`, `Program Files (x86)`, `%USERPROFILE%`, `%WINDIR%` and relative paths are refused with a message and the line is ignored. A root that is missing or unreadable gets one warning and is skipped. The owner index and `orphans` always use these roots, so an app there owns its AppData folder. `orphans --clean --yes` aborts when a root of the file is on an offline volume, unless you add `--allow-offline-roots`.

`apps --recent` lists the apps installed in the last D days (default 7), newest first, at most N (default all). The date is the registry `InstallDate`. When it is missing or malformed, the creation time of the app folder is used and the line says `folder time`. It reads only and changes nothing.

`apps --on-c` lists the non-OS apps on C: by size, with a move-safety tier. It also finds per-user installs with no registry entry: `%LOCALAPPDATA%\Programs\*` and Squirrel layouts (`Update.exe` plus `app-<version>`). For a Squirrel app the unit to move is the whole `%LOCALAPPDATA%\<App>` folder, and that is the path shown. Tiers: `SAFE` (no blocker), `CAUTION` (self-updating: Squirrel or Electron updater, an update may replace the junction, see `doctor`), `SYSTEM-BOUND` (a `move` blocker such as a driver, boot service, AppX or anti-cheat, with the reason), `unknown` (folder not readable). After the tier comes the install kind: `squirrel`, `electron` (Electron updater), `msi` (uninstall key has `WindowsInstaller=1`) or `win32` (anything else). The kind is a label only and never changes the tier. VC++ redistributables and .NET runtimes are not listed. A folder that is already a junction to another volume is not listed. It reads only and changes nothing.

`apps --on-c` then prints "Hidden giants on C:" (CV-APPS-13): developer and runtime folders of 100 MB or more (`.cargo`, `.rustup`, `.ollama`, `.gradle`, `.nuget\packages`, npm cache, pnpm store, VS Code extensions, JetBrains), with the safest way to relocate each. Env var first (`prefer-env: CARGO_HOME`), tool setting next, junction with `move` only as fallback. Nothing is rated SAFE. `Packages` (MSIX, WSL), `Docker`, `Package Cache` and `%LOCALAPPDATA%\wsl` are `special`: use the tool's own setting or export. The Windows items `hiberfil.sys`, `pagefile.sys`, `Windows.old` and `%WINDIR%\Installer` are `special` too. Each one shows the safe Windows command or setting (for example `powercfg /hibernate off`), or says why you must leave it. CleanVibe never runs these commands. `.ssh`, `.aws` and `.kube` are listed as `protected` with no hint. A folder that is a junction to another volume, or is already relocated by its env var, is not listed. `apps --on-c --json` prints `{"apps": [...], "giants": [...]}`; each giant has `folder`, `tool`, `size`, `rating`, `env` and `hints` (env var or tool setting first). Report only: nothing is moved and no env var is set.

```text
    7.7 MB  AutoHotkey                                registry               C:\Program Files\AutoHotkey
  403.5 MB  Git                                       registry               C:\Program Files\Git
    6.9 GB  PostgreSQL 18                             registry     service   C:\Program Files\PostgreSQL\18
```

`--details` adds a `move:` line under each app: `movable`, `blocked: <reason>`, or `unknown` when the folder cannot be read. It uses the same read-only checks as `move` and starts no move. It also adds services, shortcuts and App Paths entries:

```text
    7.7 MB  AutoHotkey                                registry               C:\Program Files\AutoHotkey
            move: movable
            shortcut: AutoHotkey Dash -> C:\Program Files\AutoHotkey\UX\AutoHotkeyUX.exe
```

`--snapshot <file>` saves the list as JSON. `orphans --snapshot` reads it, so it can tell an app you uninstalled from an app that never existed.

### inspect

```text
cleanvibe inspect <app>
```

Shows every folder of one app, grouped by role: Program, Shared data (`ProgramData`), Settings and saves (Roaming, Local, `Documents\My Games`, home dot-folders), Disposable cache and Low-integrity data (`LocalLow`). Each role has a size. Each folder is marked Protected or Cleanable. Only a folder whose data class is `cache` is Cleanable. A name that matches several apps lists them and stops. A name that matches none exits with an error. An exact name wins over longer names. `inspect` never deletes.

### orphans

```text
cleanvibe orphans [--json] [--min bad|weak|good|strong] [--snapshot <file>] [--clean [--yes] [--include-userdata] [--allow-offline-roots]]
cleanvibe orphans --home [--json]
```

Scores each folder in `%LOCALAPPDATA%` and `%APPDATA%`, and each `AppData\LocalLow\<Vendor>\<App>` folder, that no installed app seems to own. Each reason adds or removes points (for example "no installed app matches", "untouched 90 days", "only cache, log or temp folders", "Roaming (settings live here)"). A folder inside the folder of a vendor that still has an installed app loses 5 points. The level is `bad`, `weak`, `good` or `strong`. `--min` hides folders below a level. Without `--clean` it deletes nothing.

`orphans --home` audits the folders directly under `%USERPROFILE%` instead. Windows folders (Documents, Desktop, Downloads and so on) are skipped. Each other folder shows its size and a class: `owned` (an installed app matches the name, or a known tool folder such as `.gradle` fits an installed app), `unmatched` (no app found; no action) or `protected` (`.ssh`, `.aws`, `.azure`, `.kube`, `.gnupg`, `.config`, `.git*`, `source`, `repos`). It is report only and takes no other flag than `--json`.

```text
 +3 good   unmatched cache        2.3 MB  C:\Users\<you>\AppData\Local\.Raycast.backups
                                  +1 no installed app matches; +2 untouched 90 days
 +0 weak   unmatched config          0 B  C:\Users\<you>\AppData\Roaming\xpdf
                                  +1 no installed app matches; -1 Roaming (settings live here)
79 folders at level weak or higher. Nothing was changed.
```

Two more columns say how sure the match is and what the folder holds. **Evidence** is `matched` (a snapshot entry of an uninstalled app matches the name) or `unmatched`. **Class** is `cache` (only cache, log or temp folders), `config` (settings files, or a Roaming folder) or `userdata` (a database over 50 MB, a folder named save, saves, profile or documents, a save or vault marker within 3 levels such as `SaveGames`, `.sav`, `.kdbx`, `wallet.dat` or a database over 64 KB, any `AppData\LocalLow\<Vendor>\<App>` folder that holds more than logs, crashes and caches, a file that is not a known settings, cache or log type, a folder that cannot be read completely, or a class the tool cannot decide).

Treat the score as a hint. Check a folder by hand before you delete it.

`--clean` acts on folders at level `good` or higher. It is a dry run unless you add `--yes`. With `--yes` each folder goes to the **Recycle Bin**, so you can restore it. The deny list and the keep list apply. A link is never followed. A folder that is in use, missing or below `good` is skipped. A folder of class `userdata` is also skipped, with the reason, unless you add `--include-userdata`. Even then it goes to the Recycle Bin. `--yes` or `--include-userdata` without `--clean` is an error.

```text
would recycle     2.3 MB  C:\Users\you\AppData\Local\.Raycast.backups
              unmatched / cache
              +1 no installed app matches; +2 untouched 90 days

would recycle 15 folders (148.3 MB). Skipped: 0. Failed: 0.
Dry run, nothing changed. Add --yes to send them to the Recycle Bin.
```

`--json` works with the report, with `--home` and with `--clean`. The report is `{"min_level":...,"items":[...]}`. Each item has `score`, `level`, `evidence`, `class`, `bytes`, `path` and `reasons`. With `--clean`, the output also has `dry_run` and `totals`, and each item has a `result` (`would_recycle`, `recycled`, `skipped` or `failed`). `--clean --json` is a dry run too, until you add `--yes`.

### rules

```text
cleanvibe rules [--json]
cleanvibe rules --check <file>
```

Lists the built-in rules and your user rules. Columns: id, kind, `safe` or `unsafe`, `admin` if the rule needs an elevated terminal, the source (`built-in`, `user`, `user, replaces built-in`) and the name. It also checks your user file and prints every problem.

```text
temp-user              dir   safe         built-in                 User Temp files
temp-windows           dir   safe   admin built-in                 Windows Temp files
...
35 rules. "admin" rules run only in an elevated terminal.
```

`--check <file>` checks one file and exits with code 1 if it has errors:

```text
> cleanvibe rules --check rules.json
ok: 35 rules in rules.json

> cleanvibe rules --check bad.json
bad.json: warning: rule 1 (id "a"): unknown field "safee" is ignored
bad.json: error: rule 1 (id "a"): unknown kind "folder", use dir, glob or walk
error: bad.json has 1 errors
```

An unknown field is a warning (probably a typo). See [docs/rules.md](docs/rules.md).

### report

```text
cleanvibe report
```

Prints one Markdown page to stdout. The parts are: Space on C:, Cleanable items, Apps on C:, Hidden giants, Orphans and Move health. Each part shows at most 10 rows, the number of rows left out and the command that prints all rows. Save the page with `cleanvibe report > report.md`.

`report` reads only. It takes no argument and no lock. It can run for minutes, because it measures all folders that `scan`, `apps --on-c` and `orphans` measure. A part that cannot run shows its error, the other parts still run, and the exit code is 1. Problems that `doctor` finds are rows in the report. They do not change the exit code.

### move

```text
cleanvibe move [--dry-run] [--update-registry] [--force] [--keep-backup] [--verify-hash] [--json] [--] <appdir> <newdir>
```

`move` acts at once. It has no `--yes`. Run it with `--dry-run` first: that runs the read-only checks, prints the planned steps and changes nothing.

| Flag | Effect |
|---|---|
| `--dry-run` | Print the checks and the planned steps. Exit code 1 when the move would be refused. |
| `--update-registry` | Also write the new path to `InstallLocation`. |
| `--force` | Move a folder with a driver, an auto-start service, an AppX package or anti-cheat, with a warning. A boot or system service always refuses. |
| `--keep-backup` | Keep `<appdir>.cleanvibe-old` after a move to another drive. |
| `--verify-hash` | Compare the SHA-256 of every file after a copy to another drive. |
| `--json` | Print one JSON object to stdout. The text goes to stderr. |

Moves an app folder to another place and leaves a junction at the old path. The app keeps working. On the same drive it renames the folder. On another drive it copies with `robocopy`, verifies the copy, renames the old folder to `<appdir>.cleanvibe-old`, creates the junction, updates the registry `InstallLocation` and removes the backup. The target must be on a local fixed drive with a drive letter. Close the app first. `--verify-hash` also compares the SHA-256 of every file after a copy to another drive. It is off by default, because it reads all the data twice. All flags, steps, failures and recovery: [docs/move.md](docs/move.md).

```text
[1/4] checking space: 1.1 GB needed
[2/4] copying (Ctrl+C cancels)
[3/4] switching folders (Ctrl+C ignored from here)
[4/4] cleaning up
moved. C:\Program Files\MyApp is now a junction to D:\Apps\MyApp
```

(This example output comes from the code, not from a run: no real folder was moved.)

### undo

```text
cleanvibe undo [--json] [<appdir>]
```

With a path: removes the junction, puts the folder back and restores the registry value. It acts at once and has no dry run. It refuses when the junction points to another folder than the journal says. With no argument: repairs unfinished moves, then lists the journal (`state  src -> dst`). So also `undo` without a path can change data after a crash. `undo --json` does the same and prints the list as a JSON array. The journal is `%LOCALAPPDATA%\cleanvibe\moves.json`. If the environment variable `CLEANVIBE_HOME` is set, the journal is `%CLEANVIBE_HOME%\moves.json` instead. Tests use this so they never touch the real journal.

```text
done        C:\Program Files\MyApp -> D:\Apps\MyApp
```

States are `copying`, `copied`, `renamed`, `linked`, `done`, `undone` and `rolledback`. Only `done` moves can be undone. The list also shows `undoing` and `restored` for an undo that did not finish, and `retired` for a record that `doctor --resolve` closed. See [docs/move.md](docs/move.md).

### doctor

```text
cleanvibe doctor [--purge-old [--yes]] [--json]
cleanvibe doctor --resolve <appdir> --keep-c|--re-move [--force] [--yes] [--json]
```

Reports, for each finished move and corral, `OK` or a finding (`TARGET_OFFLINE`, `DANGLING_JUNCTION`, `CLOBBERED_BY_UPDATER`, `JUNCTION_ELSEWHERE`, `SOURCE_MISSING`, `LEFTOVER_OLD`, `KEPT_BACKUP`, `UNFINISHED`, `CORRAL_ITEMS`). The exit code is 1 when there is a problem. `KEPT_BACKUP` is a note, not a problem. Without `--yes` it reads only.

`--purge-old` lists leftover `.cleanvibe-old` folders. With `--yes` it removes those of `done` moves that have no other finding.

`--resolve` repairs `CLOBBERED_BY_UPDATER`: an updater replaced the junction with a real folder. `--keep-c` keeps the folder at `<appdir>` and removes the old target copy. `--re-move` moves the folder at `<appdir>` to the target again. Without `--yes` it prints the plan and changes nothing. It refuses when the target holds files that would be lost, unless you add `--force`.

`--json` prints `{"findings":[...],"warnings":[...]}`. Healthy moves are not listed. See [docs/move.md](docs/move.md).

### corral

```text
cleanvibe corral --scan [--json]
cleanvibe corral --cluster <Name> [--into <Name>] [--root <dir>] [--yes] [--json]
cleanvibe corral --heal [<id>] [--json]
cleanvibe corral --undo [<id>] [--json]
```

An installer sometimes puts loose files directly into an app root such as `D:\Apps`. `--scan` lists such files in groups and reads only. `--cluster` moves the files of one group into `<root>\<Name>\`. It is a dry run unless you add `--yes`. `--heal` changes shortcuts and uninstall entries to the new paths. `--undo` puts everything back. `--heal` and `--undo` act at once and have no dry run. See [docs/corral.md](docs/corral.md).

## Rules file

Cleaning rules live in `rules.json`. It is embedded in the program. The file at `%APPDATA%\CleanVibe\rules.json` adds rules. A user rule with an existing `id` replaces the built-in rule. A broken user file gives a warning and is ignored. Use `cleanvibe rules` to see the result and `cleanvibe rules --check <file>` to test a file. Format, kinds and examples: [docs/rules.md](docs/rules.md).

## Limits and known gaps

- Windows only. No Linux or macOS build. Only the packages under `internal/` also build and test on Linux.
- `move` does not carry hard links (they become full copies). Services and apps that check their own path may break after a move.
- `move` copies with `robocopy`. It checks file lists, sizes, times and data streams. It compares the file content only with `--verify-hash`, which is off by default because it reads all the data twice.
- `orphans` and `detected` folders are heuristics. They can be wrong.
- Rules marked `admin` are skipped in a normal terminal.
- Recycle Bin support covers `detected` folders (`clean --recycle`) and orphan folders (`orphans --clean`). Rules always delete.
- `--reclaim` empties a locked log-like file but does not delete it. It does not touch other locked files. `--on-reboot` needs admin and acts only at the next restart.
- No installer.

## Tickets and commits

Work is tracked in `tickets/`. One file per ticket: `tickets/CV-<AREA>-<N>.md`, written from `tickets/TEMPLATE.md`. Areas: MOVE, CLEAN, SCAN, APPS, ORPH, CORRAL, DOC, QA, CI, GO, PAR, E2E. Test tickets use `T`, bug tickets use `B`. Each ticket has acceptance criteria in Given / When / Then form. See `tickets/README.md`.

One commit per ticket. The message is `[CV-<AREA>-<N>]: <ticket title>`, then a blank line and a short description.

Run the checks before a commit:

```powershell
go vet ./...
go test -count=1 ./...
```

`reports/` holds the research on similar tools (BleachBit, FreeMove, Steam Mover, BCUninstaller) that shaped the tickets.

## License

CleanVibe is licensed under the Apache License 2.0. Copyright 2026. See [LICENSE](LICENSE).

Some of the tools in `reports/` are GPL projects. The reports used them for ideas only. No code was copied from them.
