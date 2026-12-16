# CV-APPS-13 — Hidden giants on C: with relocation hints

| Field | Value |
|---|---|
| **Key** | CV-APPS-13 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | windows, dev-tools, safety |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-APPS-11 |
| **Files** | new `apps_giants.go`, embedded data list, tests, `docs/` |

## Problem

**As a** developer whose C: fills with .nuget, .gradle, .cargo and similar
**I want** a report of big developer and runtime folders on C: with the safest way to relocate each
**Need to** `hidden-giants-hints`

## Summary

An embedded list: folder, owning tool, size, hint. The hint is either an env var (`GRADLE_USER_HOME`, `NUGET_PACKAGES`, `CARGO_HOME`, `RUSTUP_HOME`, `npm_config_cache`), a tool setting, or a junction with `move`. Never rate as SAFE: `%LOCALAPPDATA%\Packages` (MSIX), `%LOCALAPPDATA%\Docker` and WSL VHDX (use the tool's own export or setting), `%PROGRAMDATA%\Package Cache` (installers need it). Dot-folders with secrets (`.ssh`, `.aws`, `.kube`) are listed as protected and never offered. Report only.

## Acceptance criteria

- [ ] **AC1** Given a fake `.gradle` of 2 GB, then it is listed with the env var hint.
- [ ] **AC2** Given `Packages` or `Docker`, then they are rated special with a tool-specific hint, not SAFE.
- [ ] **AC3** (negative) Given `.ssh`, then it appears only as protected, with no move suggestion.
- [ ] **AC4** Given `%USERPROFILE%\.cargo` is 1.2 GB physically on `C:` and `CARGO_HOME` is unset, then it is listed (`1.2 GB`) with guidance `prefer-env: CARGO_HOME` (junction as fallback).
- [ ] **AC5** (negative) Given `%USERPROFILE%\.ollama` is already a directory junction targeting another drive (or is under 100 MB), then it is excluded from the report.
- [ ] **AC6** (negative) No entry with an env-var hint is rated SAFE for `move` unless the env var is shown first.
- [ ] **AC7** Given `--json`, then each entry carries the folder, size, rating and hint, and the hint order is env var first.
- [ ] **AC-T** Tests for AC1-AC7 (threshold filter, junction-off-C exclusion, env-var mapping, `--json`).

## Decision notes (user approved, Q7)

Env-var hint first, junction only as fallback. Threshold: 100 MB. Skip folders that are already a junction to another drive or already relocated by their env var. Rating for these is `prefer-env`, not SAFE. Mapping table:

| Folder | Hint |
|---|---|
| `%USERPROFILE%\.cargo` | `set CARGO_HOME=D:\Dev\cargo` |
| `%USERPROFILE%\.rustup` | `set RUSTUP_HOME=D:\Dev\rustup` |
| `%USERPROFILE%\.ollama` | `set OLLAMA_MODELS=D:\AI\ollama\models` |
| `%USERPROFILE%\.gradle` | `set GRADLE_USER_HOME=D:\Dev\gradle` |
| `%USERPROFILE%\.nuget\packages` | `set NUGET_PACKAGES=D:\Dev\nuget` |
| `%LOCALAPPDATA%\pnpm\store` | `pnpm config set store-dir D:\Dev\pnpm-store` |
| `%USERPROFILE%\.vscode\extensions` | `--extensions-dir`, or junction fallback |
| `%LOCALAPPDATA%\JetBrains` | `idea.properties` (`idea.system.path`), or junction fallback |

Shown in `apps --on-c` and `--json`. Merged from the former CV-APPS-14.

## Out of scope

- Running any move. Editing env vars for the user, including the Windows Registry (`HKCU\Environment`).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
