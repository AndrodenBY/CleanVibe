# CV-CLEAN-13 — Harden --on-reboot

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-13 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | clean |
| **Labels** | safety, windows |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-MOVE-10 |
| **Files** | `clean_locked.go`, `clean_locked_test.go`, `docs/rules.md` |

## Problem

**As a** admin who uses `clean --on-reboot`
**I want** queued deletions to name the real file, not a path that can change before the reboot
**Need to** `on-reboot-canonical`

## Summary

Admin is already required (`clean.go:221`, `clean_locked.go:29`). `MoveFileEx(DELAY_UNTIL_REBOOT)` stores a string that the system resolves at boot. Before queuing: resolve the final path (CV-MOVE-10 helper), queue the final path, and refuse if any ancestor is a reparse point. Print how many entries were queued. Low risk (same-user attacker, narrow), so keep it small.

## Acceptance criteria

- [x] **AC1** Given a locked file in a normal folder, then the final path is queued (the fake `clRebootFn` records it).
- [x] **AC2** Given an ancestor that is a junction, then nothing is queued and the file counts as locked.
- [x] **AC3** (failure case) Given a non-admin run, then nothing is queued (as today).
- [x] **AC-T** Tests for AC1-AC3.

## Out of scope

- Reading or editing existing `PendingFileRenameOperations` entries.

## Additional acceptance criteria (doc recheck, user approved)

- [x] **AC4** Given a non-elevated run, then `clean --on-reboot` is refused early with a clear message (nothing queued).
- [x] **AC5** (negative) Given a directory target, then it is refused (regular files only).
- [x] **AC6** (failure case) Given a file whose parent folders are outside `%USERPROFILE%` and grant write access to non-admin users, then it is refused. This stops a `SYSTEM` junction swap through `PendingFileRenameOperations`.

## Implementation notes (fill in after the work)

- What changed: `clean_locked.go` now has `clNeedAdmin` (AC4, called first in `clCleanWith`; replaces `clWarnReboot`) and `clRebootTarget` (regular file, no reparse-point ancestor, `finalPath` result queued, and outside `%USERPROFILE%` no ancestor where `clNonAdminCanSwap` finds an Everyone/Users/Authenticated Users ACE with delete, delete-child, write-DAC/owner or generic write/all). Refusals count the file as locked and add a message. `docs/rules.md` has a new section.
- How it was verified: `TestClean_OnRebootHardening` (AC1, AC2, AC5, AC6 positive and negative, real icacls DACLs), `TestClean_LockedFiles` AC3 (refusal). `clRebootFn` is faked, so no real MoveFileEx. go vet (also crashtest), short tests and the full suite pass.
- Known limits: the DACL check ignores deny ACEs, groups other than the three well-known SIDs, and ACE types other than allow. Add-file/add-subdirectory rights are not treated as swap rights (else C:\ would refuse everything). The check is not atomic with the boot-time resolution.
