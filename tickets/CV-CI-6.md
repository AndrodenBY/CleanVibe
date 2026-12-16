# CV-CI-6 — Two-volume integration test with a VHDX or second drive

| Field | Value |
|---|---|
| **Key** | CV-CI-6 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | tests, ci, windows |
| **Status** | To Do |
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

- [ ] **AC1** Given an elevated shell, when `scripts/twovol.ps1` runs, then a drive letter appears, tests run, and the VHDX is gone afterwards.
- [ ] **AC2** Given a real move to the second volume, then the source is a junction, the target has all files, and undo restores them.
- [ ] **AC3** (failure case) Given a test failure or Ctrl+C, then the VHDX is still detached and deleted.
- [ ] **AC4** (negative) Given a non-elevated shell, then the script prints "needs admin" and exits with a skip code, not a failure.
- [ ] **AC5** Given CI, then the job runs on `windows-latest` and is green.
- [ ] **AC-T** The script is itself the check. The tests under `-tags twovol` cover AC2.

## Out of scope

- Testing on network or removable drives.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
