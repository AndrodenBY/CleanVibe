# CV-MOVE-8 — Harden the pre-move safety checks and report cleanup failures

| Field | Value |
|---|---|
| **Key** | CV-MOVE-8 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | safety, windows |
| **Status** | Done |
| **Source** | `reports/freemove.md` §3, §4, §6.14; `reports/steammover.md` §6.7, §6.10 |
| **Depends on** | none |
| **Files** | `move.go`, `move_test.go` |

## Problem

**As a** user who mistypes a path
**I want** `move` to refuse targets that would damage Windows or lose data, and to tell me when cleanup fails
**Need to** `harden-move-preflight-checks`

## Summary

Add to the existing checks: refuse when `dst` is inside `src` (or `src` inside `dst`); refuse the roots `Program Files`, `Program Files (x86)`, `ProgramData` and `C:\Users` themselves; require the target to be a local fixed drive with a drive letter (`GetDriveType`, no UNC). When `RemoveAll(old)` fails after a good move, print a warning with the path of the stale backup instead of ignoring the error.

## Acceptance criteria

- [x] **AC1** Given `dst` inside `src`, when `move` runs, then it fails before any change with a clear message.
- [x] **AC2** Given a source equal to `C:\Program Files`, `C:\Program Files (x86)`, `C:\ProgramData` or `C:\Users`, when `move` runs, then it refuses.
- [ ] **AC3 (failure case)** Given a UNC or removable-drive target, when `move` runs, then it refuses before any change.
- [x] **AC4** Given a failed removal of the backup folder, when `move` ends, then the success message carries a warning with the backup path.
- [x] **AC-T** A table test covers the path rules (`go test ./...` passes).

## Out of scope

- Warning about shared folders such as `Common Files`.

## Implementation notes (fill in after the work)

- What changed: `pathRules` (pure) and `preflight` in `move.go`: nested paths, protected roots (`Program Files`, `Program Files (x86)`, `ProgramData`, `<SystemDrive>\Users`), drive letter required, `GetDriveType == DRIVE_FIXED`. `finishMove` prints a warning with the backup path when `RemoveAll(old)` fails.
- How it was verified: `TestPathRules` (table, includes the UNC target) and `TestPreflightDriveType` (nested and existing targets). `go vet ./...` clean.
- Known limits: AC3 is tested for UNC only; a removable or network drive letter is not tested. AC4 (failed backup removal warning) is implemented but not tested.
- Gaps closed by the test tickets: non-fixed drive types refused (CV-MOVE-T8 N9) and the backup-removal warning (T8 N10).
