# CV-ORPH-2 — Use a snapshot in `orphans` to name uninstalled apps

| Field | Value |
|---|---|
| **Key** | CV-ORPH-2 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | orphans |
| **Labels** | cli, tests |
| **Status** | Done |
| **Source** | `reports/bcuninstaller.md` section 5 |
| **Depends on** | CV-ORPH-1, CV-APPS-6 |
| **Files** | `orphans.go`, `orphans_test.go` |

## Problem

**As a** user who saved a snapshot before an uninstall
**I want** `orphans` to tell me which folder belonged to which uninstalled app
**Need to** `match-orphans-to-snapshot`

## Summary

`cleanvibe orphans --snapshot <file>` reads a snapshot from CV-APPS-6. Apps that are in the snapshot and no longer installed give an exact name. A folder whose token matches such an app gets `+4 belonged to <app> (uninstalled)`. The reason names the app. Without the flag, nothing changes.

## Acceptance criteria

- [ ] **AC1** Given a snapshot with `OldApp` and no installed `OldApp`, when the folder `OldApp` is scored, then it has record `+4 belonged to OldApp (uninstalled)`.
- [ ] **AC2** Given an app in the snapshot that is still installed, when scored, then no `+4` record is added.
- [ ] **AC3** (failure case) Given a missing or invalid snapshot file, when `orphans --snapshot` runs, then the command prints an error and exits 1. It prints no list.
- [ ] **AC-T** Tests cover AC1–AC3 (`go test ./...` passes).

## Out of scope

- Writing snapshots from `orphans`.

## Implementation notes (fill in after the work)

- What changed: orphans --snapshot <file>: loadSnapshot + uninstalledSince give +4 'belonged to X (uninstalled)'.
- How it was verified: orphans_test.go (TestScoreFolder snapshot cases), flag parse test.
- Known limits: Not run end to end with a real snapshot of an uninstalled app.
