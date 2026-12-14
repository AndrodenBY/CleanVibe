# CV-MOVE-T3 — Unit tests for: Robocopy copy and verify (CV-MOVE-3)

| Field | Value |
|---|---|
| **Key** | CV-MOVE-T3 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, windows |
| **Status** | In Review |
| **Source** | Test plan for CV-MOVE-3; gaps from the CV-MOVE report "not verified" list |
| **Depends on** | CV-MOVE-3 |
| **Files** | `move_copy_test.go` (tests only); small hooks in `move_copy.go` where needed |

## Problem

**As a** maintainer who must trust `cleanvibe move` with real app folders
**I want** every case of this feature to have an automated test, good and bad
**Need to** `test-robocopy-copy-and-verify`

## Summary

Unit tests for Robocopy copy and verify (CV-MOVE-3). Production file(s): move_copy.go. Each test has the name `TestT3_<id>_<Name>`. Tests use `t.TempDir()`, need no admin rights, and do not depend on timing (hooks replace waits). A test that needs admin calls `t.Skip` with the reason. Hooks added to production code do not change behaviour.

## Acceptance criteria

- [ ] **AC1** Every POSITIVE case below has a test that passes (P7 is skipped without admin, the rest pass).

| ID | Test | Given / When / Then |
|---|---|---|
| P1 | `TestT3_P1_RobocopyExitCodes` | Given exit codes 0-7, when robocopyOK runs, then true. Given 8, 16, -1, then false. |
| P2 | `TestT3_P2_ArgsAdminAndNot` | Given admin true and false, when robocopyArgs runs, then /COPYALL or /COPY:DATS plus /E /DCOPY:DAT /R:1 /W:1 /XJ are present. |
| P3 | `TestT3_P3_NestedAndSpecialNames` | Given nested folders and names with unicode, spaces, & and %, when copyVerified runs, then the target has the same file list and sizes. |
| P4 | `TestT3_P4_AttributesAndTimes` | Given hidden and read-only files, an old mtime and an empty folder, when copied, then attributes, mtime and the folder exist in the target. |
| P5 | `TestT3_P5_LongPath` | Given a path over 300 characters, when copied, then the file exists in the target. |
| P6 | `TestT3_P6_DACLPreserved` | Given a file with an explicit Users read ACE, when copied, then the target file has that ACE (icacls). |
| P7 | `TestT3_P7_OwnerPreserved` | Given an elevated process, when copied, then the owner is the same. Skipped when not elevated. |
| P8 | `TestT3_P8_EmptySource` | Given an empty source folder, when copyVerified runs, then it succeeds and the target is an empty folder. |
| P9 | `TestT3_P9_VerifyEqualTrees` | Given identical trees, when verifyCopy runs, then nil. |
| P10 | `TestT3_P10_FindLinkNone` | Given a tree without links, when findLink runs, then it returns "". |
| P11 | `TestT3_P11_TailTrims` | Given 30 lines, when tail(…, 15) runs, then the last 15 lines return. Given fewer lines, all lines return. |
| P12 | `TestT3_P12_ListTreeCaseInsensitive` | Given a tree, when listTree runs, then keys are lower case relative paths and folders have size -1. |

- [x] **AC2** Every NEGATIVE case below has a test that passes. Each asserts that nothing was lost or changed.

| ID | Test | Given / When / Then |
|---|---|---|
| N1 | `TestT3_N1_VerifyMissingAndSize` | Given one file removed and one file changed in the copy, when verifyCopy runs, then both are named. |
| N2 | `TestT3_N2_VerifyExtraFile` | Given an extra file in the copy, when verifyCopy runs, then it fails with "extra in copy". |
| N3 | `TestT3_N3_DiffCappedAtFive` | Given 8 differences, when diffTrees runs, then 5 are returned, sorted. |
| N4 | `TestT3_N4_VerifyFailureRemovesTarget` | Given verification fails (injected), when copyVerified runs, then the target is removed and the source is intact. |
| N5 | `TestT3_N5_LinkInsideRefused` | Given a junction inside the source, when copyVerified runs, then it fails naming the link and the target is not created. |
| N6 | `TestT3_N6_RobocopyFailureReported` | Given a missing source, when copyVerified runs, then it fails with the robocopy output and no target remains. |
| N7 | `TestT3_N7_ListTreeMissingRoot` | Given a missing folder, when listTree runs, then it returns an error. |
| N8 | `TestT3_N8_VerifyMissingTargetFolder` | Given a target folder that does not exist, when verifyCopy runs, then it returns an error. |

- [x] **AC3** (failure case) Given a test run 3 times in a row, when `go test -count=3` runs, then no test fails (no flaky test).
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes. The coverage of move_copy.go is written in the notes.

## Out of scope

- Tests that need admin rights (one skipped test documents this).
- Tests of other areas (clean, scan, apps, orphans).

## Implementation notes (fill in after the work)

- What changed: tests in `move_copy_test.go`; shared helpers in `move_test.go`. Production hooks (no behaviour change): `verifyFn` var (inject a verify failure), `startHook` var.
- How it was verified: `go vet ./...` clean; `go test -count=1 ./...` passes; `go test -count=3 -run Move .` and `-count=3 -run 'TestT[0-9]_'` pass. Coverage (`go test -cover` profile): move_copy.go 96.9% (`copyTree` 92%, `verifyCopy` 89%).
- Known limits: P7 (owner copy with `/COPYALL`) is SKIPPED: it needs an elevated process. All other cases pass. Status stays In Review until the suite is run once as admin.
