# CleanVibe

CleanVibe is a command line tool for Windows. It frees space on the C: drive. It is written in Go and has one dependency (`golang.org/x/sys`).

It does five jobs:

| Command | Job | Changes data? |
|---|---|---|
| `scan` | List cleanable folders with their sizes | No |
| `clean` | Delete caches, temp files, logs | **Only with `--yes`** |
| `apps` | List installed apps that live on C: | No |
| `orphans` | Report AppData folders with no installed app | No (report only) |
| `move` | Move an app folder to another drive and leave a junction | Yes |
| `undo` | Undo a move, or repair a move that stopped half way | Yes |

## Safety model

- **Dry run by default.** `clean` only counts what it would delete. It deletes nothing without `--yes`.
- **Deny list.** CleanVibe refuses to touch drive roots, the user profile, `Documents`, `Desktop`, `Downloads`, `Pictures`, `Videos`, `Music`, `OneDrive`, `AppData` itself, `ProgramData`, `Program Files` and `Windows`. Inside `Windows` only a short allow list is cleanable (`Temp`, `SoftwareDistribution`, `Minidump`, `Prefetch`, `Logs`, `LiveKernelReports`, `memory.dmp`).
- **Links are never followed.** A junction or symlink is removed as a link. CleanVibe never goes through it. `move` refuses an app folder that contains a link.
- **Running apps are skipped.** A rule that lists programs (for example `chrome.exe`) is skipped while one of them runs.
- **Keep list.** Paths in `%APPDATA%\CleanVibe\keep.txt` are never deleted.
- **Recent files stay.** Some rules keep files younger than a set age (`min_age_hours`).
- **`move` is reversible.** Every step is written to a journal. `cleanvibe undo <appdir>` puts the folder back. After a crash, the next `move` or `undo` repairs the unfinished move.
- **`orphans` deletes nothing.** It is a report. You decide what to do.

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
    5.8 GB   12210 files  safe      User Temp files  [1 locked, 88 recent kept]
    5.7 GB  119861 files  safe      npm cache  [1 links]
    2.0 GB   63881 files  detected  C:\Users\<you>\AppData\Local\uv\cache
    1.0 GB    8982 files  safe      Google Chrome cache (all profiles)
```

`--json` prints one JSON object: `{"items":[...]}`.

### clean

```text
cleanvibe clean [--all] [--yes] [--json] [--verbose] [--recycle]
```

| Flag | Effect |
|---|---|
| (none) | Dry run. Only `safe` rules. |
| `--yes` | Really delete. Without it nothing is deleted. |
| `--all` | Also run `unsafe` rules (they cost re-download time) and the `detected` folders. |
| `--recycle` | Send `detected` folders to the Recycle Bin instead of deleting them. Rules always delete. |
| `--verbose` | Print the paths of each item. |
| `--json` | Print the report as JSON. |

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
cleanvibe apps [--details] [--snapshot <file>]
```

Lists installed apps that live on C:. Sources: the registry uninstall keys, folders in `Program Files`, and Steam libraries. The columns are size, name, source (`registry`, `uninstaller`, `icon`, `msi`, `folder`, `steam`), a `service` marker and the folder.

```text
    7.7 MB  AutoHotkey                                registry               C:\Program Files\AutoHotkey
  403.5 MB  Git                                       registry               C:\Program Files\Git
    6.9 GB  PostgreSQL 18                             registry     service   C:\Program Files\PostgreSQL\18
```

`--details` adds services, shortcuts and App Paths entries under each app:

```text
    7.7 MB  AutoHotkey                                registry               C:\Program Files\AutoHotkey
            shortcut: AutoHotkey Dash -> C:\Program Files\AutoHotkey\UX\AutoHotkeyUX.exe
```

`--snapshot <file>` saves the list as JSON. `orphans --snapshot` reads it, so it can tell an app you uninstalled from an app that never existed.

### orphans

```text
cleanvibe orphans [--min bad|weak|good|strong] [--snapshot <file>]
```

Scores each folder in `%LOCALAPPDATA%` and `%APPDATA%` that no installed app seems to own. Each reason adds or removes points (for example "no installed app matches", "untouched 90 days", "only cache, log or temp folders", "Roaming (settings live here)"). The level is `bad`, `weak`, `good` or `strong`. `--min` hides folders below a level. It deletes nothing.

```text
 +3 good       2.3 MB  C:\Users\<you>\AppData\Local\.Raycast.backups
             +1 no installed app matches; +2 untouched 90 days
 +0 weak          0 B  C:\Users\<you>\AppData\Roaming\xpdf
             +1 no installed app matches; -1 Roaming (settings live here)
79 folders at level weak or higher. Nothing was changed.
```

Treat the score as a hint. Check a folder by hand before you delete it.

### move

```text
cleanvibe move <appdir> <newdir>
```

Moves an app folder to another place and leaves a junction at the old path. The app keeps working. On the same drive it renames the folder. On another drive it copies with `robocopy`, verifies the copy, renames the old folder to `<appdir>.cleanvibe-old`, creates the junction, updates the registry `InstallLocation` and removes the backup. The target must be on a local fixed drive with a drive letter. Close the app first. Steps, failures and recovery: [docs/move.md](docs/move.md).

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

With a path: removes the junction, copies the folder back and restores the registry value. With no argument: repairs unfinished moves, then lists the journal (`state  src -> dst`). The journal is `%LOCALAPPDATA%\cleanvibe\moves.json`.

```text
done        C:\Program Files\MyApp -> D:\Apps\MyApp
```

States are `copying`, `copied`, `renamed`, `linked`, `done`, `undone` and `rolledback`. Only `done` moves can be undone.

## Rules file

Cleaning rules live in `rules.json`. It is embedded in the program. The file at `%APPDATA%\CleanVibe\rules.json` adds rules. A user rule with an existing `id` replaces the built-in rule. A broken user file gives a warning and is ignored. Format, kinds and examples: [docs/rules.md](docs/rules.md).

## Limits and known gaps

- Windows only. No Linux or macOS build.
- `move` does not carry hard links or alternate data streams. Services and apps that check their own path may break after a move.
- `move` copies with `robocopy`. It checks file lists and sizes, not hashes.
- `orphans` and `detected` folders are heuristics. They can be wrong.
- Rules marked `admin` are skipped in a normal terminal.
- Recycle Bin support covers `detected` folders only.
- No installer. No license file yet (the owner has not chosen one).

## Tickets and commits

Work is tracked in `tickets/`. One file per ticket: `tickets/CV-<AREA>-<N>.md`, written from `tickets/TEMPLATE.md`. Areas: MOVE, CLEAN, SCAN, APPS, ORPH. Test tickets use `T`, bug tickets use `B`. Each ticket has acceptance criteria in Given / When / Then form. See `tickets/README.md`.

One commit per ticket. The message is `[CV-<AREA>-<N>]: <ticket title>`, then a blank line and a short description.

Run the checks before a commit:

```powershell
go vet ./...
go test -count=1 ./...
```

`reports/` holds the research on similar tools (BleachBit, FreeMove, Steam Mover, BCUninstaller) that shaped the tickets.
