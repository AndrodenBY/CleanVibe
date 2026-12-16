# CV-APPS-10 — Add apps --recent

| Field | Value |
|---|---|
| **Key** | CV-APPS-10 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | apps |
| **Labels** | cli, ux |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | none |
| **Files** | `apps.go`, new `apps_recent.go`, tests, `README.md` |

## Problem

**As a** user who just clicked through an installer and forgot to pick D:
**I want** to list the last apps installed on C: in the past days
**Need to** `apps-recent`

## Summary

`apps --recent [N] [--days 7]` lists the newest apps on C:, newest first, with size. Date source: the registry `InstallDate` (YYYYMMDD) when present; many per-user installers do not write it, so fall back to the creation time of the app folder. Show which source was used. Read only.

## Acceptance criteria

- [x] **AC1** Given three fake apps with `InstallDate` 1, 3 and 30 days ago, then `--recent` shows the first two, newest first.
- [x] **AC2** Given an app without `InstallDate`, then the folder creation time is used and marked.
- [x] **AC3** (failure case) Given a malformed `InstallDate`, then the fallback is used and nothing crashes.
- [x] **AC-T** Tests for AC1-AC3.

## Out of scope

- Moving the app (use `move`).

## Implementation notes (fill in after the work)

- What changed: new `apps_recent.go` (`apps --recent [N] [--days D]`, default 7 days, newest first, shows `InstallDate` or `folder time`). `apps.go` routes the flag and has the new usage text. Also touched `apps_install.go` (not in the ticket list): `rawEntry` and `appInfo` get an `InstallDate` field, read in `readEntries` and copied in `registryApps`. `README.md` has the new line.
- How it was verified: `apps_recent_test.go` covers AC1-AC3 with fake apps and a fake folder time (`installedAppsFn`, `birthFn`, `readEntriesFn`), plus argument errors. `go vet` and `go test -short` pass.
- Known limits: folder and Steam apps have no registry date, so they always use folder time. A future InstallDate is treated as malformed. The window is whole days back from now, not calendar days.
