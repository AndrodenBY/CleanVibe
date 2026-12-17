# Abilities

What CleanVibe can do today, command by command. State: `main` at `7958790`, 2026-12-17.
Rule of thumb: every command is **read only** unless the row says otherwise and you add `--yes` (or run `move` / `undo`).

## 1. Command summary

| Command | Purpose | Changes data? | Lock | Needs admin? |
|---|---|---|---|---|
| `scan [--json]` | Size of every cleanable folder (rules + detected) | No | No | No |
| `clean [flags]` | Delete caches, temp, logs | Only with `--yes` | With `--yes` | Only for `admin` rules and `--on-reboot` |
| `apps [flags]` | List installed apps on C: | No | No | No |
| `inspect <app>` | All folders of one app by role | No | No | No |
| `orphans [flags]` | Report AppData folders with no app | No (`--clean --yes` recycles) | With `--clean --yes` | No |
| `rules [--json] / --check <f>` | List and validate rules | No | No | No |
| `move <src> <dst>` | Move an app folder, leave a junction | Yes | Yes | Registry update for machine-wide apps |
| `undo [<appdir>]` | Undo a move, or repair crashed ones | Yes | Yes | As for move |
| `corral --scan` | List loose files in app roots | No | No | No |
| `corral --cluster … [--yes]` | Move loose items into `<root>\<App>\` | Only with `--yes` | Yes | No |
| `corral --undo [<id>]` | Move items back | Yes | Yes | No |
| `doctor [--purge-old [--yes]]` | Check moves and corrals against the disk | Only `--purge-old --yes` | Only with `--yes` | No |
| `version`, `--version` | Print the version | No | No | No |

No argument prints the usage text and exits 2. An error prints `error: …` and exits 1.

## 2. Cleaning

### 2.1 `scan`
- Lists all 31 built-in rules and user rules with size, file count and a note: `[N locked, N recent kept, N links]`.
- Adds **detected** folders: names such as `Cache`, `Logs`, `Temp` under `%LOCALAPPDATA%` and `%APPDATA%` (a name match, not a rule).
- Shows `owner:` (the installed app that owns the folder) or `-`.
- `--json` prints `{"items":[...]}`. Empty lists print `[]` (fixed by CV-CLEAN-B3).
- Never follows junctions (CV-SCAN-1).

### 2.2 `clean`
| Flag | Effect |
|---|---|
| none | Dry run, `safe` rules only |
| `--yes` | Really delete |
| `--all` | Also `unsafe` rules and `detected` folders |
| `--recycle` | Send `detected` folders to the Recycle Bin (rules always delete) |
| `--reclaim` | With `--yes`: truncate a locked file to 0 bytes |
| `--on-reboot` | With `--yes`: queue a locked file for deletion at restart (admin only) |
| `--verbose`, `--json` | Paths per item; JSON report |

Built-in rules (31):

| Group | Rules |
|---|---|
| Windows | `temp-user`, `temp-windows` (admin), `windows-update` (admin), `inet-cache`, `thumbnails`, `wer-user`, `wer-system` (admin), `crash-dumps`, `crash-dumps-system` (admin), `memory-dump` (admin), `d3d-cache` |
| Dev tools | `npm-cache`, `pip-cache`, `nuget-http-cache`, `yarn-cache` (safe); `pnpm-store`, `gradle-caches` (**unsafe**: re-download cost) |
| Browsers | `chrome`, `chrome-shared`, `edge`, `edge-shared`, `firefox` |
| Electron apps | `code`, `cursor`, `windsurf`, `vscodium`, `discord`, `slack`, `zoom`, `claude-desktop` |
| Generic | `chromium-universal-cache` (signature + cache magic bytes + share-lock probe; only first level of AppData) |

Rule kinds: `dir` (contents of a folder), `glob` (matches with content), `walk` (files below, folders stay). Fields: `id`, `name`, `kind`, `paths`, `each`, `safe`, `admin`, `exes`, `min_age_hours`, `chromium`.

Protections while cleaning:
- **Deny list** (drive roots, user profile, Documents, Desktop, Downloads, Pictures, Videos, Music, OneDrive, AppData, ProgramData, Program Files, Windows with a short allow list).
- **Keep list** `%APPDATA%\CleanVibe\keep.txt`.
- **Running app skip** (rule `exes`).
- **Age filter** (`min_age_hours`, for example recent Temp files).
- **Locked files** are counted, not failed. Real freed size is reported.
- **Links** removed as links, never entered.

### 2.3 `rules`
- Lists id, kind, safe/unsafe, admin, source (`built-in`, `user`, `user, replaces built-in`).
- `--check <file>` validates a rules file: errors (exit 1) for unknown kind and similar, warnings for unknown fields (typos).
- A user rule with a built-in `id` replaces it. A broken user file gives a warning and is ignored.

## 3. Discovering apps

### 3.1 `apps`
- Sources: registry Uninstall keys, folders in `Program Files`, install-folder fallbacks (uninstaller, icon, MSI), Steam libraries (VDF manifests).
- Columns: size, name, source, `service` marker, folder.
- `--details`: adds `move:` status (`movable`, `blocked: <reason>`, `unknown`), services, shortcuts, App Paths.
- `--drives`: adds `Apps`, `Games`, `Programs`, `Portable` on other fixed drives and every path in `roots.txt` (guardrails refuse drive roots, Program Files, profile, Windows).
- `--snapshot <file>`: save the list as JSON so `orphans` can name uninstalled apps.
- `--recent [N] [--days D]`: installs of the last D days (registry `InstallDate`, else folder creation time).
- `--on-c`: non-OS apps on C: by size with a **move tier**: `SAFE`, `CAUTION` (self-updating Squirrel/Electron), `SYSTEM-BOUND` (driver, boot service, AppX, anti-cheat), `unknown`. Finds per-user installs without a registry entry (`%LOCALAPPDATA%\Programs`, Squirrel).
- `--on-c` also prints **Hidden giants**: dev folders of 100 MB or more (`.cargo`, `.rustup`, `.ollama`, `.gradle`, `.nuget\packages`, npm cache, pnpm store, VS Code extensions, JetBrains) with the safest relocation: env var first (`CARGO_HOME`), tool setting next, junction last. `.ssh`, `.aws`, `.kube` are shown as protected. `--json` gives `{"apps":[...],"giants":[...]}`.

### 3.2 `inspect <app>`
One view of an app across all its folders, grouped by role: Program, Shared data (`ProgramData`), Settings and saves, Disposable cache, Low-integrity data (`LocalLow`). Each folder is `Protected` or `Cleanable` (only data class `cache` is cleanable). An exact name wins over longer names. Several matches list and stop. No match exits 1.

### 3.3 `orphans`
- Scores each AppData folder with no owning app (see architecture, section 3.3). Levels `bad`, `weak`, `good`, `strong`; `--min` filters.
- Columns: score, level, evidence (`matched` / `unmatched`), class (`cache` / `config` / `userdata`), size, path, and each reason with points.
- Userdata detection: database over 50 MB, folders named `save`/`saves`/`profile`/`documents`, save or vault markers within 3 levels (`SaveGames`, `.sav`, `.kdbx`, `wallet.dat`), `LocalLow\<Vendor>\<App>` with more than logs.
- `--snapshot <file>`: use an app snapshot to recognise uninstalled apps (+4).
- `--home`: audit of `%USERPROFILE%` top folders: `owned`, `unmatched`, `protected` (`.ssh`, `.aws`, `.azure`, `.kube`, `.gnupg`, `.config`, `.git*`, `source`, `repos`). Report only.
- `--clean [--yes] [--include-userdata] [--allow-offline-roots]`: recycle folders at level `good` or higher. Dry run without `--yes`. Class `userdata` is skipped unless `--include-userdata`. Aborts when a `roots.txt` root is on an offline volume unless `--allow-offline-roots`. Quota guard prevents permanent deletion.

## 4. Moving

### 4.1 `move [--update-registry] [--force] [--keep-backup] <appdir> <newdir>`
Flags go **before** the two paths.

| Capability | Detail |
|---|---|
| Same volume | Rename + junction. No copy. |
| Other volume | Space check (size + 5%, plus hard-link waste) → rename probe → `robocopy` → verify paths, sizes, mtimes → rename source to `.cleanvibe-old` → junction → registry record → delete backup |
| Refusals | Drive roots, `%WINDIR%`, WindowsApps, Program Files itself, target inside source (and reverse), non-drive-letter target, non-NTFS target (`NTFS required, got exFAT/FAT32/ReFS`), running processes or services, source containing a link |
| Blockers (named, `--force` overrides) | `.sys` files, AppX manifests, EasyAntiCheat/BattlEye/Vanguard, boot/system/auto services pointing inside |
| Registry | Records `InstallLocation`; rewrites it only with `--update-registry` |
| Hard links | Counted and reported; never refuse |
| Backup | Removed at the end; `--keep-backup` keeps it (other-drive moves) |
| Progress and cancel | Progress line during copy; Ctrl+C cancels copy; ignored from the rename step |
| In-use help | When the probe fails, Restart Manager names `[PID] name (service)` holders (up to 512 `.exe/.dll/.ocx/.cpl`) |

### 4.2 `undo [<appdir>]`
- With a path: remove junction (only), restore the folder (rename back, or verified copy back), restore registry values that still equal the target. Re-creates the junction if a later step fails.
- No argument: repair unfinished moves and corrals, then list the journal (`state  src -> dst`).
- States: `copying`, `copied`, `renamed`, `linked`, `done`, `undone`, `rolledback`. Only `done` can be undone.

### 4.3 Crash recovery
After a crash or power loss the next `move`, `undo`, or corral command repairs the record: `linked` with a junction is finished, earlier states roll back, a half probe is renamed back. A killed process never leaves the lock stuck.

## 5. Corral

### 5.1 `corral --scan`
Finds *loose items* (`.exe`, `.dll`, `.pak`, `.asar`, folders `bin`, `lib`, `resources`, `locales`, `plugins`, `_internal`) directly in an app root with 2 or more items. Groups by MSI component (+3), PE `ProductName` (+2), then creation-time burst within 5 minutes. Extra points for generic folders, loose `unins*.exe`, burst. Skips roots owned whole by one registry entry. Sibling folders with their own uninstall entry, `unins*.exe`, or `X\X.exe` are never clustered. Reads only.

### 5.2 `corral --cluster <Name> [--into <Name>] [--root <dir>] [--yes]`
Dry run prints the plan. With `--yes`: checks, lock, journal entry, rename each item into `<root>\<Name>\`, mark `done`. One failed rename rolls back all. Same-name collisions use a staging folder `.cleanvibe-corral-<id>`. MSI-managed apps are moved with a warning that MSI paths still point to the old place.

### 5.3 `corral --undo [<id>]`
Moves items of the latest or the given corral back. Refuses (before moving) if an old path exists again or an item is missing. Never overwrites.

## 6. Health

### 6.1 `doctor [--purge-old [--yes]]`
One line per `done` move or corral: `OK` or a finding (`TARGET_OFFLINE`, `DANGLING_JUNCTION`, `CLOBBERED_BY_UPDATER`, `JUNCTION_ELSEWHERE`, `SOURCE_MISSING`, `LEFTOVER_OLD`, `UNFINISHED`, `CORRAL_ITEMS`). Exit 1 on any finding. A damaged journal stops it.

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

- Linux or macOS. Installer. License file.
- Move hard links as links, alternate data streams, services edited to a new path.
- Heal shortcuts and registry after `corral` (`--heal`, CV-CORRAL-3, not started).
- "Move everything" corral mode; `--heal` is not built.
- Delete through the Recycle Bin for rules (rules always delete).
- Verify a copy with hashes (it checks names, sizes, mtimes).
- Walk folders in parallel.
