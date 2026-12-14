# CV-ORPH-1 — Add `cleanvibe orphans` report command

| Field | Value |
|---|---|
| **Key** | CV-ORPH-1 |
| **Type** | Story |
| **Priority** | High |
| **Component** | orphans |
| **Labels** | safety, cli, windows, tests |
| **Status** | Done |
| **Source** | `reports/bcuninstaller.md` section 1.5, 3.2, 3.7 and 4 |
| **Depends on** | CV-APPS-2 |
| **Files** | `orphans.go`, `orphans_test.go`, `main.go` (one `case` line and usage lines) |

## Problem

**As a** user whose AppData is full of leftovers
**I want** a list of folders whose app is gone, each with a score and the reasons
**Need to** `report-orphan-appdata-folders`

## Summary

`cleanvibe orphans [--min bad|weak|good|strong]` lists top-level folders in `%LOCALAPPDATA%` and `%APPDATA%` (and `Vendor\Product` when the top folder is an installed vendor) that have no installed owner. It never deletes or writes anything. Each folder gets small integer records with a reason text. The sum maps to a level: below 0 bad, 0 to 1 weak, 2 to 4 good, 5 or more strong. Records: no installed owner +1; no file changed in 90 days +2; only cache/log/temp folders +2; contains exe or dll -3; user-data files (db, sqlite) above 50 MB -3; Roaming -1; generic name (`data`, `config`, `settings`, `users`, `install`) -3; similar to an installed app -5; equals or holds another app's install folder (still used) -7. Deny-listed system folders (`Microsoft`, `Packages`, `Temp` and others) are dropped. The default minimum level is `weak`. The command prints score, level, path, reasons and size.

## Acceptance criteria

- [ ] **AC1** Given a folder with no owner, old files only, when scored, then records include `+1 no installed app` and `+2 untouched 90 days`, sum 3, level `good`.
- [ ] **AC2** Given a folder that holds an installed app's install folder, when scored, then it has `-7 still used by <app>` and level `bad`, so it is hidden under the default minimum.
- [ ] **AC3** Given a deny-listed name (`Microsoft`), when scored, then it is dropped and never listed.
- [ ] **AC4** Given `--min good`, when `orphans` runs, then weak and bad folders are not printed.
- [ ] **AC5** (failure case) Given an unreadable folder or an unknown `--min` value, when `orphans` runs, then the folder is skipped, or the command prints usage and exits with an error. Nothing is changed on disk.
- [ ] **AC-T** Tests score fake folders in `t.TempDir()` with a fake owner index (`go test ./...` passes).

## Out of scope

- Deleting, moving or Recycle Bin. Registry leftovers. Program Files orphans. ProgramData.

## Implementation notes (fill in after the work)

- What changed: orphans.go: scoring (records, levels), deny list (notOwned), still-used penalty, vendor folders judged by child, --min. main.go: one case line and usage lines.
- How it was verified: orphans_test.go; real run reports 15 'good' folders, nothing written.
- Known limits: Heuristic only. Local and Roaming only. A top-level folder named like an app's first word is treated as owned. Walk capped at 20000 entries.
