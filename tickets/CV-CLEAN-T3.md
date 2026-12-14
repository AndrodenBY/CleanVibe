# CV-CLEAN-T3 — Unit tests for skipping a rule when its app runs

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-T3 |
| **Type** | Task |
| **Priority** | High |
| **Component** | clean |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-CLEAN-3 |
| **Depends on** | CV-CLEAN-3 |
| **Files** | `clean_t*_test.go` (test `TestCleanT3_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-CLEAN-3 to have a unit test that fails when the behaviour breaks
**Need to** `running-app-skip-tests`

## Summary

Cases for the running-exe skip with an injected process list, a failed process snapshot, admin rules, and the real process list. Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 5 of 5 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | exe not running | runs | pass |
| 2 | rule without exes and empty process list | runs | pass |
| 3 | process list failed but rule has no exes | runs | pass |
| 4 | admin rule and elevated | runs | pass |
| 5 | real process list contains this test process, lower case | ok | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 8 of 8 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | exe running | skipped and named | pass |
| 2 | exe name in other case | skipped | pass |
| 3 | two exes running | both named | pass |
| 4 | process list failed, rule has exes | skipped (cannot list processes) | pass |
| 5 | admin rule, not elevated | skipped (needs admin) | pass |
| 6 | admin rule whose exe also runs, not elevated | admin reason first | pass |
| 7 | item already skipped (link) | reason kept | pass |
| 8 | a real run skips the running app's files | ok | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 13 cases (5 positive, 8 negative), 0 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: The real process list is only checked for this test process.
