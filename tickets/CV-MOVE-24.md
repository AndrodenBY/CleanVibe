# CV-MOVE-24 — Add move --verify-hash to compare file content after the copy

| Field | Value |
|---|---|
| **Key** | CV-MOVE-24 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | safety, windows, cli |
| **Status** | Done |
| **Source** | `README.md` "Limits and known gaps" ("checks file lists and sizes, not hashes"); `docs/guide/05-known-problems.md` L3; out-of-scope notes in `tickets/CV-MOVE-3.md` and `tickets/CV-MOVE-11.md` |
| **Depends on** | CV-MOVE-11 (the uncommitted alternate-data-stream edit in `move_copy.go` must be committed first, so the two changes do not collide) |
| **Files** | move_copy.go, move.go, main.go, move_json.go, move_hash_test.go, docs/move.md, README.md, docs/guide/05-known-problems.md |
| **Wave** | 5 |

## Problem

**As a** user who moves a large app folder to another drive
**I want** to be sure that every copied file has the same content as the original
**Need to** `verify-copy-by-content-hash`

## Summary

Today `move` verifies the copy by file names, sizes and modification times (CV-MOVE-11), and soon by data streams. A copy that has the same size and time but different bytes passes. That is rare, but the source folder is renamed to a backup right after, so a bad copy is found too late.

Add the flag `move --verify-hash`. After robocopy, and before the source is renamed, `move` reads every file in the source and in the target, computes a SHA-256 hash of each (standard library `crypto/sha256`), and compares them. A mismatch fails the verify step and takes the same rollback path as a size mismatch. The flag is off by default, because it reads all the data twice. Hashing uses the existing `pool` helper in `util.go` with a bounded number of workers.

## Acceptance criteria

- [x] **AC1** Given a copy where one file has a changed byte but the same size and modification time, when `move` runs without `--verify-hash`, then the verify step passes (the known limit stays documented).
- [x] **AC2** Given the same corrupted copy, when `move --verify-hash` runs, then the verify step fails, the message names the file, the move is rolled back, and the source folder is unchanged.
- [x] **AC3** Given a correct copy, when `move --verify-hash` runs, then the move finishes as it does without the flag, and the output says that content was verified.
- [x] **AC4** Given a same-volume move (a rename, no copy), when `--verify-hash` is given, then the move finishes and the output says that nothing was copied and no hash was computed.
- [x] **AC5** Given a file that cannot be read in the source or in the target, when `--verify-hash` runs, then the verify step fails closed, names the file, and the move is rolled back.
- [x] **AC6** Given Ctrl+C while hashing runs, when the move stops, then the source is intact and the journal record is repaired by the same path as a stop during the copy.
- [x] **AC7** Given `--verify-hash` before, between or after the two paths, and after `--`, when the flags are parsed, then it behaves like the other `move` flags (CV-MOVE-22).
- [x] **AC8** The usage text in `main.go`, `README.md`, `docs/move.md` and `docs/guide/05-known-problems.md` (L3) say that `--verify-hash` exists, that it is off by default, and that it reads all the data twice.
- [x] **AC-T** A test covers AC1–AC7. AC1 and AC2 use a test hook that replaces the robocopy step with a copy that changes one byte and restores the size and time (`go test ./...` passes).

## Out of scope

- Making hashing the default. Measure the extra time first (not measured yet).
- Hashing in `doctor` or after the move is finished.
- A faster non-cryptographic hash.
- Comparing hard-linked files as a group.

## Implementation notes (fill in after the work)

- What changed:
  - `move_copy.go`: `verifyHashes` runs in `copyVerified` after the existing verify. It hashes each file in source and target with `crypto/sha256` in the existing `pool` (8 workers). An unreadable file is a failure. A failure or a cancel uses the existing cleanup and `rolledback` path. `copyTreeFn` is the test hook for the robocopy step.
  - `move.go`, `main.go`: the flag `--verify-hash`, a note for a same-drive move, the content check in the dry-run steps, and the usage text.
  - `move_json.go` was added to `Files`: `move --json` (CV-MOVE-26, newer than this ticket) sets the flag variables itself, so without this change it accepts `--verify-hash` and ignores it. `move_copy_test.go` was removed from `Files`: it did not change.
  - Docs: `docs/move.md` ("Content check"), `README.md`, L3 in `docs/guide/05-known-problems.md`.
- How it was verified:
  - `move_hash_test.go` covers AC1-AC7, a mismatch with `--json`, and the real binary with `--dry-run` and `--json` (stdout is one object).
  - AC6 by hand: a real console break (CTRL_BREAK) while the binary hashed a 700 MB file. The target was removed, the source stayed, the record was `rolledback`.
  - The full test suite passes (run in parts). `gofmt -l .` is empty. `go vet ./...` and `go vet -tags crashtest ./...` pass.
- Known limits:
  - The content of alternate data streams is not hashed. Their names and sizes are compared.
  - Windows can serve the reads from its file cache, so the check does not prove what is on the disk.
  - `undo` copies back without the content check.
  - No progress line prints during the hashing. The extra time was not measured.
  - The copy path was tested with `CLEANVIBE_FORCE_COPY` or the test hook on one drive, not with a second drive.
