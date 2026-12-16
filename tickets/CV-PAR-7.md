# CV-PAR-7 — Make par check and par clean use Get-BranchInfo

| Field | Value |
|---|---|
| **Key** | CV-PAR-7 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | process, powershell, tooling, naming |
| **Status** | Done |
| **Source** | CV-PAR-5 out-of-scope note: `par check` and `par clean` use `Get-BranchInfo` in a follow-up ticket |
| **Depends on** | CV-PAR-3, CV-PAR-4, CV-PAR-5 (all merged) |
| **Files** | `scripts/par/check.ps1`, `scripts/par/verify.ps1`, `scripts/par/clean.ps1`, `tickets/CV-PAR-7.md` |
| **Wave** | 1 |

## Problem

**As a** developer who runs many parallel sessions
**I want** `par check` and `par clean` to read the branch name scheme
**Need to** `par-use-branch-info`

## Summary

CV-PAR-5 added `Get-BranchInfo`, which parses `claude/<kind>-<key>-<suffix>` into kind and ticket. `par check` and `par clean` ignore it. This ticket makes both scripts use it.
`par check` prints the branch as `kind <kind>, ticket <key>`, or `unknown name` when `Known` is `$false`. `par clean` adds a Kind column to its table. It may remove a `tmp` branch and its worktree when the branch is merged or has no commits of its own, with no ledger entry. A branch with `Known = $false` is never removed by the `tmp` rule. A `tmp` branch with unmerged commits is kept.
All other behaviour and gates stay: ledger `working`, locked, current, dirty tree, `git branch -d`, no `--force`. Out of scope: `common.ps1`, `name.ps1`, `par.ps1`, `docs/parallel-work.md`.
Why `verify.ps1`: `check.ps1` is a one-line wrapper. The check logic and the place that prints the branch live in `verify.ps1`. `check.ps1` stays unchanged and forwards `-SelfTest`.

## Acceptance criteria

- [x] **AC1** Given a branch `claude/t-cv-t-1-aaaaaa`, when `par check` runs, then it prints `branch name: kind t, ticket CV-T-1`.
- [x] **AC2** Given a branch with `Known = $false` (for example `claude/keen-taussig-cccccc`), when `par check` runs, then it prints `branch name: unknown name` and the run is not an error.
- [x] **AC3** Given a merged or empty `tmp` branch with a clean worktree and no `working` ledger entry, when `par clean` runs, then the row is REMOVE with the reason `tmp branch, merged or no commits of its own, clean`.
- [x] **AC4** (failure case) Given a `tmp` branch with unmerged commits, when `par clean -Apply` runs, then the worktree and branch stay (`KEEP, unmerged`).
- [x] **AC5** (failure case) Given branches with `Known = $false` (old random name, `tmp-x` with no suffix), when `par clean` runs, then they are listed with Kind `unknown name`, the `tmp` rule never applies to them, and an unmerged one is kept.
- [x] **AC6** Given every existing gate (dirty, locked, current, ledger working, stale folder), when `par clean` runs, then the decisions are the same as before.
- [x] **AC-T** `scripts/par/verify.ps1 -SelfTest` (also `par/check.ps1 -SelfTest`) and `scripts/par/clean.ps1 -SelfTest` cover AC1 to AC6 in temporary repos. `scripts/par.ps1 -SelfTest`, `gofmt -l .`, `go vet ./...` and `go test -short ./...` pass.

## Out of scope

- Changing `common.ps1`, `name.ps1`, `par.ps1` or `docs/parallel-work.md`.
- Renaming existing branches. Making unknown-name branches removable.
- `par.ps1 <command> -SelfTest` pass-through (CV-PAR-6).

## Implementation notes (fill in after the work)

- What changed: `clean.ps1` adds a Kind column (`Get-BranchInfo`) and a tmp rule (reason `tmp branch, merged or no commits of its own, clean`). `verify.ps1` prints `branch name: kind X, ticket Y` or `unknown name` and has a new `-SelfTest`. `check.ps1` is unchanged. Outcomes for merged clean branches did not change: the old `merged, clean` rule already covered them, so the tmp rule adds a label, not a new removal.
- How it was verified: `clean.ps1`, `verify.ps1`, `check.ps1` and `par.ps1` self-tests pass (temporary repos). `gofmt -l .` is empty. `go vet ./...` and `go test -short ./...` pass. A real dry run of `par clean` (no `-Apply`) showed the Kind column and changed nothing.
- Known limits: a merged, clean branch with an unknown name is still REMOVE by the old rule. Only the tmp rule excludes unknown names. `par check` reports one branch per run.
