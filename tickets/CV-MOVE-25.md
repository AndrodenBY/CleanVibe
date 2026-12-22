# CV-MOVE-25 — Journal undo so that a crash cannot lose the full copy

| Field | Value |
|---|---|
| **Key** | CV-MOVE-25 |
| **Type** | Bug |
| **Priority** | Highest |
| **Component** | move |
| **Labels** | safety, windows, tests |
| **Status** | Done |
| **Source** | `docs/audit-2026-12-18.md` M3. Reproduced on 22 Dec 2026. |
| **Depends on** | |
| **Files** | move.go, move_journal.go, move_doctor.go, move_testhook.go, move_undo_crash_test.go, move_doctor_test.go, move_journal_test.go, e2e_crash_test.go |
| **Wave** | 4 |

## Problem

**As a** user whose PC stops during `undo`
**I want** the full copy to survive, and the next run to repair the state
**Need to** `journal-undo-steps`

## Summary

`undoMoveCtx` keeps the record in state `done` while it removes the junction and copies the data back. After a crash, `Src` is a partial real folder and `Dst` is the full copy. `doctor` then reports `CLOBBERED_BY_UPDATER`. `doctor --resolve <src> --keep-c --yes` compares file names only (`onlyIn`), so with one truncated file it deletes the full copy without `--force`.

Save a non-final state before the junction is removed, and a second one after the copy back is verified and before `Dst` is deleted. Recovery decides from the state and the disk. Before the second state, `Dst` is the real copy. After it, `Src` is the real copy.

## Acceptance criteria

- [x] **AC1** Given a crash during the copy back (cross-drive), when the next `move` or `undo` runs, then the partial `Src` is removed, the junction to `Dst` is restored, the record is `done` again, and `Dst` is unchanged. Undo can then run again.
- [x] **AC2** Given a crash after the verified copy back, when recovery runs, then `Src` stays, the rest of `Dst` is removed, the registry is restored, and the record is `undone`.
- [x] **AC3** Given a crash in a same-drive undo before or after the rename, when recovery runs, then the data is complete at one place and the record matches the disk.
- [x] **AC4** (failure case) Given a partial `Src` that holds a file that `Dst` lacks, or an offline or missing `Dst`, when recovery runs, then it deletes nothing, keeps the record unfinished and tells the user what to do.
- [x] **AC5** Given a record in one of the new states, when `doctor` runs, then it reports an unfinished record, not `CLOBBERED_BY_UPDATER`, and `--resolve` refuses.
- [x] **AC6** Given an old `done` record with a same-name file in `Dst` that has another size and is not older than the file in `Src`, when `doctor --resolve --keep-c --yes` runs without `--force`, then it refuses, names the file and deletes nothing.
- [x] **AC7** (negative) Given a real updater case (files in `Src` are newer), then `--keep-c --yes` works as before.
- [x] **AC8** (failure case) Given that the journal cannot be written before the junction is removed, then undo stops and changes nothing.
- [x] **AC-T** Tests cover AC1-AC8. AC1-AC3 use a crash hook in a real child process (`crashtest` tag), as in `e2e_crash_test.go` (`go test ./...` passes).

## Out of scope

- The free-space check of undo (M4), junctions that point elsewhere (M5), one shared journal loader (A2).
- `docs/move.md` and `README.md`: they have uncommitted edits in the main checkout. Write the needed text in the notes below.

## Implementation notes (fill in after the work)

- What changed:
  - The record has a new field `undo` with two steps. The stored `state` is `linked` during both, so the record is not final. An older binary treats an unknown state as an early move step and deletes `Dst`. For `linked` on another drive it refuses and deletes nothing. `status()` shows the step in `undo` and `doctor`.
    - `undoing`: saved before the junction is removed. `Dst` is the real copy.
    - `restored`: saved after the verified copy back, before `Dst` is deleted (other drive only). `Src` is the real copy.
  - Undo stops when a step cannot be saved. Before the junction is removed, nothing changes. Before `Dst` is deleted, undo removes its own copy at `Src` and restores the junction.
  - `recoverUndo` (`move_journal.go`) decides from the step and the disk:

    | Step | Disk | Decision |
    |---|---|---|
    | any | drive of `Dst` offline | Delete nothing, record stays open. |
    | `undoing` | `Src` is a junction to `Dst` | `done`. |
    | `undoing` | `Src` missing or empty, `Dst` present | Restore the junction, `done`. |
    | `undoing`, other drive | `Src` holds nothing that `Dst` lacks | Remove `Src`, restore the junction, `done`. |
    | `undoing`, other drive | `Src` has an extra or changed file | Delete nothing, record stays open. |
    | `undoing`, same drive | `Src` present, `Dst` missing | The rename is done: `undone`. |
    | `restored` | `Src` holds all that is left in `Dst` | Remove `Dst`, restore the registry, `undone`. |
    | `restored` | `Src` present, `Dst` missing | Restore the registry, `undone`. |
    | `restored` | a file in `Src` is missing, older or half-written | Delete nothing, record stays open. |
    | any | anything else | Delete nothing, record stays open. |

  - Half-written files: a stopped robocopy leaves the full size, the current time and zeros in the rest (measured, 3 kills). Size and time cannot show that. `compareFile` compares content: each byte must be equal or zero.
  - Undo to another drive puts cleanvibe in a Windows job (`killChildrenOnExit`), so robocopy ends with it. Before, robocopy went on alone after a kill of cleanvibe and wrote to the folder that recovery repairs.
  - `doctor --resolve` (both modes) also refuses without `--force` when a same-name file in `Src` has another size and is not newer, is older, is half-written, or cannot be compared (`betterIn`).
  - `undo <path>` and `doctor --resolve` refuse when the newest open record of the path is unfinished (`newestFor`).
- How it was verified:
  - `TestMove_E2E_UndoKilledInCopyKeepsFullCopy` stops a real undo while robocopy writes. On the old code `--keep-c --yes` deletes the only full copy with exit code 0. On the new code it passes.
  - AC1-AC3: `TestMove_E2E_UndoCrashRecovery` (15 crash cases in a child process), `TestMove_E2E_UndoCrashInRecovery`. AC2 also: `TestMove_UndoRecovery_AC2_NewerSourceFileStays`, `_KeptBackupStays`.
  - AC4: `TestMove_UndoRecovery_AC4_MismatchDeletesNothing` (15 cases). AC5: `TestMove_UndoState_AC5_DoctorUnfinished`. AC6, AC7: `TestMove_Resolve_25AC6_BetterTargetFileRefused` (its 4 refusal cases fail on the old code). AC8: `TestMove_Undo_AC8_JournalWriteFailsChangesNothing`, `TestMove_Undo_RestoredNotSavedKeepsTarget`.
  - `gofmt -l .`, `go vet ./...`, `go vet -tags crashtest ./...`, `go test -short ./...`, all `Move|Undo|Doctor|Journal|Recover|Corral` tests without `-short`, and the undo and crash tests with `-tags crashtest` pass.
- Known limits:
  - Not tested: a real power loss, a real second drive (the tests force the copy path on one drive), a run as admin.
  - Undo does not flush the copy to disk before it deletes `Dst`. After a power loss in that moment, recovery compares only the files that are still in `Dst`. `move` has the same limit.
  - If the app ran at `Src` after the crash and changed files there, recovery can refuse and the user must fix it by hand. This is on purpose.
  - Recovery keeps a `--keep-backup` folder and prints its path. `doctor` does not track it after that.
  - `doctor --resolve` still skips `cache`, `logs`, `temp`, `crashpad` and `*.log`, as before.
  - The job covers `undo` only. In `move`, robocopy still goes on after a kill of cleanvibe.
- Text for `docs/move.md` (not edited, see Out of scope):
  - The journal, States: "During an undo the state is `linked` and the field `undo` holds the step: `undoing` (the target is the real copy) or `restored` (the old path is the real copy). `undo` and `doctor` show the step."
  - Failures and recovery, new row: "Crash during undo | Depends on the step | Run `cleanvibe undo`. Before the copy back is verified, recovery removes the partial copy, restores the junction and sets the record to `done`. Run the undo again. After it, recovery removes the rest of the target and sets `undone`. If a folder holds something that the other lacks, or the drive is offline, recovery deletes nothing and prints what to do."
  - Resolve: "It also refuses without `--force` when a file in the target looks better than the same file at `<appdir>`: another size and not older, newer, or the file at `<appdir>` is half-written."
