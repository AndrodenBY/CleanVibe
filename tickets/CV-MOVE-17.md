# CV-MOVE-17 — Add move --keep-backup

| Field | Value |
|---|---|
| **Key** | CV-MOVE-17 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | move |
| **Labels** | cli, safety |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-MOVE-16 |
| **Files** | `move.go` (`finishMove`), `main.go`, `move_journal.go`, tests, `docs/move.md` |

## Problem

**As a** cautious user who wants the original data until the moved app was tried
**I want** to keep `<app>.cleanvibe-old` after a verified move and remove it later
**Need to** `move-keep-backup`

## Summary

The backup is removed right after the junction exists (`move.go:178-182`). Keep that default (decision D3), because the move exists to free C:. `move --keep-backup` skips the removal and stores `keepBackup` in the record. `doctor --purge-old` (CV-MOVE-16) removes it. `undo` must handle a kept backup (use it or remove it, and say which). Do not reuse the name `clean --reclaim` (it means truncate locked files).

## Acceptance criteria

- [ ] **AC1** Given `--keep-backup`, then the backup folder exists after `done` and the summary says how much space it holds.
- [ ] **AC2** Given no flag, then the backup is removed (as today).
- [ ] **AC3** (failure case) Given `undo` after a kept backup, then undo succeeds and leaves no stale backup.
- [ ] **AC-T** Tests for AC1-AC3.

## Out of scope

- Automatic expiry of backups.

## Implementation notes (fill in after the work)

- What changed: `move --keep-backup` (main.go) sets `keepBackup`; `moveCtx` stores it as `KeepBackup` in the record (move_journal.go, json `keepBackup`). `finishMove` skips the backup removal and prints the path and size. Recovery uses the record flag. `undoMoveCtx` removes a kept backup after a successful restore and says so. `doctor --purge-old` already handles the leftover. Docs: `docs/move.md`.
- How it was verified: 4 tests in `move_keepbackup_test.go` (kept + size, default removes, undo removes kept backup, undo default silent); vet, vet crashtest, short and full suites.
- Known limits: same-drive moves have no backup, so the flag does nothing there. `doctor` lists a kept backup as LEFTOVER_OLD (exit 1) until purged.