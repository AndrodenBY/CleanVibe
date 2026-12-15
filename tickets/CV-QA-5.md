# CV-QA-5 — Mutation spot-check of the safety conditions

| Field | Value |
|---|---|
| **Key** | CV-QA-5 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, safety, qa |
| **Status** | Done |
| **Source** | Task from the project lead: check that tests fail when a safety condition breaks |
| **Depends on** | CV-QA-1 to CV-QA-4 |
| **Files** | `qa_mutation_test.go`, `scripts/mutation/` (runner, own Go module) |

## Problem

**As a** maintainer of CleanVibe
**I want** proof that the tests fail when an important condition is broken
**Need to** `mutation-spot-check`

## Summary

The runner `scripts/mutation` copies the repo to a temp folder (without `.git`). It applies one text mutation to the copy. It runs `go test -failfast -skip TestCLI_ ./...` and reports `KILLED`, `SURVIVED` or an error. It never changes the real tree. Run: `cd scripts/mutation; go run . <repo path> TestCLI_ [M1 M2 ...]`. 28 mutations ran, three at a time.

## Acceptance criteria

- [x] **AC1** Given 28 mutations of safety conditions, when the suite runs on each, then the survivors are listed in the table below.
- [x] **AC2** Given a survivor, when it is analysed, then a test is added that fails on it (`qa_mutation_test.go`) and the mutation runs again as KILLED.
- [x] **AC3** (failure) Given a mutation that does not match the code (code changed by another session), when the runner starts, then it prints `PATTERN COUNT 0` and runs no tests. It does not report a false KILLED.
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes.

## Result

| # | Mutation | File | Result | Killed by |
|---|---|---|---|---|
| M1 | deny-list check skipped in delete | clean_safe.go | killed | TestDeniedStopsDelete |
| M2 | drive root not denied | clean_safe.go | killed | TestDenied |
| M3 | Program Files tree not denied | clean_safe.go | killed | TestDenied |
| M4 | junction not skipped in delete | clean_safe.go | killed | TestEatJunctionNotFollowed |
| M5 | free-space compare off (`free < 0`) | move_space.go | killed | TestE2EMoveRefusals |
| M6 | 5 percent margin removed | move_space.go | killed | TestT1_P1_NeedBytes |
| M7 | verify step skipped | move_copy.go | killed | TestT3_N4_VerifyFailureRemovesTarget |
| M8 | running-app check skipped | move.go | killed | TestE2EMoveRefusals |
| M9 | existing destination allowed | move.go | killed | TestE2EMoveRefusals |
| M10 | journal not written first | move.go | killed | TestT4_N11_JournalNotWritable |
| M11 | rollback keeps the target copy | move_journal.go | killed | TestE2ECrashRecovery |
| M12 | target inside source allowed | move.go | killed (a hang in the e2e test, also the pathRules unit test) | TestE2EMoveRefusals / move_safety_test |
| M13 | move of a WINDIR path allowed | move.go | killed | TestE2EMoveProtected |
| M14 | recent files not kept | clean_safe.go | killed | TestMinAgeAndFutureFile |
| M15 | junction at rule root followed | clean.go | killed | TestRootJunctionSkipped |
| M16 | recovery ignores live process | move_journal.go | killed | TestT4_N14_RecoverSkipsLiveProcess |
| M17 | path case ignored | clean_safe.go | killed | TestDenied |
| M18 | `\\?\` prefix kept | clean_safe.go | killed | TestCleanT1_DenyList |
| M19 | exact folder (profile) not denied | clean_safe.go | killed | TestDenied |
| M20 | parent of protected folder not denied | clean_safe.go | killed | TestDenied |
| M21 | Windows allow list inverted | clean_safe.go | killed | TestRuleSafety |
| M22 | unset variable expands to empty | clean_rules.go | killed | TestExpand |
| M23 | user rule does not replace same id | clean_rules.go | killed | TestUserRulesMerge |
| M24 | free equal to need refused (`free <= need`) | move_space.go | killed | TestT1_P5_ExactFitPasses (new test also covers it) |
| **M25** | **links inside source not rejected** | move_copy.go | **SURVIVED, then killed** | **TestQA5_CopyRefusesLinkInside (new)** |
| M26 | rollback ignores junction at source | move_journal.go | killed | TestFix2_N1_WrongJunctionRollsBack |
| M27 | recovery does not finish a linked move | move_journal.go | killed | TestE2ECrashRecovery |
| M28 | keep list ignored | clean_safe.go | killed | TestLockedFiles |

Surviving after the new tests: none. One survivor in the first run (M25). M2 and M24 needed a second run: M2 had a transient build error from another session, and my first M24 text (`free <= need-1`) was equal to the original for integers, so it was not a real mutation.

## Out of scope

- Mutation of every line. This is a spot-check of 28 conditions.
- Mutation of the `TestCLI_` tests (skipped in the runner, they take minutes on the real machine).

## Implementation notes (fill in after the work)

- What changed: `qa_mutation_test.go` (boundary of the space check, junction in the source for the copy, plain copy still works). New runner in `scripts/mutation/`.
- How it was verified: every mutation re-run after the new tests. M1 ran a dry run over `C:\` and `%USERPROFILE%` in a temp copy and deleted nothing.
- Known limits: patterns are exact text. When an owner changes the code, a pattern may match nothing (reported as `PATTERN COUNT 0`). M12 is killed by a hang (15 minute timeout), because the copy never ends.
