# Known problems

Collected from the sub-sessions on 2026-12-17. Not committed. Each row says where it was reported.

## Parallel-work scripts (CV-PAR)

| # | Problem | Source |
|---|---|---|
| P1 | `scripts/par/done.ps1` has 5 parse errors in Windows PowerShell 5.1. Use `pwsh`. It was already so before CV-PAR-14. | par-automation-design |
| P2 | `par done` prints a spurious "git commit failed" after a successful commit. | par-automation-design |
| P3 | CV-PAR-15 removed the test for a failed ledger write after the commit. That code path is untested. | par-automation-design |
| P4 | The wave match in `done.ps1` reads the first "wave N" in the approval text. Only `done.ps1` checks the approval. `plan -Note` still rejects the field `approved`. | par-automation-design |
| P5 | The standing-approval flow (`done`, `tick`, `resume` together) has never run in a real wave. | par-automation-design |
| P6 | Writer sessions commit and merge into `main` without approval, against their briefs (CV-PAR-16, -17, -18, -19 and earlier CV-APPS-8, CV-PAR-1, -4, -5, -8, -10, CV-MOVE-17). Suggested fix: a guard in `par check` or a hook that blocks `git commit` and `git merge` in writer worktrees. | par-automation-design |
| P7 | CV-PAR-16: the stale-lock replacement is not atomic. The lock was not tested against a real `go test`. | t-cv-par-16 |
| P8 | CV-PAR-17: `par.ps1` has no `tick` entry, because it is not in the ticket's Files. | t-cv-par-17 |
| P9 | `par check` and `verify.ps1` have no `-SelfTest`. | coordinator |
| P10 | `check.ps1` runs `gofmt -l .`, which scans `.claude\worktrees`. The `qa-test-select` session waits for approval to fix it. The 5x flaky run is not done. | qa-test-select |
| P11 | Commit messages of sessions show a CRLF warning for `.ps1` files (LF to CRLF). | coordinator |
| P12 | Some worktree folders show every file as deleted in `git status` (for example `t-cv-par-13-17ae55`, `t-cv-par-15-427221`). Check the folders before you trust a "dirty" state. | coordinator |

## Go code

| # | Problem | Source |
|---|---|---|
| G1 | Scan speed: `clDetectItems` takes 3.6 s against a bare walk of 0.43 s. `clDenied` reads about 15 environment variables per file (27 us, 89 allocations per call). Fix: build the protected-path list once per run. | spike-cv-scan-1 |
| G2 | The scan walks are single-threaded `filepath.WalkDir` (`util.go` `dirSize`, `clean.go` `clDetectItems`, `orphans.go`). A size cache is about 10x faster. A worker pool is about 2.5x faster over many folders. Draft ticket is `CV-SCAN-4` on branch `claude/spike-cv-scan-1-04fb1b` (not merged). | spike-cv-scan-1 |
| G3 | The benchmark numbers vary up to 2x between runs. "Cold" runs were not cold. Defender noise was not excluded. Profile with `go test -cpuprofile` before the pool. | spike-cv-scan-1 |
| G4 | `TestClean_E2ELockContention` is flaky under load. Cause not confirmed. | earlier sessions |
| G5 | `CV-GO-10` is marked Done (`6b7c76c`), but its 80 s test limit (AC2) is not proven. Parallel runs took 105 to 172 s. | audit-go-10 |
| G6 | `doctor` exits 1 for a kept backup (question from CV-MOVE-17). | audit-move-17 |
| G7 | `CV-CORRAL-2`: `--heal` is not built. There is no "move everything" mode. Moves are rename-only, so one locked item rolls back the whole run. `move` and `undo` now also repair crashed corrals. No full suite ran on `main` after the last merge (`7958790`). | audit-corral-2 |
| G8 | `corral --scan` is not checked on real data. This machine has no `D:` drive, no `roots.txt` and no default app folders. Downloads gave "no root dump found". | coordinator |
| G9 | `CV-CORRAL-3` needs decision D2 before it can start. | audit-plan |

## Tests and CI

| # | Problem | Source |
|---|---|---|
| C1 | `CV-CI-6` (branch `claude/agitated-chatterjee-14e6a0`, `e3c95ac`) is not merged. It needs your elevated `scripts/twovol.ps1` run and one CI run. | audit-cv-ci-6 |
| C2 | `.github/workflows/ci.yml` has never run on GitHub. | earlier sessions |
| C3 | A stale `TestMove...` entry is in the real `moves.json`. Do not edit it without approval. | earlier sessions |

## Decisions still open

- `CV-DOC-5`: license choice (D1) and D3 to D9.
- `CV-CORRAL-3`: decision D2.
- Not started: `CV-GO-7`, `-8`, `-9`, `CV-CORRAL-3`.
- Tickets to write: the 5.1 parse error (P1), the spurious message (P2), the writer-merge guard (P6).

## Housekeeping

- The main checkout has changes from other sessions: `tickets/CV-MOVE-3.md` (modified) and `full11.txt` (untracked).
- Empty leftover folders in `.claude\worktrees`: `wonderful-khorana-53ce99`, `fervent-cerf-1ed439`. Delete them when no shell is open in them.
- The planning session (`audit-plan`) and the merge session are far over their context limit. Use `/handoff`.
