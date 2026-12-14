# CV-CLEAN-T7 — Unit tests for embedded rules.json content

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-T7 |
| **Type** | Task |
| **Priority** | High |
| **Component** | clean |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-CLEAN-7 |
| **Depends on** | CV-CLEAN-7 |
| **Files** | `clean_t*_test.go` (test `TestCleanT7_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-CLEAN-7 to have a unit test that fails when the behaviour breaks
**Need to** `embedded-rules-tests`

## Summary

One case per embedded rule (valid paths, known variables, admin flag matches system paths, exe names) plus checks across all rules (deny list, no cookies or history, not-safe rules name their cost). Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 33 of 33 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | rule temp-user | valid, absolute paths, known variables, safe sub folders | pass |
| 2 | rule temp-windows | valid, absolute paths, known variables, safe sub folders | pass |
| 3 | rule windows-update | valid, absolute paths, known variables, safe sub folders | pass |
| 4 | rule inet-cache | valid, absolute paths, known variables, safe sub folders | pass |
| 5 | rule thumbnails | valid, absolute paths, known variables, safe sub folders | pass |
| 6 | rule wer-user | valid, absolute paths, known variables, safe sub folders | pass |
| 7 | rule wer-system | valid, absolute paths, known variables, safe sub folders | pass |
| 8 | rule crash-dumps | valid, absolute paths, known variables, safe sub folders | pass |
| 9 | rule crash-dumps-system | valid, absolute paths, known variables, safe sub folders | pass |
| 10 | rule memory-dump | valid, absolute paths, known variables, safe sub folders | pass |
| 11 | rule d3d-cache | valid, absolute paths, known variables, safe sub folders | pass |
| 12 | rule npm-cache | valid, absolute paths, known variables, safe sub folders | pass |
| 13 | rule pip-cache | valid, absolute paths, known variables, safe sub folders | pass |
| 14 | rule nuget-http-cache | valid, absolute paths, known variables, safe sub folders | pass |
| 15 | rule yarn-cache | valid, absolute paths, known variables, safe sub folders | pass |
| 16 | rule pnpm-store | valid, absolute paths, known variables, safe sub folders | pass |
| 17 | rule gradle-caches | valid, absolute paths, known variables, safe sub folders | pass |
| 18 | rule chrome | valid, absolute paths, known variables, safe sub folders | pass |
| 19 | rule chrome-shared | valid, absolute paths, known variables, safe sub folders | pass |
| 20 | rule edge | valid, absolute paths, known variables, safe sub folders | pass |
| 21 | rule edge-shared | valid, absolute paths, known variables, safe sub folders | pass |
| 22 | rule firefox | valid, absolute paths, known variables, safe sub folders | pass |
| 23 | rule code | valid, absolute paths, known variables, safe sub folders | pass |
| 24 | rule cursor | valid, absolute paths, known variables, safe sub folders | pass |
| 25 | rule windsurf | valid, absolute paths, known variables, safe sub folders | pass |
| 26 | rule vscodium | valid, absolute paths, known variables, safe sub folders | pass |
| 27 | rule discord | valid, absolute paths, known variables, safe sub folders | pass |
| 28 | rule slack | valid, absolute paths, known variables, safe sub folders | pass |
| 29 | rule zoom | valid, absolute paths, known variables, safe sub folders | pass |
| 30 | rule claude-desktop | valid, absolute paths, known variables, safe sub folders | pass |
| 31 | rule ids are unique and kinds valid (parse accepts the embedded file) | ok | pass |
| 32 | required ids exist | ok | pass |
| 33 | every rule path is allowed by the deny list (no rule targets a protected folder) | ok | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 10 of 10 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | no rule touches cookies | none found | pass |
| 2 | no rule touches history | none found | pass |
| 3 | no rule touches login data | none found | pass |
| 4 | no rule touches web data | none found | pass |
| 5 | no rule touches passwords | none found | pass |
| 6 | no rule touches bookmarks | none found | pass |
| 7 | no rule touches favicons | none found | pass |
| 8 | no rule touches extensions\\ | none found | pass |
| 9 | not-safe rules name their cost in the rule name | ok | pass |
| 10 | browser and Electron rules all list an exe (never cleaned while running) | ok | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 43 cases (33 positive, 10 negative), 0 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: Paths are checked as text; whether a path exists on a given machine is not tested.
