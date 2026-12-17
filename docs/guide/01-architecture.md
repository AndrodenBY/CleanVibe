# Architecture

State on 2026-12-17, `main` at `7958790`. Sources: the code, `docs/*.md`, `tickets/*.md`, `git log`.
Where a statement comes from a ticket or a report and not from reading the code, the text says so.

## 1. What the system is

CleanVibe is one Windows command line program. It frees space on `C:`. It has three layers of work:

1. **Look** (read only): `scan`, `apps`, `inspect`, `orphans`, `rules`, `doctor`, `corral --scan`.
2. **Delete** (caches and dead folders): `clean --yes`, `orphans --clean --yes`.
3. **Relocate** (reversible): `move`, `undo`, `corral --yes`, `corral --undo`.

Around the program sits a second system: the **process system** (tickets, `scripts/par/*`, parallel agent sessions). It builds the program. It is not part of `cleanvibe.exe`.

| Fact | Value |
|---|---|
| Language | Go 1.27.5 (`go.mod`) |
| Platform | Windows only. Every file in `main` has `//go:build windows` or uses Windows APIs. No Linux or macOS build. |
| Dependencies | One: `golang.org/x/sys` v0.51.0. Plus the Windows tool `robocopy.exe`. |
| Package layout | **One package**, `package main`, in the repo root. No `internal/`, no `cmd/`. |
| Size | About 7,400 lines of production Go and 13,200 lines of test Go (counts from `wc -l`). |
| Binary | `cleanvibe.exe` (about 5.7 MB). Not tracked by git. |
| Commits | 209 on `main`. One commit per ticket: `[CV-AREA-n]: title`. |

## 2. Repository map

```text
main.go                 command dispatch + usage text (92 lines)
util.go version.go      dirSize, human, underOrEq; version string

clean*.go               scan + clean engine, deny list, rules, Recycle Bin, locked files, Chromium rule
rules.json              31 built-in rules, embedded in the binary

apps*.go                installed-app discovery, owner index, inspect, roots, Steam, stowaways, giants
orphans*.go             orphan scoring, orphans --clean, home audit

move*.go                move, undo, journal, lock, copy, junction, doctor, preflight blockers
corral_scan.go          corral --scan (read only)
corral_move.go          corral --yes / --undo (own journal)

*_test.go               unit, e2e, fuzz tests (single package, feature-prefixed names)
scripts/                build, release, check, test, coverage, mutation, par (parallel-work tooling)
docs/                   move.md, corral.md, rules.md, testing.md, audit-plan.md, parallel-work*
tickets/                one Markdown file per ticket (about 150)
reports/                research notes on BleachBit, FreeMove, Steam Mover, BCUninstaller
.github/workflows/ci.yml  CI on windows-latest
.tools/                 staticcheck.exe, govulncheck.exe (local)
```

### Production files by area

| Area | Files | Role |
|---|---|---|
| Dispatch | `main.go` | `switch os.Args[1]` to `scanCmd`, `cleanCmd`, `inspectCmd`, `apps`, `orphans`, `move`, `undo`, `corralCmd`, `doctor`, `rulesCmd`, `versionCmd`. Exit 2 for usage, exit 1 for an error. |
| Clean engine | `clean.go` (447 lines) | Plan (`clPlan`), scan items (`clScanItems`, `clDetectItems`), execute (`clExecute`), render, flags. |
| Deny list and delete | `clean_safe.go` | `clDenied`, `clDeniedReal`, `clNorm` (8.3 and `\\?\` normalisation), `clKept` (keep list), `clRemove` (junction-safe delete), `clOpts.flush` (batched Recycle Bin). |
| Rules | `clean_rules.go`, `clean_rulescmd.go`, `rules.json` | Parse, merge user rules, expand `%VAR%` and globs, `rules` command and `--check`. |
| Locked files | `clean_locked.go` | `--reclaim` (truncate), `--on-reboot` (queue delete; needs admin). |
| Recycle Bin | `clean_recycle.go`, `clean_recycle_quota.go` | Batched shell delete with undo, plus quota guard (fail closed). |
| Chromium | `clean_chromium.go` | Universal Chromium cache rule: signature, cache magic bytes, share-lock probe. |
| Owner | `clean_owner.go` | Adds `owner:` to scan items from the owner index. |
| Apps | `apps.go`, `apps_install.go`, `apps_folders.go`, `apps_roots.go`, `apps_steam.go`, `apps_path.go` | Sources: registry Uninstall keys, install-folder fallbacks, other drives, Steam VDF manifests, `%PATH%` executables. |
| Owner index | `apps_owner.go` | `ownerOf(path)`: maps an AppData folder to an installed app by normalised name. |
| App views | `apps_inspect.go`, `apps_related.go`, `apps_recent.go`, `apps_stowaways.go`, `apps_giants.go`, `apps_moveable.go`, `apps_snapshot.go` | `inspect`, shortcuts and services, `--recent`, `--on-c` tiers, hidden giants, move status, JSON snapshot. |
| Orphans | `orphans.go` (475), `orphans_clean.go`, `orphans_home.go` | Scoring, evidence and class, Recycle Bin action, `--home` audit. |
| Move | `move.go` (375), `move_path.go`, `move_space.go`, `move_proc.go`, `move_blockers.go`, `move_links.go`, `move_copy.go`, `move_junction.go`, `move_reg.go`, `move_rstrtmgr.go` | Preflight, copy and verify, junction, registry, Restart Manager. |
| Journal | `move_journal.go`, `move_recover.go`, `move_lock.go`, `move_doctor.go` | State file, atomic write, recovery, lock, doctor. |
| Corral | `corral_scan.go`, `corral_move.go` | Root-dump detection and move. |
| Test seams | `move_testhook.go`, `move_testhook_off.go` | Crash injection. Build tag `crashtest` turns it on. |

## 3. Command anatomy

Common pattern: **parse flags, gather facts, build a plan, (maybe) execute, render**.

### 3.1 `scan` and `clean`

```text
rules.json (embedded) + %APPDATA%\CleanVibe\rules.json   clLoadRules / clMerge (user id replaces built-in)
        v
clExpand: %VAR%, *, ?, `each` sub folders      units()
        v
clScanItems  +  clDetectItems (folders named Cache/Logs/Temp ... under LOCALAPPDATA and APPDATA)
        v
clPlan: skip admin rules (not elevated), skip rules whose exes run, mark safe/unsafe, owner
        v
dry run: print "would free"      |   --yes: clExecute
                                      v
        for every path: clDenied / clDeniedReal  ->  clKept (keep.txt)  ->  clRemove
        junction/symlink: remove the link only, never enter
        locked file: count; --reclaim truncates; --on-reboot queues
        age filter: min_age_hours keeps young files
```

`clean --yes` takes the single-instance lock (`lockIf`). A dry run does not.

### 3.2 `apps`, `inspect`, owner index

```text
registryApps (Uninstall keys, 32/64 bit, HKLM+HKCU)  + folderApps (Program Files, C:\Apps ...)
 + steamGames (libraryfolders.vdf, appmanifest) + offDriveApps/rootApps (other drives, roots.txt)
 + perUserApps/Squirrel (--on-c) + pathOwners (%PATH% executables)
        v
installedApps -> newOwnerIndex -> ownerOf(path)
        v
consumers: scan (owner:), orphans (is this folder owned?), inspect (all folders of one app), apps --details
```

The owner index is the **safety input of `orphans`**. If an app is missing from it, its AppData folder looks orphaned. This is why CV-APPS-8 and CV-APPS-9 (off-C: apps and roots) exist.

### 3.3 `orphans`

`findOrphans` collects folders in `%LOCALAPPDATA%` and `%APPDATA%` (and `LocalLow`) that `ownerOf` does not match. `scoreFolder` sums reasons:

| Points | Reason |
|---|---|
| -7 | still used by an installed app |
| -5 | similar to an installed app |
| +4 | matches an uninstalled app from a snapshot |
| +1 | no installed app matches |
| +2 | untouched 90 days |
| +2 | only cache, log or temp folders |
| -3 | contains exe or dll |
| -3 | may hold user data (database over 50 MB) |
| -1 | Roaming (settings live here) |
| -3 | generic name |

The sum maps to a level: `bad`, `weak`, `good`, `strong`. Each folder also gets **evidence** (`matched` / `unmatched`) and **class** (`cache` / `config` / `userdata`). `orphans --clean --yes` acts on `good` or higher, skips class `userdata` unless `--include-userdata`, and uses the Recycle Bin with a quota guard.

### 3.4 `move` (the safety core)

```text
move(src, dst)
  recoverMoves()                      repair crashed records first (lock held)
  acquireLock(cleanvibe.lock)         LockFileEx; second run exits 1
  preflight: pathRules (canonical paths) -> volume NTFS check -> moveBlockers -> checkNotRunning
  same volume?  yes: moveSame        rename + junction
                no : copyVerified    space check -> probeRename -> robocopy -> verifyCopy
  journal state machine: copying -> copied -> renamed -> linked -> done   (undone / rolledback = final)
  finishMove: record registry InstallLocation (rewrite only with --update-registry), delete .cleanvibe-old
```

Key design points:

- **Journal first.** A record is written before the first change. If the write fails, the move does not start.
- **Backup until the end.** The original folder is renamed to `<dir>.cleanvibe-old` and deleted only after the junction exists.
- **Atomic journal.** `WriteJSONAtomic`: unique temp file, `Sync`, `MoveFileEx(REPLACE_EXISTING|WRITE_THROUGH)`, retry 5 times for antivirus, `.bak` copy of a valid file. Damaged file plus valid `.bak` gives a warning and use of the `.bak`.
- **Crash recovery.** `recoverMoves` handles records of dead processes: `linked` with a junction is finished, earlier states are rolled back.
- **Ctrl+C.** Cancels the copy. Ignored from the rename step on.
- **Windows APIs used** (from file names and docs): registry (`move_reg.go`), Restart Manager (`move_rstrtmgr.go`), reparse points for junctions (`move_junction.go`, `move_recover.go`), `GetVolumeInformation`, `LockFileEx`, `MoveFileEx`, `SHFileOperationW` and `SHQueryRecycleBin` (Recycle Bin), service control for `ImagePath` checks (`move_proc.go`).

### 3.5 `corral`

`corral --scan` finds loose `.exe/.dll/.pak/.asar` files and generic folders directly in app roots such as `D:\Apps`. It groups them by MSI component, PE `ProductName`, and creation-time bursts (5 minutes). It protects sibling apps ("Gate 0") and roots that one registry entry owns.

`corral --cluster <Name> --yes` renames the items into `<root>\<Name>\`. It has its **own journal** `corrals.json` (states `moving`, `done`, `undone`, `rolledback`), shares the lock and the atomic writer with `move`, and is repaired by `move`/`undo` recovery. `corral --undo` moves items back and never overwrites.

### 3.6 `doctor`

Read only. Compares each `done` record in `moves.json` and `corrals.json` with the disk. Findings: `TARGET_OFFLINE`, `DANGLING_JUNCTION`, `CLOBBERED_BY_UPDATER`, `JUNCTION_ELSEWHERE`, `SOURCE_MISSING`, `LEFTOVER_OLD`, `UNFINISHED`, `CORRAL_ITEMS`. Exit 1 on any finding. `--purge-old --yes` (with lock) removes leftover backups of `done` moves.

## 4. Safety architecture (defence in depth)

| Layer | Mechanism | Where |
|---|---|---|
| 1. Default is a dry run | `clean`, `orphans --clean`, `corral` act only with `--yes` | `clean.go`, `orphans_clean.go`, `corral_move.go` |
| 2. Deny list | Drive roots, profile, Documents, Desktop, Downloads, Pictures, Videos, Music, OneDrive, AppData, ProgramData, Program Files, Windows (short allow list) | `clean_safe.go` `clDenied` |
| 3. Path canon | 8.3 names, `\\?\`, ancestor junctions resolved (`clDeniedReal`, `finalPathOf`) | `clean_safe.go`, `move_path.go` |
| 4. Never follow links | A link is removed as a link. `move` refuses a source with a link. | `clIsLink`, `findLink` |
| 5. Running apps | Rule `exes` skip; `move` checks processes, modules, services | `clProcesses`, `move_proc.go` |
| 6. Keep list | `%APPDATA%\CleanVibe\keep.txt` | `clKeepFile`, `clKept` |
| 7. Recoverable deletes | Recycle Bin for `detected` and orphans, with quota guard that fails closed | `clean_recycle*.go` |
| 8. Single instance | `cleanvibe.lock` shared by mutating commands | `move_lock.go` |
| 9. Journal and undo | Every move and corral is reversible | `move_journal.go`, `corral_move.go` |
| 10. Preflight blockers | `.sys`, AppX, anti-cheat, boot/auto services; `--force` overrides with warning | `move_blockers.go` |

## 5. Files and environment the program uses

| Item | Path | Written by |
|---|---|---|
| Move journal | `%LOCALAPPDATA%\cleanvibe\moves.json` (+ `.bak`) | move, undo |
| Corral journal | `%LOCALAPPDATA%\cleanvibe\corrals.json` (+ `.bak`) | corral |
| Lock | `cleanvibe.lock` in the journal folder | mutating commands |
| Keep list | `%APPDATA%\CleanVibe\keep.txt` | user |
| Extra rules | `%APPDATA%\CleanVibe\rules.json` | user |
| App roots | `%APPDATA%\CleanVibe\roots.txt` | user |
| Snapshot | any path from `apps --snapshot <file>` | apps |
| `CLEANVIBE_HOME` | If set, replaces the journal folder (tests use it) | environment |
| `CLEANVIBE_FORCE_COPY` | Test switch to force the copy path on one volume | tests |

## 6. Test architecture

| Layer | What | Files |
|---|---|---|
| Unit | Per feature, name `Test<Feature>_<Case>` (Move, Clean, Apps, Orphans, Corral, Scan, Rules, CLI, Shared) | `*_test.go` |
| Hooks | Global function variables (`mkJunction`, `sameVolume`, `freeBytes`, `driveType`, `verifyFn`, `journalPath`) swapped by `isolate()` | `move_test.go`, `move_testhook.go` |
| E2E | Builds the real binary, runs real moves on temp folders | `e2e_*_test.go` |
| Crash | Tag `crashtest` kills the process at each journal state; next run must recover | `e2e_crash_test.go`, `move_testhook.go` |
| Fuzz | Parsers and the deny list | `fuzz_*_test.go` |
| Mutation | `scripts/mutation` flips safety conditions; a test must fail | `qa_mutation_test.go`, `scripts/mutation/` |
| Guards | Journal not written by tests; naming prefix; docs match rules | `journal_guard_test.go`, `naming_test.go`, `docs_rules_test.go` |
| Gate | `scripts/check.ps1`: vet, vet crashtest, gofmt, staticcheck, govulncheck, tests, race, 5x flaky run | `scripts/check.ps1` |
| CI | `.github/workflows/ci.yml` on `windows-latest`: same steps without race and flaky | never ran on GitHub (see known problems) |

Times: full suite about 250 s, `-short` about 35 s (`docs/testing.md`).

## 7. The process system (builds the program)

```text
tickets/CV-AREA-n.md  (Key, Status, Depends on, Files, Wave, ACs in Given/When/Then)
        v
scripts/par.ps1 <cmd>   plan | name | status | check | merge | clean | sessions | next | done | tick | resume | verify
        v
.par/state.json  (ledger, ignored by git)
        v
git worktrees in .claude/worktrees/<session>   one writer per worktree
```

Seven rules (`docs/parallel-work.md`): one worktree per writer, at most 4 writers per wave, writers never commit (except via `par done -Approved`), check before the wave, the orchestrator keeps state in the ledger, stay inside `Files`, a failed gate goes back to the writer (2 rounds, then ASK).

## 8. Architectural strengths and limits

Strengths: one binary, one dependency, journaled and reversible moves, safety checks before every delete, heavy test depth (tests are almost twice the size of production code).

Limits:

- **Single `package main`.** Everything shares globals. Test seams are global variables. (Split planned: CV-GO-7/8/9.)
- **Heuristics.** Orphan scoring, `detected` folders, corral clustering and Chromium signature are heuristics.
- **Windows-only and not portable.** Pure logic cannot be tested on Linux today.
- **Single-threaded walks.** `filepath.WalkDir` in `dirSize`, `clDetectItems`, `orphans`.
- **No installer, no license file.**
