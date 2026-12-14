# CV-SCAN-T2 — Unit tests for scan output and JSON

| Field | Value |
|---|---|
| **Key** | CV-SCAN-T2 |
| **Type** | Task |
| **Priority** | High |
| **Component** | scan |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-SCAN-2 |
| **Depends on** | CV-SCAN-2 |
| **Files** | `clean_t*_test.go` (test `TestScanT2_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-SCAN-2 to have a unit test that fails when the behaviour breaks
**Need to** `scan-output-tests`

## Summary

Cases for the scan text lines, hidden zero items, skip notes, `--json` validity, empty list, and that scan never deletes. Bad scan flags are in CV-CLEAN-T5. Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 6 of 6 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | line shows size, file count, kind and name | ok | pass |
| 2 | notes and skip reason are shown | ok | pass |
| 3 | item with size 0 but a skip reason is still shown | ok | pass |
| 4 | clScanWith text mode lists detected folders and rules sorted by size | ok | pass |
| 5 | clScanWith --json | one valid JSON object with items | pass |
| 6 | scan marks admin and running rules with their reason | ok | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 4 of 4 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | item with size 0 and no skip reason | hidden | pass |
| 2 | no items | no output | pass |
| 3 | scan with no rules and no detected folders | --json gives items [] not null | pass |
| 4 | scan never deletes | ok | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 10 cases (6 positive, 4 negative), 0 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: none
