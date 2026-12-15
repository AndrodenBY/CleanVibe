# CV-CI-5 — Ignore the dist folder

| Field | Value |
|---|---|
| **Key** | CV-CI-5 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | shared |
| **Labels** | ci |
| **Status** | Done |
| **Source** | CV-CI-3 notes |
| **Depends on** | CV-CI-3 |
| **Files** | `.gitignore` |

## Problem

**As a** maintainer
**I want** release zips to never enter git
**Need to** `gitignore-dist`

## Summary

`scripts/release.ps1` writes zips and `SHA256SUMS.txt` to `dist\`. Add `dist/` to `.gitignore`. The file also has a pending edit from the CLEAN session (`/coverage.*` instead of `coverage.*`). It is committed together with this change.

## Acceptance criteria

- [x] **AC1** Given `release.ps1` writes to `dist\`, when `git check-ignore dist/x.zip` runs, then it reports the path as ignored.
- [x] **AC2** (negative) Given a file `docs/dist.md` or `cmd/coverage.go`, then it is not ignored (the root pattern `/coverage.*` matches only the root).
- [x] **AC3** Given `scripts/release.ps1`, then its output folder is `dist` in the repository root.

## Out of scope

- Other `.gitignore` changes.

## Implementation notes (fill in after the work)

- What changed: `dist/` added. The `/coverage.*` edit from the CLEAN session is included.
- How it was verified: `git check-ignore`.
- Known limits: none.
