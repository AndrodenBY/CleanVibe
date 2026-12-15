# CV-CLEAN-10 — Add the rules command to list and check rules

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-10 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | cli, rules, validation, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` (rules are data, CleanerML checks) |
| **Depends on** | CV-CLEAN-2 |
| **Files** | `clean_rulescmd.go`, `clean_rulescmd_test.go`, `main.go` (one case and usage only) |

## Problem

**As a** user who writes extra rules in `%APPDATA%\CleanVibe\rules.json`
**I want** to list all rules and to check my file with clear error messages
**Need to** `rules-list-and-validate`

## Summary

`cleanvibe rules` lists the built-in rules and the user rules. Each line shows id, kind, safe or unsafe, `admin` when the rule needs admin, where the rule comes from (`built-in`, `user`, `user, replaces built-in`) and the name. It also checks the user file and prints each problem. `--check <file>` checks one file only, and fails with exit code 1 when it has errors. `--json` prints the list as JSON. A problem names the line and column for bad JSON, or the rule number and id for bad content. All problems are listed, not only the first. An unknown field is a warning (probably a typo). `clean` and `scan` are not changed.

## Acceptance criteria

- [x] **AC1** Given the built-in rules and a valid user file, when `rules` runs, then both are listed with their source, and admin rules are marked.
- [x] **AC2** Given a user rule with the id of a built-in rule, when `rules` runs, then the line says `user, replaces built-in` and the id is listed once.
- [x] **AC3** (failure case) Given a user file with malformed JSON, when `rules` runs, then the message has the line and column, the file is reported as ignored, and the built-in rules are still listed.
- [x] **AC4** (failure case) Given two rules with the same id, when the file is checked, then the message names the id and both rule numbers.
- [x] **AC5** (failure case) Given a rule with an unknown kind, when the file is checked, then the message names the id, the bad value and the allowed kinds.
- [x] **AC6** (failure case) Given a rule with no id, no name or no paths, when the file is checked, then each problem is listed with the rule number.
- [x] **AC7** Given a rule with an unknown field, when the file is checked, then it is a warning and the check passes.
- [x] **AC8** (failure case) Given a file that is not a list, or a field with the wrong type, when the file is checked, then the message says so with the line.
- [x] **AC9** Given `--check` with a valid file, when it runs, then it prints `ok` and the rule count and returns no error. With a bad file it returns an error.
- [x] **AC10** (failure case) Given `--check` with a missing file or no file name, when it runs, then it returns a clear error.
- [x] **AC11** Given `--json`, when `rules` runs, then stdout is valid JSON with the rules.
- [x] **AC-T** Tests cover AC1–AC11 (`go test ./...` passes).

## Out of scope

- Checking that the paths exist.
- Editing rules.

## Implementation notes (fill in after the work)

- What changed: `clean_rulescmd.go` (`clCheckRules` collects all problems with line, column, rule number and id; `rulesWith` lists or checks); `rules` case and usage in `main.go`.
- How it was verified: `TestRulesCmd` (temp files only), `go test ./...`.
- Known limits: a content problem names the rule number and id, not the line (the JSON decoder gives no line for it). `clParseRules` (used by `clean`) is unchanged and stops at the first problem.
