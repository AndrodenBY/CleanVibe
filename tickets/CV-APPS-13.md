# CV-APPS-13 — Hidden giants on C: with relocation hints

| Field | Value |
|---|---|
| **Key** | CV-APPS-13 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | apps |
| **Labels** | windows, dev-tools, safety |
| **Status** | Done |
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

- [x] **AC1** Given a fake `.gradle` of 2 GB, then it is listed with the env var hint.
- [x] **AC2** Given `Packages` or `Docker`, then they are rated special with a tool-specific hint, not SAFE.
- [x] **AC3** (negative) Given `.ssh`, then it appears only as protected, with no move suggestion.
- [x] **AC4** Given `%USERPROFILE%\.cargo` is 1.2 GB physically on `C:` and `CARGO_HOME` is unset, then it is listed (`1.2 GB`) with guidance `prefer-env: CARGO_HOME` (junction as fallback).
- [x] **AC5** (negative) Given `%USERPROFILE%\.ollama` is already a directory junction targeting another drive (or is under 100 MB), then it is excluded from the report.
- [x] **AC6** (negative) No entry with an env-var hint is rated SAFE for `move` unless the env var is shown first.
- [x] **AC7** Given `--json`, then each entry carries the folder, size, rating and hint, and the hint order is env var first.
- [x] **AC-T** Tests for AC1-AC7 (threshold filter, junction-off-C exclusion, env-var mapping, `--json`).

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

- What changed: new `apps_giants.go` (embedded rule table, `giants()`, `printGiants`, `jsonOnC`). `apps --on-c` prints a giants section after the apps and accepts `--json` (`{"apps","giants"}`). `stowaway` got json tags. README section. `onCRun` in `apps_stowaways_test.go` now sets `USERPROFILE` and `PROGRAMDATA` to temp folders.
- How it was verified: `TestApps_Giants*` in `apps_giants_test.go` (fake profile, seams `giantSizeFn` and `offCFn`). go vet (both tags), gofmt, short and full suite.
- Known limits: the folder is not checked to be on C: (only the junction-off-C test). Env-var exclusion looks at the volume of the variable. WSL disks are only a hint in the `Packages` row (no `ext4.vhdx` scan). Size is a full walk per folder.
