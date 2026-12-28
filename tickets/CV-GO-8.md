# CV-GO-8 — internal/safefs: deny list, path canon, journal

| Field | Value |
|---|---|
| **Key** | CV-GO-8 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | shared |
| **Labels** | architecture, safety |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-GO-7, CV-MOVE-15 |
| **Files** | `clean_locked_test.go`, `clean_safe.go`, `clean_safe_test.go`, `clean_swap_test.go`, `corral_move.go`, `fuzz_clean_test.go`, `fuzz_parsers_test.go`, `internal/safefs/deny.go`, `internal/safefs/deny_test.go`, `internal/safefs/guard_test.go`, `internal/safefs/journal.go`, `internal/safefs/path.go`, `internal/safefs/safefs.go`, `journal_guard_test.go`, `move.go`, `move_doctor.go`, `move_journal.go`, `move_journal_test.go`, `move_json_test.go`, `move_lock_test.go`, `move_path.go`, `move_path_test.go`, `move_precheck_test.go`, `move_space.go`, `move_space_test.go`, `move_test.go`, `move_testhook.go`, `qa_mutation_test.go`, `scripts/mutation/extra.go`, `scripts/mutation/main.go`, `util.go` |
| **Wave** | 7 |

## Problem

**As a** developer who wants one place for every delete, rename and journal write
**I want** the safety core in one package with a small API
**Need to** `internal-safefs`

## Summary

Move `clDenied`, `clNorm`, `clKept`, the path canon helper and the journal I/O into `internal/safefs`. Test hooks (`journalPath`, `freeBytes`) become an options struct. Add a test that fails when production code outside `safefs` calls `os.Remove`, `os.RemoveAll` or `os.Rename` (with an allow list in the test). Do this after phases 1-3, when the safety logic is stable. Fuzz tests move with the code and run against the new package.

## Acceptance criteria

- [x] **AC1** Given the move, then all deny-list, fuzz and journal tests pass unchanged.
- [x] **AC2** Given a new `os.RemoveAll` call in another package, then the guard test fails.
- [x] **AC3** (failure case) Given the mutation spot-check (`scripts/mutation`), then every safety condition still has a killing test.
- [x] **AC-T** `scripts/check.ps1` passes.

## Out of scope

- Changing safety rules. Adding new rules.

## Additional acceptance criteria (doc recheck, user approved)

Key note: the doc's "CV-GO-6 (package split)" patch belongs here. In this repo CV-GO-6 is the finished measuring spike.

- [x] **AC4** The `75 s` wall-time target is dropped (CV-QA-6 accepted as no-go). This ticket is scoped strictly to the compile-time and check-time `internal/safefs` mutation boundary, enforced by `scripts/check.ps1`.

## Implementation notes (fill in after the work)

- What changed:
  - New package `internal/safefs`. API: `Denied`, `Norm`, `Kept`, `ResetDeny` (used by tests only), `FinalPath`, `CanonOrRaw`, `UnderOrEq`, `NearestExisting`, `DefaultJournalPath`, `ParseJournal`, `LoadJournal`, `DamagedError`, `WriteJSONAtomic`. The hooks are in `Options` (`JournalPath`, `FreeBytes`, `FinalPath`, `MoveFileEx`), with one variable `Opts`.
  - Main keeps `clDenied`, `clNorm`, `clKept`, `finalPath`, `canonOrRaw`, `underOrEq`, `nearestExisting`, `parseJournal` and `loadJournal` as one-line calls with the same signatures. `journalPath` was a variable and is now a function. The journal record type, rollback and recovery stay in main.
  - `internal/safefs/guard_test.go`: `TestShared_DeletesOnlyInSafefs` with an allow list of 25 entries (file, function, call, exact count), and `TestShared_GuardSeesEachForm`.
  - Tests moved to `internal/safefs/deny_test.go`: `TestClean_DenyTableFollowsSetenv`, `TestClean_DenyTableSkipsEmptyEnv`, `FuzzClean_DenyList`, `FuzzClean_CanonicalUnderOrEq`.
  - The other changed test files change only the hook setup or a name, except these: `clean_safe_test.go` (new `TestClean_DeniedEntryInWalk`), `move_journal_test.go` (new `TestMove_JournalWriteFailsNothingMoves`) and `move_json_test.go` (one line removed: dead assignment on main, blocked staticcheck). No assertion changed.
  - `scripts/mutation`: M2, M3 and M17 to M21 point at `internal/safefs/deny.go`. The patterns of M3, M4, M8, M13, M19, M20 and M21 did not match exactly once on main. They are repaired.
- How it was verified:
  - AC1: root package, 620 tests: 615 pass, 0 fail, 5 skip. All `internal/` packages pass. Old and new code gave the same result in 132,300 table comparisons and 7,931 random comparisons.
  - AC2: a new file in `internal/rules` with an aliased `os.RemoveAll` fails the guard. A second `os.Remove` in `makeJunction` fails it too. Both trials are removed.
  - AC3: 28 mutations. The run killed 26. M1 and M10 survived. The related tests also miss them on a copy of main, because an earlier check returns the same result. The two new tests kill them.
  - AC4: scope statement only. No wall-time target was measured.
  - AC-T: the steps of `check.ps1` ran one by one, because the worktree has no `.tools` and the script would download the tools. `go vet` (also with `crashtest`), gofmt, staticcheck, govulncheck, tests, race run and repeat run (5 times) pass. The tests ran in parts, and the load-sensitive tests ran alone. `twovol.ps1` returned 2 (skipped, no administrator rights), which `check.ps1` accepts. `go vet -tags twovol` passes.
- Known limits:
  - The two-volume tests did not run.
  - The normal, race and repeat runs used binaries from before the last test edits. The two new tests and `TestMove_JSON_DryRun` ran again after their edits.
  - The mutation runs skipped the E2E, `LockContention` and real-machine tests, because a mutant turns a protection off.
  - The guard sees `os.Remove`, `os.RemoveAll` and `os.Rename` only. It does not see `os.Root` methods (`par.Remove` in `clean_safe.go`) or direct Windows calls.
  - `Opts` is a package variable, so tests that change it must not run in parallel.
  - `internal/orphan` keeps its own `UnderOrEq`. `docs/guide` is not updated.
