# CV-ORPH-T1 — Test orphan scoring and the report command

| Field | Value |
|---|---|
| **Key** | CV-ORPH-T1 |
| **Type** | Task |
| **Priority** | High |
| **Component** | orphans |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Request from the project session: full unit-test coverage. Feature ticket: CV-ORPH-1 |
| **Depends on** | CV-ORPH-1 |
| **Files** | orphans_test.go, orphans.go (seams) |

## Problem

**As a** maintainer of CleanVibe
**I want** every rule of CV-ORPH-1 covered by a fast unit test with fake data
**Need to** `test-cv-orph-1`

## Summary

Cases are tables. Each case is one named subtest (`P<n>` positive, `N<n>` negative). Tests use `t.TempDir()` and the seams `installedAppsFn`, `orphansCmd(args, w, local, roaming)`. Tests never write to the registry and need no admin rights. No timing-dependent tests (the clock is passed in).

## Acceptance criteria

- [ ] **AC1** POSITIVE cases pass (one per scoring rule and level):

| ID | Given | Then |
|---|---|---|
| P1 | no owner | `+1 no installed app matches` |
| P2 | newest file older than 90 days | `+2 untouched 90 days` |
| P3 | exactly 90 days old / 91 days old | 90: no bonus, 91: bonus |
| P4 | only cache, log, temp, crash folders | `+2` |
| P5 | contains `.exe` or `.dll` | `-3` |
| P6 | `.db`/`.sqlite` and over 50 MB | `-3` |
| P7 | Roaming folder | `-1` |
| P8 | generic name (`Data`, `config`, `Users`) | `-3` |
| P9 | similar to an installed app (contains match) | `-5`, no `+1` |
| P10 | folder equals the install folder of an app | `-7 still used by <app>` |
| P11 | folder is the parent of an app install folder | `-7` |
| P12 | levels: sum -1 bad, 0 and 1 weak, 2 and 4 good, 5 strong | `levelOf` |
| P13 | `--min` bad / weak / good / strong | only folders at or above the level are printed |
| P14 | vendor folder (publisher) with products | children are judged, vendor is not |
| P15 | results sorted by score, highest first | order checked |
| P16 | name with spaces and unicode | scored and printed |
| P17 | `gatherFacts` on a fake tree | size, newest time, exe, db and cache facts right |
| P18 | `orphansCmd` output | score, level, size, path, reasons, final "Nothing was changed" line |

- [ ] **AC2** NEGATIVE cases pass:

| ID | Given | Then |
|---|---|---|
| N1 | deny-listed names (`Microsoft`, `Packages`, `Temp`, `Windows`, `WindowsApps`, `Programs`, `cache`) | never listed, children of denied folders too |
| N2 | folder exactly owned by an installed app (name, publisher alias, exe) | dropped |
| N3 | below `--min` | not printed |
| N4 | unknown `--min` value, missing value, unknown flag | error with usage |
| N5 | missing or unreadable root | skipped, no error |
| N6 | empty root | `0 folders` |
| N7 | junction or symlink inside a folder | not followed |
| N8 | walk cap (more than 20000 entries) | stops, no hang |
| N9 | **`orphansCmd` never writes or deletes**: the temp tree (paths, sizes, mod times) is the same before and after | assert unchanged |
| N10 | files (not folders) in the root | ignored |

- [ ] **AC-T** All cases exist as subtests and pass. Coverage of `orphans.go` is noted below.

## Out of scope

- Other areas. Changing production behaviour (a found bug gets its own Bug ticket).

## Implementation notes (fill in after the work)

- What changed: test files only (apps_*_test.go, orphans_test.go) plus small seams (function variables) in production code. Table cases: 18 positive, 10 negative.
- How it was verified: `go vet ./... && go test -count=1 ./...` and `go test -count=3` on the apps/orphans tests pass. Statement coverage: orphans.go 97.9%.
- Known limits: real registry and msi.dll wrappers have read-only smoke tests only; the junction case skips if mklink fails. Bug found: CV-APPS-B1 (fixed).
