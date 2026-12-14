# CV-MOVE-T4 — Unit tests for: Journal, undo, recovery, registry (CV-MOVE-4)

| Field | Value |
|---|---|
| **Key** | CV-MOVE-T4 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, windows |
| **Status** | Done |
| **Source** | Test plan for CV-MOVE-4; gaps from the CV-MOVE report "not verified" list |
| **Depends on** | CV-MOVE-4 |
| **Files** | `move_journal_test.go` (tests only); small hooks in `move_journal.go, move_reg.go` where needed |

## Problem

**As a** maintainer who must trust `cleanvibe move` with real app folders
**I want** every case of this feature to have an automated test, good and bad
**Need to** `test-journal-undo-recovery-registry`

## Summary

Unit tests for Journal, undo, recovery, registry (CV-MOVE-4). Production file(s): move_journal.go, move_reg.go. Each test has the name `TestT4_<id>_<Name>`. Tests use `t.TempDir()`, need no admin rights, and do not depend on timing (hooks replace waits). A test that needs admin calls `t.Skip` with the reason. Hooks added to production code do not change behaviour.

## Acceptance criteria

- [x] **AC1** Every POSITIVE case below has a test that passes.

| ID | Test | Given / When / Then |
|---|---|---|
| P1 | `TestT4_P1_SaveInsertAndReplace` | Given a record saved twice with the same ID, when the journal is loaded, then it holds one record with the new state. |
| P2 | `TestT4_P2_LoadMissingJournal` | Given no journal file, when loadJournal runs, then nil and no error. |
| P3 | `TestT4_P3_SaveCreatesFolderNoTmpLeft` | Given a journal path in a missing folder, when save runs, then the folder is created and no .tmp file remains. |
| P4 | `TestT4_P4_CrossMoveRecordsDone` | Given a cross-volume move, when it ends, then the record is done, has Old, PID and the old registry value. |
| P5 | `TestT4_P5_CrossMoveUndoRoundTrip` | Given a finished cross-volume move, when undo runs, then the tree is equal to the original, the junction and target are gone, the registry is restored and the record is undone. |
| P6 | `TestT4_P6_UndoNoArgsListsRecords` | Given two records, when undo runs with no argument, then both are printed. |
| P7 | `TestT4_P7_RecoverCopying` | Given a record in state copying and a partial target, when recoverMoves runs, then the target is deleted, the source is intact and the record is rolledback. |
| P8 | `TestT4_P8_RecoverCopied` | Given a record in state copied, when recoverMoves runs, then the target is deleted and the record is rolledback. |
| P9 | `TestT4_P9_RecoverRenamed` | Given state renamed (backup exists, no source), when recoverMoves runs, then the backup is renamed to the source, the target is deleted and the record is rolledback. |
| P10 | `TestT4_P10_RecoverRenamedEmptyDirLeft` | Given state renamed and an empty source folder left by a crash, when recoverMoves runs, then the folder is replaced by the backup. |
| P11 | `TestT4_P11_RecoverLinkedFinishes` | Given state linked, a junction and a backup, when recoverMoves runs, then the backup is removed and the record is done. |
| P12 | `TestT4_P12_RecoverLinkedNoJunctionRollsBack` | Given state linked but no junction, when recoverMoves runs, then the backup returns to the source and the record is rolledback. |
| P13 | `TestT4_P13_RecoverSkipsFinalRecords` | Given done, undone and rolledback records, when recoverMoves runs, then nothing changes. |
| P14 | `TestT4_P14_MoveUndoMoveUndo` | Given a path moved, undone, moved and undone again, when each step runs, then each succeeds and the tree stays equal. |
| P15 | `TestT4_P15_FindInstallLocationsMatching` | Given entries with a trailing backslash and other letter case, when findInstallLocations runs, then they match. |
| P16 | `TestT4_P16_FinishMoveTwice` | Given a record in linked state, when finishMove runs twice, then the second run keeps the saved registry values and the record is done. |
| P17 | `TestT4_P17_PidAliveSelf` | Given the test process, when pidAlive runs, then true. |
| P18 | `TestT4_P18_RegRestoreOnlyIfStillDst` | Given InstallLocation equal to the target, when regRestore runs, then the old value returns. |
| P19 | `TestT4_P19_MoveNoRegistryEntry` | Given no matching registry entry, when a move runs, then the record has no Reg and is done. |
| P20 | `TestT4_P20_ReadOnlyFilesMoveAndUndo` | Given a read-only file in the app, when move and undo run, then both succeed and no backup remains. |

- [x] **AC2** Every NEGATIVE case below has a test that passes. Each asserts that nothing was lost or changed.

| ID | Test | Given / When / Then |
|---|---|---|
| N1 | `TestT4_N1_UndoNoJournal` | Given no journal, when undo runs with a path, then it fails with "no finished move". |
| N2 | `TestT4_N2_UndoUnknownPath` | Given a journal without this path, when undo runs, then it fails and nothing changes. |
| N3 | `TestT4_N3_UndoTwice` | Given a path already undone, when undo runs again, then it fails. |
| N4 | `TestT4_N4_UndoNotJunction` | Given a done record but a plain folder at the source, when undo runs, then it fails and both folders are intact. |
| N5 | `TestT4_N5_UndoTargetMissing` | Given a done record whose target is gone, when undo runs, then it fails and the junction is intact. |
| N6 | `TestT4_N6_UndoNoSpace` | Given too little space on the source drive (fake), when undo runs, then it fails and the junction stays. |
| N7 | `TestT4_N7_UndoTooManyArgs` | Given two arguments, when undo runs, then it returns a usage error. |
| N8 | `TestT4_N8_UndoCopyBackFailsRelinks` | Given the copy back fails verification (injected), when undo runs, then the junction is restored, the target is intact and the record stays done. |
| N9 | `TestT4_N9_UndoCopyBackAndRelinkFail` | Given the copy back and the junction both fail, when undo runs, then the error names both problems. |
| N10 | `TestT4_N10_DamagedJournal` | Given a journal file with invalid JSON, when move and undo run, then both fail and nothing changes. |
| N11 | `TestT4_N11_JournalNotWritable` | Given a journal path below a regular file, when move runs, then it fails with "cannot write journal" and nothing changes. |
| N12 | `TestT4_N12_RecoverImpossibleStaysOpen` | Given state renamed with no source and no backup, when recoverMoves runs, then the record stays unfinished and no panic occurs. |
| N13 | `TestT4_N13_RecoverJunctionInRenamedState` | Given state renamed but a junction at the source, when recoverMoves runs, then it does not delete anything and the record stays unfinished. |
| N14 | `TestT4_N14_RecoverSkipsLiveProcess` | Given an unfinished record of another live process, when recoverMoves runs, then it is not touched. |
| N15 | `TestT4_N15_RegRestoreSkipsChangedValue` | Given the user changed InstallLocation after the move, when regRestore runs, then the value is kept. |
| N16 | `TestT4_N16_RegRestoreMissingKey` | Given a saved key that no longer exists, when regRestore runs, then it returns no warning and does not panic. |
| N17 | `TestT4_N17_SetInstallLocationMissingKey` | Given a missing key, when setInstallLocation runs, then it returns an error. |
| N18 | `TestT4_N18_SetStateSaveFailureIsWarning` | Given the journal cannot be written, when record.set runs, then it prints a warning and does not panic. |
| N19 | `TestT4_N19_CrossRenameFailsRollsBack` | Given a file held open in the source, when a cross-volume move runs, then it fails with "in use", the target is removed, the source is intact and the record is rolledback. |
| N20 | `TestT4_N20_CrossJunctionFailsRollsBack` | Given the junction step fails (injected), when a cross-volume move runs, then the source is restored, the target is removed and the record is rolledback. |
| N21 | `TestT4_N21_PidAliveExited` | Given a process that has exited, when pidAlive runs, then false. |
| N22 | `TestT4_N22_RegistryNonMatchingIgnored` | Given an entry with another InstallLocation, when a move runs, then that entry is unchanged. |

- [x] **AC3** (failure case) Given a test run 3 times in a row, when `go test -count=3` runs, then no test fails (no flaky test).
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes. The coverage of move_journal.go, move_reg.go is written in the notes.

## Out of scope

- Tests that need admin rights (one skipped test documents this).
- Tests of other areas (clean, scan, apps, orphans).

## Implementation notes (fill in after the work)

- What changed: tests in `move_journal_test.go`; shared helpers in `move_test.go`. Production hooks (no behaviour change): `mkJunction`, `removeAllFn` vars; `verifyFn`.
- How it was verified: `go vet ./...` clean; `go test -count=1 ./...` passes; `go test -count=3 -run Move .` and `-count=3 -run 'TestT[0-9]_'` pass. Coverage (`go test -cover` profile): move_journal.go 88.4%, move_reg.go 88.2% (`recoverMoves` 100%, `rollback` 87.5%, `regRestore` 91%).
- Known limits: Uses a temp HKCU key; no real uninstall entry is read as a target or changed.
