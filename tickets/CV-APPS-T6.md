# CV-APPS-T6 — Test snapshot and the apps command

| Field | Value |
|---|---|
| **Key** | CV-APPS-T6 |
| **Type** | Task |
| **Priority** | High |
| **Component** | apps |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Request from the project session: full unit-test coverage. Feature ticket: CV-APPS-6 |
| **Depends on** | CV-APPS-6 |
| **Files** | apps_snapshot_test.go |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-APPS-6 covered by a fast unit test with fake data
**Need to** `test-cv-apps-6`

## Summary

Test tickets list the cases as tables. Each case is one named subtest (`P<n>` positive, `N<n>` negative). Tests use `t.TempDir()` and fake data seams. They never write to the registry and need no admin rights. No timing-dependent tests. A small testability refactor (function variables) is allowed; behaviour does not change.

## Acceptance criteria

- [ ] **AC1** POSITIVE cases pass:

| ID | Given | Then |
|---|---|---|
| P1 | write then read a snapshot | same entries |
| P2 | write again | file replaced, no `.tmp` |
| P3 | empty list | file holds `[]`, reads back empty |
| P4 | unicode and spaces in names | round trip |
| P5 | `uninstalledSince` with one app missing | that app returned |
| P6 | same folder, different case | not reported as gone |
| P7 | `parseAppsArgs` with `--details --snapshot f` in any order | parsed |
| P8 | `appsCmd` with fake list | table has size, name, source, warning, folder; `--details` adds related lines |
| P9 | `appsCmd --snapshot f` | file written, message printed |

- [ ] **AC2** NEGATIVE cases pass:

| ID | Given | Then |
|---|---|---|
| N1 | corrupt JSON | error naming the file |
| N2 | missing file | error |
| N3 | snapshot path in a missing folder | error, old file unchanged |
| N4 | snapshot path is a folder | error |
| N5 | `--snapshot` without value or followed by a flag | error with usage |
| N6 | unknown flag | error with usage |
| N7 | `uninstalledSince` with equal lists or empty old list | none |
| N8 | `appsCmd` with bad flag | error, no output |

- [ ] **AC-T** All cases exist as subtests and pass. Coverage of `apps_snapshot.go` and `apps.go` is noted below.

## Out of scope

- Tests for other areas. Changing production behaviour (a found bug gets its own Bug ticket).

## Implementation notes (fill in after the work)

- What changed: test files only (apps_*_test.go, orphans_test.go) plus small seams (function variables) in production code. Table cases: 9 positive, 8 negative.
- How it was verified: `go vet ./... && go test -count=1 ./...` and `go test -count=3` on the apps/orphans tests pass. Statement coverage: apps_snapshot.go 96.4%, apps.go 92.2%.
- Known limits: real registry and msi.dll wrappers have read-only smoke tests only; the junction case skips if mklink fails. Bug found: CV-APPS-B1 (fixed).
