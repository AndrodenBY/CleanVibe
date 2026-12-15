# CV-GO-4 — Add a fast `-short` test mode

| Field | Value |
|---|---|
| **Key** | CV-GO-4 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, speed |
| **Status** | Done |
| **Source** | Go best-practice review |
| **Depends on** | CV-GO-3 |
| **Files** | `e2e_helpers_test.go`, `main_test.go`, `version_test.go` |

## Problem

**As a** developer who runs tests after every edit
**I want** a quick test mode that skips the slow child-process tests
**Need to** `short-test-mode`

## Summary

`go test -short ./...` now skips every test that builds or runs the real binary. The skip sits in three shared helpers: `newE2E` (all e2e tests), `cliBin` (all `TestCLI_*` tests, unless `CV_TEST_BIN` is set) and `buildVersioned` (version tests). The full run is unchanged. Out of scope: faster in-process tests.

### Measurements (this machine, `-count=1`)

| Run | Before | After |
|---|---|---|
| `go test ./...` (full) | 154.6 s (156 s wall) | 154 to 179 s (load noise, same tests) |
| `go test -short ./...` | not available (same as full) | 31.5 to 39 s |

Biggest tests before: `TestCLI_RunsOnThisMachine` 79 s (real scan and orphans on the machine), `TestE2ECrashRecovery` 18 s, `TestVersion` 5.8 s, `TestE2EMoveRefusals` 5.7 s, `TestCLI_Usage` 3.4 s.

### Parallel tests: tried and rejected

I tried `t.Parallel()` on the 12 `TestE2ECrashRecovery` subtests. Eight failed. They share HKCU: the child process rewrites uninstall keys it finds, so one test's recovery changed another's key (`registry ... after restore` and a missing key). I reverted it. The in-process tests swap package globals (`journalPath`, `mkJunction`, `sameVolume`, `freeBytes`), so none is safe to parallelise. Result: no `t.Parallel()` added.

## Acceptance criteria

- [x] **AC1** Given `-short`, when `go test -short ./...` runs, then it passes and skips all child-process tests.
- [x] **AC2** Given no `-short`, when `go test ./...` runs, then every test runs as before and passes.
- [x] **AC3** (failure case) Given a test that shares state (registry, globals), when it is considered for `t.Parallel()`, then it is left serial. The failed attempt is recorded above.
- [x] **AC-T** Runs: `go test -short -count=1 ./...` (ok, 31 to 39 s), `go test -count=1 ./...` (ok, 178 s), `go test -race -short -count=2 .` (ok, 91 s).

## Out of scope

- Splitting the slow in-process move and undo tests (about 1 s each).

## Implementation notes (fill in after the work)

- What changed: three `testing.Short()` skips.
- How it was verified: the runs above.
- Known limits: the race run used `-short`. The full race run is in `scripts/check.ps1`.
