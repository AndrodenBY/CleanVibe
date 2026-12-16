# CV-PAR-13 — Pick the next tickets when there is capacity and prepare the session briefs

| Field | Value |
|---|---|
| **Key** | CV-PAR-13 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling |
| **Status** | Done |
| **Source** | User request (2026-12-16): when there is capacity to take a ticket, a new session should start by itself and do the work. Also: worktrees and branches must follow the naming scheme. Many do not (`silly-mayer`, `jolly-chaum` and others came from sessions started without `name.ps1`). |
| **Depends on** | CV-PAR-2 (`plan`, ledger), CV-PAR-5 (`name.ps1`, `Get-BranchInfo`), CV-PAR-11 (`status`) |
| **Files** | `scripts/par/next.ps1` (new), `docs/parallel-work/next.md` (new) |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** the next ready tickets chosen and their session briefs written for me when a slot is free
**Need to** `par-next-dispatch`

## Summary

A script cannot start a session. Only the app's `start_session` can, and only on the user's own words or as a card. So this ticket automates everything up to that call. `par next [-Capacity N] [-Sessions <file>]` does five things:
1. Counts working sessions (from the `-Sessions` file, the ledger, and `par status` rows with action WORKING). The app limit is 5 working sessions. `-Capacity` overrides the default of 5.
2. Reads `par plan` to find tickets that are To Do, whose `Depends on` tickets are Done and merged, and whose `Files` do not overlap any active ticket.
3. Takes up to `free slots` tickets in priority order.
4. For each, runs `name.ps1` and prints a ready brief: `title`, `name`, `branch_name`, `use_worktree`, `source_branch main`, and the prompt (read the ticket, touch only the `Files` field, run `par done <ticket> -Approved` when the ACs are met, report). The brief also ends with the ledger command `plan -Note <ticket> session <id>` for the coordinator to run after the start.
5. Prints a naming report: every worktree and branch that does not match the `<kind>-<key>[-<detail>]` scheme (from `Get-BranchInfo`), with the suggested new name.

Output is text and `-Json`. The coordinator reads it and calls `start_session` for each brief. The user can say once in chat "fill the free slots" and the coordinator starts them all. Stopping at the app boundary is a known limit and is stated in the doc. The command changes nothing.

## Acceptance criteria

- [x] **AC1** Given a ledger with 3 working sessions and capacity 5, when `par next` runs, then it selects at most 2 tickets and prints one brief for each.
- [x] **AC2** Given a ticket whose dependency is not Done or not merged into `main`, when `par next` runs, then that ticket is skipped with the reason.
- [x] **AC3** Given two ready tickets whose `Files` overlap, when `par next` runs, then only the higher-priority one is selected and the other is skipped with "files overlap".
- [x] **AC4** Given a ticket that overlaps the `Files` of a ticket in an active ledger state, when `par next` runs, then it is skipped.
- [x] **AC5** Given a selected ticket, when its brief is printed, then `name` and `branch_name` come from `name.ps1` and match the scheme, and the prompt tells the session to run `par done <ticket> -Approved`.
- [x] **AC6** (failure case) Given capacity 0 free slots, a damaged ledger, or a damaged sessions file, when `par next` runs, then it prints no briefs. A damaged file gives a clear message and a non-zero exit code.
- [x] **AC7** Given worktrees or branches that do not follow the scheme, when `par next` runs, then the naming report lists each one with the suggested name. `main`, `merge/*` and names that match the scheme are not listed.
- [x] **AC8** Given any input, when `par next` runs, then it changes no branch, worktree, ledger, ticket or session.
- [x] **AC9** Given `docs/parallel-work/next.md`, when read, then it states the app boundary (the coordinator starts the sessions), the one-phrase user instruction, the capacity rule and the naming rule.
- [x] **AC-T** `scripts/par/next.ps1 -SelfTest` covers AC1 to AC8 in a temporary git repo, temporary tickets, temporary ledger and temporary sessions file. It never touches the real repo.

## Out of scope

- Starting sessions from the script.
- Renaming existing branches and worktrees. The report only suggests names.
- Committing. `CV-PAR-12` covers that.

## Implementation notes (fill in after the work)

- What changed: new `scripts/par/next.ps1` (`par next`) and `docs/parallel-work/next.md`. It reuses `common.ps1` (ledger reader, ticket reader, `Get-BranchInfo`, `ConvertTo-BranchSlug`) and runs `name.ps1` and `status.ps1` as subprocesses. It reports only.
- How it was verified: `next.ps1 -SelfTest` passes (AC1 to AC8 in a temporary repo, tickets, ledger and sessions file). `par.ps1 -SelfTest`, `gofmt -l *.go`, `go vet ./...` and `go test -short -count=1 ./...` pass. A real `-Json` run gave a plausible report.
- Known limits: tickets are read from the main checkout. Overlap does not expand globs against `git ls-files`. The naming suggestion assumes kind `t`. The `par done` line in the prompt applies once CV-PAR-12 is merged.
