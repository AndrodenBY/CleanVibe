# CV-CLEAN-T6 — Unit tests for age filter and size reuse

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-T6 |
| **Type** | Task |
| **Priority** | High |
| **Component** | clean |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-CLEAN-6 |
| **Depends on** | CV-CLEAN-6 |
| **Files** | `clean_t*_test.go` (test `TestCleanT6_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-CLEAN-6 to have a unit test that fails when the behaviour breaks
**Need to** `age-and-reuse-tests`

## Summary

Cases for the minimum file age (1 hour, 30 minutes, none, future date), folders that keep recent files, and the walk counter that proves a dry run does one walk per path. Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 4 of 4 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | min age 1h | old file counted and deleted, newer kept | pass |
| 2 | min age 30 minutes (fraction of an hour) | 45 min old file deleted, 1 min old kept | pass |
| 3 | no min age | a just-written file is deleted | pass |
| 4 | dry clean does one walk per path (scan sizes reused), real run adds one per path | ok | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 3 of 3 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | file dated in the future | kept as recent | pass |
| 2 | folder that holds only a recent file | folder stays | pass |
| 3 | recent files are not in the dry-run size | ok | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 7 cases (4 positive, 3 negative), 0 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: Age uses `os.Chtimes` with margins of 15+ minutes, no sleeping.
