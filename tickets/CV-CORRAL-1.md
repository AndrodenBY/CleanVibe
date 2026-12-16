# CV-CORRAL-1 — corral --scan: detect root dumps (read only)

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-1 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | orphans |
| **Labels** | windows, detection, read-only |
| **Status** | Done |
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

- [x] **AC1** Given a root with `bin`, `locales` and 40 files with one ProductName, then one cluster is reported with that name and the reasons.
- [x] **AC2** (negative) Given a root with only proper app folders, then nothing is reported.
- [x] **AC3** Given two dumps with different ProductName, then two clusters are reported, not one.
- [x] **AC4** (failure case) Given an unreadable file or a missing version resource, then the item is listed as unknown and the scan completes.
- [x] **AC5** Given the scan, then no file under the root is created, changed or removed.
- [x] **AC-T** Tests for AC1-AC5 with a temp root.

## Decision notes (user approved)

D10 and D14 approved. Roots come from `roots.txt` (guardrails in CV-APPS-9). Do not parse `unins000.dat`. Use `unins000.exe` presence, the Uninstall registry match and NTFS creation-time clustering. Dry run is the only mode of this ticket. Keep CORRAL separate from MOVE: no junctions, many items per cluster (D12).

## Out of scope

- Moving files. Healing references.

## Additional acceptance criteria (doc recheck, user approved)

- [x] **AC6** (sibling immunity, "Gate 0") Given a subfolder `D:\Apps\X` that has its own registry Uninstall hit, a `unins*.exe`, or a self-named `X.exe`, then it is never clustered into a root spill.

## Implementation notes (fill in after the work)

- What changed: new `corral_scan.go` (`corral --scan`, read only; clusters by MSI component, PE ProductName via version.dll, creation-time burst for items without a version resource; sibling immunity), `main.go` (case + usage), `docs/corral.md`, `Corral` test feature added to `naming_test.go`, `docs/testing.md` and `scripts/test.ps1`.
- How it was verified: `corral_scan_test.go` (10 tests, AC1-AC6 positive and negative, real version.dll on cmd.exe, tree snapshot for AC5); `go vet` (also `-tags crashtest`), `go test -short`, full suite once.
- Known limits: no index file is written (read only ticket). A root that is a registry entry's own install folder (InstallLocation, uninstaller or icon folder) is skipped whole: found on real data, C:\msys64 (MSYS2 launchers, uninstall.exe) was a false positive. Creation-time attach is a 5 minute heuristic. Only items with `.exe .dll .pak .asar` and 6 generic folder names count. A single loose file is not a cluster. No `--json`. Not run on real data: this machine has no roots (review with the user is still due before CV-CORRAL-2).
