# CV-SCAN-T1 — Unit tests for detected folders and the scan walk

| Field | Value |
|---|---|
| **Key** | CV-SCAN-T1 |
| **Type** | Task |
| **Priority** | High |
| **Component** | scan |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-SCAN-1 |
| **Depends on** | CV-SCAN-1 |
| **Files** | `clean_t*_test.go` (test `TestScanT1_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-SCAN-1 to have a unit test that fails when the behaviour breaks
**Need to** `detected-and-scan-walk-tests`

## Summary

Cases for the name-based search (names, case, depth limit, Packages, known-path dedupe, junction and symlink, unset variables) and for scan items (sorting, kind, missing paths, junction root, nothing deleted). Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 10 of 10 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | Cache, Logs, Temp, GPUCache, Code Cache, CrashDumps, tmp in Local | all found | pass |
| 2 | folders in Roaming too | ok | pass |
| 3 | name match ignores case (cAcHe, LOGS) | ok | pass |
| 4 | spaces and unicode in the parent path | ok | pass |
| 5 | found folder is not entered again (Cache\\Cache counted once, size includes both) | ok | pass |
| 6 | folder at depth 6 below the root | found | pass |
| 7 | whitelisted file inside a detected folder | kept and not in the size | pass |
| 8 | items are sorted by size, largest first | ok | pass |
| 9 | scan only counts: every file is still there afterwards | ok | pass |
| 10 | kind is safe or unsafe by the rule flag | ok | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 12 of 12 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | folder at depth 7 | not found | pass |
| 2 | empty Cache folder (size 0) | not listed | pass |
| 3 | folder already covered by a rule path (equal) | not listed again | pass |
| 4 | folder below a rule path | not listed again | pass |
| 5 | folder named Packages | skipped with its content | pass |
| 6 | similar names (Caches, MyCache, cache.txt as a file) | not found | pass |
| 7 | junction to a folder that has Cache | not entered | pass |
| 8 | junction that is itself named Cache | not listed | pass |
| 9 | LOCALAPPDATA and APPDATA unset | nothing found, current folder is not walked | pass |
| 10 | rule whose paths do not exist | item with size 0, no error | pass |
| 11 | rule path is a junction | item skipped as link, size 0, target not counted | pass |
| 12 | detected=false | detected folders are not looked for | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 22 cases (10 positive, 12 negative), 0 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: Symlink-specific detected cases are covered by junction cases.
