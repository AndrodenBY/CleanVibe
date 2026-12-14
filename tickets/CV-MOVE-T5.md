# CV-MOVE-T5 — Unit tests for: Same-volume rename (CV-MOVE-5)

| Field | Value |
|---|---|
| **Key** | CV-MOVE-T5 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, windows |
| **Status** | Done |
| **Source** | Test plan for CV-MOVE-5; gaps from the CV-MOVE report "not verified" list |
| **Depends on** | CV-MOVE-5 |
| **Files** | `move_same_test.go` (tests only); small hooks in `move.go (moveSame, sameVolume)` where needed |

## Problem

**As a** maintainer who must trust `cleanvibe move` with real app folders
**I want** every case of this feature to have an automated test, good and bad
**Need to** `test-same-volume-rename`

## Summary

Unit tests for Same-volume rename (CV-MOVE-5). Production file(s): move.go (moveSame, sameVolume). Each test has the name `TestT5_<id>_<Name>`. Tests use `t.TempDir()`, need no admin rights, and do not depend on timing (hooks replace waits). A test that needs admin calls `t.Skip` with the reason. Hooks added to production code do not change behaviour.

## Acceptance criteria

- [x] **AC1** Every POSITIVE case below has a test that passes.

| ID | Test | Given / When / Then |
|---|---|---|
| P1 | `TestT5_P1_SameVolumeRename` | Given source and target on one drive, when move runs, then there is no backup folder, mtime is unchanged, the source is a junction and the record has Same set. |
| P2 | `TestT5_P2_SameVolumeFunction` | Given C:\a and c:\b, then true. Given C:\a and D:\b, then false. |
| P3 | `TestT5_P3_RegistryUpdatedAndRestored` | Given an uninstall entry for the source, when move and undo run, then InstallLocation becomes the target and returns. |
| P4 | `TestT5_P4_SpecialNamesNestedEmpty` | Given nested folders, an empty folder and names with unicode, spaces, & and %, when move and undo run, then the trees match. |
| P5 | `TestT5_P5_EmptySourceFolder` | Given an empty source folder, when move and undo run, then both succeed. |
| P6 | `TestT5_P6_ReadOnlyFile` | Given a read-only file, when move and undo run, then both succeed. |
| P7 | `TestT5_P7_RecoverCopyingAfterRename` | Given state copying, source missing and target present, when recoverMoves runs, then the folder returns to the source. |
| P8 | `TestT5_P8_RecoverLinkedNoJunction` | Given state linked, no junction and an empty source folder, when recoverMoves runs, then the folder returns to the source. |

- [x] **AC2** Every NEGATIVE case below has a test that passes. Each asserts that nothing was lost or changed.

| ID | Test | Given / When / Then |
|---|---|---|
| N1 | `TestT5_N1_RenameFailsFileOpen` | Given a file held open in the source, when move runs, then it fails with "in use", the source is intact, no junction exists and the record is rolledback. |
| N2 | `TestT5_N2_JunctionFailsRevertsRename` | Given the junction step fails (injected), when move runs, then the folder is renamed back and the record is rolledback. |
| N3 | `TestT5_N3_UndoRenameBackFailsRelinks` | Given a file held open in the target, when undo runs, then it fails, the junction is restored and the record stays done. |
| N4 | `TestT5_N4_RecoverCopyingNothingMoved` | Given state copying, source present and target absent, when recoverMoves runs, then nothing changes and the record is rolledback. |
| N5 | `TestT5_N5_TargetExistsRefused` | Given the target exists, when move runs, then it fails and nothing changes. |

- [x] **AC3** (failure case) Given a test run 3 times in a row, when `go test -count=3` runs, then no test fails (no flaky test).
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes. The coverage of move.go (moveSame, sameVolume) is written in the notes.

## Out of scope

- Tests that need admin rights (one skipped test documents this).
- Tests of other areas (clean, scan, apps, orphans).

## Implementation notes (fill in after the work)

- What changed: tests in `move_same_test.go`; shared helpers in `move_test.go`. Production hooks (no behaviour change): `mkJunction` var; bug fix B1 in `moveSame` (`MkdirAll` of the target parent).
- How it was verified: `go vet ./...` clean; `go test -count=1 ./...` passes; `go test -count=3 -run Move .` and `-count=3 -run 'TestT[0-9]_'` pass. Coverage (`go test -cover` profile): move.go 93.5% (`moveSame` 85.7%, `pathRules`/`preflight` 100%, `moveCtx` 97.7%).
- Known limits: none. P1 found bug CV-MOVE-B1 (target parent folder missing), fixed.
