# CV-PAR-4 — Clean up finished worktrees and branches safely

| Field | Value |
|---|---|
| **Key** | CV-PAR-4 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling, safety |
| **Status** | Done |
| **Source** | User request: clean up unused worktrees after sessions finish. At the time of writing the repo had 19 worktrees and 12 `claude/*` branches. |
| **Depends on** | CV-PAR-1 (dispatcher, `common.ps1`) |
| **Files** | `scripts/par/clean.ps1` (new), `docs/parallel-work/clean.md` (new) |

## Problem

**As a** developer who runs many sessions
**I want** one command that removes worktrees and branches that are finished, and never removes work that is not
**Need to** `par-clean-worktrees`

## Summary

`par.ps1 clean` lists every worktree from `git worktree list --porcelain` except the main checkout. For each, it decides one of:
- **REMOVE:** the branch is merged into `main` (`git merge-base --is-ancestor`), and the tree has no uncommitted or untracked files, and no process has the folder as its working directory.
- **KEEP, unmerged:** the branch has commits that are not in `main`.
- **KEEP, dirty:** the tree has changes.
- **KEEP, unknown:** the state cannot be read (for example the folder is missing: then only `git worktree prune` applies).
The default is a dry run that prints the table. `-Apply` removes only the REMOVE rows with `git worktree remove` (never `--force`) and `git branch -d` (never `-D`). It also runs `git worktree prune`. It never touches `main`, never pushes, and never deletes remote branches.
Out of scope: deleting session records in the app, and unmerged work (the user decides on it, the table shows it).

## Acceptance criteria

- [ ] **AC1** Given a worktree whose branch is merged and clean, when `clean` runs without `-Apply`, then it is listed as REMOVE and nothing is deleted.
- [ ] **AC2** Given the same worktree, when `clean -Apply` runs, then the worktree folder and the branch are gone and `git worktree list` no longer shows it.
- [ ] **AC3** (failure case) Given a worktree with an unmerged commit, when `clean -Apply` runs, then it is KEEP, unmerged, and the branch and folder are intact.
- [ ] **AC4** (failure case) Given a merged worktree with an untracked file, when `clean -Apply` runs, then it is KEEP, dirty, and nothing is deleted.
- [ ] **AC5** (failure case) Given a worktree folder that was deleted by hand, when `clean -Apply` runs, then `git worktree prune` removes the stale entry and the branch is deleted only if it is merged.
- [ ] **AC6** Given the main checkout and the current branch, when `clean -Apply` runs, then neither is ever listed as REMOVE.
- [ ] **AC7** Given a worktree in the ledger with state `working`, when `clean -Apply` runs, then it is KEEP even if it looks merged.
- [ ] **AC-T** The self-test builds a temporary repo with worktrees for AC1 to AC7 (and no network) and proves each row and the final state.

## Out of scope

- Archiving or deleting sessions in the app.
- Removing tags, stashes or remote branches.

## Implementation notes (fill in after the work)

- What changed: `scripts/par/clean.ps1` (dry run by default, `-Apply`, `-SelfTest`, `-MainBranch`, `-Root`) and `docs/parallel-work/clean.md`. The ledger is read from the main checkout and from the current repo root. A damaged ledger makes `-Apply` refuse. Each REMOVE row is checked again just before the change.
- How it was verified: `powershell -File scripts/par/clean.ps1 -SelfTest` builds a temp repo for AC1 to AC7 and passes. First dry run on the real repo (no `-Apply`), reading the table only. gofmt, go vet and `go test -short ./...` run at the end.
- Known limits: "merged" means reachable from `main`. A squash-merged branch looks unmerged, so it stays and is listed for the user. A fresh worktree with no commit and no file looks merged and clean, so only the ledger protects a live session there. The script does not read the working directory of other processes. Detached worktrees are always KEEP, unknown. `par.ps1 -SelfTest` is the dispatcher's own test: run the clean test as `scripts/par/clean.ps1 -SelfTest`.
