# CV-MOVE-7 — Show progress and roll back on Ctrl+C

| Field | Value |
|---|---|
| **Key** | CV-MOVE-7 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | cli, safety |
| **Status** | Done |
| **Source** | `reports/freemove.md` §4, §6.6, §6.9 |
| **Depends on** | CV-MOVE-3, CV-MOVE-4 |
| **Files** | `move.go`, `move_copy.go`, `move_test.go` |

## Problem

**As a** user who moves a large app
**I want** to see how far the copy is and to cancel it safely
**Need to** `progress-and-ctrl-c-rollback`

## Summary

`move` prints numbered steps and, during the copy, one progress line per second (bytes copied of total, percent) based on the size of the target folder. `Ctrl+C` is caught with `signal.NotifyContext`. During the copy it kills robocopy, deletes the partial target, marks the journal `rolledback` and exits with an error. Once the copy is verified the commit phase (rename, junction, registry) ignores `Ctrl+C`, so it cannot stop half way.

## Acceptance criteria

- [x] **AC1** Given a running copy, when one second passes, then a progress line with copied bytes, total bytes and percent is printed.
- [x] **AC2 (failure case)** Given the context is cancelled during the copy, when the copy function returns, then it returns a cancel error, the target folder is removed and the source is unchanged.
- [x] **AC3** Given a cancelled move, when the journal is read, then the record is `rolledback`.
- [x] **AC4** Given the copy is verified, when `Ctrl+C` arrives, then the commit phase finishes (the signal is held until `move` returns).
- [x] **AC-T** A test cancels the context during a copy of a folder with a large file and checks AC2 and AC3 (`go test ./...` passes).

## Out of scope

- A `--quiet` flag.
- Per-file progress.

## Implementation notes (fill in after the work)

- What changed: `copyTree` prints a progress line every `progressEvery` (1 s) from the size of the target folder. `move` uses `signal.NotifyContext(os.Interrupt)`; a cancel kills robocopy (`exec.CommandContext`), `copyVerified` removes the target, the record becomes `rolledback`. After the copy the context is no longer read, so the commit phase runs to the end. `undo` uses the same context for the copy back and restores the junction on cancel.
- How it was verified: `TestMoveCancelRollsBack` (cancels after the first bytes appear; skips if the copy wins the race), `TestProgressPrinted` (skips if the copy is too fast). `go vet ./...` clean.
- Known limits: AC4 (a real Ctrl+C during the commit phase) was not tested by a real signal. Progress is by bytes of the target folder polled once a second, so it is a rough value. The tests can skip on a very fast disk.
- Gaps closed by the test tickets: commit phase ignores a cancel after the copy (CV-MOVE-T7 P5, by an injected cancel, not a real Ctrl+C); the timing-based tests were replaced by hook-based ones.
