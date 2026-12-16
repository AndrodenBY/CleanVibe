# Audit plan: external review of CleanVibe

Status: plan only. No production code changed. Draft tickets are in `tickets/` (uncommitted, Status `To Do`).
Method: each claim was checked against the code at `main` (commit 29385b7). Line numbers refer to that commit.
Nothing was run against real folders. Items marked "verify" need an experiment before the fix.

Verdicts: **CONFIRMED**, **PARTLY** (true in part), **HANDLED** (code already does it), **WRONG**.

## 1. Verdict table

### Windows internals

| # | Claim | Verdict | Evidence |
|---|---|---|---|
| W1 | Rewriting `InstallLocation` after the junction creates a split state (C: in MSI, `UninstallString`, `.lnk`; D: in `InstallLocation`) | **CONFIRMED** (design risk) | `move.go:168-177` writes `InstallLocation` for every matching entry. `move_reg.go:55-62`. `docs/move.md:85` admits other keys keep C:. Nothing else is changed. The "uninstaller deletes D: and leaves a dangling junction" case is plausible, not proven. |
| W2 | Same-drive move only renames and creates no junction | **WRONG** | `moveSame` creates the junction: `move.go:153` (`mkJunction(rec.Src, rec.Dst)`). `docs/move.md:19-28` says so. The quoted sentence "only renames the folder" is not in this repo. |
| W3 | No post-move drift detection (updater replaces the junction with a real folder) | **CONFIRMED** | No `doctor` or check command exists (`main.go:24-60`). `docs/move.md:87` only warns the user. |
| W4a | Hard links make size verification mismatch | **WRONG** (size) / **CONFIRMED** (space) | Per-file size is equal for a hard link and its copy, so `verifyCopy` passes (`move_copy.go:156-169`). Robocopy writes a full copy per link, so space is wasted and the link is lost. `docs/move.md:81`: "CleanVibe does not detect this." `dirSize` counts every link (`util.go:12-22`), so the space check is safe, only pessimistic. |
| W4b | Non-admin copy falls back to `/COPY:DAT` and inherits permissive ACLs | **WRONG** | There is no fallback. Non-admin uses `/COPY:DATS` (`move_copy.go:33-39`), so the DACL is copied. If a copy fails, robocopy exits 8+ and the move aborts. Owner and audit info are lost without admin (documented, `docs/move.md:83`). Residual risk: the parent folder ACL on the target drive (see MOVE-13). |
| W4c | Validate robocopy exit bits strictly | **PARTLY** | `robocopyOK` accepts 0-7 (`move_copy.go:27`). Bit 4 (mismatches) is accepted. Verify still compares names and sizes, so a mismatch is probably caught, but not by the exit code. |
| W4d | Verify file and directory counts, not only size | **HANDLED** | `listTree`/`diffTrees` compare every relative path and size, in both directions (`move_copy.go:111-153`). That covers counts. Modification times and content are not compared. |
| W5 | `--on-reboot` needs admin and path checks | **PARTLY** | Admin is already required: `f.onReboot && env.Elevated` (`clean.go:221`), message at `clean_locked.go:29-38`. The OS also refuses the HKLM write without admin. The junction-swap race on a user-writable ancestor is plausible but narrow: the attacker must be the same user and the file name must match a locked file. Low risk. |
| W6 | `underOrEq` can be bypassed (8.3, `\\?\`, mount points, case) | **PARTLY** | `underOrEq` is lexical only: lower case plus `Clean` (`util.go:37-40`). Case is fine. For **clean**, `clDenied` uses `clNorm`, which removes `\\?\` and expands 8.3 (`clean_safe.go:209,244-251`). Gaps: (a) env roots inside `clDenied` are not normalised (`clean_safe.go:213-226`); (b) no ancestor reparse resolution anywhere. For **move**, `pathRules` uses raw `underOrEq` and raw `strings.EqualFold` on env values (`move.go:41-66`), so `C:\PROGRA~1`, `C:\WINDOW~1\...` and `\\?\C:\...` pass the system-path rules (verify with a test). Volume mount-point folders as target pass the drive-letter check (`move.go:62`). |
| W7a | Journal write is truncate-and-write, so a 0-byte journal can appear | **PARTLY / mostly HANDLED** | `save()` already writes `.tmp`, `Sync`, `Close`, `os.Rename` (`move_journal.go:79-113`). Go's `os.Rename` on Windows uses `MoveFileEx` with REPLACE_EXISTING. Real gaps: no WRITE_THROUGH and no directory flush; one fixed `.tmp` name (two processes collide); no `.bak`; a damaged journal blocks every move and recovery (`loadJournal` error, `move.go:87`). |
| W7b | No single-instance lock | **CONFIRMED** | No `LockFileEx`, mutex or lock file anywhere (`rg` over production code). Only a PID check skips records of live processes (`move_journal.go:190`). `save()` is load-modify-write with no lock (`move_journal.go:80-113`), so two processes can lose each other's record. PID reuse can also hide a crashed record. |

### Architecture and tests

| # | Claim | Verdict | Evidence |
|---|---|---|---|
| A1 | Split `package main` into `cmd/`, `internal/safefs`, `winapi`, `rules`, `inventory`, `mover` | **PARTLY** | Direction is sound and overlaps `tickets/CV-GO-5.md` (spike, done): pure packages first (`vdf`, `snapshot`, `rules`, `orphan`), deny list and journal last. The `winapi.Backend` interface and a "pure mover state machine" go further than CV-GO-5 and cost most. Large diff on the safety core. See GO-7..GO-9. |
| A2 | Remove global hooks, inject a per-test registry, use `t.Parallel`; suite time down 60-75% | **PARTLY** | Hooks exist: `move.go:28-38`, `isolate()` swaps 9 globals (`move_test.go:26-46`). No test calls `t.Parallel` (`rg` finds none). The registry key is already unique per test (`UnixNano`, `move_test.go:30`), not `t.Name()`. The 60-75% figure is **unmeasured**. Time probably sits in E2E tests that build the binary and run robocopy. Measure first (GO-6). |
| A3 | Test real two-volume admin moves in CI with a mounted VHDX | **CONFIRMED** (gap) | CI runs only `go test` (`.github/workflows/ci.yml`, `scripts/check.ps1`). "Cross-drive" is faked: `sameVolume` hook and `CLEANVIBE_FORCE_COPY` (`move_testhook.go:21-25`). Both volumes are really the same drive. Verify first: windows-latest usually has a second drive (D:), which may be enough without a VHDX. |

### Features

| # | Claim | Verdict | Evidence |
|---|---|---|---|
| F1 | Preflight blockers: `.sys`, boot-start services, AppX, anti-cheat | **CONFIRMED** (partly covered) | Only running processes/modules and **running** services under the folder block a move (`move_proc.go:17-33,84-110`). Stopped boot-start services and drivers are not checked. `WindowsApps` is refused by path (`move.go:45`), but an AppX manifest elsewhere is not. No anti-cheat list. |
| F2 | Restart Manager in preflight | **PARTLY** | Not used. Exe, module and service checks already exist. RM adds open file handles. A cheaper option: test-rename the source before the copy, which finds an in-use folder before GBs are copied (today it fails only at `move.go:123`, after the copy). |
| F3 | `cleanvibe doctor` | **CONFIRMED** (absent) | See W3. |
| F4 | Delete `.cleanvibe-old` by default after a verified move; `--keep-backup` | **HANDLED** (default) / **CONFIRMED** (flag absent) | `finishMove` removes the backup right after the junction exists (`move.go:178-182`, `docs/move.md:39`). Failure only prints a warning. No keep option. Note: `clean --reclaim` already means "truncate locked files" (`clean_locked.go:40-56`), so the proposed name clashes. |
| F5 | Orphan Evidence and Data Class tiers; refuse userdata without a flag | **PARTLY** | Scoring already gives reasons with points: uninstalled snapshot match +4, database over 50 MB -3, Roaming -1 (`orphans.go:86-135`). `orphans --clean` only touches level `good` or better and uses the Recycle Bin (`orphans_clean.go:66-85`). No separate data-class column and no `--include-userdata`. |
| F6 | Recycle Bin: batch with `IFileOperation`; warn on bin quota | **PARTLY** | Already batched: up to 300 paths per `SHFileOperationW` call (`clean_safe.go:177-196`, `clean_recycle.go:26-43`). `orphans --clean` sends one folder per call (`orphans_clean.go:99`). No quota check. With `FOF_NOCONFIRMATION` the shell may delete a too-large item permanently (documented shell behaviour, verify on a small-quota bin). This is the highest data-loss risk found. |
| F7 | Reviewer order: license, CI on windows-latest, then fixes | **PARTLY** | CI already runs on `windows-latest` (`ci.yml`). No `LICENSE` file exists. The study reports cover GPL projects (ideas only, `reports/freemove.md`). |

### Extra findings (not in the audit)

| # | Finding | Evidence |
|---|---|---|
| X1 | `sameVolume` compares drive letters only. A target under a volume mount-point folder (for example `C:\mnt\data`) counts as "same volume", skips the space check, and the rename fails with the misleading "app is in use". | `move.go:36-38`, `move.go:62` |
| X2 | `orphans --clean` recycles whole folders, so the bin quota hazard (F6) is worst there. | `orphans_clean.go:99` |
| X3 | Moving a service binary: only **running** services block. A stopped service that points into the folder keeps the C: path and breaks if D: is offline at boot. | `move_proc.go:106` |

## 2. Risk ranking (confirmed and partly confirmed items)

Risk = harm if it happens x chance. Effort: S under a day, M 1-3 days, L more.

| Rank | Item | Harm | Effort | Ticket |
|---|---|---|---|---|
| 1 | Recycle Bin quota can turn "recoverable" into permanent delete (verify) | Data loss | M | CLEAN-12 |
| 2 | Move path rules bypass: 8.3 names, `\\?\`, mount points, `sameVolume` by letter | Wrong behaviour, wasted copy, bad refusal | M | MOVE-10 |
| 3 | `InstallLocation` rewrite makes a split state | Uninstaller or updater acts on D: | S | MOVE-9 |
| 4 | No lock plus journal lost update plus damaged journal blocks recovery | Lost record means no recovery of a half move | M | MOVE-14, MOVE-15 |
| 5 | Moves of drivers, boot services, anti-cheat, stopped service binaries | App or service fails after move | M | MOVE-13 |
| 6 | Update replaces junction, GBs orphaned on D: | Silent waste, stale app | M | MOVE-16 |
| 7 | Robocopy bit 4 accepted; mtimes unverified | Weak verify | S | MOVE-11 |
| 8 | Hard links expanded, space wasted | Disk waste | S | MOVE-12 |
| 9 | Clean deny list: env roots not normalised, ancestor junctions | Deny bypass (needs odd env or user-made junction) | S | CLEAN-11 |
| 10 | `--on-reboot` junction swap | Low (same user, narrow) | S | CLEAN-13 |
| 11 | No real two-volume test, no CI admin or VHDX run | Test gap | M | CI-6 |

## 3. Proposed tickets

Keys continue the existing numbering per area. Full text is in `tickets/CV-*.md` (drafts). One commit per ticket.

| Key | Title | Phase | Size | Depends on |
|---|---|---|---|---|
| CV-CLEAN-12 | Never let the Recycle Bin delete permanently (quota guard) | 1 | M | none |
| CV-MOVE-10 | Canonicalise paths and detect the volume for move | 1 | M | none |
| CV-MOVE-9 | Do not rewrite `InstallLocation` by default | 1 | S | none |
| CV-MOVE-11 | Strict robocopy result and mtime verify | 1 | S | none |
| CV-MOVE-12 | Detect hard links before a move | 1 | S | none |
| CV-CLEAN-11 | Normalise env roots and resolve ancestors in the deny list | 1 | S | MOVE-10 |
| CV-MOVE-13 | Preflight moveability blockers | 1 | M | MOVE-10 |
| CV-MOVE-14 | Single-instance lock | 2 | S | none |
| CV-MOVE-15 | Harden journal I/O (unique temp, write-through, `.bak`) | 2 | S | MOVE-14 |
| CV-MOVE-16 | `cleanvibe doctor` | 2 | M | MOVE-14, MOVE-10 |
| CV-MOVE-17 | `move --keep-backup` | 2 | S | MOVE-16 |
| CV-MOVE-18 | Probe rename before the copy | 2 | S | none |
| CV-GO-6 | Spike: measure where test time goes | 3 | S | none |
| CV-QA-6 | Inject test environment, allow `t.Parallel` | 3 | L | GO-6 |
| CV-CI-6 | Two-volume integration test with a VHDX or second drive | 3 | M | MOVE-10 |
| CV-APPS-7 | Show moveability in `apps` | 4 | S | MOVE-13 |
| CV-ORPH-5 | Evidence and data-class tiers for orphans | 4 | M | none |
| CV-CLEAN-13 | Harden `--on-reboot` | 4 | S | MOVE-10 |
| CV-DOC-5 | LICENSE and doc corrections | 0 | S | decision D1 |
| CV-GO-7 | `internal/` step 1: vdf, snapshot, rules, orphan scoring | 5 | M | QA-6 |
| CV-GO-8 | `internal/safefs`: deny list, path canon, journal | 5 | L | GO-7, MOVE-15 |
| CV-GO-9 | `internal/mover` over a `winapi.Backend` (optional) | 5 | L | GO-8 |

Not proposed: `IFileOperation` migration (batching already exists; add only if CLEAN-12 shows a need). Hard-link preservation (robocopy cannot do it; warn only).
"Fix same-drive junction" (reviewer item 2) needs no ticket: it is WRONG.

## 4. Execution order

**Phase 0 (can start now, no code):** DOC-5 corrections of wrong or stale doc lines. LICENSE waits for D1.

**Phase 1: correctness hazards**
1. CLEAN-12 (verify the quota behaviour first, then guard).
2. MOVE-10 (shared path helper, used by 11 and 13 and later 16).
3. MOVE-9 (needs decision D2).
4. MOVE-11, MOVE-12 (small, independent).
5. CLEAN-11, MOVE-13.

**Phase 2: journal, lock, recovery tools**
MOVE-14, then MOVE-15, MOVE-18 (independent, quick), then MOVE-16, then MOVE-17 (needs decision D3).

**Phase 3: test infrastructure**
GO-6 (measure), then QA-6 only if GO-6 shows gains, CI-6 (can run in parallel with QA-6; touches CI files only).
CI-6 may move earlier (after MOVE-10) because it checks phases 1 and 2 on real volumes.

**Phase 4: features**
APPS-7, ORPH-5, CLEAN-13.

**Phase 5: `internal/` split**
GO-7, then GO-8, then GO-9 only if the user still wants it (decision D6).

Rule for every ticket: positive and negative test, `go test ./...` and `scripts/check.ps1` pass, one commit named `[CV-KEY-n]: title`, commit only after the user agrees.

## 5. Open decisions for the user

| # | Question | Recommended default |
|---|---|---|
| D1 | Which license? The repo has none, so by default nobody may reuse it. Study reports used GPL projects (ideas only, no code copied). | MIT or Apache-2.0. You decide. Not a legal opinion. |
| D2 | Stop rewriting `InstallLocation` by default? | Yes. Make it opt-in (`--update-registry`). Existing journal records still undo correctly. |
| D3 | Keep `.cleanvibe-old` after a verified move? Today it is deleted at once. | Keep the delete default (the point of a move is to free C:). Add `--keep-backup`. Name the purge `doctor --purge-old`, not `clean --reclaim`. |
| D4 | Hard links: warn only, or refuse by default? | Warn and show the wasted size. Refuse only with a flag. |
| D5 | Anti-cheat and AppX: refuse, or warn with override? | Refuse by default, `--force` overrides with a printed warning. |
| D6 | Do the full `winapi.Backend`/`mover` split (GO-9)? Large diff on the safety core, small user benefit. | Do GO-7 and GO-8, then decide. Skip GO-9 unless a second OS or heavy mocking is needed. |
| D7 | CI: use the runner's second drive, or always build a VHDX? | Check the runner first. Add the VHDX for local runs. |
| D8 | Recycle quota: skip the item with a message, or ask? | Skip and report (no prompts in `--yes` mode). |
| D9 | Where do tickets go in `tickets/README.md` (area owners)? New areas CV-GO, CV-QA, CV-CI already exist. | Reuse them. |

## 6. Reviewer claims that were not accepted

- "Same-drive move breaks shortcuts": the junction is created (W2).
- "Fallback to `/COPY:DAT`": no such fallback (W4b).
- "Size comparison mismatches for hard links": it does not (W4a).
- "Per-file `SHFileOperationW`": already batched (F6).
- "Delete `.cleanvibe-old` by default": already so (F4).
- "Suite time down 60-75%": no data. Measure (GO-6).

## 7. Second audit: product vision ("Filesystem Hygiene and App Containment")

The second text is a product vision with three laws: C: is OS-only, app roots stay structured, scattered folders map to one logical app. It is a feature proposal, not a bug list, so verdicts say whether the premise is true in the code and how hard the feature is.

### 7.1 Verdict table

| # | Claim | Verdict | Evidence |
|---|---|---|---|
| V1 | `apps` and `orphans` see only C:; apps on D: are invisible, so `%APPDATA%\Obsidian` can be flagged as an orphan | **CONFIRMED, and it is a safety bug** | `scope.Drive` is the system drive (`apps_install.go:33-44`). `okDir` rejects any folder on another drive (`apps_install.go:89`). `registryApps` drops an app when no folder resolves (`apps_install.go:249`). The owner index is built only from that list (`apps_owner.go:144-153`), so a D: app owns nothing. Orphan scoring then gives +1 "no installed app matches" (`orphans.go:98`), and `orphans --clean --yes` recycles folders at level good or above (`orphans_clean.go:76`). Roaming (-1) and database size (-3) only soften this. `folderRoots` also looks at `C:\Apps`, not `D:\Apps` (`apps_folders.go:83`). CV-ORPH-4 saw the drive limit but rated it Low and found no false-positive case. Verify with a test: fake D: app, real-looking AppData folder. |
| V2 | A "Root-Dump" detector is feasible with registry, uninstall logs, MSI, structure, PE metadata and creation-time clustering | **PARTLY** | Registry signal: easy (`readEntries` exists; today `InstallLocation` equal to a container root is just accepted or rejected by `okDir`). MSI: `msiPaths` exists (`apps_install.go:189`). Structure and PE `VersionInfo`: easy. Creation-time clustering: heuristic, false matches likely. `unins000.dat` (Inno): a version-dependent binary format. Parsing it is costly and fragile, so skip it at first. |
| V3 | `.cleanvibe-index.json` inside `D:\Apps` tracks known folders | **WRONG design** | The tool exists to keep the root clean, and this file would sit in the root. Store the index under `%LOCALAPPDATA%\cleanvibe\` keyed by root. |
| V4 | `corral` can move loose files into `D:\Apps\<App>\` and most NSIS, Inno, Electron apps keep working because they use relative paths | **PARTLY, optimistic** | No junction is possible (correct). But many apps store absolute paths in their own config, App Paths, file associations, services, scheduled tasks, firewall rules, COM and shell extensions. Moving live files is also the riskiest operation in the project. Make it detect-only first, then execute with journal and undo, then healing as a separate step. Reuse the journal, lock and path helper (MOVE-10, -14, -15). Registry and `.lnk` healing contradicts D2 (do not rewrite registry by default); keep it opt-in. |
| V5 | `apps --recent`: last installs on C: | **CONFIRMED** (absent) | No `InstallDate` is read anywhere (`rg` finds none). Many per-user installers do not write it, so use folder creation time as fallback. |
| V6 | `stowaways` / `apps --on-c`: non-OS apps and big data folders with a Move Safety rating | **PARTLY** | `apps` is already C:-only and filters system entries (`isSystemEntry`, `apps_install.go:60`). Missing: size sort of unregistered per-user installs in `%LOCALAPPDATA%\Programs` and `app-<ver>` (Squirrel), the safety tiers, and the "hidden giants" list. SYSTEM-BOUND tier equals the blockers in CV-MOVE-13; do not build it twice. For dev caches an env var (`GRADLE_USER_HOME`, `NUGET_PACKAGES`, `CARGO_HOME`) is often safer than a junction, so a hint column is better than a blind move. `%LOCALAPPDATA%\Packages` (MSIX) and `Docker` (WSL VHDX) must be **SYSTEM-BOUND or special**, not SAFE. |
| V7 | `inspect <app>`: one view over up to 7 folder trees, split by role | **PARTLY** | The base exists: `ownerOf` (`apps_owner.go:122`) and related paths (`apps_related.go`: App Paths, Start Menu shortcuts, services). Missing: command, role split (needs the data class from CV-ORPH-5), and multi-drive (V1). |
| V8 | A universal Electron/Chromium cache rule instead of per-app rules | **CONFIRMED** (absent) | `rules.json` has one rule per app, each with an `each` list (`rules.json:24-31`: VS Code, Cursor, Discord, Slack, Zoom, Claude and more). No generic rule. Needs a Chromium signature (for example `Local State` or `Preferences` plus `Local Storage`) so a plain folder called `Cache` is not touched. Must keep the running-app and keep-list checks. |
| V9 | Home-folder audit for dot-folders and vendor folders in `C:\Users\<You>` | **PARTLY, risky** | Not implemented. Many dot-folders hold secrets or user data (`.ssh`, `.aws`, `.kube`, `.gitconfig`, `.vscode\extensions`, `source`). Report-only, with a protected list; never offer deletion. |
| V10 | `corral` executes with `--yes` and writes `corral_journal.json` | **PARTLY** | A second journal format is a second recovery path. Reuse the move journal with a new record kind, and the same lock. |

### 7.2 New tickets

| Key | Title | Phase | Size | Depends on |
|---|---|---|---|---|
| CV-APPS-8 | Keep off-C: apps in the owner index (stop false orphans) | 1 | S | none |
| CV-APPS-9 | Configurable app roots and multi-drive discovery | 4 | M | APPS-8, MOVE-10 |
| CV-APPS-10 | `apps --recent` | 4 | S | none |
| CV-APPS-11 | `apps --on-c` stowaways with safety tiers | 4 | M | MOVE-13, APPS-10 |
| CV-APPS-12 | `inspect <app>` bundle view | 4 | M | APPS-9, ORPH-5 |
| CV-APPS-13 | Hidden giants on C: with relocation hints | 4 | M | APPS-11 |
| CV-CLEAN-14 | Universal Chromium cache rule with signature check | 4 | M | none |
| CV-ORPH-6 | Home-folder audit (report only) | 4 | S | APPS-9, ORPH-5 |
| CV-CORRAL-1 | `corral --scan`: detect root dumps (read only) | 6 | M | APPS-9, MOVE-10 |
| CV-CORRAL-2 | `corral --yes`: move spilled items, journal, undo | 6 | L | CORRAL-1, MOVE-14, MOVE-15 |
| CV-CORRAL-3 | `corral --heal`: repoint shortcuts and registry (opt-in) | 6 | L | CORRAL-2, decision D2 |

CV-APPS-8 is the priority: it is small and removes a path to data loss that exists today. It also overlaps CV-MOVE-9: once `InstallLocation` is no longer rewritten, a moved app still resolves through its uninstaller path on C:, but a natively installed D: app does not. Only APPS-8 fixes the second case.

### 7.3 Order change

- **Phase 1** gains CV-APPS-8 (first, because it guards `orphans --clean`).
- **Phase 4** gains APPS-9 first, then APPS-10, APPS-11, CLEAN-14, ORPH-6, APPS-12, APPS-13.
- **Phase 6 (new, after phases 1-3 and 5 are not required):** CORRAL-1, then CORRAL-2, then CORRAL-3. Run CORRAL-1 on real data read-only and review its output with the user before any code that moves files.

### 7.4 More open decisions

| # | Question | Recommended default |
|---|---|---|
| D10 | Where do container roots live? | `%APPDATA%\CleanVibe\roots.txt`, one path per line, same style as `keep.txt`. Default list stays `C:\Apps`... plus any fixed drive `\Apps`, `\Games` that exists. |
| D11 | Should `corral` ever move files by default? | No. `--scan` and `--yes` stay separate, `--heal` is opt-in. |
| D12 | New ticket area `CV-CORRAL`? | Yes, as you named it. Update `tickets/README.md` owner table when started. |
| D13 | Universal Chromium rule: on by default or opt-in? | On, but only with a Chromium signature and the app not running. Show it in the dry run like other rules. |
| D14 | Parse Inno `unins000.dat`? | No at first. Use registry, MSI, PE and structure. Revisit if CORRAL-1 on real data misses too much. |

### 7.5 Decisions taken (D10-D14, approved by the user)

| # | Decision | Guardrail added to the tickets |
|---|---|---|
| D10 | Roots file `%APPDATA%\CleanVibe\roots.txt` | Follows `CLEANVIBE_HOME` in tests. Rejects OS and system roots (drive root, Program Files, `%USERPROFILE%`, `%WINDIR%`). In CV-APPS-9. |
| D11 | Corral dry run by default. Scan, move and heal are separate | Corral journal entry written on move, so heal and undo are deterministic. In CV-CORRAL-2 and -3. |
| D12 | New area CV-CORRAL | Kept apart from MOVE: no junctions, many items per cluster. |
| D13 | Chromium rule on by default | 2+ profile markers plus cache structure; only first level of `%APPDATA%` and `%LOCALAPPDATA%`. In CV-CLEAN-14. |
| D14 | No `unins000.dat` parsing | Use `unins000.exe` presence, Uninstall registry match and creation-time clustering. In CV-CORRAL-1. |

Still open: D1-D9.

## 8. Doc recheck (your Google Doc) and what changed

A recheck of your Google Doc (16 ticket specs) against the repo is in the notes file `doc-recheck.md` (93 points). You answered its 10 questions. The outcomes below are now in the tickets.

### 8.1 Decisions

| Q | Outcome |
|---|---|
| Q1 key collision | Keep the repo keys. Doc keys map to repo keys: doc "CV-APPS-12 (`apps --on-c`)" is repo CV-APPS-11; doc "CV-GO-6 (package split)" is repo CV-GO-8; doc "CV-CI-2" is repo CV-CI-6. |
| Q2 corral journal | Corral keeps its own `%LOCALAPPDATA%\cleanvibe\corrals.json`. It uses the shared atomic writer of CV-MOVE-15. This overrides the earlier "reuse `moves.json`" note, so CV-CORRAL-2 now depends on CV-MOVE-15 and `doctor` (CV-MOVE-16) audits both journals. |
| Q3 Program Files rule | Dropped (the doc's premise was wrong: `/COPY:DATS` copies the DACL). Add an NTFS-only target check instead (CV-MOVE-19). CV-MOVE-20 stays cancelled. |
| Q4 backup reclaim | `cleanvibe doctor --purge-old [--yes]`. `clean --reclaim` is unchanged. |
| Q5 lock scope | `clean --yes` and `orphans --clean --yes` take the lock (CV-CLEAN-16). Dry runs do not. |
| Q6 Restart Manager | Only after the CV-MOVE-18 rename probe fails (CV-MOVE-21, low priority). |
| Q7 dev caches | Env-var hint first, junction only as fallback (CV-APPS-13). |
| Q8 orphan names | Branch vocabulary wins: `cache` / `config` / `userdata` and `--include-userdata`. `%PATH%` owner discovery is CV-ORPH-7. More save markers are CV-ORPH-8. |
| Q9 test speed | CV-QA-6 is Won't do. The 75 s target is dropped. The placeholder CV-GO-10 parallelises `TestCLI_RunsOnThisMachine`. |
| Q10 doc update | You update the doc. CV-DOC-5 (LICENSE) stays To Do until D1 (license) is decided. CV-CLEAN-15 uses the corrected magic-byte check. |

### 8.2 New tickets

| Key | Title | Size | Depends on |
|---|---|---|---|
| CV-MOVE-19 | Refuse non-NTFS target volumes | S | CV-MOVE-10 |
| CV-MOVE-21 | Restart Manager PID attribution after a failed probe | S | CV-MOVE-18 |
| CV-CLEAN-15 | Chromium cache magic, share-lock probe, EBWebView depth 2 | M | CV-CLEAN-14 |
| CV-CLEAN-16 | Lock in `clean --yes` and `orphans --clean --yes` | S | CV-MOVE-14 |
| CV-ORPH-7 | `%PATH%` executable owner discovery | M | CV-APPS-8, CV-ORPH-5 |
| CV-ORPH-8 | More userdata markers (game saves, vaults) | S | CV-ORPH-5 |

Existing tickets patched with "Additional acceptance criteria (doc recheck)": CV-MOVE-15, CV-MOVE-16, CV-CLEAN-11, CV-CLEAN-13, CV-APPS-11, CV-CORRAL-1, CV-CORRAL-2, CV-CORRAL-3, CV-GO-8. CV-QA-6 is Won't do.

### 8.3 Execution order (updated)

1. Phase 1 (correctness): CV-CLEAN-12 (finish the manual quota check), CV-CLEAN-16 right after CV-MOVE-14, CV-CLEAN-11, CV-MOVE-13 with CV-MOVE-19 as one preflight group.
2. Phase 2: CV-MOVE-15, CV-MOVE-16, CV-MOVE-17.
3. Phase 3: CV-CI-6, CV-GO-10.
4. Phase 4: CV-APPS-9, CV-APPS-7, CV-APPS-11 then CV-APPS-12, CV-APPS-13, CV-CLEAN-15 (after CV-CLEAN-14), CV-ORPH-7 and CV-ORPH-8 (next to CV-ORPH-5), CV-ORPH-6, CV-CLEAN-13.
5. Phase 5: CV-GO-7, CV-GO-8, then CV-GO-9 only if you still want it.
6. Phase 6: CV-CORRAL-1, -2, -3.
7. Last: CV-MOVE-21.

### 8.4 Ticket status on main (checked against the ticket files and `git log`)

- **Merged into main:** CV-APPS-8, CV-APPS-10, CV-CLEAN-12 (status In Progress: the manual small-quota check is open and stays with CV-CI-6), CV-CLEAN-14, CV-MOVE-9, CV-MOVE-10, CV-MOVE-11, CV-MOVE-12, CV-MOVE-14, CV-MOVE-18, CV-ORPH-5, CV-GO-6 (spike, Done).
- **Won't do:** CV-QA-6. **Cancelled:** CV-MOVE-20 (never created).
- **To Do:** everything else, including the six new tickets and CV-DOC-5 (waits for D1).
- Open from earlier: D1 (license), D3 to D9 still need your answer unless the answers above settle them.
- CV-APPS-14 was merged into CV-APPS-13 (same hidden-giants report, env-var hints first). The key CV-APPS-14 is not reused.
