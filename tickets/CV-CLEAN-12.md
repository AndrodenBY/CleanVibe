# CV-CLEAN-12 — Never let the Recycle Bin delete permanently (quota guard)

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-12 |
| **Type** | Bug |
| **Priority** | Highest |
| **Component** | clean |
| **Labels** | safety, data-loss, windows |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | `clean_recycle.go`, `clean_safe.go`, `orphans_clean.go`, new `clean_recycle_quota.go`, tests, `docs/rules.md` |

## Problem

**As a** user who runs `clean --recycle` or `orphans --clean --yes` and expects to restore files
**I want** an item that is too big for the Recycle Bin to be skipped with a message, never deleted for good
**Need to** `recycle-quota-guard`

## Summary

`clRecycle` calls `SHFileOperationW` with `FOF_ALLOWUNDO|FOF_NOCONFIRMATION|FOF_SILENT`. When an item is larger than the bin capacity, the shell may delete it permanently, and the no-confirmation flag hides the prompt (verify on a drive with a small bin quota). `orphans --clean` sends whole folders, so the risk is highest there. Step 1 is an experiment: reproduce on a small test volume (VHDX or small quota) and write the result in this ticket. Step 2: before each batch, read the bin capacity for the item's volume (registry `BitBucket\Volume\{guid}` `MaxCapacity`, or `SHQueryRecycleBin` plus the volume size) and skip items whose size exceeds it, or whose batch would exceed the free capacity. A skipped item counts in the summary with the reason.

## Acceptance criteria

- [x] **AC1** Given a file smaller than the bin capacity, when `clean --recycle --yes` runs, then it is recycled as today and the result lines are unchanged.
- [x] **AC2** Given a folder larger than the bin capacity, when `orphans --clean --yes` runs, then it is skipped with "too big for the Recycle Bin" and still exists on disk.
- [x] **AC3** (failure case) Given the capacity cannot be read, when a recycle runs, then the tool refuses to recycle (fail closed) and says why. Nothing is deleted.
- [x] **AC4** Given a batch whose total exceeds the capacity but each item fits, then items are split or the overflow is skipped, never deleted.
- [x] **AC-T** Unit tests with a fake capacity function (positive: AC1, AC4; negative: AC2, AC3). One manual or CI check on a small-quota volume records the real shell behaviour (see CV-CI-6).

## Out of scope

- Moving to `IFileOperation` (batching exists already). Changing which folders `orphans --clean` selects.

## Implementation notes (fill in after the work)

- What changed: new `clean_recycle_quota.go` (`recycleGuard`, `recycleCapFn`, real `recycleCapacity`: registry `BitBucket\Volume\{guid}` `MaxCapacity` / `NukeOnDelete`, default 10% of volume if unset, `SHQueryRecycleBin` for used bytes). `clOpts.flush` (`clean_safe.go`) and `orphansClean` (`orphans_clean.go`) call the guard before `clRecycleFn`. Skipped items stay on disk: `clean` reports them as `error: skipped <path>: <reason>` and counts them in Errors (so the line is never hidden); `orphans` prints `skipped ... (too big for the Recycle Bin ...)`. Capacity unreadable or bin disabled = nothing recycled (fail closed). `docs/rules.md` has a short section. Decision D8: skip and report, no prompts.
- How verified: `clean_recycle_quota_test.go` with a fake `recycleCapFn` (AC1, AC4 positive; AC2, AC3 negative; flush and orphans paths; `clRecycleFn` always faked). `go vet`, `go test -short ./...` green. `TestRecycleCapacityReal` reads the real bin of the system drive (read-only). Step 1 done through CV-CI-6 (`TestClean_TwoVol_SmallQuotaGuard`, elevated, 2026-12-17): on a VHDX volume with `MaxCapacity` 1 MB, the guard skips a 5 MB file. The real `SHFileOperation` (our flags: allow undo, no confirm, silent) on that file returned no error, the file was gone, and the bin of that volume held 0 bytes before and after. So the shell deleted it permanently without asking: the premise of this ticket is confirmed.
- Known limits: sizes of `clean` items are summed per file, so a big folder in `--recycle` mode is checked file by file (each file against the capacity, the batch against free space). Windows may purge old bin items itself when full; we skip instead, which is stricter. Unset `MaxCapacity` assumes the 10% default (unverified on all Windows versions). Network/other volumes without a GUID fail closed.
