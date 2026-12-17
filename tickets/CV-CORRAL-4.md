# CV-CORRAL-4 — Report spills into an owned root and name the process that locks an item

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-4 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | orphans |
| **Labels** | corral, detection, restart-manager |
| **Status** | Done |
| **Source** | `docs/audit-7958790-triage.md` (corrections 13 and 14, Wave B item 3); `docs/guide/05-known-problems.md` L9, K4 |
| **Depends on** | none |
| **Files** | `corral_scan.go`, `corral_scan_test.go`, `corral_move.go`, `corral_move_test.go`, `move_rstrtmgr.go`, `docs/corral.md` |
| **Wave** | B |

## Problem

**As a** user whose installer dumped its files straight into `D:\Apps` and wrote `InstallLocation = D:\Apps`
**I want** `corral --scan` to report that spill, and `corral --yes` to tell me which process blocks a move
**Need to** `corral-owned-root-spill`

## Summary

`scanRoot` skips a root as soon as one registry entry owns it (`corral_scan.go:192`). That is right for a single-app folder such as `C:\msys64`. It is wrong for a container root that holds other apps: an installer that spills into the root writes `InstallLocation = <root>`, so the skip hides the exact spill corral exists to find.

New rule: skip an owned root only when no subfolder is immune (Gate 0, `immune()` at `corral_scan.go:155`). When at least one subfolder is immune, scan the root. The owning entry names the cluster of the loose items and adds score (+3, reason "registry entry <name> claims the root").

All scanned roots come from `roots.txt` or the defaults (`corralRoots`). There is no `--root` flag, so the rule uses immune subfolders only.

On a failed rename in `corralDo` (`corral_move.go:216`), the run rolls back as today. The error must also name the lock holders of the item that failed. `lockHolders(src)` (`move_rstrtmgr.go:32`) walks a whole folder, which is wrong for a root full of other apps. Add a variant that takes a file or folder list (the failed item only). A preflight probe of all items is not needed: renames are instant and rollback is cheap.

## Acceptance criteria

- [x] **AC1** Given a root with immune subfolder `Blender\blender.exe` and loose `app.exe`, `unins000.exe`, `locales\`, and an entry `DisplayName=SpilledApp`, `InstallLocation=<root>`, when `corral --scan` runs, then it reports cluster `SpilledApp` with the 3 loose items and without `Blender`.
- [x] **AC2** (failure case) Given a root owned by one entry with no immune subfolder (the `C:\msys64` case), then `corral --scan` still reports no spill for it.
- [x] **AC3** Given one clustered `.dll` is held open without share-delete, when `corral --cluster ... --yes` runs, then every item is back in place, the exit code is 1, and the error names the locking process as `[PID] name` when Restart Manager can see it.
- [x] **AC4** (failure case) Given Restart Manager finds no holder, then the error is the same as today, with no empty holder text.
- [x] **AC-T** Tests for AC1, AC2 (faked registry entries) and AC3, AC4 (`go test ./...` passes). Update the L9 note in `docs/corral.md`.

## Out of scope

- Moving everything except locked items (partial corral).
- `corral --heal` (`CV-CORRAL-3`).

## Implementation notes

- What changed: `scanRoot` (`corral_scan.go`) skips a registry-owned root only when no subfolder is immune (Gate 0). Otherwise it scans the root. Loose items without an MSI path go to one cluster named after the owning entry (+3, reason "registry entry '<name>' claims the root"). In an owned root, the owner name wins over `ProductName` (order: MSI, root owner, ProductName). New `lockHoldersOf(paths)` in `move_rstrtmgr.go` asks Restart Manager about the given files (for a folder, its binaries, up to 512). `lockHolders(src)` for `move` works as before through the shared `holdersText`. When a rename fails, `corralDo` (`corral_move.go`) asks about the failed item only, before the rollback, and adds `held by: [PID] name` to the error. `docs/corral.md` is updated (signal 2, the unins +1 rule, L9, Failure). Merged in `8c61799`.
- How it was verified: `TestCorral_OwnedContainerRootReportsSpill` (AC1, also checks `--scan` output) and `TestCorral_OwnedRootWithoutAppFolderIsSkipped` (AC2, msys64 layout) fake registry entries with `corralEnv`. `TestCorral_LockedItemNamesHolder` (AC3) and `TestCorral_LockedItemNoHolderSameError` (AC4) lock a real dll and replace `rmHolders`. A real Restart Manager naming a real process is covered by `TestMove_RM_P5`. `go vet ./...` and `go test -short ./...` pass. After the merge into main, the full `go test -count=1 ./...` passed.
- Known limits:
  - An owned root with no immune subfolder is still skipped, so a spill into it is not reported.
  - In a scanned owned root, the owner claims every loose item without an MSI path, also the files of a second app that spilled there.
  - Restart Manager does not see directory handles. A folder held only as a working directory gives the same error as before.
