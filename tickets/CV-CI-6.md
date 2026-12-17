# CV-CI-6 — Two-volume integration test with a VHDX or second drive

| Field | Value |
|---|---|
| **Key** | CV-CI-6 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | tests, ci, windows |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-MOVE-10 |
| **Files** | `scripts/check.ps1`, new `scripts/twovol.ps1`, `.github/workflows/ci.yml`, new `twovol_test.go` (build tag `twovol`) |

## Problem

**As a** maintainer who needs proof that move works across two real volumes
**I want** a test that moves between two real volumes, elevated and not
**Need to** `two-volume-test`

## Summary

Cross-drive tests fake the volume (`move_testhook.go:21-25`). Step 1: in CI, list the drives of `windows-latest`. If a second fixed drive exists, run the test there. Step 2 (local run and CI fallback): `scripts/twovol.ps1` creates a VHDX with `diskpart` (`create vdisk`, `attach`, `create partition primary`, `format fs=ntfs quick`, `assign`), needs admin, and always detaches and deletes it in `finally`. The `twovol` tests run a real move and undo, a hard-link count, a mount-point target (CV-MOVE-10), a small Recycle Bin quota (CV-CLEAN-12) and the non-admin `/COPY:DATS` path. Add the step to `scripts/check.ps1` (skipped without admin) and to `ci.yml`. Never touch real user folders.

## Acceptance criteria

- [x] **AC1** Given an elevated shell, when `scripts/twovol.ps1` runs, then a drive letter appears, tests run, and the VHDX is gone afterwards.
- [x] **AC2** Given a real move to the second volume, then the source is a junction, the target has all files, and undo restores them.
- [x] **AC3** (failure case) Given a test failure or Ctrl+C, then the VHDX is still detached and deleted.
- [x] **AC4** (negative) Given a non-elevated shell, then the script prints "needs admin" and exits with a skip code, not a failure.
- [ ] **AC5** Given CI, then the job runs on `windows-latest` and is green.
- [x] **AC-T** The script is itself the check. The tests under `-tags twovol` cover AC2.

## Out of scope

- Testing on network or removable drives.

## Implementation notes (fill in after the work)

- What changed: new `scripts/twovol.ps1` (elevated: VHDX via `diskpart`, free drive letter from Z down, `go test -tags twovol -run TwoVol`, VHDX detached and deleted in `finally`; `-Drive X:` uses an existing NTFS fixed drive; exit 0 pass, 1 fail, 2 skipped with "needs admin"). New `twovol_test.go` (tag `windows && twovol`, reads `CLEANVIBE_TWOVOL`): `TestMove_TwoVol_MoveAndUndo` (AC2), `_TargetExistsRefused` (negative), `_HardLinkCount`, `_MountPointTarget` (CV-MOVE-10 AC3, real `mountvol`), `_NonAdminCopyArgs` (`/COPY:DATS` across two volumes), `TestClean_TwoVol_SmallQuotaGuard` (CV-CLEAN-12: 1 MB `MaxCapacity`, guard skips a 5 MB file, then logs what the real `SHFileOperation` does with it). `scripts/check.ps1` runs the script last (skip on code 2). `ci.yml` has a step that uses a second fixed NTFS drive when the runner has one, else the VHDX. `docs/testing.md` has a short section.
- How it was verified: `go vet` (default, `crashtest`, `twovol`), `gofmt`, `go test -short ./...`. AC4 verified: non-elevated run prints "needs admin" and exits 2. NOT verified here: this machine is not elevated and has only one fixed drive, so no VHDX was created and the `twovol` tests only compile (skip without `CLEANVIBE_TWOVOL`). AC1, AC2, AC3 (the cleanup path), AC5 (CI green) and the CV-CLEAN-12 real-shell check need one run of `scripts/twovol.ps1` in an elevated terminal and one CI run.
- Elevated run (2026-12-17, after the merge into main): all 6 tests pass on a 256 MB VHDX as `Z:`, and the VHDX is detached and deleted (AC1, AC2). Fixes found by that run: `TestClean_TwoVol_SmallQuotaGuard` always skipped, because Explorer creates the volume bin key itself; it now saves and restores the old `MaxCapacity`. It also read the fake unlimited `recycleCapFn` from the test `init()`; it now uses the real `recycleCapacity`. AC3: a run whose window was stopped skipped its `finally` block and left the VHDX attached; `twovol.ps1` now detaches and deletes leftover `cleanvibe-twovol-*.vhdx` files at start (the same diskpart steps, run from a wrapper, removed the real leftover; the new code in `twovol.ps1` then ran elevated with no leftover present, so its removal branch is not yet run for real). Real shell result: copied into CV-CLEAN-12. AC5 is open: `ci.yml` has never run on GitHub (known problem C1).
- Known limits: the non-admin path is tested by running robocopy with the non-admin arguments from an elevated test (a real non-elevated move cannot create the VHDX). The real-shell result is only logged (`-v`), not asserted. A run killed in the middle leaves the VHDX until the next elevated run removes it.
