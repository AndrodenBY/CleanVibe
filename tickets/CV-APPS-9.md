# CV-APPS-9 — Configurable app roots and multi-drive discovery

| Field | Value |
|---|---|
| **Key** | CV-APPS-9 |
| **Type** | Story |
| **Priority** | High |
| **Component** | apps |
| **Labels** | windows, config, multi-drive |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-APPS-8, CV-MOVE-10 |
| **Files** | `apps_install.go` (`scope`), `apps_folders.go` (`folderRoots`), new `apps_roots.go`, tests, `docs/` |

## Problem

**As a** user whose apps live on D:\Apps and D:\Games
**I want** `apps` and the owner index to cover the drives and roots I name
**Need to** `apps-roots-multidrive`

## Summary

Follows the recommendation of CV-ORPH-4. Replace `scope.Drive` (one drive) with a drive list: fixed drives only (`GetDriveType` = fixed), plus a roots file `%APPDATA%\CleanVibe\roots.txt` (one path per line, like `keep.txt`). `folderRoots` scans `<drive>\Apps`, `Games`, `Programs`, `Portable` on each listed drive and every path in the roots file. An offline or unreadable drive is skipped with one message. Start behind `apps --drives` until tested on a machine with a second disk, then make it the default (decision D10). No deletes on other drives without a per-drive deny list (see CV-ORPH-4).

## Acceptance criteria

- [x] **AC1** Given a roots file with `D:\Apps` and a folder with an exe there, then `apps` lists it.
- [x] **AC2** Given a removable or network drive, then it is skipped.
- [x] **AC3** (failure case) Given a root path that does not exist or cannot be read, then one warning prints and the rest works.
- [x] **AC4** (negative) Given no roots file, then behaviour is as today plus fixed drives' standard folders only.
- [x] **AC5** (offline-root guard) Given a root in `%APPDATA%\CleanVibe\roots.txt` that is on an offline volume, then `orphans --clean --yes` aborts with a message unless the user overrides it.
- [x] **AC-T** Tests with temp folders and a fake drive list.

## Decision notes (user approved)

D10 approved: roots file is `%APPDATA%\CleanVibe\roots.txt`. It must follow `CLEANVIBE_HOME` in tests (never read the real file in tests). Reject OS and system roots: a drive root, `C:\Program Files`, `Program Files (x86)`, `%USERPROFILE%`, `%WINDIR%`. Add negative AC: a roots file with such a line is refused with a message and the line is ignored.

## Out of scope

- Corral (CV-CORRAL-1). Any delete on other drives.

## Implementation notes (fill in after the work)

- What changed: new `apps_roots.go` (`rootsFile` = `CLEANVIBE_HOME\roots.txt` or `%APPDATA%\CleanVibe\roots.txt`, a var like `journalPath`; `readRoots` refuses drive root, Program Files (both), USERPROFILE, WINDIR and relative paths with a message; `fixedDrives` via `GetLogicalDrives` + `driveType`; `rootApps` scans `<drive>\Apps/Games/Programs/Portable` on other fixed drives plus file roots, one message per bad drive or root; `offlineRoots`). `apps --drives` adds `rootApps` to the list. `ownerListFn` and `orphansCmd` always add them (`extraAppsFn`) so root apps own AppData. `orphans --clean --yes` aborts when a roots-file root is on an offline volume unless `--allow-offline-roots`. `scope.Drive` was not replaced: the system drive stays in `folderRoots`, other drives go through `rootApps`. Test guard (`journal_guard_test.go`) redirects `rootsFile` and `extraAppsFn`. README updated.
- How it was verified: `apps_roots_test.go` (positive and negative per AC: AC1 list, AC2 removable/network fake drive types, AC3 missing root and unreadable drive one message, AC4 no file, system-root refusal, offline guard with override, dry run, online root, no file). `go vet`, `go vet -tags crashtest`, `go test -short`, full `go test -count=1` green.
- Known limits: `apps --drives` is opt-in (D10: default only after a test on a real second disk, not done here). No per-drive deny list needed because nothing is deleted off C:. Offline means the volume root cannot be stat-ed. Roots on non-fixed drives are skipped, even if named in the file.
