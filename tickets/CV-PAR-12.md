# CV-PAR-12 — Commit a finished ticket automatically when all gates pass

| Field | Value |
|---|---|
| **Key** | CV-PAR-12 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling, safety |
| **Status** | Done |
| **Source** | User request (2026-12-16): when a session sees that the acceptance criteria are met and the tests pass, it should commit by itself. Today sessions stop and wait, or commit with ad-hoc rules (one committed without approval, others left work uncommitted). |
| **Depends on** | CV-PAR-5 (`Get-BranchInfo`), CV-PAR-3 (`verify.ps1`) |
| **Files** | `scripts/par/done.ps1` (new), `docs/parallel-work/done.md` (new), `docs/parallel-work.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** one command that commits a ticket by itself when it is really finished
**Need to** `par-done-auto-commit`

## Summary

`par done <ticket>` runs in the writer session's worktree as its last step. It commits only when every gate passes. Gates, in order:
1. The branch is not `main` and the worktree is not the main checkout.
2. The ticket file has no unticked `- [ ]` acceptance criterion and Status is Done.
3. Every changed or untracked file is listed in the ticket's `Files` field, or is the ticket file itself. Any other file stops the command and is listed. A stray log or build file is never staged.
4. `gofmt -l` on the changed Go files is clean. `go vet ./...` and `go vet -tags crashtest ./...` pass. `go test -short -count=1 ./...` passes. If a changed `.ps1` file has a `-SelfTest`, it passes. `-Full` also runs the full suite.
5. No process other than the command has the commit lock (`.git` index not locked).

When all gates pass it stages the allowed files by path and commits as `[CV-KEY-n]: <title from the ticket heading>`. The message has no Co-Authored-By line, and the command uses the repo's `user.name` and `user.email`. It never pushes, merges, rebases, resets or amends, and never touches `main`. If any gate fails it commits nothing, prints which gate failed and exits non-zero. `-DryRun` runs the gates and prints the commit it would make.

**Authorization rule.** The user's global rule says: no commit without approval in the current turn. This command is an opt-in standing approval. A writer brief may say "the user approved `par done` auto-commit on this branch for CV-PAR-12" only when the user said so in chat. The doc states this, and `par done` refuses to run when `-Approved` is missing. The coordinator passes `-Approved` only after the user's chat approval. Merge into `main` stays a separate user decision.

## Acceptance criteria

- [x] **AC1** Given a worktree branch, a ticket with all ACs ticked and Status Done, changes only in the `Files` field, and passing checks, when `par done CV-X-n -Approved` runs, then it creates one commit `[CV-X-n]: title` with only those files and exits 0.
- [x] **AC2** (failure case) Given an unticked AC, or Status not Done, when `par done` runs, then it commits nothing and names the gate.
- [x] **AC3** (failure case) Given a changed or untracked file that is not in `Files` (for example `full_test.log`), when `par done` runs, then it commits nothing and lists that file.
- [x] **AC4** (failure case) Given a failing check (gofmt, vet, short tests or a `.ps1` self-test), when `par done` runs, then it commits nothing and shows the failing check.
- [x] **AC5** (failure case) Given the branch is `main` or the main checkout, when `par done` runs, then it refuses and exits non-zero.
- [x] **AC6** Given a missing `-Approved`, when `par done` runs, then it refuses with the authorization rule text and exits non-zero. `-DryRun` works without `-Approved` and commits nothing.
- [x] **AC7** Given any run, when it ends, then no push, merge, rebase, reset or amend happened, the commit has no Co-Authored-By line, and the author is the repo's configured identity.
- [x] **AC8** Given `docs/parallel-work/done.md` and `docs/parallel-work.md`, when read, then they list the gates, the authorization rule, and the new last line of the writer brief ("run `par done <ticket> -Approved` when the ACs are met").
- [x] **AC-T** `scripts/par/done.ps1 -SelfTest` covers AC1 to AC7 in a temporary git repo with a stub test command. It never touches the real repo.

## Out of scope

- Merging into `main`. `par merge` and the user's approval cover that.
- Changing the user's global rules. The user decides when to pass `-Approved`.
- Pushing anything.

## Implementation notes (fill in after the work)

- What changed: new `scripts/par/done.ps1` (5 gates, `-Approved`, `-DryRun`, `-Full`, `-SelfTest`), new `docs/parallel-work/done.md`, `docs/parallel-work.md` (rule 3 exception, auto-commit section, last line of the writer brief).
- How it was verified: `done.ps1 -SelfTest` (22 checks, AC1-AC7, temp repo and worktree, stub go and gofmt); `par.ps1 -SelfTest`; `gofmt -l *.go` clean; `go vet ./...`; `go test -short -count=1 ./...`; `par done CV-PAR-12 -DryRun` on the real repo (never a real run).
- Known limits: gate 5 only checks `index.lock` at that moment. `go vet -tags crashtest` runs in the self-test only through the stub. Gate 4 stops at the first earlier gate failure, so checks run only after gates 1-3 pass. Ticket Files entries must be exact paths or end with `/`.
