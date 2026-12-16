# Hand-back of a failed gate

Rule 7 of [../parallel-work.md](../parallel-work.md). This page tells the coordinator what to do when `check`, `merge` or `par done` fails for a ticket.

## Steps

1. Read the failing output. Keep the gate name and the file names.
2. Run `scripts/par.ps1 plan -Note <ticket> state failed`.
3. Raise `rounds` by 1: `scripts/par.ps1 plan -Note <ticket> rounds <old+1>`. A missing `rounds` counts as 0.
4. If `rounds` is now 3 or more, go to "After 2 rounds". Do not send.
5. Otherwise send the message below to the writer session with `SendMessage`.
6. The writer fixes its files in its own worktree and runs `par done <ticket> -Approved` again.
7. When the writer reports success, run `scripts/par.ps1 plan -Note <ticket> state working`, then run the gate again.

`par tick` prints a `SEND` line for a ticket in state `failed` with `rounds` below 2.

## Message text

Send this text. Replace the words in angle brackets. Do not add other text.

```
The gate "<gate name>" failed for <ticket> (round <n> of 2).

Failing output:
<failing output>

Fix only the files in the ticket's Files field, in your own worktree.
Do not commit. Do not push. Do not run git add -A.
Run `scripts/par.ps1 done <ticket> -Approved` again when the fix is ready.
Report what you changed and what you could not verify.
```

## Round limit

1. The limit is 2 rounds.
2. Round 1 and round 2 each send one message.
3. The third failure does not send a message.

## After 2 rounds

1. The ticket becomes ASK.
2. Show the user the ticket, the gate name and the last failing output.
3. The user decides: fix by hand, change the ticket, or drop it.
4. Do not send a third message without the user's decision.

## Writer session is gone

The `SendMessage` call fails when the session was deleted or stopped.

1. Keep `state failed` and `rounds` as they are.
2. Start a new session on the same branch, in the same worktree, with the same ticket. Use the writer brief from [../parallel-work.md](../parallel-work.md).
3. Add the failure text to the brief, after the "Done when" line.
4. Record the new session: `scripts/par.ps1 plan -Note <ticket> session <id>`.
5. If the worktree is gone too, tell the user. Do not cut a new branch without the user's decision.

## Writers never commit

A writer never commits except through `par done`. A failed gate is not a reason to run `git commit`. The writer fixes the files and runs `par done` again.
