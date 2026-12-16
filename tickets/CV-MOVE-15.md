# CV-MOVE-15 — Harden journal I/O

| Field | Value |
|---|---|
| **Key** | CV-MOVE-15 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | safety, journal, windows |
| **Status** | To Do |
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

- [ ] **AC1** Given a normal save, then `moves.json` is valid and a `.bak` holds the previous version.
- [ ] **AC2** Given a 0-byte or truncated `moves.json` and a valid `.bak`, then the journal loads from `.bak` with a warning and recovery works.
- [ ] **AC3** (failure case) Given both files invalid, then `move` refuses with a clear message and does not overwrite either file.
- [ ] **AC4** Given a leftover `.tmp` from a crash, then it is ignored or removed and never read as the journal.
- [ ] **AC-T** Tests for AC1-AC4. The crash E2E tests (`e2e_crash_test.go`) still pass.

## Out of scope

- Encrypting or signing the journal.

## Additional acceptance criteria (doc recheck, user approved)

Shared writer: export the atomic write-sync-replace helper (`WriteJSONAtomic(path, data)`) with `f.Sync()`, a `.bak` previous-generation copy, and a bounded antivirus-lock retry on `MoveFileExW(..., MOVEFILE_REPLACE_EXISTING)` (5 attempts over about 150 ms on `ERROR_ACCESS_DENIED` / `ERROR_SHARING_VIOLATION`). Both `moves.json` and `corrals.json` (CV-CORRAL-2) use this one helper.

- [ ] **AC5** Given `MoveFileExW` returns a transient `ERROR_ACCESS_DENIED` twice from an antivirus scan hook, then the bounded retry succeeds on attempt 3 and leaves no `.tmp` file behind.
- [ ] **AC6** (failure case) Given the replace fails on all 5 attempts, then the old file is untouched, the `.tmp` file is removed and the error is returned.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
