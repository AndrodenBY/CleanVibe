# CV-MOVE-4 — Add a move journal, the `undo` command and recovery of half-finished moves

| Field | Value |
|---|---|
| **Key** | CV-MOVE-4 |
| **Type** | Story |
| **Priority** | High |
| **Component** | move |
| **Labels** | safety, windows, cli, data-integrity |
| **Status** | Done |
| **Source** | `reports/freemove.md` §7; `reports/steammover.md` §6.4–6.5 |
| **Depends on** | CV-MOVE-3 |
| **Files** | `move.go`, `move_journal.go`, `move_reg.go`, `main.go` (one `case`, one usage line), `move_test.go` |

## Problem

**As a** user whose move crashed, or who wants the app back on the old drive
**I want** every move recorded step by step, with a command to undo it and to repair a crashed move
**Need to** `move-journal-undo-recover`

## Summary

`move` writes `%LOCALAPPDATA%\cleanvibe\moves.json` (atomic write) with the state `copying`, `copied`, `renamed`, `linked`, `done`; the final states are `undone` and `rolledback`. It also stores the old `InstallLocation` values (hive, key, value). `cleanvibe undo <path>` removes the junction, copies the app back (same copy and verify code, free-space check first), restores the registry, removes the target and marks `undone`. If copying back fails, the junction is restored. `cleanvibe undo` with no argument and every `move` first repair unfinished records: `copying`/`copied` delete the target; `renamed` renames the backup back; `linked` finishes the cleanup.

## Acceptance criteria

- [x] **AC1** Given a finished move, when `undo <src>` runs, then `src` is a real folder again with the same file list and sizes, the junction and `dst` are gone and the record is `undone`.
- [x] **AC2** Given the old `InstallLocation` was changed by the move, when `undo` runs, then the original value is written back.
- [x] **AC3 (failure case)** Given a journal record in state `renamed` (crash before the junction), when recovery runs, then `<src>.cleanvibe-old` is renamed to `src`, the target is deleted and the record is `rolledback`.
- [x] **AC4** Given a record in state `copying`, when recovery runs, then the partial target is deleted and `src` is unchanged. Given state `linked`, recovery finishes the cleanup and marks `done`.
- [ ] **AC5 (failure case)** Given `undo` for a path with no `done` record, or a `src` that is not a junction, or too little space on the source drive, or a running process under `dst`, then it fails with a clear message and changes nothing.
- [x] **AC-T** Tests cover AC1–AC5 with a temp journal path and a temp registry key (`go test ./...` passes).

## Out of scope

- A separate `moves` list command (`undo` with no argument prints the records instead).
- `--keep-backup` and `commit`.
- Journal file locking between two parallel `cleanvibe` processes.

## Implementation notes (fill in after the work)

- What changed: New `move_journal.go` (record, atomic save with fsync, `recoverMoves`, `rollback`, `undo`), `move_reg.go` (find, set and restore `InstallLocation`), `undoMove` in `move.go`, `case "undo"` and a usage line in `main.go`. The record keeps the PID, so recovery skips a move that a live process still runs. `move` runs recovery first. `undo` with no argument recovers and lists records.
- How it was verified: `TestMoveSameVolumeAndUndo`, `TestMoveCrossVolumeAndUndo` (tree compare, registry restore through a temp HKCU key), `TestRecoverStates` (copying, renamed, linked), `TestRecoverSameVolume`, `TestUndoRefusals` (no record, not a junction, no space). `go vet ./...` clean.
- Known limits: AC5 case "running process under dst" is not tested (the same `checkNotRunning` code is covered in CV-MOVE-2). Journal has no file lock: two parallel `move` runs can lose a record update. Registry restore needs the same rights as the update (HKLM needs admin).
- Gaps closed by the test tickets: undo refusal while a process runs in the target is tested (CV-MOVE-T2 N6).
