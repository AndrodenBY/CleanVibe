# par resume: state page for a new coordinator

Command: `scripts/par.ps1 resume [-Sessions <file>] [-Capacity 5]`

The command only reports. It changes no branch, no worktree, no ledger, no ticket file and no session. It runs `par tick` as a sub-process and reads the ledger and the ticket files.

## When to hand off

Hand off after about 10 loop ticks, or when the context of the coordinator session is almost full. The steps:

1. Save the app's session list to a file, as for a tick.
2. Run `scripts/par.ps1 resume -Sessions <file>`. Check the page.
3. The user runs `/handoff`. Starting the new coordinator is the user's step, not the command's.
4. The user pastes the last section of the page into the new coordinator.

## The page

| Section | Content |
|---|---|
| Waves | Each wave (the `Wave` field of the ticket file) with its tickets and ledger states. `-` is a ticket with no wave. |
| Approvals | Each ledger `approval`: ticket, wave and the user's words. |
| Ledger | One row per entry: ticket, branch, session, state, rounds. A missing field shows `-`. A missing `rounds` shows 0. |
| Open ASK items | The `ASK` lines of the tick. The user decides each one. |
| Last par tick | The full tick list, in tick order. The new coordinator runs none of it until the user says "run the loop". |
| Paste into the new coordinator | One sentence. It names the three docs to read. |

## Exit codes

- 0: page printed.
- 1: the ledger or the sessions file is damaged, or `par tick` failed. The command prints the reason and no table.
- 2: bad usage (not a git repository).

## Limits

- The page is a snapshot. The new coordinator runs a new tick before it acts.
- The Waves and Approvals sections need the `Wave` field in the ticket files and the ledger fields of CV-PAR-15. A missing field counts as empty.
