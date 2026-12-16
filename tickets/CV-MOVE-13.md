# CV-MOVE-13 — Preflight moveability blockers

| Field | Value |
|---|---|
| **Key** | CV-MOVE-13 |
| **Type** | Story |
| **Priority** | High |
| **Component** | move |
| **Labels** | safety, windows, preflight |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-MOVE-10 |
| **Files** | new `move_blockers.go`, `move.go` (`preflight`), tests, `docs/move.md` |

## Problem

**As a** user who wants to move a big app or game without breaking it
**I want** `move` to refuse folders that cannot work from another drive, and to say why
**Need to** `preflight-blockers`

## Summary

Today only running processes and running services block a move (`move_proc.go`). Add checks, each with a clear message: (1) a `.sys` file in the folder; (2) any service whose `ImagePath` is inside the folder and whose `Start` is 0-2 (boot, system, auto), also when stopped (`move_proc.go:84-110`); (3) `AppxManifest.xml` or `AppxBlockMap.xml` in the folder; (4) a small embedded list of anti-cheat names (Vanguard, EasyAntiCheat, BattlEye, found as folder or exe names). (5) Warn when the target parent folder grants write to non-admin users and the source is under Program Files, ProgramData or a service path (a user could swap the target). `--force` overrides (1)-(4) with a printed warning (decision D5).

## Acceptance criteria

- [ ] **AC1** Given a folder with a `.sys` file, then `move` refuses and names the file.
- [ ] **AC2** Given a stopped service with `Start=2` whose image is in the folder, then `move` refuses and names the service.
- [ ] **AC3** Given `AppxManifest.xml`, or an `EasyAntiCheat` folder, then `move` refuses.
- [ ] **AC4** (negative) Given an ordinary folder and a stopped manual-start service (`Start=3`), then `move` proceeds.
- [ ] **AC5** (failure case) Given `--force`, then the move runs and prints each blocker as a warning.
- [ ] **AC-T** Table tests with fake service and file lists (positive AC1-AC3, negative AC4, override AC5).

## Out of scope

- Editing service paths. Kernel driver detection beyond the `.sys` file test.

## Implementation notes (fill in after the work)

- What changed: new `move_blockers.go`. `moveBlockers(dir)` is read-only and reusable (CV-APPS-7/-11): it walks the folder and reads services from the registry (own enumeration with `Start`, uses `imagePathExe`; `move_proc.go` untouched), then applies the pure `blockersOf(dir, files, svcs)`. `checkMoveable` is called at the end of `preflight` on the `finalPath` of the source. `move --force` (new flag in `main.go`, `forceMove` var) prints each blocker as `warning (--force)` and continues. `docs/move.md` check 6 added.
- How it was verified: `move_blockers_test.go` (table with fake files and services: AC1-AC3 positive, AC4 negative incl. manual/disabled service, sibling-prefix and plain-file negatives; preflight refuse + `--force` warning count). `go vet` (both tags), `go test -short ./...` and full `go test ./...` pass.
- Known limits: item (5) (writable target parent warning) not built: the audit plan Q3 dropped the Program Files rule (DACL is copied). Anti-cheat match is by name part in folder or `.exe` names only, so a renamed anti-cheat is missed. A `.sys` check does not detect other driver forms. NTFS target check is CV-MOVE-19. Large folders are walked once more in preflight.
