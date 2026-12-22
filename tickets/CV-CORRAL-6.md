# CV-CORRAL-6 — Read the corral journal safely and check old paths in a staged undo

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-6 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | corral |
| **Labels** | safety, journal |
| **Status** | To Do |
| **Source** | docs/audit-2026-12-18.md M6, M7. Both were reproduced with a test |
| **Depends on** | none |
| **Files** | corral_move.go, corral_safety_test.go |
| **Wave** | 9 |

## Problem

**As a** user who groups apps with `corral`
**I want** a locked journal or a reused path to stop the command
**Need to** `corral-safe-journal-and-undo`

## Summary

- **M6:** `loadCorrals` treats each read error as damage. When another program locks the journal for a moment, it uses `corrals.json.bak`, which is one write behind. A finished corral then looks unfinished, and the recovery reverts it. `loadJournal` in `move_journal.go` separates a read error from damage correctly.
- **M7:** `corralUndo` skips the check "old path exists again" for the whole run when the corral is staged. If the user made a new file at an old path, some items stay in `.cleanvibe-corral-<id>`. `docs/corral.md` promises the check.

## Acceptance criteria

- [ ] **AC1** Given a finished corral and a journal that is locked by another program, when any corral command loads it, then the command stops with a read error, does not use the `.bak` file, and moves nothing.
- [ ] **AC2** Given a journal with damaged JSON and a valid `.bak`, when it is loaded, then the backup is used with the warning, as before.
- [ ] **AC3** Given a staged corral and a new file at the old path of one item, when `corral --undo` runs, then it refuses before the first change. No item is in the stage folder, and shortcuts and registry values are unchanged.
- [ ] **AC4** Given a staged corral where one item has the same name as the target folder, when nothing else is in the way, then undo works as before.
- [ ] **AC5** Given a staged undo that stopped half way, when it runs again, then it can still finish.
- [ ] **AC-T** Tests cover AC1 to AC5 and the tests for AC1 and AC3 fail on the old code (`go test ./...` passes, also with `-tags crashtest`).

## Out of scope

- One shared loader for all journals (audit A2).
- Documentation.

## Technical leads (check them, do not assume)

- `parseJournal` and `damagedError` show the pattern. Reuse them if they fit.
- In a staged corral the old path of one item is the target folder itself. It always exists, so only that item needs an exception.
- CV-CORRAL-5 also changes `corral_move.go` and is not merged. Keep the change small so that the merge is easy.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
