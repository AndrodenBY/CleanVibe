# CV-DOC-2 — Document how move works

| Field | Value |
|---|---|
| **Key** | CV-DOC-2 |
| **Type** | Task |
| **Priority** | High |
| **Component** | move |
| **Labels** | docs, safety |
| **Status** | Done |
| **Source** | `move.go`, `move_*.go`, `reports/freemove.md`, `reports/steammover.md` |
| **Depends on** | CV-DOC-1 |
| **Files** | `docs/move.md` |

## Problem

**As a** user who is about to move a large app to another drive
**I want** to know exactly what `move` does, what can fail and how to recover
**Need to** `move-step-by-step-and-recovery-doc`

## Summary

`docs/move.md` describes the same-drive path and the cross-drive path, each step (checks, copy, verify, rename, junction, registry, cleanup), the journal states, a failure and recovery table, and the things that can still break after a successful move (services, hard links, ACLs, apps that check their path). It follows the code at the time of writing.

## Acceptance criteria

- [x] **AC1** Given the doc, when a reader follows the steps, then the order matches `moveCtx` and `moveSame` in `move.go`.
- [x] **AC2** Given the journal section, when its states are compared with `move_journal.go`, then every state is listed with the recovery action.
- [x] **AC3** (failure case) Given each failure in the table (app running, no space, copy fails, rename fails, junction fails, Ctrl+C, crash), then the doc says what the user sees, what state the folders are in and what to do.
- [x] **AC4** (negative) Given the "what can break" section, then it states the real limits and does not claim hard links, ADS or services are handled.
- [x] **AC-T** The refusal rules and the robocopy flags in the doc were checked against `pathRules` and `robocopyArgs`.

## Out of scope

- Changing `move` behaviour.

## Implementation notes (fill in after the work)

- What changed: new `docs/move.md`.
- How it was verified: read against the code. No real move was run.
- Known limits: the doc must be updated when `move` changes.
