# corral

`corral` collects the loose files of one app in an app root into a folder.

| Command | Changes data? |
|---|---|
| `corral --scan` | No |
| `corral --cluster <Name>` | Only with `--yes` |
| `corral --heal [<id>]` | Yes, at once. No dry run |
| `corral --undo [<id>]` | Yes, at once. No dry run |

All four take `--json`, see "JSON output" at the end.

# corral --scan (CV-CORRAL-1)

`cleanvibe corral --scan` reports loose items in app roots (for example `D:\Apps`) that belong together, and the app they probably belong to. It reads only. It creates, changes and removes nothing, and it writes no index file. 

Roots: the lines of `%APPDATA%\CleanVibe\roots.txt` (same guardrails as `apps --drives`), plus `Apps`, `Games`, `Programs` and `Portable` on every fixed drive that exist.

## What counts as a loose item

Direct children of the root: files with the extension `.exe`, `.dll`, `.pak` or `.asar`, and folders named `bin`, `lib`, `resources`, `locales`, `plugins` or `_internal`. Other files and folders are ignored. A cluster needs 2 or more items (one loose exe is a portable app).

## Grouping, strongest signal first

1. MSI component path of an installed product: the cluster takes the product name (+3).
2. A registry entry whose InstallLocation, uninstaller folder or icon folder is the root owns the root. When no subfolder is immune (Gate 0), the root is that app's own install folder (for example `C:\msys64`). The whole root is skipped: its launcher exes, `uninstall.exe` and one creation burst are not a spill. When at least one subfolder is immune, the root is a container (for example `D:\Apps`) and the installer spilled into it. The root is scanned, and every loose item without an MSI path joins one cluster named after the entry (+3, reason "registry entry <name> claims the root").
3. PE `ProductName` of `.exe` and `.dll` files: one cluster per name (+2). Missing or unreadable version resource: the item goes to the `(unknown)` cluster. The scan goes on.
4. `.pak`, `.asar` and generic folders have no version resource. They join the named cluster with the nearest NTFS creation time (within 5 minutes), else `(unknown)`.

Extra points: generic folders at the root (+1), a loose `unins*.exe` at the root (+1, not for `(unknown)`), all creation times inside 5 minutes (+1). `unins000.dat` is not parsed (D14).

## Sibling immunity (Gate 0)

A subfolder is never clustered when it has its own registry Uninstall hit (or MSI component), a `unins*.exe`, or an exe named like the folder (`X\X.exe`).

## Limits

Creation-time grouping is a heuristic. L9: a root owned by one registry entry is skipped whole only when no subfolder is immune. So an installer that spilled into an owned root with no app folder of its own is still not reported. In a scanned owned root, the owner claims every loose item without an MSI path. This includes the items of a second app that spilled there (its `ProductName` is not used).

# corral --yes and --undo (CV-CORRAL-2)

```
cleanvibe corral --cluster <Name> [--into <Name>] [--root <dir>]          dry run: prints the plan
cleanvibe corral --cluster <Name> [--into <Name>] [--root <dir>] --yes    moves
cleanvibe corral --undo [<id>]                                           moves the items back
```

`--cluster` is the name from `--scan` (`(unknown)` for the unnamed cluster, then `--into` is required). `--into` is the folder name inside the root (default: the cluster name). `--root` limits the work to one root. A cluster name found in more than one root needs `--root`.

**Order.** Checks first (nothing changes if one fails): the root and every item are outside `%WINDIR%` and WindowsApps, no item is a junction or link, no process runs from an item (same check as `move`), no destination exists. Then the lock `cleanvibe.lock` (shared with `move` and `undo`). Then the journal entry is written with every item. Then each item is renamed (same volume, atomic per item) into `<root>\<Name>\`. Then the entry is marked `done`. No junction is left in the root.

**Journal.** `%LOCALAPPDATA%\cleanvibe\corrals.json` (or `CLEANVIBE_HOME`), written with the same atomic writer as `moves.json` (temp file, sync, replace, retry, `.bak`). Each record holds root, name, state (`moving`, `done`, `undone`, `rolledback`) and `from`/`to` of every item, so undo, recovery and `--heal` need only the journal. If `corrals.json` holds damaged JSON and the `.bak` is valid, CleanVibe prints a warning and uses the `.bak`. Any other read error (for example access denied) stops the command, because the `.bak` is one write older.

**Failure.** If one rename fails (for example a locked item), the moved items go back and the record ends `rolledback`. When Restart Manager sees a process that holds the failed item, the error names it as `[PID] name` (only the failed item is asked about, not the whole root). After a crash, the next `corral --cluster --yes`, `corral --heal`, `corral --undo`, `move` or `undo` run finds the `moving` record of a dead process and rolls it back the same way.

**Same name (AC7).** If a spilled folder has the same name as `--into` (for example `plugins\` into `plugins`), the items first go to `<root>\.cleanvibe-corral-<id>\`, then into the new folder. The record stores the staging paths.

**Undo.** Refuses, before moving anything, if an old path exists again or an item is missing. This check also covers a corral that used the staging folder. When an old path is the target folder itself, undo refuses if another file is in the way and names it. Never overwrites. Removes the target folder only if it is empty and cleanvibe created it.

**MSI-managed apps** are moved too. Afterwards a warning says that the MSI paths still point to the old place in the root. Registry and shortcuts are not changed. `corral --heal` changes them (CV-CORRAL-3).

Limits: a folder name check is by name only; items on a different volume than the root cannot occur (the target is inside the root).

# corral --heal (CV-CORRAL-3)

```
cleanvibe corral --heal [<id>]    repoints shortcuts and uninstall entries of the latest (or given) finished corral
```

Opt-in, and a separate step after `corral --yes`. Heal reads the moved items from the corral record in `corrals.json` only (D11). It never runs a new scan.

**What changes.**

- `.lnk` files in the Desktop and Start Menu folders (user and all users) whose target is a moved item. The target gets the new path. A working folder or icon inside the same item moves with it. Heal skips a shortcut whose new target does not exist.
- `InstallLocation`, `UninstallString` and `DisplayIcon` of every uninstall entry (HKLM, WOW6432Node, HKCU) that holds a path of a moved item. Only the path changes. Quotes, arguments (`/SILENT`) and a `,iconIndex` suffix stay. The value type (`REG_SZ` or `REG_EXPAND_SZ`) stays.

**Journal.** Before the first change, heal adds every planned change to the `heal` list of the record: the `.lnk` file (old target, plus the whole old file as base64) or the registry key, value name, type and old value. A change that fails is removed from the list again.

**Failure.** A value that cannot be written (for example an HKLM entry without admin rights) prints a warning. The other values are still changed.

**Undo.** `corral --undo` puts the healed values back first, last change first, then moves the items. A shortcut gets its old file back byte for byte. A value that someone changed after heal is left alone with a warning.

**Not fixed.** Heal prints App Paths keys and services that point into a moved item. It does not change them. File associations and scheduled tasks are not checked.

Limits: a shortcut runs through Windows Script Host (`powershell.exe`, one process per shortcut). A registry path match needs the path at the start of the value, after a quote or after a space. Paths written with `/` or `%VAR%` are not matched.

# JSON output (CV-CORRAL-5)

`--json` can stand at any position. Stdout then holds one JSON object. It always has `warnings`. A failure adds `error`. The exit code is the same as without `--json`.

| Command | Fields |
|---|---|
| `--scan` | `clusters`: a list of `root`, `name`, `score`, `items`, `reasons`. A folder name ends with `\`. |
| `--cluster` | `dry_run` and `moves` (the plan, a list of `from` and `to`). `id` and `state` when a journal record exists. |
| `--heal` | `id`, `state`, `healed` (a list of `kind`, `path`, `name`, `type`, `old`, `new`). |
| `--undo` | `id`, `state`. |

`--cluster --json` is a dry run until you add `--yes`. `--heal --json` and `--undo --json` change data.
