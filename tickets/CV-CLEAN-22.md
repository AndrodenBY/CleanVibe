# CV-CLEAN-22 — Refuse a reboot delete below a folder that a standard user controls

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-22 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | clean |
| **Labels** | safety, security, windows |
| **Status** | To Do |
| **Source** | docs/audit-2026-12-18.md C2. The missing right was reproduced with a test, the attack itself was not run |
| **Depends on** | none |
| **Files** | clean_locked.go, clean_reboot_acl_test.go |
| **Wave** | 9 |

## Problem

**As a** user who runs `clean --on-reboot` as admin
**I want** no other account to redirect the delete
**Need to** `reboot-delete-acl-check`

## Summary

`--on-reboot` queues a locked file, and Windows deletes it as SYSTEM at the next start. `clNonAdminCanSwap` must refuse a folder that a non-admin can swap for a junction. It checks only the groups Everyone, Users and Authenticated Users. A folder that a standard user created gives full control to the SID of that user, so the check passes. The owner of a folder can also change its permissions without any entry.

Turn the check around: trust only a short list of admin accounts, and refuse each other account that has one of the listed rights.

## Acceptance criteria

- [ ] **AC1** Given a folder that gives full control to a normal user SID, when it is checked, then it is reported as swappable.
- [ ] **AC2** Given a folder owned by a normal user with no entry for that user, when it is checked, then it is reported as swappable.
- [ ] **AC3** Given folders where only SYSTEM, Administrators or TrustedInstaller have these rights and own them, when they are checked, then they are accepted. This includes the real parents of `C:\Windows\Temp`, read only.
- [ ] **AC4** Given an inherit-only entry, such as CREATOR OWNER, when the folder is checked, then this entry does not count for the folder itself.
- [ ] **AC5** (failure case) Given a folder whose owner or permissions cannot be read, or an allow entry of a type that the check does not understand, when it is checked, then the file is not queued.
- [ ] **AC6** Given a refused file, when `clean` ends, then the output says why, as today, and the other files are still handled.
- [ ] **AC-T** Tests cover AC1 to AC6 with temp folders. No test queues a real reboot delete (`go test ./...` passes).

## Out of scope

- The exception for paths under `%USERPROFILE%`. It is a deliberate choice in the code, and without it `--on-reboot` does almost nothing for a user profile. Write the remaining risk in the notes, so that the user can decide.
- Documentation.

## Technical leads (check them, do not assume)

- `GetNamedSecurityInfo` can return the owner together with the DACL.
- Check what the root of `C:` gives to Authenticated Users on a normal system. The check must not start to refuse every path because of it.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
