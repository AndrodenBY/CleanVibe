# CV-APPS-T5 — Test Steam library reading

| Field | Value |
|---|---|
| **Key** | CV-APPS-T5 |
| **Type** | Task |
| **Priority** | High |
| **Component** | apps |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Request from the project session: full unit-test coverage. Feature ticket: CV-APPS-5 |
| **Depends on** | CV-APPS-5 |
| **Files** | apps_steam_test.go |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-APPS-5 covered by a fast unit test with fake data
**Need to** `test-cv-apps-5`

## Summary

Test tickets list the cases as tables. Each case is one named subtest (`P<n>` positive, `N<n>` negative). Tests use `t.TempDir()` and fake data seams. They never write to the registry and need no admin rights. No timing-dependent tests. A small testability refactor (function variables) is allowed; behaviour does not change.

## Acceptance criteria

- [ ] **AC1** POSITIVE cases pass:

| ID | Given | Then |
|---|---|---|
| P1 | new-format `libraryfolders.vdf` with 2 libraries | 2 paths, `\\` unescaped |
| P2 | old-format vdf (`"1" "D:\\Games"`) | paths read |
| P3 | vdf with comments and extra nested blocks (`apps`) | libraries read |
| P4 | valid `appmanifest` | name, folder, size |
| P5 | escaped quote in the name; unicode name | kept |
| P6 | missing `SizeOnDisk` | size 0, game listed |
| P7 | two libraries, 3 manifests | all games listed |
| P8 | same library twice (different case) | read once |
| P9 | main Steam folder without a vdf | main library still read |
| P10 | `parseVDF` keys in mixed case | lower-cased keys |

- [ ] **AC2** NEGATIVE cases pass:

| ID | Given | Then |
|---|---|---|
| N1 | empty vdf text | no libraries |
| N2 | malformed vdf (unterminated string, extra `}`, only `{{{`) | no crash, partial or empty |
| N3 | vdf without `libraryfolders` | none |
| N4 | empty manifest or garbage | skipped |
| N5 | manifest without name or installdir | skipped |
| N6 | `installdir` has `\`, `/` or is `..` | refused |
| N7 | game folder missing | skipped |
| N8 | game on another drive | skipped |
| N9 | Steam path missing | no games, no error |
| N10 | a quoted `"{"` value | kept as data, not structure |
| N11 | no Steam installed (seam `steamRootFn` returns `""`) | no games, no error |

- [ ] **AC-T** All cases exist as subtests and pass. Coverage of `apps_steam.go` is noted below.

## Out of scope

- Tests for other areas. Changing production behaviour (a found bug gets its own Bug ticket).

## Implementation notes (fill in after the work)

- What changed: test files only (apps_*_test.go, orphans_test.go) plus small seams (function variables) in production code. Table cases: 10 positive, 11 negative.
- How it was verified: `go vet ./... && go test -count=1 ./...` and `go test -count=3` on the apps/orphans tests pass. Statement coverage: apps_steam.go 92.5%.
- Known limits: real registry and msi.dll wrappers have read-only smoke tests only; the junction case skips if mklink fails. Bug found: CV-APPS-B1 (fixed).
