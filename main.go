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
	case "move":
		a := os.Args[2:]
		for len(a) > 2 && (a[0] == "--update-registry" || a[0] == "--force" || a[0] == "--keep-backup") {
			if a[0] == "--force" {
				forceMove = true
			} else if a[0] == "--keep-backup" {
				keepBackup = true
			} else {
				updateRegistry = true
			}
			a = a[1:]
		}
		if len(a) != 2 {
			usage()
		}
		err = move(a[0], a[1])
	case "version", "--version":
		err = versionCmd(os.Args[2:])
	case "rules":
		err = rulesCmd(os.Args[2:])
	case "undo":
		err = undo(os.Args[2:])
	case "corral":
		err = corralCmd(os.Args[2:], os.Stdout)
	case "doctor":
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
                                  --recycle sends detected folders to the Recycle Bin
                                  --reclaim empties locked files; --on-reboot queues them for deletion at restart (needs admin)
                                  keep list: %APPDATA%\CleanVibe\keep.txt, extra rules: %APPDATA%\CleanVibe\rules.json
  cleanvibe apps [--details] [--drives] [--snapshot <file>]
                                  list installed apps living on C: (registry, folders, Steam);
                                  --details shows services, shortcuts, App Paths; --snapshot saves the list
  cleanvibe inspect <app>         show every folder of one app by role and size (read only)
  cleanvibe orphans [--home] [--min bad|weak|good|strong] [--snapshot <file>] [--clean [--yes]]
                                  report AppData folders with no installed app;
                                  --clean --yes sends folders of level good or higher to the Recycle Bin (dry run without --yes)
  cleanvibe move [--update-registry] [--force] [--keep-backup] <appdir> <newdir>
                                  move app, leave a junction at the old path;
                                  --update-registry also rewrites InstallLocation to the new path;
                                  --keep-backup keeps <appdir>.cleanvibe-old after the move (different drive only; doctor --purge-old removes it)
                                  --force moves even a folder with a driver, boot service, AppX package or anti-cheat (warns)
  cleanvibe corral --scan         list loose files in app roots that belong together (read only)
  cleanvibe corral --cluster <Name> [--into <Name>] [--root <dir>] [--yes]
                                  move the loose items of one scanned cluster into <root>\<Name>\ (dry run unless --yes)
  cleanvibe corral --undo [<id>]  move the items of the latest (or given) finished corral back
  cleanvibe undo [<appdir>]       undo a move; no argument: repair unfinished moves and list moves
  cleanvibe doctor [--purge-old [--yes]]
                                  check finished moves and corrals against the disk (reports only; exit 1 on a problem);
                                  --purge-old lists leftover .cleanvibe-old folders, --yes removes them
  cleanvibe rules [--json] | --check <file>
                                  list built-in and user rules (admin ones marked); --check validates a rules file`)
	os.Exit(2)
}
