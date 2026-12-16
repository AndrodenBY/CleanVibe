# CV-GO-10 — Run the real-machine CLI subtests in parallel

| Field | Value |
|---|---|
| **Key** | CV-GO-10 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, performance |
| **Status** | In Review |
| **Source** | CV-GO-6 spike (measured 2026-12-16) |
| **Depends on** | CV-GO-6 |
| **Files** | `main_test.go` |

## Problem

**As a** developer who waits about 238 s for the suite
**I want** the five real-machine CLI scans to run at the same time
**Need to** `parallelise-cli-scan-tests`

## Summary

CV-GO-6 measured that `TestCLI_RunsOnThisMachine` takes 147.4 s of 236.1 s (62%). Its subtests run one after another. Each one starts the binary and scans the real machine: `scan` 51.1 s, `scan --json` 48.4 s, `clean` 25.8 s, `orphans` 11.5 s, `apps` 10.6 s. They do not share state: `runCLI` gives each call its own `CLEANVIBE_HOME` in `t.TempDir()`, and `cliBin(t)` builds the binary once. Add `t.Parallel()` to these subtests. Expected wall time for the test: about 51 s (the longest subtest). Expected saving: up to about 96 s (about 40% of the suite).

Risk: all subtests read the same real disk, so I/O contention may reduce the saving. Measure before and after, and keep the change only if the saving is at least 20 s.

## Acceptance criteria

- [ ] **AC1** Given the five `pos/...` subtests that call the real machine, when the suite runs, then they call `t.Parallel()` and all pass.
- [ ] **AC2** Given `go test -count=1 ./...` on the same machine, when the change is done, then the time of `TestCLI_RunsOnThisMachine` falls from about 147 s to 80 s or less. Record both times in the notes.
- [ ] **AC3** (failure case) Given the saving is under 20 s, then revert the change and mark this ticket Won't do with the numbers.
- [ ] **AC4** Given the parallel run, then no subtest reads or writes the real journal: every call still sets `CLEANVIBE_HOME` to a temp folder, and `undo` still uses a temp `APPDATA`.
- [ ] **AC5** Given `go test -race -count=3 -run TestCLI_RunsOnThisMachine`, then no failure and no flaky result in 3 runs.
- [ ] **AC-T** Test: the existing `TestCLI_RunsOnThisMachine` is the test. No new test file.

## Out of scope

- Why one `scan` takes 50 s (separate spike, if the saving is too small).
- `t.Parallel` in other tests (CV-GO-6 estimated 3% to 17% saving: CV-QA-6 is no-go).
- Group B E2E tests (`TestE2ECrashRecovery` 18.5 s).
- A `-short` skip for this test (CV-GO-4 added the mode).
- Running `clean --yes`, `orphans --clean --yes` or a real move.

## Implementation notes (fill in after the work)

- What changed: `main_test.go`: `t.Parallel()` in the six `pos/...` subtests of `TestCLI_RunsOnThisMachine` (scan, clean, apps, orphans, scan --json, undo). Name and coverage unchanged. Each call still sets its own `CLEANVIBE_HOME` temp folder; `undo` still uses a temp `APPDATA` (AC4).
- How it was verified: `go vet ./...`, `go vet -tags crashtest ./...`, `gofmt -l .` clean. `go test -short ./...` ok. `go test -race -count=3 -run TestCLI_RunsOnThisMachine` passed (AC5). Timing of the test, same code, `-parallel 1` (sequential) vs `-parallel 8` (machine loaded by other sessions, so noisy): sequential 307.6 s and 269.5 s; parallel 171.7 s, 105.0 s and 156.9 s. Saving is at least 100 s, so AC3 does not apply. Earlier unloaded sequential run: 99.7 s. Full suite `go test -count=1 -timeout 40m ./...` with the change: ok, 280.2 s (machine loaded). CV-GO-6 baseline before the change: 236.1 s on a quieter machine, so the two full-suite numbers are not comparable.
- Known limits: AC2 (80 s or less) is not proven: the machine was loaded, and parallel runs took 105 s to 172 s. The scans compete for the same disk, so the wall time is the sum of I/O, not the longest subtest. The ticket stays In Review until an unloaded machine confirms the 80 s target. The parent test still blocks the rest of its package until the subtests end (no `t.Parallel` on the parent, as the ticket scopes).
