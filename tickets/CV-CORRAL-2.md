# CV-CORRAL-2 — corral --yes: move spilled items with journal and undo

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-2 |
| **Type** | Story |
| **Priority** | High |
| **Component** | orphans |
| **Labels** | windows, safety, journal |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-CORRAL-1, CV-MOVE-14, CV-MOVE-15 |
| **Files** | new `corral_move.go`, `move_journal.go` (new record kind), `main.go`, tests, `docs/corral.md` |

## Problem

**As a** user who reviewed a corral scan
**I want** the spilled items moved into `<root>\<App>\` in one reversible step
**Need to** `corral-move`

## Summary

Per cluster: refuse if any process runs from the items (reuse `checkNotRunning`), the lock is held (CV-MOVE-14), or an item is in the deny list (CV-MOVE-10). Journal first (reuse the move journal, new record kind, so one recovery path), then rename each item into the new folder (same volume, atomic per item), then mark done. `corral --undo` renames them back. A crash is recovered like a move. No junctions are left in the root. MSI-managed apps: move, then print the warning that MSI paths still point to the root (decision needed on whether to move them at all).

## Acceptance criteria

- [ ] **AC1** Given a reviewed cluster and `--yes`, then all its items are under `<root>\<App>\` and none remain at the root.
- [ ] **AC2** Given `corral --undo`, then every item is back at its old path.
- [ ] **AC3** (failure case) Given one item locked mid-run, then items already moved are moved back and the journal is final `rolledback`.
- [ ] **AC4** (negative) Given a running app from the root, then nothing moves.
- [ ] **AC5** Given a crash after half the items (crash hook), then recovery finishes the rollback.
- [ ] **AC-T** Tests for AC1-AC5; E2E test with the `crashtest` hook.

## Decision notes (user approved)

D11 approved: dry run is the default; scan, move and heal are separate flags. On move, write a corral journal entry first (same journal file, new record kind) that lists every item, so `--heal` and `--undo` run deterministically later, even after a crash. D12: no junctions, separate from MOVE. Add AC: given a journalled corral and no `--heal`, then `--heal` later can still find every item from the journal alone.

## Out of scope

- Registry and shortcut changes (CV-CORRAL-3).

## Additional acceptance criteria (doc recheck, user approved)

Decision Q2 overrides the earlier "reuse the move journal" note above: corral keeps its own journal `%LOCALAPPDATA%\cleanvibe\corrals.json`, written through the shared atomic writer of CV-MOVE-15. The journal-first rule and the deterministic `--heal` and `--undo` rule above still apply.

- [ ] **AC6** Given a corral run, then its transaction is persisted in `corrals.json` through the writer of CV-MOVE-15 (same temp, sync, replace, retry and `.bak` behaviour as `moves.json`).
- [ ] **AC7** Given a spilled subfolder whose name equals the `--into <Name>` target, then items are first moved into a staging folder `.cleanvibe-corral-<id>` on the same volume, so there is no self-collision.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
