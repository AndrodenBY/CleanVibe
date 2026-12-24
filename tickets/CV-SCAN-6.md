# CV-SCAN-6 — Show the real on-disk size of sparse and compressed files

| Field | Value |
|---|---|
| **Key** | CV-SCAN-6 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | scan |
| **Labels** | correctness, windows, tests |
| **Status** | Done |
| **Source** | Real run on 2026-12-22: `scan` showed 195.4 GB in User Temp, about 177 GB of it sparse benchmark files. Sampled files used almost no disk space |
| **Depends on** | CV-CLEAN-18, CV-ORPH-9, CV-APPS-16 |
| **Files** | util.go, clean_safe.go, clean_locked.go, orphans.go, orphans_clean.go, apps_giants.go, disk_size.go, disk_size_test.go, apps_inspect.go, internal/orphan/score.go, scan_bench_test.go |
| **Wave** | 5 |

## Problem

**As a** user who decides what to clean by its size
**I want** the size that a delete really frees
**Need to** `count-allocated-bytes`

## Summary

CleanVibe adds the logical file size. For a sparse or NTFS-compressed file this is more than the space on disk, so `scan`, `clean`, `orphans` and the size lists promise too much.

Use the allocated size (`GetCompressedFileSizeW`) for files with the sparse or compressed attribute. Use the logical size for all other files, so normal files need no extra system call. **`move` keeps the logical size**, because a copy to another drive can need all of it. The Recycle Bin guard also keeps the logical size, because the larger number is the safe one.

## Acceptance criteria

- [x] **AC1** Given a sparse file of 100 MB logical size with no data, when `scan` and a `clean` dry run measure its folder, then the size is under 1 MB and the file count is 1.
- [x] **AC2** Given normal files, when they are measured, then sizes are the same as before.
- [x] **AC3** Given `apps`, `inspect`, `apps --on-c`, `orphans` and `orphans --home`, when they show a folder with a sparse file, then they show the on-disk size.
- [x] **AC4** Given a folder with a sparse file, when `move` checks the space, then it uses the logical size, as before.
- [x] **AC5** Given `clean --recycle` or `orphans --clean`, when the quota guard runs, then it uses the logical size, as before.
- [x] **AC6** (failure case) Given a file whose on-disk size cannot be read, when it is measured, then the logical size is used and the run does not stop.
- [x] **AC7** Given a real `clean --yes` on temp folders, when it deletes a sparse file, then "freed" shows the on-disk size. Read it before the delete.
- [x] **AC8** Given `alloc_gate_test.go` and the scan benchmark, when they run on normal files, then the allocation gate passes and the benchmark median is at most 5% slower.
- [x] **AC-T** Tests cover AC1 to AC7 (`go test ./...` passes).

## Out of scope

- Hard links: deleting one name of a file frees nothing.
- Files compressed by Windows CompactOS, which carry no compressed attribute.
- Scan speed: CV-SCAN-5. That ticket and this one share files, so they cannot share a wave.
- Documentation: CV-DOC-6.

## Technical leads (check them, do not assume)

- `FileInfo.Sys()` holds the attributes from the folder listing (`*syscall.Win32FileAttributeData`). Checked on 2026-12-22 for `os.ReadDir`.
- OneDrive files that are online only can have the sparse attribute. Check that the size call does not start a download.

## Implementation notes (fill in after the work)

- What changed:
  - `disk_size.go` (new): `onDisk` gives the allocated size (`GetCompressedFileSizeW`) for files with the sparse or compressed attribute, else the logical size. `diskSize` is the folder walk for the listing commands.
  - `dirSizeFn` and `giantSizeFn` use `diskSize`. This covers `apps`, `apps --on-c`, `orphans --home` and the shared folders of `inspect`. The code of `dirSize` is unchanged and `move` still calls it.
  - `clean`: `eat` and `locked` read the on-disk size before they delete or empty the file. The Recycle Bin batch keeps the logical size for the guard.
  - `orphans`: `Size` stays logical for the quota guard and the user-data limit (a database folder over 50 MB). Otherwise a sparse database could become cleanable. Only the shown size changes.
  - Three files were added to `Files`. `internal/orphan/score.go` has the new field `Facts.Disk`. `apps_inspect.go` shows it (AC3). In `scan_bench_test.go` the reference size and the prototype walk used logical sizes, so the sparse tree would fail.
- How it was verified:
  - AC1 to AC7: `disk_size_test.go`. It also covers a compressed file, `--reclaim`, and that `diskSize` and `dirSize` agree on links, a file root and a missing path.
  - Full suite, in parts: 600 top-level tests, 595 pass, 5 skip, 0 fail. `go test ./internal/...`, `gofmt`, `go vet` and `go vet -tags crashtest` pass.
  - AC8: allocation gate at the original counts (2 and 4). `scripts/bench.ps1 -Base main`, alternating rounds, total CPU load 23% to 41% (sampled before, between and after the runs). Medians against `main`: `clDetectItems` -0.3% (20 rounds, spread about 40%), `dirSizes8Many` -9.7% (small) and -39.7% (deep), `serial1` -16.4% and -44.4% (30 rounds). A first version was 7% to 16% slower in `DirSize`, because of one more allocation per file. It was replaced.
  - Lead 1 (attributes from the folder listing): confirmed by the tests, with `os.ReadDir`, `WalkDir` and `os.Root`.
  - Lead 2 (cloud files): checked with a Cloud Files placeholder of 50 MB that had no provider running. The size call returned 0 at once and the file stayed online only. A normal read failed with "provider is not running", so a download attempt would have shown.
  - Real data: read-only `scan --only temp-user` on this PC. `main` shows 214.1 GB, this branch 36.9 GB, with the same files (1.32 million).
- Known limits:
  - Many sparse or compressed files make the scan slower: each one needs a size call of about 0.1 ms. The Temp scan above took 38 s and 39 s on `main` and 121 s on this branch. At least 484,000 of its files are sparse, almost all from the folder `cleanvibe-shape-*`, a test fixture of this repo. Normal files do not pay this cost (AC8).
  - A cloud file that is online only did not show the sparse attribute in that check (attributes 0x400020). It keeps its logical size, as before, although it uses no disk space.
  - An item that uses 0 bytes on disk is not listed by `scan`, and a detected folder of 0 bytes is not offered by `clean`. The existing filters drop size 0.
  - `apps` shows the size from the registry or Steam when there is one. Only measured sizes change.
  - In a real `clean`, the size of a sparse or compressed file is read by path. A folder swap at that moment can give a wrong number, but not a wrong delete.
