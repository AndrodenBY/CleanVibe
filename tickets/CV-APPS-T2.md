# CV-APPS-T2 — Test the owner map

| Field | Value |
|---|---|
| **Key** | CV-APPS-T2 |
| **Type** | Task |
| **Priority** | High |
| **Component** | apps |
| **Labels** | tests |
| **Status** | Done |
| **Source** | Request from the project session: full unit-test coverage. Feature ticket: CV-APPS-2 |
| **Depends on** | CV-APPS-2 |
| **Files** | apps_owner_test.go, apps_owner.go (seam) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-APPS-2 covered by a fast unit test with fake data
**Need to** `test-cv-apps-2`

## Summary

Test tickets list the cases as tables. Each case is one named subtest (`P<n>` positive, `N<n>` negative). Tests use `t.TempDir()` and fake data seams. They never write to the registry and need no admin rights. No timing-dependent tests. A small testability refactor (function variables) is allowed; behaviour does not change.

## Acceptance criteria

- [ ] **AC1** POSITIVE cases pass:

| ID | Given | Then |
|---|---|---|
| P1 | folder equals app name | owner |
| P2 | different case (`VISUAL studio CODE`) | owner |
| P3 | folder equals publisher token | owner |
| P4 | folder equals exe base name | owner |
| P5 | `Vendor\Product` path | the product segment wins over the vendor |
| P6 | folder contains the app token, both 5+ chars | owner (contains match) |
| P7 | name with spaces, `_`, `-`, `.`, unicode | normalised and matched |
| P8 | noise words (`Inc`, `Software`, `x64`) | ignored |
| P9 | path in Roaming root | owner |
| P10 | exact match and contains match both exist | exact wins |
| P11 | two apps share a publisher | deterministic: first in list |
| P12 | `ownerOf` (package function) with fake app list and env roots | owner; the index is built once |

- [ ] **AC2** NEGATIVE cases pass:

| ID | Given | Then |
|---|---|---|
| N1 | no matching app | `"", false` |
| N2 | path outside both roots | none |
| N3 | the root itself | none |
| N4 | deny-listed name (`Microsoft`, `Packages`, `Temp`, `cache`) | none |
| N5 | empty string | none |
| N6 | 4-char token that only partly matches | none |
| N7 | folder name only noise words | none |
| N8 | app with empty name, publisher, exes | no crash, no match |
| N9 | empty app list | none |
| N10 | `exeNames` on missing folder or on files that are not exe | empty |

- [ ] **AC-T** All cases exist as subtests and pass. Coverage of `apps_owner.go` is noted below.

## Out of scope

- Tests for other areas. Changing production behaviour (a found bug gets its own Bug ticket).

## Implementation notes (fill in after the work)

- What changed: test files only (apps_*_test.go, orphans_test.go) plus small seams (function variables) in production code. Table cases: 12 positive, 10 negative.
- How it was verified: `go vet ./... && go test -count=1 ./...` and `go test -count=3` on the apps/orphans tests pass. Statement coverage: apps_owner.go 98.6%.
- Known limits: real registry and msi.dll wrappers have read-only smoke tests only; the junction case skips if mklink fails. Bug found: CV-APPS-B1 (fixed).
