# CV-APPS-16 — Report large Windows system items with the safe command for each

| Field | Value |
|---|---|
| **Key** | CV-APPS-16 |
| **Type** | Story |
| **Priority** | High |
| **Component** | apps |
| **Labels** | cli, windows, report-only |
| **Status** | Done |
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

- [x] **AC1** Given `hiberfil.sys` of 100 MB or more, when `apps --on-c` runs in a normal terminal, then it is listed with its size and rating `special`. The hint names `powercfg /hibernate off` and `powercfg /hibernate /type reduced`, says that admin is needed, and says what the user loses (hibernation, and Fast Startup for `off`).
- [x] **AC2** Given `pagefile.sys`, when it is listed, then the hint says that Windows manages it and gives no delete command.
- [x] **AC3** Given `%WINDIR%\Installer`, when it is listed, then the hint says do not delete: repair, update and uninstall need it.
- [x] **AC4** Given `Windows.old`, when it is listed, then the hint names Settings > System > Storage and says that the way back to the old Windows version is lost.
- [x] **AC5** Given `%LOCALAPPDATA%\wsl`, when it is listed, then the hint names `wsl --manage <Distro> --move <Location>` and `wsl --export`, and says do not junction the VHDX.
- [x] **AC6** Given `apps --on-c --json`, when it runs, then the new items are in `giants` with the existing fields and no new field is required.
- [x] **AC7** (failure case) Given an item that is missing or cannot be read, when the command runs, then the item is not listed as 0 B, the run does not stop and nothing is changed.
- [x] **AC-T** Tests use fake paths and sizes, not the real system files (`go test ./...` passes).

## Out of scope

- `WinSxS`: its size is misleading because of hard links.
- Running any of the commands, and shrinking a VHDX.
- Documentation: CV-DOC-6.

## Technical leads (check them, do not assume)

- `giants` skips anything that is not a folder. Files need their own branch.
- `os.Lstat` returns the size of `hiberfil.sys` and `pagefile.sys` without admin (checked on 2026-12-22).
- `filepath.Join("C:", "hiberfil.sys")` gives the drive-relative path `C:hiberfil.sys`. Add the backslash to the drive.

## Implementation notes (fill in after the work)

- What changed: five new `giantRules` rows, all `special` with no junction fallback. `giants` now accepts a regular file as well as a folder. `dirSize` already returns the size of a single file. The new seam `giantBaseFn` resolves the base folder and adds the backslash to the drive. The test file replaces the system drive and `WINDIR` for the whole package, so `apps_stowaways_test.go` does not scan the real items either.
- How it was verified: 4 new tests with fake paths and sizes. `go vet ./...` and `go test -short ./...` pass (the root package ran as two complementary shards, `-run ^TestMove` and `-skip ^TestMove`). A read-only `go run . apps --on-c` on 2026-12-22, table and `--json`, listed `hiberfil.sys` 15.9 GB, `wsl` 6.2 GB, `C:\WINDOWS\Installer` 4.5 GB and `pagefile.sys` 2.5 GB. The JSON fields did not change. The command names were checked against the help text of `powercfg` and `wsl`. No hinted command was run.
- Known limits: `Windows.old` does not exist on the reference machine, so only a test covers it. An item that is only partly readable shows the size of the readable part. An item under 100 MB, or one with no readable content, is not listed. The unreadable case is tested with a fake size of 0, not with a real access denial.
