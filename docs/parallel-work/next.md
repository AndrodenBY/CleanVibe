# par next: pick the next tickets and print the session briefs

Command: `scripts/par.ps1 next [-Capacity 5] [-Sessions <file>] [-Json]`

The command only reports. It changes no branch, no worktree, no ledger, no ticket file and no session.

## The app boundary

A script cannot start a session. Only the app's `start_session` can. So the coordinator (the session that talks to the user) starts the sessions. `par next` does everything before that call:

1. It chooses the tickets.
2. It prints one brief for each ticket: `title`, `name`, `branch_name`, `use_worktree`, `source_branch`, and the `prompt`.
3. The coordinator reads the briefs and calls `start_session` with them.
4. After each start, the coordinator runs the line `after the start, run: scripts/par.ps1 plan -Note <ticket> session <id>`.

## The user instruction

The user says one phrase in chat: **"fill the free slots"**. The coordinator then runs `par next` (with `-Sessions` from the app's list call) and starts every brief.

## The capacity rule

- The app allows 5 working sessions. `-Capacity` changes this number.
- Working sessions are the distinct tickets (or branches) that are working in the `-Sessions` file, in the ledger (state `working`), or in a `WORKING` row of `par status`.
- Free slots = capacity - working sessions. With 0 free slots the command prints no brief.
- A ticket is ready when all of these are true:
  - Its `Status` is `To Do`, and it has a `Key` and a `Files` field.
  - Each `Depends on` ticket is `Done` and merged into `main`. A Done ticket with a branch ahead of `main`, or a ledger state `working`, `ready` or `planned`, is not merged.
  - The ticket has no ledger state `working` or `ready` and no working session.
  - Its `Files` do not overlap the `Files` of an active ticket (ledger state `working` or `ready`, or a working session) or of a ticket picked earlier in the same run.
- Order: `Priority` (Critical, High, Medium, Low), then the ticket key. The command takes the first tickets, up to the free slots.
- Every ticket that is not picked appears under `Skipped` with its reason (`depends on ...`, `files overlap with ...`, `no free slot`, `name.ps1 refused: ...`).

## The naming rule

- `name` and `branch_name` come from `scripts/par.ps1 name t <ticket>`. Scheme: `naming.md`. If `name.ps1` refuses (for example a duplicate), the ticket is skipped with the reason.
- The coordinator must pass `name` and `branch_name` to `start_session` unchanged. A session started without them gets a random name.
- The naming report lists every local branch (and its worktree) that does not match `<kind>-<key>[-<detail>]`, with a suggested slug and the `par name` command. `main`, `merge/*` and names that match the scheme are not listed. The command never renames anything.

## The prompt in a brief

The prompt tells the session to read the ticket, touch only its `Files`, not commit or push unless told, and, when the ACs are met, run `scripts/par.ps1 done <ticket> -Approved` and report. The `par done` line applies once CV-PAR-12 is merged. Before that, the session reports and stops.

## Output and exit codes

Text by default. `-Json` prints one object: `Capacity`, `Working`, `Free`, `Briefs`, `Skipped`, `Naming`, `Error`, `Code`.

- 0: report printed (with or without briefs).
- 1: the ledger or the sessions file is damaged, or `par status` failed. The command prints the reason and no briefs.
- 2: bad usage (not a git repository, no ticket folder, negative capacity).

Other options: `-MainBranch main`. Self-test: `powershell -ExecutionPolicy Bypass -File scripts/par/next.ps1 -SelfTest`.

## Limits

- The command reads tickets and the ledger from the main checkout. A ticket that is only in a worktree is not seen.
- Without `-Sessions`, only the ledger and git show what is working. Pass the file so that a session the ledger does not know is counted.
- Overlap uses exact paths and `*`/`?` patterns. It does not expand patterns against `git ls-files`.
- Dependency "merged" uses local branches and the ledger. It does not fetch.
- The naming suggestion assumes kind `t`. Change the kind in the `par name` command if the work is a fix, test or spike.
