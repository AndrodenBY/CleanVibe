# CV-APPS-7 — Show moveability in apps

| Field | Value |
|---|---|
| **Key** | CV-APPS-7 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | apps |
| **Labels** | cli, ux |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-MOVE-13 |
| **Files** | `apps.go`, new `apps_moveable.go`, tests, `docs/` |

## Problem

**As a** user who browses `apps` to choose what to move
**I want** each app to show whether it can be moved and why not
**Need to** `apps-moveability`

## Summary

Call the blocker checks of CV-MOVE-13 (read only) for each app folder. With `--details` print `movable` or `blocked: boot service X`. Does not start any move. Keep `apps` fast: run the checks only with `--details` if they are slow.

## Acceptance criteria

- [ ] **AC1** Given an app with a blocker, then `apps --details` shows the reason.
- [ ] **AC2** Given an ordinary app, then it shows movable.
- [ ] **AC3** (failure case) Given a folder that cannot be read, then the line says unknown and `apps` still finishes.
- [ ] **AC-T** Tests with the fake blocker lists from CV-MOVE-13.

## Out of scope

- Moving from the `apps` command.

## Implementation notes (fill in after the work)

- What changed: new `apps_moveable.go` (`moveStatus(dir, svcs)`: `movable`, `blocked: <reasons>` or `unknown (<error>)` when the folder cannot be read). `apps --details` prints a `move:` line under each app. It reuses `blockersOf` and `listFilesFn` of CV-MOVE-13 (read only). Services are read once per run, and only with `--details`, so plain `apps` stays as fast as before. README updated.
- How it was verified: `apps_moveable_test.go` with fake file and service lists: blocker reason shown (AC1), ordinary folder movable (AC2), missing folder gives unknown and `apps` finishes (AC3), manual service is no blocker, plain `apps` runs no checks. `go vet` (both tags), `gofmt -l`, `go test -short ./...` and full `go test -count=1 -timeout 40m ./...` all pass (the default 10m timeout is too short when the machine is busy).
- Known limits: moveability is checked per folder only; a subfolder that cannot be read is skipped by the walk (same as `move`), so only an unreadable top folder gives `unknown`.
