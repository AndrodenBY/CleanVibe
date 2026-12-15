# CV-ORPH-4 — Spike: support more than one drive in apps and orphans

| Field | Value |
|---|---|
| **Key** | CV-ORPH-4 |
| **Type** | Spike |
| **Priority** | Low |
| **Component** | apps / orphans |
| **Labels** | windows, design, spike |
| **Status** | Done (spike, no code) |
| **Source** | `reports/steammover.md` (several Steam libraries), `reports/bcuninstaller.md` |
| **Depends on** | none |
| **Files** | none (this ticket only records the result) |

## Problem

**As a** user whose games and apps live on D: or E: as well as C:
**I want** `apps` and `orphans` to see those drives
**Need to** `apps-orphans-multi-drive`

## Summary

This spike checks if multi-drive support is small and safe. The answer is no, for now. `apps` is fixed to one drive: `scope.Drive` in `apps_install.go` is the system drive, and the install-folder check in `apps_install.go:89` and the root list in `apps_folders.go:84` use it. Those files belong to the apps area, not to this session. `orphans` reads only `%LOCALAPPDATA%` and `%APPDATA%`, and both are on one drive per user profile, so a second drive adds nothing there. No code was written.

## Recommendation

1. In `apps`: change `scope.Drive` to a list of drives. Build the list from `GetLogicalDrives` and keep only fixed disks (`GetDriveType` = `DRIVE_FIXED`). Skip removable, network and optical drives. Ask the apps owner to do this, because it touches `apps_install.go`, `apps_folders.go` and their tests.
2. Add an opt-in flag `apps --drives C,D` first. Keep the default at the system drive until it is tested on a real machine with a second disk.
3. Keep the Steam reader (`apps_steam.go`). It already reads library folders from `libraryfolders.vdf`, so Steam games on D: may already show up. Check this on a machine that has a second Steam library.
4. `orphans`: no change. Only add roots if a user has a moved profile folder. That case is rare.
5. Safety: a drive that is offline or unreadable must be skipped with a message, never an error. The deny list in `clDenied` already covers only the system drive, so any future delete feature on other drives needs a per-drive deny list first.

## Acceptance criteria

- [x] **AC1** Given the code, when it is read, then the files and lines that fix the drive are listed in the Summary.
- [x] **AC2** Given the findings, when the spike ends, then a recommendation with steps and risks is written above.
- [x] **AC3** (failure case) Given the work would change files of another area, when the spike ends, then no code is changed.
- [x] **AC-T** Not applicable: no code. `go test ./...` is unchanged.

## Out of scope

- Any code change.
- Network and removable drives.

## Implementation notes (fill in after the work)

- What changed: this file only.
- How it was verified: code reading (`grep Drive`).
- Known limits: not tested on a machine with two fixed disks.
