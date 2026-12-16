# CV-GO-9 — internal/mover over a winapi.Backend (optional)

| Field | Value |
|---|---|
| **Key** | CV-GO-9 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | move |
| **Labels** | architecture |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-GO-8 |
| **Files** | new `internal/mover`, `internal/winapi`, `move*.go` |

## Problem

**As a** developer who wants to test the move state machine without hooks
**I want** the move steps to run against an interface that tests can fake
**Need to** `mover-backend-interface`

## Summary

Replace the global function variables (`mkJunction`, `removeAllFn`, `driveType`, `sameVolume`, `freeBytes`, `verifyFn`) with a `Backend` interface (registry, robocopy, reparse, volume info). Largest diff and least user benefit. Do it only if decision D6 says yes after CV-GO-8.

## Acceptance criteria

- [ ] **AC1** Given the refactor, then all move, undo and recovery tests pass and E2E output is byte-identical.
- [ ] **AC2** Given a fake Backend, then a crash at each journal state recovers (as `e2e_crash_test.go` does with real processes).
- [ ] **AC3** (failure case) Given a Backend error at each step, then the rollback leaves the source intact.
- [ ] **AC-T** `scripts/check.ps1` passes.

## Out of scope

- New move features.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
