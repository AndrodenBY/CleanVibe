# CV-APPS-2 — Add an owner map from AppData folder to installed app

| Field | Value |
|---|---|
| **Key** | CV-APPS-2 |
| **Type** | Story |
| **Priority** | High |
| **Component** | apps |
| **Labels** | api, windows, tests |
| **Status** | Done |
| **Source** | `reports/bcuninstaller.md` section 3.1 |
| **Depends on** | CV-APPS-1 |
| **Files** | `apps_owner.go`, `apps_owner_test.go` |

## Problem

**As a** user who reads `scan` output
**I want** to see which installed app owns a cache folder
**Need to** `map-appdata-folder-to-owner-app`

## Summary

Add `ownerOf(path string) (app string, ok bool)` in `apps_owner.go`. Other commands (scan, clean, orphans) call it. It lazily builds an index once from the installed apps (name, publisher, exe base names). For a path under `%LOCALAPPDATA%` or `%APPDATA%` it takes the first two segments under the root, most specific first (`Google\Chrome` tries `Chrome`, then `Google`). It compares normalised tokens: lower case, no `_ - .` or spaces, no words like `inc`, `ltd`, `corp`, `software`, `x64`. An exact token match wins. A contains match counts only when both tokens have 5 or more chars. A deny list (`Microsoft`, `Packages`, `Temp` and others) never has an owner. Also exports `ownerIndex.ownerOf` for tests and for `orphans`. The clean/scan session wires it into its own output; this ticket does not edit their files.

## Acceptance criteria

- [ ] **AC1** Given an installed app named `Visual Studio Code` with exe `Code.exe`, when `ownerOf(<Local>\Code\Cache)` runs, then it returns `Visual Studio Code`, true.
- [ ] **AC2** Given `<Roaming>\Google\Chrome\User Data` and an installed app `Google Chrome`, when `ownerOf` runs, then the owner is `Google Chrome` (second segment first).
- [ ] **AC3** Given tokens of 4 chars or fewer that only partly match (`Code` vs `Codec Pack`), when `ownerOf` runs, then there is no contains match.
- [ ] **AC4** (failure case) Given a path outside both roots, a deny-listed folder, or an empty string, when `ownerOf` runs, then it returns `"", false`. There is no panic.
- [ ] **AC-T** Tests build an index from fake apps and cover AC1–AC4 (`go test ./...` passes).

## Out of scope

- Showing the owner in `scan` output (the clean/scan session does that). `%PROGRAMDATA%`.

## Implementation notes (fill in after the work)

- What changed: apps_owner.go: ownerOf(path) (exported to other files), ownerIndex.ownerOf(path, roots) for tests, normName, exeNames.
- How it was verified: apps_owner_test.go with a fake index.
- Known limits: Vendor alias: first word of an app name (Google) counts as an exact match. No ProgramData. Index is built once per process.
