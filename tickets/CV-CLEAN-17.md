# CV-CLEAN-17 — Build the deny table once instead of reading env vars per file

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-17 |
| **Type** | Story |
| **Priority** | High |
| **Component** | clean |
| **Labels** | performance, clean, safety |
| **Status** | Done |
| **Source** | `docs/audit-7958790-triage.md` (Wave B item 2); `docs/guide/05-known-problems.md` G1; `docs/guide/04-improvements.md` X1 |
| **Depends on** | none |
| **Files** | `clean_safe.go`, `clean_safe_test.go`, `clean_t1_test.go`, `fuzz_clean_test.go` |
| **Wave** | B |

## Problem

**As a** user running `cleanvibe scan` or `clean --all`
**I want** the deny-list check to cost almost nothing per file
**Need to** `deny-table-once`

## Summary

`clDenied` (`clean_safe.go:212`) runs for every visited file through `clOpts.skip` (`clean_safe.go:109`). Each call reads about 15 environment variables, normalizes each with `clNorm`, and builds two slices (G1: about 27 µs and 89 allocations per call).

Build the protected roots once: exact roots, whole-tree roots (Program Files x3), `WINDIR` and the `clWinAllow` list, all in `clNorm` form. `clDenied` then only normalizes `p` and compares prefixes. Verdicts must not change.

Tests change env vars with `t.Setenv` (about 28 calls in clean/orphans tests). Add one way to rebuild the table, for example a `clResetDeny()` called by a test helper that wraps `t.Setenv`, and use it everywhere a test changes a variable that the table reads. Keep production code free of test-only branches.

Directory-level pruning is not part of this ticket: profile first.

## Acceptance criteria

- [x] **AC1** Given `BenchmarkClean_DeniedCheck` (new, in `clean_safe_test.go`), then allocations per call drop to 2 or fewer for a path without `~`, and the ns/op drop is recorded in the implementation notes.
- [x] **AC2** Given all existing deny tests (`clean_t1_test.go`, `clean_safe_test.go`) and the fuzz corpus in `fuzz_clean_test.go`, then every verdict is the same as before.
- [x] **AC3** Given a test changes `LOCALAPPDATA` with the helper, then the next `clDenied` call uses the new value.
- [x] **AC4** (failure case) Given an env var is empty or `.` (for example `USERPROFILE` unset), then the table skips it, as `valid()` does today, and no root such as `C:\` becomes allowed.
- [x] **AC-T** Benchmark plus `go test ./...` and `go test -run Fuzz` pass.

## Out of scope

- Parallel walks (G2 / X3).
- Merging `pathRules` and `clDenied` into one package (`CV-GO-8`).
- Running-owner skip for detected folders (Wave A, done apart).

## Implementation notes

- What changed: `clDenied` (`clean_safe.go`) reads a protected-root table that is built once (`clDenyTable`, held in an `atomic.Pointer`). The table holds the exact roots, the Program Files trees, `WINDIR` and the `clWinAllow` paths, all in `clNorm` form. `clBuildDeny` uses the same `valid()` filter as before. A call only normalizes `p` and compares prefixes with `clNormUnder`, which makes no copy. `clResetDeny()` clears the table (tests only). The test helper `clSetenv(t, k, v)` registers `t.Cleanup(clResetDeny)` before `t.Setenv`. All 66 test calls in 15 files that change a var the table reads now use it. Merged in `8c61799`.
- How it was verified:
  - `BenchmarkClean_DeniedCheck` (i5-1235U): before 8.6–10.3 µs, 4976 B, 89 allocs/op. After about 300 ns, 48 B, 1 alloc/op (AC1). Later removed as a duplicate of `BenchmarkDenied` (`scan_bench_test.go`). `TestScan_HotPathAllocs` (`alloc_gate_test.go`) now fails when `clDenied` uses more than 2 allocs.
  - All existing deny tests and the fuzz corpus pass with no change to their checks (AC2).
  - `TestClean_DenyTableFollowsSetenv` (AC3) and `TestClean_DenyTableSkipsEmptyEnv` (AC4: `''`, `.`, `C:\`, `C:` for all 10 vars).
  - `go vet`, `go test -short ./...`, `go test ./...` and `go test -run Fuzz ./...` pass. After the merge into main, the full `go test -count=1 ./...` passed.
- Known limits:
  - Production code reads the env vars once per process. No production code changes them at run time.
  - An env value with `~` is expanded from its 8.3 name once, when the table is built.
  - A new test that changes a var the table reads must use `clSetenv`. Plain `t.Setenv` can leave the table stale for later tests.
