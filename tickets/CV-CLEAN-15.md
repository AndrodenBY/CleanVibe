# CV-CLEAN-15 — Harden universal Chromium cache rule: cache magic, share-lock probe, and EBWebView depth-2

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-15 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | rules, chromium, safety |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (section 8) and `doc-recheck.md` (section 7, Q10 & follow-up to `CV-CLEAN-14` known limits) |
| **Depends on** | CV-CLEAN-14 |
| **Files** | `clean_chromium.go`, `clean_chromium_test.go`, `docs/rules.md` |

## Problem

**As a** user running `chromium-universal-cache` across Electron, CEF, and WebView2 desktop apps
**I want** cache folders verified by Chromium disk-cache magic bytes, running portable apps caught by file share-locks even when `ownerOf` has no match, and `EBWebView\Default` caches discovered safely
**Need to** `chromium-cache-hardening`

## Summary

Goal: coincidental folder layouts are never deleted, renamed tray apps are never cleaned while active, and WebView2 cache bloat is reclaimed without touching web browsers. Close the two known limits recorded in `CV-CLEAN-14` and add controlled WebView2 coverage:
1. **Binary magic check:** When verifying a Chromium disk-cache folder (`Cache`, `Cache\Cache_Data`, `GPUCache`, `Code Cache\js`, `Code Cache\wasm`, `*Dawn*Cache`, `*ShaderCache`), require at least one authentic magic header:
   - Top-level `index` starting with Blockfile `kIndexMagic` (`0xC103CAC3`, `uint32` little-endian), OR
   - Top-level `index` starting with SimpleCache `FakeIndexData` `kSimpleInitialMagicNumber` (`0xFCFB6D1BA7725C30`, `uint64` little-endian), OR
   - Any `*_0` stream entry file starting with `0xFCFB6D1BA7725C30` (`uint64` little-endian).
   *(Note: do not check `index-dir\the-real-index` for `0xFCFB6D1BA7725C30`; its header is a `base::Pickle` length prefix.)* For `Crashpad\reports`, keep `.dmp` file-only or folder verification within an already magic-verified Chromium app root.
2. **Exclusive share-lock liveness probe:** Before cleaning an app's Chromium caches, probe existing profile anchor files (`LOCK`, `Local State`, `Network\Cookies`, and `GPUCache\data_1` if present) using `CreateFileW` with `dwShareMode = 0` (immediately closed). If any probe returns `ERROR_SHARING_VIOLATION`, treat the app as running and skip all caches for that app.
3. **`EBWebView\Default` depth-2 discovery:** In addition to `%APPDATA%\*` and `%LOCALAPPDATA%\*`, check `%LOCALAPPDATA%\*\EBWebView\Default` (and `%LOCALAPPDATA%\*\EBWebView` for `Local State`), while hard-excluding standalone browser roots (`Google\Chrome`, `Microsoft\Edge`, `BraveSoftware`, `Mozilla`, `Vivaldi`, `Arc`, `Opera Software`).

## Acceptance criteria

- [ ] **AC1** Given a Chromium profile whose cache `index` has `0xC103CAC3` (LE) or `0xFCFB6D1BA7725C30` (LE), or whose `*_0` entry starts with `0xFCFB6D1BA7725C30` (LE), then the cache folder is listed.
- [ ] **AC2** (negative) Given a folder matching the 2+ profile marker names and a `Cache\index` file containing arbitrary non-magic bytes (`"not-a-cache"`), then it is rejected and untouched.
- [ ] **AC3** (failure case) Given an unregistered portable app (`custom_name.exe`, no `ownerOf` match) holds an open handle on `Network\Cookies` or `LOCK`, then the `ShareMode = 0` probe catches `ERROR_SHARING_VIOLATION` and skips the app with the running-app skip count/message.
- [ ] **AC4** Given `%LOCALAPPDATA%\PowerTool\EBWebView\Default` has valid markers and cache magic, then its allowlisted caches are listed.
- [ ] **AC5** (negative) Given `%LOCALAPPDATA%\Microsoft\Edge\User Data\Default` or `%LOCALAPPDATA%\Google\Chrome\User Data\Default`, then it is unconditionally ignored.
- [ ] **AC-T** Tests for AC1-AC5 (including real open-file handle test in `t.TempDir`) and binary magic seeds added to `FuzzChromiumSignature`.

## Decision notes (user approved)

Q10 approved: probe top-level `index` (`0xC103CAC3` or `0xFCFB6D1BA7725C30`) or `*_0` entry header (`0xFCFB6D1BA7725C30`), not `index-dir\the-real-index`.

## Out of scope

- Standalone web browser cache cleaning.
- Arbitrary recursive scans deeper than `*\EBWebView\Default`.

## Implementation notes (fill in after the work)

- Magic constants (Blockfile `0xC103CAC3`, SimpleCache `0xFCFB6D1BA7725C30`) were taken from the ticket and from memory of net/disk_cache, not re-checked against a Chromium checkout.
- What changed: `clean_chromium.go` verifies each cache folder by magic (`clCacheMagic`: top-level `index` or `*_0`; `Cache_Data`, `js`, `wasm` subfolders too). `Crashpad\reports` is listed only for an app with a verified cache. `clBusy` probes `LOCK`, `Local State`, `Network\Cookies`, `GPUCache\data_1` with share mode 0 and `clean.go` sets the "is running" skip. `<app>\EBWebView\Default` is found below `%LOCALAPPDATA%` only, with browser roots excluded (`clBrowserRoot`). `docs/rules.md` updated.
- How it was verified: new tests in `clean_chromium_test.go` (magic accepted/rejected, real open handle on `Network\Cookies` and `LOCK`, EBWebView listed/ignored, browser roots ignored), `FuzzClean_CacheMagic`; `go vet` (also `-tags crashtest`), `gofmt`, `go test -short`, full `go test -count=1`.
- Full run: `go test -count=1 ./...` hit the 10 min package timeout in `TestCLI_RunsOnThisMachine` (real-machine `scan` takes 3-4 min here, also on unchanged HEAD: 4m20 old vs 3m09 new). With `-skip TestCLI_RunsOnThisMachine` the full run passes (464 s).
- Known limits: only the first 64 directory entries are scanned for a `*_0` file. A cache with no `index` and a later `*_0` is not verified. The probe is a point-in-time check (an app may start after it). The fixed anchor list misses apps that hold none of those files.
