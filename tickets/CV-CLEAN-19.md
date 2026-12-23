# CV-CLEAN-19 — Add cleaning rules for Go, NuGet and Playwright caches

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-19 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | rules, dev-tools |
| **Status** | Done |
| **Source** | Reference machine on 2026-12-22: NuGet packages 4.2 GB, Go modules 2.0 GB, Go build cache 1.3 GB, Playwright browsers 0.7 GB |
| **Depends on** | none |
| **Files** | rules.json, clean_rules_dev_test.go |
| **Wave** | 5 |

## Problem

**As a** developer with a full C: drive
**I want** `clean` to know the large caches of my tools
**Need to** `add-dev-cache-rules`

## Summary

No rule covers these four caches. Add them as data in `rules.json`: `go-build-cache` (safe, it is rebuilt), `go-mod-cache`, `nuget-packages` and `playwright-browsers` (all `unsafe`, because they cost a download).

Two of the folders hold data that is not a cache, so a rule for the whole folder is wrong. `go-build` holds the `fuzz` folder with found fuzz inputs. `ms-playwright` can hold browser profiles made by other tools. The rules must name only the cache subfolders.

## Acceptance criteria

- [x] **AC1** Given `%LOCALAPPDATA%\go-build` with folders `00` to `ff`, `fuzz`, `README` and `trim.txt`, when `clean --yes` runs on a fixture, then only the two-digit hex folders lose content. `fuzz`, `README` and `trim.txt` stay.
- [x] **AC2** Given `%LOCALAPPDATA%\ms-playwright` with `chromium-1255`, `ffmpeg-1013`, `.links` and `mcp-chrome-abc`, when `clean --all --yes` runs on a fixture, then only versioned browser and tool folders are cleaned. `mcp-chrome-abc` stays.
- [x] **AC3** Given the default `clean` without `--all`, when it runs, then `go-mod-cache`, `nuget-packages` and `playwright-browsers` are not included. Their names state the cost. The Playwright name says that a new `playwright install` is needed.
- [x] **AC4** Given a running tool that uses the cache (at least `go.exe`, `gopls.exe`, `dotnet.exe`, `MSBuild.exe`, `devenv.exe`), when `clean` runs, then the matching rule is skipped.
- [x] **AC5** Given read-only files, as in the Go module cache, when a fixture is cleaned, then they are deleted.
- [x] **AC6** (failure case) Given a machine without these tools, when `scan` runs, then the rules show nothing and give no error.
- [x] **AC-T** Tests use fixtures in temp folders, never the real caches. `cleanvibe rules --check rules.json` reports no error (`go test ./...` passes).

## Out of scope

- A cache moved by `GOCACHE`, `GOMODCACHE`, `NUGET_PACKAGES` or `PLAYWRIGHT_BROWSERS_PATH`. Only default paths are covered.
- The uv cache: the `detected` search already finds it.
- Documentation and rule counts: CV-DOC-6.

## Technical leads (check them, do not assume)

- A `glob` rule with `[0-9a-f][0-9a-f]` can select the Go folders.
- NuGet packages from a local feed may not be available for a new download. Say so in the rule name or the notes.

## Implementation notes (fill in after the work)

- What changed: four rules in `rules.json`, tests in `clean_rules_dev_test.go`. No Go code outside tests changed.
  - All four rules are `dir` rules: the content goes, the top folder stays. The go command expects `00` to `ff` to exist.
  - The Go path is `go-buil?\[0-9a-f][0-9a-f]`. The loader (`clUnits`) expands a path only when it holds `*` or `?`, so brackets alone match nothing. The `?` turns the expansion on.
  - The Playwright path list has the directory names from the `playwright-core` registry code, each with `-[0-9]*`. `.links` stays.
  - More programs than AC4 asks for: `nuget.exe` and `VBCSCompiler.exe` for NuGet, `node.exe` and `chrome-headless-shell.exe` for Playwright.
- How it was verified: `TestRules_Dev*` covers AC1 to AC6 on fixtures. The setup replaces `USERPROFILE`, `LOCALAPPDATA` and `APPDATA`, and stops the test when a rule path is outside the temp folder. `gofmt -l` (changed file), `go vet ./...` and `go test -short ./...` pass. `go run . rules --check rules.json` reports 35 rules and no error (one older warning about the field `chromium`).
- Known limits:
  - `clean --all` also cleans `detected` folders below `%LOCALAPPDATA%`, by name (`cache`, `logs`, `temp` and others). This search existed before this ticket. It still deletes `go-build\fuzz\<module>\...\cache` (fuzz inputs of a Go package named `cache`) and `mcp-chrome-*\Default\Cache`. Both were confirmed on a fixture. The fix belongs in `clDetectItems` in `clean.go`, outside this ticket.
  - `node.exe` is a common program. While any Node program runs, the Playwright rule is skipped.
  - The running check sees only the listed programs. Other tools that use these caches are not seen.
  - Playwright folders with a `_special` name (old revisions for some platforms) are not covered.
  - The rules were not run on the real caches.
