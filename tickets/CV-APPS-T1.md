# CV-APPS-T1 — Test install-folder fallbacks

| Field | Value |
|---|---|
| **Key** | CV-APPS-T1 |
| **Type** | Task |
| **Priority** | High |
| **Component** | apps |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Request from the project session: full unit-test coverage. Feature ticket: CV-APPS-1 |
| **Depends on** | CV-APPS-1 |
| **Files** | apps_install_test.go, apps_install.go (seams) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-APPS-1 covered by a fast unit test with fake data
**Need to** `test-cv-apps-1`

## Summary

Test tickets list the cases as tables. Each case is one named subtest (`P<n>` positive, `N<n>` negative). Tests use `t.TempDir()` and fake data seams. They never write to the registry and need no admin rights. No timing-dependent tests. A small testability refactor (function variables) is allowed; behaviour does not change.

## Acceptance criteria

- [ ] **AC1** POSITIVE cases pass:

| ID | Given | Then |
|---|---|---|
| P1 | `InstallLocation` is an existing folder | dir = folder, source `registry` |
| P2 | `InstallLocation` has a trailing `\` | dir without the slash |
| P3 | empty location, `DisplayIcon` = `"C:\x\x.exe",0` | source `icon`, folder of exe |
| P4 | empty location, uninstaller `C:\x\unins000.exe /S` (unquoted, with args) | source `uninstaller` |
| P5 | quoted uninstaller path with spaces and args | source `uninstaller` |
| P6 | MSI entry (`msiexec /X{GUID}`, key = GUID), components in 3 folders | shortest folder with an exe, source `msi` |
| P7 | GUID only in the uninstall string | MSI lookup works |
| P8 | all sources set | `InstallLocation` wins |
| P9 | folder name has spaces and unicode | resolved correctly |
| P10 | icon with negative index `,-12` | index removed |
| P11 | `registryApps` with fake entries, one per source | each listed once with its source |

- [ ] **AC2** NEGATIVE cases pass (nothing wrong is listed, no crash):

| ID | Given | Then |
|---|---|---|
| N1 | every source empty | skipped |
| N2 | `InstallLocation` missing on disk | falls to next source, else skipped |
| N3 | folder on another drive | skipped |
| N4 | folder under `%WINDIR%` (also `Windows\Installer`) | skipped |
| N5 | `SystemComponent=1` | skipped |
| N6 | `ParentKeyName` set | skipped |
| N7 | name `KB123456` or `Update (KB5001)` | skipped |
| N8 | `ReleaseType` Update / Hotfix / Security Update | skipped |
| N9 | empty `DisplayName` | skipped |
| N10 | uninstall string is `msiexec` | its folder is never used |
| N11 | MSI components are only `.dll` files | skipped |
| N12 | MSI exe only under `Common Files` or `Package Cache` | skipped |
| N13 | two entries with the same folder (different case) | listed once |
| N14 | `InstallLocation` is a file | skipped |
| N15 | folder equals a root such as Program Files | skipped |
| N16 | `cmdPath` with empty, spaces only, unbalanced quote | empty or no crash |

- [ ] **AC-T** All cases exist as subtests and pass (`go test -count=1 ./...`). Coverage of `apps_install.go` is noted below.

## Out of scope

- Tests for other areas. Changing production behaviour (a found bug gets its own Bug ticket).

## Implementation notes (fill in after the work)

- What changed: test files only (apps_*_test.go, orphans_test.go) plus small seams (function variables) in production code. Table cases: 11 positive, 16 negative.
- How it was verified: `go vet ./... && go test -count=1 ./...` and `go test -count=3` on the apps/orphans tests pass. Statement coverage: apps_install.go 93.8%.
- Known limits: real registry and msi.dll wrappers have read-only smoke tests only; the junction case skips if mklink fails. Bug found: CV-APPS-B1 (fixed).
