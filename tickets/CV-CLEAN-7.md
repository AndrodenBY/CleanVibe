# CV-CLEAN-7 — Add more known paths as rules

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-7 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | rules, windows, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` section 5 |
| **Depends on** | CV-CLEAN-2, CV-CLEAN-3 |
| **Files** | `rules.json`, `clean_rules_test.go` |

## Problem

**As a** user with a full C: drive
**I want** the cleaner to know browser, Electron, crash dump and Windows Update leftovers
**Need to** `more-known-path-rules`

## Summary

Add rules written for CleanVibe: Explorer thumbnail cache, WER reports and crash dumps (user and admin), Windows Update leftovers (`SoftwareDistribution\Download`), Chrome, Edge and Firefox caches (multi-profile, cache only, never cookies, history or passwords), Electron apps (Code, Cursor, Windsurf, VSCodium, Discord, Slack, Zoom, Claude), and developer caches (npm, pip, NuGet http cache, Yarn). Every app rule lists its `exes`. System rules set `admin`. Rules that remove data with a re-download or rebuild cost set `safe: false`.

## Acceptance criteria

- [x] **AC1** Given the embedded rules, when loaded, then rules with ids `chrome`, `edge`, `firefox`, `thumbnails`, `wer-user`, `wer-system`, `windows-update` and at least 6 Electron app rules exist.
- [x] **AC2** Given the browser rules, when their paths are scanned for the strings `Cookies`, `History`, `Login Data`, `Web Data`, then none appears.
- [x] **AC3** Given every rule with a path under `%WINDIR%` or `%PROGRAMDATA%`, when loaded, then `admin` is true.
- [x] **AC4** (failure case) Given every expanded path of every embedded rule, when checked with the deny list, then no rule path or child is denied by mistake and no rule targets a drive root or profile root. A bad rule fails the test.
- [x] **AC5** Given every rule with `exes`, when loaded, then each exe name ends with `.exe`.
- [x] **AC-T** Tests cover AC1–AC5 (`go test ./...` passes). A real `scan` on the dev machine shows the new items (dry only).

## Out of scope

- Registry MRU keys, Recycle Bin empty, DNS flush, Prefetch.

## Implementation notes (fill in after the work)

- What changed: Added rules: thumbnails, WER user/system, crash and memory dumps, Windows Update download, Chrome/Edge (profiles + shared), Firefox, 8 Electron apps, npm/pip/NuGet/Yarn caches, pnpm and Gradle (not safe).
- How it was verified: TestEmbeddedRulesValid, TestRuleSafety (admin flag, no cookies/history strings, deny list does not hit any rule path). Real scan on this machine lists them.
- Known limits: Paths checked by scan on this machine only; Zoom and Windsurf paths not confirmed on a machine that has them. Windows.old and Prefetch not added.
