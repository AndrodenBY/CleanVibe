# CV-QA-7 — Rename tests with one prefix per feature

| Field | Value |
|---|---|
| **Key** | CV-QA-7 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, tooling |
| **Status** | To Do |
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

- What changed:
- How it was verified:
- Known limits:
