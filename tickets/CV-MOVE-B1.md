# CV-MOVE-B1 — Same-volume move fails when the target parent folder does not exist

| Field | Value |
|---|---|
| **Key** | CV-MOVE-B1 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | move |
| **Labels** | windows, cli, tests |
| **Status** | Done |
| **Source** | Found by test `TestT2_N6_UndoRefusedWhileRunning` (first run) and `TestT5_P1_SameVolumeRename` |
| **Depends on** | CV-MOVE-5 |
| **Files** | `move.go` |

## Problem

**As a** user who moves an app to a new folder on the same drive (for example `C:\Apps\New\x`, where `New` does not exist)
**I want** the move to create the missing parent folders, like the cross-drive move does
**Need to** `create-target-parent-on-same-volume-move`

## Summary

`moveSame` called `os.Rename(src, dst)` directly. A rename does not create parent folders, so it failed with "The system cannot find the path specified" and reported "app is in use". The copy path (robocopy) creates parents, so the two paths behaved differently. The fix: `moveSame` calls `os.MkdirAll(filepath.Dir(dst))` before the rename. The earlier tests always created the parent by hand, so they did not show it.

## Acceptance criteria

- [x] **AC1** Given a source on the same drive and a target whose parent folders do not exist, when `move` runs, then the parents are created, the app is renamed, the junction is made and the record is done.
- [x] **AC2** (failure case) Given the parent folder cannot be created (a file blocks the path), when `move` runs, then it fails, the source is unchanged and the record is `rolledback`.
- [x] **AC-T** `TestT5_P1_SameVolumeRename` (parent missing), `TestB1_ParentBlockedRollsBack` (AC2) and the other same-volume tests pass.

## Out of scope

- Removing the created parent folders again when the later steps fail (they are empty and harmless).

## Implementation notes (fill in after the work)

- What changed: `moveSame` in `move.go` calls `os.MkdirAll(filepath.Dir(rec.Dst), 0o755)` first; on error it marks the record `rolledback`.
- How it was verified: `go test -count=1 ./...` passes. AC2 is covered by `TestB1_ParentBlockedRollsBack`.
- Known limits: empty parent folders stay if the rename or junction fails afterwards.
