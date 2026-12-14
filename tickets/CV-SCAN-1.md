# CV-SCAN-1 — Make scan and sizing never follow junctions

| Field | Value |
|---|---|
| **Key** | CV-SCAN-1 |
| **Type** | Bug |
| **Priority** | Highest |
| **Component** | scan |
| **Labels** | safety, windows, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` section 4.3 |
| **Depends on** | CV-CLEAN-1 |
| **Files** | `clean.go`, `clean_safe.go`, `clean_safe_test.go` |

## Problem

**As a** user who runs `cleanvibe scan`
**I want** sizes and found folders to count only real files inside the folder, never a junction target
**Need to** `scan-never-follow-junction`

## Summary

`scan` walks `%LOCALAPPDATA%` and `%APPDATA%` and checks `d.Type()&fs.ModeSymlink`. A junction is not a symlink in Go, so that check never matches a junction. The code is safe today only because Go 1.27 reports a junction as `ModeIrregular`, which `WalkDir` does not enter. A known path that is itself a junction is also read through `os.Stat` and `dirSize`, so its target size is counted.
The scan uses the same junction-safe walk as `clean` (CV-CLEAN-1): reparse-point attribute check on every entry, no descent, a root that is a link is skipped and shown as "link". `util.go` `dirSize` stays unchanged because other areas use it.

## Acceptance criteria

- [x] **AC1** Given a temp folder with a junction to a folder that holds a 1 MB file, when the scan size walk runs on the temp folder, then the junction target size is not counted.
- [x] **AC2** Given a name-based "detected" search root with a `Cache` folder behind a junction, when `scan` runs, then that `Cache` folder is not listed and not entered.
- [x] **AC3** (failure case) Given a known path that is itself a junction, when `scan` runs, then the path is listed as skipped with the reason "link" and size 0. No error and no crash.
- [x] **AC-T** A test covers AC1–AC3 with `t.TempDir()` and a real junction made with `mklink /J` (`go test ./...` passes).

## Out of scope

- Changing `dirSize` in `util.go`.

## Implementation notes (fill in after the work)

- What changed: Scan uses the same dry walk (clItem.measure) and the detected walk checks the reparse attribute; a root link is skipped and the item gets Skip=link.
- How it was verified: TestRootJunctionSkipped, TestDetectSkipsJunction.
- Known limits: util.go dirSize unchanged (still used by apps/move).
