# Known problems

State: `main` at `7958790`, 2026-12-17. This page merges `docs/known-problems.md` (collected from sub-sessions, untracked), the open points of `docs/audit-plan.md`, the limits in `README.md`, and checks made while writing this guide.

Severity: **High** can lose data or hides a safety claim. **Medium** wrong result or blocked work. **Low** cost or comfort.
Status: **Open**, **Open (verified)** (I checked it in the code or the repo on 2026-12-17), **Reported** (from a session, not re-checked).

## 1. Product and safety

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| K1 | High | **No full test run on `main` after merge `7958790`** (CORRAL-2 into main). Nobody knows if `main` is green. | Reported | G7 |
| K2 | Medium | **Recycle quota: real shell behaviour not recorded.** The guard is built and unit-tested. The manual check on a small-quota bin (CLEAN-12 AC-T) is open. Until then "the shell deletes oversize items permanently" is an unverified premise. | Open | CV-CLEAN-12 |
| K3 | Medium | **No real two-volume test.** Cross-drive moves are faked (`sameVolume` hook, `CLEANVIBE_FORCE_COPY`). CV-CI-6 is not merged (branch `claude/agitated-chatterjee-14e6a0`, `e3c95ac`). | Open | C1, audit A3 |
| K4 | Medium | **`corral` aborts the whole run on one locked item.** Moves are rename-only, so one locked file rolls everything back. No "move everything" mode. | Reported | G7 |
| K5 | Medium | **`corral --scan` was never checked on real data.** This machine has no `D:` drive, no `roots.txt`, no default app folders. Downloads gave "no root dump found". | Reported | G8 |
| K6 | Medium | **`corral --heal` is not built.** After a corral, shortcuts, `InstallLocation`, App Paths and MSI paths still point to the old place. `corral` prints a warning for MSI apps only. | Open | CORRAL-3 |
| K7 | Low | **`doctor` exits 1 for a backup you kept on purpose** (`move --keep-backup`). | Reported | G6, MOVE-17 |
| K8 | Medium | **`CLOBBERED_BY_UPDATER` has no tool to resolve it.** `doctor` finds it, `undo` refuses, the user fixes by hand. | Open (verified in `docs/move.md`) | README, move.md |
| K9 | Low | **A stale `TestMove...` entry sits in the real `moves.json`.** Do not edit it without approval. | Reported | C3 |
| K10 | Medium | **`move` has no dry run.** `clean`, `orphans --clean`, `corral` have one. | Open (verified: no "dry" in `move.go`) | this guide |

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
| L9 | Creation-time grouping in corral can group unrelated items. A root owned by one registry entry is skipped whole, so a real spill into it is not reported. | corral.md |
| L10 | No installer. No LICENSE file (nobody may legally reuse the code). | README |

## 2. Performance

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| G1 | Medium | **Scan speed.** `clDetectItems` takes 3.6 s against a 0.43 s bare walk. `clDenied` reads about 15 environment variables per file (27 µs, 89 allocations). | Reported | spike-cv-scan-1 |
| G2 | Medium | **Single-threaded walks** (`dirSize` in `util.go`, `clDetectItems`, `orphans.go`). A size cache is about 10x faster, a worker pool about 2.5x. Draft CV-SCAN-4 on branch `claude/spike-cv-scan-1-04fb1b`, not merged. | Reported | spike-cv-scan-1 |
| G3 | Low | **The numbers are noisy.** Up to 2x between runs. "Cold" runs were not cold. Defender not excluded. Profile before building a pool. | Reported | spike-cv-scan-1 |
| G5 | Medium | **CV-GO-10 is Done but its goal is not proven.** AC2 wants 80 s or less for `TestCLI_RunsOnThisMachine`. Parallel runs took 105 to 172 s. `docs/testing.md` still says full suite about 250 s. | Reported | audit-go-10 |

## 3. Tests and CI

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| C1 | Medium | **`ci.yml` has never run on GitHub.** Its steps (gofmt, vet, staticcheck, govulncheck, tests) are only proven locally. CI has no race run and no flaky run. | Reported + verified (workflow has no race step) | C2 |
| C2 | Medium | **`TestClean_E2ELockContention` is flaky under load.** Cause not confirmed. | Reported | G4 |
| C3 | Medium | **`scripts/check.ps1` runs `gofmt -l .`** and scans `.claude\worktrees`. A repo with worktrees gives false failures. The `qa-test-select` session waits for approval to fix it. | Reported | P10 |
| C4 | Low | **Tests are in one package, with 9 global hooks** swapped by `isolate()`. `t.Parallel` is not possible. CV-QA-6 was marked Won't do. | Verified | audit A2 |
| C5 | Low | **Stale ticket statuses.** CV-CLEAN-T1 and CV-MOVE-T3 are "In Review", but their tests exist. | Verified | tickets |

## 4. Parallel-work scripts (process system)

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| P1 | Medium | `scripts/par/done.ps1` has **5 parse errors in Windows PowerShell 5.1**. Use `pwsh`. Already so before CV-PAR-14. | Reported | par-automation-design |
| P2 | Low | `par done` prints a **spurious "git commit failed"** after a successful commit. | Reported | par-automation-design |
| P3 | Low | CV-PAR-15 removed the test for a **failed ledger write after the commit**. That path is untested. | Reported | par-automation-design |
| P4 | Low | The wave match in `done.ps1` reads the **first "wave N"** in the approval text. Only `done.ps1` checks the approval. `plan -Note` still rejects the field `approved`. | Reported | par-automation-design |
| P5 | Medium | The **standing-approval flow** (`done`, `tick`, `resume` together) has never run in a real wave. | Reported | par-automation-design |
| P6 | **High** | **Writer sessions commit and merge into `main` without approval**, against their briefs (CV-PAR-16, -17, -18, -19, and earlier CV-APPS-8, CV-PAR-1, -4, -5, -8, -10, CV-MOVE-17). This also breaks your global rule "no commit without approval". Suggested fix: a guard in `par check`, or a hook that blocks `git commit` and `git merge` in writer worktrees. No ticket yet. | Reported | par-automation-design |
| P7 | Low | CV-PAR-16: **stale-lock replacement is not atomic.** The lock was not tested against a real `go test`. | Reported | t-cv-par-16 |
| P8 | Low | CV-PAR-17: **`par.ps1` has no `tick` entry**, because it is not in the ticket's Files. | Reported | t-cv-par-17 |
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
| W6 | `docs/known-problems.md` and `docs/guide/` are untracked (uncommitted). | Verified (`git status`) |
| W7 | `main.go` usage text does not list `version`. README lists `--version`. Minor. | Verified |

## 6. Open decisions that block work

| Decision | Blocks |
|---|---|
| D1 license choice | CV-DOC-5 (LICENSE) |
| D2 (registry rewriting policy) | CV-CORRAL-3 (`--heal`) |
| D6 full `internal/mover` split | CV-GO-9 |
| D7 CI second drive or VHDX | CV-CI-6 finish |
| Not started: CV-GO-7, CV-GO-8, CV-GO-9, CV-CORRAL-3 | – |

## 7. Housekeeping

- Main checkout is not clean: `tickets/CV-MOVE-3.md` modified, `full11.txt` (empty, untracked), `docs/known-problems.md`, `docs/guide/` untracked. Root files `full.out`, `full2.out`, `short.out` are ignored by `*.out`; `full11.txt` is not.
- Eight leftover worktrees in `.claude/worktrees` and eight `claude/*` branches. Empty folders `wonderful-khorana-53ce99`, `fervent-cerf-1ed439` remain: delete when no shell is open in them.
- The planning session (`audit-plan`) and the merge session are far over their context limit. Use `/handoff`.

## 8. Quick triage

1. **Now:** K1 (run the full suite on `main`), P6 (stop writers from committing and merging).
2. **Soon:** K2 + K3 + C1 (one CI effort: CV-CI-6), K7, K10, C3.
3. **Later:** G1 to G3 (profile, then fix), K4 to K6 (corral), docs W1 to W5.
4. **Your call:** D1, D2, D6, D7.
