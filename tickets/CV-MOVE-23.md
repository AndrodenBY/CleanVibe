# CV-MOVE-23 — Add doctor --resolve for CLOBBERED_BY_UPDATER

| Field | Value |
|---|---|
| **Key** | CV-MOVE-23 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | doctor, recovery |
| **Status** | Done |
| **Source** | `docs/audit-7958790-triage.md` (Wave B item 5); `docs/guide/05-known-problems.md` K8 |
| **Depends on** | none |
| **Files** | `move_doctor.go`, `move_doctor_test.go`, `move.go`, `move_journal.go`, `e2e_move_test.go`, `main.go`, `docs/move.md` |
| **Wave** | B |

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

- [x] **AC1** Given `CLOBBERED_BY_UPDATER` and no unique files in `<dst>`, when `doctor --resolve <src> --keep-c` runs, then it prints the plan and changes nothing; with `--yes` it removes `<dst>`, the record is `retired`, and `doctor` exits 0.
- [x] **AC2** Given `CLOBBERED_BY_UPDATER`, when `doctor --resolve <src> --re-move --yes` runs, then `<src>` is a junction to a fresh copy at `<dst>` and `doctor` shows `OK`.
- [x] **AC3** (failure case) Given `<dst>` has `mods\my.dll` that `<src>` lacks, then `--resolve` refuses without `--force`, lists `mods\my.dll`, and changes nothing.
- [x] **AC4** (failure case) Given `--re-move --yes` and the copy fails (for example not enough space), then `<dst>` holds the stale copy again, `<src>` is unchanged, and the old record stays `done`.
- [x] **AC5** (failure case) Given a record that is not `CLOBBERED_BY_UPDATER`, then `--resolve` refuses with its current diagnosis.
- [x] **AC-T** Unit tests for AC1, AC3, AC5 and E2E tests for AC2, AC4 (`go test ./...` passes).

## Out of scope

- A background watcher that stops updaters from replacing the junction.
- K7 (`KEPT_BACKUP`, Wave A, done apart).

## Implementation notes

- What changed:
  - New `doctor --resolve <src> --keep-c|--re-move [--force] [--yes]` (`resolveClobbered` in `move_doctor.go`). It acts only on the newest `done` record of `<src>`, and only when the diagnosis is exactly `CLOBBERED_BY_UPDATER`. For any other diagnosis it refuses and prints the current one.
  - Without `--yes` it prints the plan and takes no lock. With `--yes` it takes the lock.
  - `onlyIn` lists files that are only in `<dst>` (case ignored; `cache`, `logs`, `temp`, `crashpad` folders and `*.log` do not count). It refuses without `--force` and lists up to 20 files, then "... and N more".
  - Both modes first call `regRestore`, so `InstallLocation` points to `<src>` again.
  - `--keep-c` removes `<dst>` and retires the record with reason `clobbered-kept-c`.
  - `--re-move` renames `<dst>` to `<dst>.cleanvibe-stale` and runs `moveCtx`. On success it removes the stale folder and retires the old record with reason `clobbered-re-moved`. On failure it renames the stale folder back, and the old record stays `done`. It refuses when `<dst>.cleanvibe-stale` or `<src>.cleanvibe-old` already exists.
  - **Change from the ticket:** a retired record is stored as `"state": "undone"` plus a new `"retired": "<reason>"` field, not as a new `retired` state. An older binary reads an unknown state as unfinished and its recovery would roll back the new move. With this encoding every version reads the record as final. `undo` lists it as `retired`. To use a real `retired` state instead, change `retire()` and `final()` in `move_journal.go`.
  - The `CLOBBERED_BY_UPDATER` message names the `--resolve` command. After an interrupted `--re-move`, `DANGLING_JUNCTION` names the stale folder to rename back. Usage text and `docs/move.md` are updated. Merged in `8c61799`.
- How it was verified: unit tests `TestMove_Resolve_AC1_KeepCPlanThenYes`, `_AC3_UniqueFilesRefused`, `_AC3_ListsAtMost20`, `_AC5_OtherDiagnosisRefused`, `_FlagErrors`, `_ReMoveRefusesExistingStale`. E2E tests `TestMove_E2E_ResolveReMove` (AC2) and `TestMove_E2E_ResolveReMoveCopyFails` (AC4, `CLEANVIBE_FAKE_FREE=1`). `go vet ./...`, `go test -short ./...` and all E2E tests pass. After the merge into main, the full `go test -count=1 ./...` passed.
- Known limits:
  - `--force` only overrides the unique-file check. It does not set `move --force`, so a folder first moved with `move --force` fails the re-move preflight and the stale folder is renamed back.
  - After `--keep-c`, a kept `.cleanvibe-old` backup stays on disk and doctor stops tracking it. The plan prints a note about it.
  - If the process crashes during `--re-move`, recovery rolls the new move back. The `.cleanvibe-stale` folder stays, and `doctor` names it for a manual rename.
  - `--re-move` always uses the move defaults (no `--keep-backup`, no `--update-registry`).
