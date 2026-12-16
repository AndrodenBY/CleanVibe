# Naming for parallel branches and sessions

Every branch and session name shows its purpose and its ticket. Scripts and people then need no ledger lookup to know what a branch is.

The app builds a branch as `claude/<slug>-<6 hex>`. You choose the slug. The app adds the `claude/` prefix and the 6-hex suffix. Tool: `scripts/par.ps1 name`.

## Kinds

| Kind | Use | Ticket key |
|---|---|---|
| `t` | Implement a ticket | required |
| `fix` | Fix a bug after review, or a `-B` ticket | required |
| `test` | Test-only work | required |
| `spike` | Research with no merge planned | required |
| `merge` | An integration branch | none (use the wave) |
| `docs` | Documentation only | optional |
| `tmp` | Throw-away work | optional |

## Grammar

```
slug     = kind "-" key [ "-" detail ]          kinds t, fix, test, spike
         | kind [ "-" key ] [ "-" detail ]      kinds merge, docs, tmp (key or detail needed)
key      = "cv-" area "-" number                (lower case in the slug; CV-AREA-n in tickets)
branch   = "claude/" slug "-" 6 hex digits
session  = kind "-" key                         (no key: the whole slug)
```

- The slug uses `a-z`, `0-9` and single hyphens only. No hyphen at an edge. At most 40 characters.
- `detail` is cut to fit. A cut never leaves a trailing hyphen. The kind and key are never cut.
- `scripts/par/common.ps1` has `ConvertTo-BranchSlug` (the rules above) and `Get-BranchInfo` (the parser).
- `Get-BranchInfo 'claude/t-cv-par-2-1a2b3c'` returns Kind `t`, Key `CV-PAR-2`, Detail `$null`, Suffix `1a2b3c`, Known `$true`.
- Old names (`claude/keen-taussig-21e4bb`, `claude/cv-par-1-20c86a`), `main` and `merge/wave3` give `Known = $false`. This is not an error.

## Ten examples

| Slug (`branch_name`) | Session `name` | Meaning |
|---|---|---|
| `t-cv-par-2` | `t-cv-par-2` | Implement CV-PAR-2 |
| `t-cv-par-5` | `t-cv-par-5` | Implement CV-PAR-5 |
| `fix-cv-move-9-lock` | `fix-cv-move-9` | Fix a lock problem found in CV-MOVE-9 |
| `fix-cv-clean-15` | `fix-cv-clean-15` | Fix after review of CV-CLEAN-15 |
| `test-cv-qa-7` | `test-cv-qa-7` | Tests only for CV-QA-7 |
| `spike-cv-go-5` | `spike-cv-go-5` | Research for CV-GO-5, no merge |
| `merge-wave4` | `merge-wave4` | Integration branch of wave 4 |
| `merge-wave4-2` | `merge-wave4-2` | Second integration round of wave 4 |
| `docs-parallel-work` | `docs-parallel-work` | Documentation only |
| `tmp-flaky-run` | `tmp-flaky-run` | Throw-away work |

## How to use it

1. Run `scripts/par.ps1 name <kind> <ticket> [-Detail text]`. For a merge: `scripts/par.ps1 name merge -Detail wave4`.
2. The script prints two lines: `branch_name: <slug>` and `name: <session name>`.
3. Put them in the `start_session` call: the slug as `branch_name` and the session name as `name`.
4. The script reads only. It refuses a duplicate: the same kind and ticket in a local branch or in a ledger entry (for kinds without a key: the same kind and detail). It prints the branch and, when known, the session id. A ledger entry in state `merged`, `cleaned`, `done` or `abandoned` does not block.
5. Exit codes: `0` ok, `2` invalid input (it prints the valid kinds), `3` duplicate.

The session name has no detail on purpose. A second start of the same kind and ticket gets the same name, so the duplicate is visible in the session list.

## What `tmp` means for cleanup

`tmp` marks work that nobody needs to keep. A cleanup tool (`par clean`) may remove a `tmp` branch and its worktree when the branch is merged or has no commits of its own. It never needs a ledger entry to decide this. Do not use `tmp` for work you want to keep: use `t`, `fix`, `test` or `spike`. This rule needs the follow-up that makes `par clean` use `Get-BranchInfo`. Until then `par clean` does not read the kind.

## Limits

- The scheme depends on the session brief passing the slug. A session started by hand still gets a random name, and `Known = $false` covers it.
- Existing branches and worktrees are not renamed. The worktree folder name stays the app's choice.
