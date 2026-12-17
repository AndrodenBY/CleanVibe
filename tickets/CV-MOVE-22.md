# CV-MOVE-22 — Add move --dry-run and parse move flags in any position

| Field | Value |
|---|---|
| **Key** | CV-MOVE-22 |
| **Type** | Story |
| **Priority** | High |
| **Component** | move |
| **Labels** | move, safety, cli, preflight |
| **Status** | Done |
| **Source** | `docs/audit-7958790-triage.md` (corrections 2 and 3, Wave B item 1); `docs/guide/05-known-problems.md` K10 |
| **Depends on** | none |
| **Files** | `main.go`, `move.go`, `move_test.go`, `e2e_move_test.go`, `docs/move.md` |
| **Wave** | B |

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

- [x] **AC1** Given a movable folder, when `cleanvibe move --dry-run <src> <dst>` or `cleanvibe move <src> <dst> --dry-run` runs, then it prints space needed, hard-link extra, blockers (none), mode (rename or copy) and the planned steps, exits 0, and the journal file, `<src>` and `<dst>` are byte-for-byte unchanged.
- [x] **AC2** Given `cleanvibe move <src> <dst> --keep-backup`, then it moves with keep-backup, same as with the flag first.
- [x] **AC3** (failure case) Given `cleanvibe move <src> --unknown` or `cleanvibe move <src> -x <dst>`, then it exits 2 with "unknown flag" and creates nothing.
- [x] **AC4** (failure case) Given `cleanvibe move <src> --dry-run` (no target), then it exits 2 with usage.
- [x] **AC5** Given `cleanvibe move -- <src> -odd-name` on a valid drive path, then `-odd-name` is a positional, not a flag (the path rules then decide).
- [x] **AC6** (failure case) Given a folder with a blocker or a running exe, when `move --dry-run` runs, then it prints the same refusal as a real run and exits 1; nothing is changed.
- [x] **AC7** Given the folder is held open by a process, when `move --dry-run` runs, then it prints the lock holders and does not rename the folder.
- [x] **AC-T** Unit tests for the flag parser (AC2–AC5) and an E2E test for AC1, AC6 (`go test ./...` passes).

## Out of scope

- Making dry run the default for `move` (would break scripts).
- The hard blocker for boot/system services (Wave A, done apart).

## Implementation notes

- What changed: `parseMoveArgs` (`move.go`) reads `--dry-run`, `--force`, `--keep-backup` and `--update-registry` in any position. `--` ends the flags. Any other argument that starts with `-` before `--` prints `error: unknown flag` and exits 2. `moveDryRun` runs the read-only checks (`preflight`, `finalPath`, `checkNotRunning`, `lockHolders`, the mode check, and for a copy `hardLinks`, `needBytes`, `checkSpace`). It warns about journal records that are not final, then prints the blockers, the mode and the four planned steps. It skips `acquireLock`, `recoverMoves`, `probeRename`, every `rec.save` and the copy, rename and junction steps. `main.go` usage and `docs/move.md` ("Flags and dry run") are updated. Merged in `8c61799`.
- How it was verified: `TestMove_DryRun_ParseArgs` (AC2–AC5). `TestMove_DryRun_*` unit tests (AC1, AC6, AC7, the unfinished-record warning) check that the journal bytes, the source and the target do not change. E2E tests `TestMove_E2E_DryRun`, `DryRunRefusals`, `KeepBackupLast` and `FlagErrors` (AC1–AC6). `go vet ./...`, `go test -short ./...` and the move and CLI E2E tests pass. After the merge into main, the full `go test -count=1 ./...` passed.
- Known limits:
  - A dry run does not check the move lock. A real run can still fail with "another cleanvibe move or undo is running".
  - The unfinished-record warning also counts a record of a move that is still running.
  - With `--force`, each blocker shows as a warning, not as "blockers: none".
  - On the same drive it prints no space figure, because a rename needs no extra space.
  - Restart Manager does not see folder handles (for example a cmd.exe working directory). "lock holders: none found" does not prove that the real rename will succeed.
  - `TestMove_T4_N22_RegistryNonMatchingIgnored` failed once while other sessions ran tests at the same time, then passed 3 of 3. See CV-QA-9.
