# CV-GO-8 — internal/safefs: deny list, path canon, journal

| Field | Value |
|---|---|
| **Key** | CV-GO-8 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | shared |
| **Labels** | architecture, safety |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-GO-7, CV-MOVE-15 |
| **Files** | new `internal/safefs`, `clean_safe.go`, `move_journal.go`, `move_path.go`, tests, fuzz tests |

## Problem

**As a** developer who wants one place for every delete, rename and journal write
**I want** the safety core in one package with a small API
**Need to** `internal-safefs`

## Summary

Move `clDenied`, `clNorm`, `clKept`, the path canon helper and the journal I/O into `internal/safefs`. Test hooks (`journalPath`, `freeBytes`) become an options struct. Add a test that fails when production code outside `safefs` calls `os.Remove`, `os.RemoveAll` or `os.Rename` (with an allow list in the test). Do this after phases 1-3, when the safety logic is stable. Fuzz tests move with the code and run against the new package.

## Acceptance criteria

- [ ] **AC1** Given the move, then all deny-list, fuzz and journal tests pass unchanged.
- [ ] **AC2** Given a new `os.RemoveAll` call in another package, then the guard test fails.
- [ ] **AC3** (failure case) Given the mutation spot-check (`scripts/mutation`), then every safety condition still has a killing test.
- [ ] **AC-T** `scripts/check.ps1` passes.

## Out of scope

- Changing safety rules. Adding new rules.

## Additional acceptance criteria (doc recheck, user approved)

Key note: the doc's "CV-GO-6 (package split)" patch belongs here. In this repo CV-GO-6 is the finished measuring spike.

- [ ] **AC4** The `75 s` wall-time target is dropped (CV-QA-6 accepted as no-go). This ticket is scoped strictly to the compile-time and check-time `internal/safefs` mutation boundary, enforced by `scripts/check.ps1`.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
