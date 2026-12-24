# Parallel work: rules for many agent sessions

Past waves failed in five ways: a session edited files outside its ticket's `Files` list, one session committed without approval, four tickets edited `move.go` at once, five sessions failed because the repo was not trusted, and the orchestrator ran out of context. These rules stop each of them.

Tools: `scripts/par.ps1 <command>` (commands live in `scripts/par/`). State lives in `.par/state.json` of the main checkout (ignored by git, shared by all worktrees) and in the ticket files.
Self-tests: `scripts/par.ps1 -SelfTest` runs the dispatcher self-test. `scripts/par.ps1 <command> -SelfTest` runs the self-test of that command, and fails when the command has no `-SelfTest`.

Names: every branch and session name follows [parallel-work/naming.md](parallel-work/naming.md).

## The seven rules

1. **One worktree per writer.**
   1. A session that writes files works in its own git worktree.
   2. Cut the worktree from the current `main` tip.
   3. Only read-only sessions share the main checkout.
2. **At most 4 writers per wave.**
   1. The app allows 5 working sessions. Keep one slot free.
   2. Two tickets share a wave only if their `Files` sets do not overlap.
   3. Two tickets share a wave only if neither depends on the other.
   4. Set the `Wave` field on each ticket from the plan.
3. **Writers never commit.**
   1. A writer never runs `git commit`, `git push` or `git add -A`.
   2. A writer leaves its files ready and reports.
   3. The merge step commits, one commit per ticket: `[CV-KEY-n]: title`.
   4. The user approves the wave's list of commits before the merge step.
   5. One exception: the user may approve `par done` auto-commit for a branch (see below).
4. **Check before the wave starts.**
   1. The repo is trusted in the app.
   2. The session cap has room for the whole wave.
   3. `main` is clean and the tickets are `To Do` with `Files` and `Wave` set.
5. **The orchestrator keeps no state in its head.**
   1. Write every session (ticket, id, branch, worktree, state) to `.par/state.json`.
   2. Write results to the ticket files.
   3. A new session can then resume from the ledger and the tickets.
6. **Stay inside `Files`.**
   1. A session that needs a file outside its `Files` list stops and asks.
   2. Or it adds the file to the ticket with a reason, and says so in its report.
7. **A failed gate goes back to the writer.**
   1. When `check`, `merge` or `par done` fails, set `state failed` and raise `rounds` by 1.
   2. Send the failing output to the writer with `SendMessage`.
   3. After 2 rounds the ticket becomes ASK and the user decides.
   4. Details and message text: [parallel-work/handback.md](parallel-work/handback.md).
   5. A writer never commits except through `par done`.

## Session clean-up

Details: [parallel-work/sessions.md](parallel-work/sessions.md).

1. Record every session with `plan -Note <ticket> session <id>`.
2. After each merge, run `scripts/par.ps1 sessions`. It only lists.
3. Show the list to the user. Delete the DELETE sessions with the app's delete call. The user approves each delete.
4. Delete sessions first, then run `par clean -Apply`. The app then removes the worktree and no locked folder blocks the clean.
5. A session with live work is never in the DELETE list.

## Status report

Details: [parallel-work/status.md](parallel-work/status.md).

1. After every session report and before every clean-up, the coordinator runs `scripts/par.ps1 status -Sessions <file>`.
2. The `-Sessions` file holds the output of the app's session list call. A script cannot read it.
3. Each worktree and branch gets one action: WORKING, COMMIT, MERGE, REMOVE or ASK. The command only reports.

## Auto-commit with par done

Details: [parallel-work/done.md](parallel-work/done.md).

1. `scripts/par.ps1 done <ticket> -Approved` commits a finished ticket when every gate passes.
2. Gates: not `main` and not the main checkout, ACs ticked and Status Done, only `Files` changed, gofmt, vet and short tests pass, no index lock.
3. `-Approved` is a standing approval, recorded once per wave. The user says in chat: "I approve `par done` auto-commit for wave N". The coordinator records it with `plan -Note <ticket> approval "wave N, <date>, <the user's exact words>"` for each ticket of that wave, and passes `-Approved` only when the ledger holds it. `par done` refuses when the ticket has no approval or the approval is for another wave. The approval covers one wave. A merge into `main` is never covered.
4. It never pushes, merges, rebases, resets or amends. Merge into `main` stays a separate user decision.
5. `-DryRun` shows the gates and the commit, and commits nothing.

## Writer guard (CV-PAR-20)

Two layers stop a writer that commits or merges by itself.

1. **Claude Code hook.** `.claude/settings.json` runs `.claude/hooks/block-writer-git.ps1` before each Bash and PowerShell call. When the session `cwd` is under `.claude/worktrees/`, it blocks `git commit`, `merge`, `push`, `update-ref`, `rebase`, `cherry-pick`, `revert`, `am`, and `git reset` on `main` or with `-C`. It also blocks the `git -C <root> ...` forms. Calls to `scripts/par.ps1` are allowed. Sessions in the main checkout are not affected.
2. **Git hooks.** Run `scripts/par.ps1 install-hooks` once in the main checkout. It writes `pre-commit`, `pre-merge-commit` and `reference-transaction` into the common hooks folder. From a worktree they block a commit and any change of `refs/heads/main`, unless `PAR_APPROVED=1`. `par done -Approved` sets it for its own commit only. It stops and names the file when a hook that par did not write exists.

Limits: the Claude hook matches text, so a script or alias that runs git is not seen. `--no-verify` skips `pre-commit`. Anyone can delete the hooks.

## Ticket fields

- `Files`: paths only, one per line or comma-separated. No prose, no `(new)`. Paths are relative to the repo root.
- `Wave`: a number. The plan sets it. Leave it empty until then.

## Brief for a writer session (copy and fill)

```
Implement tickets/<CV-KEY-n>.md in your own worktree, cut from the current main tip.

Branch and session name: start the session with `branch_name` and `name` from `scripts/par.ps1 name <kind> <ticket>`.

Scope: change only the files in the ticket's Files field. If you need another file, stop and ask,
or add it to the ticket with a reason and say so in your report.

Rules:
- Never commit, push, or run `git add -A`. Leave the files ready. The merge step commits.
- Never run `clean --yes`, `orphans --clean --yes`, or a real `move` on real folders.
  Tests use temp folders and CLEANVIBE_HOME.
- Do not change the git identity. Add no Co-Authored-By line.
- PowerShell may block scripts: use `powershell -ExecutionPolicy Bypass -File` for your own
  runs only. Do not change any policy setting.

Done when: every acceptance criterion in the ticket is verified, `gofmt -l .`, `go vet ./...`
and `go test -short ./...` pass, and the ticket's "Implementation notes" are filled in.
Set Status to Done only when verified.

Report: files changed, what you verified, what you could not verify.

Last step (only when the user approved `par done` auto-commit on this branch for this ticket in chat):
run `scripts/par.ps1 done <ticket> -Approved` when the ACs are met.
```

## Checklist for briefs

A brief is incomplete if any line is missing. Check it before you start the session.

- [ ] Names the ticket file.
- [ ] Says "own worktree, from the current main tip".
- [ ] States the scope: only the `Files` list, and what to do if another file is needed.
- [ ] States the no-commit rule: never commit, push, or `git add -A`.
- [ ] Forbids real destructive runs (`clean --yes`, `orphans --clean --yes`, real `move`).
- [ ] States the done check (acceptance criteria, gofmt, vet, tests).
- [ ] States what the report holds.
- [ ] Ends with the last line: run `par done <ticket> -Approved` when the ACs are met (only with the user's approval).
