//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
}

func corralsPath() string { return filepath.Join(filepath.Dir(journalPath()), "corrals.json") }

type finding struct {
	Kind, Msg string
	purge     string // folder --purge-old may remove
}

// diagnose checks one move record against the disk. It changes nothing.
func diagnose(r record) []finding {
	if !r.final() {
		return []finding{{Kind: dgUnfinished, Msg: fmt.Sprintf("%s: unfinished record (state %s), run cleanvibe undo", r.Src, r.State)}}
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
		add(dgClobbered, "%s: junction was replaced by a real folder (%s); the copy at %s is %s. Keep one, then remove the other by hand (undo refuses to overwrite)",
			r.Src, human(dirSize(r.Src)), r.Dst, human(dirSize(r.Dst)))
	case !isJ:
		add(dgDangling, "%s: is a real folder and the target %s is missing", r.Src, r.Dst)
	case !strings.EqualFold(filepath.Clean(tgt), filepath.Clean(r.Dst)):
		add(dgElsewhere, "%s: junction points to %s, not %s", r.Src, tgt, r.Dst)
	case !exists(r.Dst):
		add(dgDangling, "%s: junction target %s is missing", r.Src, r.Dst)
	}
	if r.Old != "" && exists(r.Old) {
		fs = append(fs, finding{Kind: dgLeftover, Msg: fmt.Sprintf("%s: leftover backup %s (%s)", r.Src, r.Old, human(dirSize(r.Old))), purge: r.Old})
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

// doctor audits moves.json and corrals.json. It reports only; exit code 1 (via error) on any finding.
// --purge-old lists leftover .cleanvibe-old folders of done records; with --yes it also removes them.
func doctor(args []string) error {
	var purge, yes bool
	for _, a := range args {
		switch a {
		case "--purge-old":
			purge = true
		case "--yes":
			yes = true
		default:
			return fmt.Errorf("usage: cleanvibe doctor [--purge-old [--yes]]")
		}
	}
	if yes && !purge {
		return fmt.Errorf("--yes needs --purge-old")
	}
	rs, err := parseJournal(journalPath())
	if errors.Is(err, os.ErrNotExist) {
		rs, err = nil, nil
	}
	if err != nil {
		var de *damagedError
		if errors.As(err, &de) {
			return fmt.Errorf("journal %s is damaged (%v); nothing was changed", journalPath(), de.error)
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
		if r.State == stDone && len(fs) == 0 {
			fmt.Printf("OK  %s -> %s\n", r.Src, r.Dst)
		}
		all = append(all, fs...)
	}
	all = append(all, diagnoseCorrals(cs)...)
	var bad int
	for _, f := range all {
		fmt.Printf("%s  %s\n", f.Kind, f.Msg)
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
				continue
			}
			if err := os.RemoveAll(f.purge); err != nil {
				fmt.Printf("could not remove %s: %v\n", f.purge, err)
				bad++
				continue
			}
			fmt.Println("removed", f.purge)
		}
	}
	if bad > 0 {
		return fmt.Errorf("doctor found %d problem(s)", bad)
	}
	return nil
}
