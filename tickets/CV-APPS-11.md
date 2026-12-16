# CV-APPS-11 — apps --on-c: stowaways with move-safety tiers

| Field | Value |
|---|---|
| **Key** | CV-APPS-11 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | windows, safety, ux |
| **Status** | To Do |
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

- [ ] **AC1** Given a Squirrel layout, then it is listed as CAUTION and the suggested path is the app root.
- [ ] **AC2** Given a folder with a `.sys` file, then it is SYSTEM-BOUND with the reason.
- [ ] **AC3** (negative) Given VC++ redistributable and .NET entries, then they are not listed.
- [ ] **AC4** (failure case) Given an unreadable folder, then it is listed as unknown and the run completes.
- [ ] **AC-T** Tests with fake folders for AC1-AC4.

## Out of scope

- Moving anything. Dev caches (CV-APPS-13).

## Additional acceptance criteria (doc recheck, user approved)

Key note: the doc calls this ticket "CV-APPS-12 (`apps --on-c`)". In this repo it is CV-APPS-11.

- [ ] **AC5** Given an app whose C: install folder is already a junction to a non-C: volume, then it is excluded from the list (0 B counted against C:).
- [ ] **AC6** Note only: the `--recent` fallback to the folder's NTFS creation time when `InstallDate` is blank is already implemented and merged in CV-APPS-10. No work here.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
