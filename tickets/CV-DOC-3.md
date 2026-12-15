# CV-DOC-3 — Document the rules file

| Field | Value |
|---|---|
| **Key** | CV-DOC-3 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | docs, tests |
| **Status** | Done |
| **Source** | `clean_rules.go`, `rules.json` |
| **Depends on** | CV-DOC-1 |
| **Files** | `docs/rules.md`, `docs_rules_test.go` |

## Problem

**As a** user with a cache folder that CleanVibe does not know
**I want** to add my own rule in a user file
**Need to** `rules-file-format-doc-with-tested-examples`

## Summary

`docs/rules.md` explains every field of a rule, the three kinds (`dir`, `glob`, `walk`), `each`, `%VAR%` expansion, wildcards, `safe`, `admin`, `exes`, `min_age_hours`, how a user file at `%APPDATA%\CleanVibe\rules.json` is merged, and the errors the loader gives. The JSON examples in the doc are fenced as `json rules` (must load) or `json invalid` (must be refused). A test reads the doc and runs each block through `clParseRules`, so the doc cannot drift from the loader.

## Acceptance criteria

- [x] **AC1** Given each `json rules` block in `docs/rules.md`, when `clParseRules` reads it, then it returns no error.
- [x] **AC2** (failure case) Given each `json invalid` block, when `clParseRules` reads it, then it returns an error.
- [x] **AC3** Given the doc, then it lists every field of `clRule` and every kind the loader accepts.
- [x] **AC4** Given the doc has no example block, when the test runs, then the test fails (the test must not pass on an empty doc).
- [x] **AC-T** `go test ./...` passes with the new test.

## Out of scope

- New rule fields or kinds.
- Strict JSON checks (the loader ignores unknown fields; the doc says so).

## Implementation notes (fill in after the work)

- What changed: `docs/rules.md`, `docs_rules_test.go`.
- How it was verified: the test, plus a manual read against `clParseRules`, `clMerge` and `units`.
- Known limits: the test checks the format, not that a path exists.
