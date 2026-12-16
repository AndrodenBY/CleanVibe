# CV-PAR-3 — Check a session's branch and merge branches one at a time

| Field | Value |
|---|---|
| **Key** | CV-PAR-3 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling, safety |
| **Status** | Done |
| **Source** | User request: be sure that parallel work did not touch other features |
| **Depends on** | CV-PAR-1 (dispatcher, `common.ps1`), CV-QA-8 (`scripts/test.ps1`) |
| **Files** | `scripts/par/verify.ps1` (new, the check logic), `scripts/par/check.ps1` (new, one-line wrapper: the command `check`), `scripts/par/merge.ps1` (new), `docs/parallel-work/merge.md` (new) |

## Problem

**As a** developer who merges the work of several sessions
**I want** a gate that proves a branch stayed in its ticket and still passes, and a merge step that never skips the gate
**Need to** `par-check-and-merge`

## Summary

`par.ps1 check <ticket>` finds the ticket's branch from the ledger. It compares `git diff --name-only main...<branch>` with the ticket's `Files` list and reports any other file ("out of scope"). It also reports any commit on the branch that the user did not approve (a commit by a writer session is a finding). Then it runs `go vet`, `go vet -tags crashtest`, `gofmt -l` and `scripts/test.ps1 -Feature <feature> ` for the ticket's component. It exits non-zero on any finding.
`par.ps1 merge <ticket>` runs `check` first. If `check` passes, it merges the branch into the current branch (which must be an integration branch, never `main` directly) with `--no-ff`, one branch at a time, and runs `go test -short ./...`. It stops at the first failure and leaves the merge undone (`git merge --abort`). `par.ps1 merge -Final` runs the full suite once after the last merge of a wave.
The script never pushes, never uses `git add -A`, and does not commit anything except the merge commit that `git merge` itself makes. The user approves the wave's merge list before `merge` is run.
Out of scope: fast-forwarding `main` (a manual, approved step), conflict resolution (the script stops and reports conflicting files).

## Acceptance criteria

- [ ] **AC1** Given a branch that changes only files in the ticket's `Files`, when `check` runs, then it reports no scope finding and runs the Go checks.
- [ ] **AC2** Given a branch that also changes a file outside `Files`, when `check` runs, then that file is listed and the exit code is non-zero.
- [ ] **AC3** Given a branch with a commit that is not on the approved list in the ledger, when `check` runs, then the commit is listed as a finding.
- [ ] **AC4** Given a passing branch, when `merge` runs on an integration branch, then the merge commit exists and `-short` passed.
- [ ] **AC5** (failure case) Given a merge conflict, when `merge` runs, then it aborts the merge, lists the conflicting files and leaves the tree as it was.
- [ ] **AC6** (failure case) Given the current branch is `main`, when `merge` runs, then it refuses and changes nothing.
- [ ] **AC7** (failure case) Given a failing check, when `merge` runs, then nothing is merged.
- [ ] **AC8** Given `-Final`, when it runs, then it runs the full suite (no `-short`) and prints the total time.
- [ ] **AC-T** The self-test builds a temporary git repo with a `main` and two branches (one in scope, one out of scope, one conflicting) and proves AC1 to AC7. It uses a fake `go` command, so it takes seconds.

## Out of scope

- Pushing, pull requests and CI.
- Detecting semantic conflicts. The `-short` run and the final full run are the only safety net.

## Implementation notes (fill in after the work)

- What changed: new `scripts/par/verify.ps1` (the gate: scope, approved commits, `go vet`, `go vet -tags crashtest`, `gofmt -l`, `scripts/test.ps1 -Feature <Component>`, all in a temporary detached worktree), `scripts/par/check.ps1` (one-line wrapper, because the dispatcher runs `scripts/par/<command>.ps1`), `scripts/par/merge.ps1` (refuse on main, run check, `git merge --no-ff --no-commit`, abort on a conflict, `go test -short` on the merged tree, then `git commit --no-edit`; `-Final`; `-SelfTest`), `docs/parallel-work/merge.md`. Ledger fields used: `branch` and `approved` (SHA list or comma string, 7+ characters each).
- How it was verified: `powershell -ExecutionPolicy Bypass -File scripts/par/merge.ps1 -SelfTest` passes 21 checks (AC1 to AC8) in a temporary repo with fake `go`, `gofmt` and `test.ps1` (about 2 minutes on a loaded machine: many child processes). `par.ps1 check` and `par.ps1 merge` without arguments work through the dispatcher. `gofmt -l .`, `go vet ./...`, `go vet -tags crashtest ./...` and `go test -short ./...` pass.
- Known limits: a branch that passes the scope check can still break a feature through a shared package variable. The `-short` gate and the final full run exist for that case. Only committed work is checked. `merge` needs the `approved` SHAs in the ledger (CV-PAR-2 `note`). A component with no feature in `test.ps1` falls back to `go test -short ./...`.
