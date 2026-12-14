# CV-MOVE-T2 — Unit tests for: Running-app check (CV-MOVE-2)

| Field | Value |
|---|---|
| **Key** | CV-MOVE-T2 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, windows |
| **Status** | Done |
| **Source** | Test plan for CV-MOVE-2; gaps from the CV-MOVE report "not verified" list |
| **Depends on** | CV-MOVE-2 |
| **Files** | `move_proc_test.go` (tests only); small hooks in `move_proc.go` where needed |

## Problem

**As a** maintainer who must trust `cleanvibe move` with real app folders
**I want** every case of this feature to have an automated test, good and bad
**Need to** `test-running-app-check`

## Summary

Unit tests for Running-app check (CV-MOVE-2). Production file(s): move_proc.go. Each test has the name `TestT2_<id>_<Name>`. Tests use `t.TempDir()`, need no admin rights, and do not depend on timing (hooks replace waits). A test that needs admin calls `t.Skip` with the reason. Hooks added to production code do not change behaviour.

## Acceptance criteria

- [x] **AC1** Every POSITIVE case below has a test that passes.

| ID | Test | Given / When / Then |
|---|---|---|
| P1 | `TestT2_P1_ImagePathExeForms` | Given ImagePath values (quoted with args, unquoted with spaces, plain, \??\ prefix, %SystemRoot%), when imagePathExe runs, then it returns the exe path. |
| P2 | `TestT2_P2_EmptyFolderNoBlockers` | Given an empty folder, when runningUnder runs, then the list is empty. |
| P3 | `TestT2_P3_ProcessUnderFolderListed` | Given a process started from an exe in the folder, when runningUnder runs, then the list names the exe and the PID. |
| P4 | `TestT2_P4_ProcessInSubfolderListed` | Given a process started from a sub-folder of the folder, when runningUnder runs, then it is listed. |
| P5 | `TestT2_P5_StoppedProcessNotListed` | Given the process was killed and waited for, when runningUnder runs, then the list is empty. |
| P6 | `TestT2_P6_LoadedModuleListed` | Given a DLL from the folder loaded in a process, when procHit runs, then it returns the DLL path. |
| P7 | `TestT2_P7_RunningServiceListed` | Given the System32 folder (holds running services), when servicesUnder runs, then at least one running service is listed. |
| P8 | `TestT2_P8_ServiceRunningUnknownIsRunning` | Given no service manager handle, when serviceRunning runs, then it returns true (safe default). |

- [x] **AC2** Every NEGATIVE case below has a test that passes. Each asserts that nothing was lost or changed.

| ID | Test | Given / When / Then |
|---|---|---|
| N1 | `TestT2_N1_SiblingPrefixNotListed` | Given a process in folder app2, when runningUnder runs for app, then it is not listed. |
| N2 | `TestT2_N2_ImagePathExeOddInputs` | Given an empty value, an unterminated quote and a path without .exe, when imagePathExe runs, then it does not panic and returns the sensible text. |
| N3 | `TestT2_N3_NoServiceInTempFolder` | Given an empty temp folder, when servicesUnder runs, then the list is empty. |
| N4 | `TestT2_N4_MoveRefusedWhileRunning` | Given a running process in the source, when a cross-volume move runs, then it fails with "running", nothing is copied or journaled. |
| N5 | `TestT2_N5_SameVolumeMoveRefusedWhileRunning` | Given a running process in the source, when a same-volume move runs, then it fails and the source is intact. |
| N6 | `TestT2_N6_UndoRefusedWhileRunning` | Given a finished move and a process running from the target, when undo runs, then it fails and the junction is intact. |
| N7 | `TestT2_N7_BlockerMessageNamesProcess` | Given a running process, when checkNotRunning runs, then the error text contains the exe name. |

- [x] **AC3** (failure case) Given a test run 3 times in a row, when `go test -count=3` runs, then no test fails (no flaky test).
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes. The coverage of move_proc.go is written in the notes.

## Out of scope

- Tests that need admin rights (one skipped test documents this).
- Tests of other areas (clean, scan, apps, orphans).

## Implementation notes (fill in after the work)

- What changed: tests in `move_proc_test.go`; shared helpers in `move_test.go`. Production hooks (no behaviour change): no production change.
- How it was verified: `go vet ./...` clean; `go test -count=1 ./...` passes; `go test -count=3 -run Move .` and `-count=3 -run 'TestT[0-9]_'` pass. Coverage (`go test -cover` profile): move_proc.go 94.5% (`runningUnder`, `procHit`, `imagePathExe`, `checkNotRunning` 100%).
- Known limits: P7 skips itself only if no running service under System32 is visible to the user (not the case on the test machine).
