# CV-QA-7 — Rename tests with one prefix per feature

| Field | Value |
|---|---|
| **Key** | CV-QA-7 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, tooling |
| **Status** | Done |
| **Source** | User question: how to run the tests of one feature only |
| **Depends on** | none (rename after the open audit branches are merged, to avoid conflicts) |
| **Files** | `*_test.go`, `docs/testing.md` (new) |

## Problem

**As a** developer who works on one feature
**I want** to run only the tests of that feature with a reliable name filter
**Need to** `feature-prefixed-test-names`

## Summary

Test names are not consistent today. Some start with the feature (`TestClean…`, `TestMove…`, `TestSteam…`). Many start with a ticket code (`TestT1` to `TestT8`, `TestE2…`). A filter such as `go test -run 'Move'` misses tests, so it gives false confidence.
Rename every top-level test and fuzz target to `Test<Feature>_<Case>`. The features are `Move`, `Clean`, `Apps`, `Orphans`, `Scan`, `Rules`, `CLI` and `Shared`. Keep the ticket key in a comment above the test. Add `docs/testing.md` with the filter for each feature.
Out of scope: changing what a test checks, and splitting the package.

## Acceptance criteria

- [ ] **AC1** Given the renamed tests, when `go test -list '.*' .` runs, then every name matches `^(Test|Fuzz)(Move|Clean|Apps|Orphans|Scan|Rules|CLI|Shared)_`.
- [ ] **AC2** Given the full suite before and after, when both run, then the number of top-level tests is equal and the same tests pass.
- [ ] **AC3** Given `go test -run '^TestMove_' .`, when it runs, then it runs every move test and no clean or apps test.
- [ ] **AC4** (failure case) Given a test whose feature is unclear, when it is renamed, then it goes to `Shared_` and the reason is in a comment. No test is deleted.
- [ ] **AC5** Given `docs/testing.md`, when a developer reads it, then it lists one `-run` filter per feature and the `-short` command.
- [ ] **AC-T** A check in `scripts/check.ps1` (or a Go test over `go test -list`) fails when a test name has no feature prefix.

## Out of scope

- The split into `internal/` packages (`CV-GO-5`).
- Changing test logic or coverage.

## Implementation notes (fill in after the work)

- What changed: 319 top-level Test/Fuzz functions renamed to `Test<Feature>_<Case>` (script-driven, file name gives the feature, Scan/Rules by test name; no test fell into Shared, so no unclear case). A `// CV-QA-7: was <old name>` comment sits above each. The `-test.run=` string of the helper process and one header comment were updated. New `naming_test.go` (`TestShared_TestNamesHaveFeaturePrefix`, parses source) is the AC-T check, so the count is now 320. New `docs/testing.md`. `scripts/coverage.ps1` already used `TestCLI_`; no fuzz corpus folders, workflows or mutation script name tests.
- How it was verified: `go test -list '.*' .` gave 319 names before and 319 after (all match the prefix). Only function names, the `was` comments and the helper string changed in the diff (checked with `git diff -U0`). gofmt and go vet (also `-tags crashtest`) clean. Full `go test -count=1 ./...` passed (409 s on a loaded machine). Adding a `TestBad` made the naming test fail. `-run '^TestMove_'` lists 193 tests, none of Clean or Apps.
- Known limits: ticket codes stay inside case names (`TestMove_T5_P1_...`). Tests under build tags other than windows/crashtest are not seen by `go test -list` (none exist now).
