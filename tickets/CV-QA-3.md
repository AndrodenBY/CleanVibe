# CV-QA-3 — Fuzz the parsers and the deny list

| Field | Value |
|---|---|
| **Key** | CV-QA-3 |
| **Type** | Task |
| **Priority** | High |
| **Component** | shared |
| **Labels** | tests, fuzz, safety, qa |
| **Status** | Done |
| **Source** | Task from the project lead: no fuzz tests existed |
| **Depends on** | none |
| **Files** | `fuzz_clean_test.go`, `fuzz_parsers_test.go` |

## Problem

**As a** maintainer of CleanVibe
**I want** random and hostile input thrown at every parser and at the deny list
**Need to** `fuzz-parsers-and-deny-list`

## Summary

Six `testing.F` targets, each with a short seed corpus. `go test ./...` runs the seeds as normal tests. To fuzz, run `go test -run '^$' -fuzz '^FuzzDenyList$' -fuzztime 30s .`. Targets: `FuzzRulesLoadMerge` (`clParseRules`, `clMerge`, `units`), `FuzzExpand` (`clExpand`), `FuzzDenyList` (`clDenied`, `clNorm`), `FuzzVDF` (`parseVDF`, `steamLibraries`, `steamGame`), `FuzzJournalReader` (`loadJournal` on a temp file), `FuzzSnapshotReader` (`loadSnapshot`, `uninstalledSince`).

## Acceptance criteria

- [x] **AC1** Given any bytes as `rules.json` (base and user), when loaded and merged, then there is no panic and merge never loses a base rule.
- [x] **AC2** Given any string, when `clExpand` runs, then there is no panic. A string without `%` comes back unchanged. A failed expand gives an empty string.
- [x] **AC3** Given a protected root (Program Files, Program Files (x86), Windows, profile, `AppData`'s parent, drive root) written with `\\?\`, upper case, lower case with trailing `\\`, forward slashes or doubled slashes, when `clDenied` runs, then it returns true. For Program Files and Windows trees (except the Windows allow list), any path inside also returns true.
- [x] **AC4** Given any bytes as a `.vdf` or `.acf` file, when parsed, then there is no panic. `steamGame` never returns ok with an empty name or folder.
- [x] **AC5** Given any bytes as the move journal or a snapshot file, when read, then there is no panic. A read error returns no records.
- [x] **AC6** (failure) Given a deny-list input that could leave the tree (`..`, `~`, `:`, wildcards, empty parts), when fuzzed, then it still does not panic, but is not used for the "inside is denied" property.
- [x] **AC-T** Each target ran for 30 seconds. `go vet ./... && go test -count=1 ./...` passes.

## Out of scope

- Fuzzing `recoverMoves`, `move` or `clean`. They change real folders.

## Implementation notes (fill in after the work)

- What changed: two new test files.
- How it was verified: 30 s run of each target, 12 workers, about 0.1 to 3 million runs each. No crash and no property failure. No bug tickets (`CV-QA-B<n>`) needed.
- Known limits: the 8.3 short-name case is seeded but the fuzzer skips `~` for the "inside" property, because a `~` name may or may not exist on disk. The unit tests of CV-CLEAN cover real 8.3 names. The journal target only reads the file.
