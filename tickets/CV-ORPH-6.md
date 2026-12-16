# CV-ORPH-6 — Home-folder audit (report only)

| Field | Value |
|---|---|
| **Key** | CV-ORPH-6 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | orphans |
| **Labels** | safety, ux |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-APPS-9, CV-ORPH-5 |
| **Files** | new `orphans_home.go`, `orphans.go` (flag), tests, `docs/` |

## Problem

**As a** user with many dot-folders and vendor folders in C:\Users\<me>
**I want** each non-standard folder mapped to its app, or marked as a leftover
**Need to** `home-folder-audit`

## Summary

List folders directly under `%USERPROFILE%` that are not standard (Documents, Desktop, Downloads and so on). Map each to an app with `ownerOf` (extended to the home root). Show size and class. A protected list (`.ssh`, `.aws`, `.azure`, `.kube`, `.gnupg`, `.config`, `.git*`, `source`, `repos`) is shown as protected. Report only: no delete or move action in this ticket.

## Acceptance criteria

- [x] **AC1** Given `.gradle` and an installed Gradle-using app, then it shows as owned.
- [x] **AC2** Given `.oldtool` with no match, then it shows as unmatched, with size, and no action.
- [x] **AC3** (negative) Given `.ssh`, then it is protected and never marked as orphan.
- [x] **AC-T** Tests for AC1-AC3.

## Out of scope

- Deleting or moving home folders.

## Implementation notes (fill in after the work)

- What changed: new `orphans_home.go` (`homeAudit`, protected list, standard-folder skip, hint map for tool folders); `orphans --home` flag in `orphans.go`; README and usage text. Owner lookup reuses `ownerIndex.ownerOf` with the home folder as root; the AppData `ownerOf` used by clean is unchanged.
- How it was verified: `TestOrphans_Home*` in `orphans_home_test.go` (AC1-AC3 with negatives: protected beats owner, standard folders skipped, `--home` rejects other flags, files untouched).
- Known limits: first-level folders only; the hint map (`.gradle`, `.m2`, `.nuget`, `.vscode`, `.cargo`, `.docker`, `.npm`) is small and static; the size walk has no cap.
