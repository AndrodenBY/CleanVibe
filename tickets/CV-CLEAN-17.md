# CV-CLEAN-17 — Build the deny table once instead of reading env vars per file

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-17 |
| **Type** | Story |
| **Priority** | High |
| **Component** | clean |
| **Labels** | performance, clean, safety |
| **Status** | To Do |
| **Source** | `docs/audit-7958790-triage.md` (Wave B item 2); `docs/guide/05-known-problems.md` G1; `docs/guide/04-improvements.md` X1 |
| **Depends on** | none |
| **Files** | `clean_safe.go`, `clean_safe_test.go`, `clean_t1_test.go`, `fuzz_clean_test.go` |
| **Wave** | |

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

- [ ] **AC1** Given `BenchmarkClean_DeniedCheck` (new, in `clean_safe_test.go`), then allocations per call drop to 2 or fewer for a path without `~`, and the ns/op drop is recorded in the implementation notes.
- [ ] **AC2** Given all existing deny tests (`clean_t1_test.go`, `clean_safe_test.go`) and the fuzz corpus in `fuzz_clean_test.go`, then every verdict is the same as before.
- [ ] **AC3** Given a test changes `LOCALAPPDATA` with the helper, then the next `clDenied` call uses the new value.
- [ ] **AC4** (failure case) Given an env var is empty or `.` (for example `USERPROFILE` unset), then the table skips it, as `valid()` does today, and no root such as `C:\` becomes allowed.
- [ ] **AC-T** Benchmark plus `go test ./...` and `go test -run Fuzz` pass.

## Out of scope

- Parallel walks (G2 / X3).
- Merging `pathRules` and `clDenied` into one package (`CV-GO-8`).
- Running-owner skip for detected folders (Wave A, done apart).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
