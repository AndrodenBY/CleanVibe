//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cleanvibe/internal/safefs"
)

// CV-CORRAL-2: corral --yes moves the items of one cluster into <root>\<App>\, corral --undo moves them back.
// The transaction lives in corrals.json (own journal, written with safefs.WriteJSONAtomic). It is written before
// the first rename and lists every item, so undo, recovery and a later --heal need nothing but the journal.

// Corral record states. done, undone and rolledback are final.
const stMoving = "moving"

const corralUsage = "usage: cleanvibe corral --scan | corral --cluster <Name> [--into <Name>] [--root <dir>] [--yes] | corral --heal [<id>] | corral --undo [<id>]"

func (c *corralRecord) final() bool {
	return c.State == stDone || c.State == stUndone || c.State == stRolledBack
}

// staged: some item name equals the target name, so the items first go to a side folder (AC7).
func (c *corralRecord) staged() bool { return c.Stage != "" }

func loadCorrals() ([]corralRecord, error) {
	p := corralsPath()
	parse := func(f string) (rs []corralRecord, err error) {
		b, err := os.ReadFile(f)
		if err != nil {
			return
		}
		if err = json.Unmarshal(b, &rs); err != nil {
			err = &safefs.DamagedError{Err: err}
		}
		return
	}
	rs, err := parse(p)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return rs, nil
	}
	var de *safefs.DamagedError
	if !errors.As(err, &de) {
		return nil, err // a read error, not a damaged file: the .bak is one write behind
	}
	if brs, berr := parse(p + ".bak"); berr == nil {
		corralNote(os.Stdout, "warning: journal %s is damaged (%v), using the backup %s.bak", p, err, p)
		return brs, nil
	}
	return nil, fmt.Errorf("journal %s is damaged and has no valid backup: %w", p, err)
}

func (c *corralRecord) save() error {
	rs, err := loadCorrals()
	if err != nil {
		return err
	}
	found := false
	for i := range rs {
		if rs[i].ID == c.ID {
			rs[i], found = *c, true
		}
	}
	if !found {
		rs = append(rs, *c)
	}
	b, _ := json.MarshalIndent(rs, "", "  ")
	return safefs.WriteJSONAtomic(corralsPath(), b)
}

// set changes the state and saves. A failed save is a warning: the work itself must not stop half way.
func (c *corralRecord) set(state string) {
	crashAt("corral-before-" + state)
	c.State = state
	if err := c.save(); err != nil {
		corralNote(os.Stdout, "warning: could not write journal: %v", err)
	}
	crashAt("corral-after-" + state)
}

func validAppName(n string) error {
	if n == "" || n == "." || n == ".." || strings.ContainsAny(n, `\/:*?"<>|`) || strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ") {
		return fmt.Errorf("%q is not a valid folder name", n)
	}
	return nil
}

func corralMove(args []string, w io.Writer) error {
	var cluster, into, root string
	yes, hasCluster := false, false
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case "--yes":
			yes = true
			corralSet("dry_run", false)
		case "--cluster":
			cluster, hasCluster = next(), true
		case "--into":
			into = next()
		case "--root":
			root = next()
		default:
			return errors.New(corralUsage)
		}
	}
	if !hasCluster || cluster == "" {
		return errors.New(corralUsage)
	}
	if cluster == "(unknown)" {
		cluster = ""
	}
	if into == "" {
		into = cluster
	}
	if err := validAppName(into); err != nil {
		return fmt.Errorf("%w (give --into <Name>)", err)
	}
	var roots []string
	if root != "" {
		roots = []string{root}
	} else {
		roots = corralFindRoots(w)
	}
	type hit struct {
		root string
		cl   corralCluster
	}
	var hits []hit
	for _, r := range roots {
		cl, err := scanRoot(r)
		if err != nil {
			if root != "" {
				return fmt.Errorf("cannot read root %s: %w", r, err)
			}
			continue
		}
		for _, c := range cl {
			if strings.EqualFold(c.Name, cluster) {
				hits = append(hits, hit{r, c})
			}
		}
	}
	switch {
	case len(hits) == 0:
		return fmt.Errorf("no cluster %q found (run corral --scan)", cluster)
	case len(hits) > 1:
		return fmt.Errorf("cluster %q is in %d roots, pass --root <dir>", cluster, len(hits))
	}
	return corralDo(hits[0].root, into, hits[0].cl, yes, w)
}

func corralDo(root, into string, cl corralCluster, yes bool, w io.Writer) error {
	if err := systemPath(root); err != nil {
		return err
	}
	root = canonOrRaw(root)
	target := filepath.Join(root, into)
	rec := &corralRecord{ID: time.Now().Format("20060102T150405.000"), State: stMoving, Root: root, Name: into,
		PID: os.Getpid(), Time: time.Now().Format(time.RFC3339)}
	for _, m := range cl.Reasons {
		if strings.HasPrefix(m, "MSI component paths") {
			rec.MSI = true
		}
	}
	for _, it := range cl.Items {
		n := strings.TrimSuffix(it.Name, `\`)
		from := filepath.Join(root, n)
		if err := systemPath(from); err != nil {
			return err
		}
		if isJunction(from) {
			return fmt.Errorf("%s is a junction or link, refusing to move it", from)
		}
		if strings.EqualFold(n, into) {
			rec.Stage = filepath.Join(root, ".cleanvibe-corral-"+rec.ID)
		}
		rec.Items = append(rec.Items, corralItem{From: from, To: filepath.Join(target, n)})
	}
	if rec.staged() {
		for i := range rec.Items {
			rec.Items[i].Via = filepath.Join(rec.Stage, filepath.Base(rec.Items[i].From))
		}
	}
	// Checks: refuse before the first rename, nothing changes.
	for _, it := range rec.Items {
		if err := checkNotRunning(it.From); err != nil {
			return fmt.Errorf("%s: %w", it.From, err)
		}
		if exists(it.To) {
			return fmt.Errorf("%s already exists, refusing to overwrite it", it.To)
		}
	}
	if st, err := os.Stat(target); err == nil && !st.IsDir() {
		return fmt.Errorf("%s exists and is not a folder", target)
	}
	rec.NewTarget = !exists(target) || rec.staged()

	fmt.Fprintf(w, "corral %s: %d item(s) from %s into %s\\\n", cl.Name, len(rec.Items), root, into)
	var moves []corralJSONMove
	for _, it := range rec.Items {
		fmt.Fprintf(w, "  %s\n", filepath.Base(it.From))
		moves = append(moves, corralJSONMove{it.From, it.To})
	}
	corralSet("moves", moves)
	if !yes {
		fmt.Fprintln(w, "dry run, nothing moved. Add --yes to move.")
		return nil
	}

	unlock, err := acquireLock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := recoverCorrals(); err != nil {
		return err
	}
	if err := rec.save(); err != nil { // journal first: no journal, no move
		return fmt.Errorf("cannot write journal, nothing moved: %w", err)
	}
	corralSet("id", rec.ID)
	corralSet("state", rec.State)
	crashAt("corral-journaled")
	if err := doRenames(rec); err != nil {
		fmt.Fprintf(w, "failed: %v\nrolling back\n", err)
		held := "" // CV-CORRAL-4: ask Restart Manager about the failed item only, before it goes back
		var le *os.LinkError
		if errors.As(err, &le) {
			held = lockHoldersOf([]string{le.Old})
		}
		if rerr := revertCorral(rec); rerr != nil {
			return fmt.Errorf("%w (rollback incomplete, run cleanvibe undo: %v)%s", err, rerr, held)
		}
		rec.set(stRolledBack)
		corralSet("state", rec.State)
		return fmt.Errorf("%w (nothing was moved)%s", err, held)
	}
	rec.set(stDone)
	corralSet("state", rec.State)
	fmt.Fprintf(w, "done. %d item(s) are in %s. Undo: cleanvibe corral --undo %s\n", len(rec.Items), target, rec.ID)
	if rec.MSI {
		corralNote(w, "warning: this app is MSI-managed. Its MSI paths still point to the old place in the root (repair or uninstall through Windows may fail).")
	}
	return nil
}

func doRenames(c *corralRecord) error {
	target := filepath.Join(c.Root, c.Name)
	hop := func(i int, from, to string) error {
		if exists(to) {
			return fmt.Errorf("%s already exists", to)
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		crashAt(fmt.Sprintf("corral-item-%d", i+1))
		return nil
	}
	if c.staged() {
		if err := os.Mkdir(c.Stage, 0o755); err != nil {
			return err
		}
		for i, it := range c.Items {
			if err := hop(i, it.From, it.Via); err != nil {
				return err
			}
		}
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	for i, it := range c.Items {
		src := it.From
		if c.staged() {
			src = it.Via
		}
		if err := hop(i, src, it.To); err != nil {
			return err
		}
	}
	if c.staged() {
		os.Remove(c.Stage) // empty now; a failure only leaves an empty folder
	}
	return nil
}

// revertCorral puts every item back at its From path. It works from what is on disk, so it is
// safe after a crash at any step and safe to run twice. It never overwrites.
func revertCorral(c *corralRecord) error {
	var errs []string
	back := func(from, to string) {
		if !exists(from) {
			return
		}
		if exists(to) {
			errs = append(errs, fmt.Sprintf("%s: %s already exists", from, to))
			return
		}
		if err := os.Rename(from, to); err != nil {
			errs = append(errs, err.Error())
		}
	}
	rmEmpty := func(d string) {
		if d != "" && isEmptyDir(d) {
			os.Remove(d)
		}
	}
	if c.staged() {
		os.MkdirAll(c.Stage, 0o755) // removed after a finished move
	}
	for _, it := range c.Items { // the target first: for a staged record it may be at an item's From path
		if c.staged() {
			back(it.To, it.Via)
		} else {
			back(it.To, it.From)
		}
	}
	if c.NewTarget {
		rmEmpty(filepath.Join(c.Root, c.Name))
	}
	if c.staged() {
		for _, it := range c.Items {
			back(it.Via, it.From)
		}
		rmEmpty(c.Stage)
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// recoverCorrals rolls back records left unfinished by a crash. Records of a live process are skipped.
func recoverCorrals() error {
	unlock, err := acquireLock()
	if err != nil {
		return err
	}
	defer unlock()
	rs, err := loadCorrals()
	if err != nil {
		return err
	}
	for i := range rs {
		c := &rs[i]
		if c.final() || (c.PID != os.Getpid() && pidAlive(c.PID)) {
			continue
		}
		corralNote(os.Stdout, "recovering unfinished corral %s (%s)", c.ID, c.Name)
		if err := revertCorral(c); err != nil {
			corralNote(os.Stdout, "  could not recover, fix by hand: %v", err)
			continue
		}
		c.set(stRolledBack)
	}
	return nil
}

// undoBlocker returns the first path in the target folder of a staged corral that undo cannot move away.
// Such a path keeps the folder in place, and the item with the same name would stay in the stage folder.
func undoBlocker(c *corralRecord) (string, error) {
	target := filepath.Join(c.Root, c.Name)
	es, err := os.ReadDir(target)
	if err != nil && exists(target) { // not ErrNotExist: Windows reports it for a file too
		return "", err
	}
next:
	for _, e := range es {
		p := filepath.Join(target, e.Name())
		for _, it := range c.Items {
			if strings.EqualFold(it.To, p) && !exists(it.Via) {
				continue next
			}
		}
		return p, nil
	}
	return "", nil
}

func corralUndo(id string, w io.Writer) error {
	unlock, err := acquireLock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := recoverCorrals(); err != nil {
		return err
	}
	rs, err := loadCorrals()
	if err != nil {
		return err
	}
	var c *corralRecord
	for i := range rs {
		if rs[i].State == stDone && (id == "" || rs[i].ID == id) {
			c = &rs[i] // the latest done record when no id is given
		}
	}
	if c == nil {
		return errors.New("no finished corral to undo")
	}
	corralSet("id", c.ID)
	corralSet("state", c.State)
	for _, it := range c.Items { // refuse before the first rename
		toE, fromE := exists(it.To), exists(it.From)
		if toE {
			if err := checkNotRunning(it.To); err != nil {
				return fmt.Errorf("%s: %w", it.To, err)
			}
		}
		viaE := c.staged() && exists(it.Via) // an undo that stopped half way left it in the stage folder
		if c.staged() && strings.EqualFold(it.From, filepath.Join(c.Root, c.Name)) && (toE || viaE) {
			// The old path is the target folder itself. It is free when undo can empty that folder.
			if p, err := undoBlocker(c); err != nil {
				return fmt.Errorf("cannot check %s, nothing was changed: %w", it.From, err)
			} else if p != "" {
				return fmt.Errorf("%s is in the way of %s, nothing was changed (move it to another folder and run undo again)", p, it.From)
			}
			continue
		}
		if (toE || viaE) == fromE { // both: would overwrite. neither: lost
			return fmt.Errorf("%s and %s: both or neither exist, nothing was changed (run cleanvibe doctor)", it.From, it.To)
		}
	}
	unheal(c, w) // CV-CORRAL-3: shortcuts and registry values first, then the items
	if err := revertCorral(c); err != nil {
		return fmt.Errorf("undo incomplete, run it again after fixing: %w", err)
	}
	c.set(stUndone)
	corralSet("state", c.State)
	fmt.Fprintf(w, "undone. %d item(s) are back in %s\n", len(c.Items), c.Root)
	return nil
}
