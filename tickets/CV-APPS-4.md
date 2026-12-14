# CV-APPS-4 — Show related paths and warnings of an app

| Field | Value |
|---|---|
| **Key** | CV-APPS-4 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | safety, windows, cli, tests |
| **Status** | Done |
| **Source** | `reports/steammover.md` section 3 (items 4, 6) and 6 (item 7) |
| **Depends on** | CV-APPS-1 |
| **Files** | `apps_related.go`, `apps_related_test.go`, `apps.go` |

## Problem

**As a** user who wants to move an app
**I want** to see the services, shortcuts and App Paths that point into its folder
**Need to** `show-app-related-paths`

## Summary

For each app folder, `apps` finds: App Paths keys (`HKLM`/`HKCU` `...\App Paths\*.exe`) whose default value or `Path` is inside the folder, Start Menu `.lnk` files (user and all users) whose target is inside the folder, and services (`HKLM\SYSTEM\CurrentControlSet\Services\*\ImagePath`) whose exe is inside the folder. The default table gets a `Warn` column (`service` when a service exists). `apps --details` prints each related item under the app. Everything is read only. Out of scope: stopping services, fixing paths after a move.

## Acceptance criteria

- [ ] **AC1** Given a service whose `ImagePath` is `"C:\Apps\X\svc.exe" -run`, when `apps` runs, then app `X` shows warning `service`.
- [ ] **AC2** Given `--details`, when `apps` runs, then each related item is printed as `  app-path|shortcut|service: <value>` under its app.
- [ ] **AC3** Given a `.lnk` file with a local target inside the app folder, when the parser reads it, then the target path is returned.
- [ ] **AC4** (failure case) Given a corrupt or empty `.lnk`, or an `ImagePath` that is empty or points elsewhere, when `apps` runs, then it is ignored without error or crash.
- [ ] **AC-T** Tests cover the `.lnk` parser (bytes built in the test), the `ImagePath` parser and the "inside folder" match (`go test ./...` passes).

## Out of scope

- Writing to the registry or stopping services.

## Implementation notes (fill in after the work)

- What changed: apps_related.go: App Paths, Start Menu .lnk (own parser), services; Warn column plus --details.
- How it was verified: Unit tests with built .lnk bytes; real run shows services and shortcuts.
- Known limits: Shortcut target read from LinkInfo only (no Unicode or IDList-only links). Service match is by exe path.
