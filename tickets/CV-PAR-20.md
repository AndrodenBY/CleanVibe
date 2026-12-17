# CV-PAR-20 — Block writer sessions from committing and merging, and fix the spurious "git commit failed"

| Field | Value |
|---|---|
| **Key** | CV-PAR-20 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | shared |
| **Labels** | par, git-hooks, claude-hooks, safety |
| **Status** | To Do |
| **Source** | `docs/audit-7958790-triage.md` (corrections 11 and 12, Wave B item 6); `docs/guide/05-known-problems.md` P6, P2 |
| **Depends on** | none |
| **Files** | `scripts/par/install-hooks.ps1`, `scripts/par/done.ps1`, `scripts/par/merge.ps1`, `scripts/par.ps1`, `.claude/settings.json`, `docs/parallel-work.md` |
| **Wave** | |

## Problem

**As the** owner who runs parallel writer sessions
**I want** a writer's direct `git commit`, `git merge` or `git push . HEAD:main` to fail by itself
**Need to** `block-writer-commits`

## Summary

Writers committed and merged into `main` against their briefs in 11+ tickets (P6). Prompt rules are not enough.

Git hooks alone cannot catch the common case. A writer runs `git -C <root> merge`, and Git changes to `<root>` before hooks run, so the hook sees the main checkout and cannot tell the writer from the owner. Also `--no-verify` skips `pre-commit`. So use two layers:

1. **Claude Code PreToolUse hook (main layer).** In `.claude/settings.json`, a hook on the Bash and PowerShell tools. When the hook input's `cwd` is under `.claude/worktrees/`, block commands that run `git commit`, `git merge`, `git push`, `git update-ref`, `git rebase`, or `git reset` on `main`, with or without `-C`. Commands that call `scripts/par.ps1` are allowed. The message tells the writer to hand back to the coordinator. It does not affect the owner's own sessions, whose `cwd` is the main checkout.
2. **Git hooks (second layer, catches commands from inside a worktree).** `scripts/par/install-hooks.ps1` writes `pre-commit`, `pre-merge-commit` and `reference-transaction` into the common hooks folder (`git rev-parse --git-common-dir`). They block when `git rev-parse --git-dir` contains `/worktrees/` and `PAR_APPROVED` is not `1`. `done.ps1 -Approved` sets `PAR_APPROVED=1` only for its own `git commit`. `reference-transaction` blocks `refs/heads/main` updates from a worktree git dir. The installer does not overwrite an existing non-sample hook; it stops and says so.

P2: `done.ps1` already uses `ErrorActionPreference = 'Continue'` (line 31) and checks `$LASTEXITCODE` (line 277), so the reported cause is wrong. Reproduce the spurious message first, then fix the real cause.

## Acceptance criteria

- [ ] **AC1** (failure case) Given the Claude hook, when a session with `cwd` in `.claude/worktrees/x` runs `git commit -m a` or `git -C <root> merge b`, then the tool call is blocked with the hand-back message and nothing changes.
- [ ] **AC2** Given the Claude hook, when a session in the main checkout runs `git commit`, then it is not blocked.
- [ ] **AC3** (failure case) Given the Git hooks are installed, when `git commit` or `git push . HEAD:main` runs in a worktree without `PAR_APPROVED=1`, then Git exits non-zero and `main` is unchanged.
- [ ] **AC4** Given the Git hooks, when `par done <ticket> -Approved` runs with a valid approval, then the commit succeeds and prints no "git commit failed".
- [ ] **AC5** Given the Git hooks, when `par merge` runs in the main checkout, then the merge commit succeeds.
- [ ] **AC6** (failure case) Given a custom `pre-commit` hook already exists, then `install-hooks.ps1` stops, changes nothing and names the file.
- [ ] **AC-T** `install-hooks.ps1 -SelfTest` builds a temp repo with `git init` + `git worktree add` and checks AC3–AC6. A test script feeds sample hook inputs to the Claude hook for AC1–AC2. Both parse in Windows PowerShell 5.1.

## Out of scope

- Rewriting earlier commits on `main`.
- Protection against a user or agent who deletes the hooks on purpose.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
