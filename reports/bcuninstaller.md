# Bulk Crap Uninstaller (BCU) study: ideas for CleanVibe

Source: github.com/Klocman/Bulk-Crap-Uninstaller (C#, Apache-2.0), shallow clone, read only.
All paths below are under `source/UninstallTools/` unless stated. I did not run or build anything.
I do not repeat the BleachBit, FreeMove and Steam Mover reports. Those cover rules files, running-app checks, free space, undo and App Paths.

## 1. How BCU works

### 1.1 Finding installed apps
`Factory/ApplicationUninstallerFactory.cs` runs many "factories" and then merges the results.

1. **MSI products** (`MsiTools.MsiEnumProducts`). Also used to fill missing paths later.
2. **Registry** (`Factory/RegistryFactory.cs:289-304`). Reads the Uninstall key in HKLM and HKCU, plus the `Wow6432Node` copy of each. It also reads `SystemComponent`, `ParentKeyName`, `ReleaseType` and `KB123456` names to mark updates and hidden items (`:241-260`).
3. **Drive scan** (`Factory/DirectoryFactory.cs`). This finds apps with **no registry entry** (see 1.2).
4. **Misc factories**, found by reflection (`GetMiscUninstallerEntries`): Store apps (`StoreAppFactory.cs`), Steam (`SteamFactory.cs`), Oculus, Scoop, Chocolatey, Windows features and updates, and "predefined" apps.
5. **Merge** (`MergeResults`). Two entries are the same app if `ApplicationEntryTools.AreEntriesRelated` scores 1 or more (`Factory/ApplicationEntryTools.cs`). A same install folder or same uninstall string scores 100. Otherwise it adds points for matching publisher, version, install date (within 1 hour), 32/64 bit, and similar names. Mismatches subtract points.
6. **Info adders** (`Factory/InfoAdders/`) fill what is still missing: size, icon, 64-bit flag, quiet uninstall string, sorted exe list.

Store apps and Steam need small helper `.exe` files (`StoreAppHelper`, `SteamHelper` in `source/`). BCU does not read the Steam files itself.

### 1.2 Finding the real install folder
BCU does not trust one source. It tries these in order:

1. Registry `InstallLocation`.
2. For NSIS and Inno Setup apps, the folder of the uninstaller exe (`InfoAdders/InstallLocationGenerator.cs`).
3. For MSI apps with no folder: ask Windows for the installed component files. Group the `.exe` files by folder. Drop system folders. Prefer Program Files. Pick the **shortest path** (`InfoAdders/MsiInfoAdder.cs:105-155`). If there is no exe, pick the folder with the **most files**.
4. For `DisplayIcon` and `UninstallString`: the folder of that file is added to the "already used" list (`DirectoryFactory.GetDirectoriesToSkip`, `:121-147`).

### 1.3 Apps with no registry entry (portable, copied, leftover installs)
`DirectoryFactory` walks these roots, only 2 levels deep (`CreateFromDirectoryHelper`, `level > 2` stop):

- `Program Files` and `Program Files (x86)`.
- Extra roots **inferred from the registry**: if 2 or more installed apps share the same parent folder, that parent is scanned too (`FindExtraPfDirectories`, `:100-126`). This catches `D:\Games` or `D:\Tools`.
- Folders on the root of each fixed drive with good names: `Apps, Programs, Games, Portable, PortableApps, LiberKey` and similar (`:51-85`).

A folder is an app if it has `.exe` files in it (`AppExecutablesSearcher.ScanDirectory`):

- It looks at the top level plus sub-folders named like `bin`, `x64`, `win64`, `app` (`BinaryDirectoryNames`, built from prefix and suffix lists).
- It skips language folders (`en-US`).
- A folder with **more than 40 exe files is skipped** as unsafe (`:165-166`).
- If the folder has `bin` as its own name, the parent is the app (`:226-235`).
- The name comes from the folder name, or from the exe version info (`ExecutableAttributeExtractor`). The publisher is the parent folder name.
- Exes are sorted by name distance to the app name, with penalties for `unins*`, `crash`, `report` (`SortListExecutables`).

Folders already owned by a registry app are skipped first. Results are marked `IsRegistered=false, IsOrphaned=true`.

### 1.4 Leftover scanner ("junk")
Important: BCU's junk scanner runs **for one chosen app at a time** (`Junk/JunkManager.cs:FindJunk`). It needs the app's name, publisher and install folder. It runs after you uninstall. There is one exception: `Junk/ProgramFilesOrphans.cs` scans Program Files for folders that belong to no known app.

What it scans:

- Files: `Junk/Finders/Drive/CommonDriveJunkScanner.cs`. Roots are Start Menu, `%APPDATA%`, `%ProgramData%`, `%LOCALAPPDATA%`, `LocalLow`, `VirtualStore`, and Program Files (`UninstallToolsGlobalConfig.cs:64-88`). It looks 3 levels deep (`level > 1` stop).
- Registry: `Junk/Finders/Registry/SoftwareRegKeyScanner.cs` and about 15 more (COM, firewall rules, UserAssist, AppCompat, Prefetch, WER, shortcuts, startup entries).
- Steam: `SteamFactory.FindJunk` removes `downloading`, `shadercache`, `temp` for a game.

Everything goes into a `FileSystemJunk` or `RegistryKeyJunk` with a **list of score records**.

### 1.5 The confidence score (the best part)
Files: `Junk/Confidence/ConfidenceRecords.cs`, `ConfidenceGenerators.cs`, `ConfidenceCollection.cs`.

Each item gets a list of records. Each record is a small integer plus a reason text. The sum maps to a level:

| Sum | Level |
|---|---|
| below 0 | Bad |
| 0 to 1 | Questionable |
| 2 to 4 | Good |
| 5 or more | Very good |

Name match (`MatchStringToProductName`):

- Compare the folder name to the app name (lower case, `_` to space). If either is 4 chars or less: **no match** (`-1`).
- Edit distance of 1 or less: "perfect" (+2). Contains the other, or small distance (under 1/3 of length): "dodgy" (-2).
- It also retries after removing the publisher from the app name.
- Depth bonus: `2 - 2*level`. A direct child scores +2. A grandchild scores 0.

Other records:

| Record | Points |
|---|---|
| Value inside registry key points to the install folder (`ExplicitConnection`) | +4 |
| Folder name equals publisher (for example `Adobe`) | -2 |
| Folder is directly inside a known system folder | -1 |
| Name is also used by a **similar-named other app** (`AppX` vs `AppX Extended`) | -2 (`TestForSimilarNames`) |
| Folder is a parent of another app's install folder (`DirectoryStillUsed`) | **-7** |
| Folder name is `install, settings, config, users, data` | -3 |
| Store app | -10 |
| Program Files orphan: empty folder | +4 |
| Program Files orphan: has exe files | -4 |
| Program Files orphan: more than 100 files | -2 |
| Program Files orphan: the name or publisher is used by another installed app | -4 |
| Uninstall registry key of the app itself | +20 |

An item with **no positive record is dropped** (`CommonDriveJunkScanner.GenerateConfidence`). So a match on weak evidence never appears.

Safety gates around it:

- Hard deny list: CSIDL and Known Folders, Windows dir, Downloads, `Program Files` itself, names like `Microsoft`, `Common Files`, `Temp`, `WindowsApps`, `InstallShield Installation Information` (`UninstallToolsGlobalConfig.cs:36-56`, `JunkManager.GetProhibitedLocations`, `IsSystemDirectory`).
- Never touch BCU's own folder (`JunkDoesNotPointToSelf`).
- The UI pre-selects only "Good" and above. Choosing "Questionable" or "Bad" asks a confirm question (`BulkCrapUninstaller/Forms/Windows/JunkRemoveWindow.cs:206-216, 434`).
- Delete goes to the **Recycle Bin** (`Junk/Containers/FileSystemJunk.cs:30`).

### 1.6 Running or locked apps
BCU has no Restart Manager use. It does a simple process scan (`BulkCrapUninstaller/Functions/AppUninstaller.cs:97-160`, `Uninstaller/BulkUninstallEntry.cs:540-560`):

- Walk all processes. Skip itself, exited ones, and anything whose exe is under `System32`.
- Match if `MainModule.FileName` or **any loaded module path** starts with the folder (also the command line).
- Ignore access-denied errors.
- Before junk cleanup it runs the same check with the junk folder paths as filters. If hits exist, the user can close or kill them.
- It can skip Steam while it kills others.

### 1.7 Sizes, drives, moving
- Size: `InfoAdders/FastSizeGenerator.cs`. First tries the `Everything` search tool (`es.exe`) if installed, then `Scripting.FileSystemObject`. Steam size comes from `SizeOnDisk` in the Steam data. Steam itself is hard coded to 700 MB to avoid a long scan.
- Registry `EstimatedSize` is also read.
- BCU has **no move feature**. `rg junction|symlink` finds nothing useful.
- Drive logic: it only scans fixed drives (removable only if enabled, network never) in `DirectoryFactory.cs:62-95`.

## 2. What CleanVibe can copy

Already good in CleanVibe, nothing to copy: dry run by default, one static binary, move with junction.

Worth copying:

1. The **score list with reasons**. Small, explainable, easy in Go.
2. **"Already used by another app" check** (`-7`). It is the main safety net.
3. The **name match rules**: ignore names of 4 chars or less, strip the publisher, retry.
4. **Deny list** of known folders and names.
5. **Registry-inferred scan roots** (2 apps with the same parent folder).
6. **Exe-in-folder app detection** with the "more than 40 exe files" guard.
7. **Loaded-module process check** (not only the main exe).
8. **Recycle Bin** instead of final delete for low-confidence items.

Do not copy: reflection factories, the big registry scanner list (15 files), the Everything dependency, helper exes, the cache XML.

## 3. Ranked improvements

### 1. Owner map: folder name to app (small, high value)
Build one list from `eachUninstall`: `{Name, Publisher, InstallLocation, ExeNames}`. Make `ExeNames` from the exe files found in `InstallLocation` and from `DisplayIcon`. Add Store apps (see 5) and `App Paths` names.

Then, for any folder in `%LOCALAPPDATA%`, `%APPDATA%` or `%PROGRAMDATA%`, compute a **normalised token**: lower case, remove `_ - .` and spaces, remove `inc`, `ltd`, `corp`, `software`, `x64`. Compare with the same token of name, publisher and exe base name.

- Exact token match: owner found.
- Contains match: only if both have 5 or more chars.
- Show the owner in `scan` as a new column. Example: `Code Cache -> Visual Studio Code`.

This maps a cache folder to an app. The existing heuristic in `main.go` finds `Cache` folders but cannot say whose they are.
Because `scan` walks to depth 6, resolve the owner from the **first path segment under the root** (`Local\Google\Chrome\...` gives `Google` then `Chrome`). Try both segments.

### 2. Confidence score for orphan folders (simple design)
See section 4. Add `cleanvibe orphans`: list `%LOCALAPPDATA%`/`%APPDATA%` top-level folders (and `Vendor\Product` second level) that have **no owner**. Report only. Delete only with `--yes --min good`.

### 3. Detect apps with no registry entry
Two cheap steps, in this order:

1. **Inferred roots.** Group `InstallLocation` parents. Parents with 2 or more apps become scan roots (BCU `FindExtraPfDirectories`). Skip any path containing `Common Files`.
2. **Folder-with-exe rule.** For each child of each root (depth 2): count `*.exe` in the folder and in `bin/x64/win64/app` sub-folders. Accept if 1 to 40. Pick the main exe by name distance to the folder name, minus `unins*`, `crash`, `report`.

Add a `Source` column to `apps`: `registry`, `folder`. Drop folders already under a registry `InstallLocation` or next to a `DisplayIcon` or `UninstallString` exe. Optional extra roots: `C:\Apps`, `C:\Games`, `D:\Portable` (BCU `goodNames`).
This also fixes `move` for portable apps, which `apps` cannot show today.

### 4. Better install folder when `InstallLocation` is empty
Current `apps` skips every entry with an empty `InstallLocation` (`main.go:215`). Fallback chain, same as BCU plus Steam Mover's list:

1. Folder of `DisplayIcon` (strip `,0` and quotes), if it is a real exe and not under `Windows`.
2. Folder of the `UninstallString` exe if it is not `msiexec`, `MsiExec.exe`, or in `Installer`.
3. For `msiexec` keys: call `MsiGetComponentPath` on the product GUID. Use the shortest folder holding an exe. (Needs `syscall` to `msi.dll`. Optional.)
4. Parent of the Inno/NSIS `unins000.exe`.

Mark guessed folders as `guess` and require `--force` for `move`.

### 5. Store apps and Steam in `apps`
- Store apps (my suggestion, not BCU's method; BCU uses a helper exe): `HKCU\Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages\*` has `PackageRootFolder` and `DisplayName`. No PowerShell and no helper exe needed. Package family folders then own `%LOCALAPPDATA%\Packages\<family>`. Never `move` them (existing refuse rule). They are useful as **owners** for the map.
- Steam: read `libraryfolders.vdf` and `appmanifest_*.acf` as the Steam Mover report says. BCU only shows `SizeOnDisk`. Use that value as the size for free.

### 6. Running check with loaded modules
Before `move` and before `clean --yes`: list processes whose exe **or any module** lies under the folder. Use `EnumProcesses` + `EnumProcessModulesEx` (or `QueryFullProcessImageName` for the cheap version). Skip `System32` and your own PID. Ignore access-denied. Print names and PIDs. This is the same idea as the earlier reports, but with the module check BCU uses to catch DLL hosts.

### 7. Hard deny list and "still used" test for `clean` and `orphans`
Before any delete: refuse a path that equals or is a parent of any `InstallLocation` (BCU `CheckIfDirIsStillUsed`, `-7`). Refuse the known-folder list: `Microsoft`, `Windows`, `Packages`, `Common Files`, `Temp` itself, `Downloads`, `Desktop`, `Programs`, `WindowsApps`, `InstallShield Installation Information`. `main.go` only skips `Packages` today.

### 8. Recycle Bin for medium confidence
`SHFileOperation` with `FOF_ALLOWUNDO`. Hard delete only for `known` cache paths. Orphans go to the bin.

### 9. Program Files orphans
Scan `Program Files*` children that match no `InstallLocation`: empty folder is safe, folder with exe is not. Same table as BCU `ProgramFilesOrphans.cs`. Report only.

### 10. Registry leftovers
Later and optional. Start with only `HKCU\Software\<Vendor>\<Product>` keys that have a path value pointing to a missing folder. Report only.

## 4. Confidence score design for CleanVibe

Keep it to about 60 lines of Go. One `[]rec` per item, sum, map to a level. No tuning files.

```go
type rec struct { pts int; why string }
// level: sum<0 bad, 0-1 weak, 2-4 good, >=5 strong
```

Inputs for an AppData/ProgramData folder `F` (top level or `Vendor\Product`):

| Rule | Points |
|---|---|
| Token of `F` equals token of an **installed** app name/publisher/exe (name 5+ chars) | -10 (owner exists: **not an orphan**, drop it) |
| Token contains or is contained in an installed name, 5+ chars | -5 |
| Another installed app has the same publisher as `F` | -4 |
| `F` is in the deny list or a known folder | drop |
| `F` equals or is a parent of an `InstallLocation` | drop |
| `F` contains no files changed in the last 90 days | +2 |
| `F` has an `Uninstall` key whose `DisplayName` matches, but its `InstallLocation` is missing | **+4** (strong proof of "uninstalled badly") |
| Registry `HKCU\Software\<name>` exists and its paths point to a missing folder | +4 |
| Matching Start Menu `.lnk` exists and its target is missing | +3 |
| Matching folder `Program Files\<name>` is missing | +3 |
| `F` holds only `Cache`/`Logs`/`Temp`-like folders (name heuristic already in `main.go`) | +2 |
| `F` has an `.exe` or `.dll` inside | -3 |
| `F` has a DB, `*.sqlite`, `*.json` profile, or `Documents` and size above 50 MB | -3 (user data) |
| `F` is in `%APPDATA%` (Roaming) instead of Local | -1 (settings live here) |
| Name is `data`, `config`, `settings`, `users`, `install` | -3 |

Rules for acting on it:

1. **No positive record means not listed.** (BCU drops these.) A missing owner alone is not a reason to delete. It only gets the item into the list at 0 points, which is "weak".
2. `--yes` deletes only **strong** items. `--min good` lowers it. Weak and bad are never deleted by `clean`.
3. Always print the reasons next to the score: `+4 uninstall key without folder, -3 has dll`. This is BCU's best habit and costs nothing.
4. Dry run first, move to Recycle Bin, never `RemoveAll` on an item with a junction inside (use the existing safety ideas from the BleachBit report).
5. Do the whole-system check once: build the owner list once, then score every folder from memory. Do not rescan the registry per folder.

Note: this score is stricter than BCU. BCU starts from a **chosen uninstalled app** and finds its leftovers. CleanVibe starts from **a folder** and asks "has this lost its app?". That is the harder question. So CleanVibe needs the "owner exists" test first, and a high bar (`strong`) for auto delete.

## 5. Caveats and limits

- BCU's junk finder needs the app's name. After a clean uninstall the name is gone from the registry. BCU solves it by running **before** the uninstall (junk scan right after). CleanVibe can copy this: `apps --snapshot` writes names to `%LOCALAPPDATA%\cleanvibe\apps.json`. A later `orphans` run compares the snapshot with the registry. Names that vanished give an exact owner token. That is cheaper and safer than guessing.
- Name matching has false hits. `Notepad++` and `notepad`, `Code` and `Visual Studio Code`. Use 5-char minimum, publisher strip, and penalty for a second app with a similar name.
- Many apps use a vendor folder (`Google`, `Adobe`, `JetBrains`). Never judge the vendor folder alone. Judge `Vendor\Product`, and judge the vendor only if all its children are orphans (BCU `AllSubdirsMatched`, +4).
- Portable apps leave data in AppData and in their own folder. A drive scan can miss the folder, so a still-used app may look orphaned. Count `App Paths`, running processes and recent `.lnk` targets as owners.
- Registry reading of Store packages and `MsiGetComponentPath` are Windows-only and may need admin for HKLM writes. Read-only works as a normal user.
- Licence: Apache-2.0. Ideas and small algorithms are fine. If I copy code, keep the notice. The lists above are my own summary.

## 6. Suggested order

1. Owner map (1) and `Owner` column in `scan`.
2. Deny list and "still used" check (7). Needed before any new delete path.
3. `orphans` report command with the score (2, section 4). Report only.
4. Install folder fallbacks (4) and the folder-with-exe scan (3) for `apps`.
5. Running check with modules (6).
6. Recycle Bin (8), `apps --snapshot` (section 5), Store and Steam (5).
7. Program Files orphans (9), then registry (10) if wanted.
