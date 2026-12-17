# CV-APPS-15 — Show the installer kind in `apps --on-c`

| Field | Value |
|---|---|
| **Key** | CV-APPS-15 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | apps |
| **Labels** | windows, report |
| **Status** | Done |
| **Source** | Review of an external "archetype classifier" proposal (2026-12-17). Only the label part was kept. |
| **Depends on** | CV-APPS-11, CV-APPS-13 |
| **Files** | `apps_stowaways.go`, `apps_install.go`, `apps_stowaways_test.go`, `apps_install_cases_test.go`, `README.md` |

## Problem

**As a** user who reads `apps --on-c`
**I want** to see how each app was installed (MSI, Squirrel, Electron updater, other Win32 installer)
**So that** I understand the tier and the note without opening the folder.

## Summary

Add a `kind` field to `stowaway`. Get it only from facts that the code already reads. Do not add new probes and do not add a policy table.

| Kind | Fact that sets it | Source today |
|---|---|---|
| `squirrel` | `squirrelRoot(dir) == dir` | `classifyTier` |
| `electron` | `resources\app-update.yml` exists | `electronUpdater` |
| `msi` | `WindowsInstaller == 1` on the uninstall key | `rawEntry.MSI` (carry it to `appInfo`) |
| `win32` | any other uninstall entry | default |

Order: `squirrel`, then `electron`, then `msi`, then `win32`. The kind does not change the tier, the note or any move blocker. `moveBlockers` stays the only blocker list.

## Acceptance criteria

- [x] **AC1** Given a folder with `Update.exe` and `app-1.0.0\`, then the kind is `squirrel`.
- [x] **AC2** Given a folder with `resources\app-update.yml`, then the kind is `electron`.
- [x] **AC3** Given an uninstall entry with `WindowsInstaller=1`, then the kind is `msi`.
- [x] **AC4** Given an uninstall entry with no other fact, then the kind is `win32`.
- [x] **AC5** (negative) Given a folder with a blocker from `moveBlockers`, then the tier stays `SYSTEM-BOUND` and the kind is unchanged by the blocker.
- [x] **AC6** Given `--json`, then each app has `"kind"`. The text output shows the kind in one short column.
- [x] **AC-T** `TestApps_OnCKind*` tests for AC1-AC6. `scripts/check.ps1` passes.

## Out of scope

- New signals: COM `InprocServer32` scan, VirtualStore, launcher manifests, kernel-driver detection outside `moveBlockers`.
- Changes to `move`, `corral` or `orphans`.
- A shared archetype or policy table. Add it only when a second command needs the kind.

## Implementation notes (fill in after the work)

- What changed: `appInfo` got `MSI` (copied from `rawEntry.MSI` in `registryApps`). `stowaway` got `Kind` (`json:"kind"`), set by new `installKind(dir, msi)` in `apps_stowaways.go`. Text output has a kind column after the tier. README paragraph for `apps --on-c` describes the kinds.
- How it was verified: `TestApps_OnCKindLabels` (AC1-AC4, AC6 text and `--json`), `TestApps_OnCKindKeepsTier` (AC5), `TestApps_OnCKindOrder` (precedence), plus an MSI-flag assertion in the registry-apps test in `apps_install_cases_test.go`. `scripts/check.ps1`.
- Known limits: the kind is only on `apps --on-c`. Per-user folders and unregistered folders with no Squirrel or Electron marker are `win32`. An MSI app found only through `offDriveApps` has no MSI flag (it is not shown by `--on-c`).
