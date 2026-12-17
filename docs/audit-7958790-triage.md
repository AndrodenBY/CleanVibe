# Triage of the post-`7958790` audit (checked against the code)

Sources: `cleanvibe_draft_engineering_tickets.md`, `..._known_problems_root_causes_roadmap.md`,
`..._blind_spots_product_hazards.md` (Downloads). Every claim below was checked in the code at `7958790`.

Verdicts: **Real** = the code confirms it. **Partly done** = some of it exists. **Wrong** = the code
disproves the claim, or the proposed fix would break something.

## 1. Corrections to the audit

| # | Audit claim | Verdict | Evidence |
|---|---|---|---|
| 1 | Ticket keys are above existing highs (`QA-6`) | **Wrong** | `CV-QA-7` and `CV-QA-8` exist (Done). Use `CV-QA-9`. |
| 2 | `move C:\A --dry-run` can run live into `.\--dry-run` | **Wrong** | `pathRules` refuses a dst without a drive letter (`move.go:60`). A trailing flag after two positionals gives usage, exit 2 (`main.go:38`). The only problem is the confusing error text. |
| 3 | A dry run can run the "rename/lock checks" | **Wrong as written** | `probeRename` renames the folder (`move.go:215`) and `recoverMoves` changes disk state (`move.go:133`). A dry run must skip both. Use `lockHolders` (Restart Manager, read only) instead. |
| 4 | `--force` overrides WindowsApps packages | **Partly done** | `systemPath(src)` already refuses WindowsApps before the blocker check (`move.go:63`). Only service `Start` 0/1 is a real gap (`move_blockers.go:61`, `:74`). |
| 5 | `KeepBackup` must be added to `moves.json` | **Partly done** | Already stored: `move_journal.go:39`, set at `move.go:150`. K7 is only the doctor part (about 6 lines). |
| 6 | Read `NukeOnDelete` and `MaxCapacity` (`CV-CLEAN-19`) | **Done already** | `recycleCapacity` reads both (`clean_recycle_quota.go:83-92`). `recycleGuard` skips an item larger than the capacity (`:44`). Open part: the real-shell VHDX check, which is `CV-CLEAN-12` AC-T. Drop `CV-CLEAN-19`. |
| 7 | Extend the Chromium rule to `EBWebView\Default` | **Done already** | `CV-CLEAN-15` (Done). |
| 8 | K9 fix: `os.Setenv("CLEANVIBE_HOME", dir)` in `TestMain` | **Wrong, would break tests** | `CLEANVIBE_HOME` overrides `LOCALAPPDATA` in `defaultJournalPath` (`move_journal.go:55`). E2E children use a fake `LOCALAPPDATA` per test (`e2e_helpers_test.go:203`, `:306`). With the env var set, every child writes to one shared folder, and `e.states()` reads an empty journal. A guard already fails the run if the real journal changes (`journal_guard_test.go:12-37`). |
| 9 | C2 flake comes from "two children and wall-clock sleeps" | **Partly right** | One child holds the lock for 5 minutes (`move_testhook.go:36`). The likely weak point is `waitState`: 200 x 50 ms = 10 s ceiling (`e2e_helpers_test.go:317`). Under `-race` and load, the child move (start, recover, preflight, robocopy) can take longer. Not proven. |
| 10 | P1: PS 7 operators (`??`, `&&`) break PS 5.1 | **Wrong cause** | `done.ps1` has no BOM and holds em dashes (`—`) at lines 57, 58, 202. PS 5.1 reads BOM-less files as ANSI, so the dash bytes break the string parse. I confirmed the parse errors with `Parser::ParseFile` in `powershell.exe`. Fix: replace `—` with `[char]0x2014` / `\u2014`, or save with a BOM. |
| 11 | P2: `ErrorActionPreference='Stop'` turns git stderr into an error | **Wrong cause** | `done.ps1:31` sets `'Continue'`, and the commit checks `$LASTEXITCODE` (`:277`). Cause unknown. Reproduce first. |
| 12 | P6: hook blocks a merge when `$PWD` is under `.claude/worktrees` | **Will not work** | Writers run `git -C <root> merge`. Git changes to `<root>` before hooks run, so the hook sees the main checkout. The hook must require a token for any update of `refs/heads/main` that `par merge`/`par done` sets. Also, `--no-verify` skips `pre-commit`. Hooks are a speed bump, not a lock. |
| 13 | CORRAL-4 AC2 uses `corral --scan --root <dir>` | **Wrong** | No `--root` flag exists (`corral_scan.go:60`). All roots come from `roots.txt` or the defaults. So "not in roots.txt" never happens. The rule must use immune subfolders only. |
| 14 | CORRAL-4: reuse `lockHolders` as is | **Needs a change** | `lockHolders(src)` walks a whole folder (`move_rstrtmgr.go:32`). A corral root holds other apps, so it needs a variant that takes the item list. |

## 2. Confirmed problems not in the audit

- **`clean --recycle --yes` labels rule deletions as "recycled".** `clRenderClean` uses one verb for all items (`clean.go:286-293`), but only `detected` items go to the bin (`clean.go:264`). This is worse than L6: the output states something false.
- **Recycle guard message for "delete immediately".** `NukeOnDelete=1` gives capacity 0. The skip message then says "too big for the Recycle Bin (capacity 0 B)" (`clean_recycle_quota.go:44`). Say "Recycle Bin is off on this drive".
- **`full11.txt`** is untracked and not covered by `.gitignore` (`*.out` is covered). Delete it.

## 3. Plan, smallest work first

### Wave A: quick fixes (each under ~20 lines, no new ticket needed for most)

| Fix | Where | Size |
|---|---|---|
| K7: `KeepBackup` true + `.cleanvibe-old` exists gives `KEPT_BACKUP` and does not count as a problem | `move_doctor.go:92` (`diagnose`) and the `bad` count at `:170` | ~6 lines + 1 test |
| Running-owner gate for `detected` items: `it.Exes = clOwnerExes(p)` | `clean.go` `clDetectItems`. `clPlan` then skips running apps (`clean.go:205`). Same pattern as `clean_chromium.go:192`. | 1 line + 1 test |
| L6: refuse `--recycle` without `--all`, exit 2 | `clean.go` after `clFlags` | ~4 lines |
| Correct "recycled" vs "freed" per item | `clRenderClean`, `clean.go:286` | ~6 lines |
| `--reclaim` only on log-like extensions (`.log`, `.txt`, `.out`, `.old`, `.etl`, `*.log.N`) | `clean_locked.go:119` | ~6 lines + 1 test |
| Hard blocker: service `Start` 0 or 1 under the folder ignores `--force` | `blockersOf` returns hard items apart; `checkMoveable` refuses them (`move_blockers.go:42-81`) | ~15 lines + test |
| C3: `gofmt -l (git ls-files '*.go')` | `scripts/check.ps1:16` | 1 line |
| P1: replace em dashes in `done.ps1`, add a PS 5.1 parse check to `par.ps1 -SelfTest` | `scripts/par/done.ps1:57,58,202` | ~10 lines |
| P8: add `tick` to the `par.ps1` dispatch | `scripts/par.ps1` | 1 line |
| Clearer NukeOnDelete skip message | `clean_recycle_quota.go` | ~3 lines |

### Wave B: real tickets

1. **`CV-MOVE-22` (rewrite):** `move --dry-run`, flags in any position, refuse a positional that starts with `-` unless after `--`.
   Dry run: no lock, no `recoverMoves` (print a warning if the journal has unfinished records), no `probeRename`.
   It runs `preflight`, `checkNotRunning`, `hardLinks`, `checkSpace`, and prints `lockHolders(src)`.
   Hard blocker is in Wave A, so drop it from this ticket.
2. **`CV-CLEAN-17` (keep, narrow):** cache the deny table. `clDenied` runs once per file through `clOpts.skip` (`clean_safe.go:109`) and reads about 15 env vars each time (`:220-238`).
   Build the table once (`sync.Once`) and reset it in tests that call `t.Setenv`. Add `BenchmarkClean_DeniedCheck`.
   The running-owner part moves to Wave A.
3. **`CV-CORRAL-4` (rewrite):** in `scanRoot` (`corral_scan.go:192`), skip an owned root only when it has no immune subfolder.
   With immune subfolders, the owner entry names the cluster and adds score.
   On a failed rename in `corralDo`, add lock holders of the failed item (new list variant of `lockHolders`). A preflight probe adds little: renames are instant and the rollback is cheap.
4. **`CV-QA-9` (was QA-7):** C2 only. First measure how long the holder takes to reach `copied` under `-race`. If it is near 10 s, raise the `waitState` ceiling. If not, hold `LockFileEx` in the test process on `<e.local>\cleanvibe\cleanvibe.lock` and write the journal fixture directly. Drop the K9 part (see correction 8).
5. **`CV-MOVE-23` (split):** K7 is in Wave A. Keep `doctor --resolve` (K8). Do `--keep-c` first, then `--re-move` (it reuses `moveCtx`). The unique-file check reuses `listFiles` (`move_blockers.go:83`).
6. **`CV-PAR-20` (rewrite):** install `pre-commit` + `pre-merge-commit` + `reference-transaction` in the common hooks folder.
   - Worktree test: `git rev-parse --git-dir` contains `/worktrees/`.
   - `refs/heads/main` updates need a token env var that only `par merge` / `par done -Approved` set, not a `$PWD` test.
   - Write in the ticket that `--no-verify` skips `pre-commit`, so this only catches mistakes.
   - P2: reproduce first, then fix.

### Not doing / already covered

- `CV-CLEAN-19`: done in code. Keep the VHDX check in `CV-CLEAN-12` AC-T.
- K9 code change: the guard exists. The stale entry in the real `moves.json` needs your manual OK to remove.
- Parallel `WalkDir` (X3), `--recycle-all` (F8): no data yet that says they are needed.

### Order

1. Wave A, in one or two small changes (move/doctor, clean, scripts).
2. Run `scripts/check.ps1` on `main` for the green baseline (K1).
3. Wave B: `CV-MOVE-22`, `CV-CLEAN-17`, `CV-CORRAL-4`, `CV-QA-9`, then `CV-MOVE-23`, `CV-PAR-20`.

## 4. To verify before coding

- `imagePathExe` handles driver paths (`\SystemRoot\...`, `\??\D:\...`, `System32\drivers\...`). If it does not, the Start 0/1 hard blocker never fires for drivers.
- Which tests call `clDenied` after `t.Setenv`. They need the deny-table reset.
