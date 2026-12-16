# CV-MOVE-18 — Probe the rename before copying

| Field | Value |
|---|---|
| **Key** | CV-MOVE-18 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | windows, ux |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | `move.go`, tests, `docs/move.md` |

## Problem

**As a** user who moves a 40 GB game that still has a hidden process open
**I want** the in-use failure to appear before the long copy, not after it
**Need to** `probe-rename-before-copy`

## Summary

Today an open file is found only at the rename after the copy (`move.go:123`), so the whole copy is wasted. Before the copy, rename `src` to `src.cleanvibe-probe` and back at once (same volume, atomic, cheap). If the first rename fails, stop with the same message as step 3. The probe is journalled (`copying`) and recovery undoes a half probe. Optional second part: name the locking PIDs with Restart Manager (`RmStartSession`, `RmRegisterResources` for exe and dll files, `RmGetList`) when the probe fails. Do the RM part only if the probe message is not enough.

## Acceptance criteria

- [x] **AC1** Given a folder with a file open without share-delete, then `move` fails before the copy and nothing is copied.
- [x] **AC2** Given no open file, then the folder name is the same after the probe and the move continues.
- [x] **AC3** (failure case) Given a crash between the two probe renames, then recovery renames it back.
- [x] **AC-T** Tests for AC1-AC3 with a held file handle in the test.

## Out of scope

- Closing the locking app for the user.

## Implementation notes (fill in after the work)

- What changed: `probeRename` in `move.go` runs on the cross-volume path after the journal save, before the copy. It renames `src` to `src.cleanvibe-probe` and back. On failure: state `rolledback`, message "app is in use, close it and retry". `rollback` in `move_journal.go` renames a left-over probe folder back when `src` is missing. Hook `crashAt("probe-renamed")` sits between the two renames. Docs updated in `docs/move.md`. Same-drive moves skip the probe (their rename is the move). Restart Manager NOT done: the message is enough for the ticket goal.
- How it was verified: `move_probe_test.go` (open file blocks before copy, no lock keeps name and moves, recovery undoes a half probe, recovery ignores an unrelated probe-named folder). New e2e crash step `copy/probe-renamed` in `e2e_crash_test.go` (real binary, crashtest build). go vet (both tags) and `go test -short` pass.
- Known limits: the probe finds only locks that block a rename (no share-delete). It does not name the locking process. Old binaries ignore a leftover `.cleanvibe-probe` folder until the next `undo` or `move` run.
