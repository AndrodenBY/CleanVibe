# CV-APPS-11 — apps --on-c: stowaways with move-safety tiers

| Field | Value |
|---|---|
| **Key** | CV-APPS-11 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | windows, safety, ux |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-MOVE-13, CV-APPS-10 |
| **Files** | new `apps_stowaways.go`, `apps.go`, tests, `docs/` |

## Problem

**As a** user who wants C: to hold only the OS
**I want** a list of non-OS apps and big folders on C:, sorted by size, with a rating of how safe a move is
**Need to** `apps-on-c-tiers`

## Summary

Include per-user installs that have no registry entry or a thin one: `%LOCALAPPDATA%\Programs\*` and Squirrel layouts (`%LOCALAPPDATA%\<App>\Update.exe` plus `app-<version>`). Tiers: SAFE (plain install, no blocker), CAUTION (self-updating: Squirrel, Electron updater; an update may replace the junction, point to `doctor`, CV-MOVE-16), SYSTEM-BOUND (any blocker from CV-MOVE-13: driver, boot service, AppX, anti-cheat). For Squirrel apps the unit to move is the whole `%LOCALAPPDATA%\<App>` folder, not `app-<ver>`; say so. Do not build a second blocker list: call CV-MOVE-13.

## Acceptance criteria

- [x] **AC1** Given a Squirrel layout, then it is listed as CAUTION and the suggested path is the app root.
- [x] **AC2** Given a folder with a `.sys` file, then it is SYSTEM-BOUND with the reason.
- [x] **AC3** (negative) Given VC++ redistributable and .NET entries, then they are not listed.
- [x] **AC4** (failure case) Given an unreadable folder, then it is listed as unknown and the run completes.
- [x] **AC-T** Tests with fake folders for AC1-AC4.

## Out of scope

- Moving anything. Dev caches (CV-APPS-13).

## Additional acceptance criteria (doc recheck, user approved)

Key note: the doc calls this ticket "CV-APPS-12 (`apps --on-c`)". In this repo it is CV-APPS-11.

- [x] **AC5** Given an app whose C: install folder is already a junction to a non-C: volume, then it is excluded from the list (0 B counted against C:).
- [x] **AC6** Note only: the `--recent` fallback to the folder's NTFS creation time when `InstallDate` is blank is already implemented and merged in CV-APPS-10. No work here.

## Implementation notes (fill in after the work)

- What changed: new `apps_stowaways.go` (`apps --on-c`), hook in `apps.go`, README section. SYSTEM-BOUND calls `moveBlockers` (CV-MOVE-13). Per-user scan of `%LOCALAPPDATA%\Programs\*` and Squirrel roots, merged with `installedApps`. Squirrel/Electron-updater = CAUTION. Runtimes filtered by name. Junction to a non-C: volume excluded (AC5).
- How it was verified: `TestApps_OnC*` in `apps_stowaways_test.go` (fake LOCALAPPDATA folders, seams for registry apps, services, off-C check). go vet (both tags), gofmt, short and full suite.
- Known limits: Squirrel mapping looks at the folder and its parent only. Electron updater is detected by `resources\app-update.yml`. Runtime filter is by name. `Packages` and Docker folders are not scanned here (CV-APPS-13). No size cap on the scan: `dirSize` walks every app.
