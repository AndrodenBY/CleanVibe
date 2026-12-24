//go:build windows

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// CV-MOVE-26: --json for move, undo and doctor. The commands keep their text output. With --json that
// text goes to stderr, its warnings are collected, and stdout holds one JSON value.

// moveReport is the JSON object of move, undo <appdir> and doctor --resolve.
type moveReport struct {
	Source   string   `json:"source,omitempty"`
	Target   string   `json:"target,omitempty"`
	State    string   `json:"state,omitempty"` // read from the journal at the end; empty when there is no record
	DryRun   bool     `json:"dry_run"`
	Mode     string   `json:"mode,omitempty"`   // rename | copy
	Size     *int64   `json:"size,omitempty"`   // bytes of the folder; absent when it was not measured
	Needed   int64    `json:"needed,omitempty"` // bytes the target drive must have free
	Free     int64    `json:"free,omitempty"`
	Blockers []string `json:"blockers"`
	Warnings []string `json:"warnings"`
	Steps    []string `json:"steps,omitempty"` // dry run and doctor --resolve
	Error    string   `json:"error,omitempty"`

	id string // journal record that State shows
}

// doctorReport is the JSON object of doctor without --resolve.
type doctorReport struct {
	Findings    []findingJSON `json:"findings"`
	WouldRemove []string      `json:"would_remove,omitempty"` // --purge-old without --yes
	Removed     []string      `json:"removed,omitempty"`
	Warnings    []string      `json:"warnings"`
	Error       string        `json:"error,omitempty"`
}

type findingJSON struct {
	Kind    string `json:"kind"`
	Source  string `json:"source"`
	Target  string `json:"target"`
	Message string `json:"message"`
}

// undoEntry is one element of the undo --json list.
type undoEntry struct {
	ID       string   `json:"id"`
	Source   string   `json:"source"`
	Target   string   `json:"target"`
	State    string   `json:"state"`
	Time     string   `json:"time"`
	Warnings []string `json:"warnings"` // what the recovery of this run said about the record
}

// The running command fills these. They are nil without --json, and their methods do nothing then.
var (
	jsonMove   *moveReport
	jsonDoctor *doctorReport
)

func (m *moveReport) paths(src, dst string) {
	if m != nil {
		m.Source, m.Target = src, dst
	}
}

func (m *moveReport) record(r *record) {
	if m != nil {
		m.Source, m.Target, m.id, m.Mode = r.Src, r.Dst, r.ID, modeName(r.Same)
	}
}

func (m *moveReport) size(n int64) {
	if m != nil {
		m.Size = &n
	}
}

func (m *moveReport) space(needed, free int64) {
	if m != nil {
		m.Needed, m.Free = needed, free
	}
}

func (m *moveReport) block(b ...string) {
	if m != nil {
		m.Blockers = append(m.Blockers, b...)
	}
}

func (d *doctorReport) find(f finding, src, dst string) {
	if d != nil {
		d.Findings = append(d.Findings, findingJSON{f.Kind, src, dst, f.Msg})
	}
}

func modeName(same bool) string {
	if same {
		return "rename"
	}
	return "copy"
}

// cutJSON removes --json from args and reports whether it was there. "--" ends the flags.
func cutJSON(args []string) (rest []string, found bool) {
	for i, a := range args {
		if a == "--" {
			return append(rest, args[i:]...), found
		}
		if a == "--json" {
			found = true
			continue
		}
		rest = append(rest, a)
	}
	return rest, found
}

// runJSON runs one command with --json, prints its result and ends the process.
func runJSON(cmd func(io.Writer, []string) (int, error), args []string) {
	out := os.Stdout
	os.Stdout = os.Stderr // a late progress line of copyTree must not reach stdout after the JSON value
	code, err := cmd(out, args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
	}
	os.Exit(code)
}

// printJSON writes v and returns the exit code and error of the command.
func printJSON(w io.Writer, v any, code int, err error) (int, error) {
	if werr := json.NewEncoder(w).Encode(v); werr != nil && err == nil {
		return 1, werr
	}
	if err == nil {
		return 0, nil
	}
	return code, err
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// captureStdout runs fn, copies what it prints on os.Stdout to stderr, and returns the messages:
// all of them, or only warnings and notes. An indented line belongs to the message above it.
func captureStdout(all bool, fn func() error) (msgs []string, err error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("cannot capture the output, nothing was changed: %w", err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan struct{})
	go func() { // reads until w closes, so fn never waits for a full pipe
		defer close(done)
		keep := false
		for br := bufio.NewReader(r); ; {
			s, rerr := br.ReadString('\n')
			if s != "" {
				fmt.Fprint(os.Stderr, s)
				s = strings.TrimRight(s, "\r\n")
				if !strings.HasPrefix(s, "  ") {
					if keep = all || strings.HasPrefix(s, "warning") || strings.HasPrefix(s, "note: "); keep {
						msgs = append(msgs, strings.TrimPrefix(strings.TrimPrefix(s, "warning: "), "note: "))
					}
				} else if keep {
					msgs[len(msgs)-1] += "\n" + s
				}
			}
			if rerr != nil {
				return
			}
		}
	}()
	defer func() {
		os.Stdout = old
		w.Close()
		<-done
		r.Close()
	}()
	err = fn()
	return
}

// recoverForMove is recoverMoves. With --json every recovery message becomes a warning.
func recoverForMove() error {
	if jsonMove == nil {
		return recoverMoves()
	}
	msgs, err := captureStdout(true, recoverMoves)
	jsonMove.Warnings = append(jsonMove.Warnings, msgs...)
	return err
}

// reportMove runs fn with jsonMove set and prints the object.
func reportMove(w io.Writer, m *moveReport, fn func() error) (int, error) {
	m.Blockers, m.Warnings = []string{}, []string{}
	jsonMove = m
	defer func() { jsonMove = nil }()
	msgs, err := captureStdout(false, fn)
	m.Warnings = append(m.Warnings, msgs...)
	m.Error = errText(err)
	if rs, jerr := parseJournal(journalPath()); jerr == nil && m.id != "" { // the file, not our memory: a save can fail
		for i := range rs {
			if rs[i].ID == m.id {
				m.State = rs[i].status()
			}
		}
	}
	return printJSON(w, m, 1, err)
}

func moveJSON(w io.Writer, args []string) (int, error) {
	m, err := parseMoveArgs(args)
	if err == nil && len(m.pos) != 2 {
		err = errors.New("usage: cleanvibe move [--dry-run] [--update-registry] [--force] [--keep-backup] [--verify-hash] [--json] [--] <appdir> <newdir>")
	}
	if err != nil {
		return printJSON(w, moveReport{DryRun: m.dryRun, Blockers: []string{}, Warnings: []string{}, Error: err.Error()}, 2, err)
	}
	forceMove, keepBackup, updateRegistry, verifyHash = m.force, m.keepBackup, m.updateRegistry, m.verifyHash
	run := move
	if m.dryRun {
		run = moveDryRun
	}
	rep := &moveReport{Source: filepath.Clean(m.pos[0]), Target: filepath.Clean(m.pos[1]), DryRun: m.dryRun}
	return reportMove(w, rep, func() error { return run(m.pos[0], m.pos[1]) })
}

// undoJSON does the same steps as undo: lock, recovery, then the list or one undo.
func undoJSON(w io.Writer, args []string) (int, error) {
	if len(args) == 0 {
		es, err := undoList()
		if err != nil {
			return printJSON(w, map[string]string{"error": err.Error()}, 1, err)
		}
		return printJSON(w, es, 1, nil)
	}
	return reportMove(w, &moveReport{}, func() error {
		unlock, err := acquireLock()
		if err != nil {
			return err
		}
		defer unlock()
		if err := recoverForMove(); err != nil {
			return err
		}
		if len(args) != 1 {
			return errors.New("usage: cleanvibe undo [<path>] [--json]")
		}
		return undoMove(args[0])
	})
}

func undoList() ([]undoEntry, error) {
	unlock, err := acquireLock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	msgs, err := captureStdout(true, recoverMoves)
	if err != nil {
		return nil, err
	}
	var rs []record
	if _, err := captureStdout(false, func() (err error) { rs, err = loadJournal(); return }); err != nil {
		return nil, err
	}
	es := make([]undoEntry, len(rs))
	for i, r := range rs {
		es[i] = undoEntry{r.ID, r.Src, r.Dst, r.status(), r.Time, []string{}}
	}
	// An array has no place for messages without a record (a damaged journal, corrals): stderr has them.
	cur := -1
	for _, m := range msgs {
		if s, ok := strings.CutPrefix(m, "recovering unfinished "); ok {
			cur = -1
			for i, r := range rs {
				if strings.HasPrefix(s, "move "+r.Src+" (") {
					cur = i // the newest record of this folder
				}
			}
		}
		if cur >= 0 {
			es[cur].Warnings = append(es[cur].Warnings, m)
		}
	}
	return es, nil
}

func doctorJSON(w io.Writer, args []string) (int, error) {
	for _, a := range args {
		if a == "--resolve" {
			return reportMove(w, &moveReport{}, func() error { return doctor(args) })
		}
	}
	d := &doctorReport{Findings: []findingJSON{}, Warnings: []string{}}
	jsonDoctor = d
	defer func() { jsonDoctor = nil }()
	msgs, err := captureStdout(false, func() error { return doctor(args) })
	d.Warnings = append(d.Warnings, msgs...)
	d.Error = errText(err)
	return printJSON(w, d, 1, err)
}
