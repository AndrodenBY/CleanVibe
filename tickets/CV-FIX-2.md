# CV-FIX-2 — Finish or roll back a move that crashed before "linked" was saved

| Field | Value |
|---|---|
| **Key** | CV-FIX-2 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | move |
| **Labels** | safety, recovery, journal |
| **Status** | Done |
| **Source** | `e2e-finding.md` (CV-E2E-4, `e2e_crash_test.go` `KNOWN GAP` cases) |
| **Depends on** | CV-FIX-1 |
| **Files** | `move_journal.go`, `move_recover.go`, `move_recover_test.go`, `move_journal_test.go`, `e2e_crash_test.go` |

## Problem

**As a** user whose PC crashed in the middle of `move`
**I want** `cleanvibe undo` to repair the move on its own
**Need to** `recover-junction-before-linked`

## Summary

A crash after the junction is made but before the journal state `linked` is saved leaves state `copying` (same drive) or `renamed` (copy path) and a junction at the source. Root cause: `recoverMoves` finished only state `linked`, and `rollback` stopped on a junction and asked for `undo <path>`, which needs state `done`. The record stayed open for ever, the registry kept the old path and the `.cleanvibe-old` backup stayed. Now `recoverMoves` calls `finishMove` when the source is a junction that points at the existing target (state `linked`, `renamed`, or `copying` on the same drive). Otherwise `rollback` removes the junction link only (never its contents) and restores the folder, but only when the data to restore exists. If it does not exist, nothing changes and the record stays open. `junctionTo` reads the junction target (`move_recover.go`). Out of scope: states before the junction exists.

## Acceptance criteria

- [x] **AC1** Given a same-drive move that crashed with a junction to the target and state `copying`, when `undo` recovers, then the move is `done` and the junction stays.
- [x] **AC2** Given a copy move with a junction to the target and state `renamed`, when `undo` recovers, then the move is `done` and `.cleanvibe-old` is removed.
- [x] **AC3** (failure case) Given a junction that points to another folder, when `undo` recovers, then the junction is removed, the folder is restored, the other folder is untouched, and the state is `rolledback`.
- [x] **AC4** (failure case) Given a copy move whose junction target is missing, when `undo` recovers, then the folder is restored from the backup and the state is `rolledback`.
- [x] **AC5** (failure case) Given a same-drive junction whose target is missing, when `undo` recovers, then nothing is deleted and the record stays open.
- [x] **AC-T** `TestFix2_*` in `move_recover_test.go` cover AC1–AC5. The e2e `before-linked` cases assert the fixed behaviour (`go test ./...` passes).

## Out of scope

- A user-made junction at the source before the move.

## Implementation notes (fill in after the work)

- What changed: see Summary. `TestT4_N13` changed: it asserted the old stuck state.
- How it was verified: unit tests, e2e crash test with the built binary, full test run.
- Known limits: a same-drive junction with a missing target needs a manual fix.
