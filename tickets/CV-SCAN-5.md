# CV-SCAN-5 — Find where a real scan spends 40 seconds and cut it

| Field | Value |
|---|---|
| **Key** | CV-SCAN-5 |
| **Type** | Task |
| **Priority** | High |
| **Component** | scan |
| **Labels** | performance, windows, tests |
| **Status** | To Do |
| **Source** | Timings of 18 Dec 2026 on `main` (becf285), idle machine: `scan` 41.8 s and 42.4 s, `scan --json` 47.8 s, `clean` dry run 46.4 s, `apps --on-c` 24.2 s. `docs/scan-benchmark-evidence.md` (CV-SCAN-4). One later idle run: 19.9 s wall, 1.12 cores busy on average |
| **Depends on** | CV-SCAN-4 |
| **Files** | util.go, clean.go, clean_safe.go, apps_install.go, apps_stowaways.go, scan_phase_test.go, docs/scan-benchmark-evidence.md |
| **Wave** | |

## Problem

**As a** user who runs `scan` or a `clean` dry run
**I want** the command to finish in seconds, not in 40 seconds
**Need to** `find-and-cut-real-scan-time`

## Summary

CV-SCAN-4 made the synthetic benchmark about 15 times faster, but the real `scan` still takes about 42 s on this machine. The evidence file gives about 8.7 µs per file on a real profile shape of 811,125 files. That is about 7 s, so the AppData walk alone does not explain 42 s. The rest is not measured. Most CPU time is kernel time (73% in `ntoskrnl.exe`), which the Go profiler cannot see.

This ticket has two steps. First, measure the real `scan` per phase (each rule, each detected root, owner lookup, output) and write down the three largest costs. Second, fix those costs. Ideas to test, not to assume: one very large folder that a pool of top-level folders cannot split (a known limit of CV-SCAN-4); the same folder walked by a rule and again by the detect step; `FindFirstFileEx` with `FindExInfoBasic` and `FIND_FIRST_EX_LARGE_FETCH` instead of `filepath.WalkDir`. Scope is one command run. `scan`, `scan --json` and `clean` (dry run) all do this work, so all three must benefit.

## Acceptance criteria

- [ ] **AC1** Given the real machine, when the phase check runs (`go test -run TestScan_Phases -v` or a script), then it prints the time of each phase and the share of the total, and the sum is within 10% of the wall time of `scan`.
- [ ] **AC2** Given the phase table, when the ticket is done, then the implementation notes name the three largest costs with seconds and percent.
- [ ] **AC3** Given an idle machine and three runs each, when `scan`, `scan --json` and `clean` (dry run) run after the fix, then the median of each is at least 2 times faster than the median before (about 42 s, 48 s, 46 s on the reference machine). If 2 times is not reachable, the notes show the measurement that proves why, and the best result is recorded.
- [ ] **AC4** Given the existing scan, apps, orphans and clean fixtures, when they run before and after this ticket, then items, sizes, order and JSON output are the same.
- [ ] **AC5** (failure case) Given a folder that cannot be read or a junction inside a folder, when it is measured, then it counts as before (unreadable gives 0, junctions are never entered). The run does not stop and nothing is changed on disk.
- [ ] **AC6** Given the timing runs, when they are recorded, then each run states the idle check (no other `go test`, benchmark or `robocopy` process) and the machine load.
- [ ] **AC7** Given an idle machine, when `scan` runs, then the average cores busy (process CPU time divided by wall time) is at least 4 on a 12-core machine. Before this ticket it was 1.12 (one run: 22.3 s CPU in 19.9 s wall, 85% kernel time). If 4 is not reachable, the notes show what limits it (for example one folder walked by one worker, or the file system) and record the best value.
- [ ] **AC-T** A test or runnable check covers AC1, AC4, AC5 and the AC7 measurement (`go test ./...` passes, `gofmt -l` is empty, `go vet ./...` passes).

## Out of scope

- A size cache stored on disk between runs.
- Any change to `move`, `undo` or the deny list.
- Parallel deletion in `clean --yes`.
- Speeding up `apps --on-c` on its own. It is only in scope if the same fix applies.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
