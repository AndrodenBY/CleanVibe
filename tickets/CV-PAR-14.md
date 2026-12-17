# CV-PAR-14 — Record the commit SHA in the ledger when `par done` commits

| Field | Value |
|---|---|
| **Key** | CV-PAR-14 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, safety |
| **Status** | Done |
| **Source** | Design discussion (2026-12-16): `par check` needs the commit SHA in the ledger field `approved`, but nothing writes it. The merge step stalls after `par done`. |
| **Depends on** | CV-PAR-12 (`done.ps1`), CV-PAR-2 (ledger, `plan -Note`) |
| **Files** | `scripts/par/done.ps1`, `docs/parallel-work/done.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** `par done` to record its commit in the ledger
**Need to** `par-done-ledger-sha`

## Summary

After a successful commit, `par done` runs `plan -Note <ticket> approved <sha>` and `plan -Note <ticket> state ready`. A failed gate changes nothing.

## Acceptance criteria

- [x] **AC1** Given a successful `par done`, when it ends, then the ledger entry has `approved = <sha of the new commit>` and `state = ready`.
- [x] **AC2** (failure case) Given a failed gate, when `par done` ends, then the ledger is not changed.
- [x] **AC3** (failure case) Given a damaged ledger, when `par done` commits, then the commit stays, the command prints a clear error and exits non-zero.
- [x] **AC4** Given a commit made by `par done`, when `par check <ticket>` runs, then its commits step passes with no manual ledger edit.
- [x] **AC-T** `scripts/par/done.ps1 -SelfTest` covers AC1 to AC3 in a temporary repo. It never touches the real repo or ledger.

## Out of scope

- Merging and pushing.

## Implementation notes (fill in after the work)

- What changed: `done.ps1` records the full SHA in the ledger field `approved` (appended, comma separated) and sets `state = ready` after a successful commit. It uses `Read-Ledger` and `Write-Ledger` from `common.ps1` and writes to the main checkout's `.par/state.json` (new `-LedgerPath` parameter for tests). A damaged ledger prints `LEDGER ERROR`, keeps the commit, leaves the file alone and exits 1. `docs/parallel-work/done.md` has a new ledger section and updated exit codes.
- Deviation: the ticket says to run `plan -Note ... approved <sha>`. `plan.ps1` rejects the field `approved` and is not in `Files`, so `done.ps1` writes the entry directly. Same result. Allowing `approved` in `plan -Note` would be a separate ticket.
- How it was verified: `pwsh scripts/par/done.ps1 -SelfTest` passes (new checks for AC1, AC2, AC3, AC4 with the real `verify.ps1 -ScopeOnly`). `verify.ps1 -SelfTest` passes. The self-test uses a temp repo and a temp ledger.
- Known limits: the scripts need PowerShell 7 (`pwsh`). Windows PowerShell 5.1 fails to parse `done.ps1` (no BOM, em dash), as before this change.
