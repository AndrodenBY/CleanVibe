# CV-CORRAL-6 — Read the corral journal safely and check old paths in a staged undo

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-6 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | corral |
| **Labels** | safety, journal |
| **Status** | Done |
| **Source** | docs/audit-2026-12-18.md M6, M7. Both were reproduced with a test |
| **Depends on** | none |
| **Files** | corral_move.go, corral_safety_test.go |
| **Wave** | 9 |

## Problem

**As a** user who groups apps with `corral`
**I want** a locked journal or a reused path to stop the command
**Need to** `corral-safe-journal-and-undo`

## Summary

- **M6:** `loadCorrals` treats each read error as damage. When another program locks the journal for a moment, it uses `corrals.json.bak`, which is one write behind. A finished corral then looks unfinished, and the recovery reverts it. `loadJournal` in `move_journal.go` separates a read error from damage correctly.
- **M7:** `corralUndo` skips the check "old path exists again" for the whole run when the corral is staged. If the user made a new file at an old path, some items stay in `.cleanvibe-corral-<id>`. `docs/corral.md` promises the check.

## Acceptance criteria

- [x] **AC1** Given a finished corral and a journal that is locked by another program, when any corral command loads it, then the command stops with a read error, does not use the `.bak` file, and moves nothing.
- [x] **AC2** Given a journal with damaged JSON and a valid `.bak`, when it is loaded, then the backup is used with the warning, as before.
- [x] **AC3** Given a staged corral and a new file at the old path of one item, when `corral --undo` runs, then it refuses before the first change. No item is in the stage folder, and shortcuts and registry values are unchanged.
- [x] **AC4** Given a staged corral where one item has the same name as the target folder, when nothing else is in the way, then undo works as before.
- [x] **AC5** Given a staged undo that stopped half way, when it runs again, then it can still finish.
- [x] **AC-T** Tests cover AC1 to AC5 and the tests for AC1 and AC3 fail on the old code (`go test ./...` passes, also with `-tags crashtest`).

## Out of scope

- One shared loader for all journals (audit A2).
- Documentation.

## Technical leads (check them, do not assume)

- `parseJournal` and `damagedError` show the pattern. Reuse them if they fit.
- In a staged corral the old path of one item is the target folder itself. It always exists, so only that item needs an exception.
- CV-CORRAL-5 also changes `corral_move.go` and is not merged. Keep the change small so that the merge is easy.

## Implementation notes (fill in after the work)

- What changed:
  - M6, `loadCorrals`: only damaged JSON (`damagedError`, as in `loadJournal`) uses `corrals.json.bak`. Every other read error stops the command.
  - M7, `corralUndo`: the check of the old paths now covers staged corrals. An item counts as present in the target folder or in the stage folder, so a half-finished undo can resume. An item that is lost is refused too, as `docs/corral.md` says.
  - The item with the name of the target folder has its own check (`undoBlocker`): undo must be able to empty the target folder. A new file in that folder (for example a log) had the same effect as M7: the folder stayed, and the item stayed in `.cleanvibe-corral-<id>`. Undo now refuses first and names the file.
- How it was verified:
  - `corral_safety_test.go`. AC1: `TestCorral_6AC1_LockedJournalStops` (load, undo, heal, `--yes`; share mode 0). AC2: `TestCorral_6AC2_DamagedJournalUsesBackup`. AC3: `TestCorral_6AC3_StagedUndoRefuses` (tree, a real `.lnk` and a registry value unchanged), `TestCorral_6AC3_StagedUndoMissingItem`. AC4: `TestCorral_6AC4_StagedUndoWorks`. AC5: `TestCorral_6AC5_StagedUndoResumes` (stopped after each of 9 steps, two item orders), `_StagedUndoLockedThenFinishes`, `_StagedUndoFileAtTargetPath`.
  - The AC1 and AC3 tests fail on the old `corral_move.go`.
  - `gofmt -l .`, `go vet ./...`, `go vet -tags crashtest ./...` and `go test ./internal/...` (both builds) pass. All tests of the main package pass, without and with `-tags crashtest`. They ran as compiled test binaries in parallel groups, not as one `go test ./...` call. `TestClean_E2ELockContention` failed once on a 10-second wait while the PC was overloaded, and passed when run again.
- Known limits:
  - If undo stops after it put back the item with the target's name, and that folder itself holds an entry with the name of a corral item (for example `bin\bin`), the disk does not show which step was reached. Undo can then refuse, report "undo incomplete", or move the inner entry. The old code had this limit too. A fix needs an undo step in the journal, as in CV-MOVE-25.
  - A locked journal is not read again after a wait. If the lock comes exactly when a corral saves `done`, the command prints a warning, the record stays `moving`, and the next run rolls the corral back. `moves.json` works the same way.
  - The AC5 steps are laid out on disk by the test. No child process is killed in the middle of a staged undo.
