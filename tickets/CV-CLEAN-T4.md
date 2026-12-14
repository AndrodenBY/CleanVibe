# CV-CLEAN-T4 — Unit tests for locked files and real freed size

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-T4 |
| **Type** | Task |
| **Priority** | High |
| **Component** | clean |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-CLEAN-4 |
| **Depends on** | CV-CLEAN-4 |
| **Files** | `clean_t*_test.go` (test `TestCleanT4_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-CLEAN-4 to have a unit test that fails when the behaviour breaks
**Need to** `locked-files-tests`

## Summary

Cases for error classification, the error counters, and delete walks with files held open by `CreateFile` with share mode 0. Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 8 of 8 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | errno 32 sharing violation | locked | pass |
| 2 | errno 33 lock violation | locked | pass |
| 3 | errno 5 access denied | locked | pass |
| 4 | PathError wrapping errno 32 | locked | pass |
| 5 | fail(): locked error | Locked++, no message | pass |
| 6 | add(): sums every counter | ok | pass |
| 7 | 3 files | freed is the sum, deleted=3, locked=0 | pass |
| 8 | empty files | deleted, size 0, counted | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 12 of 12 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | errno 2 not found | not locked | pass |
| 2 | errno 3 path not found | not locked | pass |
| 3 | errno 145 directory not empty | not locked | pass |
| 4 | plain error | not locked | pass |
| 5 | nil | not locked | pass |
| 6 | fail(): not-exist error | ignored | pass |
| 7 | fail(): 10 other errors | Errors=10, only 5 messages kept | pass |
| 8 | one locked file among two | locked=1, freed excludes it, other deleted | pass |
| 9 | every file locked | freed 0, locked = file count, no panic | pass |
| 10 | locked file in a sub folder | folder stays, no error counted for it | pass |
| 11 | locked file in dry run | counted as would-delete, no error | pass |
| 12 | item totals show locked count in the output | ok | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 20 cases (8 positive, 12 negative), 0 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: Truncate and reboot-delete do not exist, so they have no tests.
