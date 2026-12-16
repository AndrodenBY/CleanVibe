# CV-GO-6 — Spike: measure where test time goes

| Field | Value |
|---|---|
| **Key** | CV-GO-6 |
| **Type** | Spike |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, performance |
| **Status** | Done (spike, measured; no code) |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | this ticket only (numbers recorded here) |

## Problem

**As a** developer who waits about 250 s for the suite
**I want** real numbers for which tests are slow, before any parallel work
**Need to** `measure-test-time`

## Summary

The audit claims 60-75% less time with `t.Parallel` and no global hooks. No test uses `t.Parallel` today, and the claim has no data. Run `go test -json -count=1 ./...`, sum time per test and per file, split into: E2E (builds the binary, runs robocopy), fuzz and mutation, registry, pure unit. Then estimate the best case if all global-based unit tests ran in parallel (Amdahl). Result: a table in this ticket and a go or no-go for CV-QA-6.

## Acceptance criteria

- [ ] **AC1** Given the suite, when the spike ends, then a table of time per group is in this ticket.
- [ ] **AC2** Given the table, then the estimate of savings from parallel unit tests is stated with its assumptions.
- [ ] **AC3** (failure case) Given the estimate is below 20 percent, then CV-QA-6 is marked Won't do.
- [ ] **AC-T** Not applicable: no code. `git diff --stat` shows only this file.

## Out of scope

- Changing any test.

## Implementation notes (fill in after the work)

- What changed: nothing but this file. Measured on 2026-12-16 with `go test -json -count=1 ./...` (12 logical cores, one package, 265 top-level tests, no skips). Wall time 238.1 s. Sum of top-level test times 236.1 s.

**Time per group (top-level tests, sum of `Elapsed`)**

| Group | Tests | Seconds | Share |
|---|---|---|---|
| A. `TestCLI_RunsOnThisMachine` (real-machine `scan`, `clean`, `apps`, `orphans`, `scan --json`) | 1 | 147.4 | 62.4% |
| B. Other E2E (`e2e_*`, `version_test`, other `main_test`; build binary and run it) | 16 | 47.8 | 20.2% |
| E. Move tests in-process (`move_*`, temp dirs, robocopy, globals) | 143 | 33.8 | 14.3% |
| D. Registry and apps (`apps_*`) | 33 | 3.4 | 1.4% |
| F. Other pure unit | 63 | 3.5 | 1.5% |
| C. Fuzz seeds and mutation | 9 | 0.2 | 0.1% |
| Total | 265 | 236.1 | 100% |

Group A subtests: scan 51.1 s, scan --json 48.4 s, clean 25.8 s, orphans 11.5 s, apps 10.6 s, undo 0.04 s. They run one after another. Each one scans the real machine. 194 of 265 tests take under 0.1 s (3.2 s in total).
Top tests: `TestCLI_RunsOnThisMachine` 147.4, `TestE2ECrashRecovery` 18.5, `TestE2EMoveRefusals` 6.3, `TestVersion` 5.8, `TestE2E_HooksOffInReleaseBinary` 4.5. No test uses `t.Parallel`.

**Amdahl estimate for parallel unit tests (CV-QA-6 scope)**

- Parallel part p = groups C + D + F = 7.1 s (3.0%). Best case, infinite cores: saving 3.0%. Wall time goes from 238 s to about 231 s.
- Generous case: also parallelise all in-process move tests (group E, needs globals removed). p = 40.9 s (17.3%). Best case saving 17.3%. With 12 cores about 15.9%. Wall time about 197-200 s.
- Assumptions: groups A and B stay serial. Scaling is perfect. No disk contention (robocopy and temp dirs would reduce the gain).
- The audit claim of 60-75% is not supported by the data. Even the generous case is under 20%.

**Decision: CV-QA-6 is NO-GO (mark Won't do, AC3).** Best-case saving is 3.0% to 17.3%, below the 20% threshold.

**Better target (new ticket, not done here):** group A is 62% of the time. Its subtests are independent. With `t.Parallel` the time falls from 147 s to about the longest subtest (51 s). Saving: about 96 s (about 40% of the suite). Caveat: all subtests scan the same real disk, so I/O contention may cut the gain. Also ask why one `scan` takes 50 s. A `-short` skip (CV-GO-4 added the mode) would also work. Group B, mostly `TestE2ECrashRecovery`, is next at 20%.

- How it was verified: raw JSON output aggregated with `jq` and `awk`. Test-to-file mapping used `rg` on `func Test*`. Group sums add up to 236.1 s, which matches the sum of all tests.
- Known limits: one run on one machine, no repeat for variance. Group boundaries follow file names.
