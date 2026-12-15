# CV-SCAN-3 — Show the owning app in scan output

| Field | Value |
|---|---|
| **Key** | CV-SCAN-3 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | scan |
| **Labels** | cli, reporting, apps, tests |
| **Status** | Done |
| **Source** | `reports/bcuninstaller.md` (link folders to apps) |
| **Depends on** | CV-SCAN-2, CV-APPS-T4 |
| **Files** | `clean.go`, `clean_owner_test.go` |

## Problem

**As a** user who sees a large folder in the scan list
**I want** to see which installed app owns the folder
**Need to** `scan-show-owner-app`

## Summary

`scan` asks `ownerOf` for the owning app of each rule item and each "detected" folder. The first path of the item with an owner decides. The text output gets `owner: <app>` at the end of each line. An unknown owner prints `-`. `scan --json` adds an `owner` field to each item that has an owner. A failure or panic in `ownerOf` never stops `scan`. `clean` output does not change.

## Acceptance criteria

- [x] **AC1** Given a detected folder that an installed app owns, when `scan` renders, then the line shows `owner: <app name>`.
- [x] **AC2** Given a rule item with two paths, and only the second has an owner, when `scan` runs, then the owner of the second path is shown.
- [x] **AC3** Given `--json`, when `scan` runs, then each owned item has `owner` and an unowned item has no `owner` field.
- [x] **AC4** (failure case) Given an unknown owner, when `scan` renders, then the line shows `owner: -`.
- [x] **AC5** (failure case) Given `ownerOf` panics, when `scan` runs, then `scan` still lists all items with `-` and returns no error.
- [x] **AC6** (failure case) Given a rule item with no paths, when `scan` runs, then the owner is `-` and `ownerOf` is not called.
- [x] **AC-T** Tests cover AC1–AC6 (`go test ./...` passes).

## Out of scope

- Owner in `clean` output.
- Changing how `ownerOf` matches names.

## Implementation notes (fill in after the work)

- What changed: `clean_owner.go` (lookup with recover), `Owner` field in `clItem`, owner text in `clRenderScan`, `clScanWith` fills owners.
- How it was verified: `TestScanOwner`, `go test ./...`.
- Known limits: rule paths outside AppData show `-` (ownerOf covers AppData only).
