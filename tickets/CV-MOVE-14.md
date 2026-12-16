# CV-MOVE-14 — Single-instance lock for move, undo and recovery

| Field | Value |
|---|---|
| **Key** | CV-MOVE-14 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | move |
| **Labels** | safety, windows, journal |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | new `move_lock.go`, `move.go`, `move_journal.go`, tests, `docs/move.md` |

## Problem

**As a** user who runs two CleanVibe commands at once, or a scheduled task during a move
**I want** a second run to stop at once with a clear message instead of racing the first
**Need to** `single-instance-lock`

## Summary

No lock exists. `save()` is load-modify-write (`move_journal.go:80-113`), so two processes can lose a record, and recovery relies on a PID check (`move_journal.go:190`) that PID reuse can fool. Take an exclusive `LockFileEx` on `cleanvibe.lock` next to the journal (path from `journalPath`, so tests stay isolated) at the start of `move`, `undo` and `recoverMoves`. Release on exit; Windows frees it if the process dies. If the lock is held, print "another cleanvibe move or undo is running" and exit non-zero. Keep the PID check as a second guard. Read-only commands (`apps`, `orphans`, `clean` scan) take no lock.

## Acceptance criteria

- [x] **AC1** Given no other run, when `move` starts, then it takes the lock and releases it on every exit path.
- [x] **AC2** Given a second process while the first holds the lock, then the second exits with the message and does not read or write the journal.
- [x] **AC3** Given the first process was killed, then the next run gets the lock and recovers the record.
- [x] **AC4** (negative) Given `apps` or `orphans` running during a move, then they are not blocked.
- [x] **AC-T** Test with two child processes (helper in `e2e_helpers_test.go`): one holds the lock via a test hook, the other must fail. Positive and negative per AC.

## Out of scope

- A per-app lock. A machine-wide lock across users.

## Implementation notes (fill in after the work)

- What changed: new `move_lock.go` (`acquireLock`, re-entrant per process, path = `cleanvibe.lock` next to `journalPath()`). Called in `moveCtx`, `undoMoveCtx`, `undo`, `recoverMoves`. Busy lock returns "another cleanvibe move or undo is running" (exit 1). Test hook `CLEANVIBE_HOLD_AT=<step>` added to `move_testhook.go` (crashtest build only). Docs in `docs/move.md`. If the lock file cannot be created, the error starts with "cannot write journal" (keeps the existing journal-not-writable test valid).
- How it was verified: `move_lock_test.go` (unit: path, held/released/nested, release after error paths; e2e with two child processes: contention for move and undo, journal unchanged, apps/orphans not blocked, kill then recovery, normal run frees the lock). `go vet`, `go test -short`, full `go test`.
- Known limits: lock is per journal folder, not machine-wide. The nested no-op uses a process global, fine because the CLI is single-threaded for moves.
