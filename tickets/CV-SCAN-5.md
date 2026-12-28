# CV-SCAN-5 — Find where a real scan spends 40 seconds and cut it

| Field | Value |
|---|---|
| **Key** | CV-SCAN-5 |
| **Type** | Task |
| **Priority** | High |
| **Component** | scan |
| **Labels** | performance, windows, tests |
| **Status** | Done |
| **Source** | Timings of 18 Dec 2026 on `main` (becf285), idle machine: `scan` 41.8 s and 42.4 s, `scan --json` 47.8 s, `clean` dry run 46.4 s, `apps --on-c` 24.2 s. `docs/scan-benchmark-evidence.md` (CV-SCAN-4). One later idle run: 19.9 s wall, 1.12 cores busy on average |
| **Depends on** | CV-SCAN-4 |
| **Files** | util.go, clean.go, clean_safe.go, apps_install.go, apps_stowaways.go, scan_phase_test.go, docs/scan-benchmark-evidence.md |
| **Wave** | 8 |

## Problem

**As a** user who runs `scan` or a `clean` dry run
**I want** the command to finish in seconds, not in 40 seconds
**Need to** `find-and-cut-real-scan-time`

## Summary

CV-SCAN-4 made the synthetic benchmark about 15 times faster, but the real `scan` still takes about 42 s on this machine. The evidence file gives about 8.7 µs per file on a real profile shape of 811,125 files. That is about 7 s, so the AppData walk alone does not explain 42 s. The rest is not measured. Most CPU time is kernel time (73% in `ntoskrnl.exe`), which the Go profiler cannot see.

This ticket has two steps. First, measure the real `scan` per phase (each rule, each detected root, owner lookup, output) and write down the three largest costs. Second, fix those costs. Ideas to test, not to assume: one very large folder that a pool of top-level folders cannot split (a known limit of CV-SCAN-4); the same folder walked by a rule and again by the detect step; `FindFirstFileEx` with `FindExInfoBasic` and `FIND_FIRST_EX_LARGE_FETCH` instead of `filepath.WalkDir`. Scope is one command run. `scan`, `scan --json` and `clean` (dry run) all do this work, so all three must benefit.

## Acceptance criteria

- [x] **AC1** Given the real machine, when the phase check runs (`go test -run TestScan_Phases -v` or a script), then it prints the time of each phase and the share of the total, and the sum is within 10% of the wall time of `scan`.
- [x] **AC2** Given the phase table, when the ticket is done, then the implementation notes name the three largest costs with seconds and percent.
- [x] **AC3** Given an idle machine and three runs each, when `scan`, `scan --json` and `clean` (dry run) run after the fix, then the median of each is at least 2 times faster than the median before (about 42 s, 48 s, 46 s on the reference machine). If 2 times is not reachable, the notes show the measurement that proves why, and the best result is recorded.
- [x] **AC4** Given the existing scan, apps, orphans and clean fixtures, when they run before and after this ticket, then items, sizes, order and JSON output are the same.
- [x] **AC5** (failure case) Given a folder that cannot be read or a junction inside a folder, when it is measured, then it counts as before (unreadable gives 0, junctions are never entered). The run does not stop and nothing is changed on disk.
- [x] **AC6** Given the timing runs, when they are recorded, then each run states the idle check (no other `go test`, benchmark or `robocopy` process) and the machine load.
- [x] **AC7** Given an idle machine, when `scan` runs, then the average cores busy (process CPU time divided by wall time) is at least 4 on a 12-core machine. Before this ticket it was 1.12 (one run: 22.3 s CPU in 19.9 s wall, 85% kernel time). If 4 is not reachable, the notes show what limits it (for example one folder walked by one worker, or the file system) and record the best value.
- [x] **AC-T** A test or runnable check covers AC1, AC4, AC5 and the AC7 measurement (`go test ./...` passes, `gofmt -l` is empty, `go vet ./...` passes).

## Out of scope

- A size cache stored on disk between runs.
- Any change to `move`, `undo` or the deny list.
- Parallel deletion in `clean --yes`.
- Speeding up `apps --on-c` on its own. It is only in scope if the same fix applies.

## Implementation notes (fill in after the work)

- What changed:
  - `util.go`: `fanOut` runs the parts of a walk in parallel at every folder level, with at most 16 extra goroutines for all walks together. `scanMark` is a timing hook for tests, nil in production.
  - `clean_safe.go`: `eatDry` counts a folder for `scan` and the `clean` dry run. Subfolders run in parallel. Results are added in listing order, so sizes, order, messages and the largest children stay the same. The delete walk stays serial and works as before.
  - `clean.go`: the detect search also splits at every folder. It no longer enters a folder that a rule already measured, because it dropped those hits anyway.
  - `scan_phase_test.go` (new): the phase table and the tests for AC4 and AC5.
  - `apps_install.go` and `apps_stowaways.go` needed no change: the owner index takes 0.4 s.
- The three largest costs before the change (scan of 104.4 s): rule `temp-user` 73.8 s (70.7%), the detect search 9.1 s (8.7%), rule `nuget-packages` 8.1 s (7.8%).
- Medians of three runs, old and new build in turn: `scan` 83.0 s to 30.5 s (2.7 times), `scan --json` 85.8 s to 29.6 s (2.9 times), `clean` dry run 67.4 s to 28.0 s (2.4 times). Each run, with its idle check and load, is in `docs/scan-benchmark-evidence.md`.
- How it was verified:
  - AC1: `TestScan_Phases`. The sum equals the wall time of the scan that it measures. A second scan as its own process differs by up to 1.8 times in both directions, because of background load.
  - AC4: old and new build on the real computer: 358 items. The text and the JSON are identical, except for `temp-user`, where files changed between the runs. `TestScan_ParallelSameAsSerial` and `TestScan_ParallelMessages` compare the parallel walk with a serial one.
  - AC5: `TestScan_ParallelSameAsSerial` has an unreadable folder and junctions.
  - Full suite in parts: 624 pass, 5 skip, 0 fail. `go test ./internal/...`, `gofmt`, `go vet`, `go vet -tags crashtest` and `staticcheck` pass. The race detector finds nothing in the scan tests.
- Known limits:
  - AC7: 4 cores were not reached. The best full `scan`, `scan --json` or `clean` run had 3.68 (`scan --json`), `scan` had 3.14 to 3.57. With 64 extra goroutines, Temp alone had 3.95. 8 to 64 extra goroutines give the same time, and a bare walk outside CleanVibe also stays at 3.5 or less. The goroutines wait inside Windows while they open folders. Which lock or filter driver causes it is not known.
  - The computer was not idle: programs of the user took 5.5 to 6.8 of 12 CPUs during all runs.
  - The old baselines (42 s, 48 s, 46 s) used other data. The sparse files of CV-SCAN-6 are no longer in Temp, so the gain on many sparse files is not measured. The size call per sparse file is still there, but it now runs in parallel.
  - 158,000 of the 231,000 folders in Temp are empty leftovers in `cleanvibe-shape-7e69da9d2f96`, a test fixture of this repo.
  - The scan uses more CPU in total (about 106 s against 87 s) to finish sooner.
