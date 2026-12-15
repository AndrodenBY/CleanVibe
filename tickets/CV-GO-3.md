# CV-GO-3 — Handle or justify every ignored error in production code

| Field | Value |
|---|---|
| **Key** | CV-GO-3 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | errors, safety, move |
| **Status** | Done |
| **Source** | Go best-practice review |
| **Depends on** | CV-GO-2 |
| **Files** | `move.go`, `move_test.go`, and a one-line comment in `apps*.go`, `orphans.go`, `clean_recycle.go`, `clean_rules.go`, `move_copy.go`, `move_journal.go`, `move_proc.go`, `move_reg.go` |

## Problem

**As a** maintainer
**I want** every ignored error in production code to be handled, or to say why it is safe
**Need to** `justify-ignored-errors`

## Summary

`rg '_ = |, _ :=|, _ = '` finds 33 sites in production code (without `_test.go` and `scripts/`). A second search for bare `os.Remove`, `os.RemoveAll`, `os.Rename` and `Close` calls finds 15 more. Each now has a decision. Behaviour is unchanged except one data-loss risk: when the junction step failed in `move`, the code called `os.Rename(old, src)` without a check and then `os.RemoveAll(dst)`. If the rename back failed, the copy was deleted and the record said `rolled_back`. Now both paths call `rollback`, which restores first and removes the copy only after that. On failure the move returns an error that names the folders, and the record keeps its state so `recover` can retry. Out of scope: `scripts/mutation/`, test files, adding a logger.

### Decisions

| Group | Sites | Decision |
|---|---|---|
| Registry value read (`GetStringValue`, `GetIntegerValue`) | `apps.go`, `apps_install.go`, `apps_related.go`, `apps_steam.go`, `move_proc.go`, `move_reg.go` | Keep. A missing value gives `""` or `0`, which every caller already treats as "not set". Comment added. |
| Enumeration (`ReadDir`, `ReadSubKeyNames`, `Glob`) | `apps_owner.go`, `apps_folders.go`, `apps_related.go`, `apps.go`, `apps_install.go`, `apps_steam.go`, `orphans.go`, `move_proc.go`, `move_reg.go`, `clean_rules.go` | Keep. Read-only scans. No result means nothing is shown or changed. `Glob` fails only on a bad pattern. Comment added. |
| Parsing (`parseVDF` type assertion, `ParseInt`, map lookups) | `apps_steam.go` | Keep. Bad input gives an empty value. Size is display only. Comment added. |
| Cannot fail (`UTF16PtrFromString`, `filepath.Rel`, `json.MarshalIndent` of plain structs) | `move.go`, `move_proc.go`, `move_copy.go`, `move_journal.go` | Keep. The input cannot trigger the error. Comment added. |
| Syscall extras (`proc.Call` second and third result, `OpenSCManager`) | `apps_install.go`, `clean_recycle.go`, `move_proc.go` | Keep. The return code is checked. A nil `scm` skips the service check. Comment added. |
| Close of read-only registry key | 11 sites | Keep. Nothing to flush. Comment added. |
| Best-effort cleanup (`os.Remove(tmp)`, `os.RemoveAll(dst)` after an error) | `apps_snapshot.go`, `move.go` (rename-fail path), `move_copy.go` (2) | Keep. The original error is returned. Comment added. |
| Already commented | `clean_safe.go`, `move_junction.go`, `move_journal.go` (`os.Remove(r.Src)`) | Keep. |
| **Rename back after junction failure** | `move.go` (copy path and same-volume path) | **Fix.** Use `rollback(rec)` and return its error. Never delete the copy unless the old folder is restored. |

## Acceptance criteria

- [x] **AC1** Given a junction failure, when the old folder can be restored, then `move` returns "junction failed", the source is back and the copy is removed (existing tests).
- [x] **AC2** Given a junction failure and the old folder is gone, when `move` runs, then it returns an error with "rollback failed", the copy still exists and the record is not `rolled_back`.
- [x] **AC3** (failure case) Given any other ignored error in the table, when it happens, then behaviour is the same as before. The table gives the reason.
- [x] **AC-T** `TestMove_JunctionFailRollbackFailKeepsCopy` covers AC2. The existing junction-failure tests cover AC1. `go vet`, `staticcheck` and `go test ./...` pass.

## Out of scope

- A logger. Flagging ignored errors in CI (`errcheck`).

## Implementation notes (fill in after the work)

- What changed: see the table. The only code change is in `move.go`.
- How it was verified: new regression test, full run.
- Known limits: the same-volume path uses the same fix but has no separate test. `rollback` is shared and tested.
