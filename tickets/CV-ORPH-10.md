# CV-ORPH-10 — Add --json to orphans

| Field | Value |
|---|---|
| **Key** | CV-ORPH-10 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | orphans |
| **Labels** | cli, scripting |
| **Status** | Done |
| **Source** | `docs/guide/04-improvements.md` A5; feature review of 2026-12-22 |
| **Depends on** | CV-ORPH-9, CV-SCAN-6 |
| **Files** | orphans.go, orphans_clean.go, orphans_home.go, orphans_json_test.go |
| **Wave** | 6 |

## Problem

**As a** script author
**I want** the orphan list as data
**Need to** `orphans-json-output`

## Summary

`orphans` prints text only. Add `--json` for the report, for `--home` and for `--clean`. Each folder carries the same facts as the text: score, level, evidence, class, size, path and reasons.

## Acceptance criteria

- [x] **AC1** Given `orphans --json`, when it runs, then stdout holds one object with an `items` array. Each item has `score`, `level`, `evidence`, `class`, `bytes`, `path` and `reasons` (points and text).
- [x] **AC2** Given `orphans --home --json`, when it runs, then each item has `path`, `bytes` and `class`.
- [x] **AC3** Given `orphans --clean --json`, when it runs, then the object has `dry_run`, and each folder has its result and the skip reason.
- [x] **AC4** Given no folder to report, when it runs, then `items` is `[]`, not `null`.
- [x] **AC5** (failure case) Given a warning such as an offline root, when `--json` is set, then stdout stays valid JSON, and an abort still exits with the same code and changes nothing.
- [x] **AC6** Given the command without `--json`, when it runs, then the text is the same as before.
- [x] **AC-T** Tests cover AC1 to AC6 (`go test ./...` passes).

## Out of scope

- Any change to scores, levels or classes.
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
  - `orphansCmd` is now a wrapper, like `corralCmd`: it removes `--json`, runs the same command (`orphansRun`) and prints one object, also after an error. It reuses `cutJSON` and `errText`.
  - Report: `{"min_level", "items": [{"score", "level", "evidence", "class", "bytes", "path", "reasons": [{"points", "text"}]}]}`. `bytes` is the on-disk size, as in the text.
  - `--home`: `{"items": [{"class", "bytes", "path", "owner"}]}`. `owner` is absent when there is none.
  - `--clean`: the report object plus `dry_run` and `totals` (`folders`, `bytes`, `skipped`, `failed`). Each item also has `result` (`would_recycle`, `recycled`, `skipped`, `failed`), and `skip_reason` or `error` when it applies.
  - An abort adds `error` to the object and keeps `items` as `[]`. The message also goes to stderr and the exit code stays 1.
  - Two error messages changed: the usage line of `orphans` names `--json`, and the `--home` error says "no other flag than --json".
- How it was verified:
  - AC1: `TestOrphans_JSON_Report`. AC2: `TestOrphans_JSON_Home`. AC3: `TestOrphans_JSON_Clean` (dry run, `--yes` with a fake Recycle Bin, bin turned off). AC4: `TestOrphans_JSON_Empty`. AC5: `TestOrphans_JSON_Abort` and `TestOrphans_JSON_ExeOfflineRoot` (the real program, temporary folders). AC6: `TestOrphans_JSON_TextUnchanged`, with expected text taken from the code before the change.
  - Real PC, read-only: `orphans --min bad` and `orphans --home` print the same bytes as the base build. Their `--json` output has the same number of items (95 and 62).
  - Full suite, in parts: 617 top-level tests, 612 pass, 5 skip, 0 fail. `go test ./internal/...`, `gofmt`, `go vet` and `go vet -tags crashtest` pass.
- Known limits:
  - Notes about skipped drives and roots go to stderr only, as in text mode. The object has no `warnings` field.
  - A folder that fails to recycle does not change the exit code (0), as in text mode. Read `totals.failed`.
  - After an abort of `--clean`, `totals` is present with zeros. Check `error` first.
