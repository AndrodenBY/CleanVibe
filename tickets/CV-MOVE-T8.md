# CV-MOVE-T8 — Unit tests for: Pre-move safety checks (CV-MOVE-8)

| Field | Value |
|---|---|
| **Key** | CV-MOVE-T8 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, windows |
| **Status** | Done |
| **Source** | Test plan for CV-MOVE-8; gaps from the CV-MOVE report "not verified" list |
| **Depends on** | CV-MOVE-8 |
| **Files** | `move_safety_test.go` (tests only); small hooks in `move.go (pathRules, preflight, finishMove)` where needed |

## Problem

**As a** maintainer who must trust `cleanvibe move` with real app folders
**I want** every case of this feature to have an automated test, good and bad
**Need to** `test-pre-move-safety-checks`

## Summary

Unit tests for Pre-move safety checks (CV-MOVE-8). Production file(s): move.go (pathRules, preflight, finishMove). Each test has the name `TestT8_<id>_<Name>`. Tests use `t.TempDir()`, need no admin rights, and do not depend on timing (hooks replace waits). A test that needs admin calls `t.Skip` with the reason. Hooks added to production code do not change behaviour.

## Acceptance criteria

- [x] **AC1** Every POSITIVE case below has a test that passes.

| ID | Test | Given / When / Then |
|---|---|---|
| P1 | `TestT8_P1_PathRulesAccepted` | Given ordinary source and target pairs (other drive, sibling prefix, subfolder of Program Files), when pathRules runs, then nil. |
| P2 | `TestT8_P2_PreflightAccepts` | Given a plain source folder and a free target, when preflight runs, then nil. |
| P3 | `TestT8_P3_UnicodeSpaceAmpersandAccepted` | Given unicode, spaces, & and % in both paths, when pathRules runs, then nil. |

- [x] **AC2** Every NEGATIVE case below has a test that passes. Each asserts that nothing was lost or changed.

| ID | Test | Given / When / Then |
|---|---|---|
| N1 | `TestT8_N1_NestedTargetRefused` | Given the target inside the source, when pathRules runs, then it fails. |
| N2 | `TestT8_N2_SourceInsideTargetRefused` | Given the source inside the target, when pathRules runs, then it fails. |
| N3 | `TestT8_N3_ProtectedRootsRefused` | Given Program Files, Program Files (x86), ProgramData and Users (any letter case), when pathRules runs, then it fails. |
| N4 | `TestT8_N4_WindowsPathsRefused` | Given the Windows folder, a sub-folder of it and WindowsApps, when pathRules runs, then it fails. |
| N5 | `TestT8_N5_DriveRootRefused` | Given a drive root, when pathRules runs, then it fails. |
| N6 | `TestT8_N6_UncAndRelativeTargetRefused` | Given a UNC target and a relative target, when pathRules runs, then it fails. |
| N7 | `TestT8_N7_PreflightSourceProblems` | Given a missing source, a file and a junction as source, when preflight runs, then each fails. |
| N8 | `TestT8_N8_TargetExistsRefused` | Given an existing target, when move runs, then it fails and nothing changes. |
| N9 | `TestT8_N9_NonFixedDriveRefused` | Given a drive type of removable or remote (injected), when preflight runs, then it fails. |
| N10 | `TestT8_N10_BackupRemovalFailureWarns` | Given RemoveAll of the backup fails (injected), when move runs, then the output has a warning with the backup path and the record is done. |
| N11 | `TestT8_N11_MoveNestedTargetNothingChanged` | Given the target inside the source, when move runs, then it fails, nothing changes and the journal is empty. |

- [x] **AC3** (failure case) Given a test run 3 times in a row, when `go test -count=3` runs, then no test fails (no flaky test).
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes. The coverage of move.go (pathRules, preflight, finishMove) is written in the notes.

## Out of scope

- Tests that need admin rights (one skipped test documents this).
- Tests of other areas (clean, scan, apps, orphans).

## Implementation notes (fill in after the work)

- What changed: tests in `move_safety_test.go`; shared helpers in `move_test.go`. Production hooks (no behaviour change): `driveType` and `removeAllFn` vars.
- How it was verified: `go vet ./...` clean; `go test -count=1 ./...` passes; `go test -count=3 -run Move .` and `-count=3 -run 'TestT[0-9]_'` pass. Coverage (`go test -cover` profile): move.go 93.5% (`pathRules` 100%, `preflight` 100%, `finishMove` 90%).
- Known limits: The drive type is faked through the `driveType` hook; a real removable drive was not used.
