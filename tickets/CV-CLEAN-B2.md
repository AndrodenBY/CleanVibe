# CV-CLEAN-B2 — A dir or walk rule whose path is a file deletes that file

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-B2 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | clean |
| **Labels** | bug, safety, tests |
| **Status** | Done |
| **Source** | Found by the unit tests of CV-CLEAN-T1 / CV-CLEAN-T5 |
| **Depends on** | CV-CLEAN-2 |
| **Files** | `clean.go`, `clean_t1_test.go` |

## Problem

**As a** user with a custom rules.json
**I want** a `dir` or `walk` rule to touch folders only
**Need to** `dir-walk-rule-ignores-file-paths`

## Summary

The unit test found that `run()` passed a file path to the delete walk with self=false. The walk treats a file as a file and deleted it. A typo in a rules file could remove one user file. `run()` now skips a non-folder root for `dir` and `walk` rules. `glob` rules still delete files.

## Acceptance criteria

- [x] **AC1** CV-CLEAN-B20
- [x] **AC2** CV-CLEAN-B21
- [x] **AC3** (failure case) CV-CLEAN-B22
- [x] **AC-T** CV-CLEAN-B23

## Out of scope

- CV-CLEAN-B24

## Implementation notes (fill in after the work)

- What changed: `clItem.run` in `clean.go`: one `continue`.
- How it was verified: `TestCleanT1_Files` (2 negative cases, 1 positive glob case).
- Known limits: No message is printed for the skipped path.
