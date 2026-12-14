# CV-CLEAN-T5 — Unit tests for output, flags, JSON, admin skip and default behaviour

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-T5 |
| **Type** | Task |
| **Priority** | High |
| **Component** | clean |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Task from the project lead: full unit-test coverage of CV-CLEAN-5 |
| **Depends on** | CV-CLEAN-5 |
| **Files** | `clean_t*_test.go` (test `TestCleanT5_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-CLEAN-5 to have a unit test that fails when the behaviour breaks
**Need to** `output-flags-json-tests`

## Summary

Cases for flag parsing, the exit code 2 of `clean` and `scan` on a bad flag (child process), default = safe rules only, `--all`, dry run, admin rule when not elevated, a running app, a rule on the profile root, JSON validity and empty lists, and the text output. Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 26 of 26 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | flags "" | parsed | pass |
| 2 | flags "--yes" | parsed | pass |
| 3 | flags "--all" | parsed | pass |
| 4 | flags "--json" | parsed | pass |
| 5 | flags "--verbose" | parsed | pass |
| 6 | flags "--recycle" | parsed | pass |
| 7 | flags "--yes --all --json --verbose --recycle" | parsed | pass |
| 8 | flags "--yes --yes" | parsed | pass |
| 9 | default run (--yes) | only safe rules run, not-safe rule untouched, footer says so | pass |
| 10 | --all --yes | not-safe rule runs too | pass |
| 11 | --json yes=false | one valid JSON object with dry run, items, totals | pass |
| 12 | --json yes=true | one valid JSON object with dry run, items, totals | pass |
| 13 | --json real run | totals.bytes is the freed size | pass |
| 14 | dry run | 'would free' line with size and file count, dry-run footer | pass |
| 15 | every note is shown: locked, errors, recent kept, whitelisted, denied, links | ok | pass |
| 16 | error messages are printed under the item | ok | pass |
| 17 | item with size 0 but locked files is still shown | ok | pass |
| 18 | not-included footer | ok | pass |
| 19 | summary line | ok | pass |
| 20 | skipped item | reason shown | pass |
| 21 | --verbose | paths listed | pass |
| 22 | --recycle dry run | 'would recycle' | pass |
| 23 | real run | 'freed', no dry-run footer | pass |
| 24 | real run with --recycle | 'recycled' | pass |
| 25 | clNotes of a clean item | empty string | pass |
| 26 | clEnvNow | process list found, keep file path under %APPDATA%\\CleanVibe | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 26 of 26 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | flags "--nope" | error | pass |
| 2 | flags "--YES" | error | pass |
| 3 | flags "-y" | error | pass |
| 4 | flags "--yes=true" | error | pass |
| 5 | flags "yes" | error | pass |
| 6 | flags "--json --bogus" | error | pass |
| 7 | flags "--" | error | pass |
| 8 | empty string argument | error | pass |
| 9 | clean --bogus | exit code 2, usage printed, no work done | pass |
| 10 | clean --YES | exit code 2, usage printed, no work done | pass |
| 11 | clean --yes --nope | exit code 2, usage printed, no work done | pass |
| 12 | scan --bogus | exit code 2, usage printed, no work done | pass |
| 13 | scan --yes | exit code 2, usage printed, no work done | pass |
| 14 | scan --all | exit code 2, usage printed, no work done | pass |
| 15 | scan --recycle | exit code 2, usage printed, no work done | pass |
| 16 | scan --verbose | exit code 2, usage printed, no work done | pass |
| 17 | dry run | nothing deleted, output says dry run | pass |
| 18 | admin rule, not elevated, real run | skipped, files intact, no error | pass |
| 19 | running app, real run | skipped with reason, files intact | pass |
| 20 | rule on the profile root, dry run | denied, 0 files | pass |
| 21 | --json with no rules | items is [] not null | pass |
| 22 | --json item whose paths do not exist | paths is [] not null | pass |
| 23 | --json prints nothing but JSON (no dry-run text) | ok | pass |
| 24 | empty item (size 0, nothing counted) | not printed | pass |
| 25 | without --verbose | paths not listed | pass |
| 26 | NotIncluded 0 | no footer | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 52 cases (26 positive, 26 negative), 0 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: The exit code of a successful real `clean` run is not tested (child process would run on real folders).
