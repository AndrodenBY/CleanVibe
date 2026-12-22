# CV-CLEAN-20 — Add clean --only and --skip to choose rules

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-20 |
| **Type** | Story |
| **Priority** | High |
| **Component** | clean |
| **Labels** | cli |
| **Status** | Done |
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

- [x] **AC1** Given `clean --only npm-cache`, when it runs, then only that rule is measured and shown.
- [x] **AC2** Given `clean --skip temp-user,chrome`, when it runs, then all other default rules are shown.
- [x] **AC3** Given `clean --only gradle-caches` without `--all`, when it runs, then it cleans nothing and prints that this rule needs `--all`.
- [x] **AC4** Given `scan --only npm-cache`, when it runs, then other rules and the detected search are not walked.
- [x] **AC5** Given both flags, when they name different rules, then `--skip` is applied after `--only`.
- [x] **AC6** (failure case) Given an unknown id, a missing value or an empty value, when the command runs with `--yes`, then it exits 2 with the bad id and deletes nothing.
- [x] **AC7** Given `--only` or `--skip`, when the running-app check, deny list, keep list, age filter and `--recycle` apply, then they work as before.
- [x] **AC-T** Tests cover AC1 to AC7 (`go test ./...` passes).

## Out of scope

- Groups of rules, patterns in ids and saved selections.
- The usage text in `main.go` and the documentation: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
  - `clean.go`: `clFlags` reads `--only` and `--skip`. The value is a comma-separated list. Spaces around an id are ignored. A repeated flag adds ids. Ids are case-sensitive.
  - `clean.go`: `checkIDs` refuses an unknown id with exit 2. `cleanCmd` now loads the rules and checks the ids before it takes the instance lock.
  - A not-safe rule (or `detected`) named in `--only` without `--all` is a skipped item with the reason "not safe, needs --all". The exit code is 0.
  - A rule that is left out keeps its folders. The Chromium rule and the detected search do not take them over. Without this, `clean --all --skip chrome` could clean the Chrome cache as a detected folder, without the running-app check of the rule.
  - `clean --recycle` stops with exit 2 when `--only` or `--skip` leaves out the detected folders. The reason is the same as for the existing check without `--all`: rules always delete permanently.
  - With `--only`, the line "N not-safe rules ... are not included" is not printed.
- How it was verified:
  - `clean_select_test.go` covers AC1 to AC7. The exit code tests run `clean --yes` in a child process with all rule folders in a temp sandbox.
  - The test for left-out folders fails when that protection is removed from `clean.go`.
  - The built binary ran dry on a real machine: `clean --only npm-cache`, `clean --only gradle-caches`, `clean --skip temp-user,chrome`, `scan --only npm-cache`, `--only ""`. PowerShell passes `--only a,b` as one value.
  - `gofmt -l`, `go vet ./...`, `go vet -tags crashtest ./...` and the full test suite (in three parts) pass.
- Known limits:
  - The selection works per rule, not per app. `--skip discord` leaves the folders of that rule alone, but the Chromium rule can still clean a Discord cache folder that the `discord` rule does not list.
  - A user rule with a comma in its id, or an id that starts with `--`, cannot be selected. A user rule with the id `detected` is selected together with the detected folders.
  - When the user rules file is invalid, its ids are unknown and the command stops with exit 2.
