# par tick: one read-only command per coordinator loop step

Command: `scripts/par.ps1 tick [-Sessions <file>] [-Capacity 5] [-Json]`

The command only reports. It changes no branch, no worktree, no ledger, no ticket file and no session. It runs `par status`, `par next` and `par sessions`, reads the ledger, and prints one ordered action list. It runs none of the calls it prints. Only the coordinator runs them.

Before each tick, the coordinator saves the app's session list call (JSON) to a file and passes it with `-Sessions`.

## The action lines

Order of the list:

| Line | Meaning | The coordinator does |
|---|---|---|
| `SEND <session> "<failure text>"` | A ticket in state `failed` with `rounds` below 2. | Sends the text to that session. Then runs `plan -Note <ticket> rounds <n+1>`. |
| `ASK <reason>` | `rounds` is 2 or more, or a `par status` row is `ASK`. | Asks the user. Does nothing else for that ticket. |
| `DONE <ticket> [-Approved]` | The worktree has uncommitted files and the session is not working. | Runs `scripts/par.ps1 done <ticket>` with the same flag. `-Approved` shows only when the ledger holds an `approval` for the ticket. |
| `MERGE <ticket>` | The ticket is `ready` in the ledger, or its branch is ahead of `main` and clean. | Runs `scripts/par.ps1 merge <ticket>`. |
| `DELETE <ids>` | `par sessions` lists these sessions as safe to delete. | Deletes the sessions in the app. The user approves each delete. |
| `CLEAN` | A merged, clean worktree or branch exists. | Runs `scripts/par.ps1 clean` and reads the plan. Never `--yes` without the user. |
| `START <brief>` | A free slot and a ready ticket. The brief is one JSON line from `par next`. | Calls `start_session` with the brief, then runs the `ledger_command` of the brief. |

`DELETE` comes before `CLEAN`. `START` comes last, so a slot is free before a new session starts.

An empty list means nothing to do. The coordinator ends the step.

A ticket in state `failed`, or with `rounds` of 2 or more, gets no `DONE` and no `MERGE` line.

## Ledger fields (CV-PAR-15)

All are optional. `state` `failed` and `ready`. `rounds` is a number (missing counts as 0). `approval` is text. `failure` is the text for `SEND` (a default text is used when it is missing).

## Exit codes and `-Json`

- 0: list printed (it may be empty).
- 1: the ledger or the sessions file is damaged, or a sub-command failed. The command prints the reason and no action line.
- 2: bad usage (not a git repository).

`-Json` prints `{ "actions": [ { "action": "SEND", "line": "..." } ] }`.

## The `/loop` prompt for the coordinator

```text
Coordinator tick. 1) Save the app's session list (list_sessions, linked) as JSON to .par/sessions.json.
2) Run scripts/par.ps1 tick -Sessions .par/sessions.json. If the exit code is not 0, report the message and stop.
3) Run the lines in the printed order. SEND: send the text to the session, then plan -Note <ticket> rounds <n+1>.
DONE and MERGE: run the printed call. DELETE: delete the listed sessions in the app (the user approves each).
CLEAN: run par clean without --yes and show the plan. START: call start_session with the brief, then run its ledger_command.
ASK: ask the user and wait. 4) If the list is empty, say "nothing to do". Never merge into main, never use --yes, and never pass -Approved unless the line has it.
```

## The standing phrases the user says

- **"fill the free slots"**: the coordinator runs the `START` lines.
- **"I approve `par done` auto-commit for wave N"**: the coordinator records the approval in the ledger for each ticket of wave N (see CV-PAR-15). It never covers a merge into `main`.
- **"run the loop"**: the coordinator starts the `/loop` prompt above.
- **"stop the loop"**: the coordinator stops it.

## Limits

- The list is a snapshot. The coordinator runs a new tick after it acts.
- The `DONE` line comes from a `par status` `COMMIT` row. A session that commits by itself shows as `MERGE`.
- The tick counts a failed round only when the ledger field `rounds` is set. The coordinator sets it with `plan -Note <ticket> rounds <n>`.
