# Rules file

Cleaning rules are a JSON array. The built-in list is `rules.json` in the repository. It is embedded in `cleanvibe.exe`. You can add your own rules in:

```text
%APPDATA%\CleanVibe\rules.json
```

## Rule fields

| Field | Type | Required | Meaning |
|---|---|---|---|
| `id` | string | yes | Unique name. A user rule with the id of a built-in rule **replaces** it. |
| `name` | string | yes | Text shown in the output. |
| `kind` | string | yes | `dir`, `glob` or `walk`. See below. |
| `paths` | array of strings | yes | Places to clean. `%VAR%` and `*` / `?` work. |
| `each` | array of strings | no | Sub folders added to every path. |
| `safe` | bool | no | `true`: runs without `--all`. Default `false`. |
| `admin` | bool | no | `true`: skipped unless the terminal is elevated. |
| `exes` | array of strings | no | Program names. The rule is skipped while one of them runs. |
| `min_age_hours` | number | no | Files modified more recently than this stay. |
| `chromium` | bool | no | `true`: see "Chromium rule" below. The `paths` must end in `\*`. |

## Kinds

| Kind | What is deleted |
|---|---|
| `dir` | The **content** of each folder. The folder itself stays. |
| `glob` | Each match, with its content. Use it for files, for example `thumbcache_*.db`. |
| `walk` | The files below each folder. All sub folders stay. |

## Paths

- `%NAME%` is replaced with the environment value. If the variable is not set, that path is skipped.
- `*` and `?` match names. Example: `Profile *`. `[0-9]` matches one character of a set, but only in a path that also holds `*` or `?`.
- Paths that do not exist are skipped.
- With `each`, every path is combined with every sub folder. Example: paths `User Data\Default` and `User Data\Profile *` with each `Cache` and `GPUCache` gives four places.
- A junction or symlink as the root of a `dir` or `walk` rule is never entered.

## Chromium rule

The built-in rule `chromium-universal-cache` cleans the caches of any Chromium or Electron app without a rule of its own. It is on by default (`safe`) and shows in the dry run as `Chromium app cache: <folder>`.

- It looks only at the **first-level folders** of `%APPDATA%` and `%LOCALAPPDATA%`. Links are not entered. Below `%LOCALAPPDATA%` it also looks at `<app>\EBWebView\Default` (WebView2; `Local State` may sit in `EBWebView`). Standalone browsers (`Google\Chrome`, `Microsoft\Edge`, `BraveSoftware`, `Mozilla`, `Vivaldi`, `Arc`, `Opera Software`) are never entered.
- A folder counts as Chromium when it has **at least 2** of `Local State`, `Preferences`, `Local Storage`, `Network` **and** a Chromium cache layout (`Cache\Cache_Data`, `Cache\index`, `Code Cache\js`, `Code Cache\wasm`, `GPUCache\index` or `GPUCache\data_0`). A folder called `Cache` alone is never touched. Each cache folder is listed only when its disk cache is genuine: a top-level `index` that starts with the Blockfile magic `0xC103CAC3` or the SimpleCache magic `0xFCFB6D1BA7725C30`, or a `*_0` entry file with the SimpleCache magic (little-endian). `Crashpad\reports` is listed only for an app that has at least one such cache.
- It cleans only `Cache`, `Code Cache`, `GPUCache`, `DawnCache`, `DawnGraphiteCache`, `DawnWebGPUCache`, `GrShaderCache`, `ShaderCache` and `Crashpad\reports`. `Local Storage`, `IndexedDB`, `Session Storage` and `Cookies` stay.
- The rule is skipped for an app while `<folder name>.exe` runs (also without spaces) or while an exe from the install folder of the installed app that owns the folder (`ownerOf`) runs. Before cleaning, CleanVibe also opens `LOCK`, `Local State`, `Network\Cookies` and `GPUCache\data_1` with share mode 0. If another process holds one open, the app counts as running and all its caches are skipped, even when no exe name matches.
- A built-in rule for the same folder (for example `code`) wins, so nothing is counted twice. The keep list, the deny list and the dry run work as for other rules.
- To turn it off, replace it with a user rule of the same `id` whose path does not exist.

## Examples

A minimal rule. It is not `safe`, so it needs `--all`.

```json rules
[
  {"id":"my-tool-cache","name":"My tool cache","kind":"dir","paths":["%LOCALAPPDATA%\\MyTool\\Cache"]}
]
```

A safe rule with an age filter and a program check:

```json rules
[
  {"id":"my-editor-cache","name":"My editor cache","kind":"dir","paths":["%APPDATA%\\MyEditor"],
   "each":["Cache","Code Cache","GPUCache"],"safe":true,"min_age_hours":24,"exes":["myeditor.exe"]}
]
```

Files by pattern:

```json rules
[
  {"id":"my-dumps","name":"My app dumps","kind":"glob","paths":["%LOCALAPPDATA%\\MyApp\\*.dmp"],"safe":true}
]
```

Replace a built-in rule. This one makes the Windows temp rule need an admin terminal and keep files for a day (same `id`):

```json rules
[
  {"id":"temp-windows","name":"Windows Temp files","kind":"dir","paths":["%WINDIR%\\Temp"],"safe":true,"admin":true,"min_age_hours":24}
]
```

Turn the Chromium rule off (same `id`, a path that does not exist):

```json rules
[
  {"id":"chromium-universal-cache","name":"Chromium app cache","kind":"dir","paths":["%APPDATA%\\CleanVibe\\no-such-folder"]}
]
```

## Writing a user rule

1. Find the folder. Run `cleanvibe scan` and look at the `detected` lines. Those are folders that look like a cache.
2. Create `%APPDATA%\CleanVibe\rules.json` with one of the examples above. Use `\\` for each backslash in JSON.
3. Run `cleanvibe scan`. Your rule appears with its size.
4. Run `cleanvibe clean --verbose`. If the rule is not `safe`, add `--all`. This is a dry run.
5. Run with `--yes` only when the dry run shows what you expect. To run only your rule, add `--only <id>`.

The deny list and the keep list apply to user rules too. A rule cannot delete a protected folder:

- `Program Files`, `%USERPROFILE%\.ssh` and `Windows` (except a short allow list) are protected with all their content.
- Drive roots, the user profile, `Documents`, `Desktop`, `Downloads`, `Pictures`, `Videos`, `Music`, `OneDrive`, `AppData`, its `Local` and `Roaming` folders, `ProgramData` and the Public profile are protected as folders. A path whose last part matches every name (`*`, `*.*`, `**`, `?*`) directly in such a folder is refused, and `rules --check` reports it as an error. A path that names something inside it works, for example `%USERPROFILE%\Downloads\*.tmp`. So check such a rule with care.

## Run or leave out single rules

`scan` and `clean` take `--only <ids>` and `--skip <ids>`. The ids are separated by commas. The id `detected` stands for all detected folders. `--skip` is applied after `--only`. An unknown, missing or empty id stops the command with exit code 2, and nothing is deleted. A rule that is not `safe` still needs `--all`. `clean --only` is a dry run until you add `--yes`.

```text
cleanvibe scan --only npm-cache
cleanvibe clean --only npm-cache,pip-cache
cleanvibe clean --skip temp-user,chrome
```

## Check your file

```text
cleanvibe rules                 list built-in and user rules, and the problems in your file
cleanvibe rules --check <file>  check one file; exit code 1 when it has errors
```

`rules` shows where each rule comes from: `built-in`, `user` or `user, replaces built-in`. The check lists all problems, not only the first. Bad JSON gives the line and column. Bad content gives the rule number and id. An unknown field is a warning, not an error.

## Errors

The loader refuses the whole file for these faults:

```json invalid
[ {"id":"","name":"No id","kind":"dir","paths":["%TEMP%"]} ]
```

```json invalid
[ {"id":"a","name":"A","kind":"dir","paths":["%TEMP%"]}, {"id":"a","name":"B","kind":"dir","paths":["%TEMP%"]} ]
```

```json invalid
[ {"id":"a","name":"A","kind":"folder","paths":["%TEMP%"]} ]
```

```json invalid
[ {"id":"a","name":"A","kind":"dir","paths":[]} ]
```

These are: no `id`, a duplicate `id`, an unknown `kind`, and no `paths` (a missing `name` fails the same way).

A broken **user** file does not stop CleanVibe. It prints `warning: <file> ignored: <reason>` and uses the built-in rules only. Invalid JSON gives the same warning.

## Limits

- The loader ignores unknown fields. A typo such as `"safee":true` does nothing. The rule is then not safe. `rules --check` warns about it.
- `safe` is `false` when you omit it.
- There is no way to remove a built-in rule. Replace it with a rule that has a path that does not exist.

## Locked files: `clean --on-reboot`

`--on-reboot` queues a locked file for deletion at the next restart. Windows resolves the queued path at boot as SYSTEM, so CleanVibe is strict:

- It needs an elevated terminal. With `--yes` and no admin the command stops at once and queues nothing.
- It queues the **real** path (junctions and 8.3 names resolved), not the path you typed.
- Regular files only. A folder is never queued.
- A file with a junction or symlink above it is never queued. It counts as locked.
- Outside `%USERPROFILE%`, a file is never queued when an account other than SYSTEM, Administrators or TrustedInstaller owns a folder above it, or can delete, rename or change permissions there. An owner or a permission list that cannot be read also refuses. Files below `%USERPROFILE%` are queued without this check.
- The clean report shows how many files were queued ("queued for reboot"). The refusal reason shows as a message.

Existing `PendingFileRenameOperations` entries are not read or changed.

## Detected folders and --recycle

- `clean --recycle` needs `--all`. Only detected folders go to the Recycle Bin. Rule folders always delete permanently. Without `--all`, or when `--only` or `--skip` leaves out the detected folders, `clean --recycle` stops with exit code 2.
- The report shows the verb for each item: "freed" for rule folders, "recycled" for detected folders. The Total line splits the two amounts, for example `Total: freed 2.0 KB (deleted permanently) and recycled 1.0 KB`. The `--json` totals keep `bytes` as the full amount and add `recycled_bytes` for the recycled part.
- A detected folder that belongs to an installed app is skipped while one of that app's exe files runs.

## Recycle Bin quota

`clean --recycle` and `orphans --clean --yes` check the Recycle Bin of each volume before they send anything. The shell deletes an item for good when it does not fit, so CleanVibe skips it instead:

- an item bigger than the bin capacity is skipped ("too big for the Recycle Bin");
- when a batch is bigger than the free space, the items that do not fit are skipped;
- when the capacity cannot be read, or "Delete files immediately" is set, nothing is recycled (the tool fails closed).

Skipped items stay on disk. `clean` counts them as errors with the reason. `orphans --clean` counts them as skipped.
