# CV-APPS-7 — Show moveability in apps

| Field | Value |
|---|---|
| **Key** | CV-APPS-7 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | apps |
| **Labels** | cli, ux |
| **Status** | To Do |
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

- What changed:
- How it was verified:
- Known limits:
