# CV-CLEAN-20 — Add clean --only and --skip to choose rules

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-20 |
| **Type** | Story |
| **Priority** | High |
| **Component** | clean |
| **Labels** | cli |
| **Status** | To Do |
| **Source** | Feature review of 2026-12-22. `clFlags` has no way to select a rule |
| **Depends on** | CV-CLEAN-18 |
| **Files** | clean.go, clean_select_test.go |
| **Wave** | 5 |

## Problem

**As a** user who wants to clean one thing
**I want** to name the rules to run or to leave out
**Need to** `select-rules-by-id`

## Summary

`clean` runs all safe rules, or everything with `--all`. To leave out one rule, the user must write a rules file. Add `--only <id>[,<id>]` and `--skip <id>[,<id>]` to `scan` and `clean`. The ids are those that `cleanvibe rules` prints. The id `detected` stands for all detected folders.

`--only` must never make a run less safe. An `unsafe` rule named in `--only` still needs `--all`.

## Acceptance criteria

- [ ] **AC1** Given `clean --only npm-cache`, when it runs, then only that rule is measured and shown.
- [ ] **AC2** Given `clean --skip temp-user,chrome`, when it runs, then all other default rules are shown.
- [ ] **AC3** Given `clean --only gradle-caches` without `--all`, when it runs, then it cleans nothing and prints that this rule needs `--all`.
- [ ] **AC4** Given `scan --only npm-cache`, when it runs, then other rules and the detected search are not walked.
- [ ] **AC5** Given both flags, when they name different rules, then `--skip` is applied after `--only`.
- [ ] **AC6** (failure case) Given an unknown id, a missing value or an empty value, when the command runs with `--yes`, then it exits 2 with the bad id and deletes nothing.
- [ ] **AC7** Given `--only` or `--skip`, when the running-app check, deny list, keep list, age filter and `--recycle` apply, then they work as before.
- [ ] **AC-T** Tests cover AC1 to AC7 (`go test ./...` passes).

## Out of scope

- Groups of rules, patterns in ids and saved selections.
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
