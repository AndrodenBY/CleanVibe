# CV-PAR-18 — `par resume`: state summary for a coordinator handoff

| Field | Value |
|---|---|
| **Key** | CV-PAR-18 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | process, powershell |
| **Status** | Done |
| **Source** | Design discussion (2026-12-16): a long coordinator session runs out of context. A new one needs the state fast. |
| **Depends on** | CV-PAR-17 (`tick`), CV-PAR-15 (`approval`, `rounds`) |
| **Files** | `scripts/par/resume.ps1`, `docs/parallel-work/resume.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** one page that gives a fresh coordinator the full state
**Need to** `par-resume`

## Summary

`par resume` prints one page: the waves and approvals, a ledger table (ticket, branch, session, state, rounds), open ASK items, the last `par tick` list, and the sentence to paste into a fresh coordinator after `/handoff`. The doc says to hand off after about 10 loop ticks. The command changes nothing.

## Acceptance criteria

- [x] **AC1** Given a ledger, when `par resume` runs, then the page lists every entry with state and rounds.
- [x] **AC2** Given an approval in the ledger, when `par resume` runs, then the page shows its wave and text.
- [x] **AC3** (failure case) Given a damaged ledger, when `par resume` runs, then it exits 1 with the reason and prints no table.
- [x] **AC4** Given any input, when `par resume` runs, then it changes no branch, worktree, ledger, ticket or session.
- [x] **AC-T** `scripts/par/resume.ps1 -SelfTest` covers AC1 to AC4 in a temporary repo.

## Out of scope

- Starting the new coordinator. The user runs `/handoff`.

## Implementation notes (fill in after the work)

- What changed: added scripts/par/resume.ps1 (page: waves, approvals, ledger table, ASK items, last tick list, paste sentence) and docs/parallel-work/resume.md (hand off after about 10 loop ticks).
- How it was verified: resume.ps1 -SelfTest passes (temp repo, ledger with approval, rounds, failed state, sessions file; covers AC1 to AC4). gofmt -l, go vet and go test -short pass.
- Known limits: waves come from the Wave field of the ticket files, not from the ledger. A damaged sessions file or a failing tick also gives exit 1 with no table. Not tested against the real CV-PAR-15 plan.ps1 (not merged).