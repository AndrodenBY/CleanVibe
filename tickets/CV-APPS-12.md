# CV-APPS-12 — inspect: one view of an app across all folders

| Field | Value |
|---|---|
| **Key** | CV-APPS-12 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | ux, windows |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-APPS-9, CV-ORPH-5 |
| **Files** | new `apps_inspect.go`, `main.go` (one case line), tests, `README.md` |

## Problem

**As a** user who asks where an app keeps its data
**I want** `cleanvibe inspect <app>` to show every folder of the app by role and size
**Need to** `inspect-app-bundle`

## Summary

Reuse `ownerOf` (`apps_owner.go:122`) and the related-path records (`apps_related.go`). Group folders by role: Program, Shared data (`ProgramData`), Settings and saves (Roaming, Documents, `My Games`, dot-folders), Disposable cache (cache and logs folders, Chromium cache set), Low-integrity data. Use the data class from CV-ORPH-5. Show size per role and mark each Protected or Cleanable. Read only. Several matches: ask the user to be exact, never guess.

## Acceptance criteria

- [ ] **AC1** Given an app with a program folder, a Roaming folder and a cache folder, then `inspect` shows three roles with sizes.
- [ ] **AC2** Given a name that matches two apps, then it lists both and stops.
- [ ] **AC3** (failure case) Given an unknown name, then it says so and exits non-zero.
- [ ] **AC-T** Tests with fake roots.

## Out of scope

- Deleting from `inspect`.

## Implementation notes (fill in after the work)

- What changed: new `apps_inspect.go` (`inspectCmd`, `matchApps`, `inspectFolders`); one `case "inspect"` line and a usage line in `main.go`; README section. Owners come from `ownerOf`'s index (`newOwnerIndex` over `ownerListFn`, so apps on other drives count). Cache vs settings uses `gatherFacts` + `classify` from CV-ORPH-5. Shortcut, service and App Paths pointers come from `collectRelated`.
- How it was verified: `apps_inspect_test.go` (6 tests, fake roots via env vars and seams; positive and negative per AC, plus read-only check). go vet (both tags), short tests and the full suite.
- Known limits: the Chromium cache set inside a settings folder is not split out as its own cache rows (the folder counts as one). Weak (similar-name) folder matches are shown with a note. Folders named only by publisher with a different product name are not found.
