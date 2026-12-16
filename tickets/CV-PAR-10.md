# CV-PAR-10 — Keep a branch when its worktree could not be removed

| Field | Value |
|---|---|
| **Key** | CV-PAR-10 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling, safety |
| **Status** | Done |
| **Source** | First real `par clean -Apply` after CV-PAR-8 (2026-12-16). Four worktree removals failed with "Permission denied" (folders held by open sessions). The branch step still deleted their branches. |
| **Depends on** | CV-PAR-8 (branch table in `clean.ps1`) |
| **Files** | `scripts/par/clean.ps1`, `docs/parallel-work/clean.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** `par clean` to leave a branch alone when its worktree could not be removed
**Need to** `par-clean-keep-branch-on-failed-worktree`

## Summary

`par clean -Apply` removes worktrees first, then runs `git worktree prune`, then builds the branch table and deletes branches. When `git worktree remove` fails (for example "Permission denied" because a session holds the folder), the prune still unregisters the worktree. The branch table then sees a merged branch with no worktree and deletes it. The folder stays on disk with a broken `.git` link and no branch. For a merged branch no commit is lost, but the rule "a branch with a worktree is never removed" is broken, and the same path would be unsafe for a branch that is not fully merged. Fix: record every worktree path and branch whose removal failed, and treat those branches as KEEP (reason: worktree removal failed) in the branch table. Do not prune a worktree entry whose folder still exists. Scope: `clean.ps1` and its doc only.

## Acceptance criteria

- [x] **AC1** Given a merged, clean worktree whose removal fails, when `par clean -Apply` runs, then its branch is not deleted and the branch table shows KEEP with the reason "worktree removal failed".
- [x] **AC2** Given the same failure, when `par clean -Apply` runs, then the worktree stays registered in `git worktree list` and its folder is untouched by the prune.
- [x] **AC3** Given a worktree whose removal succeeds, when `par clean -Apply` runs, then the worktree and its merged branch are removed as before.
- [x] **AC4** (failure case) Given a worktree whose removal fails and whose branch has commits that are not in `main`, when `par clean -Apply` runs, then the branch is KEEP and no commit is lost.
- [x] **AC5** Given a failed removal, when `par clean -Apply` ends, then the exit code is non-zero and the output lists each failed path and branch.
- [x] **AC6** Given `docs/parallel-work/clean.md`, when read, then it describes the failed-removal rule and tells the user to delete the owning session first, then run `par clean -Apply` again.
- [x] **AC-T** `scripts/par/clean.ps1 -SelfTest` covers AC1 to AC5 in a temporary git repo and temporary ledger. It simulates a failed removal (for example a locked file). It never touches the real repo, real branches or the real `.par/`.

## Out of scope

- Deleting sessions. `CV-PAR-9` covers the list.
- Forcing removal of a locked folder (`-Force`, `Remove-Item`).
- Repairing folders left over from earlier runs.

## Implementation notes (fill in after the work)

- What changed: `clean.ps1` records each failed worktree removal (path, branch). It backs up the worktree link (`.git/worktrees/<id>` and the `.git` file) before `git worktree remove` and restores it on failure, because git on Windows unregisters the worktree even when it fails. After a failed removal it skips `git worktree prune`. The branch table shows KEEP, worktree with reason "worktree removal failed". The run lists failed paths and branches and exits 1. `clean.md` has a new section.
- How it was verified: `clean.ps1 -SelfTest` (held file simulates the failure, temp repo and ledger), `par.ps1 -SelfTest`, `go vet`, `go test -short`, `par clean` dry run only.
- Known limits: AC4 is covered by design (a failed branch is always KEEP, no delete runs) and by the "no commit lost" check. The test branch is merged, because only merged rows are removed. Files git deleted before it failed are not restored. The skipped prune delays cleanup of hand-deleted folders to the next run.
