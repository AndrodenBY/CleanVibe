# CV-MOVE-1 — Check free space on the target drive before copying

| Field | Value |
|---|---|
| **Key** | CV-MOVE-1 |
| **Type** | Story |
| **Priority** | Highest |
| **Component** | move |
| **Labels** | safety, windows, cli |
| **Status** | Done |
| **Source** | `reports/freemove.md` §6.1; `reports/steammover.md` §6.1 |
| **Depends on** | none |
| **Files** | `move.go`, `move_space.go`, `move_test.go` |

## Problem

**As a** user with a nearly full target drive
**I want** `cleanvibe move` to refuse early when the target drive cannot hold the app
**Need to** `check-free-space-before-copy`

## Summary

Today a full target disk fails late, after a long copy. Before the first byte is copied, `move` reads the free bytes of the target drive with `GetDiskFreeSpaceEx` (for the nearest existing parent of the target path). It compares them with the source size plus 5 percent. The check is skipped for a same-volume rename (CV-MOVE-5), which needs no extra space.

## Acceptance criteria

- [x] **AC1** Given a source of N bytes and a target drive with at least 1.05 × N free, when `move` runs, then the check passes and the copy starts.
- [x] **AC2** Given a target path whose parent folders do not exist yet, when the check runs, then it uses the nearest existing parent and still reports the free space of that drive.
- [x] **AC3 (failure case)** Given a target drive with less than 1.05 × N free, when `move` runs, then it exits with an error that shows the needed size, the free size and the drive. Nothing is copied, renamed or journaled and the source is unchanged.
- [x] **AC-T** A test covers the pure comparison (enough / not enough / exact 5 percent edge), the nearest-parent lookup and a real call with an impossible size (`go test ./...` passes).

## Out of scope

- Checking free space for the `undo` copy-back (done in CV-MOVE-4).
- Space for the `.cleanvibe-old` backup (it is a rename on the source drive, no extra space).

## Implementation notes (fill in after the work)

- What changed: New `move_space.go`: `needBytes`, `nearestExisting`, `freeBytes` (`GetDiskFreeSpaceEx`), `checkSpace`. `move` calls it after the journal-free preflight and before the first journal write.
- How it was verified: `TestSpace` (pure maths, nearest parent, real call with 2^60 bytes) and `TestMoveRefusedWhenNoSpace` (faked free space; checks nothing copied and no journal record). `go vet ./...` clean.
- Known limits: Uses free bytes available to the user (quota aware). A very large app plus another process filling the disk during the copy is still possible.
