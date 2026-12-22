# CV-CLEAN-23 — Refuse rules that empty a protected folder, and fix the rule check and JSON totals

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-23 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | safety, rules, correctness |
| **Status** | To Do |
| **Source** | docs/audit-2026-12-18.md C3, C8 and the reproduced JSON totals. All were reproduced with a test |
| **Depends on** | none |
| **Files** | clean.go, clean_safe.go, clean_rulescmd.go, clean_protect_test.go |
| **Wave** | 9 |

## Problem

**As a** user who writes a rules file
**I want** a broad pattern to be refused and the reports to be correct
**Need to** `protect-folder-contents`

## Summary

- **C3:** The deny list refuses `Documents` itself, but a rule with `%USERPROFILE%\Documents\*` deletes everything inside. README says that CleanVibe refuses to touch these folders. `.ssh` is not protected at all.
- **C8:** `rules --check` warns about the unknown field `chromium`, although the loader uses it.
- **Totals:** `clean --json` has the fields `reclaimed` and `queued` in `totals`, but they are never filled.

A named child of a protected folder, such as `Downloads\x`, stays allowed. The existing tests state this as a design choice.

## Acceptance criteria

- [ ] **AC1** Given a user rule whose last path part matches every name (`*` or `*.*`) directly below a protected folder (for example `Documents`, `Desktop`, `Downloads`, `%PROGRAMDATA%`, `%APPDATA%`), when `clean --all --yes` runs on a fixture, then nothing below it is deleted and the output says that the path is protected.
- [ ] **AC2** Given the same rule, when `rules --check` runs, then it reports the path as an error.
- [ ] **AC3** Given `%USERPROFILE%\.ssh` or a path below it, when a rule names it, then it is refused.
- [ ] **AC4** (negative) Given `Downloads\x`, `Downloads\*.tmp` and `%LOCALAPPDATA%\*\Cache`, when a rule names them, then they work as before.
- [ ] **AC5** (negative) Given all built-in rules, when they run on a fixture, then they find the same folders as before. This includes the Chromium rule with `%APPDATA%\*` and the Firefox rule with `each`.
- [ ] **AC6** Given a rule with `"chromium": true`, when `rules --check` runs, then it gives no warning. `rules --check rules.json` reports no problem.
- [ ] **AC7** Given a run where files are reclaimed or queued, when `--json` is set, then `totals.reclaimed` and `totals.queued` are the sums of the items.
- [ ] **AC8** (failure case) Given the path of a protected folder in another form (letter case, `/`, `..`, 8.3 name, junction to it), when AC1 runs, then it is refused too.
- [ ] **AC-T** Tests cover AC1 to AC8 with fixtures and fake environment folders. The tests for AC1, AC6 and AC7 fail on the old code (`go test ./...` passes).

## Out of scope

- Redirected folders (`D:\Docs`), other user profiles, `$Recycle.Bin` and `Recovery`.
- Go fuzz inputs: CV-CLEAN-21.
- Documentation, including the README line about the deny list: CV-DOC-6.

## Technical leads (check them, do not assume)

- The check must see the pattern before it is expanded. After that, a child looks like a path that the user named.
- CV-CLEAN-20 also changes `clean.go` and is not merged. Keep the change there small so that the merge is easy.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
