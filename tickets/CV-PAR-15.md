# CV-PAR-15 — Standing approval per wave in the ledger

| Field | Value |
|---|---|
| **Key** | CV-PAR-15 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, safety |
| **Status** | Done |
| **Source** | Design discussion (2026-12-16): the global rule says no commit without approval in the current turn. A coordinator loop cannot ask each time. |
| **Depends on** | CV-PAR-12 (`done.ps1`), CV-PAR-2 (`plan.ps1`, ledger), CV-PAR-14 (same file `done.ps1`) |
| **Files** | `scripts/par/plan.ps1`, `scripts/par/done.ps1`, `docs/parallel-work.md`, `docs/parallel-work/done.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** one recorded approval per wave that lets `par done` commit
**Need to** `par-wave-approval`

## Summary

Add the ledger fields `approval` (text) and `rounds` (number). The user says once in chat: "I approve `par done` auto-commit for wave N". The coordinator records the wave, the date and the user's exact words with `plan -Note <ticket> approval <text>` for each ticket of that wave. The coordinator passes `-Approved` only when the ledger holds an approval for the ticket's wave. The approval covers one wave. It never covers a merge into `main`.

## Acceptance criteria

- [x] **AC1** Given `plan -Note <ticket> approval <text>`, when it runs, then the field is stored and `plan -Ledger` prints it.
- [x] **AC2** (failure case) Given `plan -Note <ticket> rounds abc`, when it runs, then it refuses with exit 2 and changes nothing.
- [x] **AC3** (failure case) Given `par done <ticket> -Approved` and no `approval` in the ledger entry, when it runs, then it refuses, names the missing approval and commits nothing.
- [x] **AC4** (failure case) Given an approval for wave 2 and a ticket in wave 3, when `par done` runs, then it refuses.
- [x] **AC5** Given `docs/parallel-work.md` and `docs/parallel-work/done.md`, when read, then they state: one approval per wave, the exact sentence the user gives, and that a merge into `main` is excluded.
- [x] **AC-T** `plan.ps1 -SelfTest` and `done.ps1 -SelfTest` cover AC1 to AC4 with temporary repos and ledgers.

## Out of scope

- Changing the user's global rules.
- Approval for a merge into `main`.

## Implementation notes (fill in after the work)

- What changed: `plan -Note` accepts `approval` (text), `rounds` (whole number, else exit 2) and `failure` (text). `plan -Ledger` prints rounds, approval and failure. `par done` (not a dry run) refuses with exit 2 unless the ledger `approval` of the ticket says "wave N" and N equals the ticket `Wave`. It also refuses when the ledger is damaged. Docs state one approval per wave, the exact sentence, and no merge into `main`.
- How it was verified: `plan.ps1 -SelfTest` and `done.ps1 -SelfTest` pass (AC1 to AC4 with temp repos and ledgers). `gofmt -l .`, `go vet ./...`, `go test -short ./...` pass.
- Known limits: the "ledger write fails after the commit" case of CV-PAR-14 is no longer self-tested (a read-only file does not make `Move-Item -Force` fail). A damaged ledger now refuses before the commit. The wave match reads the first "wave N" in the text. `done.ps1` is the only caller that checks the approval. `approved` is still not allowed in `plan -Note`.
