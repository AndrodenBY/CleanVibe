# CV-DOC-5 — LICENSE and doc corrections

| Field | Value |
|---|---|
| **Key** | CV-DOC-5 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | docs, legal |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | decision D1 (decided 2026-12-17: Apache-2.0, copyright 2026 Andrei Arakhouski) |
| **Files** | new `LICENSE`, `README.md`, `docs/move.md`, `scripts/par/common.ps1` (Files parser: accept all-caps root file names) |
| **Wave** | 2 |

## Problem

**As a** maintainer who wants others to use the tool legally and read correct docs
**I want** a LICENSE file and docs that match the code
**Need to** `license-and-docs`

## Summary

The repo has no `LICENSE`. The user picks the license (decision D1). Write it with the user's name and the year. Add a short README note that the study reports covered GPL projects and no code was copied. Doc fixes (`docs/move.md:43` robocopy codes, `:81` hard links, registry text) land with the code ticket that changes the behaviour (CV-MOVE-11, -12, -9). This ticket carries only the LICENSE and the README note.

## Acceptance criteria

- [x] **AC1** Given the chosen license, then `LICENSE` has the full text and the correct holder and year.
- [x] **AC2** Given the README, then it names the license.
- [x] **AC3** (failure case) Given no decision from the user, then the ticket stays To Do and no file is added. (Held until D1 was decided.)
- [x] **AC-T** `docs_rules_test.go` still passes.

## Out of scope

- Legal review. Choosing the license for the user.

## Implementation notes (fill in after the work)

- What changed: D1 decided by the user: Apache-2.0, copyright 2026 Andrei Arakhouski. New `LICENSE` with the standard Apache-2.0 text. The holder and year fill the copyright line in its appendix. `README.md` has a new License section: license name, holder, and a note that the GPL tools in `reports/` gave ideas only and no code was copied. The "no license file yet" line in Limits is removed. `docs/move.md` is not changed (its fixes stay with CV-MOVE-9, -11, -12). `scripts/par/common.ps1` (added by the user's choice): the Files parser dropped backticked names with no '.' or '/', so `par done` refused `LICENSE`. It now also keeps all-caps names (`LICENSE`, `NOTICE`). Code names such as `registryApps` or `TestCleanT1_` are still dropped.
- How it was verified: `LICENSE` is a copy of the canonical apache.org text (md5 `3b83ef96387f14655fc854ddc3c6bd57` before the edit). A diff shows that only the copyright line changed. `docs_rules_test.go` passes. A direct `Read-Ticket` check on "new `LICENSE`, `apps.go` (`registryApps`), `case`, `TestCleanT1_`" gives `LICENSE,apps.go`. `scripts/par.ps1 -SelfTest` passes. `par done -DryRun` passes all gates.
- Known limits: Not a legal review. The parser check is not in `scripts/par.ps1 -SelfTest` yet, because CV-PAR-6 edits that file at the same time.
