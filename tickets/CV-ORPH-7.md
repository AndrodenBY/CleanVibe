# CV-ORPH-7 — %PATH% executable owner discovery for portable CLI toolchains

| Field | Value |
|---|---|
| **Key** | CV-ORPH-7 |
| **Type** | Story |
| **Priority** | High |
| **Component** | apps, orphans |
| **Labels** | orphans, owner, path, cli-tools |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (section 8) and `doc-recheck.md` (section 7, Q8) |
| **Depends on** | CV-APPS-8, CV-ORPH-5 |
| **Files** | `apps_owner.go`, new `apps_path.go`, `orphans_test.go`, tests |

## Problem

**As a** developer who installs CLI tools via `scoop`, `cargo install`, `uv`, `nvm`, `fnm`, or portable zips on `%PATH%`
**I want** `ownerOf` to recognize executables reachable on `%PATH%` and their ecosystem data folders
**Need to** `path-owner-discovery`

## Summary

So `cleanvibe orphans` never misclassifies active `%APPDATA%` or `%LOCALAPPDATA%` folders (such as `uv`, `npm`, `pnpm`, `go-build`, `rustup`, or `scoop`) as uninstalled leftovers. Portable CLI tools rarely write Windows Uninstall registry keys. Extend owner discovery to split `%PATH%` (`filepath.SplitList(os.Getenv("PATH"))`), skip missing/offline directories and Windows system dirs (`%WINDIR%\System32`, `%WINDIR%`, `PowerShell` inbox paths), and collect `.exe` / `.cmd` / `.bat` stems plus parent folder names (for example `...\scoop\shims\...` -> `scoop`, `...\.cargo\bin\cargo.exe` -> `cargo` / `rustup`, `uv.exe` -> `uv`, `node.exe` -> `npm` / `node-gyp`, `go.exe` -> `go` / `go-build`, `pnpm.exe` -> `pnpm`). Feed these known CLI owners into `ownerOf` so `orphans` treats their cache/config directories as owned by active tools.

## Acceptance criteria

- [ ] **AC1** Given `uv.exe` exists in a folder on `%PATH%` and has no registry Uninstall entry, then `%LOCALAPPDATA%\uv` and `%APPDATA%\uv` resolve an active owner and are not listed by `orphans`.
- [ ] **AC2** Given `node.exe` or `npm.cmd` is on `%PATH%`, then `%LOCALAPPDATA%\npm-cache` and `%APPDATA%\npm` are not listed as orphans.
- [ ] **AC3** (negative) Given a `%PATH%` folder contains `foo.exe` (3 chars) or `go.exe`, short-name matching uses exact/ecosystem token rules so unrelated folders like `%APPDATA%\Google` or `%APPDATA%\foobar` are not falsely claimed by `go.exe` or `foo.exe`.
- [ ] **AC4** (failure case) Given `%PATH%` contains malformed quotes, empty segments, duplicate entries, or a path on an unplugged drive `E:\bin`, discovery skips bad segments without failing or hanging.
- [ ] **AC-T** Unit tests with synthetic `PATH` environments in `t.Setenv("PATH", ...)` covering AC1-AC4.

## Decision notes (user approved)

Q8 approved: add `%PATH%` binary owner discovery as `CV-ORPH-7` on top of the `CV-ORPH-5` branch vocabulary.

## Out of scope

- Listing every single tiny `%PATH%` `.exe` in default `cleanvibe apps` output (use for `ownerOf` suppression unless `--details` / toolchain flags request it).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
