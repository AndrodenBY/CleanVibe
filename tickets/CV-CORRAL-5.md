# CV-CORRAL-5 — Add --json to corral

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-5 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | corral |
| **Labels** | cli, scripting |
| **Status** | Done |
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

- [x] **AC1** Given `corral --scan --json`, when it runs, then stdout holds one object with each cluster, its root, items, score and reasons. No cluster gives `[]`.
- [x] **AC2** Given `corral --cluster <Name> --json`, when it runs, then the object has `dry_run`, the planned or finished moves and warnings.
- [x] **AC3** Given `corral --heal --json` or `corral --undo --json`, when it ends, then the object has the corral id, the final state and warnings.
- [x] **AC4** (failure case) Given a refused or rolled back run, when `--json` is set, then stdout holds one valid object with an `error` field, and the exit code is the same as without `--json`.
- [x] **AC5** Given the commands without `--json`, when they run, then the text is the same as before.
- [x] **AC-T** Tests cover AC1 to AC5 (`go test ./...` passes).

## Out of scope

- Any change to clustering or to the corral journal.
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
  - `corralCmd` accepts `--json` at any position. It runs the same code with the text discarded and prints one object. `corralSet` and `corralNote` fill the object. Without `--json` they set nothing and print the old lines.
  - Every object has `warnings` (a list). A failed run also has `error`. stderr still gets the `error: ...` line, and the exit code comes from the same returned error.
  - `--scan`: `clusters` [{`root`, `name`, `score`, `items`, `reasons`}]. All items are listed (the text stops at 6). A folder ends with `\`. The unnamed cluster is `(unknown)`. Unreadable roots and `roots.txt` notes are in `warnings`.
  - `--cluster`: `dry_run`, `moves` [{`from`, `to`}]. When the journal record exists, also `id` and `state` (`done`, `rolledback`, or `moving` when the rollback is incomplete).
  - `--heal` and `--undo`: `id`, `state` (both empty when no record was found). `--heal` also has `healed` [{`kind`, `path`, `name`, `type`, `old`, `new`}].
  - Recovery and journal warnings that went straight to stdout go into `warnings` with `--json`.
- How it was verified:
  - `corral_json_test.go` covers AC1 to AC5. One test starts the real exe and checks stdout alone and the exit code, also after a crashed run.
  - The exe from `HEAD` and the new exe gave identical stdout, stderr and exit code for 7 commands without `--json` (scan, dry run, refused cluster, heal and undo without a record, two usage errors).
  - `gofmt -l` empty, `go vet ./...`, the short suite, the full suite (both in 3 parallel shards plus `./internal/...`) and the corral end-to-end tests pass.
- Known limits:
  - `moves` is the plan. The items are at `to` only when `state` is `done`.
  - A process that is killed prints no object.
  - The usage line in corral errors (`corralUsage` in `corral_move.go`) does not name `--json`, because AC5 keeps the text. CV-DOC-6 lists `main.go` but not `corral_move.go`.
