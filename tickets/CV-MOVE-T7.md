# CV-MOVE-T7 — Unit tests for: Progress and Ctrl+C rollback (CV-MOVE-7)

| Field | Value |
|---|---|
| **Key** | CV-MOVE-T7 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, windows |
| **Status** | Done |
| **Source** | Test plan for CV-MOVE-7; gaps from the CV-MOVE report "not verified" list |
| **Depends on** | CV-MOVE-7 |
| **Files** | `move_progress_test.go` (tests only); small hooks in `move_copy.go, move.go` where needed |

## Problem

**As a** maintainer who must trust `cleanvibe move` with real app folders
**I want** every case of this feature to have an automated test, good and bad
**Need to** `test-progress-and-ctrl-c-rollback`

## Summary

Unit tests for Progress and Ctrl+C rollback (CV-MOVE-7). Production file(s): move_copy.go, move.go. Each test has the name `TestT7_<id>_<Name>`. Tests use `t.TempDir()`, need no admin rights, and do not depend on timing (hooks replace waits). A test that needs admin calls `t.Skip` with the reason. Hooks added to production code do not change behaviour.

## Acceptance criteria

- [x] **AC1** Every POSITIVE case below has a test that passes.

| ID | Test | Given / When / Then |
|---|---|---|
| P1 | `TestT7_P1_ProgressLineFormat` | Given 512 of 1024 bytes, when progressLine runs, then it shows both sizes and 50%. |
| P2 | `TestT7_P2_ReportProgressOnTick` | Given one tick on an injected channel, when reportProgress runs, then exactly one line is written. |
| P3 | `TestT7_P3_CancelMidCopyRollsBack` | Given the context is cancelled right after robocopy starts (hook), when a cross-volume move runs, then it fails with "cancelled", the target is gone, the source is intact and the record is rolledback. |
| P4 | `TestT7_P4_PreCancelledRollsBack` | Given a context cancelled before the move, when moveCtx runs, then the same result as P3. |
| P5 | `TestT7_P5_CancelDuringCommitIgnored` | Given the context is cancelled after the copy, during verify, when moveCtx runs, then the move completes (junction, done). |
| P6 | `TestT7_P6_UndoCancelRelinks` | Given a cancelled context, when undo copies back, then the junction is restored and the target is intact. |

- [x] **AC2** Every NEGATIVE case below has a test that passes. Each asserts that nothing was lost or changed.

| ID | Test | Given / When / Then |
|---|---|---|
| N1 | `TestT7_N1_PercentCapped` | Given 2000 of 1000 bytes, when progressLine runs, then it shows 100%. |
| N2 | `TestT7_N2_ZeroTotalIs100` | Given total 0, when progressLine runs, then 100%. |
| N3 | `TestT7_N3_NoStuckRecordAfterCancel` | Given a cancelled move, when the journal is read, then no record is in state copying. |
| N4 | `TestT7_N4_CancelErrorIsSentinel` | Given a cancelled context, when copyTree runs, then the error is errCancelled. |
| N5 | `TestT7_N5_ReportProgressStopsOnDone` | Given done is closed, when reportProgress runs, then it returns without writing. |

- [x] **AC3** (failure case) Given a test run 3 times in a row, when `go test -count=3` runs, then no test fails (no flaky test).
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes. The coverage of move_copy.go, move.go is written in the notes.

## Out of scope

- Tests that need admin rights (one skipped test documents this).
- Tests of other areas (clean, scan, apps, orphans).

## Implementation notes (fill in after the work)

- What changed: tests in `move_progress_test.go`; shared helpers in `move_test.go`. Production hooks (no behaviour change): `progressLine` and `reportProgress` extracted from `copyTree`; `startHook`; `undoMoveCtx(ctx, path)` split from `undoMove`.
- How it was verified: `go vet ./...` clean; `go test -count=1 ./...` passes; `go test -count=3 -run Move .` and `-count=3 -run 'TestT[0-9]_'` pass. Coverage (`go test -cover` profile): move_copy.go 96.9%; `progressLine` and `reportProgress` 100%; `undoMoveCtx` 87.5%.
- Known limits: Cancel is tested by cancelling the context through the `startHook` and `verifyFn` hooks, not by sending a real Ctrl+C signal. The old timing-based tests were replaced; none of these tests sleeps or depends on copy speed.
