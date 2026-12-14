# CV-MOVE-T6 — Unit tests for: Junction without cmd (CV-MOVE-6)

| Field | Value |
|---|---|
| **Key** | CV-MOVE-T6 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, windows |
| **Status** | Done |
| **Source** | Test plan for CV-MOVE-6; gaps from the CV-MOVE report "not verified" list |
| **Depends on** | CV-MOVE-6 |
| **Files** | `move_junction_test.go` (tests only); small hooks in `move_junction.go` where needed |

## Problem

**As a** maintainer who must trust `cleanvibe move` with real app folders
**I want** every case of this feature to have an automated test, good and bad
**Need to** `test-junction-without-cmd`

## Summary

Unit tests for Junction without cmd (CV-MOVE-6). Production file(s): move_junction.go. Each test has the name `TestT6_<id>_<Name>`. Tests use `t.TempDir()`, need no admin rights, and do not depend on timing (hooks replace waits). A test that needs admin calls `t.Skip` with the reason. Hooks added to production code do not change behaviour.

## Acceptance criteria

- [x] **AC1** Every POSITIVE case below has a test that passes.

| ID | Test | Given / When / Then |
|---|---|---|
| P1 | `TestT6_P1_SpecialNames` | Given names with spaces, &, %PATH%, ^ and "x & echo hacked", when makeJunction runs, then reading through the link returns the target file. |
| P2 | `TestT6_P2_IsJunctionPlainFileMissing` | Given a plain folder, a file and a missing path, when isJunction runs, then false for all. |
| P3 | `TestT6_P3_RemoveKeepsTarget` | Given a junction, when os.Remove runs on it, then the target files remain. |
| P4 | `TestT6_P4_UnicodeTarget` | Given a unicode target path, when makeJunction runs, then it resolves. |

- [x] **AC2** Every NEGATIVE case below has a test that passes. Each asserts that nothing was lost or changed.

| ID | Test | Given / When / Then |
|---|---|---|
| N1 | `TestT6_N1_ExistingFolderUntouched` | Given the link path is an existing folder with a file, when makeJunction runs, then it fails and the file remains. |
| N2 | `TestT6_N2_TargetMissingNoLeftover` | Given a missing target, when makeJunction runs, then it fails and no link folder remains. |
| N3 | `TestT6_N3_TargetIsFile` | Given a file as target, when makeJunction runs, then it fails and no link folder remains. |
| N4 | `TestT6_N4_LinkParentMissing` | Given a link in a missing folder, when makeJunction runs, then it fails. |
| N5 | `TestT6_N5_NulInName` | Given a NUL character in the link name, when makeJunction runs, then it fails and no folder is made. |
| N6 | `TestT6_N6_LinkIsExistingFile` | Given the link path is a file, when makeJunction runs, then it fails and the file is intact. |

- [x] **AC3** (failure case) Given a test run 3 times in a row, when `go test -count=3` runs, then no test fails (no flaky test).
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes. The coverage of move_junction.go is written in the notes.

## Out of scope

- Tests that need admin rights (one skipped test documents this).
- Tests of other areas (clean, scan, apps, orphans).

## Implementation notes (fill in after the work)

- What changed: tests in `move_junction_test.go`; shared helpers in `move_test.go`. Production hooks (no behaviour change): no production change.
- How it was verified: `go vet ./...` clean; `go test -count=1 ./...` passes; `go test -count=3 -run Move .` and `-count=3 -run 'TestT[0-9]_'` pass. Coverage (`go test -cover` profile): move_junction.go 90.2% (`isJunction` 100%, `makeJunction` 89.1%).
- Known limits: The uncovered lines are the Windows API error branches (`CreateFile`, `DeviceIoControl` failures) that cannot be forced without a fake.
