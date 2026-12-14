# CV-MOVE-2 — Refuse to move an app that is running

| Field | Value |
|---|---|
| **Key** | CV-MOVE-2 |
| **Type** | Story |
| **Priority** | Highest |
| **Component** | move |
| **Labels** | safety, windows, cli |
| **Status** | Done |
| **Source** | `reports/steammover.md` §6.3; `reports/freemove.md` §5, §6.7–6.8 |
| **Depends on** | none |
| **Files** | `move.go`, `move_proc.go`, `move_test.go` |

## Problem

**As a** user who moves an app that is still running
**I want** the move to name the running processes and services that use the app folder and stop before any copy
**Need to** `detect-running-app-before-copy`

## Summary

Before copying, `move` lists every process whose exe or any loaded module lives under the source folder (Toolhelp snapshots), and every running Windows service whose `ImagePath` is under it. If the list is not empty, it prints name, PID or service name, and aborts. It does not kill or stop anything itself (the user closes the app). The check also runs before a same-volume rename and before `undo` (against the target folder). Processes that cannot be opened (access denied) are skipped.

## Acceptance criteria

- [x] **AC1** Given no process or running service uses the source folder, when `move` runs, then the check passes silently.
- [x] **AC2** Given a process started from an exe inside the source folder, when `move` runs, then it lists that process (name and PID) and exits with an error.
- [x] **AC3 (failure case)** Given a running process, when `move` aborts, then nothing was copied, renamed or journaled and the source is unchanged.
- [x] **AC4** Given a service `ImagePath` such as `"C:\App\svc.exe" -k run` or `%SystemRoot%\x.exe`, when the path is parsed, then quotes, arguments and environment variables are handled and compared with `underOrEq`.
- [x] **AC-T** A test starts a copy of a small system exe from a temp folder, expects it to be listed, kills it, and expects an empty list. A table test covers the `ImagePath` parser (`go test ./...` passes).

## Out of scope

- Stopping processes or services automatically.
- Restart Manager (`RmGetList`) for files held open without a loaded module.
- Detecting processes of other users that deny access.

## Implementation notes (fill in after the work)

- What changed: New `move_proc.go`: Toolhelp snapshots (process exe via `QueryFullProcessImageName`, then loaded modules), running services whose `ImagePath` is under the folder (`imagePathExe` handles quotes, args, `%VARS%`, `\??\`). `move` and `undo` call `checkNotRunning`. The check only reports; it never stops anything.
- How it was verified: `TestImagePathExe` (table), `TestRunningDetect` (copy of `ping.exe` run from a temp folder, listed, killed, not listed), `TestMoveRefusedWhenRunning` (nothing changed, no journal). `go vet ./...` clean.
- Known limits: Live detection of a running service was not tested (only the parser). Processes that deny access (other users, protected) are skipped, so run as admin for a full list. Open files without a loaded module are caught only by the later rename.
