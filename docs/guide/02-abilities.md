# Abilities

What CleanVibe can do today, command by command. State: `main` at `82c8eec`, 2026-12-28.
Rule of thumb: every command is **read only** unless the row says otherwise. These commands act at once, without `--yes`: `move`, `undo`, `corral --heal` and `corral --undo`. Of these, only `move` has a dry run (`--dry-run`).

`--json` prints one JSON value to stdout and never changes what a command does or its exit code.

## 1. Command summary

| Command | Purpose | Changes data? | Lock | Needs admin? |
|---|---|---|---|---|
| `scan [flags]` | Size of every cleanable folder (rules + detected) | No | No | No |
| `clean [flags]` | Delete caches, temp, logs | Only with `--yes` | With `--yes` | Only for `admin` rules and `--on-reboot` |
| `apps [flags]` | List installed apps on C: | No (`--snapshot <file>` writes that file) | No | No |
| `inspect <app>` | All folders of one app by role | No | No | No |
| `orphans [flags]` | Report AppData folders with no app | No (`--clean --yes` recycles) | With `--clean --yes` | No |
| `rules [--json] / --check <f>` | List and validate rules | No | No | No |
| `report` | One Markdown page of all findings | No | No | No |
| `move [flags] <src> <dst>` | Move an app folder, leave a junction | Yes, at once. `--dry-run`: no | Yes (not with `--dry-run`) | Registry update for machine-wide apps |
| `undo [--json] [<appdir>]` | Undo a move, or repair crashed ones | Yes, at once | Yes | As for move |
| `corral --scan` | List loose files in app roots | No | No | No |
| `corral --cluster … [--yes]` | Move loose items into `<root>\<App>\` | Only with `--yes` | With `--yes` | No |
| `corral --heal [<id>]` | Point shortcuts and uninstall entries to the new paths | Yes, at once | Yes | For machine-wide entries |
| `corral --undo [<id>]` | Put healed values and items back | Yes, at once | Yes | For machine-wide entries |
| `doctor [--purge-old [--yes]]` | Check moves and corrals against the disk, remove old backups | Only `--purge-old --yes` | Only with `--yes` | No |
| `doctor --resolve <appdir> …` | Repair a junction that an updater replaced | Only with `--yes` | Only with `--yes` | Registry update for machine-wide apps |
| `version`, `--version` | Print the version | No | No | No |

No argument prints the usage text and exits 2. A wrong flag of `clean`, `scan` or `move` exits 2, and so does an unknown rule id. Any other error prints `error: …` and exits 1.

## 2. Cleaning

### 2.1 `scan [--json] [--details] [--only <ids>] [--skip <ids>]`
- Lists all 35 built-in rules and user rules with size, file count and a note: `[N locked, N recent kept, N links]`.
- Sizes are the space on the disk, also for sparse and compressed files (CV-SCAN-6).
- Adds **detected** folders: names such as `Cache`, `Logs`, `Temp` under `%LOCALAPPDATA%` and `%APPDATA%` (a name match, not a rule).
- Shows `owner:` (the installed app that owns the folder) or `-`.
- `--details` lists up to three largest parts of each item of 1 GB or more (CV-SCAN-7). In JSON they are in `largest`.
- `--only <ids>` and `--skip <ids>` select rules, as for `clean` (CV-CLEAN-20). Items that are left out are not measured.
- Folders are read in parallel (CV-SCAN-4, CV-SCAN-5). A full scan takes about 30 s on the test machine.
- `--json` prints `{"items":[...]}`. Empty lists print `[]` (fixed by CV-CLEAN-B3).
- Never follows junctions (CV-SCAN-1).

### 2.2 `clean`
| Flag | Effect |
|---|---|
| none | Dry run, `safe` rules only |
| `--yes` | Really delete |
| `--all` | Also `unsafe` rules and `detected` folders |
| `--only <ids>` | Only these rule ids, separated by commas. `detected` stands for all detected folders. An `unsafe` rule still needs `--all`. |
| `--skip <ids>` | Leave these ids out. Applied after `--only`. |
| `--recycle` | Send `detected` folders to the Recycle Bin (rules always delete). Needs `--all`. |
| `--reclaim` | With `--yes`: truncate a locked log-like file to 0 bytes. Other locked files stay. |
| `--on-reboot` | With `--yes`: queue a locked file for deletion at restart (admin only) |
| `--verbose`, `--json` | Paths per item; JSON report |

All flags are dry runs without `--yes`. An unknown, missing or empty id exits 2 and deletes nothing.

Built-in rules (35):

| Group | Rules |
|---|---|
| Windows | `temp-user`, `temp-windows` (admin), `windows-update` (admin), `inet-cache`, `thumbnails`, `wer-user`, `wer-system` (admin), `crash-dumps`, `crash-dumps-system` (admin), `memory-dump` (admin), `d3d-cache` |
| Dev tools | `npm-cache`, `pip-cache`, `nuget-http-cache`, `yarn-cache`, `go-build-cache` (safe); `pnpm-store`, `gradle-caches`, `go-mod-cache`, `nuget-packages`, `playwright-browsers` (**unsafe**: re-download cost) |
| Browsers | `chrome`, `chrome-shared`, `edge`, `edge-shared`, `firefox` |
| Electron apps | `code`, `cursor`, `windsurf`, `vscodium`, `discord`, `slack`, `zoom`, `claude-desktop` |
| Generic | `chromium-universal-cache` (signature + cache magic bytes + share-lock probe; only first level of AppData) |

Rule kinds: `dir` (contents of a folder), `glob` (matches with content), `walk` (files below, folders stay). Fields: `id`, `name`, `kind`, `paths`, `each`, `safe`, `admin`, `exes`, `min_age_hours`, `chromium`.

Protections while cleaning:
- **Deny list.** Whole trees: Program Files, `%USERPROFILE%\.ssh` and Windows with a short allow list. As a folder, not with each path inside it: drive roots, user profile, Documents, Desktop, Downloads, Pictures, Videos, Music, OneDrive, AppData with Local and Roaming, ProgramData, Public. A pattern that names every child of such a folder is refused (CV-CLEAN-23). A pattern for something inside it works. Moved user folders and other profiles are not covered.
- **Keep list** `%APPDATA%\CleanVibe\keep.txt`.
- **Running app skip** (rule `exes`).
- **Age filter** (`min_age_hours`, for example recent Temp files).
- **Locked files** are counted, not failed. Real freed size is reported.
- **Links** removed as links, never entered. The delete walk works from opened folders, so a folder that changes into a link during the run is not entered (CV-CLEAN-18).
- **`--on-reboot`** queues only files whose parent folders other accounts cannot change (CV-CLEAN-22, see `docs/rules.md`).

### 2.3 `rules`
- Lists id, kind, safe/unsafe, admin, source (`built-in`, `user`, `user, replaces built-in`).
- `--check <file>` validates a rules file: errors (exit 1) for unknown kind, a pattern that would empty a protected folder and similar, warnings for unknown fields (typos).
- A user rule with a built-in `id` replaces it. A broken user file gives a warning and is ignored.

## 3. Discovering apps

### 3.1 `apps`
- Sources: registry Uninstall keys, folders in `Program Files`, install-folder fallbacks (uninstaller, icon, MSI), Steam libraries (VDF manifests).
- Columns: size, name, source, `service` marker, folder.
- `--details`: adds `move:` status (`movable`, `blocked: <reason>`, `unknown`), services, shortcuts, App Paths.
- `--drives`: adds `Apps`, `Games`, `Programs`, `Portable` on other fixed drives and every path in `roots.txt` (guardrails refuse drive roots, Program Files, profile, Windows).
- `--snapshot <file>`: save the list as JSON so `orphans` can name uninstalled apps.
- `--recent [N] [--days D]`: installs of the last D days (registry `InstallDate`, else folder creation time).
- `--on-c [--json]`: non-OS apps on C: by size with a **move tier**: `SAFE`, `CAUTION` (self-updating Squirrel/Electron), `SYSTEM-BOUND` (driver, boot service, AppX, anti-cheat), `unknown`. Finds per-user installs without a registry entry (`%LOCALAPPDATA%\Programs`, Squirrel).
- `--on-c` also prints **Hidden giants**: dev folders of 100 MB or more (`.cargo`, `.rustup`, `.ollama`, `.gradle`, `.nuget\packages`, npm cache, pnpm store, VS Code extensions, JetBrains) with the safest relocation: env var first (`CARGO_HOME`), tool setting next, junction last. `.ssh`, `.aws`, `.kube` are shown as protected. Windows items are listed too: `hiberfil.sys`, `pagefile.sys`, `Windows.old`, `%WINDIR%\Installer` and `%LOCALAPPDATA%\wsl`, each with the safe command or setting, or the reason to leave it (CV-APPS-16). CleanVibe never runs these commands. `--json` gives `{"apps":[...],"giants":[...]}`.

### 3.2 `inspect <app>`
One view of an app across all its folders, grouped by role: Program, Shared data (`ProgramData`), Settings and saves, Disposable cache, Low-integrity data (`LocalLow`). Each folder is `Protected` or `Cleanable` (only data class `cache` is cleanable). An exact name wins over longer names. Several matches list and stop. No match exits 1.

### 3.3 `orphans`
- Scores each folder in Local, Roaming and `LocalLow\<Vendor>\<App>` with no owning app (see architecture, section 3.3). Levels `bad`, `weak`, `good`, `strong`; `--min` filters.
- Columns: score, level, evidence (`matched` / `unmatched`), class (`cache` / `config` / `userdata`), size, path, and each reason with points.
- Userdata detection: database over 50 MB, folders named `save`/`saves`/`profile`/`documents`, save or vault markers within 3 levels (`SaveGames`, `.sav`, `.kdbx`, `wallet.dat`), `LocalLow\<Vendor>\<App>` with more than logs, a file that is not a known settings, cache or log type, and a folder that cannot be read completely.
- A folder inside the folder of a vendor with an installed app loses 5 points, so it is not recycled (CV-ORPH-9).
- `--snapshot <file>`: use an app snapshot to recognise uninstalled apps (+4).
- `--home`: audit of `%USERPROFILE%` top folders: `owned`, `unmatched`, `protected` (`.ssh`, `.aws`, `.azure`, `.kube`, `.gnupg`, `.config`, `.git*`, `source`, `repos`). Report only. It takes no other flag than `--json`.
- `--clean [--yes] [--include-userdata] [--allow-offline-roots]`: recycle folders at level `good` or higher. Dry run without `--yes`. Class `userdata` is skipped unless `--include-userdata`. Aborts when a `roots.txt` root is on an offline volume unless `--allow-offline-roots`. Quota guard prevents permanent deletion.
- `--json`: report, `--home` and `--clean` (CV-ORPH-10). `--clean --json` stays a dry run without `--yes`.

### 3.4 `report`
One Markdown page on stdout (CV-APPS-17): Space on C:, Cleanable items, Apps on C:, Hidden giants, Orphans, Move health. At most 10 rows per part, then the number of rows left out and the command for all rows. It reads only, takes no argument and no lock, and can run for minutes. A part that cannot run shows its error and the exit code is 1. Problems that `doctor` finds are rows and keep exit code 0.

## 4. Moving

### 4.1 `move [--dry-run] [--update-registry] [--force] [--keep-backup] [--verify-hash] [--json] [--] <appdir> <newdir>`
Flags can go before, between or after the two paths. `--` ends the flags. A move acts at once. `--dry-run` runs the read-only checks, prints the planned steps and changes nothing (CV-MOVE-22).

| Capability | Detail |
|---|---|
| Same volume | Rename + junction. No copy. |
| Other volume | Space check (size + 5%, plus hard-link waste) → rename probe → `robocopy` → verify paths, sizes, mtimes, data streams → with `--verify-hash`: compare the SHA-256 of every file (CV-MOVE-24) → rename source to `.cleanvibe-old` → junction → registry record → delete backup |
| Refusals | Drive roots, `%WINDIR%`, WindowsApps, Program Files itself, target inside source (and reverse), non-drive-letter target, non-NTFS target (`NTFS required, got exFAT/FAT32/ReFS`), running processes or services, source containing a link, an existing `.cleanvibe-old` backup (other drive) |
| Blockers (named, `--force` overrides) | `.sys` files, AppX manifests, EasyAntiCheat/BattlEye/Vanguard, auto services pointing inside. A boot or system service pointing inside always refuses, also with `--force`. |
| Registry | Records `InstallLocation`; rewrites it only with `--update-registry` |
| Hard links | Counted and reported; never refuse |
| Backup | Removed at the end; `--keep-backup` keeps it (other-drive moves) |
| Progress and cancel | Progress line during copy; Ctrl+C cancels copy; ignored from the rename step |
| In-use help | When the probe fails, Restart Manager names `[PID] name (service)` holders (up to 512 `.exe/.dll/.ocx/.cpl`) |

### 4.2 `undo [<appdir>]`
- With a path: check that the junction points to the recorded target, remove junction (only), restore the folder (rename back, or verified copy back), restore registry values that still equal the target. Re-creates the junction if the rename or the copy back fails. No dry run.
- No argument: repair unfinished moves and corrals, then list the journal (`state  src -> dst`).
- States: `copying`, `copied`, `renamed`, `linked`, `done`, `undone`, `rolledback`. Only `done` can be undone. The list also shows `undoing` and `restored` (steps of an undo that did not finish, CV-MOVE-25) and `retired` (closed by `doctor --resolve`).
- `--json`: one object with a path, an array of records without a path (CV-MOVE-26).

### 4.3 Crash recovery
After a crash or power loss the next `move`, `undo`, or corral command repairs the record: `linked` with a junction is finished, earlier states roll back, a half probe is renamed back. An undo that stopped half way is repaired too, and recovery never deletes the only full copy. A killed process never leaves the lock stuck.

## 5. Corral

All corral commands take `--json` (CV-CORRAL-5).

### 5.1 `corral --scan`
Finds *loose items* (`.exe`, `.dll`, `.pak`, `.asar`, folders `bin`, `lib`, `resources`, `locales`, `plugins`, `_internal`) directly in an app root with 2 or more items. Groups by MSI component (+3), PE `ProductName` (+2), then creation-time burst within 5 minutes. Extra points for generic folders, loose `unins*.exe`, burst. Skips roots owned whole by one registry entry. Sibling folders with their own uninstall entry, `unins*.exe`, or `X\X.exe` are never clustered. Reads only.

### 5.2 `corral --cluster <Name> [--into <Name>] [--root <dir>] [--yes]`
Dry run prints the plan. With `--yes`: checks, lock, journal entry, rename each item into `<root>\<Name>\`, mark `done`. One failed rename rolls back all. Same-name collisions use a staging folder `.cleanvibe-corral-<id>`. MSI-managed apps are moved with a warning that MSI paths still point to the old place.

### 5.3 `corral --heal [<id>]`
Changes shortcuts (`.lnk` in Desktop and Start Menu) and the values `InstallLocation`, `UninstallString` and `DisplayIcon` from the old item paths to the new ones, for the latest or the given corral (CV-CORRAL-3). It acts at once and has no dry run. Each old value goes to the journal first. App Paths keys and services are only listed.

### 5.4 `corral --undo [<id>]`
Puts healed values back, then moves the items of the latest or the given corral back. Refuses (before moving) if an old path exists again or an item is missing. Never overwrites. No dry run.

## 6. Health

### 6.1 `doctor [--purge-old [--yes]] [--json]`
One line per `done` move or corral: `OK` or a finding (`TARGET_OFFLINE`, `DANGLING_JUNCTION`, `CLOBBERED_BY_UPDATER`, `JUNCTION_ELSEWHERE`, `SOURCE_MISSING`, `LEFTOVER_OLD`, `KEPT_BACKUP`, `UNFINISHED`, `CORRAL_ITEMS`). Exit 1 on a problem. `KEPT_BACKUP` is a note and keeps exit 0. A damaged journal stops it. `--purge-old` lists leftover backups, `--yes` removes them.

### 6.2 `doctor --resolve <appdir> --keep-c|--re-move [--force] [--yes] [--json]`
Repairs `CLOBBERED_BY_UPDATER` (CV-MOVE-23). `--keep-c` keeps the folder at `<appdir>` and removes the old target copy. `--re-move` moves the folder to the target again. It prints only the plan without `--yes`. It refuses when files in the target would be lost, unless `--force` is given.

## 7. Build, check and tooling abilities

| Script | Does |
|---|---|
| `scripts/build.ps1` | Build `cleanvibe.exe` with version from `git describe` |
| `scripts/release.ps1` | Zips for amd64 and arm64 and `SHA256SUMS.txt` in `dist\`. Publishes nothing. |
| `scripts/check.ps1` | vet, vet crashtest, gofmt, staticcheck, govulncheck, tests, race, 5x flaky run |
| `scripts/test.ps1 -Feature <f>` | One feature + regression gate + touch report |
| `scripts/coverage.ps1` | Coverage, including child processes |
| `scripts/mutation/` | Mutation spot-check of safety conditions |
| `scripts/par.ps1` | Parallel-agent coordinator: `plan`, `name`, `status`, `check`, `merge`, `clean`, `sessions`, `next`, `done`, `tick`, `resume`, `verify` |

## 8. What it cannot do (by design or not yet)

- Linux or macOS. Installer.
- Move hard links as links, or edit services to a new path.
- Hash the content of alternate data streams, or hash the copy back of an `undo`.
- Change App Paths keys, services, file associations and scheduled tasks after a `corral`.
- "Move everything" corral mode.
- Dry run of `undo`, `corral --heal` and `corral --undo`.
- Delete through the Recycle Bin for rules (rules always delete).
- Delete in parallel: the walk of a real `clean --yes` is serial. Only dry walks are parallel.
