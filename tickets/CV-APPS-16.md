# CV-APPS-16 — Report large Windows system items with the safe command for each

| Field | Value |
|---|---|
| **Key** | CV-APPS-16 |
| **Type** | Story |
| **Priority** | High |
| **Component** | apps |
| **Labels** | cli, windows, report-only |
| **Status** | To Do |
| **Source** | Read-only check of the reference machine on 2026-12-22: `hiberfil.sys` 15.9 GB, WSL disk 6.2 GB, `C:\Windows\Installer` 4.5 GB, `pagefile.sys` 2.5 GB |
| **Depends on** | CV-APPS-13 |
| **Files** | apps_giants.go, apps_giants_test.go |
| **Wave** | 4 |

## Problem

**As a** user with a full C: drive
**I want** to see the large system items that cleaning cannot remove, with the safe way to shrink each
**Need to** `report-system-giants`

## Summary

`apps --on-c` prints "Hidden giants on C:" from `giantRules`. That list holds folders only. It misses system files and the current WSL folder `%LOCALAPPDATA%\wsl`. The Docker folder is already listed.

Extend the same list, so the table and `--json` show the new items with no new command. Add `hiberfil.sys`, `pagefile.sys`, `%WINDIR%\Installer`, `Windows.old` and `%LOCALAPPDATA%\wsl`. Report only: CleanVibe never deletes, moves or runs a command for these items.

## Acceptance criteria

- [ ] **AC1** Given `hiberfil.sys` of 100 MB or more, when `apps --on-c` runs in a normal terminal, then it is listed with its size and rating `special`. The hint names `powercfg /hibernate off` and `powercfg /hibernate /type reduced`, says that admin is needed, and says what the user loses (hibernation, and Fast Startup for `off`).
- [ ] **AC2** Given `pagefile.sys`, when it is listed, then the hint says that Windows manages it and gives no delete command.
- [ ] **AC3** Given `%WINDIR%\Installer`, when it is listed, then the hint says do not delete: repair, update and uninstall need it.
- [ ] **AC4** Given `Windows.old`, when it is listed, then the hint names Settings > System > Storage and says that the way back to the old Windows version is lost.
- [ ] **AC5** Given `%LOCALAPPDATA%\wsl`, when it is listed, then the hint names `wsl --manage <Distro> --move <Location>` and `wsl --export`, and says do not junction the VHDX.
- [ ] **AC6** Given `apps --on-c --json`, when it runs, then the new items are in `giants` with the existing fields and no new field is required.
- [ ] **AC7** (failure case) Given an item that is missing or cannot be read, when the command runs, then the item is not listed as 0 B, the run does not stop and nothing is changed.
- [ ] **AC-T** Tests use fake paths and sizes, not the real system files (`go test ./...` passes).

## Out of scope

- `WinSxS`: its size is misleading because of hard links.
- Running any of the commands, and shrinking a VHDX.
- Documentation: CV-DOC-6.

## Technical leads (check them, do not assume)

- `giants` skips anything that is not a folder. Files need their own branch.
- `os.Lstat` returns the size of `hiberfil.sys` and `pagefile.sys` without admin (checked on 2026-12-22).
- `filepath.Join("C:", "hiberfil.sys")` gives the drive-relative path `C:hiberfil.sys`. Add the backslash to the drive.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
