# CV-MOVE-27 — Check the junction, the drive and the leftover backup before move and undo

| Field | Value |
|---|---|
| **Key** | CV-MOVE-27 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | move |
| **Labels** | safety, windows |
| **Status** | Done |
| **Source** | docs/audit-2026-12-18.md M4, M5, M8. M5 and M8 were reproduced with a test, M4 was found by reading |
| **Depends on** | none |
| **Files** | move.go, move_precheck_test.go |
| **Wave** | 9 |

## Problem

**As a** user who moves an app or brings it back
**I want** a wrong starting state to be refused before anything changes
**Need to** `precheck-move-and-undo`

## Summary

Three checks are missing at the start of `undo` and `move`.

- **M5:** `undo` checks that the source is a junction, but not where it points. If the junction now points to `E:\App`, undo removes it and copies the stale folder of the journal back. The user then sees old data.
- **M4:** `undo` checks the free space of the source path while it is still a junction. The call can then measure the target drive and not the drive that receives the copy.
- **M8:** `move` does not check for an old `<appdir>.cleanvibe-old`. It copies everything, then the rename fails with the wrong message "app is in use".

## Acceptance criteria

- [x] **AC1** Given a junction that points to another folder than the journal target, when `undo` runs, then it refuses, names both folders, and leaves the junction, both folders and the journal unchanged.
- [x] **AC2** Given a junction that points to the journal target but is written in another form (letter case, 8.3 name, `\\?\` prefix), when `undo` runs, then it works as before.
- [x] **AC3** Given a move to another drive, when `undo` checks the space, then it measures the drive that holds the source folder. A test proves which path is measured.
- [x] **AC4** Given an existing `<appdir>.cleanvibe-old`, when `move` to another drive runs, then it refuses before the copy, names the folder and does not say "app is in use". Nothing is copied or deleted.
- [x] **AC5** Given the same state, when `move --dry-run` runs, then it reports the same problem.
- [x] **AC6** (failure case) Given a junction whose target cannot be read, when `undo` runs, then it refuses and changes nothing.
- [x] **AC-T** Tests cover AC1 to AC6 and the tests for AC1 and AC4 fail on the old code (`go test ./...` passes, also with `-tags crashtest`).

## Out of scope

- Deleting or renaming an old `.cleanvibe-old` folder for the user.
- `doctor` and the undo recovery of CV-MOVE-25.
- Documentation.

## Technical leads (check them, do not assume)

- CV-MOVE-26 also changes `move.go` and is not merged. Keep the change small so that the merge is easy.
- Same-drive moves do not use `.cleanvibe-old`. AC4 must not block them.
- Confirm M4 with a test first. If the code is correct, say so in the notes and change nothing for it.

## Implementation notes (fill in after the work)

- What changed:
  - M5: `undo` calls the new `checkJunction` before any change. It compares the real path of the junction target with the real path of the journal target. Another folder, a missing target or an unreadable link is refused, and the message names the folders. Same-drive records get the same check.
  - M4 is confirmed. `GetDiskFreeSpaceEx` follows a junction (on a dangling junction it fails with error 3), so the old call measured the target drive. `undo` now measures the parent folder of the source.
  - M8: `move` and `move --dry-run` call the new `noLeftover` before the copy and before the journal record. Same-drive moves do not call it.
- How it was verified:
  - `move_precheck_test.go`: N1 = AC1, P1 and P2 = AC2, P3 = AC3, N2 and P4 = AC4, N3 = AC5, N4 = AC6.
  - With the old `move.go`, the tests for AC1, AC3, AC4, AC5 and AC6 fail. The AC2 tests pass there, so they guard the existing behaviour.
  - `gofmt -l .`, `go vet ./...` and `go vet -tags crashtest ./...` are clean.
  - The root package tests ran in three parts for each build (normal and `-tags crashtest`), and together the parts run all 527 tests. No test fails. The `internal` packages pass in both builds.
  - One unsplit `go test ./...` per build stopped at a 60-minute limit while other sessions loaded the machine. No test had failed.
- Known limits:
  - No second volume was available. The AC3 test proves the measured path, not the free space of two real drives. `scripts/twovol.ps1` was not run.
  - A symlink at the source path is now refused, also when it leads to the journal target. `doctor` does not accept a symlink either.
  - The leftover check runs once, before the copy. A backup folder that appears during the copy still gives the old message.
