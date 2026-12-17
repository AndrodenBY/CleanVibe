# CV-SCAN-4 — Speed up folder sizing and cache detection

| Field | Value |
|---|---|
| **Key** | CV-SCAN-4 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | scan |
| **Labels** | performance, windows, tests |
| **Status** | To Do |
| **Source** | Spike `scan_bench_test.go` (CV-SCAN spike, numbers in the session report) |
| **Depends on** | none |
| **Files** | util.go, clean.go, clean_safe.go, apps_inspect.go, apps_recent.go, orphans_home.go, apps_stowaways.go, scan_bench_test.go |
| **Wave** | |

## Problem

**As a** user with a large disk (about 400 GB used, many small files)
**I want** `scan`, `apps` and `orphans` to finish in a few seconds
**Need to** `faster-scan-sizing-and-detect`

## Summary

The spike shows two real costs. First, `clDetectItems` calls `clDenied` for every file in a dry measure. `clDenied` takes about 27 µs and 89 allocations per call (it reads about 15 environment variables each time). This is about 8 times the cost of the directory walk itself (3.6 s against 0.43 s for 210,000 files). Compute the protected-path list once per run. Second, the same folder is sized several times in one command. Add a per-run size cache so each folder is walked once, and measure independent top-level folders with a bounded worker pool (8 workers). Changes are in `dirSize` callers in `apps_inspect.go`, `apps_recent.go`, `apps_stowaways.go`, `orphans_home.go`, in `clDetectItems` and in `clDenied`. Out of scope: a size cache that survives between runs, and changes to `move` and `clean --yes` deletion.

## Acceptance criteria

- [ ] **AC1** Given a tree of 210,000 files under fake LOCALAPPDATA and APPDATA, when `clDetectItems` runs, then it returns the same names, sizes and file counts as before this ticket, and it runs at least 3 times faster (measured with `SCAN_BENCH=1 go test -run TestScan_Bench -v`).
- [ ] **AC2** Given a path, when `clDenied` runs, then it returns the same answer as before for every path in the existing safety tests, and `BenchmarkDenied` shows fewer than 10 allocations per call.
- [ ] **AC3** Given one command asks for the size of the same folder more than once (any case of the path), when the command runs, then the folder is walked once (a counting walker in a test proves it) and every caller gets the same number.
- [ ] **AC4** Given many top-level folders, when the pool measures them, then at most 8 walks run at the same time and the sizes equal the serial sizes.
- [ ] **AC5** Given the scan, `apps`, `orphans` and `clean` dry-run on the same fixtures, when they run before and after this ticket, then the results (items, sizes, order, JSON output) are the same.
- [ ] **AC6** (failure case) Given a folder that cannot be read or a junction inside a folder, when it is measured in the pool, then it counts as before (unreadable gives 0, junctions are never entered). The run does not stop and nothing is changed on disk.
- [ ] **AC-T** A test or runnable check covers AC1–AC6 (`go test ./...` passes, `gofmt -l` is empty, `go vet ./...` passes).

## Out of scope

- A size cache stored on disk between runs.
- Parallel deletion in `clean --yes`, or any change to `move`.
- A parallel walk inside one folder (the spike shows no stable gain for it).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits: One huge folder gives no gain from a pool of top-level folders. A cold disk cache is not measured.
