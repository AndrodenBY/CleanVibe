# CV-CLEAN-14 — Universal Chromium cache rule with signature check

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-14 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | rules, safety |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | none |
| **Files** | `rules.json`, `clean_rules.go`, new `clean_chromium.go`, tests, `docs/rules.md` |

## Problem

**As a** user with dozens of Electron apps
**I want** one rule that cleans verified Chromium cache folders in every app folder
**Need to** `chromium-universal-cache`

## Summary

Today each app has its own rule (`rules.json:24-31`). Add a rule kind that scans first-level folders of `%APPDATA%` and `%LOCALAPPDATA%` and cleans the set `Cache`, `Code Cache`, `GPUCache`, `DawnCache`, `DawnGraphiteCache`, `DawnWebGPUCache`, `GrShaderCache`, `ShaderCache`, `Crashpad\reports` only when the folder has a Chromium signature (`Local State` or `Preferences`, and `Local Storage` or `Network`). Owner check via `ownerOf`: skip while an app of that name or exe runs (existing running check). Deny list, keep list and dry run apply as for other rules. Not `Local Storage`, `IndexedDB`, `Session Storage`, `Cookies`.

## Acceptance criteria

- [x] **AC1** Given a folder with the signature and a `GPUCache`, then the dry run lists `GPUCache`.
- [x] **AC2** (negative) Given a folder named `Cache` inside a non-Chromium app (no signature), then it is untouched.
- [x] **AC3** (negative) Given `Local Storage` or `Cookies`, then they are never listed.
- [x] **AC4** (failure case) Given the app is running, then its caches are skipped with the usual message.
- [x] **AC-T** Tests for AC1-AC4; add the signature check to the fuzz seeds.

## Decision notes (user approved)

D13 approved: on by default. Signature needs 2 or more profile markers (for example `Local State`, `Preferences`, `Local Storage`, `Network`) plus the expected structure or file magic inside the cache folder (for example Chromium cache index files). Restrict strictly to first-level folders of `%APPDATA%` and `%LOCALAPPDATA%`. Add negative AC: a folder with only one marker is untouched.

## Out of scope

- Per-app rules that exist already. Browsers' profile data.

## Implementation notes (fill in after the work)

- What changed: `rules.json` has the new rule `chromium-universal-cache` (`"chromium":true`, paths `%APPDATA%\*` and `%LOCALAPPDATA%\*`, safe). `clean_rules.go`: field `Chromium`; `units()` lists the verified cache folders. New `clean_chromium.go`: signature check (2+ of Local State, Preferences, Local Storage, Network, plus one cache layout: Cache\Cache_Data, Cache\index, Code Cache\js/wasm, GPUCache\index/data_0), first level only, links skipped, fixed cache list (never Local Storage, IndexedDB, Session Storage, Cookies). `clean.go`: one item per app (so the running check is per app, exe = folder name), paths already owned by an earlier per-app rule are dropped (no double count). `docs/rules.md` has a new section and an example (docs test parses it).
- How it was verified: new `clean_chromium_test.go` (AC1, AC3 positive; AC2, one-marker, no-shape, second-level, file-not-folder negative; AC4 running skip; keep list; link; overlap with per-app rule) with fake APPDATA/LOCALAPPDATA. Fuzz seeds in `FuzzChromiumSignature`. `go vet`, `go test -short ./...` and full `go test ./...` (209 s) pass.
- Known limits: running check uses `<folder>.exe` plus the top-level exes of the owning installed app (via `ownerOf`, needs a match in the app list; `apps_owner.go` now keeps exes per app). No file-magic check, only folder layout. Items show as `Chromium app cache: <folder>`.
