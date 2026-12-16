# CV-APPS-8 — Keep off-C: apps in the owner index (stop false orphans)

| Field | Value |
|---|---|
| **Key** | CV-APPS-8 |
| **Type** | Bug |
| **Priority** | Highest |
| **Component** | apps |
| **Labels** | safety, data-loss, orphans |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | none |
| **Files** | `apps_install.go` (`registryApps`), `apps_owner.go`, tests |

## Problem

**As a** user who installs apps on D: and runs `orphans --clean --yes`
**I want** the AppData folder of a D: app to be owned by that app, not listed as an orphan
**Need to** `owner-index-offdrive-apps`

## Summary

`registryApps` drops every entry whose folder is not on the system drive (`okDir`, `apps_install.go:89`; skip at `:249`). The owner index is built from that list, so `%APPDATA%\Obsidian` has no owner when Obsidian lives in `D:\Apps`. Then `orphans` scores it "no installed app matches" (+1) and `--clean` may recycle it. Fix with the smallest change: keep every non-system registry entry in a second list (name, publisher, any exe names found from the uninstaller or icon path) and feed it to `newOwnerIndex` and to the orphan name test. The `apps` command output stays C:-only. First write the failing test (verify the bug).

## Acceptance criteria

- [ ] **AC1** Given a fake registry app with `InstallLocation` on D: and a folder with its name under the fake AppData, then `orphans` does not list the folder (owned, exact name match).
- [ ] **AC2** Given the same app, then `apps` output is unchanged (still C: only).
- [ ] **AC3** (negative) Given an AppData folder with no matching app on any drive, then it is still scored as an orphan.
- [ ] **AC4** (failure case) Given a registry entry with unreadable or empty fields, then it is skipped and nothing crashes.
- [ ] **AC-T** Tests for AC1-AC4 using the existing `readEntriesFn` seam.

## Out of scope

- Scanning D: for apps (CV-APPS-9). Changing orphan scoring.

## Implementation notes (fill in after the work)

- What changed: `apps_install.go` gets `offDriveApps` (non-system registry entries whose InstallLocation, uninstaller or icon folder is on another drive letter; `registryApps` and so `apps` unchanged) and the seam `offDriveAppsFn`. `orphansCmd` (`orphans.go`) adds these apps to the score context. `ownerListFn` (`apps_owner.go`) adds them to the shared owner index (scan, clean). Tests: `apps_offdrive_test.go`.
- How it was verified: the test failed first (Obsidian on a fake off-drive got "+1 no installed app matches"). Now AC1-AC4 pass. `go vet`, `go test -short ./...` and the full `go test ./...` are green.
- Known limits: the folder need not exist on disk (the name still owns its AppData). Entries with no folder on any drive are skipped. Real D: scan is CV-APPS-9. The tests fake the off-drive by setting `SystemDrive=Z:`.
