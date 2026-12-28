//go:build windows

package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "scan":
		err = scanCmd(os.Args[2:])
	case "clean":
		err = cleanCmd(os.Args[2:])
	case "inspect":
		err = inspectCmd(os.Args[2:], os.Stdout)
	case "apps":
		err = apps()
	case "orphans":
		err = orphans()
	case "report":
		err = reportCmd(os.Args[2:], os.Stdout)
	case "move":
		if a, ok := cutJSON(os.Args[2:]); ok {
			runJSON(moveJSON, a) // does not return
		}
		m, perr := parseMoveArgs(os.Args[2:])
		if perr != nil {
			fmt.Fprintln(os.Stderr, "error:", perr)
			os.Exit(2)
		}
		if len(m.pos) != 2 {
			usage()
		}
		forceMove, keepBackup, updateRegistry, verifyHash = m.force, m.keepBackup, m.updateRegistry, m.verifyHash
		if m.dryRun {
			err = moveDryRun(m.pos[0], m.pos[1])
		} else {
			err = move(m.pos[0], m.pos[1])
		}
	case "version", "--version":
		err = versionCmd(os.Args[2:])
	case "rules":
		err = rulesCmd(os.Args[2:])
	case "undo":
		if a, ok := cutJSON(os.Args[2:]); ok {
			runJSON(undoJSON, a)
		}
		err = undo(os.Args[2:])
	case "corral":
		err = corralCmd(os.Args[2:], os.Stdout)
	case "doctor":
		if a, ok := cutJSON(os.Args[2:]); ok {
			runJSON(doctorJSON, a)
		}
		err = doctor(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`CleanVibe
  cleanvibe scan [--json]         list cleanable folders with sizes
  cleanvibe clean [--all] [--yes] [--json] [--verbose] [--recycle] [--reclaim] [--on-reboot]
                                  dry run unless --yes; --all also runs not-safe rules and "detected" folders;
                                  --recycle (needs --all) sends detected folders to the Recycle Bin; rules always delete permanently
                                  detected folders of a running app are skipped
                                  --reclaim empties locked log files (.log .txt .out .old .etl, rotated x.log.N); --on-reboot queues them for deletion at restart (needs admin)
                                  keep list: %APPDATA%\CleanVibe\keep.txt, extra rules: %APPDATA%\CleanVibe\rules.json
  cleanvibe apps [--details] [--drives] [--snapshot <file>]
                                  list installed apps living on C: (registry, folders, Steam);
                                  --details shows services, shortcuts, App Paths; --snapshot saves the list
  cleanvibe inspect <app>         show every folder of one app by role and size (read only)
  cleanvibe orphans [--home] [--min bad|weak|good|strong] [--snapshot <file>] [--clean [--yes]]
                                  report AppData folders with no installed app;
                                  --clean --yes sends folders of level good or higher to the Recycle Bin (dry run without --yes)
  cleanvibe report                print one Markdown page to stdout: free space, cleanable items, apps on C:, hidden giants,
                                  orphans and move health (read only; exit 1 when a part fails)
  cleanvibe move [--dry-run] [--update-registry] [--force] [--keep-backup] [--verify-hash] [--] <appdir> <newdir>
                                  move app, leave a junction at the old path; flags go anywhere, "--" ends them;
                                  --dry-run prints the checks and planned steps and changes nothing;
                                  --update-registry also rewrites InstallLocation to the new path;
                                  --keep-backup keeps <appdir>.cleanvibe-old after the move (different drive only; doctor --purge-old removes it)
                                  --verify-hash also compares the SHA-256 of every file after the copy (different drive only);
                                  off by default, because it reads all the data twice
                                  --force moves even a folder with a driver, auto-start service, AppX package or anti-cheat (warns);
                                  a boot or system service (Start 0/1) always refuses
  cleanvibe corral --scan         list loose files in app roots that belong together (read only)
  cleanvibe corral --cluster <Name> [--into <Name>] [--root <dir>] [--yes]
                                  move the loose items of one scanned cluster into <root>\<Name>\ (dry run unless --yes)
  cleanvibe corral --heal [<id>]  repoint shortcuts and uninstall entries of the latest (or given) finished corral
  cleanvibe corral --undo [<id>]  move the items of the latest (or given) finished corral back
  cleanvibe undo [<appdir>]       undo a move; no argument: repair unfinished moves and list moves
  cleanvibe doctor [--purge-old [--yes]]
                                  check finished moves and corrals against the disk (reports only; exit 1 on a problem);
                                  --purge-old lists leftover .cleanvibe-old folders, --yes removes them
  cleanvibe doctor --resolve <appdir> --keep-c|--re-move [--force] [--yes]
                                  fix CLOBBERED_BY_UPDATER (plan only unless --yes): --keep-c removes the old target copy,
                                  --re-move moves the real folder again; --force loses files that exist only in the target
  cleanvibe rules [--json] | --check <file>
                                  list built-in and user rules (admin ones marked); --check validates a rules file`)
	os.Exit(2)
}
