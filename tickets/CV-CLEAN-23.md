# CV-CLEAN-23 — Refuse rules that empty a protected folder, and fix the rule check and JSON totals

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-23 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | safety, rules, correctness |
| **Status** | Done |
| **Source** | docs/audit-2026-12-18.md C3, C8 and the reproduced JSON totals. All were reproduced with a test |
| **Depends on** | none |
| **Files** | clean.go, clean_safe.go, clean_rules.go, clean_rulescmd.go, clean_protect_test.go |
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

- [x] **AC1** Given a user rule whose last path part matches every name (`*` or `*.*`) directly below a protected folder (for example `Documents`, `Desktop`, `Downloads`, `%PROGRAMDATA%`, `%APPDATA%`), when `clean --all --yes` runs on a fixture, then nothing below it is deleted and the output says that the path is protected.
- [x] **AC2** Given the same rule, when `rules --check` runs, then it reports the path as an error.
- [x] **AC3** Given `%USERPROFILE%\.ssh` or a path below it, when a rule names it, then it is refused.
- [x] **AC4** (negative) Given `Downloads\x`, `Downloads\*.tmp` and `%LOCALAPPDATA%\*\Cache`, when a rule names them, then they work as before.
- [x] **AC5** (negative) Given all built-in rules, when they run on a fixture, then they find the same folders as before. This includes the Chromium rule with `%APPDATA%\*` and the Firefox rule with `each`.
- [x] **AC6** Given a rule with `"chromium": true`, when `rules --check` runs, then it gives no warning. `rules --check rules.json` reports no problem.
- [x] **AC7** Given a run where files are reclaimed or queued, when `--json` is set, then `totals.reclaimed` and `totals.queued` are the sums of the items.
- [x] **AC8** (failure case) Given the path of a protected folder in another form (letter case, `/`, `..`, 8.3 name, junction to it), when AC1 runs, then it is refused too.
- [x] **AC-T** Tests cover AC1 to AC8 with fixtures and fake environment folders. The tests for AC1, AC6 and AC7 fail on the old code (`go test ./...` passes).

## Out of scope

- Redirected folders (`D:\Docs`), other user profiles, `$Recycle.Bin` and `Recovery`.
- Go fuzz inputs: CV-CLEAN-21.
- Documentation, including the README line about the deny list: CV-DOC-6.

## Technical leads (check them, do not assume)

- The check must see the pattern before it is expanded. After that, a child looks like a path that the user named.
- CV-CLEAN-20 also changes `clean.go` and is not merged. Keep the change there small so that the merge is easy.

## Implementation notes (fill in after the work)

- What changed:
  - `clEmptied` (`clean_safe.go`) reads the pattern before it is expanded. When the last part names every child (`*`, `*.*`, `**`, `?*`), it checks the folder above with `clDeniedReal`. It also removes a run of such parts, so `Documents\*\*` is refused.
  - `clUnits` puts the protected folder itself in place of the children. The existing check in `runPath` then refuses it. One protected folder refuses the whole path, for example `%USERPROFILE%\*\*`. The other paths of the rule still run.
  - `clean_rules.go` was added to Files: `clUnits` is there, and it is the only place that expands a rule path.
  - `.ssh` is denied as a whole tree.
  - `clean` now prints a refused path: `<path>: protected folder, not cleaned`. Before, a refused path gave no line at all.
  - `rules --check` reports the path as an error and knows the field `chromium`. `rules` shows the same error but still lists the rules of the file, because `clean` still runs them.
  - `clExecute` adds `reclaimed` and `queued` to the totals.
- How it was verified:
  - `clean_protect_test.go` uses fake environment folders. On the old code the tests for AC1, AC2, AC3, AC6, AC7 and AC8 fail. The AC4 and AC5 tests pass on the old and the new code.
  - AC8 covers letter case, `/`, `..`, an 8.3 name, a junction to the folder, a junction above it, `\\?\`, a trailing dot, `Document[s]` and `each`.
  - `gofmt -l .` and `go vet ./...` are clean. All 527 tests of the main package pass or skip by design. They ran in groups with one test binary, and the `internal` packages pass.
  - Plain `go test ./...` did not finish on this PC: it hit the default limit of 10 minutes twice. `TestCLI_RunsOnThisMachine` scans the real Temp folder (198 GB, 1.3 million files) three times at once. It passes alone in 27 minutes under load. A dry `clean` takes 70 to 130 s with the old and with the new code. Use `-timeout 60m`.
  - `TestClean_E2ELockContention` failed once under load: it took 411 s, but its lock holder sleeps only 5 minutes. It passes alone in 52 s.
  - Run by the coordinator: this code together with CV-MOVE-27, CV-CORRAL-6, CV-CLEAN-21 and CV-CLEAN-22 on `main` 2d1ca7d. gofmt, vet (also with `-tags crashtest`), staticcheck and all tests in parallel groups pass.
  - A trial merge of `clean.go` with `claude/t-cv-clean-20-c0e6ed` has no conflict.
- Known limits:
  - Only a last part made of `*`, `?` and `.` counts as "every name". A class such as `[^.]*` or a list `a*`, `b*` is not seen.
  - `rules --check` reports patterns that empty a protected folder. It does not report a path that names a protected folder or `.ssh` directly. `clean` refuses that path and says so.
  - A refused path still counts as covered: detected folders below it are not listed. It was the same before.
