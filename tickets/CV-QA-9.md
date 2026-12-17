# CV-QA-9 — Find and fix the flaky TestClean_E2ELockContention

| Field | Value |
|---|---|
| **Key** | CV-QA-9 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, flaky |
| **Status** | To Do |
| **Source** | `docs/audit-7958790-triage.md` (corrections 8 and 9, Wave B item 4); `docs/guide/05-known-problems.md` C2; `docs/guide/04-improvements.md` T3 |
| **Depends on** | none |
| **Files** | `clean_lock_test.go`, `e2e_helpers_test.go` |
| **Wave** | |

## Problem

**As a** maintainer running `scripts/check.ps1`
**I want** `TestClean_E2ELockContention` to pass every time under load
**Need to** `lock-contention-deterministic`

## Summary

The test starts a child `move` that holds the lock at `after-copied` for 5 minutes (`CLEANVIBE_HOLD_AT`, `move_testhook.go:36`). It then waits with `e.waitState("copied")`, which gives up after 200 x 50 ms = 10 s (`e2e_helpers_test.go:317`). Under `-race` and CPU load the child (start, recover, preflight, robocopy copy) can plausibly take longer. The cause is not proven.

Steps:
1. Measure. Log how long the child takes to reach `copied` in `go test -race -count=20 -run TestClean_E2ELockContention`, with and without load (for example a parallel `go test ./...`).
2. If the time comes near 10 s, make the `waitState` ceiling longer (for example 60 s) and fail fast if the child process exits early, with its output.
3. If the time is far below 10 s, find where the failure comes from (which assertion, which command) and fix that.

Do not set `CLEANVIBE_HOME` in `TestMain`: it overrides the per-test `LOCALAPPDATA` journal (`move_journal.go:55`) and breaks every E2E test. The real-journal guard already exists (`journal_guard_test.go`).

## Acceptance criteria

- [ ] **AC1** Given the measurement from step 1, then the implementation notes record the times and the confirmed cause.
- [ ] **AC2** Given `go test -race -count=25 -run TestClean_E2ELockContention ./...` with a parallel `go test ./...` load, then all 25 runs pass.
- [ ] **AC3** (failure case) Given the holder child exits before it reaches `copied`, then the test fails at once with the child's output, not after the full wait.
- [ ] **AC-T** AC2 run is recorded; `go test ./...` passes.

## Out of scope

- Removing the stale `TestMove...` entry from the real `moves.json` (needs the user's manual approval).
- Moving tests to other packages (C4).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
