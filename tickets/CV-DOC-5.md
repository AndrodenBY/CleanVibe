# CV-DOC-5 — LICENSE and doc corrections

| Field | Value |
|---|---|
| **Key** | CV-DOC-5 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | docs, legal |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | decision D1 |
| **Files** | new `LICENSE`, `README.md`, `docs/move.md` |

## Problem

**As a** maintainer who wants others to use the tool legally and read correct docs
**I want** a LICENSE file and docs that match the code
**Need to** `license-and-docs`

## Summary

The repo has no `LICENSE`. The user picks the license (decision D1). Write it with the user's name and the year. Add a short README note that the study reports covered GPL projects and no code was copied. Doc fixes (`docs/move.md:43` robocopy codes, `:81` hard links, registry text) land with the code ticket that changes the behaviour (CV-MOVE-11, -12, -9). This ticket carries only the LICENSE and the README note.

## Acceptance criteria

- [ ] **AC1** Given the chosen license, then `LICENSE` has the full text and the correct holder and year.
- [ ] **AC2** Given the README, then it names the license.
- [ ] **AC3** (failure case) Given no decision from the user, then the ticket stays To Do and no file is added.
- [ ] **AC-T** `docs_rules_test.go` still passes.

## Out of scope

- Legal review. Choosing the license for the user.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
