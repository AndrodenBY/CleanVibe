# CV-DOC-6 — Update README, usage text and guide for the December features

| Field | Value |
|---|---|
| **Key** | CV-DOC-6 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | docs |
| **Status** | Done |
| **Source** | Feature review of 2026-12-22: `docs/guide/04-improvements.md` still proposes `move --dry-run` and `corral --heal`, which exist. docs/audit-2026-12-18.md section 4 item 6 |
| **Depends on** | CV-CLEAN-18, CV-ORPH-9, CV-MOVE-25, CV-APPS-16, CV-SCAN-6, CV-CLEAN-19, CV-CLEAN-20, CV-MOVE-26, CV-SCAN-7, CV-ORPH-10, CV-CORRAL-5, CV-APPS-17 |
| **Files** | main.go, README.md, docs/move.md, docs/corral.md, docs/rules.md, docs/guide/01-architecture.md, docs/guide/02-abilities.md, docs/guide/03-plans.md, docs/guide/04-improvements.md, docs/guide/05-known-problems.md, docs/guide/README.md |
| **Wave** | 8 |

## Problem

**As a** reader of the docs or of the usage text
**I want** every flag and claim to match the program
**Need to** `sync-docs-with-code`

## Summary

The feature tickets of waves 4 to 7 do not touch shared docs, so that parallel sessions do not edit the same files. This ticket documents all of them at once, after the merge. It also removes old statements.

## Acceptance criteria

- [x] **AC1** Given each flag and command from waves 4 to 7, when the usage text, `README.md` and `docs/guide/02-abilities.md` are read, then each one is described with its dry-run behaviour.
- [x] **AC2** Given the number of built-in rules, when any doc states it, then it equals the number that `cleanvibe rules` prints.
- [x] **AC3** Given `docs/guide/04-improvements.md`, when it is read, then finished proposals are marked with their ticket.
- [x] **AC4** Given `README.md`, when it states what the deny list protects, then the text matches the code (audit C3). `docs/guide/01-architecture.md` describes `internal/` (audit A6).
- [x] **AC5** Given `docs/move.md`, when it lists the journal states, then the new undo states are explained.
- [x] **AC6** (failure case) Given a ticket of waves 4 to 7 that is not merged, when this ticket runs, then its feature is not documented as available.
- [x] **AC-T** `go test ./...` passes, including `docs_rules_test.go`. Each documented example command was run as a dry run or a read-only command.

## Out of scope

- Any behaviour change in the code.

## Implementation notes (fill in after the work)

- What changed:
  - `main.go`: only the usage text. New: `scan --details --only --skip`, `clean --only --skip`, `apps --recent` and `--on-c`, `orphans --json --include-userdata --allow-offline-roots`, `--json` of `move`, `undo`, `doctor` and `corral`, `version`. It says which commands act without `--yes`.
  - `README.md`: sections for `report` and `corral`, all flags, the deny list as the code applies it (folder only, whole tree, not covered), 35 rules.
  - `docs/move.md`: undo steps `undoing` and `restored`, crash during an undo, junction check, leftover backup check, JSON output, the full list of commands that take the lock. A `\\?\` target is refused (audit M12).
  - `docs/corral.md`: JSON output, journal read errors, undo check of a staged corral (audit M7).
  - `docs/rules.md`: protected folders, `--only` and `--skip`, the present `--on-reboot` permission check.
  - `docs/guide/`: 01 describes `internal/` and the parallel dry walks, 02 lists every flag, 04 marks finished proposals with their ticket, 05 and the index have the present state.
- How it was verified:
  - Each claim was compared with the flag code of its command.
  - These ran read-only or as dry runs: `scan`, `clean`, `apps`, `inspect`, `orphans`, `report`, `rules`, `doctor`, `version`, with the documented flags. `move --dry-run`, `corral --cluster`, `undo` and `corral --heal` / `--undo` ran on temp folders or on an empty journal with `CLEANVIBE_HOME` set.
  - `cleanvibe rules` prints 35 rules.
  - Full suite in parts: 624 tests pass, 5 skip, 0 fail. `go test ./internal/...`, `gofmt -l`, `go vet ./...`, `go vet -tags crashtest ./...` and `staticcheck` pass.
- Known limits:
  - `docs/guide/03-plans.md` describes the state of 2026-12-17. Only its rule count was corrected (31 to 35). The user approved this file, and it was then added to `Files`.
  - No real move, undo, heal or `--yes` ran. The text about crash recovery, `--resolve` and `--on-reboot` comes from the code, its tests and the ticket notes.
  - The copy path of `move --dry-run` (another drive) did not run, because the machine has one drive.
  - `docs/testing.md` and `docs/known-problems.md` still have old statements. They are not in `Files`.
