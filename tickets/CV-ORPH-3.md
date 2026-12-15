# CV-ORPH-3 — Send orphan folders to the Recycle Bin with orphans --clean

| Field | Value |
|---|---|
| **Key** | CV-ORPH-3 |
| **Type** | Story |
| **Priority** | High |
| **Component** | orphans |
| **Labels** | safety, windows, cli, tests |
| **Status** | Done |
| **Source** | `reports/bcuninstaller.md` (leftover removal), `reports/steammover.md` |
| **Depends on** | CV-ORPH-1, CV-ORPH-2, CV-CLEAN-6 |
| **Files** | `orphans.go`, `orphans_clean.go`, `orphans_clean_test.go`, `main.go` (usage only) |

## Problem

**As a** user with AppData folders left by apps I removed
**I want** `orphans` to send the sure ones to the Recycle Bin
**Need to** `orphans-clean-to-recycle-bin`

## Summary

`orphans --clean` acts on the orphan folders that have a score of at least `good`. It is a dry run unless `--yes` is also given. With `--yes` each folder goes to the Recycle Bin, so the user can restore it. The deny list and the keep list (`keep.txt`) apply. A link or junction is never followed. A folder in use, missing, or below `good` is not touched. The command prints one result line per folder and a summary. `--yes` without `--clean` is an error.

## Acceptance criteria

- [x] **AC1** Given a folder with score `good` or higher, when `orphans --clean` runs without `--yes`, then it prints `would recycle` and the folder is unchanged.
- [x] **AC2** Given the same folder, when `orphans --clean --yes` runs, then the folder is sent to the Recycle Bin (by the recycle helper) and the line says `recycled`.
- [x] **AC3** (failure case) Given a folder below `good` (with `--clean` the list starts at `good`, and the clean step also checks the level), when the clean step gets it with `--yes`, then it is not recycled and the line says `skipped`.
- [x] **AC4** (failure case) Given a folder on the deny list or the keep list, when `--clean --yes` runs, then it is not recycled and the line says why.
- [x] **AC5** (failure case) Given a folder that is in use, when `--clean --yes` runs, then it is not recycled and the line says `in use`.
- [x] **AC6** (failure case) Given a folder that is gone before the action, when `--clean --yes` runs, then the line says `missing` and the run goes on.
- [x] **AC7** (failure case) Given a link or junction at the folder path, when `--clean --yes` runs, then it is not followed or recycled.
- [x] **AC8** (failure case) Given the recycle helper fails for one folder, when `--clean --yes` runs, then that line says `failed` with the error and the other folders still run.
- [x] **AC9** Given any run, then the last line is a summary with counts of recycled, skipped and failed folders and the bytes.
- [x] **AC10** (failure case) Given `--yes` without `--clean`, when `orphans` runs, then it returns an error and changes nothing.
- [x] **AC-T** Tests cover AC1–AC10 with temp folders and a fake recycle helper (`go test ./...` passes).

## Out of scope

- Permanent deletion.
- Registry keys of the removed app.
- Folders outside `%LOCALAPPDATA%` and `%APPDATA%`.

## Implementation notes (fill in after the work)

- What changed: `orphans_clean.go` (flag split, verdict checks, per-folder lines, summary, busy test by running exe path); `orphansCmd` calls it; usage text. With `--clean` the minimum level is raised to `good`.
- How it was verified: `TestOrphansClean` with temp folders, a fake Recycle Bin and a real junction made with mklink. The real Recycle Bin was not called.
- Known limits: "in use" means a running exe inside the folder. Open files from other programs are caught only by the Recycle Bin call failing (line says failed).
