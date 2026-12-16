# par clean: remove finished worktrees and branches

Command: `scripts/par.ps1 clean [-Apply] [-MainBranch main] [-Keep branch,branch]`

The default is a dry run. It prints a table and changes nothing.

## Decisions

| Decision | Meaning |
|---|---|
| `REMOVE` | The branch is merged into `main`. The tree has no uncommitted and no untracked files. The ledger does not say `working`. |
| `KEEP, unmerged` | The branch has commits that are not in `main`. |
| `KEEP, dirty` | The tree has uncommitted or untracked files. |
| `KEEP, working` | The ledger (`.par/state.json`) has this worktree or branch with state `working`. |
| `KEEP, current` | This is the worktree that you run the command from. |
| `KEEP, locked` | `git worktree lock` was used on it. |
| `KEEP, unknown` | The state cannot be read, or HEAD is detached. |
| `PRUNE, delete branch` | The folder was deleted by hand and the branch is merged. |
| `PRUNE, keep branch` | The folder was deleted by hand and the branch is not merged or is `working`. |

The main checkout is never listed.

## Branch table

A second table lists every local branch except `main`. It shows branches with and without a worktree. Only a branch without a worktree can be `REMOVE`.

| Decision | Meaning |
|---|---|
| `REMOVE` | The branch is merged into `main` (`git merge-base --is-ancestor`). No worktree has it checked out. No ledger entry in state `planned`, `running`, `approved` or `working` names it. It is not in `-Keep`. |
| `KEEP, unmerged` | The branch has commits that are not in `main`. |
| `KEEP, worktree` | A worktree has the branch checked out. The reason column shows the path. The worktree table decides about it. |
| `KEEP, ledger` | An active ledger entry names the branch. The reason column shows the state. |
| `KEEP, listed` | You named the branch in `-Keep`. |
| `KEEP, unknown` | The merge state cannot be read. |

`-Keep` takes branch names, for example `-Keep claude/old-a1b2c3,release`. A listed branch is never deleted.
`-Apply` runs `git branch -d` (never `-D`) for each `REMOVE` branch, after the worktree steps below. It builds the table again first, so a branch freed by a removed worktree is included. Local branches only: remote branches and tags are out of scope.

## What `-Apply` does

1. Reads each `REMOVE` row again. It skips the row if the state changed.
2. Runs `git worktree remove <path>` (never `--force`), then `git branch -d <branch>` (never `-D`).
3. Runs `git worktree prune`.
4. Runs `git branch -d` for the branches of `PRUNE, delete branch` rows, if they are still merged.
5. Builds the branch table again and runs `git branch -d` for each `REMOVE` branch.

## When a worktree cannot be removed

Windows refuses `git worktree remove` on a folder that a session holds ("Permission denied"). Then `-Apply`:

- keeps the branch. The branch table shows `KEEP, worktree` with the reason `worktree removal failed`, also if the branch is merged.
- puts back the worktree link. Git can unregister the worktree and delete the `.git` file of the folder before it fails. `-Apply` copies the link first and restores it after the failure, so the worktree stays in `git worktree list`.
- skips `git worktree prune` and the branch deletes of `PRUNE, delete branch` rows in this run, as a second guard. The next run does these steps.
- prints each failed path and branch, and exits with code 1.

To fix it: delete the session that owns the folder first (`par sessions` lists finished sessions). Then run `par clean -Apply` again.
It never forces the removal and never deletes the folder by hand.

It never pushes. It never deletes remote branches, tags or stashes.
If the ledger is damaged, `-Apply` removes no worktree and no branch and exits with code 2. The dry run still prints the table.
A failed git command is printed, counted, and gives exit code 1.

## Self-test

`powershell -File scripts/par/clean.ps1 -SelfTest`

It builds a temporary repo with worktrees for AC1 to AC7 (worktrees) and the branch table, runs the checks, and deletes the repo.
It uses no network and never touches the real repo. (`par.ps1 -SelfTest` is the dispatcher's own test.)

## Limits

- "Merged" means reachable from `main`. A squash-merged branch looks unmerged, so it stays in the table for you to decide.
- A new worktree that has no commit yet is at the `main` tip. It counts as merged, and it is clean until the session writes a file. A live session in such a worktree looks like `REMOVE` unless the ledger marks it `working`. Record every session in the ledger (rule 5), and read the table before `-Apply`.
- The script does not check which process uses a folder. Windows makes `git worktree remove` fail on a folder in use, and the script reports that failure.
- A folder that git could not remove may lose files before git fails. `par clean` restores only the link, not the files. Folders left by earlier runs are not repaired.
- `git worktree prune` runs on all stale entries of the repo, not only those in the table.
- `git branch -d` runs in the main checkout. It refuses a branch that is not merged into the branch checked out there.
