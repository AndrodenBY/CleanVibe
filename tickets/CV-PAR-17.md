# CV-PAR-17 — `par tick`: one read-only command per coordinator loop step

| Field | Value |
|---|---|
| **Key** | CV-PAR-17 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling |
| **Status** | Done |
| **Source** | Design discussion (2026-12-16): the coordinator must run six commands in the right order and read each result. A `/loop` needs one step. |
| **Depends on** | CV-PAR-11 (`status`), CV-PAR-13 (`next`), CV-PAR-9 (`sessions`), CV-PAR-15 (`approval`, `rounds`) |
| **Files** | `scripts/par/tick.ps1`, `docs/parallel-work/tick.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** one command that tells the coordinator the next actions, in order
**Need to** `par-tick`

## Summary

`par tick [-Sessions <file>] [-Json]` runs `status`, `next` and `sessions` in read-only mode. It prints one ordered action list. Each line holds the exact call for the coordinator. Lines: `SEND <session> "<failure text>"`, `DONE <ticket>` (pass `-Approved` when an approval exists), `MERGE <ticket>`, `DELETE <ids>`, `CLEAN`, `START <brief>`, `ASK <reason>`. Order: hand-back of failed gates, done, merge, delete, clean, and start new sessions last.

## Acceptance criteria

- [x] **AC1** Given a ledger with a ready ticket, when `par tick` runs, then the list has a `MERGE` line for it.
- [x] **AC2** Given 2 free slots and 2 ready tickets, when `par tick` runs, then the list has 2 `START` lines with the briefs from `par next`.
- [x] **AC3** Given a ticket in state `failed` with `rounds` below 2, when `par tick` runs, then the list has a `SEND` line with the failure text.
- [x] **AC4** Given a ticket with `rounds` of 2 or more, when `par tick` runs, then the list has an `ASK` line.
- [x] **AC5** Given a merged branch with an idle session, when `par tick` runs, then `DELETE` comes before `CLEAN`.
- [x] **AC6** (failure case) Given a damaged ledger or sessions file, when `par tick` runs, then it prints no action line and exits non-zero.
- [x] **AC7** Given any input, when `par tick` runs, then it changes no branch, worktree, ledger, ticket or session.
- [x] **AC8** Given `docs/parallel-work/tick.md`, when read, then it holds the `/loop` prompt for the coordinator and the standing phrases the user says.
- [x] **AC-T** `scripts/par/tick.ps1 -SelfTest` covers AC1 to AC7 in a temporary repo.

## Out of scope

- Running any of the calls. Only the coordinator runs them.

## Implementation notes (fill in after the work)

- What changed: added `scripts/par/tick.ps1` (runs `status`, `next -Json`, `sessions` as sub-processes, reads the ledger, prints the ordered list SEND, ASK, DONE, MERGE, DELETE, CLEAN, START; `-Json`; exit 1 with no action line on a damaged ledger or sessions file or a sub-command failure) and `docs/parallel-work/tick.md` (lines, `/loop` prompt, standing phrases). Long lines are written with `[Console]::Out` so START briefs do not wrap. The dispatcher needs no entry: `scripts/par.ps1 tick` resolves the file by name.
- How it was verified: `scripts/par/tick.ps1 -SelfTest` passes (AC1 to AC7, order, `-Json`, damaged files) in a temporary repo and ledger. `gofmt -l .`, `go vet ./...` and `go test -short ./...` pass.
- Known limits: `DONE` comes only from a `par status` COMMIT row. A failure is counted only when the coordinator sets `rounds`. The `failure` ledger field is an assumption for CV-PAR-15 (a default text is used when it is missing). `ASK` is placed after `SEND` (the ticket does not fix its place).
