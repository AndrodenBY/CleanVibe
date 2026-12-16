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
- [ ] **AC-T** Tests for AC1-AC3.

## Out of scope

- Running any move. Editing env vars for the user.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
