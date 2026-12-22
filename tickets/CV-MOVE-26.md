# CV-MOVE-26 — Add --json to move, undo and doctor

| Field | Value |
|---|---|
| **Key** | CV-MOVE-26 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | cli, scripting |
| **Status** | To Do |
| **Source** | `docs/guide/04-improvements.md` A5; feature review of 2026-12-22 |
| **Depends on** | CV-MOVE-25 |
| **Files** | move.go, move_doctor.go, move_json.go, move_json_test.go, move_space.go, move_proc.go |
| **Wave** | 5 |

## Problem

**As a** script author
**I want** a stable machine-readable result from `move`, `undo` and `doctor`
**Need to** `move-json-output`

## Summary

`scan`, `clean`, `rules` and `apps --on-c` have `--json`. `move`, `undo` and `doctor` print text only, so a script must parse sentences. Add `--json` to the three commands. It prints one JSON object on stdout. Progress lines go to stderr or are left out.

## Acceptance criteria

- [ ] **AC1** Given `move --dry-run --json`, when it runs, then stdout holds one object with source, target, size, blockers, warnings and planned steps.
- [ ] **AC2** Given `move --json` or `undo <appdir> --json`, when it ends, then stdout holds one object with source, target, final journal state and warnings.
- [ ] **AC3** Given `undo --json` with no path, when it runs, then it lists the journal as an array. An empty journal gives `[]`.
- [ ] **AC4** Given `doctor --json`, when it runs, then each finding has its kind (for example `TARGET_OFFLINE`), source, target and message.
- [ ] **AC5** (failure case) Given a refused or failed command, when `--json` is set, then stdout still holds one valid object with an `error` field, and the exit code is the same as without `--json`.
- [ ] **AC6** Given the commands without `--json`, when they run, then the text output is the same as before.
- [ ] **AC-T** Tests parse the output of the real binary for AC1 to AC5 (`go test ./...` passes).

## Out of scope

- `corral` (CV-CORRAL-5) and `orphans` (CV-ORPH-10).
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
