# CV-CLEAN-T2 — Unit tests for rules.json loading, expansion and merge

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-T2 |
| **Type** | Task |
| **Priority** | High |
| **Component** | clean |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-CLEAN-2 |
| **Depends on** | CV-CLEAN-2 |
| **Files** | `clean_t*_test.go` (test `TestCleanT2_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-CLEAN-2 to have a unit test that fails when the behaviour breaks
**Need to** `rules-loading-tests`

## Summary

Cases for rule parsing (malformed, duplicate and unknown values), `%VAR%` expansion (unknown, empty, unbalanced), glob and `each` expansion, user rules merge by id and a bad user file. Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 26 of 26 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | one dir rule | parsed | pass |
| 2 | glob rule | parsed | pass |
| 3 | walk rule | parsed | pass |
| 4 | empty list | parsed | pass |
| 5 | all optional fields | parsed | pass |
| 6 | unknown extra field ignored | parsed | pass |
| 7 | unicode and spaces in id, name and path | parsed | pass |
| 8 | two rules, different ids | parsed | pass |
| 9 | "%CVA%\\\\x" | "C:\\\\a\\\\x"/true | pass |
| 10 | "%cva%\\\\x" | "C:\\\\a\\\\x"/true | pass |
| 11 | "%CVA%%CVB%" | "C:\\\\aD:\\\\b c"/true | pass |
| 12 | "pre\\\\%CVA%\\\\mid\\\\%CVB%\\\\end" | "pre\\\\C:\\\\a\\\\mid\\\\D:\\\\b c\\\\end"/true | pass |
| 13 | "no vars here" | "no vars here"/true | pass |
| 14 | "" | ""/true | pass |
| 15 | glob 'Profile *' + each | every matching profile | pass |
| 16 | each with two subs | both that exist | pass |
| 17 | no each | the paths themselves | pass |
| 18 | spaces and unicode in path | found | pass |
| 19 | same path twice, different case | once | pass |
| 20 | '?' wildcard | ok | pass |
| 21 | user rule with an existing id | replaces it, same position | pass |
| 22 | user rule with a new id | appended | pass |
| 23 | empty user list | base unchanged | pass |
| 24 | id match is exact (case differs | new rule) | pass |
| 25 | no user file | embedded rules, no warning | pass |
| 26 | valid user file | merged, no warning | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 29 of 29 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | invalid JSON | error | pass |
| 2 | truncated JSON | error | pass |
| 3 | object instead of array | error | pass |
| 4 | UTF-8 BOM in front | error | pass |
| 5 | empty input | error | pass |
| 6 | unknown kind | error | pass |
| 7 | empty kind | error | pass |
| 8 | kind in upper case | error | pass |
| 9 | missing id | error | pass |
| 10 | missing name | error | pass |
| 11 | empty paths | error | pass |
| 12 | missing paths | error | pass |
| 13 | duplicate id | error | pass |
| 14 | wrong type for safe | error | pass |
| 15 | one bad rule among good ones rejects the file | error | pass |
| 16 | "%CVNOPE X%\\\\a" | ""/false | pass |
| 17 | "%CVEMPTY%\\\\a" | ""/false | pass |
| 18 | "%CVA\\\\a" | ""/false | pass |
| 19 | "%%" | ""/false | pass |
| 20 | "%CVA%\\\\%CVNOPE X%" | ""/false | pass |
| 21 | unknown %VAR% | path dropped | pass |
| 22 | one unknown %VAR% among good paths | only the good one | pass |
| 23 | path that does not exist | dropped | pass |
| 24 | glob without match | nothing | pass |
| 25 | units of a rule with no paths exist | empty list, not nil (JSON []) | pass |
| 26 | user file: invalid JSON | warning, embedded rules still returned | pass |
| 27 | user file: unknown kind | warning, embedded rules still returned | pass |
| 28 | user file: duplicate id inside user file | warning, embedded rules still returned | pass |
| 29 | embedded rules.json with a bad rule would be an error (parse of the same bytes) | ok | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 55 cases (26 positive, 29 negative), 0 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: No test of reading a rules file with unreadable permissions.
