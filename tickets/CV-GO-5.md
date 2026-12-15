# CV-GO-5 — Spike: split pure logic into portable `internal/` packages

| Field | Value |
|---|---|
| **Key** | CV-GO-5 |
| **Type** | Spike |
| **Priority** | Low |
| **Component** | shared |
| **Labels** | architecture, tests, portability |
| **Status** | Done |
| **Source** | Go best-practice review |
| **Depends on** | none |
| **Files** | `tickets/CV-GO-5.md` only (no code moved) |

## Problem

**As a** developer on a non-Windows machine or in a fast CI job
**I want** the pure logic to build and test on any OS
**Need to** `split-pure-logic-to-internal`

## Summary

Everything is one `package main` and every file carries `//go:build windows` (about 3 900 production lines, 26 files). The logic below does not need Windows, but today it cannot compile elsewhere. A split gives fast, portable unit tests and a clear line between logic and Windows calls. It costs file moves and some seams. It does not change behaviour. This ticket moves no code.

### Candidate packages

| Package (new) | Source today | Windows use today | Move cost |
|---|---|---|---|
| `internal/deny` (deny list, path normalisation) | `clDenied`, `clNorm`, `clLong`, `clKept`, `clLoadKeep` in `clean_safe.go` | `clDenied` reads env vars (`os.Getenv`). `clLong` adds the long-path prefix. | Medium. Pass the protected roots in as a struct. |
| `internal/rules` (rules parsing, merge, expand) | `clParseRules`, `clMerge`, `clExpand`, `clRule` in `clean_rules.go` | `clExpand` calls `os.Getenv`. `rules.json` is embedded. | Low. Inject a `getenv func(string) string`. |
| `internal/orphan` (scoring) | `scoreFolder`, `levelOf`, `sumRecs`, `newScoreCtx` in `orphans.go`; `normName` in `apps_owner.go` | `gatherFacts` and `candidates` read the disk. Scoring already takes `folderFacts`. | Low. Scoring is pure. Leave `gatherFacts` in main. |
| `internal/journal` (record, states, load, save) | `record`, states, `loadJournal`, `save` in `move_journal.go` | `pidAlive` (process check), `CLEANVIBE_HOME`. | Medium. State machine and JSON are pure. Keep `pidAlive` and recovery actions in main. |
| `internal/snapshot` | `toSnap`, `uninstalledSince`, `loadSnapshot`, `writeSnapshot` in `apps_snapshot.go` | none beyond file I/O | Low. |
| `internal/vdf` | `parseVDF` in `apps_steam.go` | none | Low. |

### Cost and risk

- Files: about 6 new package folders, 8 to 10 source files moved, and 10 to 14 test files. Names lose the `cl`/`apps_` prefixes and become exported (`Denied`, `Normalize`). The diff is large but mechanical.
- Risk, in order:
  1. The deny list is the safety core. A wrong move or a lost test weakens it. Mitigation: move tests first, keep every case, run the fuzz tests against the new package.
  2. Test hooks written as package variables (`journalPath`, `freeBytes`, `sameVolume`) cross a package edge. They need setters or an options struct.
  3. Tests that swap package globals cannot all run in parallel. CV-GO-4 gains little there.
  4. Build tags: pure packages carry no tag. Main keeps `windows`. CI needs a Linux `go test ./internal/...` job.
- Benefit: `go test ./internal/...` runs on Linux in seconds. `staticcheck` covers the pure code on any OS. No new dependency.

## Acceptance criteria

- [x] **AC1** Given the code today, when the spike ends, then each pure area has a named target package, its source symbols and its Windows coupling.
- [x] **AC2** Given the candidates, when the spike ends, then cost and risk are stated.
- [x] **AC3** (failure case) Given the spike, when it ends, then no code is moved or changed. `git diff --stat` shows only this file.
- [x] **AC-T** Not applicable: no code. The reviewer checks the symbol names with `rg`.

## First three safe steps

1. `internal/vdf` and `internal/snapshot`. They have no env or registry coupling. Move code and tests, add one Linux CI job. This proves the layout at the lowest risk.
2. `internal/rules` with an injected `getenv`. `rules.json` stays embedded in main and is passed in as bytes.
3. `internal/orphan` scoring. `scoreFolder` takes `folderFacts` and `appInfo`. Move those two types with it. Leave `gatherFacts`, `candidates` and the CLI in main.

Do the deny list and the journal last. They carry the safety rules and the test hooks.

## Out of scope

- Moving any code. Changing the CLI or file formats.

## Implementation notes (fill in after the work)

- What changed: this document.
- How it was verified: symbols and line counts checked with `rg` and `wc`.
- Known limits: costs are estimates. No Linux build was tried.
