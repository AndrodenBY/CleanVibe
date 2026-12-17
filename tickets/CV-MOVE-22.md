# CV-MOVE-22 — Add move --dry-run and parse move flags in any position

| Field | Value |
|---|---|
| **Key** | CV-MOVE-22 |
| **Type** | Story |
| **Priority** | High |
| **Component** | move |
| **Labels** | move, safety, cli, preflight |
| **Status** | To Do |
| **Source** | `docs/audit-7958790-triage.md` (corrections 2 and 3, Wave B item 1); `docs/guide/05-known-problems.md` K10 |
| **Depends on** | none |
| **Files** | `main.go`, `move.go`, `move_test.go`, `e2e_move_test.go`, `docs/move.md` |
| **Wave** | |

## Problem

**As a** user who knows the dry-run default of `clean`, `orphans --clean` and `corral`
**I want** to see what `move` will do before it changes anything, and to put flags anywhere on the line
**Need to** `move-dry-run`

## Summary

Today `move` parses flags only before the two paths (`main.go:28`) and has no dry run.
A misplaced flag does not cause a live move: `pathRules` refuses a target without a drive letter (`move.go:60`), and a third positional gives usage (exit 2). But the error text for `move C:\A --dry-run` is "target must be on a local drive letter", which confuses the user.

Add `--dry-run` and parse `--dry-run`, `--force`, `--update-registry`, `--keep-backup` in any position. Refuse a positional that starts with `-` (exit 2, "unknown flag") unless it comes after `--`.

The dry run must not change disk state. In `moveCtx` (`move.go:126`) it skips:
- `acquireLock` and `recoverMoves` (`recoverMoves` rolls back records). If the journal has unfinished records, print "unfinished move records exist, a real run would recover them first".
- `probeRename` (`move.go:215`): it renames the folder. Print `lockHolders(src)` (Restart Manager, read only) instead.
- every `rec.save`, `copyVerified`, rename and junction step.

It runs and prints: `preflight` (path rules, fixed drive, NTFS, blockers), `checkNotRunning`, `hardLinks`, `needBytes` + `checkSpace`, same-volume rename or copy, and the four planned steps with paths.

## Acceptance criteria

- [ ] **AC1** Given a movable folder, when `cleanvibe move --dry-run <src> <dst>` or `cleanvibe move <src> <dst> --dry-run` runs, then it prints space needed, hard-link extra, blockers (none), mode (rename or copy) and the planned steps, exits 0, and the journal file, `<src>` and `<dst>` are byte-for-byte unchanged.
- [ ] **AC2** Given `cleanvibe move <src> <dst> --keep-backup`, then it moves with keep-backup, same as with the flag first.
- [ ] **AC3** (failure case) Given `cleanvibe move <src> --unknown` or `cleanvibe move <src> -x <dst>`, then it exits 2 with "unknown flag" and creates nothing.
- [ ] **AC4** (failure case) Given `cleanvibe move <src> --dry-run` (no target), then it exits 2 with usage.
- [ ] **AC5** Given `cleanvibe move -- <src> -odd-name` on a valid drive path, then `-odd-name` is a positional, not a flag (the path rules then decide).
- [ ] **AC6** (failure case) Given a folder with a blocker or a running exe, when `move --dry-run` runs, then it prints the same refusal as a real run and exits 1; nothing is changed.
- [ ] **AC7** Given the folder is held open by a process, when `move --dry-run` runs, then it prints the lock holders and does not rename the folder.
- [ ] **AC-T** Unit tests for the flag parser (AC2–AC5) and an E2E test for AC1, AC6 (`go test ./...` passes).

## Out of scope

- Making dry run the default for `move` (would break scripts).
- The hard blocker for boot/system services (Wave A, done apart).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
