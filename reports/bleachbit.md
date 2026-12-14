# BleachBit study: ideas for CleanVibe

Source: github.com/bleachbit/bleachbit (shallow clone, read only, nothing run).
Paths below are inside that repo. CleanVibe refers to `cleanvibe/main.go` (303 lines).

## 1. How BleachBit works

### Rules are data (CleanerML)
- One XML file per app in `cleaners/` (about 100 files). Examples: `google_chrome.xml`, `firefox.xml`, `windows_explorer.xml`.
- A file has `<cleaner id os>`, a `<label>`, optional `<running>` tags, `<var>` blocks, and `<option>` blocks.
- Each `<option>` has a label, a description, an optional `<warning>`, and a list of `<action>` tags.
- The user picks options, not folders. Example: "Chrome / Cache" or "Explorer / Thumbnails".
- Parser: `bleachbit/CleanerML.py`. Files with a world-writable path are rejected (`reject_world_writable`, `is_trusted_cleaner`).
- `os="windows"` on a cleaner, var value or action filters by platform.

### Actions (`bleachbit/Action.py`)
- `delete` and `shred` act on files. Both share `FileActionProvider`.
- `search=` picks how paths are found:
  - `file`: one exact path.
  - `glob`: a wildcard pattern.
  - `walk.files`: all files below a folder, folder kept, subfolders kept.
  - `walk.all`: all files and subfolders, top folder kept.
  - `walk.top`: contents and the top folder.
  - `deep`: scan a whole tree (used for things like thumbs).
- Filters on the found paths: `regex`/`nregex` (file name), `wholeregex`/`nwholeregex` (full path), `type="f"|"d"`.
- Other actions: `winreg` (delete key or value), `truncate`, `ini`, `json` (remove one key), `sqlite.vacuum`, `process` (run a command), `process.terminate` (kill by exe name), `win.shell.change.notify`, and app-specific ones (`chrome.history`, `mozilla.url.history`, `cookie`).
- New action types register themselves (`PluginMount`, `action_key`).

### Paths and variables
- Windows env vars (`%LocalAppData%`, `%AppData%`, `%WinDir%`, `%CommonAppData%`, `%Temp%`) go through `os.path.expandvars`. `~` is expanded too (`Action.py` `_set_paths`).
- `%WindowsSystem%` is a special multi-value var. It expands to System32 and, on 64-bit, also Sysnative or SysWOW64 (`Windows.expand_windows_system_vars`).
- `$$name$$` is a multi-value `<var>` defined in the XML. Several values times several vars gives a product of paths (`expand_multi_var`).
  - Example: Chrome `profile` = `...\User Data\Default` plus glob `...\User Data\Profile *`. One rule then covers all profiles.
  - Example: Edge/Chrome `base` lists Stable, Beta, Canary dirs once.
- Paths get `normpath` on Windows and de-duplicated.

### Engine
- `Cleaner.py` lists cleaners, options and special built-in options (`tmp`, `logs`, `memory_dump`, `prefetch`, `recycle_bin`, `updates`, `muicache`, `clipboard`, `free_disk_space`). Windows ones are in `get_commands()`.
- Each action yields `Command` objects (`Command.py`): `Delete`, `Truncate`, `Winreg`, `Function`, `Shred`. A command has `execute(really_delete)`. The same code runs in preview and in clean mode.
- `Worker.py` runs the commands, catches errors per command, counts bytes, files, special ops and errors, and prints a summary. One bad command does not stop the run (`Worker.execute`, ~line 115).
- Order: normal ops, deep scan, then slow ops (memory, free space wipe).

### Deletion (`FileUtilities.py`)
- `delete()` handles file, dir, symlink, junction, `.lnk` and FIFO. A link is removed, never followed.
- Windows read-only attribute is cleared first (`_remove_windows_readonly`).
- Paths use the `\\?\` prefix for long names (`extended_path`).
- Windows delete runs under a parent-directory lock handle (`Windows.with_parent_lock`). This blocks a swap of a folder for a junction between check and delete (TOCTOU). `top=` pins the walked folder.
- Shred is optional: overwrite, rename to random name, then remove. Skipped for hard links.
- Locked file (winerror 32):
  1. Try to truncate it to 0 bytes (`_truncate_locked_file`). This frees the space even if the file stays.
  2. Then `Command.Delete.execute` calls `Windows.delete_locked_file` = `MoveFileExW(..., MOVEFILE_DELAY_UNTIL_REBOOT)`.
  3. It refuses the reboot-delete if the folder is writable by others (`reboot_delete_allowed`).
- Dir not empty (errno ENOTEMPTY or winerror 145) is logged as info, not an error.

### Whitelist
- `FileUtilities.whitelisted()` runs inside `Command.Delete.execute`, so every delete is checked.
- User keeps files or folders (`options.get_whitelist_paths`). Compare is case-insensitive on Windows, 8.3 short names are turned into long names, Sysnative is mapped to System32.
- Built in: `%TEMP%` and `%WinDir%\Temp` roots themselves are never deleted, only their contents (`_windows_preserved_temp_dir`).

### Sizes, preview, report
- Size: `getsize()` uses `FindFilesW` on Windows (fast, handles odd access errors), `st_blocks*512` on Linux. A directory scan can pass the size along so no second call is needed (`scan_size`).
- Preview is the same command run with `really_delete=False`. Each result is `{label, size, n_deleted, n_special, path}`.
- Output line per item: `Delete 1.2MB C:\...\file`. Final lines: "Disk space to be recovered" or "recovered", "Files to be deleted", "Special operations", "Errors".
- Walk results are cached for repeat listings (`CACHEABLE_SEARCHERS`), and the cache is cleared at run start and end.

### Running apps
- `<running type="exe" same_user="true">chrome.exe</running>` in the XML. Also `type="pathname"` (a lock file such as `SingletonLock`).
- `Worker.clean_operation` (~line 216) checks `is_process_running()` for a real run only. If running it prints "cannot be cleaned because it is currently running. Close it, and try again." and skips that cleaner. Preview still works.
- `process.terminate` exists, but is used rarely (Explorer for thumbnails), with `same_user`.

### Admin elevation
- `Windows.elevate_privileges(uac)`: if already admin, enable SeBackup and SeRestore. If not, relaunch itself with a UAC prompt (`--no-uac` stops the loop). Skipped if the script is on a network drive.
- Admin-only features say so and skip: `delete_updates()` warns "Administrator privileges are required" and returns when not admin.
- As admin, link handling is stricter (junction skipped with a warning, `Action.walk`).

## 2. What BleachBit does better than CleanVibe

1. Rules are data. Adding an app is an XML edit, not a recompile.
2. Per-app, per-option control. CleanVibe is all-or-nothing per folder.
3. Multi-profile and multi-variant paths (`Profile *`, Beta/Canary).
4. Running-app check. CleanVibe just lets locked files fail.
5. Locked files: truncate, then delete at reboot. CleanVibe skips silently.
6. Link safety. `main.go:140` calls `os.RemoveAll` with no parent lock, no junction check, and no deny list for roots.
7. Whitelist and protected roots (never delete the Temp folder itself).
8. Per-item results with sizes, error counts and a clear summary.
9. Not only files: registry MRU keys, JSON keys, SQLite vacuum, Recycle Bin, DNS cache, Windows Update leftovers.
10. Admin handling and clear messages when a rule needs admin.
11. Tests (`tests/`) for rules and edge cases.

## 3. What BleachBit does worse (or what CleanVibe does better)

1. No app move feature. CleanVibe `move` (copy, verify, rename, junction, registry) has no BleachBit equivalent.
2. No installed-app list with sizes (`apps`).
3. No discovery. BleachBit only cleans known paths. CleanVibe's name heuristic (`main.go:105`) finds unknown Cache/Logs/Temp folders. Keep it, but as a separate "detected" tier.
4. Heavy: Python, GTK, pywin32, thousands of lines for path safety. CleanVibe is one static Go binary.
5. Rules for Windows are old in places: Windows XP, IE, Silverlight, Flash, Dr Watson, Gears. Many are dead weight.
6. Not packaged-app aware. Few rules for `%LocalAppData%\Packages\*` (UWP apps).
7. Heuristic-free sizing is slow on big trees (Python walk), and the GUI is the main interface. CleanVibe is a simple CLI that is easy to script.
8. The preview does not detect which cleaner is "safe by default". Some options are risky (cookies, history). The user must read warnings.

## 4. Ranked improvements for CleanVibe

### 1. Rules as a data file (highest value)
- Embed a `rules.json` (or YAML) with `go:embed`, and let `%APPDATA%\CleanVibe\rules.json` add or override rules.
- Minimal schema:
  ```json
  {"id":"chrome","name":"Google Chrome","running":["chrome.exe"],
   "vars":{"profile":["%LocalAppData%\\Google\\Chrome\\User Data\\Default",
                      "%LocalAppData%\\Google\\Chrome\\User Data\\Profile *"]},
   "options":[{"id":"cache","safe":true,
     "actions":[{"walk":"all","path":"$profile\\Cache"},
                {"walk":"all","path":"$profile\\Code Cache"},
                {"glob":"$profile\\Network\\Network Persistent State"}]}]}
  ```
- Support only four search kinds: `file`, `glob`, `walk.files`, `walk.all`. Skip regex filters and deep scan at first.
- Use `os.ExpandEnv`-style expansion for `%VAR%` (write a small `%NAME%` replacer) and `filepath.Glob`.
- Add a `safe` flag: `clean` runs only `safe` options by default. Cookies, history, passwords are never safe.
- Keep the current hardcoded list as the first rules file, then grow it.

### 2. Running-app check
- Each rule lists `running` exe names. Before cleaning, list processes once (`tasklist /fo csv /nh`, or the Toolhelp32 API through `golang.org/x/sys/windows`).
- If running: skip that rule and print "chrome.exe is running, skipped". Do not kill by default. Add `--kill` later, same-user only.

### 3. Safer deletion
- Never delete the root folder, only contents (CleanVibe already does this at `main.go:138`). Add a hard deny list: drive roots, `%USERPROFILE%`, `%WINDIR%` itself, `Program Files`, `Documents`, `Desktop`.
- Do not follow junctions or symlinks. Use `os.Lstat`, and if the entry is a reparse point, remove the link only. Never recurse into it. I did not verify how `os.RemoveAll` treats a junction. Test it on a real junction before you trust it.
- Clear the read-only attribute before remove (`windows.SetFileAttributes`).
- Add a whitelist file (`keep.txt`, one path per line, case-insensitive, prefix match).
- Add an age filter for Temp (skip files modified in the last 24 hours). Active installers keep temp files.

### 4. Locked-file handling
- Detect error `ERROR_SHARING_VIOLATION` (32) and `ERROR_ACCESS_DENIED` (5). Count them, do not hide them (`main.go:139` hides them today).
- Step 1: try truncate to 0 bytes. This frees space now.
- Step 2: with `--reboot-delete`, call `MoveFileEx(path, nil, MOVEFILE_DELAY_UNTIL_REBOOT)` (admin needed for most paths). Refuse it if the parent folder is user-writable by others.
- Report "N files locked, X MB freed by truncate, Y queued for reboot".

### 5. Preview and reporting
- Print one line per rule/option with size and file count, not only per folder. Add `--verbose` for each file.
- Keep a `Result{Path, Size, Deleted, Err}` struct for each item, like BleachBit's `ret` dict. Run the same code with `dry=true`.
- Final summary: space recovered, files deleted, files locked, errors, skipped (running, whitelisted). Add `--json` for scripting.
- Size from `WalkDir` + `Info()` is fine. If it is slow, use `FindFirstFile` data (it already holds the size) to skip one stat per file.
- Compute the size once during scan and reuse it (BleachBit's `scan_size`), instead of walking again at `main.go:142`.

### 6. Admin handling
- Detect admin with `windows.GetCurrentProcessToken().IsElevated()`.
- Mark rules `"admin": true` (WinDir paths, Prefetch, SoftwareDistribution, CBS logs, Minidump). If not admin, print "needs admin, skipped" instead of failing silently. Offer `--elevate` (relaunch via `ShellExecute "runas"`) later.

### 7. Special actions (after 1 to 6)
- `recycle_bin`: `SHEmptyRecycleBinW`. Preview the size with `SHQueryRecycleBinW`.
- `dns`: run `ipconfig /flushdns`.
- `winreg`: delete MRU keys (list in section 5 below). Only with `--registry`, and only in HKCU.
- `explorer restart` for thumbnails: terminate `explorer.exe` (same user), delete files, start it again.

### 8. Tests
- Table tests for the path expander, glob rules, deny list and whitelist. Use `t.TempDir()` and create a junction in the test to prove no link is followed.

## 5. High-value Windows rules to port

Paths come from `cleaners/*.xml` and `Cleaner.py`. Test each on your machine before shipping.

Temp and system (admin marks A):
- `%TEMP%` contents, `%WinDir%\Temp` (A). Keep the roots.
- `%WinDir%\Prefetch\*.pf` (A). Note: Windows rebuilds it, small gain. Mark not safe by default.
- `%WinDir%\Minidump\*.dmp` and `%WinDir%\memory.dmp` (A). Often large.
- `%LocalAppData%\CrashDumps` (already known).
- `%LocalAppData%\Microsoft\Windows\WER\ReportArchive\*\*`, `...\ReportQueue\*\*`, and the same under `%ProgramData%` (A).
- `%WinDir%\SoftwareDistribution\Download` (already known). Add `SoftwareDistribution.old`, `$NtUninstallKB*`, `%SystemDrive%\Windows.old`, `$Windows.~BT`, `$Windows.~WS` (A, large, ask first).
- `%WinDir%\Logs\CBS`-style logs: BleachBit has `%WindowsSystem%\LogFiles\Firewall\pfirewall.log*`, `...\LogFiles\WMI\*.etl`, `%WindowsSystem%\wbem\Logs\*.log`.
- Windows Defender: `%CommonAppData%\Microsoft\Windows Defender\Scans\History\Results\Quick\` and `...\Resource\` (A).

Explorer (from `windows_explorer.xml`):
- Thumbnails: `%LocalAppData%\Microsoft\Windows\Explorer\thumbcache*.db` (restart Explorer).
- Recent: `%AppData%\Microsoft\Windows\Recent\*.lnk`, and `...\AutomaticDestinations\*.automaticDestinations-ms`, `...\CustomDestinations\*customDestinations-ms`.
- Registry MRU (HKCU, not safe by default): `...\Explorer\RunMRU`, `...\Explorer\ComDlg32\OpenSavePidlMRU`, `...\ComDlg32\LastVisitedPidlMRU`, `...\Explorer\WordWheelQuery`, `...\Explorer\RecentDocs`, `UserAssist\...\Count`.
- Office: `%LocalAppData%\Microsoft\Office\OffDiag\`, `%AppData%\Microsoft\Office\Recent\`.

Browsers (cache only, safe tier; close the browser first):
- Chrome: base `%LocalAppData%\Google\Chrome\User Data`. In each profile (`Default`, `Profile *`): `Cache`, `Code Cache`, `GPUCache`, `DawnGraphiteCache`, `DawnWebGPUCache`, `Network\Network Persistent State`. In base: `ShaderCache`, `GrShaderCache`, `GraphiteDawnCache`, `component_crx_cache`, `extensions_crx_cache`, `Crashpad`, `Crash Reports`.
- Edge: same layout under `%LocalAppData%\Microsoft\Edge\User Data` (see `microsoft_edge.xml`). Brave, Vivaldi, Opera have similar files.
- Firefox: `%LocalAppData%\Mozilla\Firefox\Profiles\*\cache2`, `startupCache`, `OfflineCache`, `jumpListCache`.
- Not safe by default: cookies, history, form data, passwords. Skip these.

Electron apps (cache is under `%AppData%\<app>`, from `vscode.xml`, `discord.xml`, `slack.xml`):
- Folders to clean inside: `Cache`, `Code Cache`, `GPUCache`, `DawnCache`, `Crashpad`, `logs`. Apps: Code, Cursor, Windsurf, VSCodium, discord, discordptb, discordcanary, Slack, Zoom, Claude.
- Running exe names: `Code.exe`, `Cursor.exe`, `Discord.exe`, `slack.exe`, `Zoom.exe`, `Claude.exe`.
- CleanVibe's heuristic already finds many of these. Rules make them safe-tier with the running check.

Developer caches CleanVibe lacks (not in BleachBit, but same pattern): `%LocalAppData%\Yarn\Cache`, `%LocalAppData%\pnpm-store`, `%USERPROFILE%\.gradle\caches`, `%USERPROFILE%\.nuget\packages` (re-download cost, mark not safe), `%LocalAppData%\Temp\*`.

Other:
- Recycle Bin (special action), DNS cache (special action).
- Skip dead items: Gears, Silverlight, Flash, Dr Watson, XP paths, IE6 to IE8.

## 6. Suggested order of work

1. `rules.json` with `go:embed`, `%VAR%` expander, glob, and safe flag (replaces `known` list).
2. Per-item `Result` with dry-run flag, plus summary and `--json`.
3. Running-app check, then locked-file truncate and error counts.
4. Hard deny list, junction-safe delete, whitelist file.
5. Admin detection and `needs admin` skips.
6. Port the browser, Explorer and Electron rules above.
7. Recycle Bin, DNS, and optional reboot-delete.

Notes: BleachBit is GPL-3.0. Copying its XML text may bring the license along. Reading it for path ideas is fine. Write your own rules file and check paths on a real machine.
