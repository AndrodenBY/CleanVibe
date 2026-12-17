# CV-PAR-16 — Serialised full-suite gate with a lock

| Field | Value |
|---|---|
| **Key** | CV-PAR-16 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | process, powershell, tooling |
| **Status** | Done |
| **Source** | Design discussion (2026-12-16): with 5 sessions on one machine, two full-suite runs can overlap and fail on load, not on code. |
| **Depends on** | CV-PAR-3 (`merge.ps1`) |
| **Files** | `scripts/par/merge.ps1`, `docs/parallel-work/merge.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** only one full-suite gate to run at a time, and one retry for a load failure
**Need to** `par-gate-lock`

## Summary

`par merge` and `par merge -Final` take the lock file `.par/gate.lock` (exclusive create, holds PID and start time) and remove it at the end, also after a failure. A second run waits up to `-WaitMinutes` (default 30), then exits 2. A lock whose PID is not running is stale: the script replaces it and prints a warning. A failing test is run once more by name before it counts as a failure. If the retry passes, the report says "flaky" and names the test.

## Acceptance criteria

- [x] **AC1** Given a free lock, when the gate runs, then it creates the lock and removes it at the end, also after a failure.
- [x] **AC2** (failure case) Given a live lock, when a second gate runs, then it waits and exits 2 after the timeout.
- [x] **AC3** Given a stale lock (PID not running), when the gate runs, then it replaces the lock and prints a warning.
- [x] **AC4** Given a test that fails once and passes on retry, when the gate runs, then the gate passes and the report says "flaky" with the test name.
- [x] **AC5** (failure case) Given a test that fails twice, when the gate runs, then the gate fails and the report shows the test name.
- [x] **AC6** Given the repo, when `.par/gate.lock` exists, then git ignores it.
- [x] **AC-T** `scripts/par/merge.ps1 -SelfTest` covers AC1 to AC5 with the fake `go`.

## Out of scope

- Changing the `go test` timeout.
- Retrying a test more than once.

## Implementation notes (fill in after the work)

- What changed: `Invoke-Gate` in merge.ps1 (lock `.par/gate.lock`, stale-PID replace, one retry by test name, "FLAKY"/"FAILED TESTS" report), used by the `-short` step and `-Final`; new `-WaitMinutes`; self-test section "gate lock"; docs section in merge.md. `.par/` was already ignored (checked with git check-ignore), so `.gitignore` is unchanged.
- How it was verified: `merge.ps1 -SelfTest` passes (6 new checks cover AC1–AC5, fake go). `gofmt -l .`, `go vet ./...`, `go test -short ./...` pass. AC6 by `git check-ignore -v .par/gate.lock`.
- Known limits: stale-lock removal is not atomic and PID reuse is not checked. The retry runs `./...` with `-run`, not only the failing package. A failure with no `--- FAIL:` line is not retried. `check` (verify.ps1) takes no lock.
