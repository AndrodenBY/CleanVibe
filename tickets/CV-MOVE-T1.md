# CV-MOVE-T1 — Unit tests for: Free-space check (CV-MOVE-1)

| Field | Value |
|---|---|
| **Key** | CV-MOVE-T1 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, windows |
| **Status** | Done |
| **Source** | Test plan for CV-MOVE-1; gaps from the CV-MOVE report "not verified" list |
| **Depends on** | CV-MOVE-1 |
| **Files** | `move_space_test.go` (tests only); small hooks in `move_space.go` where needed |

## Problem

**As a** maintainer who must trust `cleanvibe move` with real app folders
**I want** every case of this feature to have an automated test, good and bad
**Need to** `test-free-space-check`

## Summary

Unit tests for Free-space check (CV-MOVE-1). Production file(s): move_space.go. Each test has the name `TestT1_<id>_<Name>`. Tests use `t.TempDir()`, need no admin rights, and do not depend on timing (hooks replace waits). A test that needs admin calls `t.Skip` with the reason. Hooks added to production code do not change behaviour.

## Acceptance criteria

- [x] **AC1** Every POSITIVE case below has a test that passes.

| ID | Test | Given / When / Then |
|---|---|---|
| P1 | `TestT1_P1_NeedBytes` | Given sizes 0, 1 and 1000, when needBytes runs, then it returns 0, 1 and 1050. |
| P2 | `TestT1_P2_NearestExistingSelf` | Given an existing folder, when nearestExisting runs, then it returns that folder. |
| P3 | `TestT1_P3_NearestExistingAncestor` | Given a deep path that does not exist, when nearestExisting runs, then it returns the first existing parent. |
| P4 | `TestT1_P4_NearestExistingSkipsFile` | Given a path below a regular file, when nearestExisting runs, then it skips the file and returns its folder. |
| P5 | `TestT1_P5_ExactFitPasses` | Given free space equal to size plus 5 percent, when checkSpace runs, then it returns nil. |
| P6 | `TestT1_P6_ZeroSizePasses` | Given size 0 and free space 0, when checkSpace runs, then it returns nil. |
| P7 | `TestT1_P7_RealDriveSmallSize` | Given the real temp drive and 1000 bytes, when checkSpace runs, then it returns nil. |

- [x] **AC2** Every NEGATIVE case below has a test that passes. Each asserts that nothing was lost or changed.

| ID | Test | Given / When / Then |
|---|---|---|
| N1 | `TestT1_N1_OneByteShort` | Given free space one byte below the need, when checkSpace runs, then it fails and the message shows need, free and the drive. |
| N2 | `TestT1_N2_FreeSpaceReadError` | Given the free-space call fails, when checkSpace runs, then it fails with "cannot read free space". |
| N3 | `TestT1_N3_ImpossibleSize` | Given the real drive and 2^60 bytes, when checkSpace runs, then it fails. |
| N4 | `TestT1_N4_MoveRefusedNothingChanged` | Given a full target drive (fake), when move runs, then it fails, the target is absent, the source is intact and the journal is empty. |

- [x] **AC3** (failure case) Given a test run 3 times in a row, when `go test -count=3` runs, then no test fails (no flaky test).
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes. The coverage of move_space.go is written in the notes.

## Out of scope

- Tests that need admin rights (one skipped test documents this).
- Tests of other areas (clean, scan, apps, orphans).

## Implementation notes (fill in after the work)

- What changed: tests in `move_space_test.go`; shared helpers in `move_test.go`. Production hooks (no behaviour change): `freeBytes` is now a var (fake free space).
- How it was verified: `go vet ./...` clean; `go test -count=1 ./...` passes; `go test -count=3 -run Move .` and `-count=3 -run 'TestT[0-9]_'` pass. Coverage (`go test -cover` profile): move_space.go 85.7% (`needBytes`, `nearestExisting`, `checkSpace` 100%; the real `freeBytes` error branch is the only gap).
- Known limits: none
