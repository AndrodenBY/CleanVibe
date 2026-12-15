# CV-CI-4 — Add dev setup files

| Field | Value |
|---|---|
| **Key** | CV-CI-4 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | shared |
| **Labels** | ci, tooling |
| **Status** | Done |
| **Source** | none |
| **Depends on** | CV-CI-2 |
| **Files** | `.editorconfig`, `.gitattributes` |

## Problem

**As a** contributor on Windows
**I want** my editor and git to use the same line endings and indent as the project
**Need to** `editorconfig-and-gitattributes`

## Summary

`.editorconfig` sets UTF-8, LF, final newline and tabs for Go. `.gitattributes` forces LF for Go, JSON, Markdown and YAML so that `gofmt -l` in CI agrees with a Windows checkout. `.ps1` files stay CRLF. `.claude/launch.json` is **not added**: `launch.json` starts a long-running dev server on a port. CleanVibe is a command line tool that runs and exits, and `clean` and `move` change real folders, so an automatic start would do more harm than good. Run `go build` and the scripts by hand.

## Acceptance criteria

- [x] **AC1** Given the `.gitattributes` file, when `git check-attr eol main.go` runs, then it reports `lf`.
- [x] **AC2** Given the `.editorconfig` file, then Go files use tabs and every file uses LF.
- [x] **AC3** (negative) Given the repository, then there is no `.claude/launch.json` and the ticket says why.
- [x] **AC4** Given the change, then no tracked file is rewritten by this ticket (line endings of existing files are not normalised here).

## Out of scope

- Renormalising existing files (`git add --renormalize`).
- A license file. No license is chosen yet. This is an open question for the owner.

## Implementation notes (fill in after the work)

- What changed: `.editorconfig`, `.gitattributes`.
- How it was verified: `git check-attr`.
- Known limits: the working tree of some files may still have CRLF. `git` warns about this on `main.go`. Run `git add --renormalize .` once, as a separate ticket, when no other session edits files.
