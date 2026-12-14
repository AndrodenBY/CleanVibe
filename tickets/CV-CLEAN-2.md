# CV-CLEAN-2 — Load cleaner rules from an embedded rules.json

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-2 |
| **Type** | Story |
| **Priority** | High |
| **Component** | clean |
| **Labels** | rules, cli, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` section 4.1 |
| **Depends on** | CV-CLEAN-1 |
| **Files** | `rules.json`, `clean_rules.go`, `clean_rules_test.go`, `clean.go` |

## Problem

**As a** user with many apps
**I want** the cleaner to know each app's cache folders from a data file
**Need to** `cleaner-rules-embedded-json`

## Summary

The known paths move out of Go code into `rules.json`, embedded with `go:embed`. The rules are written fresh for CleanVibe, not copied from BleachBit.
A rule has: `id`, `name`, `paths` (with `%VAR%` expansion), optional `each` (sub folders added to every path), `kind` (`dir` = contents of a folder, `glob` = each match is deleted with its content, `walk` = files below a folder, folders stay), `safe`, `admin`, `exes` (process names), `min_age_hours`. A path with `*` is expanded with `filepath.Glob`, so one rule covers many browser profiles. A path with an unset variable is dropped. An optional `%APPDATA%\CleanVibe\rules.json` adds rules or replaces a rule with the same `id`. A bad rule (unknown kind, empty id) is rejected with a message.
Default `clean` runs only `safe` rules. `--all` also runs rules that are not safe and the "detected" folders.

## Acceptance criteria

- [x] **AC1** Given the embedded `rules.json`, when it is loaded, then every rule has an id, a name, a known kind and at least one path, and ids are unique.
- [x] **AC2** Given the path `%FOO%\a` and `FOO=C:\x`, when it is expanded, then the result is `C:\x\a`. Given `FOO` unset, then the path is dropped.
- [x] **AC3** Given a `dir` rule with `*` in a path and two matching temp folders, when the rule is expanded, then it gives both folders.
- [x] **AC4** Given a user rules file with the id of an embedded rule, when rules load, then the user rule replaces the embedded one. A new id is added.
- [x] **AC5** (failure case) Given a rules file with an unknown kind or invalid JSON, when rules load, then the load returns an error that names the rule. The embedded rules still work and `clean` prints a warning for the user file.
- [x] **AC6** Given default flags, when `clean` runs, then rules with `safe: false` are not run. With `--all` they run.
- [x] **AC-T** Tests in `clean_rules_test.go` cover AC1–AC6 (`go test ./...` passes).

## Out of scope

- Regex filters, registry actions, `process` actions.

## Implementation notes (fill in after the work)

- What changed: rules.json embedded (clean_rules.go): 30 rules, kinds dir/glob/walk, each (sub folders x paths), %VAR% expander, Glob for profiles, user file %APPDATA%\\CleanVibe\\rules.json merged by id, bad user file is a warning. Default clean runs only safe rules, --all adds not-safe rules and detected folders.
- How it was verified: TestEmbeddedRulesValid, TestExpand, TestUnitsGlobAndEach, TestUserRulesMerge, TestUserRulesFileBadIsWarning.
- Known limits: No regex filters. Rules written fresh, not copied from BleachBit. Kind walk has no rule yet (supported, tested in TestWalkModeKeepsFolders).
