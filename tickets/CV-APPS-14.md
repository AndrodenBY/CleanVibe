# CV-APPS-14 — Surface C: toolchain & AI data giants with env-var-first relocation hints

| Field | Value |
|---|---|
| **Key** | CV-APPS-14 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | apps, c-drive, dev-caches, ux |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (section 8) and `doc-recheck.md` (section 7, Q7: env-var hint first, junction as fallback) |
| **Depends on** | CV-APPS-11 |
| **Files** | `apps.go`, new `apps_toolchains.go`, tests, `docs/move.md` |

## Problem

**As a** user keeping `C:` reserved for the OS
**I want** multi-hundred-megabyte developer and AI stores sitting on `C:` (such as `.cargo`, `.rustup`, `.ollama`, `.gradle`, `.nuget`) surfaced alongside `C:` apps with their native environment-variable relocation setting shown first
**So that** I know what is eating `C:` inside my home profile and relocate those stores using their supported environment variables before falling back to directory junctions.

## Summary

Scan a curated table of known high-growth toolchain/model directories physically residing on `C:` (above a 100 MB threshold, skipping any directory that is already a junction/reparse point targeting another drive or already relocated via its env var):
- `%USERPROFILE%\.cargo` -> hint: `set CARGO_HOME=D:\Dev\cargo`
- `%USERPROFILE%\.rustup` -> hint: `set RUSTUP_HOME=D:\Dev\rustup`
- `%USERPROFILE%\.ollama` -> hint: `set OLLAMA_MODELS=D:\AI\ollama\models`
- `%USERPROFILE%\.gradle` -> hint: `set GRADLE_USER_HOME=D:\Dev\gradle`
- `%USERPROFILE%\.nuget\packages` -> hint: `set NUGET_PACKAGES=D:\Dev\nuget`
- `%LOCALAPPDATA%\pnpm\store` -> hint: `pnpm config set store-dir D:\Dev\pnpm-store`
- `%USERPROFILE%\.vscode\extensions` -> hint: `--extensions-dir` or junction fallback
- `%LOCALAPPDATA%\JetBrains` -> hint: `idea.properties` (`idea.system.path`) or junction fallback

Display these in `apps --on-c` (and `--json`) with rating `prefer-env` (native env/config hint shown first, junction noted only as fallback) rather than rating them `safe` for blind `cleanvibe move`.

## Acceptance criteria

- [ ] **AC1** Given `%USERPROFILE%\.cargo` is 1.2 GB physically on `C:` and `CARGO_HOME` is unset, then `apps --on-c` lists `.cargo` (`1.2 GB`) with guidance `prefer-env: CARGO_HOME` (junction fallback).
- [ ] **AC2** (negative) Given `%USERPROFILE%\.ollama` is already a directory junction targeting `D:\AI\ollama` (or is under 100 MB), then it is excluded from `C:` stowaways.
- [ ] **AC3** (negative) None of the `prefer-env` entries are labeled `SAFE` for `move` without showing the native environment variable first.
- [ ] **AC-T** Unit tests for threshold filtering, junction-off-C exclusion, env-var hint mapping, and `--json` serialization.

## Decision notes (user approved)

Q7 approved: env-var hint first (`CARGO_HOME`, `OLLAMA_MODELS`, `GRADLE_USER_HOME`, `NUGET_PACKAGES`); junction listed only as fallback.

## Out of scope

- Automatically mutating user/system environment variables in the Windows Registry (`HKCU\Environment`).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
