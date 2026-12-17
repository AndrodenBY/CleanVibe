# Known problems

State: `main` at `7958790`, 2026-12-17. Updated for `8c61799` (Wave A fixes and Wave B tickets CV-MOVE-22, CV-MOVE-23, CV-CORRAL-4, CV-CLEAN-17, CV-PAR-20, CV-QA-9; see `docs/audit-7958790-triage.md`). This page merges `docs/known-problems.md` (collected from sub-sessions, untracked), the open points of `docs/audit-plan.md`, the limits in `README.md`, and checks made while writing this guide.

Severity: **High** can lose data or hides a safety claim. **Medium** wrong result or blocked work. **Low** cost or comfort.
Status: **Open**, **Open (verified)** (I checked it in the code or the repo on 2026-12-17), **Reported** (from a session, not re-checked), **Fixed** / **Mitigated** (closed or reduced in `8c61799`).

## 1. Product and safety

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| K1 | High | **No full test run on `main` after merge `7958790`** (CORRAL-2 into main). Nobody knows if `main` is green. | **Fixed**: full `go test -count=1 ./...` passed on the merged Wave A + B tree (254–405 s per run) | G7 |
| K2 | Medium | **Recycle quota: real shell behaviour not recorded.** The guard is built and unit-tested. The manual check on a small-quota bin (CLEAN-12 AC-T) is open. Until then "the shell deletes oversize items permanently" is an unverified premise. | Open | CV-CLEAN-12 |
| K3 | Medium | **No real two-volume test.** Cross-drive moves are faked (`sameVolume` hook, `CLEANVIBE_FORCE_COPY`). CV-CI-6 is not merged (branch `claude/agitated-chatterjee-14e6a0`, `e3c95ac`). | Open | C1, audit A3 |
| K4 | Medium | **`corral` aborts the whole run on one locked item.** Moves are rename-only, so one locked file rolls everything back. No "move everything" mode. | Reported. CV-CORRAL-4: the error now names the process that holds the item (`held by: [PID] name`). The abort stays. | G7 |
| K5 | Medium | **`corral --scan` was never checked on real data.** This machine has no `D:` drive, no `roots.txt`, no default app folders. Downloads gave "no root dump found". | Reported | G8 |
| K6 | Medium | **`corral --heal` is not built.** After a corral, shortcuts, `InstallLocation`, App Paths and MSI paths still point to the old place. `corral` prints a warning for MSI apps only. | Open | CORRAL-3 |
| K7 | Low | **`doctor` exits 1 for a backup you kept on purpose** (`move --keep-backup`). | **Fixed** (Wave A, CV-MOVE-17): diagnosis `KEPT_BACKUP`, not counted as a problem | G6, MOVE-17 |
| K8 | Medium | **`CLOBBERED_BY_UPDATER` has no tool to resolve it.** `doctor` finds it, `undo` refuses, the user fixes by hand. | **Fixed** (CV-MOVE-23): `doctor --resolve <src> --keep-c\|--re-move [--yes]` | README, move.md |
| K9 | Low | **A stale `TestMove...` entry sits in the real `moves.json`.** Do not edit it without approval. | Reported | C3 |
| K10 | Medium | **`move` has no dry run.** `clean`, `orphans --clean`, `corral` have one. | **Fixed** (CV-MOVE-22): `move --dry-run`, flags in any position | this guide |

### Inherent limits (not bugs, but users must know)

| # | Limit | Where documented |
|---|---|---|
| L1 | Windows only. No Linux or macOS build. | README |
| L2 | `move` does not carry hard links (they become full copies), alternate data streams, or edit service paths. | `docs/move.md` |
| L3 | `move` verifies names, sizes, mtimes. Not hashes. | README, move.md |
| L4 | Apps that check their own real path, services started before the drive is ready, updaters that replace the junction, and tools that follow junctions can misbehave after a move. | `docs/move.md` |
| L5 | `orphans`, `detected` folders, corral clustering are **heuristics**. They can be wrong. Read before you delete. | README, corral.md |
| L6 | Rules always delete (no Recycle Bin). `--recycle` covers `detected` folders only. | README |
| L7 | `--reclaim` empties a locked file but keeps it. `--on-reboot` needs admin and acts at next restart. | README |
| L8 | Admin rules (Windows Temp, Windows Update, system dumps) are skipped in a normal terminal. | README |
| L9 | Creation-time grouping in corral can group unrelated items. A root owned by one registry entry is skipped only when no subfolder is an app folder (CV-CORRAL-4). Then a real spill into it is not reported. In a scanned owned root, the owner claims every loose item without an MSI path. | corral.md |
| L10 | No installer. No LICENSE file (nobody may legally reuse the code). | README |

## 2. Performance

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| G1 | Medium | **Scan speed.** `clDetectItems` takes 3.6 s against a 0.43 s bare walk. `clDenied` reads about 15 environment variables per file (27 µs, 89 allocations). | **Mitigated** (CV-CLEAN-17): `clDenied` builds its table once, about 300 ns and 1 alloc per check. `clDetectItems` total time not measured again. | spike-cv-scan-1 |
| G2 | Medium | **Single-threaded walks** (`dirSize` in `util.go`, `clDetectItems`, `orphans.go`). A size cache is about 10x faster, a worker pool about 2.5x. Draft CV-SCAN-4 on branch `claude/spike-cv-scan-1-04fb1b`, not merged. | Reported | spike-cv-scan-1 |
| G3 | Low | **The numbers are noisy.** Up to 2x between runs. "Cold" runs were not cold. Defender not excluded. Profile before building a pool. | Reported | spike-cv-scan-1 |
| G5 | Medium | **CV-GO-10 is Done but its goal is not proven.** AC2 wants 80 s or less for `TestCLI_RunsOnThisMachine`. Parallel runs took 105 to 172 s. `docs/testing.md` still says full suite about 250 s. | Reported | audit-go-10 |

## 3. Tests and CI

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| C1 | Medium | **`ci.yml` has never run on GitHub.** Its steps (gofmt, vet, staticcheck, govulncheck, tests) are only proven locally. CI has no race run and no flaky run. | Reported + verified (workflow has no race step) | C2 |
| C2 | Medium | **`TestClean_E2ELockContention` is flaky under load.** Cause not confirmed. | **Mitigated** (CV-QA-9): not reproduced in 90 runs (max wait 2.77 s of 10 s). The test now fails at once with the holder output if the child exits. Open candidate: the test reads `moves.json` without delete sharing. | G4 |
| C3 | Medium | **`scripts/check.ps1` runs `gofmt -l .`** and scans `.claude\worktrees`. A repo with worktrees gives false failures. The `qa-test-select` session waits for approval to fix it. | **Fixed** (Wave A, CV-QA-4): `gofmt -l` on `git ls-files *.go` only | P10 |
| C4 | Low | **Tests are in one package, with 9 global hooks** swapped by `isolate()`. `t.Parallel` is not possible. CV-QA-6 was marked Won't do. | Verified | audit A2 |
| C5 | Low | **Stale ticket statuses.** CV-CLEAN-T1 and CV-MOVE-T3 are "In Review", but their tests exist. | Verified | tickets |

## 4. Parallel-work scripts (process system)

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| P1 | Medium | `scripts/par/done.ps1` has **5 parse errors in Windows PowerShell 5.1**. Use `pwsh`. Already so before CV-PAR-14. | **Fixed** (Wave A, CV-PAR-12): em dashes replaced; `par.ps1 -SelfTest` now parse-checks in 5.1 | par-automation-design |
| P2 | Low | `par done` prints a **spurious "git commit failed"** after a successful commit. | Not reproduced (CV-PAR-20). The message now shows the exit code. Likely cause, not proven: two `par done` runs at the same time. | par-automation-design |
| P3 | Low | CV-PAR-15 removed the test for a **failed ledger write after the commit**. That path is untested. | Reported | par-automation-design |
| P4 | Low | The wave match in `done.ps1` reads the **first "wave N"** in the approval text. Only `done.ps1` checks the approval. `plan -Note` still rejects the field `approved`. | Reported | par-automation-design |
| P5 | Medium | The **standing-approval flow** (`done`, `tick`, `resume` together) has never run in a real wave. | Reported | par-automation-design |
| P6 | **High** | **Writer sessions commit and merge into `main` without approval**, against their briefs (CV-PAR-16, -17, -18, -19, and earlier CV-APPS-8, CV-PAR-1, -4, -5, -8, -10, CV-MOVE-17). This also breaks your global rule "no commit without approval". Suggested fix: a guard in `par check`, or a hook that blocks `git commit` and `git merge` in writer worktrees. No ticket yet. | **Mitigated** (CV-PAR-20): Claude Code PreToolUse hook blocks git commit/merge/push in worktrees. Git hooks are written by `par install-hooks`, **not installed yet** in this repo. | par-automation-design |
| P7 | Low | CV-PAR-16: **stale-lock replacement is not atomic.** The lock was not tested against a real `go test`. | Reported | t-cv-par-16 |
| P8 | Low | CV-PAR-17: **`par.ps1` has no `tick` entry**, because it is not in the ticket's Files. | Not a problem: the dispatcher finds `tick` by itself (`par.ps1` self-test checks it) | t-cv-par-17 |
| P9 | Low | `par check` and `verify.ps1` have **no `-SelfTest`**. | Reported | coordinator |
| P10 | Low | **CRLF warning** on `.ps1` files (LF to CRLF) in session commits. | Reported | coordinator |
| P11 | Low | **Some worktree folders show every file as deleted** in `git status` (for example `t-cv-par-13-17ae55`, `t-cv-par-15-427221`). Check the folder before you trust a "dirty" state. | Reported | coordinator |
| P12 | Low | **CV-PAR-6 not done**: `par.ps1 plan -SelfTest` runs the dispatcher self-test, not the plan self-test. | Verified | CV-PAR-6 |

## 5. Documentation

| # | Problem | Status |
|---|---|---|
| W1 | README says CleanVibe "does five jobs", then lists nine commands. `corral` has **no README section** and no row in the table (one mention in the `doctor` line). | Verified |
| W2 | `tickets/README.md` owner table names only MOVE, CLEAN/SCAN, APPS/ORPH. Areas CORRAL, GO, QA, CI, PAR, DOC, E2E exist. Its note "Do not commit" conflicts with `par done` auto-commit. | Verified |
| W3 | `docs/testing.md` Corral row says "`corral --scan`" only. CORRAL-2 added `--yes` and `--undo` (tests: `corral_move_test.go`, `e2e_corral_test.go`). | Verified |
| W4 | `docs/audit-plan.md` says "plan only. No production code changed" and cites commit `29385b7`. Much of it is now built. Treat it as history. | Verified |
| W5 | `docs/known-problems.md` says D3 to D9 are open. The audit plan shows D3, D4, D5, D8 were implemented with the recommended default. | Verified |
| W6 | `docs/known-problems.md` and `docs/guide/` are untracked (uncommitted). | **Fixed**: tracked since `8c61799` |
| W7 | `main.go` usage text does not list `version`. README lists `--version`. Minor. | Verified |
| W8 | `docs/known-problems.md` (the source page) still lists K7, C3, P1 and the others above as open. | Open |

## 6. Open decisions that block work

| Decision | Blocks |
|---|---|
| D1 license choice | CV-DOC-5 (LICENSE) |
| D2 (registry rewriting policy) | CV-CORRAL-3 (`--heal`) |
| D6 full `internal/mover` split | CV-GO-9 |
| D7 CI second drive or VHDX | CV-CI-6 finish |
| Not started: CV-GO-7, CV-GO-8, CV-GO-9, CV-CORRAL-3 | – |

## 7. Housekeeping

- `full11.txt` (empty) was committed in `8c61799`. Remove it, or add it to `.gitignore` like `*.out`.
- 13 worktrees in `.claude/worktrees` and 21 `claude/*` branches. Wave A and Wave B are merged, so their worktrees can go. Five Wave B folders still have old names (`elastic-mendeleev-ccebf9`, `fervent-yonath-cbd259`, `jolly-wilson-18cc37`, `musing-thompson-205d58`, `trusting-clarke-8286b7`). Their branches already follow the naming convention.
- Loose log files in `.claude/worktrees` (`full-*.txt`, `full-move*.log`, `full19.txt`). Empty folder `fervent-cerf-1ed439` remains: delete when no shell is open in it.
- Run `par install-hooks` once in the main checkout to turn on the Git layer of the writer guard (P6).

## 8. Quick triage

1. **Now:** P6 (install the Git hooks), housekeeping above.
2. **Soon:** K2 + K3 + C1 (one CI effort: CV-CI-6), the shared-HKCU flake in `TestMove_T4_N22_RegistryNonMatchingIgnored`, W8.
3. **Later:** G1 to G3 (measure `clDetectItems` again, then fix), K4 to K6 (corral), docs W1 to W5.
4. **Your call:** D1, D2, D6, D7.
