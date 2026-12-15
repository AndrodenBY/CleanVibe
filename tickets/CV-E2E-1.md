# CV-E2E-1 — Test a real end-to-end move with the built binary

| Field | Value |
|---|---|
| **Key** | CV-E2E-1 |
| **Type** | Task |
| **Priority** | Highest |
| **Component** | move |
| **Labels** | tests, safety, windows, e2e |
| **Status** | Done |
| **Source** | Lead brief: no test ran a real move |
| **Depends on** | none |
| **Files** | `e2e_helpers_test.go`, `e2e_move_test.go`, `move_testhook.go`, `move_journal.go` (one line) |

## Problem

**As a** maintainer of CleanVibe
**I want** a test that runs the real `cleanvibe.exe move` on a real app
**Need to** `e2e-move-with-real-binary`

## Summary

The test compiles `cleanvibe.exe` and a tiny fake app with `go build` into a temp folder.
The fake app has a data file and a nested folder. The test runs `cleanvibe move` as a child process.
It then runs the fake app from the OLD path (through the junction).
The test machine has one fixed drive, so a hook forces the copy path (`CLEANVIBE_FORCE_COPY=1`, see `move_testhook.go`).
The test uses a temp journal (fake `LOCALAPPDATA`) and a temp HKCU uninstall key. It needs no admin rights.
Out of scope: undo (CV-E2E-2), refusals (CV-E2E-3), crashes (CV-E2E-4).

## Acceptance criteria

- [x] **AC1** Given an app folder with an exe, a data file and a nested folder, when `cleanvibe move` runs, then the exit code is 0 and the old path is a junction.
- [x] **AC2** Given a finished move, when the fake app runs from the old path, then it prints its data files.
- [x] **AC3** Given a registry entry with InstallLocation = old path, when the move finishes, then InstallLocation = new path.
- [x] **AC4** Given a finished move, then the journal has one record in state `done` and `.cleanvibe-old` does not exist.
- [x] **AC5** Given a finished move, then the tree at the new path has the same hash as the original tree.
- [x] **AC6** (failure case) Given a path that is already a junction, when `move` runs again, then it exits with an error, creates no target and changes nothing.
- [x] **AC7** (failure case) Given an unrelated registry entry, when another folder moves, then that entry is unchanged.
- [x] **AC-T** `go test ./...` covers AC1–AC7.

## Out of scope

- Moves between two real drives. The test box has one drive. The copy path runs on one drive by hook.

## Implementation notes (fill in after the work)

- What changed: new test files. New `move_testhook.go` (env hooks `CLEANVIBE_FORCE_COPY`, `CLEANVIBE_FAKE_FREE`, `CLEANVIBE_CRASH_AT`). One line in `record.set` calls `crashAt`.
- Hook cost and safety: one `os.Getenv` per journal write and per start. With no variable set, nothing changes. A user would need to set the variable by hand to trigger a hook.
- How verified: `go vet ./... && go test -count=1 ./...`.
- Known limits: copy path on one drive only.
