# par done

`scripts/par.ps1 done <ticket> -Approved [-DryRun] [-Full]` commits a finished ticket. A writer session runs it as its last step, in its own worktree.

## Authorization rule

The user's global rule: no commit without approval in the current turn. `par done` is an opt-in standing approval.

1. The user says in chat, once per wave: "I approve `par done` auto-commit for wave N" (see the last section).
2. Only then does the coordinator record it in the ledger, put the line in the writer brief and pass `-Approved`.
3. Without `-Approved` the command refuses and prints this rule. It exits with 2.
4. `-DryRun` needs no `-Approved`. It runs the gates and commits nothing.
5. Merge into `main` stays a separate user decision (`par merge`).

## Gates

The command checks them in order. If one fails, it commits nothing, names the gate and exits with 1.

1. The branch is not `main`, and the folder is a worktree, not the main checkout.
2. The ticket file has no unticked `- [ ]` line, and its Status is Done.
3. Every changed or untracked file is in the ticket's `Files` field, or is the ticket file. Any other file (for example `full_test.log`) stops the command and is listed. It is never staged.
4. `gofmt -l` on the changed `.go` files is clean. `go vet ./...`, `go vet -tags crashtest ./...` and `go test -short -count=1 ./...` pass. Every changed `.ps1` file that has `-SelfTest` passes it. `-Full` adds `go test -count=1 ./...`.
5. The git index is not locked (no `index.lock`).

## The commit

- It stages the allowed files by path and makes one commit: `[CV-KEY-n]: <title from the ticket heading>`.
- The message has no Co-Authored-By line. The author is the repo's `user.name` and `user.email`.
- It never pushes, merges, rebases, resets or amends. It never touches `main`.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Committed and recorded in the ledger (or the dry run passed) |
| 1 | A gate failed (nothing is committed), or the ledger could not be updated (the commit stays) |
| 2 | Refused (no `-Approved`) or usage error |

## Self-test

`scripts/par/done.ps1 -SelfTest` builds a temporary git repo and a worktree. It uses stub `go` and `gofmt` commands. It never touches the real repo.

## The ledger (CV-PAR-14)

After the commit, `par done` writes to the ledger `.par/state.json` of the main checkout:

- `approved` gets the full SHA of the new commit. A second run adds the SHA to the list (comma separated).
- `state` becomes `ready`.

`par check <ticket>` reads `approved`, so its commits step passes with no manual edit.

- A failed gate stops before the commit, so the ledger is not changed.
- A damaged ledger is found before the commit (the approval cannot be read): the command refuses with exit 2. If the ledger write fails after the commit, the commit stays. The command prints `LEDGER ERROR` and the SHA, leaves the file as it is and exits with 1. Fix or remove the file, then set `approved` and `state` by hand.
- `plan -Note` does not accept the field `approved`, so `par done` writes the entry with the shared ledger functions.

## One approval per wave (CV-PAR-15)

`par done` needs a recorded approval for the ticket's wave. `-Approved` alone is not enough.

1. The user says once in chat: "I approve `par done` auto-commit for wave N".
2. The coordinator records it for each ticket of that wave: `plan -Note <ticket> approval "wave N, <date>, <the user's exact words>"`.
3. The coordinator passes `-Approved` only when the ledger holds an approval for the ticket's wave.
4. `par done` reads the ledger field `approval` of the ticket. It must say `wave N`, and N must equal the `Wave` field of the ticket file.
5. It refuses with exit 2 and commits nothing when the approval is missing, is for another wave, the ticket has no `Wave`, or the ledger is damaged. `-DryRun` needs no approval.
6. One approval covers one wave. It never covers a merge into `main`: that stays a separate user decision (`par merge`).

Other ledger fields (`plan -Note`): `rounds` is a whole number (a value that is not a number is refused with exit 2). `failure` is the failing gate output.
