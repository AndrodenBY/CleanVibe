# CV-ORPH-10 — Add --json to orphans

| Field | Value |
|---|---|
| **Key** | CV-ORPH-10 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | orphans |
| **Labels** | cli, scripting |
| **Status** | To Do |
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

- [ ] **AC1** Given `orphans --json`, when it runs, then stdout holds one object with an `items` array. Each item has `score`, `level`, `evidence`, `class`, `bytes`, `path` and `reasons` (points and text).
- [ ] **AC2** Given `orphans --home --json`, when it runs, then each item has `path`, `bytes` and `class`.
- [ ] **AC3** Given `orphans --clean --json`, when it runs, then the object has `dry_run`, and each folder has its result and the skip reason.
- [ ] **AC4** Given no folder to report, when it runs, then `items` is `[]`, not `null`.
- [ ] **AC5** (failure case) Given a warning such as an offline root, when `--json` is set, then stdout stays valid JSON, and an abort still exits with the same code and changes nothing.
- [ ] **AC6** Given the command without `--json`, when it runs, then the text is the same as before.
- [ ] **AC-T** Tests cover AC1 to AC6 (`go test ./...` passes).

## Out of scope

- Any change to scores, levels or classes.
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
