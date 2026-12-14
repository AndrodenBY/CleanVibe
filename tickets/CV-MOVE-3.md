# CV-MOVE-3 — Copy with robocopy to keep metadata, and verify by file list

| Field | Value |
|---|---|
| **Key** | CV-MOVE-3 |
| **Type** | Story |
| **Priority** | High |
| **Component** | move |
| **Labels** | safety, windows, data-integrity |
| **Status** | In Review
| **Source** | `reports/freemove.md` §4, §6.3–6.4; `reports/steammover.md` §6.2, §6.8 |
| **Depends on** | CV-MOVE-1 |
| **Files** | `move.go`, `move_copy.go`, `move_test.go` |

## Problem

**As a** user who moves an app with ACLs, timestamps, hidden files and deep paths
**I want** the copy to keep metadata and to be verified file by file
**Need to** `robocopy-copy-with-file-list-verify`

## Summary

`copyTree` (plain `io.Copy`) loses ACLs, owner, timestamps, attributes and fails on long paths. Replace it with `robocopy <src> <dst> /E /COPYALL /DCOPY:DAT /R:1 /W:1 /XJ /NP /NFL /NDL`. An exit code of 8 or more is a failure. Verification compares the sorted list of relative paths and file sizes of both trees (not just the total). `/COPYALL` includes audit data and fails without admin rights, so a non-elevated process uses `/COPY:DATS` instead and prints a note. Before copying, the source is scanned for symlinks, junctions or other reparse points. If any exist the move is refused, because `/XJ` would drop them silently.

## Acceptance criteria

- [x] **AC1** Given a tree with nested folders, an empty folder, a hidden file, a read-only file and a file with an old mtime, when `move` runs, then the target has the same relative paths, sizes, attributes and mtimes.
- [x] **AC2** Given a robocopy exit code 0–7, when the copy ends, then it counts as success. Given 8 or more, it counts as failure.
- [ ] **AC3 (failure case)** Given a source with one file missing in the target after the copy (or a size mismatch), when verification runs, then `move` reports the first differing paths, removes the partial target and leaves the source untouched.
- [x] **AC4 (failure case)** Given a source that contains a junction or symlink, when `move` runs, then it refuses before copying and names the link.
- [x] **AC5** Given a path longer than 260 characters inside the app, when `move` runs, then the copy succeeds.
- [x] **AC-T** Tests cover AC1–AC5 on `t.TempDir()` folders and the exit-code and tree-compare helpers (`go test ./...` passes).

## Out of scope

- Hash comparison (`--hash`).
- Hard links and alternate data streams (known limit).
- Multi-threaded copy (`/MT`).

## Implementation notes (fill in after the work)

- What changed: New `move_copy.go`: `copyTree` now runs robocopy (`/E /COPYALL|/COPY:DATS /DCOPY:DAT /R:1 /W:1 /XJ /NP /NFL /NDL`), exit code < 8 is success. `verifyCopy` compares relative paths and sizes (folders included). `findLink` refuses links and special files before the copy. `copyVerified` removes the target on any failure.
- How it was verified: Tests `TestCopyKeepsMetadata` (hidden, read-only, old mtime, empty folder, path over 300 chars), `TestRobocopyOK`, `TestVerifyDetectsDifference`, `TestMoveRefusesLinkInside`. `go vet ./...` clean.
- Known limits: AC3 is only partly tested: the difference report is tested, the removal of the partial target after a verify failure is not asserted. ACL and owner preservation were NOT tested; the test machine session is not elevated, so `/COPY:DATS` is used and `/COPYALL` (owner and audit) was never run. Hard links and alternate data streams are not handled.
- Gaps closed by the test tickets: removal of the partial target after a verify failure is tested (CV-MOVE-T3 N4); DACL preservation is tested (T3 P6); owner copy stays skipped without admin (T3 P7), so the status stays In Review.
