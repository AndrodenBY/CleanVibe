# CV-PAR-8 — Remove merged branches that have no worktree

| Field | Value |
|---|---|
| **Key** | CV-PAR-8 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | process, powershell, tooling, safety |
| **Status** | Done |
| **Source** | User request: treat branches like worktrees. After the wave-4 clean-up, 38 merged `claude/*` branches stayed because `par clean` only looks at worktrees. |
| **Depends on** | CV-PAR-4 (`clean.ps1`), CV-PAR-5 (`Get-BranchInfo`), CV-PAR-7 (`clean.ps1` uses `Get-BranchInfo`) |
| **Files** | `scripts/par/clean.ps1`, `docs/parallel-work/clean.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** `par clean` to also remove local branches that are merged and no longer needed
**Need to** `par-clean-merged-branches`

## Summary

Today `par clean` removes a branch only together with its worktree. Branches whose worktree is already gone stay forever. Add a second table to `par clean`: every local branch except `main` that has no worktree. A branch is REMOVE when all of these hold: it is fully merged into `main` (`git merge-base --is-ancestor`), no worktree has it checked out, and no ledger entry in state `planned`, `running` or `approved` names it. Removal uses `git branch -d`, never `-D`. The command is a dry run unless `-Apply` is given. Scope: local branches only. Remote branches, tags and `main` are out of scope.

## Acceptance criteria

- [x] **AC1** Given a merged local branch with no worktree and no active ledger entry, when `par clean` runs without `-Apply`, then the branch is listed as REMOVE and nothing is deleted.
- [x] **AC2** Given the same branch, when `par clean -Apply` runs, then the branch is deleted with `git branch -d` and the output says so.
- [x] **AC3** (failure case) Given a branch with commits that are not in `main`, when `par clean -Apply` runs, then it is listed as KEEP, unmerged and is not deleted.
- [x] **AC4** (failure case) Given a merged branch that a worktree has checked out, or that an active ledger entry names, when `par clean -Apply` runs, then it is KEEP and not deleted. The reason is shown.
- [x] **AC5** Given `main`, the current branch, or a branch the user lists in `-Keep`, when `par clean -Apply` runs, then it is never deleted.
- [x] **AC6** (failure case) Given a damaged ledger, when `par clean -Apply` runs, then no branch is deleted and the exit code is non-zero.
- [x] **AC7** Given `docs/parallel-work/clean.md`, when read, then it describes the branch table, the REMOVE rules and the `-Keep` option.
- [x] **AC-T** `scripts/par/clean.ps1 -SelfTest` covers AC1 to AC6 in a temporary git repo and temporary ledger. It never touches the real repo, real branches or the real `.par/`.

## Out of scope

- Deleting remote branches or tags.
- Deleting sessions. `CV-PAR-9` covers that.
- Branch naming. `CV-PAR-5` covers that.

## Implementation notes (fill in after the work)

- What changed: `clean.ps1` has a second table (`Get-BranchRows`), a `-Keep` option and a `git branch -d` step at the end of `-Apply`. `Get-WorkingSet` also returns `Active` (ledger states planned, running, approved, working). `clean.md` describes the table, the REMOVE rules and `-Keep`.
- How it was verified: `clean.ps1 -SelfTest` (new PAR-8 checks for AC1 to AC6) and `par.ps1 -SelfTest` pass. Dry run on the real repo only. gofmt, go vet and go test -short pass.
- Known limits: a squash-merged branch looks unmerged and stays KEEP. A branch checked out in a worktree is decided by the worktree table. The ledger uses state `working` today, so the branch rule counts `working` too.
