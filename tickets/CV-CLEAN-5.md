# CV-CLEAN-5 — Show per-item results, clear dry run, --json and admin skips

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-5 |
| **Type** | Story |
| **Priority** | High |
| **Component** | clean |
| **Labels** | cli, reporting, windows, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` sections 4.5 and 4.6 |
| **Depends on** | CV-CLEAN-2, CV-CLEAN-3, CV-CLEAN-4 |
| **Files** | `clean.go`, `clean_safe.go`, `main.go` (flags and usage only), `clean_test.go` |

## Problem

**As a** user who runs `clean` in a terminal or in a script
**I want** one clear line per item, a clear dry-run label and machine-readable output
**Need to** `per-item-results-dry-run-json-admin`

## Summary

`clean [--yes] [--all] [--json] [--verbose]`. Without `--yes` every line starts with `would free` and the last line says "dry run, nothing deleted. Use --yes to clean". Each item line has: status, size, file count, name. `--verbose` also lists the paths. The summary shows freed, files, locked, errors, skipped. `--json` prints one object with `dry_run`, `items[]` and `totals`, and no other text on stdout. A rule with `admin: true` is skipped with "needs admin, run in an elevated terminal" when the token is not elevated (`windows.GetCurrentProcessToken().IsElevated()`). Unknown flags give an error and exit 2.

## Acceptance criteria

- [x] **AC1** Given no `--yes`, when `clean` runs, then no file is deleted and output says dry run and "would free".
- [x] **AC2** Given `--yes`, when `clean` runs, then each item prints status, size, files and name, then a summary with freed, locked, errors, skipped.
- [x] **AC3** Given `--json`, when `clean` runs, then stdout is valid JSON with `dry_run`, `items` and `totals`.
- [x] **AC4** (failure case) Given a rule with `admin: true` and a non-elevated token, when `clean --yes` runs, then the rule is skipped with the reason "needs admin" and the exit code is still 0.
- [x] **AC5** (failure case) Given an unknown flag, when `clean` runs, then it prints the usage, deletes nothing and exits 2.
- [x] **AC-T** Tests build items and check the rendered text and JSON, and the admin skip with an injected "not elevated" value (`go test ./...` passes).

## Out of scope

- `--elevate` relaunch. Colours.

## Implementation notes (fill in after the work)

- What changed: cleanCmd/scanCmd with flags --yes --all --json --verbose --recycle; per-item line, summary, dry-run label; admin rules skipped when token not elevated; unknown flag prints error and usage (exit 2). main.go: only the scan/clean case lines and usage text.
- How it was verified: TestDryRunThenRealRun, TestFlags, TestPlanRunningAndAdmin. Real dry-run on this machine only.
- Known limits: Output JSON for clean contains skipped items with reason. No --elevate.
