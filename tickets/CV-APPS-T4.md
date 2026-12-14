# CV-APPS-T4 — Test related paths and warnings

| Field | Value |
|---|---|
| **Key** | CV-APPS-T4 |
| **Type** | Task |
| **Priority** | High |
| **Component** | apps |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Request from the project session: full unit-test coverage. Feature ticket: CV-APPS-4 |
| **Depends on** | CV-APPS-4 |
| **Files** | apps_related_test.go |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-APPS-4 covered by a fast unit test with fake data
**Need to** `test-cv-apps-4`

## Summary

Test tickets list the cases as tables. Each case is one named subtest (`P<n>` positive, `N<n>` negative). Tests use `t.TempDir()` and fake data seams. They never write to the registry and need no admin rights. No timing-dependent tests. A small testability refactor (function variables) is allowed; behaviour does not change.

## Acceptance criteria

- [ ] **AC1** POSITIVE cases pass:

| ID | Given | Then |
|---|---|---|
| P1 | valid `.lnk` with LinkInfo | target path |
| P2 | `.lnk` with an IDList before LinkInfo | target path |
| P3 | service record inside the app folder | related + warning `service` |
| P4 | shortcut and app-path records, different case | attached |
| P5 | several records for one app | all attached, order kept |
| P6 | `expandEnvPct` with a set variable | expanded |
| P7 | `cmdPath` of `"C:\x\svc.exe" -run` | exe path |
| P8 | `collectRelated` on this machine | returns without panic (read only) |

- [ ] **AC2** NEGATIVE cases pass:

| ID | Given | Then |
|---|---|---|
| N1 | nil, 3 bytes, zero bytes | `""` |
| N2 | wrong header size | `""` |
| N3 | LinkInfo flag missing or no local path flag | `""` |
| N4 | LinkInfo size larger than the data | `""` |
| N5 | path offsets beyond the data | no panic |
| N6 | record target empty or elsewhere | ignored |
| N7 | sibling folder with the same prefix (`X` vs `XX`) | not attached |
| N8 | unknown `%VAR%` | left as is |
| N9 | app without services | warning empty |
| N10 | app list empty or records empty | no change |

- [ ] **AC-T** All cases exist as subtests and pass. Coverage of `apps_related.go` is noted below.

## Out of scope

- Tests for other areas. Changing production behaviour (a found bug gets its own Bug ticket).

## Implementation notes (fill in after the work)

- What changed: test files only (apps_*_test.go, orphans_test.go) plus small seams (function variables) in production code. Table cases: 8 positive, 10 negative.
- How it was verified: `go vet ./... && go test -count=1 ./...` and `go test -count=3` on the apps/orphans tests pass. Statement coverage: apps_related.go 98.5%.
- Known limits: real registry and msi.dll wrappers have read-only smoke tests only; the junction case skips if mklink fails. Bug found: CV-APPS-B1 (fixed).
