# CV-CLEAN-1 — Add hard deny list, junction-safe delete and user whitelist

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-1 |
| **Type** | Story |
| **Priority** | Highest |
| **Component** | clean |
| **Labels** | safety, windows, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` section 4.3, section 2 items 6 and 7 |
| **Depends on** | none |
| **Files** | `clean.go`, `clean_safe.go`, `clean_safe_test.go` |

## Problem

**As a** user who runs `cleanvibe clean --yes`
**I want** the tool to never delete a system folder, my profile, or the target of a junction
**Need to** `deny-list-junction-safe-delete-whitelist`

## Summary

Today `clean` calls `os.RemoveAll` on each child of a folder, with no check of the folder itself. A cache folder that is really a junction would make `os.ReadDir` list, and `clean` delete, the contents of the junction target. A rule path that points at a drive root or the user profile would delete personal data.
First a test builds a temp junction and records how `os.RemoveAll` and `filepath.WalkDir` treat it (result goes in the notes below). Then `clean` uses its own delete walk: `Lstat` every entry, remove a link (junction or symlink) as a link and never descend, clear the read-only attribute, and check a hard deny list and a whitelist before each delete.
Deny list: drive roots, the user profile root and its standard folders (Documents, Desktop, Downloads, Pictures, Videos, Music, OneDrive), `AppData`, `Local`, `Roaming`, `ProgramData`, the `Users` folder, `Program Files` (both) and the whole Windows folder except a short allow list (Temp, SoftwareDistribution\Download, Minidump, Prefetch, Logs, LiveKernelReports). Whitelist file: `%APPDATA%\CleanVibe\keep.txt`, one path per line, `#` comments, case-insensitive, a path keeps itself and everything below it.
Out of scope: 8.3 short-name mapping, parent-handle locking against races (TOCTOU).

## Acceptance criteria

- [x] **AC1** Given a temp folder that holds a junction to a second temp folder with a file, when the delete walk runs on the first folder, then the junction is removed, the second folder and its file still exist.
- [x] **AC2** Given a clean target path that is itself a junction, when `clean --yes` processes it, then nothing is deleted and the item is reported as skipped (link).
- [x] **AC3** (failure case) Given a path that is a drive root, the profile root, `%WINDIR%`, `Program Files` or `Documents`, when the delete walk is asked to process it or one of its children in the deny list, then nothing is deleted and the denied count rises.
- [x] **AC4** Given a `keep.txt` line for a file or folder inside a target, when `clean --yes` runs, then that file or folder and its parent folders stay, and other files are deleted.
- [x] **AC5** Given a read-only file in a target, when `clean --yes` runs, then the file is deleted.
- [x] **AC-T** Tests in `clean_safe_test.go` cover AC1–AC5 using `t.TempDir()` only, and a test records the Go junction behaviour (`go test ./...` passes).

## Out of scope

- Reboot delete of locked files (see CV-CLEAN-4).
- Running-app check (see CV-CLEAN-3).

## Implementation notes (fill in after the work)

- What changed: Own delete walk in clean_safe.go (clOpts.eat): Lstat every entry, links removed as links and never entered, read-only cleared, deny list (clDenied) and keep.txt (clLoadKeep) checked per entry. Spike result: on Go 1.27 os.RemoveAll and filepath.WalkDir do NOT follow a junction (Lstat gives ModeIrregular, WalkDir does not enter it, RemoveAll removes the link, target survives). The real hole was a clean root that is itself a junction (old code read it with os.ReadDir through the link); that is now skipped.
- How it was verified: go test: TestGoJunctionBehaviour, TestEatJunctionNotFollowed, TestRootJunctionSkipped, TestDenied, TestDeniedStopsDelete, TestKeepList, TestReadOnlyDeleted (real mklink /J in t.TempDir).
- Known limits: 8.3 short names not mapped in deny or keep lists. No parent-handle lock (TOCTOU race). Children of Documents/Downloads are not denied, only the folders themselves. Other reparse points (OneDrive placeholders) are treated as links: removed, size not counted.
