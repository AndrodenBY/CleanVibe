# par sessions: list finished sessions to delete

Command: `scripts/par.ps1 sessions [-MainBranch main]`

The command only lists. A script cannot delete a session. Only the app's session tools can, and the user approves each delete with an approval card. The command changes no branch, no worktree, no ledger and no ticket file.

## The rule

1. The coordinator records every session with `plan -Note <ticket> session <id>` (and `branch`, `worktree`, `state`).
2. After each merge, the coordinator runs `par sessions`.
3. The coordinator shows the list to the user.
4. The coordinator deletes the DELETE sessions with the app's delete call. The user approves each delete.
5. Only then does the coordinator run `par clean -Apply`.

Delete sessions first, then run `par clean -Apply`. The app then removes the session's worktree itself. This avoids "Permission denied" on a worktree folder that a live session still locks.

A session with live work is never listed as DELETE.

## Decisions

A ledger entry is `DELETE` when all of these are true:

- The `session` field is set.
- The `branch` exists and is merged into `main`.
- The worktree is clean or gone.
- The `state` is `merged`, `cleaned` or `done`.

Everything else is `KEEP`, with one reason:

| Reason | Meaning |
|---|---|
| `no session id` | The entry has no `session` field. |
| `branch unknown` | The entry has no `branch`, or the branch is not in this repo. |
| `state still active (<state>)` | The state is not `merged`, `cleaned` or `done`. |
| `unmerged` | The branch has commits that are not in `main`. |
| `dirty worktree` | The worktree has uncommitted or untracked files. |
| `worktree state unknown`, `merge state unknown` | Git could not answer. |

## Output

One line per ledger entry: decision, ticket, session id, reason. The last line holds only the DELETE ids, separated by spaces. It is an empty line when nothing is DELETE. The coordinator passes that line to the app's delete call.

## Exit codes

- `0`: the list was printed.
- `1`: the ledger is missing or damaged. No DELETE row is printed.
- `2`: not a git repository.

## Self-test

`powershell -ExecutionPolicy Bypass -File scripts/par/sessions.ps1 -SelfTest`

It builds a temporary repo and a temporary ledger, checks the rows and the exit codes, and deletes them. It never touches the real repo or the real `.par/`.

## Limits

- "Merged" means reachable from `main`. A squash-merged branch looks unmerged and stays KEEP.
- After `par clean -Apply` deletes a branch, its entry reads `branch unknown` and stays KEEP. Delete those sessions before the clean step.
- The command trusts the ledger. A session that is not in the ledger is not listed.
