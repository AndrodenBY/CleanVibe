# CV-PAR-1 — Write the parallel-work rules and the strict ticket fields

| Field | Value |
|---|---|
| **Key** | CV-PAR-1 (AREA = PAR, parallel work process) |
| **Type** | Task |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, docs, tooling |
| **Status** | To Do |
| **Source** | User request: a safe strategy for agents in parallel sessions |
| **Depends on** | none |
| **Files** | `docs/parallel-work.md` (new), `scripts/par.ps1` (new, thin dispatcher: runs `scripts/par/<command>.ps1`), `scripts/par/common.ps1` (new: ticket field parser, ledger read/write, repo helpers), `tickets/TEMPLATE.md`, `tickets/README.md`, `.gitignore` (add `.par/`) |

## Problem

**As a** developer who runs many agent sessions at the same time
**I want** one written set of rules and a standard session brief
**Need to** `parallel-work-rules-and-brief`

## Summary

Past runs showed the same failures: sessions edited files outside the ticket's `Files` list, one session committed without approval, four tickets edited `move.go` at once, five sessions failed because the repo was not trusted, and the orchestrator ran out of context.
`docs/parallel-work.md` states the rules. The ticket template gets two strict fields: `Files` (paths only, one per line or comma-separated) and `Wave` (a number the plan sets). The doc also holds a copy-paste brief for a writer session.
Rules to write:
1. A writer session works in its own git worktree, cut from the current `main` tip. Only read-only sessions share the main checkout.
2. A wave has at most 4 writers (the app allows 5 working sessions). Tickets share a wave only if their `Files` sets do not overlap and neither depends on the other.
3. Writer sessions never commit, push or stage with `git add -A`. They leave files ready and report. The merge step commits, one commit per ticket (`[CV-KEY-n]: title`), after the user approves the wave's list of commits.
4. Before a wave starts: the repo is trusted in the app and the session cap has room.
5. The orchestrator keeps no state in its head. State is in `.par/state.json` and the ticket files, so a new session can resume.
6. A session that needs a file outside its `Files` list stops and asks, or adds the file to the ticket with a reason.
Out of scope: the scripts (CV-PAR-2 to 4) and the app's own session limits.

## Acceptance criteria

- [ ] **AC1** Given `docs/parallel-work.md`, when a developer reads it, then it states the six rules above and the brief template, each in short steps.
- [ ] **AC2** Given `tickets/TEMPLATE.md`, when a new ticket is made, then it has a strict `Files` field and a `Wave` field.
- [ ] **AC3** Given existing tickets, when the new fields are added, then tickets that are not part of an open wave are left as they are.
- [ ] **AC4** Given `.gitignore`, when `.par/` is created, then git does not list it.
- [ ] **AC5** (failure case) Given a brief that does not state the no-commit rule, when it is checked against the doc, then the doc's checklist for briefs flags it as incomplete.
- [ ] **AC6** Given `scripts/par.ps1 <command>`, when `scripts/par/<command>.ps1` exists, then the dispatcher runs it with the remaining arguments. When it does not exist or the name is unknown, then the dispatcher lists the known commands and exits non-zero. `scripts/par/common.ps1` offers `Get-TicketField`, `Read-Ledger` and `Write-Ledger` (temp file and rename) for the other commands. A damaged ledger is reported, not crashed on.
- [ ] **AC-T** A runnable check (a Go test over the files or a line in `scripts/check.ps1`) confirms that the doc exists, the template has both fields and `.par/` is ignored.

## Out of scope

- Enforcing the rules in code (CV-PAR-2 and CV-PAR-3 do that).
- Changing how the app starts sessions.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits: the rules bind sessions only through their brief. A session that ignores the brief is caught by the check in CV-PAR-3.
