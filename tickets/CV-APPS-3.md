# CV-APPS-3 — List apps that have no registry entry

| Field | Value |
|---|---|
| **Key** | CV-APPS-3 |
| **Type** | Story |
| **Priority** | High |
| **Component** | apps |
| **Labels** | windows, cli, tests |
| **Status** | Done |
| **Source** | `reports/bcuninstaller.md` section 1.3 and 3.3 |
| **Depends on** | CV-APPS-1 |
| **Files** | `apps_folders.go`, `apps_folders_test.go`, `apps.go` |

## Problem

**As a** user with portable or copied apps on C:
**I want** `apps` to list them too
**Need to** `scan-folders-for-unregistered-apps`

## Summary

Scan the children of `C:\Program Files`, `C:\Program Files (x86)` and the drive-root folders `Apps`, `Programs`, `Games`, `Portable`, `PortableApps` on C:. A child folder counts as an app if it holds 1 to 40 `.exe` files (top level plus sub-folders `bin`, `x64`, `win64`, `app`). It is listed with source `folder`. Folders that equal, hold, or lie inside a registry app folder are skipped. System names (`Common Files`, `WindowsApps`, `Microsoft*`, `Windows*`) are skipped. Depth is 1 level. Out of scope: other drives, inferred roots, exe version info.

## Acceptance criteria

- [ ] **AC1** Given `Games\Foo` with 3 exe files, when the scan runs, then `Foo` is listed with source `folder`.
- [ ] **AC2** Given a folder with 41 exe files, or 0 exe files, when the scan runs, then it is not listed.
- [ ] **AC3** Given `Portable\Bar\bin\bar.exe` and no exe at the top, when the scan runs, then `Bar` is listed.
- [ ] **AC4** Given a folder already used by a registry app, or a system name, when the scan runs, then it is not listed twice and system names are skipped.
- [ ] **AC5** (failure case) Given a root that does not exist or an unreadable folder, when the scan runs, then it is skipped without error.
- [ ] **AC-T** Tests use `t.TempDir()` roots (`go test ./...` passes).

## Out of scope

- Moving or deleting these folders.

## Implementation notes (fill in after the work)

- What changed: apps_folders.go: folderApps, folderRoots (Program Files, C:\\Apps, Programs, Games, Portable, PortableApps (drive root)); merged in installedApps().
- How it was verified: Unit test with TempDir; real run found 10 folder apps (Go, nodejs, dotnet...).
- Known limits: Depth 1 only. System drive only. No exe version info. Some runtimes show as apps.
