# CV-CLEAN-21 — Keep Go fuzz inputs out of the detected folder search

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-21 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | clean |
| **Labels** | safety, dev-tools |
| **Status** | To Do |
| **Source** | Found during CV-CLEAN-19 on 2026-12-22. Reproduced on a fixture |
| **Depends on** | none |
| **Files** | clean.go, clean_detect_fuzz_test.go |
| **Wave** | |

## Problem

**As a** Go developer who runs `clean --all --yes`
**I want** my found fuzz inputs to stay
**Need to** `keep-go-fuzz-inputs`

## Summary

`clDetectItems` finds folders below `%LOCALAPPDATA%` and `%APPDATA%` by name only (`cache`, `logs`, `temp`, `tmp` and others). Go stores found fuzz inputs in `%LOCALAPPDATA%\go-build\fuzz\<import path>\<FuzzName>`. When a part of the import path has one of these names, `clean --all --yes` deletes the inputs below it. Without `--recycle` they are deleted permanently.

Reproduced: `go-build\fuzz\cleanvibe\internal\cache\FuzzX\in` was deleted. The rule `go-build-cache` does not cause this. It names only the two-digit hex folders.

The detected search must not enter `%LOCALAPPDATA%\go-build`. The rule `go-build-cache` already covers the part that is a cache.

## Acceptance criteria

- [ ] **AC1** Given `go-build\fuzz\mod\internal\cache\FuzzX\in` below `%LOCALAPPDATA%`, when `clean --all --yes` runs on a fixture, then the file stays. The same holds for package folders named `logs`, `temp` and `tmp`.
- [ ] **AC2** Given the same fixture, when `scan` or `clean --all` (dry run) runs, then no `detected` line names a folder below `go-build`.
- [ ] **AC3** Given `Go-Build` in another letter case, when the search runs, then it is not entered either.
- [ ] **AC4** (negative) Given `OtherApp\Cache`, `go-build-tool\Cache` and `OtherApp\go-build\Cache`, when the search runs, then all three are still found.
- [ ] **AC5** (negative) Given `go-build\00\<file>`, when `clean --yes` runs on a fixture and no Go program runs, then the rule `go-build-cache` still cleans it.
- [ ] **AC-T** Tests cover AC1 to AC5 with fixtures in temp folders, never the real `go-build`. The AC1 test fails on the old code (`go test ./...` passes).

## Out of scope

- A cache moved by `GOCACHE` to another place below AppData.
- `ms-playwright\mcp-chrome-*\Default\Cache`. The detected search also cleans it, but it is a browser cache and not user data.
- Other changes to the name list or to the depth limit of the search.

## Technical leads (check them, do not assume)

- The search walks each first-level folder of the two roots in a pool. Skipping the one entry `go-build` of `%LOCALAPPDATA%` there is enough, and it saves the walk of 256 folders.
- CV-CLEAN-20 (wave 5) and CV-SCAN-7 (wave 6) also change `clean.go`. Do not plan this ticket in the same wave as one of them.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
