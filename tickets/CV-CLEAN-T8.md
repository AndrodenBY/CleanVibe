# CV-CLEAN-T8 — Unit tests for Recycle Bin option

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-T8 |
| **Type** | Task |
| **Priority** | High |
| **Component** | clean |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-CLEAN-8 |
| **Depends on** | CV-CLEAN-8 |
| **Files** | `clean_t*_test.go` (test `TestCleanT8_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-CLEAN-8 to have a unit test that fails when the behaviour breaks
**Need to** `recycle-tests`

## Summary

Cases with a fake recycler (injected `clRecycleFn`): detected folders, batches of 300, known rules, junctions, whitelist, recent files, recycler failure, `--recycle` without `--all`, dry run. The real Recycle Bin test runs only when `CLEANVIBE_TEST_RECYCLE=1` (one case, skipped by default as required). Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 5 of 6 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | --all --recycle --yes | detected files go to the recycler, not deleted by the tool | pass |
| 2 | 700 files | batches of 300, 300, 100 | pass |
| 3 | known rule with --recycle | deleted for real, recycler not used | pass |
| 4 | junction child in recycle mode | link removed, not sent to recycler, target intact | pass |
| 5 | folder structure stays after recycle | ok | pass |
| 6 | real Recycle Bin (only when CLEANVIBE TEST RECYCLE=1) | files leave the folder | SKIP (needs privilege or opt-in) |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 5 of 5 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | --recycle without --all | detected folders not scanned, recycler not called | pass |
| 2 | dry run with --all --recycle | recycler not called, 'would recycle' | pass |
| 3 | whitelisted file | not sent to recycler | pass |
| 4 | recycler fails | Errors=1, message kept, nothing counted as freed | pass |
| 5 | recent file with age rule | not sent to recycler | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 11 cases (6 positive, 5 negative), 1 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: The real Recycle Bin case is opt-in and was not run.
