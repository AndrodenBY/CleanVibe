# CV-CLEAN-B3 — JSON output has null instead of [] for empty lists

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-B3 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | bug, safety, tests |
| **Status** | Done |
| **Source** | Found by the unit tests of CV-CLEAN-T1 / CV-CLEAN-T5 |
| **Depends on** | CV-CLEAN-5 |
| **Files** | `clean.go`, `clean_rules.go`, `clean_t3_test.go` |

## Problem

**As a** script that reads `--json` output
**I want** empty lists to be `[]`
**Need to** `json-empty-lists-not-null`

## Summary

With no items or no existing paths, `items` and `paths` were `null`. A consumer that loops over them fails. `clExecute` now starts with an empty slice, `clScanWith` replaces a nil list, and `units()` returns an empty slice.

## Acceptance criteria

- [x] **AC1** CV-CLEAN-B30
- [x] **AC2** CV-CLEAN-B31
- [x] **AC3** (failure case) CV-CLEAN-B32
- [x] **AC-T** CV-CLEAN-B33

## Out of scope

- CV-CLEAN-B34

## Implementation notes (fill in after the work)

- What changed: `clExecute`, `clScanWith`, `clRule.units`.
- How it was verified: `TestCleanT5_JSON` (items [] and paths not null), `TestScanT2_Output` (items []).
- Known limits: none
