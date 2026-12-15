# CV-E2E-4 — Test crash recovery of a real move

| Field | Value |
|---|---|
| **Key** | CV-E2E-4 |
| **Type** | Task |
| **Priority** | Highest |
| **Component** | move |
| **Labels** | tests, safety, windows, e2e, crash |
| **Status** | Done (one known gap found, see AC5) |
| **Source** | Lead brief |
| **Depends on** | CV-E2E-1 |
| **Files** | `e2e_crash_test.go`, `move_testhook.go`, `move_journal.go` (one line) |

## Problem

**As a** user whose PC loses power during `cleanvibe move`
**I want** `cleanvibe undo` (no argument) to leave my app either fully moved or fully restored
**Need to** `e2e-crash-recovery`

## Summary

The hook `CLEANVIBE_CRASH_AT=before-<state>|after-<state>` makes the binary call `os.Exit(3)` at a journal step.
`record.set` calls `crashAt` once, before and after each journal write.
The hook is compiled in always. The cost is one `os.Getenv` per journal write. It does nothing when the variable is unset.
It is safe: a user must set the variable by hand to trigger it.
The test crashes the real binary at each step (copy path: copied, renamed, linked, done. Same-drive path: linked, done).
Then it runs `cleanvibe undo` and checks the result.

## Acceptance criteria

- [x] **AC1** Given a crash at any step, when the move runs, then the exit code is 3 (the hook fired).
- [x] **AC2** Given a crash before the junction exists (`before-copied` … `after-renamed`), when `undo` runs with no argument, then the source is a plain folder with the original hash, the target and `.cleanvibe-old` are gone, and InstallLocation is the old path.
- [x] **AC3** Given a crash after the junction exists and state `linked` or `done`, when `undo` runs, then the source is a junction, the target has the original hash, the fake app runs from the old path, InstallLocation is the new path, the backup is gone and the journal is `done`.
- [x] **AC4** In every case the source is either a plain folder or a working junction. The data hash always equals the original.
- [x] **AC5** (known gap, test logs `KNOWN GAP`) Given a crash after the junction is made but before the `linked` state is saved (`before-linked`), when `undo` runs, then recovery refuses ("is a junction, use undo") because `rollback` stops on a junction. Data is safe and the app works. But the registry still has the old path, the journal stays `renamed` or `copying` forever, and (copy path) `.cleanvibe-old` stays. `undo <path>` cannot fix it because it needs state `done`. The test only checks AC4 for this step.
- [x] **AC-T** `go test ./...` covers AC1–AC5.

## Out of scope

- Fix for AC5 (production code in `move_journal.go`, owner: move). Suggested fix: in `recoverMoves`, treat a junction with state `copying`/`renamed` like `linked` and call `finishMove`.
- Crash in the middle of the copy or of `undo <path>`.

## Implementation notes (fill in after the work)

- What changed: `move_testhook.go` (new), one line in `record.set`, `e2e_crash_test.go`.
- How verified: `go vet ./... && go test -count=1 ./...`.
- Known limits: AC5 gap. Steps are limited to journal writes.
