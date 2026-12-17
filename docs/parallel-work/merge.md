# Check a branch and merge it (CV-PAR-3)

Two commands. Both use `.par/state.json` (the ledger) and the ticket file `tickets/<key>.md`.

## Before you start

1. The writer finished and the user approved the commit.
2. The commit SHA is in the ledger entry of the ticket, in the field `approved` (a list, or a comma-separated string).
3. The ledger entry has the field `branch`.
4. You work in an integration branch checkout (never `main`) with no changes to tracked files.

## `scripts/par.ps1 check <CV-KEY-n>`

```powershell
powershell -ExecutionPolicy Bypass -File scripts/par.ps1 check CV-PAR-3
```

Parameters: `-Base main` (default), `-Branch <name>` (replaces the ledger branch), `-ScopeOnly` (skip the Go checks).

The command reads only. It runs these steps:

1. **Scope.** Every file in `git diff --name-only main...<branch>` must be in the ticket's `Files`. A `Files` entry that ends with `/` covers the folder. The ticket file is always in scope. Other files are findings: `out of scope: <file>`.
2. **Commits.** Every commit in `main..<branch>` must be in `approved`. Other commits are findings. A branch with no commit is also a finding.
3. **Go checks.** They run in a temporary detached worktree of the branch tip. Your checkout does not change.
   - `go vet ./...`
   - `go vet -tags crashtest ./...`
   - `gofmt -l .`
   - `scripts/test.ps1 -Feature <Component of the ticket>`. If `test.ps1` has no feature of that name (exit 2), the command runs `go test -short ./...` instead.

Exit code: `0` pass, `1` finding, `2` setup error (no ticket, no branch, damaged ledger).

## `scripts/par.ps1 merge <CV-KEY-n>`

```powershell
powershell -ExecutionPolicy Bypass -File scripts/par.ps1 merge CV-PAR-3
```

Parameters: `-Base main`, `-Branch <name>`.

Steps, one branch at a time:

1. Refuse (exit 2, nothing changed) when the current branch is `main`, `master` or `-Base`, when HEAD is detached, or when tracked files have changes.
2. Run `check`. A finding stops the merge (exit 1). Nothing is merged.
3. `git merge --no-ff --no-commit <branch>`. On a conflict the script lists the conflicting files, runs `git merge --abort` and stops (exit 1). The tree is as it was.
4. Run `go test -count=1 -short ./...` on the merged tree. On a failure the script runs `git merge --abort` and stops (exit 1).
5. `git commit --no-edit`. This is the merge commit `[CV-KEY-n]: Merge branch '<branch>'`.

The script never pushes. It never runs `git add -A`. It never changes `main`.

## `scripts/par.ps1 merge -Final`

Run it once after the last merge of a wave. It runs `go test -count=1 ./...` (no `-short`) in the current checkout and prints `Total time: m:ss`. Exit code `1` on a failure.

## Gate lock and retry (CV-PAR-16)

Every `go test` run of `merge` (the `-short` step) and `merge -Final` takes the lock file `.par/gate.lock` (git ignores `.par/`). The file holds the PID and the start time. The script removes it at the end, also after a failure.

- A second run waits up to `-WaitMinutes` (default 30). Then it exits with code `2`. In `merge`, the script first runs `git merge --abort`.
- A lock whose PID is not running is stale. The script prints a warning and replaces it.
- A failing test is run once more by name (`go test -run '^(TestA|TestB)$' ./...`). If the retry passes, the report says `FLAKY: <names>` and the gate passes. If it fails again, the report says `FAILED TESTS: <names>` and the gate fails.
- A failure with no test name (build error, timeout) is not retried.

## After the wave

Moving `main` forward (a fast-forward from the integration branch) is a manual step. The user approves it. The scripts do not do it.

## Self-test

```powershell
powershell -ExecutionPolicy Bypass -File scripts/par/merge.ps1 -SelfTest
```

It builds a temporary git repo with a `main`, an integration branch and five ticket branches (in scope, out of scope, conflicting, unapproved, failing `-short`). It uses a fake `go`, a fake `gofmt` and a fake `scripts/test.ps1`. It does not touch the real repo, branches or worktrees. It proves AC1 to AC8 and the gate lock and retry (about 26 checks). It starts many child processes: on a loaded machine it takes about 2 minutes.

## Limits

- A branch that passes the scope check can still break a feature through a shared package variable. The `-short` run and `-Final` are the safety net.
- The script does not resolve conflicts and does not detect semantic conflicts.
- Uncommitted changes in a writer's worktree are not seen. Only committed work is checked and merged.
