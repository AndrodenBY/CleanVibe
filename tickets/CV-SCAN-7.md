# CV-SCAN-7 — Show the largest subfolders of a large scan item

| Field | Value |
|---|---|
| **Key** | CV-SCAN-7 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | scan |
| **Labels** | cli |
| **Status** | To Do |
| **Source** | Real run on 2026-12-22: User Temp showed as one 195.4 GB line. Two subfolders held almost all of it |
| **Depends on** | CV-SCAN-6, CV-CLEAN-20 |
| **Files** | clean.go, clean_safe.go, scan_breakdown_test.go |
| **Wave** | 6 |

## Problem

**As a** user who sees one very large line in `scan`
**I want** to see what makes it large
**Need to** `scan-breakdown`

## Summary

`scan` prints one line per rule. A large line does not say what holds the space. Add `scan --details`. For each item of 1 GB or more it prints the three largest direct children below the item. Use the sizes from the walk that already runs. Do not walk a folder twice.

## Acceptance criteria

- [ ] **AC1** Given an item of 1 GB or more, when `scan --details` runs, then the three largest direct children are listed under it with size and path, largest first.
- [ ] **AC2** Given an item with several paths, when it is broken down, then the children of all its paths compete for the three places.
- [ ] **AC3** Given `scan --details --json`, when it runs, then the item has a `largest` array. Without `--details` the JSON is the same as before.
- [ ] **AC4** Given the walk counter `scanCountFn`, when `scan --details` runs, then it opens no more folders than `scan`.
- [ ] **AC5** (failure case) Given a child that cannot be read or is a link, when the item is measured, then the child is not listed with a wrong size, no link is entered and nothing is changed.
- [ ] **AC-T** Tests use fake or sparse sizes and cover AC1 to AC5 (`go test ./...` passes).

## Out of scope

- A setting for the size limit or the number of children.
- A breakdown in `clean`.
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
