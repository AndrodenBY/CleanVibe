# CV-APPS-5 — List Steam games from launcher manifests

| Field | Value |
|---|---|
| **Key** | CV-APPS-5 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | windows, cli, tests |
| **Status** | Done |
| **Source** | `reports/steammover.md` (0xFEEDC0DE64/SteamMover); `reports/bcuninstaller.md` section 3.5 |
| **Depends on** | CV-APPS-1 |
| **Files** | `apps_steam.go`, `apps_steam_test.go`, `apps.go` |

## Problem

**As a** user with Steam games on C:
**I want** `apps` to list each game by its real name and size
**Need to** `list-steam-games-from-manifests`

## Summary

Read the Steam path from `HKCU\Software\Valve\Steam\SteamPath`. Parse `steamapps\libraryfolders.vdf` to get all library folders. In each library read `steamapps\appmanifest_*.acf` for `name`, `installdir` and `SizeOnDisk`. The game folder is `<library>\steamapps\common\<installdir>`. Games on C: are listed with source `steam` and the manifest size. A small VDF parser handles quoted strings and `\"` escapes. Out of scope: Epic, GOG, moving Steam games.

## Acceptance criteria

- [ ] **AC1** Given a `libraryfolders.vdf` with two libraries, when parsed, then both library paths are returned (`\\` unescaped).
- [ ] **AC2** Given an `appmanifest_10.acf` with `name`, `installdir`, `SizeOnDisk`, when parsed, then the game name, folder and size are returned.
- [ ] **AC3** Given a game whose folder is on C:, when `apps` runs, then it is listed with source `steam`; a game on another drive is not listed.
- [ ] **AC4** (failure case) Given no Steam key, a missing vdf, a broken manifest or a manifest whose folder is missing, when `apps` runs, then it is skipped without error.
- [ ] **AC-T** Tests use fake vdf/acf text and `t.TempDir()` (`go test ./...` passes).

## Out of scope

- Epic and GOG libraries.

## Implementation notes (fill in after the work)

- What changed: apps_steam.go: VDF parser, libraryfolders, appmanifest. Size from SizeOnDisk.
- How it was verified: Unit tests with fake vdf/acf. Not run against a real Steam install (none on this machine).
- Known limits: Only games on the system drive. installdir with a path separator is refused.
