# CV-SCAN-2 — Show rule-based scan output with flags and --json

| Field | Value |
|---|---|
| **Key** | CV-SCAN-2 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | scan |
| **Labels** | cli, reporting, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` section 4.5 |
| **Depends on** | CV-CLEAN-2, CV-CLEAN-3, CV-CLEAN-5 |
| **Files** | `clean.go`, `main.go` (flags and usage only), `clean_test.go` |

## Problem

**As a** user who wants to see what `clean` would touch
**I want** `scan` to list each rule and detected folder with size, files and flags
**Need to** `scan-rule-output-flags-json`

## Summary

`scan [--json]` lists one line per rule with data, and one line per detected folder: size, files, kind (`safe`, `unsafe`, `detected`), notes (`admin`, `running: chrome.exe`, `link`), and name. Sorted by size, largest first. Items with size 0 and no note are hidden. `--json` prints the same items as JSON. `scan` never deletes.

## Acceptance criteria

- [x] **AC1** Given items with sizes and flags, when `scan` output is rendered, then lines are sorted by size descending and show kind and notes.
- [x] **AC2** Given `--json`, when `scan` runs, then stdout is valid JSON with `items`.
- [x] **AC3** (failure case) Given a rule path that does not exist or cannot be read, when `scan` runs, then no error is printed for it and the rest is listed.
- [x] **AC4** Given an unknown flag, when `scan` runs, then it prints the usage and exits 2.
- [x] **AC-T** Tests cover AC1–AC4 (`go test ./...` passes).

## Out of scope

- Per-file listing.

## Implementation notes (fill in after the work)

- What changed: renderScan: one line per item sorted by size with kind, notes and skip reason; scan --json; unknown flag exits 2.
- How it was verified: TestScanRenderSorted; real scan run on this machine.
- Known limits: Scan with detected folders walks all of AppData: slow (about 1 minute here).
