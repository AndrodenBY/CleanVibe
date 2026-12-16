# CV-APPS-12 — inspect: one view of an app across all folders

| Field | Value |
|---|---|
| **Key** | CV-APPS-12 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | ux, windows |
| **Status** | To Do |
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

- What changed:
- How it was verified:
- Known limits:
