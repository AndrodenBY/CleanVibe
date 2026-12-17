# CV-MOVE-23 — Add doctor --resolve for CLOBBERED_BY_UPDATER

| Field | Value |
|---|---|
| **Key** | CV-MOVE-23 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | doctor, recovery |
| **Status** | To Do |
| **Source** | `docs/audit-7958790-triage.md` (Wave B item 5); `docs/guide/05-known-problems.md` K8 |
| **Depends on** | none |
| **Files** | `move_doctor.go`, `move_doctor_test.go`, `move.go`, `move_journal.go`, `e2e_move_test.go`, `main.go`, `docs/move.md` |
| **Wave** | |

## Problem

**As a** user whose app updater replaced the junction on `C:` with a real folder
**I want** one command that keeps the right copy and cleans up the other
**Need to** `doctor-resolve-clobbered`

## Summary

`doctor` reports `CLOBBERED_BY_UPDATER` when `<src>` is a real folder again while the old copy at `<dst>` still exists (`move_doctor.go:82`). `undo` refuses to overwrite, so the user fixes it by hand.

Add `cleanvibe doctor --resolve <src> --keep-c|--re-move [--force] [--yes]`. Without `--yes` it prints the plan and changes nothing. With `--yes` it takes the lock. It acts only on a `done` record whose current diagnosis is `CLOBBERED_BY_UPDATER`.

Before either mode, compare relative file paths: list files that exist only in `<dst>` (reuse `listFiles`, `move_blockers.go:83`). Ignore names under `cache`, `logs`, `temp`, `crashpad` folders and `*.log`. If others remain, refuse without `--force` and list up to 20 of them.

- `--keep-c`: remove `<dst>` and set the record to a new final state `retired` (reason `clobbered-kept-c`). `doctor` treats `retired` like `undone`.
- `--re-move`: rename `<dst>` to `<dst>.cleanvibe-stale`, run a normal `moveCtx(<src>, <dst>)`. On success remove the stale folder. On failure rename it back. The old record becomes `retired` and the new move writes its own record.

Do `--keep-c` first. `--re-move` can be a second change inside this ticket.

## Acceptance criteria

- [ ] **AC1** Given `CLOBBERED_BY_UPDATER` and no unique files in `<dst>`, when `doctor --resolve <src> --keep-c` runs, then it prints the plan and changes nothing; with `--yes` it removes `<dst>`, the record is `retired`, and `doctor` exits 0.
- [ ] **AC2** Given `CLOBBERED_BY_UPDATER`, when `doctor --resolve <src> --re-move --yes` runs, then `<src>` is a junction to a fresh copy at `<dst>` and `doctor` shows `OK`.
- [ ] **AC3** (failure case) Given `<dst>` has `mods\my.dll` that `<src>` lacks, then `--resolve` refuses without `--force`, lists `mods\my.dll`, and changes nothing.
- [ ] **AC4** (failure case) Given `--re-move --yes` and the copy fails (for example not enough space), then `<dst>` holds the stale copy again, `<src>` is unchanged, and the old record stays `done`.
- [ ] **AC5** (failure case) Given a record that is not `CLOBBERED_BY_UPDATER`, then `--resolve` refuses with its current diagnosis.
- [ ] **AC-T** Unit tests for AC1, AC3, AC5 and E2E tests for AC2, AC4 (`go test ./...` passes).

## Out of scope

- A background watcher that stops updaters from replacing the junction.
- K7 (`KEPT_BACKUP`, Wave A, done apart).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
