# CV-CLEAN-8 — Offer Recycle Bin delete for detected folders

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-8 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | clean |
| **Labels** | safety, windows, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` section 3 item 8 (heuristic folders are risky) |
| **Depends on** | CV-CLEAN-1 |
| **Files** | `clean_recycle.go`, `clean.go`, `clean_recycle_test.go` |

## Problem

**As a** user who cleans "detected" folders found by name only
**I want** to move their contents to the Recycle Bin, not delete them
**Need to** `recycle-bin-for-detected-folders`

## Summary

`clean --all --recycle --yes` sends the contents of each "detected" folder to the Recycle Bin with `SHFileOperationW` (`FOF_ALLOWUNDO`, silent, no confirm). The user can restore a wrong guess. Rules (known paths) are still deleted for good. The deny list, whitelist, recent-file and junction checks run before an entry goes to the bin. A junction entry is removed as a link, not recycled.

## Acceptance criteria

- [x] **AC1** Given a detected folder with 2 files and `--recycle --yes`, when `clean` runs, then the files leave the folder and the folder stays.
- [x] **AC2** Given `--recycle` without `--all`, when `clean` runs, then no detected folder is touched.
- [x] **AC3** (failure case) Given an entry in the whitelist or deny list, when `--recycle --yes` runs, then the entry stays in place and is not sent to the bin.
- [x] **AC4** Given a dry run with `--recycle`, when `clean` runs, then the output says "would recycle" and nothing moves.
- [x] **AC-T** A test on `t.TempDir()` files checks AC1 and AC3 (the test file goes to the real Recycle Bin) (`go test ./...` passes).

## Out of scope

- Restore command. Recycling for known rules.

## Implementation notes (fill in after the work)

- What changed: clean_recycle.go SHFileOperationW (FOF_ALLOWUNDO, silent); --recycle applies to detected folders only; files are batched, 300 per call; empty sub folders stay.
- How it was verified: TestRecycle (two temp files went to the real Recycle Bin).
- Known limits: Empty folders remain after recycle. No restore command.
