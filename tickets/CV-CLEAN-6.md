# CV-CLEAN-6 — Reuse scan sizes in clean and skip very recent Temp files

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-6 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | performance, safety, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` sections 4.3 and 4.5 |
| **Depends on** | CV-CLEAN-1, CV-CLEAN-2 |
| **Files** | `clean.go`, `clean_safe.go`, `clean_safe_test.go` |

## Problem

**As a** user with large cache folders
**I want** `clean` to walk each folder once and keep files that were just written
**Need to** `reuse-scan-size-skip-recent-files`

## Summary

The scan is a dry run of the same delete walk, so it gives size and file count with one walk. `clean` takes those items and does not walk again for sizes. In a real run the delete walk counts the bytes it removes. A rule can set `min_age_hours`. Files with a newer modification time are kept, are counted as "recent" and are not in the size. The Temp rules use 1 hour.

## Acceptance criteria

- [x] **AC1** Given a folder with a 1-minute-old file and a 2-day-old file, when a rule has `min_age_hours: 1`, then the dry-run size counts only the old file.
- [x] **AC2** Given the same folder, when the real delete runs, then the new file still exists and the old file is gone.
- [x] **AC3** (failure case) Given a file whose modification time is in the future, when the walk runs, then the file is treated as recent and is kept.
- [x] **AC4** Given a dry run of `clean`, when it finishes, then it used the sizes from the scan pass and did no extra size walk (counted with a walk counter in the test).
- [x] **AC-T** Tests cover AC1–AC4 with `t.TempDir()` and `os.Chtimes` (`go test ./...` passes).

## Out of scope

- A `--min-age` command-line flag.

## Implementation notes (fill in after the work)

- What changed: Scan = dry walk of the same code; clean reuses item sizes (no extra walk, clWalks counter). min_age_hours on rules (Temp rules: 1 hour); newer or future-dated files are kept and counted as recent.
- How it was verified: TestMinAgeAndFutureFile, TestDryRunThenRealRun (walk counter).
- Known limits: No --min-age flag.
