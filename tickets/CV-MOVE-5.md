# CV-MOVE-5 — Use a plain rename for a same-volume move

| Field | Value |
|---|---|
| **Key** | CV-MOVE-5 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | windows, performance |
| **Status** | Done |
| **Source** | `reports/freemove.md` §1, §6.5 |
| **Depends on** | CV-MOVE-4 |
| **Files** | `move.go`, `move_test.go` |

## Problem

**As a** user who moves an app to another folder on the same drive
**I want** the move to be instant and need no extra space
**Need to** `same-volume-rename-move`

## Summary

When source and target are on the same volume (same drive letter, compared case-insensitively), `move` calls `os.Rename(src, dst)`, creates the junction and records the move in the journal. It skips the free-space check, the copy and the verify. `undo` for such a record renames the folder back. If the junction fails, the rename is reverted.

## Acceptance criteria

- [x] **AC1** Given source and target on the same drive, when `move` runs, then no copy runs (no `.cleanvibe-old` is made, the files keep their creation time), `dst` holds the app and `src` is a junction to it.
- [x] **AC2** Given a different drive letter, when `sameVolume` is called, then it returns false and the copy path is used.
- [ ] **AC3 (failure case)** Given the junction step fails after the rename, when `move` handles the error, then the folder is renamed back to `src` and the error is reported. Nothing is lost.
- [x] **AC4** Given a same-volume record, when `undo` runs, then `dst` is renamed back to `src`.
- [x] **AC-T** Tests cover AC1–AC4 on temp folders (`go test ./...` passes).

## Out of scope

- Cross-volume moves (CV-MOVE-3).

## Implementation notes (fill in after the work)

- What changed: `move` uses `os.Rename` when `sameVolume` is true (drive letters compared case-insensitively), then the junction, registry and journal. `sameVolume` is a var so tests can force the copy path. `undo` renames back for records with `Same`.
- How it was verified: `TestMoveSameVolumeAndUndo` (no backup folder, file mtime unchanged, junction, undo). Copy path tests force `sameVolume` false. `go vet ./...` clean.
- Known limits: AC3 (junction fails after the rename, rename reverted) is implemented in `moveSame` but no test forces a junction failure. A drive mounted into a folder of another drive counts as the same volume; the rename then fails with an error and nothing is lost. AC-T is not complete because of AC3.
- Gaps closed by the test tickets: revert of the rename when the junction fails (CV-MOVE-T5 N2). A real test also found bug CV-MOVE-B1.
