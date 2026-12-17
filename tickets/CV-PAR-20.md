# CV-PAR-20 — Block writer sessions from committing and merging, and fix the spurious "git commit failed"

| Field | Value |
|---|---|
| **Key** | CV-PAR-20 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | shared |
| **Labels** | par, git-hooks, claude-hooks, safety |
| **Status** | Done |
| **Source** | `docs/audit-7958790-triage.md` (corrections 11 and 12, Wave B item 6); `docs/guide/05-known-problems.md` P6, P2 |
| **Depends on** | none |
| **Files** | `scripts/par/install-hooks.ps1`, `scripts/par/done.ps1`, `scripts/par/merge.ps1`, `scripts/par.ps1`, `.claude/settings.json`, `docs/parallel-work.md` |
| **Wave** | B |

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

- [x] **AC1** (failure case) Given the Claude hook, when a session with `cwd` in `.claude/worktrees/x` runs `git commit -m a` or `git -C <root> merge b`, then the tool call is blocked with the hand-back message and nothing changes.
- [x] **AC2** Given the Claude hook, when a session in the main checkout runs `git commit`, then it is not blocked.
- [x] **AC3** (failure case) Given the Git hooks are installed, when `git commit` or `git push . HEAD:main` runs in a worktree without `PAR_APPROVED=1`, then Git exits non-zero and `main` is unchanged.
- [x] **AC4** Given the Git hooks, when `par done <ticket> -Approved` runs with a valid approval, then the commit succeeds and prints no "git commit failed".
- [x] **AC5** Given the Git hooks, when `par merge` runs in the main checkout, then the merge commit succeeds.
- [x] **AC6** (failure case) Given a custom `pre-commit` hook already exists, then `install-hooks.ps1` stops, changes nothing and names the file.
- [x] **AC-T** `install-hooks.ps1 -SelfTest` builds a temp repo with `git init` + `git worktree add` and checks AC3–AC6. A test script feeds sample hook inputs to the Claude hook for AC1–AC2. Both parse in Windows PowerShell 5.1.

## Out of scope

- Rewriting earlier commits on `main`.
- Protection against a user or agent who deletes the hooks on purpose.

## Implementation notes

- What changed:
  - New `.claude/settings.json`: a PreToolUse hook on `Bash|PowerShell` that runs `.claude/hooks/block-writer-git.ps1` with `powershell.exe`.
  - New `.claude/hooks/block-writer-git.ps1`: when the hook input's `cwd` is under `.claude/worktrees/`, it blocks `git commit`, `merge`, `push`, `update-ref`, `rebase`, `cherry-pick`, `revert`, `am`, and `reset` when it names `main` or uses `-C`. It also catches `git -C <root>`, `-c k=v`, `git.exe` and `& git`. A segment that calls `scripts/par.ps1` is allowed. It blocks with exit 2 and the hand-back message on stderr. Bad input exits 0.
  - New `scripts/par/install-hooks.ps1` (`par install-hooks`): writes `pre-commit`, `pre-merge-commit` and `reference-transaction` (sh, LF, no BOM) into the common hooks folder. They block when `--absolute-git-dir` matches `*/.git/worktrees/*` and `PAR_APPROVED` is not `1`. `reference-transaction` blocks `refs/heads/main` updates in the `prepared` phase. The installer refuses, names the file and writes nothing when a non-par hook exists or `core.hooksPath` is set.
  - `scripts/par/done.ps1` sets `PAR_APPROVED=1` only around its own `git commit`. Its failure message includes the exit code.
  - `docs/parallel-work.md` has a new "Writer guard (CV-PAR-20)" section. `merge.ps1` needs no change.
  - Merged in `8c61799`.
- How it was verified: `block-writer-git.ps1 -SelfTest` (AC1, AC2; 31 checks, 3 with stdin JSON) passes in pwsh and 5.1. `install-hooks.ps1 -SelfTest` (AC3–AC6, temp repo with `git init` + `git worktree add`: commit, `push . HEAD:main`, `update-ref`, `branch -f main`, `par done -Approved`, merge in the main checkout, existing custom hook, `core.hooksPath`) passes in pwsh. In the session, 5.1 needed the Wave A ASCII fix in `done.ps1`. After the merge into main (which has that fix), all 8 self-tests passed in pwsh and powershell.exe 5.1. A commit with `--no-verify` still cannot reach `main`, because `reference-transaction` does not skip.
- P2: not reproduced, so not fixed. The `done.ps1` self-test commit, the nested gate-4 self-tests and `git log -S` on the error-handling lines showed nothing. The machine has no global `core.hooksPath` and no custom hooks. Likely cause, not proven: two `par done` runs at the same time (the Bash tool times out after 2 minutes during gate 4), so the second commit finds nothing to commit. The new message shows the exit code.
- Known limits:
  - The Claude hook matches text, not shell syntax. An alias, variable or script that runs git is not seen.
  - `--no-verify` skips `pre-commit` and `pre-merge-commit`, but not `reference-transaction`.
  - Each Bash or PowerShell call starts `powershell.exe` once (about 0.3 s).
  - The Git hooks are not installed yet. Run `par install-hooks` once in the main checkout.
  - The Claude hook takes effect only in worktrees created after the merge.
