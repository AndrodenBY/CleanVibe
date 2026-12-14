# CV-CLEAN-B1 — Deny list and whitelist can be bypassed with 8.3 names and the \\?\ prefix

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-B1 |
| **Type** | Bug |
| **Priority** | Highest |
| **Component** | clean |
| **Labels** | bug, safety, tests |
| **Status** | Done |
| **Source** | Found by the unit tests of CV-CLEAN-T1 / CV-CLEAN-T5 |
| **Depends on** | CV-CLEAN-1 |
| **Files** | `clean_safe.go`, `clean_safe_test.go`, `clean_t1_test.go` |

## Problem

**As a** user who runs `cleanvibe clean --yes` with a rule or user rules.json
**I want** the deny list and keep.txt to match a folder however its path is written
**Need to** `deny-list-normalise-short-and-long-paths`

## Summary

The test for CV-CLEAN-T1 expects `C:\PROGRA~1` and `\\?\C:\Windows` to be denied. The old code compared only lower-cased cleaned strings, so both forms passed the deny list, and a keep.txt line in 8.3 form did not protect the long name. A new `clNorm` strips `\\?\`, expands 8.3 names with `GetLongPathName` (longest existing parent, so missing paths work), cleans and lower-cases. `clDenied` and `clKept` use it.

## Acceptance criteria

- [x] **AC1** CV-CLEAN-B10
- [x] **AC2** CV-CLEAN-B11
- [x] **AC3** (failure case) CV-CLEAN-B12
- [x] **AC-T** CV-CLEAN-B13

## Out of scope

- CV-CLEAN-B14

## Implementation notes (fill in after the work)

- What changed: `clNorm` and `clLong` in `clean_safe.go`.
- How it was verified: `TestCleanT1_DenyList` (8.3 and \\?\ cases), `TestCleanT1_Whitelist` (8.3 keep entry).
- Known limits: One GetLongPathName call per path that contains `~`: slow if the profile path has an 8.3 part and the folder has many files. Add a cache if that shows up.
