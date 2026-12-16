# CV-PAR-11 — One status report for branches, worktrees and sessions

| Field | Value |
|---|---|
| **Key** | CV-PAR-11 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling, safety |
| **Status** | Done |
| **Source** | User request (2026-12-16): inspect all branches, worktrees and sessions and say which are working, which need a commit and merge, and which can be removed. The coordinator did this by hand from `git`, `par clean` and the app's session list. |
| **Depends on** | CV-PAR-2 (ledger), CV-PAR-5 (`Get-BranchInfo`), CV-PAR-8 (branch table), CV-PAR-9 (`sessions.ps1`) |
| **Files** | `scripts/par/status.ps1` (new), `docs/parallel-work/status.md` (new), `docs/parallel-work.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** one command that classifies every worktree, branch and session
**Need to** `par-status-report`

## Summary

`par status` joins three sources into one table, one row per worktree, plus rows for branches without a worktree:
- git: `git worktree list --porcelain`, `git status --short` per worktree, `git rev-list --count main..<branch>`, and whether the branch is merged into `main`;
- the ledger (`.par/state.json`), for ticket, state and session id;
- the app's session list. A script cannot read it. The coordinator saves the output of the app's list call to a JSON file and passes it with `-Sessions <file>`. Without the file, the session column is "unknown" and the command still works.

Each row gets exactly one action:
- **WORKING:** the session is working or its worktree has a process using it. Do nothing.
- **COMMIT:** uncommitted files, and the session is idle or unread (finished). The owner commits its own files by path after checks pass.
- **MERGE:** committed, ahead of `main`, clean, and the session is not working. Needs the full-suite gate, then the merge into `main`.
- **REMOVE:** merged into `main`, clean, session idle or gone. `par clean -Apply` removes it. If the folder is locked, delete the session first.
- **ASK:** anything that does not fit (detached HEAD, dirty with no known session, unknown branch name, duplicate sessions on one ticket). A person decides.

The command changes nothing. It prints the table, then one summary line per action with counts. Scope: report only. Commits, merges and deletes stay manual or in `par merge` and `par clean`.

## Acceptance criteria

- [x] **AC1** Given a temporary repo with a merged clean worktree, a dirty worktree, a branch ahead of `main`, a detached worktree and a working session, when `par status` runs, then the rows show REMOVE, COMMIT, MERGE, ASK and WORKING in that order of the cases.
- [x] **AC2** Given `-Sessions <file>` with session records (id, state, branch, folder), when `par status` runs, then each row shows the session id and state matched by branch or folder.
- [x] **AC3** Given no `-Sessions` file, when `par status` runs, then the session column shows "unknown", the command exits 0, and dirty or ahead rows without a known session are ASK, not COMMIT or MERGE.
- [x] **AC4** (failure case) Given a damaged ledger or a damaged sessions file, when `par status` runs, then it prints a clear message, makes no action rows from the damaged source, and exits non-zero.
- [x] **AC5** Given two sessions on one ticket, when `par status` runs, then both rows are ASK with the reason "duplicate session for the ticket".
- [x] **AC6** Given any input, when `par status` runs, then it changes no branch, no worktree, no ledger, no ticket file and no session.
- [x] **AC7** Given `docs/parallel-work/status.md` and `docs/parallel-work.md`, when read, then they describe the five actions, the `-Sessions` file and the rule that the coordinator runs `par status` after every session report and before every clean-up.
- [x] **AC-T** `scripts/par/status.ps1 -SelfTest` covers AC1 to AC6 in a temporary git repo, temporary ledger and temporary sessions file. It never touches the real repo or the real `.par/`.

## Out of scope

- Reading the app's session list from the script.
- Running commits, merges or deletes from `par status`.
- Changing `clean.ps1` or `sessions.ps1`. This ticket adds a new file.

## Implementation notes (fill in after the work)

- What changed: new `scripts/par/status.ps1` (`par status`), new `docs/parallel-work/status.md`, a "Status report" section in `docs/parallel-work.md`. No other script changed.
- How it was verified: `status.ps1 -SelfTest` (temporary repo, ledger and sessions file) passes for AC1 to AC6. `par.ps1 -SelfTest`, gofmt, go vet and go test -short pass.
- Known limits: no check for a process that locks a worktree (only session state and ledger state `working` count as WORKING). Without `-Sessions`, a merged clean row is ASK, not REMOVE, because a fresh worktree looks the same. Duplicate sessions are counted from the sessions file only.
