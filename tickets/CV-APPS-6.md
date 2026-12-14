# CV-APPS-6 — Save an app snapshot with `apps --snapshot`

| Field | Value |
|---|---|
| **Key** | CV-APPS-6 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | cli, windows, tests |
| **Status** | Done |
| **Source** | `reports/bcuninstaller.md` section 5 |
| **Depends on** | CV-APPS-1 |
| **Files** | `apps_snapshot.go`, `apps_snapshot_test.go`, `apps.go`, `main.go` (usage line) |

## Problem

**As a** user who uninstalls apps over time
**I want** CleanVibe to remember which apps were installed
**Need to** `save-app-snapshot`

## Summary

`cleanvibe apps --snapshot <file>` prints the list as usual and also writes a JSON file with name, publisher, folder and source of each app. A later run can compare a snapshot with the current list and name the apps that were uninstalled (used by CV-ORPH-2). The file is replaced atomically (write to `<file>.tmp`, then rename). Only the named file is written.

## Acceptance criteria

- [ ] **AC1** Given `--snapshot x.json`, when `apps` runs, then `x.json` holds a JSON array with one object per listed app.
- [ ] **AC2** Given an existing snapshot, when `apps --snapshot` runs again, then the file holds the new list and no `.tmp` file remains.
- [ ] **AC3** Given two lists, when compared, then `uninstalledSince(old, now)` returns the apps that are in `old` and not in `now`.
- [ ] **AC4** (failure case) Given a path in a missing or read-only folder, when `--snapshot` runs, then the command prints an error and exits 1. `--snapshot` without a value prints usage. The old file stays unchanged.
- [ ] **AC-T** Tests cover AC1–AC4 in `t.TempDir()` (`go test ./...` passes).

## Out of scope

- A default snapshot location or automatic snapshots.

## Implementation notes (fill in after the work)

- What changed: apps_snapshot.go and --snapshot / --details parsing in apps.go (parseAppsArgs).
- How it was verified: Unit tests; manual run wrote a file and a missing value gave exit 1.
- Known limits: Matches by folder, so a version-named folder change looks like an uninstall.
