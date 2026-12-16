# CV-PAR-5 — Define one naming scheme for parallel branches, worktrees and merges

| Field | Value |
|---|---|
| **Key** | CV-PAR-5 |
| **Type** | Story |
| **Priority** | High |
| **Component** | shared |
| **Labels** | process, powershell, tooling, naming |
| **Status** | Done |
| **Source** | User request: name the parallel worktrees and branches by purpose (tickets, fixes, merges and so on) |
| **Depends on** | CV-PAR-1 (merged) |
| **Wave** | 1 |
| **Files** | `docs/parallel-work/naming.md` (new), `scripts/par/name.ps1` (new), `scripts/par/common.ps1` (add `Get-BranchInfo` and `ConvertTo-BranchSlug`), `docs/parallel-work.md` (one link and one brief field), `tickets/CV-PAR-5.md` |

## Problem

**As a** developer who runs many parallel sessions
**I want** every branch, worktree and session name to show its purpose and ticket at a glance
**Need to** `par-naming-scheme`

## Summary

Today the app gives branches names such as `claude/keen-taussig-21e4bb` and worktrees names such as `agitated-raman-d42cd6`. The names do not show the ticket or the purpose. Scripts (`par check`, `par clean`) and people then need a ledger or a guess to know what a branch is. Sessions also ended up in duplicate (`AUDIT:CV-MOVE-16` twice) with no name to show it.
The session start call lets us set a branch slug (`branch_name`). The app adds the `claude/` prefix and a short suffix. So the scheme works on the slug: `<kind>-<key>[-<detail>]`, all lower case, `a-z0-9-` only, at most 40 characters.
Kinds:
- `t` ticket implementation (`t-cv-par-2`)
- `fix` bug fix after review or for a `-B` ticket (`fix-cv-move-9-lock`)
- `test` test-only work (`test-cv-qa-7`)
- `spike` research with no merge planned (`spike-cv-go-5`)
- `merge` an integration branch (`merge-wave4`, `merge-wave4-2`)
- `docs` documentation only (`docs-parallel-work`)
- `tmp` throw-away work that `par clean` may remove when merged or empty (`tmp-flaky-run`)
Session names (the `name` field of `start_session`) use the same `<kind>-<key>` form, so a second start of the same name is a visible duplicate.
`scripts/par/name.ps1 <kind> <ticket> [-Detail text]` prints the branch slug and the session name, and refuses a duplicate (an existing branch or ledger entry with the same kind and ticket). `Get-BranchInfo <branch>` parses a branch such as `claude/t-cv-par-2-1a2b3c` into `{Kind, Key, Detail, Suffix, Known}` and returns `Known = $false` for old names like `claude/keen-taussig-21e4bb`.
Out of scope: renaming existing branches or worktrees, and changing the app's own prefix or suffix. Updating `par check` and `par clean` to use `Get-BranchInfo` is a follow-up ticket (those scripts belong to CV-PAR-3 and CV-PAR-4).

## Acceptance criteria

- [x] **AC1** Given kind `t` and ticket `CV-PAR-2`, when `name.ps1` runs, then it prints branch slug `t-cv-par-2` and session name `t-cv-par-2`.
- [x] **AC2** Given a detail with spaces, capitals or symbols, when `name.ps1` runs, then the slug is lower case, uses only `a-z0-9-`, has no double or edge hyphens, and is cut to 40 characters without ending in a hyphen.
- [x] **AC3** (failure case) Given an unknown kind, an invalid ticket key (not `CV-<AREA>-<n>`), or an empty slug, when `name.ps1` runs, then it prints the valid kinds and exits non-zero. It creates nothing.
- [x] **AC4** (failure case) Given a local branch or a ledger entry with the same kind and ticket, when `name.ps1` runs, then it reports the duplicate (with the branch name and session id when known) and exits non-zero.
- [x] **AC5** Given `claude/t-cv-par-2-1a2b3c`, when `Get-BranchInfo` runs, then it returns Kind `t`, Key `CV-PAR-2`, Suffix `1a2b3c` and `Known = $true`. Given `claude/keen-taussig-21e4bb` or `main`, then `Known = $false` and no error.
- [x] **AC6** Given `merge` kind with a wave name, when `name.ps1` runs, then no ticket key is needed (`merge-wave4`), and `Get-BranchInfo` returns Key `$null` and Detail `wave4`.
- [x] **AC7** Given `docs/parallel-work/naming.md`, when read, then it lists the kinds, the grammar, ten examples, how to pass the slug as `branch_name` and the name as `name` in a session brief, and what `tmp` means for cleanup.
- [x] **AC8** Given `docs/parallel-work.md`, when read, then the writer brief has a "Branch and session name" line that points to `name.ps1`, and the file links to `naming.md`.
- [x] **AC-T** `scripts/par/name.ps1 -SelfTest` covers AC1 to AC6 in a temporary git repo and temporary ledger. It never touches the real repo, real branches or the real `.par/`.

## Out of scope

- Renaming existing branches, worktrees or sessions.
- Changing the app's `claude/` prefix or suffix, or the worktree folder name.
- Making `par check` and `par clean` use `Get-BranchInfo` (follow-up after CV-PAR-3 and CV-PAR-4 merge).

## Implementation notes (fill in after the work)

- What changed: new `scripts/par/name.ps1` (`New-ParName`, `Find-ParDuplicate`, `-SelfTest`); `Get-BranchInfo` and `ConvertTo-BranchSlug` added to `scripts/par/common.ps1`; new `docs/parallel-work/naming.md`; one link and one "Branch and session name" brief line in `docs/parallel-work.md`. Output is `branch_name: <slug>` and `name: <session>`. Exit codes: 0 ok, 2 invalid, 3 duplicate. A ledger entry in state merged, cleaned, done or abandoned does not block a name. Kinds without a key (merge, docs, tmp) are duplicates when kind and detail match.
- How it was verified: `name.ps1 -SelfTest` (temporary repo and ledger) and `par.ps1 -SelfTest` pass; Get-BranchInfo checked against real names (`claude/t-cv-par-5-ad4f62` parses; `claude/cv-par-1-20c86a`, `claude/keen-taussig-21e4bb`, `main`, `merge/wave3` give Known false); a real run of `name t CV-PAR-5` found the live branch as a duplicate (exit 3); gofmt, go vet and `go test -short ./...` pass.
- Known limits: the scheme depends on the session brief passing the slug. A session started by hand still gets a random name. `Known = $false` covers that case.
