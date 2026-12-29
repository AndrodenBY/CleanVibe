# Architecture

State on 2026-12-28, `main` at `82c8eec`. Sources: the code, `docs/*.md`, `tickets/*.md`, `git log`.
Where a statement comes from a ticket or a report and not from reading the code, the text says so.

## 1. What the system is

CleanVibe is one Windows command line program. It frees space on `C:`. It has three layers of work:

1. **Look** (read only): `scan`, `apps`, `inspect`, `orphans`, `rules`, `doctor`, `corral --scan`, `report`, `move --dry-run`.
2. **Delete** (caches and dead folders): `clean --yes`, `orphans --clean --yes`.
3. **Relocate** (reversible): `move`, `undo`, `doctor --resolve --yes`, `corral --cluster --yes`, `corral --heal`, `corral --undo`.

Around the program sits a second system: the **process system** (tickets, `scripts/par/*`, parallel agent sessions). It builds the program. It is not part of `cleanvibe.exe`.

| Fact | Value |
|---|---|
| Language | Go 1.27.5 (`go.mod`) |
| Platform | Windows only. Every file in `main` has `//go:build windows` or uses Windows APIs. No Linux or macOS build. The packages `internal/orphan`, `rules`, `snapshot` and `vdf` also build and test on Linux. |
| Dependencies | One: `golang.org/x/sys` v0.51.0. Plus the Windows tool `robocopy.exe`. |
| Package layout | `package main` in the repo root, plus five packages under `internal/` (see section 2). No `cmd/`. |
| Size | About 10,280 lines of production Go and 20,800 lines of test Go (counts from `wc -l`, `internal/` included). |
| Binary | `cleanvibe.exe` (about 6.8 MB). Not tracked by git. |
| Commits | 289 on `main`. One commit per ticket: `[CV-AREA-n]: title`. |

## 2. Repository map

```text
main.go                 command dispatch + usage text
util.go version.go      dirSize, dirSizes (pool), fanOut (parallel dry walks), human; version string
disk_size.go            size on disk of sparse and compressed files
report.go               the report command

clean*.go               scan + clean engine, rules, Recycle Bin, locked files, Chromium rule
rules.json              35 built-in rules, embedded in the binary

apps*.go                installed-app discovery, owner index, inspect, roots, Steam, stowaways, giants
orphans*.go             orphan scoring, orphans --clean, home audit

move*.go                move, undo, recovery, lock, copy, junction, doctor, preflight blockers, JSON output
corral_scan.go          corral --scan (read only)
corral_move.go          corral --cluster --yes / --undo (own journal)
corral_heal.go          corral --heal (shortcuts and uninstall entries)

internal/safefs/        deny list, path form, journal reader and writer (Windows only)
internal/rules/         parse, merge and expand rules
internal/orphan/        orphan scores and owner match
internal/snapshot/      apps snapshot file
internal/vdf/           Steam VDF parser

*_test.go               unit, e2e, fuzz tests (feature-prefixed names); each internal package has its own tests
scripts/                build, release, check, test, coverage, mutation, par (parallel-work tooling)
docs/                   move.md, corral.md, rules.md, testing.md, audit-plan.md, parallel-work*
tickets/                one Markdown file per ticket (about 180)
reports/                research notes on BleachBit, FreeMove, Steam Mover, BCUninstaller
.github/workflows/ci.yml  CI on windows-latest, and internal/ on ubuntu-latest
.tools/                 staticcheck.exe, govulncheck.exe (local)
```

### Production files by area

| Area | Files | Role |
|---|---|---|
| Dispatch | `main.go` | `switch os.Args[1]` to `scanCmd`, `cleanCmd`, `inspectCmd`, `apps`, `orphans`, `move`, `undo`, `corralCmd`, `doctor`, `rulesCmd`, `reportCmd`, `versionCmd`. `move`, `undo` and `doctor` go to `move_json.go` when `--json` is given. Exit 2 for usage, exit 1 for an error. |
| Clean engine | `clean.go` (632 lines), `disk_size.go` | Plan (`clPlan`), scan items (`clScanItems`, `clDetectItems`), execute (`clExecute`), render, flags, `--only` and `--skip`. |
| Safety package | `internal/safefs`: `deny.go`, `path.go`, `journal.go`, `safefs.go` | `Denied` (deny list), `Norm` (8.3 and `\\?\` form), `Kept` (keep list), `FinalPath` (real path), `ParseJournal`, `LoadJournal`, `WriteJSONAtomic`. `Opts` holds the parts that tests replace. |
| Delete | `clean_safe.go` | One-line wrappers for `safefs` (`clDenied`, `clNorm`, `clKept`), `clDeniedReal`, `clEmptied` (refuses `Documents\*`), `eat` (serial delete walk on opened folders), `eatDry` (parallel dry walk), `clOpts.flush` (batched Recycle Bin). |
| Rules | `clean_rules.go`, `clean_rulescmd.go`, `rules.json` | Load the files, `rules` command and `--check`. Parse, merge and expand are in `internal/rules`. |
| Locked files | `clean_locked.go` | `--reclaim` (truncate), `--on-reboot` (queue delete; needs admin). |
| Recycle Bin | `clean_recycle.go`, `clean_recycle_quota.go` | Batched shell delete with undo, plus quota guard (fail closed). |
| Chromium | `clean_chromium.go` | Universal Chromium cache rule: signature, cache magic bytes, share-lock probe. |
| Owner | `clean_owner.go` | Adds `owner:` to scan items from the owner index. |
| Apps | `apps.go`, `apps_install.go`, `apps_folders.go`, `apps_roots.go`, `apps_steam.go`, `apps_path.go` | Sources: registry Uninstall keys, install-folder fallbacks, other drives, Steam VDF manifests, `%PATH%` executables. |
| Owner index | `apps_owner.go` | `ownerOf(path)`: maps an AppData folder to an installed app by normalised name. |
| App views | `apps_inspect.go`, `apps_related.go`, `apps_recent.go`, `apps_stowaways.go`, `apps_giants.go`, `apps_moveable.go`, `apps_snapshot.go` | `inspect`, shortcuts and services, `--recent`, `--on-c` tiers, hidden giants, move status, JSON snapshot. |
| Orphans | `orphans.go` (493), `orphans_clean.go`, `orphans_home.go`, `internal/orphan` | Search, evidence and class, Recycle Bin action, `--home` audit, JSON. The score and the owner match are in `internal/orphan`. |
| Report | `report.go` | Six read-only parts as Markdown tables. |
| Move | `move.go` (596), `move_json.go`, `move_path.go`, `move_space.go`, `move_proc.go`, `move_blockers.go`, `move_links.go`, `move_copy.go`, `move_junction.go`, `move_reg.go`, `move_rstrtmgr.go` | Preflight, dry run, copy and verify (sizes, times, data streams, optional SHA-256), junction, undo, registry, Restart Manager, JSON output. |
| Journal | `move_journal.go`, `move_recover.go`, `move_lock.go`, `move_doctor.go` | Record states, recovery of moves and undos, lock, doctor and `--resolve`. The reader and the atomic writer are in `internal/safefs`. |
| Corral | `corral_scan.go`, `corral_move.go`, `corral_heal.go` | Root-dump detection, move and undo, heal. |
| Test seams | `move_testhook.go`, `move_testhook_off.go` | Crash injection. Build tag `crashtest` turns it on. |

### The packages under `internal/`

CV-GO-7 and CV-GO-8 moved code out of `package main`. The behaviour did not change.

| Package | Content | Builds on Linux |
|---|---|---|
| `vdf` | Steam VDF parser | Yes |
| `snapshot` | Read and write the apps snapshot | Yes |
| `rules` | Rule type, `Parse`, `Merge`, `Expand` | Yes |
| `orphan` | Score, level, name match | Yes |
| `safefs` | Deny list, path form, journal | No, it uses Windows calls |

`internal/safefs` is the one place for three safety parts:

- **Deny list** (`deny.go`): the table is built once per run. `clean`, `orphans --clean` and the rules check use it. `move` still has its own path rules (`pathRules` in `move.go`).
- **Path form** (`path.go`): `Norm`, `FinalPath`, `CanonOrRaw`, `UnderOrEq`, `NearestExisting`.
- **Journal** (`journal.go`): the reader for `moves.json` with the `.bak` fallback, and the atomic writer for `moves.json` and `corrals.json`. The corral reader stays in `corral_move.go`.

`guard_test.go` fails when a new `os.Remove`, `os.RemoveAll` or `os.Rename` appears outside the package. It has an exact list of the existing calls. It does not see calls through `os.Root` or direct Windows calls.

The rest of the move logic is still in `package main`.

## 3. Command anatomy

Common pattern: **parse flags, gather facts, build a plan, (maybe) execute, render**.

### 3.1 `scan` and `clean`

```text
rules.json (embedded) + %APPDATA%\CleanVibe\rules.json   clLoadRules / clMerge (user id replaces built-in)
        v
rules.Expand: %VAR%, *, ?, `each` sub folders      units()
        v
clScanItems  +  clDetectItems (folders named Cache/Logs/Temp ... under LOCALAPPDATA and APPDATA)
        v
clPlan: --only / --skip, skip admin rules (not elevated), skip rules whose exes run, mark safe/unsafe, owner
        v
dry run: eatDry in parallel      |   --yes: clExecute, serial
                                      v
        for every path: clDenied / clDeniedReal  ->  clKept (keep.txt)  ->  delete below the opened parent
        junction/symlink: remove the link only, never enter
        locked file: count; --reclaim truncates; --on-reboot queues
        age filter: min_age_hours keeps young files
```

`clean --yes` takes the single-instance lock (`lockIf`). A dry run does not.

**Parallel and serial walks.** The dry walks of `scan` and `clean` read subfolders in parallel (`fanOut`, at most 16 extra goroutines for all walks together, CV-SCAN-5). The results are added in the order of the listing, so the output is the same as in a serial walk. `dirSizes` measures many folders in a pool of 8 for `apps`, `inspect`, `orphans --home` and `report`. The delete walk of `clean --yes` is serial.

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
| -5 | inside the folder of a vendor with an installed app (not when a snapshot matches the folder) |
| -3 | contains exe or dll |
| -3 | may hold user data (database over 50 MB) |
| -1 | Roaming (settings live here) |
| -3 | generic name |

The sum maps to a level: `bad`, `weak`, `good`, `strong`. Each folder also gets **evidence** (`matched` / `unmatched`) and **class** (`cache` / `config` / `userdata`). `orphans --clean --yes` acts on `good` or higher, skips class `userdata` unless `--include-userdata`, and uses the Recycle Bin with a quota guard.

### 3.4 `move` (the safety core)

```text
move(src, dst)
  acquireLock(cleanvibe.lock)         LockFileEx; second run exits 1
  recoverMoves()                      repair crashed records first (lock held)
  preflight: pathRules (canonical paths) -> volume NTFS check -> moveBlockers -> checkNotRunning
  same volume?  yes: moveSame        rename + junction
                no : copyVerified    leftover backup check -> space check -> probeRename -> robocopy -> verifyCopy -> (--verify-hash) SHA-256
  journal state machine: copying -> copied -> renamed -> linked -> done   (undone / rolledback = final)
  finishMove: record registry InstallLocation (rewrite only with --update-registry), delete .cleanvibe-old
```

`move --dry-run` runs the preflight and prints the plan. It takes no lock, repairs nothing and writes no record.

```text
undo(src)
  recoverMoves -> newest record must be done -> junction must lead to the recorded target -> not running -> space
  journal: undo = undoing             the target is the real copy
  remove the junction -> same volume: rename back
                         else: verified copy back -> journal: undo = restored (src is the real copy) -> remove the target
  restore the registry values -> undone
```

Key design points:

- **Journal first.** A record is written before the first change. If the write fails, the move does not start.
- **Backup until the end.** The original folder is renamed to `<dir>.cleanvibe-old` and deleted only after the junction exists.
- **Atomic journal.** `safefs.WriteJSONAtomic`: unique temp file, `Sync`, `MoveFileEx(REPLACE_EXISTING|WRITE_THROUGH)`, retry 5 times for antivirus, `.bak` copy of a valid file. Damaged file plus valid `.bak` gives a warning and use of the `.bak`.
- **Crash recovery.** `recoverMoves` handles records of dead processes: `linked` with a junction is finished, earlier states are rolled back. The field `undo` tells recovery which copy is the real one after a crash during an undo.
- **Ctrl+C.** Cancels the copy. Ignored from the rename step on.
- **Windows APIs used** (from file names and docs): registry (`move_reg.go`), Restart Manager (`move_rstrtmgr.go`), reparse points for junctions (`move_junction.go`, `move_recover.go`), `GetVolumeInformation`, `LockFileEx`, `MoveFileEx`, `SHFileOperationW` and `SHQueryRecycleBin` (Recycle Bin), service control for `ImagePath` checks (`move_proc.go`).

### 3.5 `corral`

`corral --scan` finds loose `.exe/.dll/.pak/.asar` files and generic folders directly in app roots such as `D:\Apps`. It groups them by MSI component, PE `ProductName`, and creation-time bursts (5 minutes). It protects sibling apps ("Gate 0") and roots that one registry entry owns.

`corral --cluster <Name> --yes` renames the items into `<root>\<Name>\`. It has its **own journal** `corrals.json` (states `moving`, `done`, `undone`, `rolledback`), shares the lock and the atomic writer with `move`, and is repaired by `move`/`undo` recovery. `corral --undo` moves items back and never overwrites.

`corral --heal` changes shortcuts and uninstall entries to the new paths. It reads the items from the journal, never from a new scan, and writes the old values to the `heal` list of the record first. `corral --undo` puts them back.

### 3.6 `doctor`

Read only without `--yes`. Compares each `done` record in `moves.json` and `corrals.json` with the disk. Findings: `TARGET_OFFLINE`, `DANGLING_JUNCTION`, `CLOBBERED_BY_UPDATER`, `JUNCTION_ELSEWHERE`, `SOURCE_MISSING`, `LEFTOVER_OLD`, `KEPT_BACKUP` (a note), `UNFINISHED`, `CORRAL_ITEMS`. Exit 1 on a problem. `--purge-old --yes` (with lock) removes leftover backups of `done` moves. `--resolve --keep-c|--re-move --yes` (with lock) repairs `CLOBBERED_BY_UPDATER`.

### 3.7 `report`

`report` runs six read-only parts and prints Markdown: free space, `scan`, `apps --on-c`, hidden giants, `orphans`, `doctor`. A part that fails prints its error, and the other parts still run. The exit code is 1 only when a part cannot run or the output cannot be written. Problems that `doctor` finds do not change it.

## 4. Safety architecture (defence in depth)

| Layer | Mechanism | Where |
|---|---|---|
| 1. Default is a dry run | `clean`, `orphans --clean`, `corral --cluster`, `doctor --purge-old` and `--resolve` act only with `--yes`. `move`, `undo`, `corral --heal` and `corral --undo` act at once; `move` has `--dry-run` | `clean.go`, `orphans_clean.go`, `corral_move.go`, `move_doctor.go` |
| 2. Deny list | Whole trees: Program Files, `.ssh`, Windows (short allow list). Folder and parents only: drive roots, profile, Documents, Desktop, Downloads, Pictures, Videos, Music, OneDrive, AppData, ProgramData, Public. `clEmptied` also refuses a pattern that names every child of such a folder | `internal/safefs/deny.go`, `clean_safe.go` |
| 3. Path canon | 8.3 names, `\\?\`, ancestor junctions resolved (`Norm`, `FinalPath`, `clDeniedReal`) | `internal/safefs/path.go`, `clean_safe.go` |
| 4. Never follow links | A link is removed as a link. The delete walk opens each folder and deletes below the opened folder, so a swapped folder is not entered. `move` refuses a source with a link. | `clean_safe.go`, `move_links.go` |
| 5. Running apps | Rule `exes` skip; `move` checks processes, modules, services | `clProcesses`, `move_proc.go` |
| 6. Keep list | `%APPDATA%\CleanVibe\keep.txt` | `internal/safefs` `Kept` |
| 7. Recoverable deletes | Recycle Bin for `detected` and orphans, with quota guard that fails closed | `clean_recycle*.go` |
| 8. Single instance | `cleanvibe.lock` shared by mutating commands | `move_lock.go` |
| 9. Journal and undo | Every move and corral is reversible | `move_journal.go`, `corral_move.go`, `internal/safefs/journal.go` |
| 10. Preflight blockers | `.sys`, AppX, anti-cheat, boot/auto services; `--force` overrides with a warning, but never for a boot or system service | `move_blockers.go` |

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
| `CLEANVIBE_HOME` | If set, replaces the journal folder, and `roots.txt` is read from it (tests use it) | environment |
| `CLEANVIBE_FORCE_COPY` | Test switch to force the copy path on one volume | tests |

## 6. Test architecture

| Layer | What | Files |
|---|---|---|
| Unit | Per feature, name `Test<Feature>_<Case>` (Move, Clean, Apps, Orphans, Corral, Scan, Rules, CLI, Shared) | `*_test.go` |
| Hooks | Global function variables (for example `mkJunction`, `sameVolume`, `driveType`, `verifyFn`) and the fields of `safefs.Opts` (`JournalPath`, `FreeBytes`, `FinalPath`, `MoveFileEx`), swapped by `isolate()` | `move_test.go`, `move_testhook.go` |
| E2E | Builds the real binary, runs real moves on temp folders | `e2e_*_test.go` |
| Crash | Tag `crashtest` kills the process at each journal state; next run must recover | `e2e_crash_test.go`, `move_testhook.go` |
| Fuzz | Parsers and the deny list | `fuzz_*_test.go` |
| Mutation | `scripts/mutation` flips safety conditions; a test must fail | `qa_mutation_test.go`, `scripts/mutation/` |
| Guards | Journal not written by tests; naming prefix; docs match rules; no new direct delete or rename outside `safefs` | `journal_guard_test.go`, `naming_test.go`, `docs_rules_test.go`, `internal/safefs/guard_test.go` |
| Gate | `scripts/check.ps1`: vet, vet crashtest, gofmt, staticcheck, govulncheck, tests, race, 5x flaky run | `scripts/check.ps1` |
| CI | `.github/workflows/ci.yml` on `windows-latest`: gofmt, vet, staticcheck, govulncheck, tests, two-volume tests. On `ubuntu-latest`: vet and tests of `internal/` | runs on each push to `main`; the Windows test step fails (see known problems, C1) |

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

Strengths: one binary, one dependency, journaled and reversible moves, safety checks before every delete, heavy test depth (tests are twice the size of production code).

Limits:

- **Large `package main`.** The move, corral and app code shares globals. Test seams are global variables and `safefs.Opts`. CV-GO-7 and CV-GO-8 moved the pure logic and the safety parts to `internal/`. A split of the move logic (CV-GO-9) is optional and not started.
- **Heuristics.** Orphan scoring, `detected` folders, corral clustering and Chromium signature are heuristics.
- **Windows only.** The pure packages under `internal/` are tested on Linux. All other code needs Windows.
- **Some walks are serial.** The delete walk, `dirSize` for one folder (used by `move`) and the fact walk of `orphans` use one goroutine.
- **No installer.**
