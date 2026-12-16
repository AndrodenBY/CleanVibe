# CV-PAR-2 — Plan waves from ticket files and keep a session ledger

| Field | Value |
|---|---|
| **Key** | CV-PAR-2 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling |
| **Status** | To Do |
| **Source** | User request: be sure that sessions work in parallel only when safe |
| **Depends on** | CV-PAR-1 (dispatcher and `common.ps1`) |
| **Files** | `scripts/par/plan.ps1` (new), `docs/parallel-work/plan.md` (new) |

## Problem

**As a** developer who plans many tickets at once
**I want** a command that groups tickets into safe parallel waves and records every session
**Need to** `par-plan-and-ledger`

## Summary

`scripts/par.ps1 plan` reads `tickets/*.md` where `Status` is `To Do`. It reads the `Files` and `Depends on` fields. It prints waves: a ticket is in the earliest wave after all its dependencies, and two tickets share a wave only if their `Files` sets do not overlap. A wave has at most 4 tickets (option `-Max`). Extra tickets move to the next wave.
`scripts/par.ps1 ledger` shows `.par/state.json`. Each entry has ticket, session id, branch, worktree path and state (`planned`, `working`, `ready`, `merged`, `failed`). `par.ps1 note <ticket> <field> <value>` updates one entry, so an orchestrator or a person can record a session.
The script changes no ticket file and starts no session.
Out of scope: starting sessions, and any git change (CV-PAR-3 and 4).

## Acceptance criteria

- [ ] **AC1** Given two tickets with disjoint `Files`, when `plan` runs, then both are in the same wave.
- [ ] **AC2** Given two tickets that both list `move.go`, when `plan` runs, then they are in different waves.
- [ ] **AC3** Given ticket B with `Depends on: A`, when `plan` runs, then B is in a later wave than A. A dependency on a ticket that is already `Done` does not delay B.
- [ ] **AC4** Given 6 independent tickets and `-Max 4`, when `plan` runs, then wave 1 has 4 tickets and wave 2 has 2.
- [ ] **AC5** (failure case) Given a ticket with an empty or missing `Files` field, when `plan` runs, then it is listed as "not plannable" with the reason, and it is in no wave.
- [ ] **AC6** (failure case) Given a dependency cycle, when `plan` runs, then the script names the tickets in the cycle and exits non-zero.
- [ ] **AC7** Given `.par/state.json` is missing or damaged, when `ledger` runs, then the script says so and does not crash. `note` on a missing file creates it.
- [ ] **AC-T** A self-test (`par.ps1 -SelfTest`, same style as `test.ps1 -SelfTest`) covers AC1 to AC7 with fixture ticket files in a temporary folder.

## Out of scope

- Detecting overlap by directory or by function. Paths are compared as exact strings, and `*_test.go` style globs are expanded against the repo files.
- Updating ticket status.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits: the plan is only as good as the `Files` lists. CV-PAR-3 checks the real diff against them.
