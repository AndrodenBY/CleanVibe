# CV-SCAN-6 — Show the real on-disk size of sparse and compressed files

| Field | Value |
|---|---|
| **Key** | CV-SCAN-6 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | scan |
| **Labels** | correctness, windows, tests |
| **Status** | To Do |
| **Source** | Real run on 2026-12-22: `scan` showed 195.4 GB in User Temp, about 177 GB of it sparse benchmark files. Sampled files used almost no disk space |
| **Depends on** | CV-CLEAN-18, CV-ORPH-9, CV-APPS-16 |
| **Files** | util.go, clean_safe.go, clean_locked.go, orphans.go, orphans_clean.go, apps_giants.go, disk_size.go, disk_size_test.go |
| **Wave** | 5 |

## Problem

**As a** user who decides what to clean by its size
**I want** the size that a delete really frees
**Need to** `count-allocated-bytes`

## Summary

CleanVibe adds the logical file size. For a sparse or NTFS-compressed file this is more than the space on disk, so `scan`, `clean`, `orphans` and the size lists promise too much.

Use the allocated size (`GetCompressedFileSizeW`) for files with the sparse or compressed attribute. Use the logical size for all other files, so normal files need no extra system call. **`move` keeps the logical size**, because a copy to another drive can need all of it. The Recycle Bin guard also keeps the logical size, because the larger number is the safe one.

## Acceptance criteria

- [ ] **AC1** Given a sparse file of 100 MB logical size with no data, when `scan` and a `clean` dry run measure its folder, then the size is under 1 MB and the file count is 1.
- [ ] **AC2** Given normal files, when they are measured, then sizes are the same as before.
- [ ] **AC3** Given `apps`, `inspect`, `apps --on-c`, `orphans` and `orphans --home`, when they show a folder with a sparse file, then they show the on-disk size.
- [ ] **AC4** Given a folder with a sparse file, when `move` checks the space, then it uses the logical size, as before.
- [ ] **AC5** Given `clean --recycle` or `orphans --clean`, when the quota guard runs, then it uses the logical size, as before.
- [ ] **AC6** (failure case) Given a file whose on-disk size cannot be read, when it is measured, then the logical size is used and the run does not stop.
- [ ] **AC7** Given a real `clean --yes` on temp folders, when it deletes a sparse file, then "freed" shows the on-disk size. Read it before the delete.
- [ ] **AC8** Given `alloc_gate_test.go` and the scan benchmark, when they run on normal files, then the allocation gate passes and the benchmark median is at most 5% slower.
- [ ] **AC-T** Tests cover AC1 to AC7 (`go test ./...` passes).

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
- How it was verified:
- Known limits:
