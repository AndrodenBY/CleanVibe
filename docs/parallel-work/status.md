# par status: one action for every worktree and branch

Command: `scripts/par.ps1 status [-Sessions <file>] [-MainBranch main]`

The command only reports. It changes no branch, no worktree, no ledger, no ticket file and no session. Commits, merges and deletes stay manual, or in `par merge` and `par clean`.

## The rule

The coordinator runs `par status` after every session report and before every clean-up.

## Sources

- git: `git worktree list --porcelain`, `git status` per worktree, commits ahead of `main`, and whether the branch is merged into `main`.
- The ledger `.par/state.json`: ticket, state and session id.
- The `-Sessions` file. A script cannot read the app's session list. The coordinator saves the output of the app's list call to a JSON file and passes it with `-Sessions <file>`.

The `-Sessions` file is a JSON array (or an object with a `sessions` array). Each record has `id`, `state`, `branch` and `folder`. The command matches a record to a row by branch or by folder. Without the file, the session column shows "unknown". A damaged or missing file is an error.

## Actions

Each row gets exactly one action.

| Action | When | What the coordinator does |
|---|---|---|
| WORKING | The session is working (or, without a sessions file, the ledger state is `working`). | Nothing. |
| COMMIT | Uncommitted files, and the known session is not working. | The owner commits its own files by path after its checks pass. |
| MERGE | Committed, ahead of `main`, clean, and the known session is not working. | Run the full-suite gate, then `par merge`. |
| REMOVE | Merged into `main`, clean, and the session is idle or gone (sessions file given). | Delete the session first, then `par clean -Apply`. |
| ASK | Anything else: detached HEAD, unknown branch name, dirty or ahead with no known session, merged with no sessions file, or two sessions on one ticket ("duplicate session for the ticket"). | A person decides. |

Rows: one per worktree (not the main checkout), plus one per branch without a worktree.

## Output and exit codes

A table (action, branch, ticket, session, reason), then one count line per action.

- 0: report printed.
- 1: the ledger or the sessions file is damaged. The command prints the reason and no action rows.
- 2: bad usage (not a git repository).

## Limits

- It does not check whether a process locks a worktree folder.
- A session count above one per ticket counts sessions in the sessions file only.
