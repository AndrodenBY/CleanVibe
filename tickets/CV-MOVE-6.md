# CV-MOVE-6 — Create the junction with the Windows API instead of cmd mklink

| Field | Value |
|---|---|
| **Key** | CV-MOVE-6 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | safety, windows |
| **Status** | Done |
| **Source** | `reports/freemove.md` §4, §6.11 |
| **Depends on** | none |
| **Files** | `move.go`, `move_junction.go`, `move_test.go` |

## Problem

**As a** user whose app path contains `&`, `%` or `^`
**I want** the junction to be created without running a shell
**Need to** `create-junction-without-cmd`

## Summary

`cmd /c mklink /J` parses the path a second time, so `&` and `%` in a path can break the command or run text. `move` now makes the directory and sets a mount-point reparse point with `DeviceIoControl(FSCTL_SET_REPARSE_POINT)` (`REPARSE_DATA_BUFFER`, substitute name `\??\<abs target>`). No process is started. Errors come from the Windows API as `error` values, not as raw `mklink` text. A helper `isJunction` reads the reparse attribute and is used by `undo`.

## Acceptance criteria

- [x] **AC1** Given an existing target folder, when `makeJunction(link, target)` runs, then reading a file through `link` returns the target file and `isJunction(link)` is true.
- [x] **AC2** Given paths containing `&`, `%PATH%`, `^` and spaces, when the junction is created, then it points to the right target.
- [x] **AC3 (failure case)** Given a link path that already exists, or a target that does not exist, when `makeJunction` runs, then it returns an error and removes any empty directory it made. The existing path is untouched.
- [x] **AC4** Given a junction, when `os.Remove(link)` runs, then only the link is removed and the target files remain.
- [x] **AC-T** Tests cover AC1–AC4 (`go test ./...` passes).

## Out of scope

- Symlinks, network targets, `FSCTL_DELETE_REPARSE_POINT`.

## Implementation notes (fill in after the work)

- What changed: New `move_junction.go`: `makeJunction` (mkdir, then `FSCTL_SET_REPARSE_POINT` with a hand-built mount-point buffer) and `isJunction` (reparse attribute). `cmd /c mklink` is gone.
- How it was verified: `TestJunction` (names with `&`, `%PATH%`, `^`, spaces and `x & echo hacked`; read through link; `os.Remove` keeps the target) and `TestJunctionFailures` (existing path untouched, no leftover dir). `go vet ./...` clean.
- Known limits: Local NTFS only. The print name and substitute name use the absolute path given.
