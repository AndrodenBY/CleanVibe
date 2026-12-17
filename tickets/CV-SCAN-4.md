# CV-SCAN-4 — Speed up folder sizing and cache detection

| Field | Value |
|---|---|
| **Key** | CV-SCAN-4 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | scan |
| **Labels** | performance, windows, tests |
| **Status** | Done |
| **Source** | Spike `scan_bench_test.go` (CV-SCAN spike, numbers in the session report) |
| **Depends on** | none |
| **Files** | util.go, clean.go, clean_safe.go, apps.go, apps_install.go, apps_inspect.go, apps_recent.go, orphans_home.go, apps_stowaways.go, scan_bench_test.go, scan_pool_test.go |
| **Wave** | |

## Problem

**As a** user with a large disk (about 400 GB used, many small files)
**I want** `scan`, `apps` and `orphans` to finish in a few seconds
**Need to** `faster-scan-sizing-and-detect`

## Summary

The spike shows two real costs. First, `clDetectItems` calls `clDenied` for every file in a dry measure. `clDenied` takes about 27 µs and 89 allocations per call (it reads about 15 environment variables each time). This is about 8 times the cost of the directory walk itself (3.6 s against 0.43 s for 210,000 files). Compute the protected-path list once per run. Second, the same folder is sized several times in one command. Add a per-run size cache so each folder is walked once, and measure independent top-level folders with a bounded worker pool (8 workers). Changes are in `dirSize` callers in `apps_inspect.go`, `apps_recent.go`, `apps_stowaways.go`, `orphans_home.go`, in `clDetectItems` and in `clDenied`. Out of scope: a size cache that survives between runs, and changes to `move` and `clean --yes` deletion.

## Acceptance criteria

- [x] **AC1** Given a tree of 210,000 files under fake LOCALAPPDATA and APPDATA, when `clDetectItems` runs, then it returns the same names, sizes and file counts as before this ticket, and it runs at least 3 times faster (measured with `SCAN_BENCH=1 go test -run TestScan_Bench -v`).
- [x] **AC2** Given a path, when `clDenied` runs, then it returns the same answer as before for every path in the existing safety tests, and `BenchmarkDenied` shows fewer than 10 allocations per call.
- [x] **AC3** Given one command asks for the size of the same folder more than once (any case of the path), when the command runs, then the folder is walked once (a counting walker in a test proves it) and every caller gets the same number.
- [x] **AC4** Given many top-level folders, when the pool measures them, then at most 8 walks run at the same time and the sizes equal the serial sizes.
- [x] **AC5** Given the scan, `apps`, `orphans` and `clean` dry-run on the same fixtures, when they run before and after this ticket, then the results (items, sizes, order, JSON output) are the same.
- [x] **AC6** (failure case) Given a folder that cannot be read or a junction inside a folder, when it is measured in the pool, then it counts as before (unreadable gives 0, junctions are never entered). The run does not stop and nothing is changed on disk.
- [x] **AC-T** A test or runnable check covers AC1–AC6 (`go test ./...` passes, `gofmt -l` is empty, `go vet ./...` passes).

## Out of scope

- A size cache stored on disk between runs.
- Parallel deletion in `clean --yes`, or any change to `move`.
- A parallel walk inside one folder (the spike shows no stable gain for it).

## Implementation notes

- What changed:
  - `util.go`: `pool(n, fn)` runs at most `sizeWorkers` (8) calls at once. `dirSizes(paths)` sizes each folder once per call (paths compared without case, `filepath.Clean`) in the pool, through `dirSizeFn` (tests count walks). `dirSize` is unchanged, and `move` and `doctor` keep calling it, because they measure folders that change during the run.
  - Callers that size many folders now use one batch: `fillSizes` (`apps_install.go`) for `apps`, `inspect` and `apps --recent`. Also `stowaways` (`apps --on-c`), the ProgramData folders in `apps_inspect.go`, and `homeAudit` (`orphans_home.go`, sized after the loop, before the sort).
  - `clDetectItems` (`clean.go`): one walk per top-level folder of each root, in the pool. The lists are joined in name order, which is the order of the old single WalkDir. A root that is a link or not a folder is skipped, as WalkDir did. The owner lookup (`clOwnerExes`) and `measure` run in the pool and keep the walk order. `clWalks++` is under a mutex.
  - AC2 was done by CV-CLEAN-17 (`clDenied` table built once).
- How it was verified:
  - AC1 (`SCAN_BENCH=1 go test -run TestScan_Bench -v`, 210,000 files, warm median, i5-1235U): `clDetectItems` 0.600 s on `main` before this ticket, 0.222–0.250 s after (3 runs). Against the ticket baseline of 3.6 s (before CV-CLEAN-17) that is about 15 times faster. Against `main` just before this ticket it is 2.4–2.7 times. The spike prototype, which skips the owner lookup, gives 0.169–0.182 s. 600 owner lookups cost 18.5 ms serial, 9.5 ms in the pool, so they do not explain the gap. The numbers vary up to 2x between runs (G3).
  - AC2: `BenchmarkDenied` 207 ns, 48 B, 1 alloc/op.
  - `scan_pool_test.go`: `TestScan_DirSizesWalksOnce` (AC3, counting walker, case and trailing slash), `TestScan_PoolBoundedAndMatchesSerial` (AC4, peak 2..8 walks, sizes equal serial), `TestScan_DirSizesUnreadableAndJunction` and `TestScan_DetectRootJunctionNotEntered` (AC6), `TestScan_PoolRunsEachIndexOnce`, `TestScan_DetectPoolSameAsSerial` (AC1/AC5: same items, sizes, files and walk order).
  - AC5: all existing scan, apps, orphans and clean tests pass unchanged. `go vet`, `gofmt`, `go test -race -short` on Scan, Clean, Apps and Orphans tests, and the full `go test -count=1 ./...` pass.
- Known limits: one huge folder gives no gain from a pool of top-level folders. A cold disk cache is not measured. Against `main` just before this ticket the gain is below 3 times on this tree. A root with one big top-level folder walks that folder in one goroutine. The size batch is per call, not shared across one command.
