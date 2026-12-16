# par plan: waves and the session ledger

Script: `scripts/par/plan.ps1`. The dispatcher runs it as the command `plan`. The script changes no ticket file and starts no session.

## Commands

```powershell
scripts/par.ps1 plan                 # print the waves
scripts/par.ps1 plan -Max 3          # at most 3 tickets in a wave (default 4)
scripts/par.ps1 plan -Dir <folder>   # read tickets from another folder (default: tickets/)
scripts/par.ps1 plan -Ledger         # show .par/state.json
scripts/par.ps1 plan -Note <ticket> <field> <value>
```

`ledger` and `note` are options of `plan`, because the dispatcher runs one script per command name.

Put every option before `-Note`. `-Note` takes the ticket key, and the next two words are the field and the value (the value may have more words).

Run the self-test with the script itself. `par.ps1 plan -SelfTest` runs the dispatcher self-test, not this one:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/par/plan.ps1 -SelfTest
```

## How the plan works

1. The script reads `tickets/*.md` (not `TEMPLATE.md`) with `Status` = `To Do`.
2. A ticket goes in the earliest wave after all its dependencies.
3. Two tickets share a wave only if their `Files` do not overlap. Paths are compared as exact strings. A token with `*` or `?` (for example `*_test.go`) expands against `git ls-files`.
4. A wave has at most `-Max` tickets. The extra tickets move to the next wave.
5. A dependency on a ticket whose `Status` starts with `Done` does not delay the ticket.

Output:

```
Wave 1: CV-A-1, CV-A-2
Wave 2: CV-A-3
Not plannable:
  CV-A-4: Files field is empty or missing
```

A ticket is "not plannable" and in no wave when:

- `Files` is empty or missing.
- It has no `Key`.
- A dependency is not `Done`, is not a `To Do` plannable ticket, or has no ticket file.

A dependency cycle prints `Dependency cycle among: <tickets>` and exits with code 1.
The list holds the cycle tickets. It can also hold tickets that sit between two cycles.

## Ledger

The file is `.par/state.json` (ignored by git). Each entry is one ticket with these fields:

| Field | Value |
|---|---|
| `session` | session id |
| `branch` | branch name |
| `worktree` | worktree path |
| `state` | `planned`, `working`, `ready`, `merged` or `failed` |

- `plan -Ledger` prints one line per entry. A missing file prints "No ledger yet" (exit 0). A damaged file prints the reason (exit 1).
- `plan -Note CV-X-1 state working` changes one field and keeps the others. A missing file is created.
- `-Note` refuses a damaged file and leaves it unchanged. Fix or remove the file first.
- `-Note` refuses an unknown field, a bad ticket key and a bad `state` (exit 2).

## Known limit

The plan is only as good as the `Files` lists. CV-PAR-3 checks the real diff against them.
