# CV-CORRAL-1 — corral --scan: detect root dumps (read only)

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-1 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | orphans |
| **Labels** | windows, detection, read-only |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-APPS-9, CV-MOVE-10 |
| **Files** | new `corral_scan.go`, `main.go` (one case line), tests, `docs/corral.md` |

## Problem

**As a** user whose installer spilled files into D:\Apps
**I want** to see which loose items in an app root belong together and to which app
**Need to** `corral-scan`

## Summary

For each container root (D10): list direct children that are not a single self-contained app folder. Signals, strongest first: (1) a registry `InstallLocation` or uninstaller path equal to the root; (2) MSI component paths (`msiPaths`, `apps_install.go:189`); (3) structure: loose `.exe`, `.dll`, `.pak`, `.asar` or generic folders (`bin`, `lib`, `resources`, `locales`, `plugins`, `_internal`) at the root; (4) PE `VersionInfo` (ProductName, CompanyName) plus creation-time bursts. Output: clusters with a score, the guessed app name and the reasons, like the orphan report. The index of known folders is kept under `%LOCALAPPDATA%\cleanvibe\`, never in the root. Run on real data read-only and review with the user before CV-CORRAL-2. No `unins000.dat` parsing (D14).

## Acceptance criteria

- [ ] **AC1** Given a root with `bin`, `locales` and 40 files with one ProductName, then one cluster is reported with that name and the reasons.
- [ ] **AC2** (negative) Given a root with only proper app folders, then nothing is reported.
- [ ] **AC3** Given two dumps with different ProductName, then two clusters are reported, not one.
- [ ] **AC4** (failure case) Given an unreadable file or a missing version resource, then the item is listed as unknown and the scan completes.
- [ ] **AC5** Given the scan, then no file under the root is created, changed or removed.
- [ ] **AC-T** Tests for AC1-AC5 with a temp root.

## Decision notes (user approved)

D10 and D14 approved. Roots come from `roots.txt` (guardrails in CV-APPS-9). Do not parse `unins000.dat`. Use `unins000.exe` presence, the Uninstall registry match and NTFS creation-time clustering. Dry run is the only mode of this ticket. Keep CORRAL separate from MOVE: no junctions, many items per cluster (D12).

## Out of scope

- Moving files. Healing references.

## Additional acceptance criteria (doc recheck, user approved)

- [ ] **AC6** (offline-root guard) Given a root in `%APPDATA%\CleanVibe\roots.txt` that is on an offline volume, then `orphans --clean --yes` aborts with a message unless the user overrides it.
- [ ] **AC7** (sibling immunity, "Gate 0") Given a subfolder `D:\Apps\X` that has its own registry Uninstall hit, a `unins*.exe`, or a self-named `X.exe`, then it is never clustered into a root spill.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
