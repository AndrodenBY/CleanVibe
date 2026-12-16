# CV-MOVE-15 — Harden journal I/O

| Field | Value |
|---|---|
| **Key** | CV-MOVE-15 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | safety, journal, windows |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-MOVE-14 |
| **Files** | `move_journal.go`, `move_journal_test.go`, `docs/move.md` |

## Problem

**As a** user whose PC loses power during a move
**I want** the journal to survive power loss and a damaged file
**Need to** `journal-hardening`

## Summary

The write is already temp, `Sync`, rename (`move_journal.go:99-112`). Remaining gaps: (1) fixed `moves.json.tmp` name; use a unique name (`CreateTemp` in the same folder). (2) Use `MoveFileEx` with `MOVEFILE_REPLACE_EXISTING|MOVEFILE_WRITE_THROUGH` instead of `os.Rename`. (3) Keep `moves.json.bak` (copy of the last good file); when `moves.json` is empty or invalid, `loadJournal` falls back to the `.bak` and says so, instead of blocking every move (`move.go:87`). (4) Remove stale `.tmp` files on start. The lock from CV-MOVE-14 removes the read-modify-write race.

## Acceptance criteria

- [x] **AC1** Given a normal save, then `moves.json` is valid and a `.bak` holds the previous version.
- [x] **AC2** Given a 0-byte or truncated `moves.json` and a valid `.bak`, then the journal loads from `.bak` with a warning and recovery works.
- [x] **AC3** (failure case) Given both files invalid, then `move` refuses with a clear message and does not overwrite either file.
- [x] **AC4** Given a leftover `.tmp` from a crash, then it is ignored or removed and never read as the journal.
- [x] **AC-T** Tests for AC1-AC4. The crash E2E tests (`e2e_crash_test.go`) still pass.

## Out of scope

- Encrypting or signing the journal.

## Additional acceptance criteria (doc recheck, user approved)

Shared writer: export the atomic write-sync-replace helper (`WriteJSONAtomic(path, data)`) with `f.Sync()`, a `.bak` previous-generation copy, and a bounded antivirus-lock retry on `MoveFileExW(..., MOVEFILE_REPLACE_EXISTING)` (5 attempts over about 150 ms on `ERROR_ACCESS_DENIED` / `ERROR_SHARING_VIOLATION`). Both `moves.json` and `corrals.json` (CV-CORRAL-2) use this one helper.

- [x] **AC5** Given `MoveFileExW` returns a transient `ERROR_ACCESS_DENIED` twice from an antivirus scan hook, then the bounded retry succeeds on attempt 3 and leaves no `.tmp` file behind.
- [x] **AC6** (failure case) Given the replace fails on all 5 attempts, then the old file is untouched, the `.tmp` file is removed and the error is returned.

## Implementation notes (fill in after the work)

- What changed: `move_journal.go` has the exported `WriteJSONAtomic(path, data)` (unique `CreateTemp` file, `Sync`, `.bak` of the last valid file, `MoveFileEx` REPLACE_EXISTING|WRITE_THROUGH, 5 tries ~35 ms apart on ACCESS_DENIED/SHARING_VIOLATION, tmp removed on failure, stale tmp older than 1 min removed). `record.save` uses it. `loadJournal` falls back to `.bak` with a warning, and errors when both are damaged. `docs/move.md` updated.
- How it was verified: `TestMove15_*` tests for AC1-AC6 (positive and negative, injected `moveFileEx`), `go vet` (also `-tags crashtest`), `go test -short ./...`, full `go test ./...`.
- Known limits: a damaged main file with a valid .bak is read from the .bak only; the main file is repaired at the next save. A tmp younger than 1 min is kept (may belong to a live writer). `corrals.json` is not wired yet (CV-CORRAL-2).
