# CV-SCAN-7 — Show the largest subfolders of a large scan item

| Field | Value |
|---|---|
| **Key** | CV-SCAN-7 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | scan |
| **Labels** | cli |
| **Status** | Done |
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

- [x] **AC1** Given an item of 1 GB or more, when `scan --details` runs, then the three largest direct children are listed under it with size and path, largest first.
- [x] **AC2** Given an item with several paths, when it is broken down, then the children of all its paths compete for the three places.
- [x] **AC3** Given `scan --details --json`, when it runs, then the item has a `largest` array. Without `--details` the JSON is the same as before.
- [x] **AC4** Given the walk counter `scanCountFn`, when `scan --details` runs, then it opens no more folders than `scan`.
- [x] **AC5** (failure case) Given a child that cannot be read or is a link, when the item is measured, then the child is not listed with a wrong size, no link is entered and nothing is changed.
- [x] **AC-T** Tests use fake or sparse sizes and cover AC1 to AC5 (`go test ./...` passes).

## Out of scope

- A setting for the size limit or the number of children.
- A breakdown in `clean`.
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
  - `clean_safe.go`: the dry walk (`eat`) keeps the three largest direct children of each root it walks. It uses the bytes that the item counts, so on-disk sizes, the age limit and the keep list apply. There is no second walk and no changed signature.
  - `clean.go`: `scan --details` shows them for an item of 1 GB (1024 MB) or more. `clean --details` is refused with exit code 2, as before.
  - JSON: `"largest": [{"path": "...", "bytes": 123}]` in the item, largest first, one to three entries. The field is absent without `--details` and for an item under 1 GB.
  - A path of a `glob` rule can be a file (memory dumps, thumbnails). A file has no children, so it competes itself.
- How it was verified:
  - `scan_breakdown_test.go`, with sparse files and fake sizes. AC1, AC2: `TestScan_DetailsText`. AC3: `TestScan_DetailsJSON`. AC4: `TestScan_DetailsOpensNoMoreFolders`. AC5: the same tree holds a junction and a folder with a deny-read entry.
  - Full suite, in parts: 607 top-level tests, 602 pass, 5 skip, 0 fail. `go test ./internal/...`, `gofmt`, `go vet` and `go vet -tags crashtest` pass. The allocation gate has the same counts (2 and 4).
  - Real data: read-only `scan --details` on this PC.
- Known limits:
  - A child that can be read only in part shows the bytes that were read, like the item line itself. The item line shows the "locked" or "errors" count.
  - A child of 0 bytes is not listed, so an item can have fewer than three children.
  - A rule whose paths are many small folders (Go build cache) lists single files, because the children of its paths are files.
