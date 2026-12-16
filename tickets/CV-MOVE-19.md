# CV-MOVE-19 — Refuse non-NTFS target volumes in move preflight

| Field | Value |
|---|---|
| **Key** | CV-MOVE-19 |
| **Type** | Story |
| **Priority** | High |
| **Component** | move |
| **Labels** | move, preflight, ntfs, safety |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (section 8) and `doc-recheck.md` (section 7, Q1 & Q3: NTFS-only target check; Program Files rule dropped) |
| **Depends on** | CV-MOVE-10 |
| **Files** | `move_space.go` (or `move.go`; the volume helper `volumeOf` is in `move_path.go`), tests, `docs/move.md` |

## Problem

**As a** user moving an installed app to a secondary or external drive
**I want** preflight to verify that the destination volume is formatted as NTFS before copying any files
**Need to** `ntfs-target-check`

## Summary

Moves must not fail or silently drop DACLs, timestamps and junction rollback guarantees on `exFAT` or `FAT32` drives. `robocopy /COPY:DATS` (and `/COPYALL` as admin) requires the destination filesystem to support NTFS security descriptors, and future reverse/junction operations require reparse point support. Query the target volume root with `windows.GetVolumeInformation` during move preflight (via an injectable hook for unit tests). Refuse the move before any copy or folder creation whenever the filesystem name is not `NTFS` (case-insensitive). Do not add any artificial non-admin `Program Files` refusal; Windows ACLs already enforce write access naturally.

## Acceptance criteria

- [ ] **AC1** Given a target path on an `NTFS` volume, then preflight passes the filesystem check.
- [ ] **AC2** (negative) Given a target path on an `exFAT` or `FAT32` volume, then preflight refuses before copying or creating folders and prints the detected filesystem name (`NTFS required, got exFAT`).
- [ ] **AC3** (failure case) Given `GetVolumeInformation` fails (for example, unplugged drive or invalid volume root), then preflight aborts cleanly with the underlying Win32 error and writes no journal entry.
- [ ] **AC-T** Unit tests for `NTFS` pass, `exFAT`/`FAT32` refusal, and volume-query error handling; document the NTFS requirement in `docs/move.md`.

## Decision notes (user approved)

Q3 approved: drop the artificial non-admin `Program Files` preflight block (`/COPY:DATS` already preserves DACLs). Keep strictly the `NTFS` target volume check (`CV-MOVE-20` cancelled).

## Out of scope

- `ReFS` support (can be revisited if requested; refuse non-`NTFS` for now).
- Blocking non-admin moves out of `C:\Program Files`.

## Implementation notes (fill in after the work)

- What changed: `move.go` gets the hook `fsNameOf` (default `volumeFSName`: `GetVolumePathName` then `GetVolumeInformation`) and a check at the end of `preflight`. Name must equal `NTFS` (case-insensitive), else `NTFS required, got <name>`. Query error is wrapped with `%w`. Preflight runs before the journal, copy and folder creation. `docs/move.md` check 5a added. Tests in new file `move_ntfs_test.go`.
- How it was verified: tests for NTFS and `ntfs` pass; exFAT, FAT32, ReFS refused with no journal and unchanged src/dst; `ERROR_NOT_READY` from the query refused with the Win32 error and no journal; real query on a temp folder. `go vet` (both tag sets) and `go test -short ./...` pass.
- Known limits: ReFS refused (out of scope). The check applies to same-volume moves too (the volume is the target). Not tested on a real exFAT drive.
