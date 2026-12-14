# CV-CLEAN-4 — Count locked files and report the real freed size

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-4 |
| **Type** | Story |
| **Priority** | High |
| **Component** | clean |
| **Labels** | windows, reporting, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` section 4.4 |
| **Depends on** | CV-CLEAN-1 |
| **Files** | `clean_safe.go`, `clean.go`, `clean_safe_test.go` |

## Problem

**As a** user who cleans while apps run
**I want** to see how many files could not be deleted and how much space was really freed
**Need to** `locked-file-count-real-freed-size`

## Summary

The old code hides every delete error and computes "freed" as scan size minus a second size walk. The new delete walk adds the size of each file it really removes. An error with code 32 (sharing violation), 33 (lock violation) or 5 (access denied) counts as a locked file. Other errors count as errors, and the first few messages are kept for the report. A non-empty folder is not an error. Truncate-to-zero and delete-at-reboot are out of scope.

## Acceptance criteria

- [x] **AC1** Given a folder with 3 files of known size, when `clean --yes` logic runs, then freed equals the sum of the 3 sizes and deleted is 3.
- [x] **AC2** Given one file that another handle holds open without delete sharing, when the delete walk runs, then locked is 1, that file still exists, and freed excludes its size.
- [x] **AC3** (failure case) Given a folder where every file is locked, when the delete walk runs, then freed is 0, locked equals the file count, the run ends without panic, and the summary shows "locked".
- [x] **AC-T** Tests cover AC1–AC3 with `t.TempDir()` and a file held open with `CreateFile` share mode 0 (`go test ./...` passes).

## Out of scope

- Truncate of locked files, `MoveFileEx` delete at reboot.

## Implementation notes (fill in after the work)

- What changed: clStats counts bytes of files really removed, Locked (errno 5, 32, 33) and Errors with first 5 messages. Non-empty folder is not an error.
- How it was verified: TestFreedSizeAndLocked (CreateFile with share mode 0 holds the lock).
- Known limits: No truncate, no reboot delete.
