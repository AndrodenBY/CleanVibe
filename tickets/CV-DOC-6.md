# CV-DOC-6 — Update README, usage text and guide for the December features

| Field | Value |
|---|---|
| **Key** | CV-DOC-6 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | docs |
| **Status** | To Do |
| **Source** | Feature review of 2026-12-22: `docs/guide/04-improvements.md` still proposes `move --dry-run` and `corral --heal`, which exist. docs/audit-2026-12-18.md section 4 item 6 |
| **Depends on** | CV-CLEAN-18, CV-ORPH-9, CV-MOVE-25, CV-APPS-16, CV-SCAN-6, CV-CLEAN-19, CV-CLEAN-20, CV-MOVE-26, CV-SCAN-7, CV-ORPH-10, CV-CORRAL-5, CV-APPS-17 |
| **Files** | main.go, README.md, docs/move.md, docs/corral.md, docs/rules.md, docs/guide/01-architecture.md, docs/guide/02-abilities.md, docs/guide/04-improvements.md, docs/guide/05-known-problems.md, docs/guide/README.md |
| **Wave** | 8 |

## Problem

**As a** reader of the docs or of the usage text
**I want** every flag and claim to match the program
**Need to** `sync-docs-with-code`

## Summary

The feature tickets of waves 4 to 7 do not touch shared docs, so that parallel sessions do not edit the same files. This ticket documents all of them at once, after the merge. It also removes old statements.

## Acceptance criteria

- [ ] **AC1** Given each flag and command from waves 4 to 7, when the usage text, `README.md` and `docs/guide/02-abilities.md` are read, then each one is described with its dry-run behaviour.
- [ ] **AC2** Given the number of built-in rules, when any doc states it, then it equals the number that `cleanvibe rules` prints.
- [ ] **AC3** Given `docs/guide/04-improvements.md`, when it is read, then finished proposals are marked with their ticket.
- [ ] **AC4** Given `README.md`, when it states what the deny list protects, then the text matches the code (audit C3). `docs/guide/01-architecture.md` describes `internal/` (audit A6).
- [ ] **AC5** Given `docs/move.md`, when it lists the journal states, then the new undo states are explained.
- [ ] **AC6** (failure case) Given a ticket of waves 4 to 7 that is not merged, when this ticket runs, then its feature is not documented as available.
- [ ] **AC-T** `go test ./...` passes, including `docs_rules_test.go`. Each documented example command was run as a dry run or a read-only command.

## Out of scope

- Any behaviour change in the code.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
