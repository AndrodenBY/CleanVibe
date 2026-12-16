# CV-CLEAN-15 — Harden universal Chromium cache rule: cache magic, share-lock probe, and EBWebView depth-2

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-15 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | rules, chromium, safety |
| **Status** | To Do |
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

- Verify the Blockfile and SimpleCache magic constants against the Chromium source before coding.
- What changed:
- How it was verified:
- Known limits:
