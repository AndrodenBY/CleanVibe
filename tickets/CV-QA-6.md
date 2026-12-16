# CV-QA-6 — Inject the test environment and allow t.Parallel

| Field | Value |
|---|---|
| **Key** | CV-QA-6 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, architecture |
| **Status** | Won't do |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-GO-6 |
| **Files** | `move*.go`, `move_test.go`, other tests that call `isolate` |

## Problem

**As a** developer who runs the suite many times a day
**I want** tests to use an injected environment instead of nine swapped globals
**Need to** `inject-test-env`

## Summary

`isolate()` swaps `journalPath`, `uninstallRoots`, `sameVolume`, `mkJunction`, `removeAllFn`, `driveType`, `verifyFn`, `startHook`, `freeBytes` (`move_test.go:26-46`). Group them in one `moveEnv` struct held by the move functions (default value in production, fresh value per test). Each test gets its own journal dir and its own HKCU key named from `t.Name()`, removed in `t.Cleanup`. Then add `t.Parallel()` to tests that touch no other global. Do this only if CV-GO-6 shows a real gain. Production behaviour stays identical; the `crashtest` hooks stay.

## Acceptance criteria

- [ ] **AC1** Given the refactor, then `go test ./...` passes and merged coverage does not drop by more than 0.2 points (94.6% today).
- [ ] **AC2** Given `go test -race -count=3` on the parallel tests, then no race occurs and no key is left under `HKCU\Software`.
- [ ] **AC3** (failure case) Given a test that panics, then `t.Cleanup` still removes its key and temp folder.
- [ ] **AC-T** `scripts/check.ps1` passes. `journal_guard_test.go` still proves the real journal is untouched.

## Out of scope

- Moving code to `internal/` (CV-GO-7 and later).

## Decision (doc recheck, user approved)

Won't do. CV-GO-6 measured the suite: parallel unit tests save 3% at best (about 16% if all in-process move tests ran in parallel), and 62% of the run time is one test, `TestCLI_RunsOnThisMachine`. The replacement is the placeholder ticket CV-GO-10 (run that test's five scans in parallel). The old 75 s target is dropped.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
