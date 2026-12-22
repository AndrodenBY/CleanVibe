# CV-ORPH-9 — Do not list data of installed vendors or user documents for recycling

| Field | Value |
|---|---|
| **Key** | CV-ORPH-9 |
| **Type** | Bug |
| **Priority** | Highest |
| **Component** | orphans |
| **Labels** | safety, windows, tests |
| **Status** | Done |
| **Source** | `docs/audit-2026-12-18.md` O1, O2, O6. Reproduced on 22 Dec 2026. |
| **Depends on** | |
| **Files** | orphans.go, internal/orphan/score.go, internal/orphan/owner.go, orphans_test.go, orphans_clean_test.go, orphans_markers_test.go, internal/orphan/orphan_test.go |
| **Wave** | 4 |

## Problem

**As a** user who runs `orphans --clean --yes`
**I want** folders of installed vendors and folders with my documents to stay
**Need to** `orphans-keep-owned-data`

## Summary

`candidates` replaces a vendor folder by its children. `ScoreFolder` then matches only the child's own name, so the installed vendor gives no credit. With an installed app of publisher `Adobe`, `%APPDATA%\Adobe\CameraRaw` untouched for 90 days scores `good`. `classify` returns `config` for every Roaming folder, so a folder that holds only a `.docx` is recycled without `--include-userdata`. A 2-character name such as `go` never matches its installed app. On the reference machine, `Docker\extensions` is listed although Docker is installed.

Give a child of an installed vendor's folder a strong negative record, so it stays below `good` unless a snapshot proves that its app was uninstalled. Return `config` only when the content supports it.

## Acceptance criteria

- [x] **AC1** Given an installed app with publisher `Adobe` and `Roaming\Adobe\CameraRaw` untouched for 200 days, when orphans are scored, then the folder is below `good`, and a record names the installed vendor.
- [x] **AC2** Given the same folder with only cache folders inside, when it is scored, then it is still below `good`.
- [x] **AC3** (negative) Given a snapshot that shows the child's app as uninstalled, when it is scored, then the folder can still reach `good`.
- [x] **AC4** Given a Roaming folder with a file that is not a known settings, cache or log type (for example `.docx`, `.jpg`, `.xmp`, `.txt`, `.md`), when it is classified, then the class is `userdata`, and `--clean --yes` skips it without `--include-userdata`.
- [x] **AC5** (negative) Given a Roaming folder with only settings files, then the class stays `config`. With only cache folders, it stays `cache`.
- [x] **AC6** Given the installed app `Go Programming Language` with `go.exe`, when `Roaming\go` is scored, then it is owned and not listed. Short names match exactly only, never by substring.
- [x] **AC7** (negative) Given a folder with no installed app or vendor, then it is still found as before.
- [x] **AC-T** Tests cover AC1-AC7 with temp folders and a fake recycle function (`go test ./...` passes).

## Out of scope

- Reading MSIX packages (O7), registry apps without a folder (O3), offline drives (O4).

## Implementation notes (fill in after the work)

- What changed:
  - `ScoreFolder` gives -5 to a child of a folder that an installed app or publisher owns by exact name. The record names the folder and the app. A snapshot match on the child removes the penalty. The rule is in `ScoreFolder`, so it also covers `LocalLow\Vendor\App`.
  - `gatherFacts` sets the new fact `HasOther` for a file that is not a known settings, cache or log type, for a link, and for an entry it cannot read. `classify` returns `userdata` for it, before `cache` and `config`. Files below a cache, log, temp or crash folder do not set it. The rule applies to Local folders too.
  - `Match` accepts an exact match of any length. The substring match still needs 5 characters.
  - A symlink no longer hides the files after it in the walk (`SkipDir` on a file skipped the rest of the folder).
  - Added to Files: `orphans_markers_test.go`. Two of its cases expected `config` for a folder with a `.sav` or `.txt` file, which AC4 changes. Two old expectations in `orphans_test.go` changed for the same reason (vendor child `Leftover`, test data `a.txt`).
- How it was verified:
  - AC1, AC2, AC4, AC6, AC7: `TestOrphans_CleanKeepsOwnedData` through `orphansCmd` with a fake recycle function. AC3: `TestOrphans_CleanVendorChildGone`. AC4, AC5: `TestOrphans_ClassifyRoamingContent`. AC1-AC3, AC6, AC7: `TestOrphans_ScoreVendorChild`, `TestOrphans_MatchShortNames`.
  - These five tests fail on the old source and pass on the new source.
  - `gofmt -l .`, `go vet ./...` and `go test -short ./...` pass.
  - Dry run of `orphans --clean` on the reference machine: `Docker\extensions` and `Roaming\go` are gone from the list. "Would recycle" went from 10 to 5 folders.
- Known limits:
  - `TestOrphans_ClassifyFileAfterSymlink` skips without the symlink privilege, so the symlink change was not run on the reference machine.
  - A document with a settings extension (`.json`, `.xml`, `.yaml`) still counts as settings. Any file below a cache, log, temp or crash folder still counts as cache.
  - A settings file with no extension or an unknown one (`komorebi`, `FlowLauncher`) makes the folder `userdata`. It then needs `--include-userdata`.
  - AC3 needs a snapshot app with the same name as the child folder. `Adobe Camera Raw` does not match `Adobe\CameraRaw`, so that folder stays.
