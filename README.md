# CleanVibe

CleanVibe is a command line tool for Windows. It frees space on the C: drive. It is written in Go and has one dependency (`golang.org/x/sys`).

It does five jobs:

| Command | Job | Changes data? |
|---|---|---|
| `scan` | List cleanable folders with their sizes | No |
| `clean` | Delete caches, temp files, logs | **Only with `--yes`** |
| `apps` | List installed apps that live on C: | No |
| `inspect` | Show every folder of one app by role and size | No |
| `orphans` | Report AppData folders with no installed app | No. `--clean --yes` sends them to the Recycle Bin |
| `rules` | List the cleaning rules and check a rules file | No |
| `move` | Move an app folder to another drive and leave a junction | Yes |
| `undo` | Undo a move, or repair a move that stopped half way | Yes |
| `doctor` | Check finished moves against the disk; `--purge-old --yes` removes leftover backups | Only `--purge-old --yes` |

## Safety model

- **Dry run by default.** `clean` only counts what it would delete. It deletes nothing without `--yes`.
- **Deny list.** CleanVibe refuses to touch drive roots, the user profile, `Documents`, `Desktop`, `Downloads`, `Pictures`, `Videos`, `Music`, `OneDrive`, `AppData` itself, `ProgramData`, `Program Files` and `Windows`. Inside `Windows` only a short allow list is cleanable (`Temp`, `SoftwareDistribution`, `Minidump`, `Prefetch`, `Logs`, `LiveKernelReports`, `memory.dmp`).
- **Links are never followed.** A junction or symlink is removed as a link. CleanVibe never goes through it. `move` refuses an app folder that contains a link.
- **Running apps are skipped.** A rule that lists programs (for example `chrome.exe`) is skipped while one of them runs.
- **Keep list.** Paths in `%APPDATA%\CleanVibe\keep.txt` are never deleted.
- **Recent files stay.** Some rules keep files younger than a set age (`min_age_hours`).
- **`move` is reversible.** Every step is written to a journal. `cleanvibe undo <appdir>` puts the folder back. After a crash, the next `move` or `undo` repairs the unfinished move.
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

All examples below are dry runs. Numbers come from one machine and differ on yours. `<you>` stands for the user name.

### scan

```text
cleanvibe scan [--json]
```

Lists every rule with its size, plus folders found by name (`Cache`, `Logs`, `Temp` and similar) under `%LOCALAPPDATA%` and `%APPDATA%`. Kind `safe` and `unsafe` come from the rules file. Kind `detected` is a name match, not a rule. Nothing is deleted.

```text
    5.8 GB   12272 files  safe      User Temp files  [1 locked, 1064 recent kept]  owner: -
    5.7 GB  119861 files  safe      npm cache  [1 links]  owner: -
    2.0 GB   63881 files  detected  C:\Users\you\AppData\Local\uv\cache  owner: -
    1.0 GB    8982 files  safe      Google Chrome cache (all profiles)  owner: Google Chrome
```

`owner:` names the installed app that owns the folder. `-` means no owner was found. The first path of an item that has an owner decides.

`--json` prints one JSON object: `{"items":[...]}`. An item with an owner has an `owner` field. An item without an owner has none.

### clean

```text
cleanvibe clean [--all] [--yes] [--json] [--verbose] [--recycle] [--reclaim] [--on-reboot]
```

| Flag | Effect |
|---|---|
| (none) | Dry run. Only `safe` rules. |
| `--yes` | Really delete. Without it nothing is deleted. |
| `--all` | Also run `unsafe` rules (they cost re-download time) and the `detected` folders. |
| `--recycle` | Send `detected` folders to the Recycle Bin instead of deleting them. Rules always delete. |
| `--reclaim` | With `--yes`: truncate a locked log-like file to zero bytes. This frees its space while the program keeps the file open. Only names that end in `.log`, `.txt`, `.out`, `.old` or `.etl`, or rotated logs such as `x.log.1`, are truncated. Other locked files (databases, caches) are only counted as `locked`. |
| `--on-reboot` | With `--yes`: queue a locked file for deletion at the next restart. Needs admin. In a normal terminal it prints `--on-reboot needs admin: run in an elevated terminal. Nothing was queued.` and queues nothing. |
| `--verbose` | Print the paths of each item. |
| `--json` | Print the report as JSON. |

`--reclaim` and `--on-reboot` change nothing in a dry run. Without them a locked file is only counted as `locked`. The deny list and the keep list still apply to locked files. A dry run with the new flags looks the same as a normal one:

```text
Total: would free 14.4 GB in 144904 files. Locked: 1. Errors: 0. Skipped: 6.
2 not-safe rules and all detected folders are not included. Use --all.
Dry run, nothing deleted. Use --yes to clean.
```

Example dry run:

```text
would free        5.8 GB   12210 files  User Temp files  [1 locked, 118 recent kept]
would free        1.0 GB    8982 files  Google Chrome cache (all profiles)
skipped                -  Claude desktop (Electron cache): Claude.exe is running, close it and try again

Total: would free 14.4 GB in 144801 files. Locked: 1. Errors: 0. Skipped: 6.
2 not-safe rules and all detected folders are not included. Use --all.
Dry run, nothing deleted. Use --yes to clean.
```

Notes after a name: `locked` (file in use), `recent kept` (too young), `whitelisted` (keep list), `denied` (deny list), `links` (removed as a link, not followed).

Keep list: `%APPDATA%\CleanVibe\keep.txt`. One path per line. `#` starts a comment. `%VARS%` work.

### apps

```text
cleanvibe apps [--details] [--drives] [--snapshot <file>]
cleanvibe apps --recent [N] [--days D]
cleanvibe apps --on-c
```

Lists installed apps that live on C:. Sources: the registry uninstall keys, folders in `Program Files`, and Steam libraries. The columns are size, name, source (`registry`, `uninstaller`, `icon`, `msi`, `folder`, `steam`), a `service` marker and the folder.

`apps --drives` adds the standard folders (`Apps`, `Games`, `Programs`, `Portable`) of every other fixed drive (removable and network drives are skipped) and every path in the roots file `%APPDATA%\CleanVibe\roots.txt` (one path per line, `#` comments, `%VAR%` allowed). A drive root, `Program Files`, `Program Files (x86)`, `%USERPROFILE%`, `%WINDIR%` and relative paths are refused with a message and the line is ignored. A root that is missing or unreadable gets one warning and is skipped. The owner index and `orphans` always use these roots, so an app there owns its AppData folder. `orphans --clean --yes` aborts when a root of the file is on an offline volume, unless you add `--allow-offline-roots`.

`apps --recent` lists the apps installed in the last D days (default 7), newest first, at most N (default all). The date is the registry `InstallDate`. When it is missing or malformed, the creation time of the app folder is used and the line says `folder time`. It reads only and changes nothing.

`apps --on-c` lists the non-OS apps on C: by size, with a move-safety tier. It also finds per-user installs with no registry entry: `%LOCALAPPDATA%\Programs\*` and Squirrel layouts (`Update.exe` plus `app-<version>`). For a Squirrel app the unit to move is the whole `%LOCALAPPDATA%\<App>` folder, and that is the path shown. Tiers: `SAFE` (no blocker), `CAUTION` (self-updating: Squirrel or Electron updater, an update may replace the junction, see `doctor`), `SYSTEM-BOUND` (a `move` blocker such as a driver, boot service, AppX or anti-cheat, with the reason), `unknown` (folder not readable). After the tier comes the install kind: `squirrel`, `electron` (Electron updater), `msi` (uninstall key has `WindowsInstaller=1`) or `win32` (anything else). The kind is a label only and never changes the tier. VC++ redistributables and .NET runtimes are not listed. A folder that is already a junction to another volume is not listed. It reads only and changes nothing.

`apps --on-c` then prints "Hidden giants on C:" (CV-APPS-13): developer and runtime folders of 100 MB or more (`.cargo`, `.rustup`, `.ollama`, `.gradle`, `.nuget\packages`, npm cache, pnpm store, VS Code extensions, JetBrains), with the safest way to relocate each. Env var first (`prefer-env: CARGO_HOME`), tool setting next, junction with `move` only as fallback. Nothing is rated SAFE. `Packages` (MSIX, WSL), `Docker` and `Package Cache` are `special`: use the tool's own setting or export. `.ssh`, `.aws` and `.kube` are listed as `protected` with no hint. A folder that is a junction to another volume, or is already relocated by its env var, is not listed. `apps --on-c --json` prints `{"apps": [...], "giants": [...]}`; each giant has `folder`, `tool`, `size`, `rating`, `env` and `hints` (env var or tool setting first). Report only: nothing is moved and no env var is set.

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
cleanvibe orphans [--home] [--min bad|weak|good|strong] [--snapshot <file>] [--clean [--yes] [--include-userdata] [--allow-offline-roots]]
```

Scores each folder in `%LOCALAPPDATA%` and `%APPDATA%` that no installed app seems to own. Each reason adds or removes points (for example "no installed app matches", "untouched 90 days", "only cache, log or temp folders", "Roaming (settings live here)"). The level is `bad`, `weak`, `good` or `strong`. `--min` hides folders below a level. Without `--clean` it deletes nothing.

`orphans --home` audits the folders directly under `%USERPROFILE%` instead. Windows folders (Documents, Desktop, Downloads and so on) are skipped. Each other folder shows its size and a class: `owned` (an installed app matches the name, or a known tool folder such as `.gradle` fits an installed app), `unmatched` (no app found; no action) or `protected` (`.ssh`, `.aws`, `.azure`, `.kube`, `.gnupg`, `.config`, `.git*`, `source`, `repos`). It is report only and takes no other flag.

```text
 +3 good   unmatched cache        2.3 MB  C:\Users\<you>\AppData\Local\.Raycast.backups
                                  +1 no installed app matches; +2 untouched 90 days
 +0 weak   unmatched config          0 B  C:\Users\<you>\AppData\Roaming\xpdf
                                  +1 no installed app matches; -1 Roaming (settings live here)
79 folders at level weak or higher. Nothing was changed.
```

Two more columns say how sure the match is and what the folder holds. **Evidence** is `matched` (a snapshot entry of an uninstalled app matches the name) or `unmatched`. **Class** is `cache` (only cache, log or temp folders), `config` (settings files, or a Roaming folder) or `userdata` (a database over 50 MB, a folder named save, saves, profile or documents, a save or vault marker within 3 levels such as `SaveGames`, `.sav`, `.kdbx`, `wallet.dat` or a database over 64 KB, any `AppData\LocalLow\<Vendor>\<App>` folder that holds more than logs, crashes and caches, or a class the tool cannot decide).

Treat the score as a hint. Check a folder by hand before you delete it.

`--clean` acts on folders at level `good` or higher. It is a dry run unless you add `--yes`. With `--yes` each folder goes to the **Recycle Bin**, so you can restore it. The deny list and the keep list apply. A link is never followed. A folder that is in use, missing or below `good` is skipped. A folder of class `userdata` is also skipped, with the reason, unless you add `--include-userdata`. Even then it goes to the Recycle Bin. `--yes` or `--include-userdata` without `--clean` is an error.

```text
would recycle     2.3 MB  C:\Users\you\AppData\Local\.Raycast.backups
              unmatched / cache
              +1 no installed app matches; +2 untouched 90 days

would recycle 15 folders (148.3 MB). Skipped: 0. Failed: 0.
Dry run, nothing changed. Add --yes to send them to the Recycle Bin.
```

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
30 rules. "admin" rules run only in an elevated terminal.
```

`--check <file>` checks one file and exits with code 1 if it has errors:

```text
> cleanvibe rules --check rules.json
ok: 30 rules in rules.json

> cleanvibe rules --check bad.json
bad.json: warning: rule 1 (id "a"): unknown field "safee" is ignored
bad.json: error: rule 1 (id "a"): unknown kind "folder", use dir, glob or walk
error: bad.json has 1 errors
```

An unknown field is a warning (probably a typo). See [docs/rules.md](docs/rules.md).

### move

```text
cleanvibe move [--verify-hash] <appdir> <newdir>
```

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
cleanvibe undo [<appdir>]
```

With a path: removes the junction, copies the folder back and restores the registry value. With no argument: repairs unfinished moves, then lists the journal (`state  src -> dst`). The journal is `%LOCALAPPDATA%\cleanvibe\moves.json`. If the environment variable `CLEANVIBE_HOME` is set, the journal is `%CLEANVIBE_HOME%\moves.json` instead. Tests use this so they never touch the real journal.

```text
done        C:\Program Files\MyApp -> D:\Apps\MyApp
```

States are `copying`, `copied`, `renamed`, `linked`, `done`, `undone` and `rolledback`. Only `done` moves can be undone.

### doctor

```text
cleanvibe doctor [--purge-old [--yes]]
```

Reports, for each finished move and corral, `OK` or a finding (`TARGET_OFFLINE`, `DANGLING_JUNCTION`, `CLOBBERED_BY_UPDATER`, `JUNCTION_ELSEWHERE`, `LEFTOVER_OLD`, `UNFINISHED`, `CORRAL_ITEMS`). Exit code 1 on any finding. Reads only. `--purge-old --yes` removes leftover `.cleanvibe-old` folders of `done` moves that have no other finding. See `docs/move.md`.

## Rules file

Cleaning rules live in `rules.json`. It is embedded in the program. The file at `%APPDATA%\CleanVibe\rules.json` adds rules. A user rule with an existing `id` replaces the built-in rule. A broken user file gives a warning and is ignored. Use `cleanvibe rules` to see the result and `cleanvibe rules --check <file>` to test a file. Format, kinds and examples: [docs/rules.md](docs/rules.md).

## Limits and known gaps

- Windows only. No Linux or macOS build.
- `move` does not carry hard links (they become full copies). Services and apps that check their own path may break after a move.
- `move` copies with `robocopy`. It checks file lists, sizes, times and data streams. It compares the file content only with `--verify-hash`, which is off by default because it reads all the data twice.
- `orphans` and `detected` folders are heuristics. They can be wrong.
- Rules marked `admin` are skipped in a normal terminal.
- Recycle Bin support covers `detected` folders (`clean --recycle`) and orphan folders (`orphans --clean`). Rules always delete.
- `--reclaim` empties a locked log-like file but does not delete it. It does not touch other locked files. `--on-reboot` needs admin and acts only at the next restart.
- No installer.

## Tickets and commits

Work is tracked in `tickets/`. One file per ticket: `tickets/CV-<AREA>-<N>.md`, written from `tickets/TEMPLATE.md`. Areas: MOVE, CLEAN, SCAN, APPS, ORPH. Test tickets use `T`, bug tickets use `B`. Each ticket has acceptance criteria in Given / When / Then form. See `tickets/README.md`.

One commit per ticket. The message is `[CV-<AREA>-<N>]: <ticket title>`, then a blank line and a short description.

Run the checks before a commit:

```powershell
go vet ./...
go test -count=1 ./...
```

`reports/` holds the research on similar tools (BleachBit, FreeMove, Steam Mover, BCUninstaller) that shaped the tickets.

## License

CleanVibe is licensed under the Apache License 2.0. Copyright 2026 Andrei Arakhouski. See [LICENSE](LICENSE).

Some of the tools in `reports/` are GPL projects. The reports used them for ideas only. No code was copied from them.
