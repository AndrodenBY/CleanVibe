# CV-APPS-1 — Add install-folder fallbacks to `apps`

| Field | Value |
|---|---|
| **Key** | CV-APPS-1 |
| **Type** | Story |
| **Priority** | Highest |
| **Component** | apps |
| **Labels** | windows, cli, registry, tests |
| **Status** | Done |
| **Source** | `reports/bcuninstaller.md` section 1.2 and 3.4; `reports/steammover.md` section 6 |
| **Depends on** | none |
| **Files** | `apps.go`, `apps_install.go`, `apps_install_test.go` |

## Problem

**As a** user with a full C: drive
**I want** `apps` to list every installed app that lives on C:, also when its registry entry has an empty `InstallLocation`
**Need to** `find-install-folder-with-fallbacks`

## Summary

Today `apps` skips every uninstall entry with an empty `InstallLocation`. Many apps (MSI, Inno, NSIS) leave it empty. `apps` will try these sources in order and stop at the first folder that exists: `InstallLocation`, the folder of the uninstaller exe, the folder of `DisplayIcon`, and for MSI apps the shortest folder that holds an exe (from the Windows Installer component paths). The output gets a `Source` column. System components, updates and hidden entries are skipped. Out of scope: Store apps, `move` changes, apps without a registry entry (CV-APPS-3).

## Acceptance criteria

- [ ] **AC1** Given an entry with a valid `InstallLocation` on C:, when `apps` runs, then the app is listed with source `registry`.
- [ ] **AC2** Given an entry with an empty `InstallLocation` and an `UninstallString` pointing to `C:\Tools\X\unins000.exe`, when `apps` runs, then the folder `C:\Tools\X` is listed with source `uninstaller`. With only a `DisplayIcon` (`"C:\Tools\X\x.exe",0`), the folder is listed with source `icon`.
- [ ] **AC3** Given an MSI entry (`msiexec` uninstall string) with component paths in several folders, when `apps` runs, then the shortest folder that holds an exe is listed with source `msi`, and a folder under `Windows` or `Common Files` is never chosen.
- [ ] **AC4** Given an entry with `SystemComponent=1`, a `ParentKeyName`, a name starting with `KB` plus digits, or a folder under `%WINDIR%`, when `apps` runs, then it is not listed.
- [ ] **AC5** (failure case) Given an entry whose every source is empty, missing on disk, or not on C:, when `apps` runs, then the entry is skipped. There is no crash and no error. The registry is only read.
- [ ] **AC-T** Unit tests cover AC1–AC5 with fake data in `t.TempDir()` (`go test ./...` passes).

## Out of scope

- Writing to the registry. Moving apps. Store apps.

## Implementation notes (fill in after the work)

- What changed: apps_install.go (registry reader, fallbacks, msi.dll component lookup), apps.go, apps_install_test.go. New Source column.
- How it was verified: Unit tests with t.TempDir(); real run lists 68 apps, MSI path untested on real data (no MSI entry without folder on this machine).
- Known limits: Only the system drive. 'Package Cache' folders are refused. Uninstaller folder can be a setup folder (e.g. SQL Server bootstrap).
