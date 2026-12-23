# CV-CLEAN-21 — Keep Go fuzz inputs out of the detected folder search

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-21 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | clean |
| **Labels** | safety, dev-tools |
| **Status** | Done |
| **Source** | Found during CV-CLEAN-19 on 2026-12-22. Reproduced on a fixture |
| **Depends on** | none |
| **Files** | clean.go, clean_detect_fuzz_test.go |
| **Wave** | 9 |

## Problem

**As a** Go developer who runs `clean --all --yes`
**I want** my found fuzz inputs to stay
**Need to** `keep-go-fuzz-inputs`

## Summary

`clDetectItems` finds folders below `%LOCALAPPDATA%` and `%APPDATA%` by name only (`cache`, `logs`, `temp`, `tmp` and others). Go stores found fuzz inputs in `%LOCALAPPDATA%\go-build\fuzz\<import path>\<FuzzName>`. When a part of the import path has one of these names, `clean --all --yes` deletes the inputs below it. Without `--recycle` they are deleted permanently.

Reproduced: `go-build\fuzz\cleanvibe\internal\cache\FuzzX\in` was deleted. The rule `go-build-cache` does not cause this. It names only the two-digit hex folders.

The detected search must not enter `%LOCALAPPDATA%\go-build`. The rule `go-build-cache` already covers the part that is a cache.

## Acceptance criteria

- [x] **AC1** Given `go-build\fuzz\mod\internal\cache\FuzzX\in` below `%LOCALAPPDATA%`, when `clean --all --yes` runs on a fixture, then the file stays. The same holds for package folders named `logs`, `temp` and `tmp`.
- [x] **AC2** Given the same fixture, when `scan` or `clean --all` (dry run) runs, then no `detected` line names a folder below `go-build`.
- [x] **AC3** Given `Go-Build` in another letter case, when the search runs, then it is not entered either.
- [x] **AC4** (negative) Given `OtherApp\Cache`, `go-build-tool\Cache` and `OtherApp\go-build\Cache`, when the search runs, then all three are still found.
- [x] **AC5** (negative) Given `go-build\00\<file>`, when `clean --yes` runs on a fixture and no Go program runs, then the rule `go-build-cache` still cleans it.
- [x] **AC-T** Tests cover AC1 to AC5 with fixtures in temp folders, never the real `go-build`. The AC1 test fails on the old code (`go test ./...` passes).

## Out of scope

- A cache moved by `GOCACHE` to another place below AppData.
- `ms-playwright\mcp-chrome-*\Default\Cache`. The detected search also cleans it, but it is a browser cache and not user data.
- Other changes to the name list or to the depth limit of the search.

## Technical leads (check them, do not assume)

- The search walks each first-level folder of the two roots in a pool. Skipping the one entry `go-build` of `%LOCALAPPDATA%` there is enough, and it saves the walk of 256 folders.
- CV-CLEAN-20 (wave 5) and CV-SCAN-7 (wave 6) also change `clean.go`. Do not plan this ticket in the same wave as one of them.

## Implementation notes (fill in after the work)

- What changed:
  - `clDetectItems` skips the first-level entry `go-build` of `%LOCALAPPDATA%`, in any letter case, before the pool walks it. `%APPDATA%\go-build` and a deeper `go-build` are still searched.
  - `clean_detect_fuzz_test.go` is new.
- How it was verified:
  - On the old code `TestClean_DetectKeepsGoFuzzInputs` fails: `clean --all --yes` deleted all four fuzz inputs (`cache`, `logs`, `temp`, `tmp`), and `scan` and the dry run named the folders. On the new code it passes for `go-build` and `Go-Build` (AC1, AC2, AC3).
  - `TestClean_DetectStillFindsOtherGoBuild` covers AC4, plus `%APPDATA%\go-build\Cache`.
  - `TestClean_GoBuildCacheRuleStillCleans` covers AC5. The rule `go-build-cache` is not on `main` yet, so the test holds a copy of it from the branch of CV-CLEAN-19 (`claude/t-cv-clean-19-8bf5ba`). It passes on the old and the new code.
  - The tests call `clCleanWith` and `clScanItems` with fake `LOCALAPPDATA` and `APPDATA` in temp folders and with no built-in rules. No real folder is scanned or cleaned.
  - `gofmt -l .` and `go vet ./...` are clean. All tests pass. They ran in parallel groups that together cover `go test ./...`: `TestMove_`, `TestCLI_RunsOnThisMachine`, the rest of the root package, and `./internal/...`.
  - The first run of the root group without `TestMove_` stopped at its 30 minute limit in `TestCLI_RunsOnThisMachine`. That test scans the real disk (dry run), and other sessions loaded the PC to 100%. With a longer limit it passed in 11 minutes. One undivided `go test ./...` did not run.
- Known limits:
  - Until CV-CLEAN-19 is merged, no rule on `main` cleans `go-build`. The detected search found only folders there with a matching name.
  - AC5 tests a copy of the rule. A later change of the rule in `rules.json` does not change this test.
  - A cache that `GOCACHE` moves to another place below AppData is not protected (out of scope).
