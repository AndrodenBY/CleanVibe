# CV-MOVE-26 — Add --json to move, undo and doctor

| Field | Value |
|---|---|
| **Key** | CV-MOVE-26 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | cli, scripting |
| **Status** | Done |
| **Source** | `docs/guide/04-improvements.md` A5; feature review of 2026-12-22 |
| **Depends on** | CV-MOVE-25 |
| **Files** | main.go, move.go, move_doctor.go, move_json.go, move_json_test.go, move_space.go, move_proc.go |
| **Wave** | 5 |

## Problem

**As a** script author
**I want** a stable machine-readable result from `move`, `undo` and `doctor`
**Need to** `move-json-output`

## Summary

`scan`, `clean`, `rules` and `apps --on-c` have `--json`. `move`, `undo` and `doctor` print text only, so a script must parse sentences. Add `--json` to the three commands. It prints one JSON object on stdout. Progress lines go to stderr or are left out.

## Acceptance criteria

- [x] **AC1** Given `move --dry-run --json`, when it runs, then stdout holds one object with source, target, size, blockers, warnings and planned steps.
- [x] **AC2** Given `move --json` or `undo <appdir> --json`, when it ends, then stdout holds one object with source, target, final journal state and warnings.
- [x] **AC3** Given `undo --json` with no path, when it runs, then it lists the journal as an array. An empty journal gives `[]`.
- [x] **AC4** Given `doctor --json`, when it runs, then each finding has its kind (for example `TARGET_OFFLINE`), source, target and message.
- [x] **AC5** (failure case) Given a refused or failed command, when `--json` is set, then stdout still holds one valid object with an `error` field, and the exit code is the same as without `--json`.
- [x] **AC6** Given the commands without `--json`, when they run, then the text output is the same as before.
- [x] **AC-T** Tests parse the output of the real binary for AC1 to AC5 (`go test ./...` passes).

## Out of scope

- `corral` (CV-CORRAL-5) and `orphans` (CV-ORPH-10).
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
  - `main.go` was added to `Files` (the coordinator agreed). Reason: `undo` parses its arguments in `move_journal.go` after a recovery that prints to stdout, and a wrong path count of `move` prints the usage text on stdout. Only the `move`, `undo` and `doctor` cases changed: with `--json` they call wrappers in `move_json.go`.
  - With `--json`, the text output goes to stderr. Lines that start with `warning` or `note:` go into `warnings`, and so does every recovery message.
  - `move`, `undo <appdir>` and `doctor --resolve` print one object: `source`, `target`, `state`, `dry_run`, `mode` (`rename` or `copy`), `size`, `needed`, `free` (bytes), `blockers`, `warnings`, `steps` (dry run and `doctor --resolve`), `error`. `dry_run`, `blockers` and `warnings` are always present. The others are absent when they are empty or unknown.
  - `undo` prints an array. Each element has `id`, `source`, `target`, `state`, `time`, `warnings`. When it fails, it prints an object with `error`.
  - `doctor` prints one object: `findings` (`kind`, `source`, `target`, `message`), `would_remove`, `removed`, `warnings`, `error`. When a problem is found, `error` is set and the exit code is 1, as in the text run.
- How it was verified:
  - `move_json_test.go` runs the real exe and parses stdout alone (AC1 to AC5). It compares the exit code of 18 failing commands with the text run. It covers `undo --json` after a crashed move and after a crashed undo.
  - AC6: 42 commands without `--json` gave the same stdout, stderr and exit code, byte for byte, in the binary of `bc5a214` and in the new one (moves, undos, doctor, resolve, three crashes, damaged journal; temp folders only).
  - `gofmt -l`, `go vet ./...` and `go vet -tags crashtest ./...` are clean. All 529 tests of the main package were run in parts, and the `internal` packages pass. Two tests that scan the real C: drive (`TestCLI_RunsOnThisMachine`, `TestMove_E2E_LockContention`) failed on time limits while the machine was busy. Both passed when run again with a longer limit (469 s and 138 s). `TestMove_T3_P7_OwnerPreserved` is skipped. The move and undo crash tests also pass in the `crashtest` build.
- Known limits:
  - The `undo --json` array has no place for a message without a record: a damaged journal that was read from its backup, or a corral recovery. These go to stderr only.
  - A refused dry run has no `size`, because the check fails before the folder is measured.
  - A process that is killed, or a dry run that is stopped with Ctrl+C, prints no JSON.
  - A healthy move is not a finding: `doctor --json` does not list it. `undo --json` lists all records.
