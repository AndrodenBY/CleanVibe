# CV-ORPH-T2 — Test snapshot use in orphans

| Field | Value |
|---|---|
| **Key** | CV-ORPH-T2 |
| **Type** | Task |
| **Priority** | High |
| **Component** | orphans |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Request from the project session: full unit-test coverage. Feature ticket: CV-ORPH-2 |
| **Depends on** | CV-ORPH-2 |
| **Files** | orphans_test.go |

## Problem

**As a** maintainer of CleanVibe
**I want** every rule of CV-ORPH-2 covered by a fast unit test with fake data
**Need to** `test-cv-orph-2`

## Summary

Cases are tables. Each case is one named subtest (`P<n>` positive, `N<n>` negative). Tests use `t.TempDir()` and the seams `installedAppsFn`, `orphansCmd(args, w, local, roaming)`. Tests never write to the registry and need no admin rights. No timing-dependent tests (the clock is passed in).

## Acceptance criteria

- [ ] **AC1** POSITIVE cases pass:

| ID | Given | Then |
|---|---|---|
| P1 | snapshot holds `OldApp`, not installed now, folder `OldApp` exists | `+4 belonged to OldApp (uninstalled)` |
| P2 | different case and separators (`old_app`, `OLD APP`) | bonus |
| P3 | end to end: snapshot written from an app list, app removed from the list, `orphansCmd --snapshot` | the folder is listed with the bonus and the app name |
| P4 | several uninstalled apps | each folder gets its own bonus |
| P5 | unicode app name | bonus |

- [ ] **AC2** NEGATIVE cases pass:

| ID | Given | Then |
|---|---|---|
| N1 | app in snapshot is still installed | no bonus |
| N2 | name shorter than 3 chars after normalising | no bonus |
| N3 | folder name does not match any gone app | no bonus |
| N4 | missing snapshot file | error, no list printed |
| N5 | corrupt snapshot file | error, no list printed |
| N6 | `--snapshot` without value | error |
| N7 | without `--snapshot` | no bonus anywhere |
| N8 | the snapshot file is not changed by `orphans` | content equal before and after |

- [ ] **AC-T** All cases exist as subtests and pass.

## Out of scope

- Other areas. Changing production behaviour (a found bug gets its own Bug ticket).

## Implementation notes (fill in after the work)

- What changed: test files only (apps_*_test.go, orphans_test.go) plus small seams (function variables) in production code. Table cases: 5 positive, 8 negative.
- How it was verified: `go vet ./... && go test -count=1 ./...` and `go test -count=3` on the apps/orphans tests pass. Statement coverage: orphans.go 97.9% (shared with ORPH-T1).
- Known limits: real registry and msi.dll wrappers have read-only smoke tests only; the junction case skips if mklink fails. Bug found: CV-APPS-B1 (fixed).
