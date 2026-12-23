# CV-CLEAN-22 — Refuse a reboot delete below a folder that a standard user controls

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-22 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | clean |
| **Labels** | safety, security, windows |
| **Status** | Done |
| **Source** | docs/audit-2026-12-18.md C2. The missing right was reproduced with a test, the attack itself was not run |
| **Depends on** | none |
| **Files** | clean_locked.go, clean_reboot_acl_test.go, clean_locked_test.go |
| **Wave** | 9 |

## Problem

**As a** user who runs `clean --on-reboot` as admin
**I want** no other account to redirect the delete
**Need to** `reboot-delete-acl-check`

## Summary

`--on-reboot` queues a locked file, and Windows deletes it as SYSTEM at the next start. `clNonAdminCanSwap` must refuse a folder that a non-admin can swap for a junction. It checks only the groups Everyone, Users and Authenticated Users. A folder that a standard user created gives full control to the SID of that user, so the check passes. The owner of a folder can also change its permissions without any entry.

Turn the check around: trust only a short list of admin accounts, and refuse each other account that has one of the listed rights.

## Acceptance criteria

- [x] **AC1** Given a folder that gives full control to a normal user SID, when it is checked, then it is reported as swappable.
- [x] **AC2** Given a folder owned by a normal user with no entry for that user, when it is checked, then it is reported as swappable.
- [x] **AC3** Given folders where only SYSTEM, Administrators or TrustedInstaller have these rights and own them, when they are checked, then they are accepted. This includes the real parents of `C:\Windows\Temp`, read only.
- [x] **AC4** Given an inherit-only entry, such as CREATOR OWNER, when the folder is checked, then this entry does not count for the folder itself.
- [x] **AC5** (failure case) Given a folder whose owner or permissions cannot be read, or an allow entry of a type that the check does not understand, when it is checked, then the file is not queued.
- [x] **AC6** Given a refused file, when `clean` ends, then the output says why, as today, and the other files are still handled.
- [x] **AC-T** Tests cover AC1 to AC6 with temp folders. No test queues a real reboot delete (`go test ./...` passes).

## Out of scope

- The exception for paths under `%USERPROFILE%`. It is a deliberate choice in the code, and without it `--on-reboot` does almost nothing for a user profile. Write the remaining risk in the notes, so that the user can decide.
- Documentation.

## Technical leads (check them, do not assume)

- `GetNamedSecurityInfo` can return the owner together with the DACL.
- Check what the root of `C:` gives to Authenticated Users on a normal system. The check must not start to refuse every path because of it.

## Implementation notes (fill in after the work)

- What changed:
  - `clNonAdminCanSwap` reads the owner together with the DACL. It trusts only SYSTEM, Administrators and TrustedInstaller. Any other owner, or any other SID with one of the listed rights, means "swappable". The list of rights is the same as before.
  - Inherit-only entries do not count. Deny entries are ignored, which can only refuse more. Every other entry type is an error, and `clRebootTarget` refuses on an error, as before.
  - The check of the descriptor is a separate function, `clSDCanSwap`. A test cannot give a folder to SYSTEM without admin, so the tests pass descriptors in text form to it.
  - `clRebootTarget` did not change.
  - `clean_locked_test.go` was added to Files. Its "real DACL" case expected that full control for the current user is safe, which is this bug. The case is removed, and the new test file covers its other parts. The "resolved name" case passed only because of this bug: its fake also renamed the profile root, so the test did not use the profile exception. The fake now changes only the name of the file.
- How it was verified:
  - `clNonAdminCanSwap(t.TempDir())` returned false on the old code, so the first test failed. It passes now.
  - AC1, AC2, AC4: descriptors in text form for each listed right, each owner and inherit-only entries. AC1 also uses a real temp folder.
  - AC3: the real `C:\Windows` and `C:\` are accepted (read only). `C:\` gives Authenticated Users a delete right only as an inherit-only entry, plus "add folder" on the root itself. Neither one counts.
  - AC5: a real temp folder whose permissions cannot be read, a missing folder, and a callback allow entry. A run of `clean` with a fake reboot queue queues nothing.
  - AC6: a real locked file in a temp folder is refused with the reason in the messages, and the next file is deleted.
  - `gofmt -l .` and `go vet ./...` are clean. Every test passes without `-short`, not elevated. The full suite ran as six parallel groups of the same code, not as one `go test ./...` command. Five tests skip, none of them from this ticket.
- Known limits:
  - The permissions of `C:\Windows\Temp` itself cannot be read without admin. The test logs this and checks the folder only in an elevated run. No elevated run was done.
  - **`%USERPROFILE%` exception (user decision):** a path under the profile of the user is queued without this check. The user, and each program that runs as this user without admin rights, can change these folders. Such a program can wait for `clean --on-reboot`, then replace a parent folder with a junction before the restart. SYSTEM then deletes a file with the same name in the target folder, which the program itself could not delete. The program must already run as this user, and it controls only which existing file is deleted. Without the exception, `--on-reboot` refuses almost every file in the profile. The safe alternatives are to remove the exception, or to show a warning.
  - More paths are refused than before. Examples are folders that the user created on a data drive, and folders in `C:\Windows\Temp` that a standard user owns. Domain Admins and other admin accounts by name are not trusted.
  - The rights "write data" and "write attributes" are not in the list. An account with one of them can turn an *empty* folder into a junction. The folder holds the locked file at the time of the check, so the account must first be able to empty it. This was found by reading, not tested.
  - The check runs at queue time. An admin can change the permissions before the restart.
