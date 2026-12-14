# CV-APPS-T3 — Test the unregistered-app folder scan

| Field | Value |
|---|---|
| **Key** | CV-APPS-T3 |
| **Type** | Task |
| **Priority** | High |
| **Component** | apps |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Request from the project session: full unit-test coverage. Feature ticket: CV-APPS-3 |
| **Depends on** | CV-APPS-3 |
| **Files** | apps_folders_test.go |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-APPS-3 covered by a fast unit test with fake data
**Need to** `test-cv-apps-3`

## Summary

Test tickets list the cases as tables. Each case is one named subtest (`P<n>` positive, `N<n>` negative). Tests use `t.TempDir()` and fake data seams. They never write to the registry and need no admin rights. No timing-dependent tests. A small testability refactor (function variables) is allowed; behaviour does not change.

## Acceptance criteria

- [ ] **AC1** POSITIVE cases pass:

| ID | Given | Then |
|---|---|---|
| P1 | folder with 1 exe | listed, source `folder` |
| P2 | folder with 3 exes | listed |
| P3 | folder with exactly 40 exes | listed |
| P4 | exes only in `bin` | listed |
| P5 | exes only in `x64` / `win64` / `app` | listed |
| P6 | `Games` and `Portable` roots hold apps | listed (roots from `folderRoots`) |
| P7 | name with spaces and unicode | listed |
| P8 | runtime folders `Go`, `nodejs`, `dotnet` with exes | listed as `folder` (documented behaviour) |
| P9 | `folderRoots` | holds Program Files env paths and Apps, Programs, Games, Portable, PortableApps on the drive |
| P10 | `installedApps` with fake registry, Program Files and Steam | merged, no duplicate folder |

- [ ] **AC2** NEGATIVE cases pass:

| ID | Given | Then |
|---|---|---|
| N1 | 0 exes | not listed |
| N2 | 41 exes | not listed |
| N3 | 30 exes top level + 11 in `bin` | not listed (total counts) |
| N4 | exes only in a sub-folder with another name | not listed |
| N5 | names `Common Files`, `WindowsApps`, `Microsoft*`, `Windows*` | not listed |
| N6 | folder equals, holds or is inside a known app folder | not listed |
| N7 | root missing or is a file | skipped, no error |
| N8 | a file (not folder) in the root | ignored |
| N9 | same folder in two roots | listed once |
| N10 | `.EXE` upper case | counted; `.exe.txt` not counted |

- [ ] **AC-T** All cases exist as subtests and pass. Coverage of `apps_folders.go` is noted below.

## Out of scope

- Tests for other areas. Changing production behaviour (a found bug gets its own Bug ticket).

## Implementation notes (fill in after the work)

- What changed: test files only (apps_*_test.go, orphans_test.go) plus small seams (function variables) in production code. Table cases: 10 positive, 10 negative.
- How it was verified: `go vet ./... && go test -count=1 ./...` and `go test -count=3` on the apps/orphans tests pass. Statement coverage: apps_folders.go 100.0%.
- Known limits: real registry and msi.dll wrappers have read-only smoke tests only; the junction case skips if mklink fails. Bug found: CV-APPS-B1 (fixed).
