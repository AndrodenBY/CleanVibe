# CV-PAR-9 — List finished sessions to delete and add the session clean-up rule

| Field | Value |
|---|---|
| **Key** | CV-PAR-9 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | process, powershell, tooling, docs |
| **Status** | Done |
| **Source** | User request: apply the same clean-up rules to idle parallel sessions in the Claude app. After wave 4, 14 finished sessions held locked worktree folders. |
| **Depends on** | CV-PAR-2 (ledger and `plan -Note`), CV-PAR-4 (`clean.ps1`), CV-PAR-5 (`Get-BranchInfo`) |
| **Files** | `scripts/par/sessions.ps1` (new), `docs/parallel-work/sessions.md` (new), `docs/parallel-work.md` |
| **Wave** | |

## Problem

**As a** developer who runs many sessions
**I want** a command that says which finished sessions are safe to delete
**Need to** `par-sessions-cleanup-list`

## Summary

A script cannot delete sessions. Only the app's session tools can, and each delete needs the user's approval card. So `par sessions` only lists. It reads the ledger (`.par/state.json`, field `session`) and git. A ledger entry is DELETE when its session id is set, its branch is merged into `main`, its worktree is clean or gone, and its state is merged, cleaned or done. Everything else is KEEP with a reason: unmerged, dirty, state still active, no session id, or branch unknown. The output is one line per session with the id, the ticket and the reason, and a final line with only the DELETE ids for the coordinator to pass to the app's delete call. The command changes nothing. The rule goes into `docs/parallel-work.md`: the coordinator records every session with `plan -Note`, runs `par sessions` after each merge, shows the list to the user and deletes with the approval card. A session with live work is never in the list. Deleting a session before `par clean -Apply` runs lets the app remove its worktree and avoids "Permission denied" on locked folders.

## Acceptance criteria

- [x] **AC1** Given a ledger entry with a session id, a merged branch and a clean or missing worktree, when `par sessions` runs, then the session is listed as DELETE with ticket and id, and the last line holds only the DELETE ids.
- [x] **AC2** (failure case) Given a branch with commits that are not in `main`, or a dirty worktree, or an active state, when `par sessions` runs, then the session is KEEP and the reason is shown. Its id is not on the last line.
- [x] **AC3** Given a ledger entry without a session id, when `par sessions` runs, then it is KEEP, no session id, and the command does not fail.
- [x] **AC4** (failure case) Given a damaged or missing ledger, when `par sessions` runs, then it prints no DELETE rows and exits non-zero with a clear message.
- [x] **AC5** Given any input, when `par sessions` runs, then it changes no branch, no worktree, no ledger and no ticket file.
- [x] **AC6** Given `docs/parallel-work/sessions.md` and `docs/parallel-work.md`, when read, then they state the rule, the order (delete sessions first, then `par clean -Apply`), that the user approves each delete, and that live sessions are never listed.
- [x] **AC-T** `scripts/par/sessions.ps1 -SelfTest` covers AC1 to AC5 in a temporary git repo and temporary ledger. It never touches the real repo or the real `.par/`.

## Out of scope

- Deleting sessions from the script. The app's approval card stays the only way.
- Removing branches and worktrees. `par clean` and `CV-PAR-8` cover that.
- Changing `clean.ps1`. This ticket adds a new file so it can run in parallel with `CV-PAR-8`.

## Implementation notes (fill in after the work)

- What changed: new `scripts/par/sessions.ps1` (DELETE/KEEP per ledger entry, last line holds only the DELETE ids), new `docs/parallel-work/sessions.md`, new "Session clean-up" section in `docs/parallel-work.md`.
- How it was verified: `sessions.ps1 -SelfTest` (temp repo, temp ledger) covers AC1-AC5. `par.ps1 -SelfTest`, gofmt, go vet and go test -short also pass.
- Known limits: a squash-merged branch looks unmerged (KEEP). After `par clean -Apply` removes a branch, its entry reads `branch unknown` (KEEP). An empty last line means nothing to delete.
