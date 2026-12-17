# CV-PAR-19 — Failed-gate hand-back rule

| Field | Value |
|---|---|
| **Key** | CV-PAR-19 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | process, docs |
| **Status** | Done |
| **Source** | Design discussion (2026-12-16): a failed gate has no defined path back to the writer session. |
| **Depends on** | CV-PAR-15 (`rounds`), CV-PAR-17 (`tick`) |
| **Files** | `docs/parallel-work.md`, `docs/parallel-work/handback.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** a fixed rule for a failed gate
**Need to** `par-gate-handback`

## Summary

New rule 7 in `docs/parallel-work.md`. When `check`, `merge` or `par done` fails, the coordinator sets `state failed`, raises `rounds` by 1, and sends the failing output to the writer with `SendMessage` (fixed text in `handback.md`). The writer fixes its files in its own worktree and runs `par done` again. After 2 rounds the ticket becomes ASK and the user decides. If the writer session is gone, a new session starts on the same branch with the same ticket.

## Acceptance criteria

- [x] **AC1** Given `docs/parallel-work/handback.md`, when read, then it holds the message text, the 2-round limit, the ASK step and the case of a deleted writer session.
- [x] **AC2** Given `docs/parallel-work.md`, when read, then rule 7 links to `handback.md`, and the writer brief and brief checklist have the new last line ("run `par done <ticket> -Approved` when the ACs are met").
- [x] **AC3** Given the docs, when read, then they say a writer never commits except through `par done`.

## Out of scope

- Script changes. CV-PAR-17 reads `state` and `rounds`.

## Implementation notes (fill in after the work)

- What changed: new `docs/parallel-work/handback.md` (steps, message text, 2-round limit, ASK step, deleted writer session). Rule 7 added to `docs/parallel-work.md` (heading now "seven rules"), with a link to handback.md. Brief checklist has a new last-line item. The writer brief already ended with the `par done -Approved` line (from CV-PAR-12), so I left it.
- How it was verified: read both docs against AC1 to AC3. `go test -short ./...` run (see report).
- Known limits: ledger commands use `plan -Note <ticket> state|rounds`. CV-PAR-15 (`rounds`) and CV-PAR-17 (`tick`) are not merged yet, so those names come from their tickets.
