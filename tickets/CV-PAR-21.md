# CV-PAR-21 — Keep commit titles correct in PowerShell 5.1 and use one ledger from every worktree

| Field | Value |
|---|---|
| **Key** | CV-PAR-21 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | par, ledger, encoding |
| **Status** | Done |
| **Source** | Commit of CV-SCAN-6 and CV-MOVE-24, 2026-12-24 |
| **Depends on** | none |
| **Files** | `scripts/par/common.ps1`, `scripts/par/done.ps1`, `scripts/par/next.ps1`, `scripts/par/plan.ps1`, `scripts/par/verify.ps1`, `scripts/par/merge.ps1`, `docs/parallel-work.md` |
| **Wave** | 6 |

## Problem

**As the** owner who commits tickets with `par done`
**I want** a correct commit title and one shared ledger
**Need to** `fix-par-encoding-and-ledger`

## Summary

1. **Broken titles.** `Get-Content -Raw` without an encoding reads a UTF-8 file without BOM as ANSI in Windows PowerShell 5.1. The dash in the ticket heading becomes three characters. The title pattern then matches the hyphen before the number, and the commit title becomes `24 <broken dash> Add ...`. Six commits have such a title.
2. **Wrong ledger.** `Get-LedgerPath` returned the root of the current worktree. `plan -Note` from a worktree wrote a ledger there, but `par done` reads the ledger of the main checkout and refused the commit. `par check` and `par merge` had the same default.

## Acceptance criteria

- [x] **AC1** (failure case) Given a ticket in UTF-8 without BOM with a dash in the heading, when `par done` runs in Windows PowerShell 5.1, then the commit title is `[CV-KEY-n]: <title>` with no broken characters.
- [x] **AC2** (failure case) Given a worktree, when `plan -Note` runs there without `-LedgerPath`, then it writes the ledger of the main checkout and creates no `.par` folder in the worktree.
- [x] **AC3** Given a worktree, when `par check` or `par merge` finds its default ledger, then it uses the ledger of the main checkout.
- [x] **AC-T** The self-tests of `done.ps1` and `plan.ps1` cover AC1 and AC2, and fail on the old code. All `par` self-tests pass in PowerShell 7 and 5.1.

## Out of scope

- Rewriting the earlier commits with a broken title.

## Implementation notes

- `Get-LedgerPath` finds the main checkout with `git rev-parse --git-common-dir`. `plan`, `name`, `check` and `merge` use it. The other commands already used the main checkout.
- `Read-Ticket`, `Read-Ledger`, `done.ps1` and `next.ps1` read with `-Encoding UTF8`.
- The old `done.ps1` self-test did not find bug 1, because `Set-Content` in 5.1 wrote its fixture as ANSI too. The fixture is now UTF-8 without BOM.
- Verified: on the old code the new checks fail (5.1: `AC1 message` and the dry-run title. Both shells: the two `PAR-21` ledger checks). With the fix, the self-tests of `par.ps1` and all 12 commands that have one pass in PowerShell 7 and 5.1. For AC3, `Get-LedgerPath` from a worktree returned the ledger of the main checkout in both shells.
- Seen on 2026-12-24: two `par done` runs for one ticket at the same time. The first run committed. The second run passed all gates and then printed `git commit failed (exit 1)`, because nothing was left to commit. This is the likely cause of P2 that CV-PAR-20 could not reproduce. Not changed here.
