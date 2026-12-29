# Known problems

State: `main` at `82c8eec`, 2026-12-28. The first version described `7958790` (2026-12-17). `docs/audit-7958790-triage.md` and `docs/audit-2026-12-18.md` hold the audits in between. This page merges `docs/known-problems.md` (collected from sub-sessions), the open points of `docs/audit-plan.md`, the limits in `README.md`, and checks made while writing this guide.

Severity: **High** can lose data or hides a safety claim. **Medium** wrong result or blocked work. **Low** cost or comfort.
Status: **Open**, **Open (verified)** (I checked it in the code or the repo on 2026-12-17), **Reported** (from a session, not re-checked), **Fixed** / **Mitigated** (closed or reduced; the row names the ticket).

## 1. Product and safety

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| K1 | High | **No full test run on `main` after merge `7958790`** (CORRAL-2 into main). Nobody knows if `main` is green. | **Fixed**: full `go test -count=1 ./...` passed on the merged Wave A + B tree (254–405 s per run) | G7 |
| K2 | Medium | **Recycle quota: real shell behaviour.** | **Fixed** (CV-CLEAN-12 via CV-CI-6): with a 1 MB quota the shell deleted a 5 MB file permanently with no error and no prompt (bin stayed at 0 bytes). The guard skips such files. | CV-CLEAN-12 |
| K3 | Medium | **Real two-volume test.** | **Fixed** (CV-CI-6): `scripts/twovol.ps1` run elevated on a VHDX, all 6 tests pass. CI has the step, but the checked CI runs did not reach it (C1). | C1, audit A3 |
| K4 | Medium | **`corral` aborts the whole run on one locked item.** Moves are rename-only, so one locked file rolls everything back. No "move everything" mode. | Reported. CV-CORRAL-4: the error now names the process that holds the item (`held by: [PID] name`). The abort stays. | G7 |
| K5 | Medium | **`corral --scan` was never checked on real data.** This machine has no `D:` drive, no `roots.txt`, no default app folders. Downloads gave "no root dump found". | Reported | G8 |
| K6 | Medium | **`corral --heal` is not built.** | **Fixed** (CV-CORRAL-3): `corral --heal` changes shortcuts and uninstall entries. App Paths keys and services are only listed. | CORRAL-3 |
| K7 | Low | **`doctor` exits 1 for a backup you kept on purpose** (`move --keep-backup`). | **Fixed** (Wave A, CV-MOVE-17): diagnosis `KEPT_BACKUP`, not counted as a problem | G6, MOVE-17 |
| K8 | Medium | **`CLOBBERED_BY_UPDATER` has no tool to resolve it.** `doctor` finds it, `undo` refuses, the user fixes by hand. | **Fixed** (CV-MOVE-23): `doctor --resolve <src> --keep-c\|--re-move [--yes]` | README, move.md |
| K9 | Low | **A stale `TestMove...` entry sits in the real `moves.json`.** Do not edit it without approval. | Reported | C3 |
| K10 | Medium | **`move` has no dry run.** `clean`, `orphans --clean`, `corral` have one. | **Fixed** (CV-MOVE-22): `move --dry-run`, flags in any position | this guide |
| K11 | High | **A crash during `undo` could lose the only full copy.** | **Fixed** (CV-MOVE-25): the journal records which copy is the real one | CV-MOVE-25 |
| K12 | Medium | **The deny list protects some folders, not their content.** A rule for something inside `Documents` works. Moved user folders and other profiles are not covered. | **Mitigated** (CV-CLEAN-23): a pattern that names every child is refused, and `.ssh` is protected as a tree. The README describes the rest. | audit C3 |
| K13 | Low | **`undo` and `doctor --resolve` do not resolve 8.3 names.** For `C:\PROGRA~1\App` they say "no finished move recorded". Type the long path. | Open (verified) | audit M10 |

### Inherent limits (not bugs, but users must know)

| # | Limit | Where documented |
|---|---|---|
| L1 | Windows only. No Linux or macOS build. | README |
| L2 | `move` does not carry hard links (they become full copies) or edit service paths. | `docs/move.md` |
| L3 | `move` verifies names, sizes, mtimes and data stream sizes. It compares the content (SHA-256) only with `move --verify-hash` (CV-MOVE-24). The flag is off by default, because it reads all the data twice. | README, move.md |
| L4 | Apps that check their own real path, services started before the drive is ready, updaters that replace the junction, and tools that follow junctions can misbehave after a move. | `docs/move.md` |
| L5 | `orphans`, `detected` folders, corral clustering are **heuristics**. They can be wrong. Read before you delete. | README, corral.md |
| L6 | Rules always delete (no Recycle Bin). `clean --recycle` covers `detected` folders only. `orphans --clean` always uses the Recycle Bin. | README |
| L7 | `--reclaim` empties a locked log-like file but keeps it. `--on-reboot` needs admin and acts at next restart. It does not queue a file when other accounts can change a folder above it. | README, rules.md |
| L8 | Admin rules (Windows Temp, Windows Update, system dumps) are skipped in a normal terminal. | README |
| L9 | Creation-time grouping in corral can group unrelated items. A root owned by one registry entry is skipped only when no subfolder is an app folder (CV-CORRAL-4). Then a real spill into it is not reported. In a scanned owned root, the owner claims every loose item without an MSI path. | corral.md |
| L10 | No installer. | README |
| L11 | `undo`, `corral --heal` and `corral --undo` have no dry run. | README |

## 2. Performance

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| G1 | Medium | **Scan speed.** `clDetectItems` took 3.6 s against a 0.43 s bare walk. A full scan took 83 s. | **Fixed** (CV-CLEAN-17, CV-SCAN-4, CV-SCAN-5): the deny list is built once, and the dry walks are parallel. A full `scan` took 30.5 s (median of three runs). | spike-cv-scan-1, CV-SCAN-5 |
| G2 | Medium | **Single-threaded walks** (`dirSize` in `util.go`, `clDetectItems`, `orphans.go`). A size cache is about 10x faster, a worker pool about 2.5x. | **Fixed** (CV-SCAN-4): `dirSizes` sizes each folder once in a pool of 8 for apps, inspect, recent, on-c and orphans home; CV-SCAN-5: the dry walks of `scan` and `clean` split at every folder, also inside one huge folder. Still serial: the delete walk, `dirSize` of one folder (used by `move`) and the fact walk of `orphans`. | spike-cv-scan-1 |
| G3 | Low | **The numbers are noisy.** Up to 2x between runs. "Cold" runs were not cold. Defender not excluded. Profile before building a pool. | Reported | spike-cv-scan-1 |
| G5 | Medium | **CV-GO-10 is Done but its goal is not proven.** AC2 wants 80 s or less for `TestCLI_RunsOnThisMachine`. Parallel runs took 105 to 172 s before CV-SCAN-5. `docs/testing.md` still says full suite about 250 s. | Reported | audit-go-10 |
| G6 | Low | **`report` takes minutes** (133 s in a run of 2026-12-28). It measures the folders of `scan`, `apps --on-c` and `orphans` one part after the other. | Open (verified) | CV-APPS-17 |

## 3. Tests and CI

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| C1 | Medium | **CI fails on GitHub.** `ci.yml` runs since 2026-12-24. All 7 runs until 2026-12-28 failed. Two checked runs of 2026-12-24 failed in `staticcheck`. The run for `82c8eec` failed in `go test` on `windows-latest`. Some of its errors show the 8.3 path `RUNNER~1` of the Temp folder. The other causes are not analysed. CI has no race run and no flaky run. | Open (verified) | GitHub run list |
| C2 | Medium | **`TestClean_E2ELockContention` is flaky under load.** Cause not confirmed. | **Mitigated** (CV-QA-9): not reproduced in 90 runs (max wait 2.77 s of 10 s). The test now fails at once with the holder output if the child exits. Open candidate: the test reads `moves.json` without delete sharing. | G4 |
| C3 | Medium | **`scripts/check.ps1` runs `gofmt -l .`** and scans `.claude\worktrees`. A repo with worktrees gives false failures. The `qa-test-select` session waits for approval to fix it. | **Fixed** (Wave A, CV-QA-4): `gofmt -l` on `git ls-files *.go` only | P10 |
| C4 | Low | **Most tests are in one package, with global hooks** swapped by `isolate()`. `t.Parallel` is not possible for them. CV-QA-6 was marked Won't do. CV-GO-8 moved four of the hooks to `safefs.Opts`. | Open (verified) | audit A2 |
| C5 | Low | **Stale ticket statuses.** CV-CLEAN-T1 and CV-MOVE-T3 were "In Review", but their tests exist. | **Fixed**: both are Done | tickets |

## 4. Parallel-work scripts (process system)

| # | Sev | Problem | Status | Source |
|---|---|---|---|---|
| P1 | Medium | `scripts/par/done.ps1` has **5 parse errors in Windows PowerShell 5.1**. Use `pwsh`. Already so before CV-PAR-14. | **Fixed** (Wave A, CV-PAR-12): em dashes replaced; `par.ps1 -SelfTest` now parse-checks in 5.1 | par-automation-design |
| P2 | Low | `par done` prints a **spurious "git commit failed"** after a successful commit. | Not reproduced (CV-PAR-20). The message now shows the exit code. Likely cause, not proven: two `par done` runs at the same time. | par-automation-design |
| P3 | Low | CV-PAR-15 removed the test for a **failed ledger write after the commit**. That path is untested. | Reported | par-automation-design |
| P4 | Low | The wave match in `done.ps1` reads the **first "wave N"** in the approval text. Only `done.ps1` checks the approval. `plan -Note` still rejects the field `approved`. | Reported | par-automation-design |
| P5 | Medium | The **standing-approval flow** (`done`, `tick`, `resume` together) has never run in a real wave. | Reported | par-automation-design |
| P6 | **High** | **Writer sessions commit and merge into `main` without approval**, against their briefs (CV-PAR-16, -17, -18, -19, and earlier CV-APPS-8, CV-PAR-1, -4, -5, -8, -10, CV-MOVE-17). This also breaks your global rule "no commit without approval". Suggested fix: a guard in `par check`, or a hook that blocks `git commit` and `git merge` in writer worktrees. No ticket yet. | **Fixed** (CV-PAR-20): Claude Code PreToolUse hook plus Git hooks (`pre-commit`, `pre-merge-commit`, `reference-transaction`), installed 2026-12-17. A test commit from a temp worktree was blocked. | par-automation-design |
| P7 | Low | CV-PAR-16: **stale-lock replacement is not atomic.** The lock was not tested against a real `go test`. | Reported | t-cv-par-16 |
| P8 | Low | CV-PAR-17: **`par.ps1` has no `tick` entry**, because it is not in the ticket's Files. | Not a problem: the dispatcher finds `tick` by itself (`par.ps1` self-test checks it) | t-cv-par-17 |
| P9 | Low | `par check` has **no `-SelfTest`**. `verify.ps1` has one now. | Open (verified) | coordinator |
| P10 | Low | **CRLF warning** on `.ps1` files (LF to CRLF) in session commits. | Reported | coordinator |
| P11 | Low | **Some worktree folders show every file as deleted** in `git status` (for example `t-cv-par-13-17ae55`, `t-cv-par-15-427221`). Check the folder before you trust a "dirty" state. | Reported | coordinator |
| P12 | Low | **CV-PAR-6**: `par.ps1 plan -SelfTest` ran the dispatcher self-test, not the plan self-test. | **Fixed** (CV-PAR-6) | CV-PAR-6 |

## 5. Documentation

| # | Problem | Status |
|---|---|---|
| W1 | README said CleanVibe "does five jobs", then listed nine commands, and had no `corral` section. | **Fixed** (CV-DOC-6) |
| W2 | `tickets/README.md` owner table names only MOVE, CLEAN/SCAN, APPS/ORPH. Areas CORRAL, GO, QA, CI, PAR, DOC, E2E exist. Its note "Do not commit" conflicts with `par done` auto-commit. | Verified |
| W3 | `docs/testing.md` Corral row says "`corral --scan`" only. CORRAL-2 and CORRAL-3 added more commands. | Open (verified) |
| W4 | `docs/audit-plan.md` says "plan only. No production code changed" and cites commit `29385b7`. Much of it is now built. Treat it as history. | Verified |
| W5 | `docs/known-problems.md` says D3 to D9 are open. The audit plan shows D3, D4, D5, D8 were implemented with the recommended default. | Verified |
| W6 | `docs/known-problems.md` and `docs/guide/` are untracked (uncommitted). | **Fixed**: tracked since `8c61799` |
| W7 | `main.go` usage text did not list `version`. | **Fixed** (CV-DOC-6) |
| W8 | `docs/known-problems.md` (the source page) still lists K7, C3, P1 and the others above as open. | Open |

## 6. Open decisions that block work

| Decision | Blocks |
|---|---|
| D1 license choice | Decided: Apache 2.0 (CV-DOC-5) |
| D2 (registry rewriting policy) | Decided: opt-in `corral --heal` (CV-CORRAL-3) |
| D6 full `internal/mover` split | CV-GO-9 (optional, not started) |
| D7 CI second drive or VHDX | Decided: a second drive when the runner has one, else a VHDX (CV-CI-6) |

## 7. Housekeeping

- `full11.txt` (empty) was removed after `8c61799`.
- All Wave A and Wave B worktrees and every `claude/*` branch were removed. CV-CI-6 and the CV-SCAN-4 spike were merged into main first.
- The writer-guard Git hooks are installed in `.git/hooks` (P6). A new clone needs `par install-hooks` once.

## 8. Quick triage

1. **Now:** C1 (make the CI run pass).
2. **Soon:** the shared-HKCU flake in `TestMove_T4_N22_RegistryNonMatchingIgnored`, W8.
3. **Later:** K4 and K5 (corral), K13, docs W2 to W5.
4. **Your call:** D6.
