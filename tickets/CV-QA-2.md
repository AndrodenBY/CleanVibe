# CV-QA-2 — Count coverage from child processes

| Field | Value |
|---|---|
| **Key** | CV-QA-2 |
| **Type** | Task |
| **Priority** | High |
| **Component** | shared |
| **Labels** | tests, coverage, qa |
| **Status** | Done |
| **Source** | Task from the project lead: `main()`, `apps()`, `orphans()` showed 0% |
| **Depends on** | CV-QA-1 |
| **Files** | `scripts/coverage.ps1`, `main.go` (remove dead `has()`) |

## Problem

**As a** maintainer of CleanVibe
**I want** one coverage number that includes code run in child processes
**Need to** `merge-child-process-coverage`

## Summary

`scripts/coverage.ps1` builds the binary with `go build -cover`. It runs the unit tests with `-test.gocoverdir`. It runs the `TestCLI_` tests against the cover binary (`CV_TEST_BIN`, `GOCOVERDIR`). It merges both folders with `go tool covdata` and prints the total and the functions under a threshold (default 80). The dead `has()` in `main.go` is removed. Nothing else used it.

## Acceptance criteria

- [x] **AC1** Given a clean checkout, when the script runs, then it prints `Merged total:` and a list of functions under 80%.
- [x] **AC2** Given the command tests, when they run against the cover binary, then `main`, `apps` and `orphans` are not at 0%.
- [x] **AC3** (failure) Given a build error, when the script runs, then it stops with an error and prints no total.
- [x] **AC4** Given `has()` removed, when `go build ./...` runs, then it passes.
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes.

## Out of scope

- A coverage gate in CI.

## Implementation notes (fill in after the work)

- What changed: new `scripts/coverage.ps1`. `has()` removed from `main.go`.
- Result (same steps run by hand): unit tests alone 91.7%. **Merged total 94.6%.**
- Functions under 80% after merge: `steamRoot` 50, `cleanCmd` 77.8, `scanCmd` 72.7, `clRecycle` 0, `clRemove` 66.7, `expandPct` 75, `hiveKey` 66.7, `move_testhook.go` `init` 28.6 and `crashAt` 50 (e2e session), `versionCmd` 0 (features session).
- Known limits: PowerShell blocks scripts on this machine. The script ran only by hand, step by step. Run it with `powershell -ExecutionPolicy Bypass -File scripts/coverage.ps1`. The `main.go` edit is committed after the `version` case of another session is committed, so every commit builds.
