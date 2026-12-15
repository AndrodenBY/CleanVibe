# CV-CLEAN-9 — Reclaim or queue locked files in clean

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-9 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | windows, cli, safety, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` (truncate action, delete on reboot) |
| **Depends on** | CV-CLEAN-5 |
| **Files** | `clean.go`, `clean_locked.go`, `clean_locked_test.go`, `main.go` (flags and usage only) |

## Problem

**As a** user with a big log or cache file that a running program holds open
**I want** `clean` to free the space of that file anyway, when I ask for it
**Need to** `clean-locked-reclaim-or-reboot`

## Summary

Today `clean` only counts locked files. Two new flags change this. `--reclaim` truncates a locked file to zero bytes, which frees its space. `--on-reboot` queues the file for deletion at the next restart with `MoveFileEx(MOVEFILE_DELAY_UNTIL_REBOOT)`. The queue needs admin: when not elevated, `clean` prints a message and queues nothing. Both flags work only with `--yes`. Without them nothing changes. Tests replace the truncate, queue and elevation functions, so they never touch a real locked file.

## Acceptance criteria

- [x] **AC1** Given a locked file and `--yes --reclaim`, when `clean` runs, then the file is truncated, its size counts as freed, and `reclaimed` is 1 and `locked` is 0.
- [x] **AC2** Given a locked file and `--yes --on-reboot` while elevated, when `clean` runs, then the file is queued, `queued` is 1 and `locked` is 0.
- [x] **AC3** Given `--on-reboot` and not elevated, when `clean` runs, then it prints a message that admin is needed, queues nothing, and the file stays counted as locked.
- [x] **AC4** (failure case) Given a locked file and no new flag, when `clean --yes` runs, then it only counts the file as locked. Nothing is truncated or queued.
- [x] **AC5** (failure case) Given `--reclaim` and the truncate fails, when `clean` runs, then the file counts as locked and the run goes on.
- [x] **AC6** (failure case) Given a locked file that is deny-listed or on the keep list, when `clean --yes --reclaim` runs, then it is not touched.
- [x] **AC7** Given a dry run (no `--yes`) with `--reclaim`, when `clean` runs, then nothing is truncated or queued.
- [x] **AC8** Given a file that fails with an error that is not a lock, when `--reclaim` is set, then it counts as an error and is not truncated.
- [x] **AC-T** Tests cover AC1–AC8 (`go test ./...` passes).

## Out of scope

- Locked folders.
- Finding which process holds the lock.
- Files in `--recycle` mode.

## Implementation notes (fill in after the work)

- What changed: `clean_locked.go` (truncate and MoveFileEx queue via injectable vars, admin warning); `Reclaim`/`OnReboot` in `clOpts`; `reclaimed` and `queued` counters, notes and totals; flags `--reclaim` and `--on-reboot`; usage text.
- How it was verified: `TestLockedFiles` (a temp file held open gives a real sharing violation; queue is faked), `go test ./...`. The real reboot queue was not run.
- Known limits: reclaim leaves a zero-byte file. Reboot queue is not undone by CleanVibe. Reboot queue is not checked in tests on a real machine.
