# CV-MOVE-16 — Add a doctor command for moved apps

| Field | Value |
|---|---|
| **Key** | CV-MOVE-16 |
| **Type** | Story |
| **Priority** | High |
| **Component** | move |
| **Labels** | windows, cli, diagnostics |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-MOVE-14, CV-MOVE-10 |
| **Files** | new `move_doctor.go`, `main.go` (one case line), tests, `docs/move.md`, `README.md` |

## Problem

**As a** user who moved apps weeks ago and updated them since
**I want** one command that checks every finished move against the disk and says what is wrong
**Need to** `move-doctor`

## Summary

`cleanvibe doctor` reads the journal (read only, no write lock) and for each `done` record reports: OK; junction broken (target missing); target drive offline; source is a real folder again (an updater replaced the junction; show sizes of both, suggest what to do); source is a junction to another place; leftover `.cleanvibe-old`; unfinished record. Exit code 0 when all OK, 1 otherwise. It reports only. `--purge-old` removes leftover `.cleanvibe-old` folders after printing them, and only for records in state `done`.

## Acceptance criteria

- [ ] **AC1** Given a healthy finished move, then doctor prints OK and exits 0.
- [ ] **AC2** Given the junction replaced by a real folder, then doctor reports drift with both sizes and exits 1.
- [ ] **AC3** Given the target missing, then doctor reports a broken junction. Given a missing drive letter, it reports offline.
- [ ] **AC4** (failure case) Given a damaged journal, then doctor says so and exits non-zero. It deletes nothing.
- [ ] **AC5** (negative) Given `--purge-old` and a `.cleanvibe-old` that belongs to a record not in `done`, then it is kept.
- [ ] **AC-T** Tests per AC with temp folders and fake drive checks.

## Out of scope

- Auto-repair of drift. Watching in the background.

## Additional acceptance criteria (doc recheck, user approved)

Scope change: `doctor` audits both `moves.json` and `corrals.json` (two-journal decision, Q2). Leftover backups are removed with `cleanvibe doctor --purge-old [--yes]` (Q4). `clean --reclaim` is unchanged (it still means "truncate locked files").

- [ ] **AC6** (updater clobber) Given an app updater deleted the C: junction and wrote a real folder at the old C: path while the D: copy still exists, then `doctor` reports `CLOBBERED_BY_UPDATER` with both sizes, and `undo` refuses to overwrite the newer real C: folder with the stale D: copy.
- [ ] **AC7** (offline vs dangling) Given the target drive `E:` is unplugged, then `doctor` reports `TARGET_OFFLINE`, not `DANGLING_JUNCTION`.
- [ ] **AC8** Given a corral record in `corrals.json` whose items are missing or moved, then `doctor` reports it with the item list. It changes nothing.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
