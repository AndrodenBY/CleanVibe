# CV-CLEAN-13 — Harden --on-reboot

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-13 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | clean |
| **Labels** | safety, windows |
| **Status** | To Do |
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

- [ ] **AC1** Given a locked file in a normal folder, then the final path is queued (the fake `clRebootFn` records it).
- [ ] **AC2** Given an ancestor that is a junction, then nothing is queued and the file counts as locked.
- [ ] **AC3** (failure case) Given a non-admin run, then nothing is queued (as today).
- [ ] **AC-T** Tests for AC1-AC3.

## Out of scope

- Reading or editing existing `PendingFileRenameOperations` entries.

## Additional acceptance criteria (doc recheck, user approved)

- [ ] **AC4** Given a non-elevated run, then `clean --on-reboot` is refused early with a clear message (nothing queued).
- [ ] **AC5** (negative) Given a directory target, then it is refused (regular files only).
- [ ] **AC6** (failure case) Given a file whose parent folders are outside `%USERPROFILE%` and grant write access to non-admin users, then it is refused. This stops a `SYSTEM` junction swap through `PendingFileRenameOperations`.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
