# CV-APPS-B1 — First-word alias of an app name shadows a shorter app's real name in `ownerOf`

| Field | Value |
|---|---|
| **Key** | CV-APPS-B1 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | tests, owner-map |
| **Status** | Done |
| **Source** | Found by test CV-APPS-T2 (cases P5, P10) |
| **Depends on** | CV-APPS-2 |
| **Files** | `apps_owner.go` |

## Problem

**As a** user who reads owner names in `scan` or `orphans`
**I want** a folder named like an installed app to map to that app
**Need to** `real-name-beats-alias`

## Summary

The index adds the first word of each app name as an alias (`Foobar Studio` gives `foobar`). With installed apps `Foobar Studio` and `Foobar`, the folder `Foobar` returned `Foobar Studio` because the alias came first in the list. Exact real names (name, publisher, exe) are now checked before aliases. Fix is in `ownerIndex.all()`.

## Acceptance criteria

- [ ] **AC1** Given apps `Foobar Studio` (first in the list) and `Foobar`, when `ownerOf(<Local>\Foobar)` runs, then the owner is `Foobar`.
- [ ] **AC2** Given only `Foobar Studio`, when `ownerOf(<Local>\Foobar)` runs, then the owner is still `Foobar Studio` (alias still works).
- [ ] **AC3** (failure case) Given no matching app, then there is no owner.
- [ ] **AC-T** Covered by `TestOwnerCases` P5, P10 (`go test ./...` passes).

## Out of scope

- Ranking of several contains matches.

## Implementation notes (fill in after the work)

- What changed: `apps_owner.go`: `aliases` list, checked after real names (`all()`).
- How it was verified: test failed before the fix, passes after.
- Known limits: two apps with the same real token still resolve to the first in the list.
