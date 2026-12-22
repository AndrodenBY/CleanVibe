# CV-CORRAL-5 — Add --json to corral

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-5 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | corral |
| **Labels** | cli, scripting |
| **Status** | To Do |
| **Source** | `docs/guide/04-improvements.md` A5; feature review of 2026-12-22 |
| **Depends on** | none |
| **Files** | corral_scan.go, corral_move.go, corral_heal.go, corral_json_test.go |
| **Wave** | 6 |

## Problem

**As a** script author
**I want** corral results as data
**Need to** `corral-json-output`

## Summary

`corral` prints text only. Add `--json` to `--scan`, `--cluster`, `--heal` and `--undo`. Corral code already writes to an `io.Writer`, so the text path can stay as it is.

## Acceptance criteria

- [ ] **AC1** Given `corral --scan --json`, when it runs, then stdout holds one object with each cluster, its root, items, score and reasons. No cluster gives `[]`.
- [ ] **AC2** Given `corral --cluster <Name> --json`, when it runs, then the object has `dry_run`, the planned or finished moves and warnings.
- [ ] **AC3** Given `corral --heal --json` or `corral --undo --json`, when it ends, then the object has the corral id, the final state and warnings.
- [ ] **AC4** (failure case) Given a refused or rolled back run, when `--json` is set, then stdout holds one valid object with an `error` field, and the exit code is the same as without `--json`.
- [ ] **AC5** Given the commands without `--json`, when they run, then the text is the same as before.
- [ ] **AC-T** Tests cover AC1 to AC5 (`go test ./...` passes).

## Out of scope

- Any change to clustering or to the corral journal.
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
