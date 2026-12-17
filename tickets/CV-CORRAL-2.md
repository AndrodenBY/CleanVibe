# CV-CORRAL-2 — corral --yes: move spilled items with journal and undo

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-2 |
| **Type** | Story |
| **Priority** | High |
| **Component** | orphans |
| **Labels** | windows, safety, journal |
| **Status** | Done |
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

- [x] **AC1** Given a reviewed cluster and `--yes`, then all its items are under `<root>\<App>\` and none remain at the root.
- [x] **AC2** Given `corral --undo`, then every item is back at its old path.
- [x] **AC3** (failure case) Given one item locked mid-run, then items already moved are moved back and the journal is final `rolledback`.
- [x] **AC4** (negative) Given a running app from the root, then nothing moves.
- [x] **AC5** Given a crash after half the items (crash hook), then recovery finishes the rollback.
- [x] **AC-T** Tests for AC1-AC5; E2E test with the `crashtest` hook.

## Decision notes (user approved)

D11 approved: dry run is the default; scan, move and heal are separate flags. On move, write a corral journal entry first (same journal file, new record kind) that lists every item, so `--heal` and `--undo` run deterministically later, even after a crash. D12: no junctions, separate from MOVE. Add AC: given a journalled corral and no `--heal`, then `--heal` later can still find every item from the journal alone.

## Out of scope

- Registry and shortcut changes (CV-CORRAL-3).

## Additional acceptance criteria (doc recheck, user approved)

Decision Q2 overrides the earlier "reuse the move journal" note above: corral keeps its own journal `%LOCALAPPDATA%\cleanvibe\corrals.json`, written through the shared atomic writer of CV-MOVE-15. The journal-first rule and the deterministic `--heal` and `--undo` rule above still apply.

- [x] **AC6** Given a corral run, then its transaction is persisted in `corrals.json` through the writer of CV-MOVE-15 (same temp, sync, replace, retry and `.bak` behaviour as `moves.json`).
- [x] **AC7** Given a spilled subfolder whose name equals the `--into <Name>` target, then items are first moved into a staging folder `.cleanvibe-corral-<id>` on the same volume, so there is no self-collision.

## Implementation notes (fill in after the work)

- What changed: new `corral_move.go` (`corral --cluster <Name> [--into] [--root] [--yes]`, `corral --undo [<id>]`, corral journal `corrals.json` via `WriteJSONAtomic`, rollback on failure, crash recovery, staging folder for AC7). `corralRecord` in `move_doctor.go` got fields (root, name, stage, via, pid). `recoverMoves` also calls `recoverCorrals`. `main.go` usage and `docs/corral.md` updated.
- How it was verified: `TestCorral_*` in `corral_move_test.go` (AC1, AC2, AC3, AC4, AC6, AC7, deny list, MSI warning, collision, undo overwrite, simulated crash) and `e2e_corral_test.go` (AC5 with the `crashtest` hook, journal lists every item before the first rename, lock held). Temp folders and temp journal only.
- Known limits: the cluster must be named with `--cluster` (no "move everything"). Dry run and rollback leave a record only for `--yes`. A rollback that itself fails leaves the record `moving`; run `cleanvibe undo` again. Items are moved by rename only (no copy path), so a locked item always fails the whole run.
