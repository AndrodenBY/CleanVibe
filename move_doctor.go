//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// Doctor findings.
const (
	dgOK         = "OK"
	dgDangling   = "DANGLING_JUNCTION"    // junction exists, target folder is gone
	dgOffline    = "TARGET_OFFLINE"       // the target drive is not there
	dgClobbered  = "CLOBBERED_BY_UPDATER" // source is a real folder again while the target copy exists
	dgElsewhere  = "JUNCTION_ELSEWHERE"   // source is a junction to another place
	dgSrcMissing = "SOURCE_MISSING"       // nothing at the source path
	dgLeftover   = "LEFTOVER_OLD"         // .cleanvibe-old backup still on disk
	dgKept       = "KEPT_BACKUP"          // backup kept on purpose with move --keep-backup; not a problem
	dgUnfinished = "UNFINISHED"           // record is not final
	dgCorral     = "CORRAL_ITEMS"         // corral items are missing or moved
)

// driveOnline reports whether the drive of p is present. A var so tests can fake a missing drive.
var driveOnline = func(p string) bool {
	v := filepath.VolumeName(p)
	if v == "" || strings.HasPrefix(v, `\\`) {
		return true
	}
	t := driveType(windows.StringToUTF16Ptr(v + `\`))
	return t != windows.DRIVE_NO_ROOT_DIR && t != windows.DRIVE_UNKNOWN && exists(v+`\`)
}

// corralItem and corralRecord are the shape of corrals.json (written by CV-CORRAL-2).
type corralItem struct {
	From string `json:"from"`
	To   string `json:"to"`
	Via  string `json:"via,omitempty"` // staging path (AC7), "" when not staged
}

type corralRecord struct {
	ID        string       `json:"id"`
	State     string       `json:"state"`
	Root      string       `json:"root,omitempty"`
	Name      string       `json:"name,omitempty"`      // target folder name inside Root
	Stage     string       `json:"stage,omitempty"`     // staging folder when an item name equals Name
	NewTarget bool         `json:"newTarget,omitempty"` // we created the target folder
	MSI       bool         `json:"msi,omitempty"`
	PID       int          `json:"pid,omitempty"`
	Time      string       `json:"time,omitempty"`
	Items     []corralItem `json:"items"`
	Heal      []healChange `json:"heal,omitempty"` // CV-CORRAL-3: values corral --heal changed
}

func corralsPath() string { return filepath.Join(filepath.Dir(journalPath()), "corrals.json") }

type finding struct {
	Kind, Msg string
	purge     string // folder --purge-old may remove
}

// diagnose checks one move record against the disk. It changes nothing.
func diagnose(r record) []finding {
	if !r.final() {
		return []finding{{Kind: dgUnfinished, Msg: fmt.Sprintf("%s: unfinished record (state %s), run cleanvibe undo", r.Src, r.status())}}
	}
	if r.State != stDone {
		return nil // undone and rolledback need no check
	}
	var fs []finding
	add := func(k, f string, a ...any) { fs = append(fs, finding{Kind: k, Msg: fmt.Sprintf(f, a...)}) }
	tgt, isJ := readJunction(r.Src)
	switch {
	case !driveOnline(r.Dst):
		add(dgOffline, "%s: target drive of %s is offline", r.Src, r.Dst)
	case !exists(r.Src):
		add(dgSrcMissing, "%s: nothing at the source path (target %s)", r.Src, r.Dst)
	case !isJ && exists(r.Dst):
		add(dgClobbered, "%s: junction was replaced by a real folder (%s); the copy at %s is %s. Keep one with cleanvibe doctor --resolve %s --keep-c|--re-move (undo refuses to overwrite)",
			r.Src, human(dirSize(r.Src)), r.Dst, human(dirSize(r.Dst)), r.Src)
	case !isJ && exists(r.Dst+staleSuffix):
		add(dgDangling, "%s: is a real folder and the target %s is missing; an interrupted doctor --resolve --re-move left %s, rename it back to %s",
			r.Src, r.Dst, r.Dst+staleSuffix, r.Dst)
	case !isJ:
		add(dgDangling, "%s: is a real folder and the target %s is missing", r.Src, r.Dst)
	case !strings.EqualFold(filepath.Clean(tgt), filepath.Clean(r.Dst)):
		add(dgElsewhere, "%s: junction points to %s, not %s", r.Src, tgt, r.Dst)
	case !exists(r.Dst):
		add(dgDangling, "%s: junction target %s is missing", r.Src, r.Dst)
	}
	if r.Old != "" && exists(r.Old) {
		// The backup may be the only good copy when the move has any other finding: never purge it then.
		purge, note := r.Old, ", remove with doctor --purge-old --yes"
		if len(fs) > 0 {
			purge, note = "", "; it may be the only good copy, --purge-old keeps it until the problem above is fixed"
		}
		if r.KeepBackup {
			fs = append(fs, finding{Kind: dgKept, Msg: fmt.Sprintf("%s: kept backup %s (%s)%s", r.Src, r.Old, human(dirSize(r.Old)), note), purge: purge})
		} else {
			fs = append(fs, finding{Kind: dgLeftover, Msg: fmt.Sprintf("%s: leftover backup %s (%s)%s", r.Src, r.Old, human(dirSize(r.Old)), note), purge: purge})
		}
	}
	return fs
}

// diagnoseCorrals reports corral records (state done) whose items are missing at the new place.
func diagnoseCorrals(rs []corralRecord) []finding {
	var fs []finding
	for _, c := range rs {
		if c.State != stDone {
			continue
		}
		var bad []string
		for _, it := range c.Items {
			if !exists(it.To) {
				s := it.To + " missing"
				if exists(it.From) {
					s = it.To + " moved back to " + it.From
				}
				bad = append(bad, s)
			}
		}
		if len(bad) > 0 {
			fs = append(fs, finding{Kind: dgCorral, Msg: fmt.Sprintf("corral %s: %d item(s) changed: %s", c.ID, len(bad), strings.Join(bad, "; "))})
		}
	}
	return fs
}

func isOldFolder(p string) bool { return strings.HasSuffix(strings.ToLower(p), ".cleanvibe-old") }

// doctor audits moves.json and corrals.json. It reports only; exit code 1 (via error) on any finding except KEPT_BACKUP.
// --purge-old lists leftover .cleanvibe-old folders of done records; with --yes it also removes them.
func doctor(args []string) error {
	const use = "usage: cleanvibe doctor [--purge-old [--yes]] | --resolve <src> --keep-c|--re-move [--force] [--yes]"
	var purge, yes, force, keepC, reMove bool
	resolve := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--purge-old":
			purge = true
		case "--yes":
			yes = true
		case "--force":
			force = true
		case "--keep-c":
			keepC = true
		case "--re-move":
			reMove = true
		case "--resolve":
			if i+1 == len(args) || args[i+1] == "" {
				return errors.New(use)
			}
			i++
			resolve = args[i]
		default:
			return errors.New(use)
		}
	}
	if resolve != "" {
		if purge || keepC == reMove {
			return errors.New(use)
		}
		return resolveClobbered(resolve, reMove, force, yes)
	}
	if force || keepC || reMove {
		return errors.New(use)
	}
	if yes && !purge {
		return fmt.Errorf("--yes needs --purge-old")
	}
	rs, err := parseJournal(journalPath())
	if errors.Is(err, os.ErrNotExist) {
		rs, err = nil, nil
	}
	if err != nil {
		var de *safefs.DamagedError
		if errors.As(err, &de) {
			return fmt.Errorf("journal %s is damaged (%v); nothing was changed", journalPath(), de.Err)
		}
		return err
	}
	var cs []corralRecord
	if b, err := os.ReadFile(corralsPath()); err == nil {
		if err := json.Unmarshal(b, &cs); err != nil {
			return fmt.Errorf("journal %s is damaged (%v); nothing was changed", corralsPath(), err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var all []finding
	for _, r := range rs {
		fs := diagnose(r)
		if r.State == stDone && (len(fs) == 0 || len(fs) == 1 && fs[0].Kind == dgKept) {
			fmt.Printf("OK  %s -> %s\n", r.Src, r.Dst)
		}
		for _, f := range fs {
			jsonDoctor.find(f, r.Src, r.Dst)
		}
		all = append(all, fs...)
	}
	for _, c := range cs { // one corral at a time: a finding needs its root and target
		fs := diagnoseCorrals([]corralRecord{c})
		for _, f := range fs {
			jsonDoctor.find(f, c.Root, filepath.Join(c.Root, c.Name))
		}
		all = append(all, fs...)
	}
	var bad int
	for _, f := range all {
		fmt.Printf("%s  %s\n", f.Kind, f.Msg)
		if f.Kind == dgKept {
			continue // the user asked to keep it
		}
		if f.Kind == dgLeftover && purge && isOldFolder(f.purge) && yes {
			continue // counted below, after the removal
		}
		bad++
	}
	if purge {
		if yes {
			unlock, err := acquireLock()
			if err != nil {
				return err
			}
			defer unlock()
		}
		for _, f := range all {
			if f.purge == "" || !isOldFolder(f.purge) || isJunction(f.purge) {
				continue
			}
			if !yes {
				fmt.Println("would remove", f.purge, "(add --yes)")
				if jsonDoctor != nil {
					jsonDoctor.WouldRemove = append(jsonDoctor.WouldRemove, f.purge)
				}
				continue
			}
			if err := os.RemoveAll(f.purge); err != nil {
				fmt.Printf("could not remove %s: %v\n", f.purge, err)
				if jsonDoctor != nil {
					jsonDoctor.Warnings = append(jsonDoctor.Warnings, fmt.Sprintf("could not remove %s: %v", f.purge, err))
				}
				bad++
				continue
			}
			fmt.Println("removed", f.purge)
			if jsonDoctor != nil {
				jsonDoctor.Removed = append(jsonDoctor.Removed, f.purge)
			}
		}
	}
	if bad > 0 {
		return fmt.Errorf("doctor found %d problem(s)", bad)
	}
	return nil
}

// staleSuffix names the old target copy while doctor --resolve --re-move runs.
const staleSuffix = ".cleanvibe-stale"

// resolveClobbered fixes one done record whose diagnosis is CLOBBERED_BY_UPDATER (CV-MOVE-23).
// --keep-c removes <dst>. --re-move moves the real folder at <src> again over a fresh <dst>.
// Either way the old record is retired. Without yes it prints the plan only and takes no lock.
func resolveClobbered(path string, reMove, force, yes bool) error {
	if jsonMove != nil {
		jsonMove.DryRun = !yes
	}
	if yes {
		unlock, err := acquireLock()
		if err != nil {
			return err
		}
		defer unlock()
	}
	src, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	jsonMove.paths(src, "")
	rs, err := loadJournal()
	if err != nil {
		return err
	}
	r, err := newestFor(rs, src)
	if err != nil {
		return err
	}
	jsonMove.record(r)
	if jsonMove != nil {
		jsonMove.Mode = "" // the mode of the old move says nothing about this command
	}
	var kinds []string
	for _, f := range diagnose(*r) {
		if f.Kind != dgKept && f.Kind != dgLeftover {
			kinds = append(kinds, f.Kind)
		}
	}
	if len(kinds) != 1 || kinds[0] != dgClobbered {
		d := dgOK
		if len(kinds) > 0 {
			d = strings.Join(kinds, ",")
		}
		return fmt.Errorf("%s: diagnosis is %s, not %s; nothing was changed", r.Src, d, dgClobbered)
	}
	var msgs []string
	report := func(u []string, what string) {
		if len(u) == 0 {
			return
		}
		list, more := u, ""
		if len(u) > 20 {
			list, more = u[:20], fmt.Sprintf("\n  ... and %d more", len(u)-20)
		}
		msgs = append(msgs, fmt.Sprintf("%d file(s) %s:\n  %s%s", len(u), what, strings.Join(list, "\n  "), more))
	}
	report(onlyIn(r.Dst, r.Src), "exist only in "+r.Dst)
	report(betterIn(r.Dst, r.Src), "in "+r.Src+" look incomplete or older than in "+r.Dst)
	if len(msgs) > 0 {
		msg := strings.Join(msgs, "\n")
		if !force {
			return fmt.Errorf("%s\nnothing was changed; copy what you need to %s, or add --force to lose them", msg, r.Src)
		}
		if jsonMove != nil {
			jsonMove.Warnings = append(jsonMove.Warnings, msgs...)
		} else {
			fmt.Println("warning (--force):", msg)
		}
	}
	stale, steps := r.Dst+staleSuffix, ""
	if reMove {
		if exists(stale) {
			return fmt.Errorf("%s already exists (an earlier --re-move?); nothing was changed", stale)
		}
		if old := r.Src + ".cleanvibe-old"; exists(old) { // the new move needs this name for its backup
			return fmt.Errorf("backup %s exists, remove it first (cleanvibe doctor --purge-old --yes); nothing was changed", old)
		}
		steps = fmt.Sprintf("rename %s -> %s, move %s -> %s again, then remove %s (renamed back if the move fails); the old record becomes retired",
			r.Dst, stale, r.Src, r.Dst, stale)
	} else {
		steps = fmt.Sprintf("keep %s (%s), remove %s (%s), the record becomes retired", r.Src, human(dirSize(r.Src)), r.Dst, human(dirSize(r.Dst)))
	}
	fmt.Println("plan:", steps)
	if jsonMove != nil {
		jsonMove.Steps = []string{steps}
	}
	if !reMove && r.Old != "" && exists(r.Old) {
		fmt.Printf("note: backup %s stays and doctor stops tracking it; remove it by hand if you do not need it\n", r.Old)
	}
	if !yes {
		fmt.Println("nothing was changed (add --yes)")
		return nil
	}
	for _, w := range regRestore(r) { // InstallLocation back to <src>, where the app lives now
		fmt.Println("warning: could not restore registry (run as admin):", w)
	}
	if !reMove {
		if err := os.RemoveAll(r.Dst); err != nil {
			return fmt.Errorf("could not fully remove %s, the record stays done, run it again: %w", r.Dst, err)
		}
		r.retire("clobbered-kept-c")
		fmt.Printf("resolved. %s stays a real folder, %s was removed\n", r.Src, r.Dst)
		return nil
	}
	if err := os.Rename(r.Dst, stale); err != nil {
		return fmt.Errorf("cannot rename %s, nothing was changed: %w", r.Dst, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := moveCtx(ctx, r.Src, r.Dst); err != nil {
		jsonMove.record(r) // the old record is still the valid one
		if rerr := os.Rename(stale, r.Dst); rerr != nil {
			return fmt.Errorf("%w; could not rename %s back to %s (do it by hand): %v", err, stale, r.Dst, rerr)
		}
		return fmt.Errorf("%w; %s is back, the old record stays done", err, r.Dst)
	}
	if err := os.RemoveAll(stale); err != nil {
		fmt.Printf("warning: %s was not fully removed: %v\n", stale, err)
	}
	r.retire("clobbered-re-moved")
	fmt.Printf("resolved. the old record of %s is retired\n", r.Src)
	return nil
}

// onlyIn lists the files under a that b lacks, as relative paths (case ignored). Files under cache, logs,
// temp or crashpad folders and *.log files are left out: an app makes them again.
func onlyIn(a, b string) (out []string) {
	have := map[string]bool{}
	for _, f := range listFiles(b) {
		have[strings.ToLower(f)] = true
	}
	for _, f := range listFiles(a) {
		if strings.HasSuffix(f, `\`) || have[strings.ToLower(f)] || disposable(f) {
			continue
		}
		out = append(out, f)
	}
	return
}

// betterIn lists the files that both trees hold and where the copy in b may be the bad one: another size
// and not newer, older, or a half-written copy of the file in a (an undo of an older version that
// crashed leaves these). A file that cannot be read counts too. It skips the same files as onlyIn.
func betterIn(a, b string) (out []string) {
	for _, f := range listFiles(a) {
		if strings.HasSuffix(f, `\`) || disposable(f) {
			continue
		}
		pa, pb := filepath.Join(a, f), filepath.Join(b, f)
		fb, errB := os.Lstat(pb)
		if errors.Is(errB, os.ErrNotExist) {
			continue // onlyIn reports it
		}
		fa, errA := os.Lstat(pa)
		if errA != nil || errB != nil {
			out = append(out, f)
			continue
		}
		ta, tb := fa.ModTime().Unix(), fb.ModTime().Unix()
		if ta == tb && fa.Size() == fb.Size() {
			continue
		}
		bad := ta >= tb
		if !bad {
			equal, partial, err := compareFile(pb, pa)
			bad = err != nil || partial && !equal
		}
		if bad {
			out = append(out, f)
		}
	}
	return out
}

func disposable(rel string) bool {
	parts := strings.Split(strings.ToLower(rel), `\`)
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "cache", "logs", "temp", "crashpad":
			return true
		}
	}
	return strings.HasSuffix(parts[len(parts)-1], ".log")
}
