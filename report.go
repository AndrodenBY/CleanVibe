//go:build windows

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// CV-APPS-17: `report` prints one Markdown page with the findings of scan, apps --on-c, orphans and doctor.
// Read only. Every number comes from the function behind the single command.

const reportMax = 10 // rows shown for each part

type reportPart struct {
	title, cmd string // cmd lists all rows, "" when no command does
	head       []string
	rows       func() ([][]string, error)
}

var reportParts = []reportPart{
	{"Space on C:", "", []string{"Drive", "Free", "Total"}, reportSpace},
	{"Cleanable items", "cleanvibe scan", []string{"Size", "Kind", "Item", "Note"}, reportScan},
	{"Apps on C:", "cleanvibe apps --on-c", []string{"Size", "Tier", "App", "Folder"}, reportApps},
	{"Hidden giants", "cleanvibe apps --on-c", []string{"Size", "Rating", "Tool", "Folder", "Advice"}, reportGiants},
	{"Orphans", "cleanvibe orphans", []string{"Size", "Level", "Class", "Folder"}, reportOrphans},
	{"Move health", "cleanvibe doctor", []string{"Finding", "Details"}, reportDoctor},
}

// reportCmd prints the page part by part. A part that fails shows its error, and the others still run.
func reportCmd(args []string, w io.Writer) error {
	if len(args) > 0 {
		return fmt.Errorf("unknown argument %q. usage: cleanvibe report", args[0])
	}
	bw := bufio.NewWriter(w) // keeps the first write error, for example a full drive behind `> file`
	fmt.Fprintln(bw, "# CleanVibe report")
	failed := 0
	for _, p := range reportParts {
		fmt.Fprintf(bw, "\n## %s\n\n", p.title)
		bw.Flush() // ignored: checked at the end. The heading shows progress, a part can take minutes
		rows, err := p.rows()
		if err != nil {
			failed++
			fmt.Fprintf(bw, "**Error:** %s\n", mdCell(err.Error()))
			continue
		}
		left := max(len(rows)-reportMax, 0)
		if len(rows) == 0 {
			fmt.Fprintln(bw, "Nothing found.")
		} else {
			fmt.Fprintf(bw, "| %s |\n|%s\n", strings.Join(p.head, " | "), strings.Repeat(" --- |", len(p.head)))
		}
		for _, r := range rows[:len(rows)-left] {
			for _, c := range r {
				fmt.Fprintf(bw, "| %s ", mdCell(c))
			}
			fmt.Fprintln(bw, "|")
		}
		fmt.Fprintf(bw, "\nRows left out: %d.", left)
		if p.cmd != "" {
			fmt.Fprintf(bw, " All rows: `%s`", p.cmd)
		}
		fmt.Fprintln(bw)
	}
	if err := bw.Flush(); err != nil {
		return fmt.Errorf("cannot write the report: %w", err)
	}
	if failed > 0 {
		return fmt.Errorf("%d part(s) of the report failed", failed)
	}
	return nil
}

// mdCell makes s plain text on one line of a Markdown table. A backslash before a letter stays single:
// Markdown shows it as it is, and paths stay readable in the raw page.
func mdCell(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		switch {
		case unicode.IsControl(r):
			r = ' '
		case strings.ContainsRune("|`*_~<[&", r),
			r == '\\' && i+1 < len(rs) && (unicode.IsPunct(rs[i+1]) || unicode.IsSymbol(rs[i+1])):
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func reportSpace() ([][]string, error) {
	drive := defaultScope().Drive
	free, err := safefs.Opts.FreeBytes(drive + `\`)
	if err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return nil, err
	}
	var total uint64
	if err := windows.GetDiskFreeSpaceEx(p, nil, &total, nil); err != nil {
		return nil, err
	}
	return [][]string{{drive, human(free), human(int64(total))}}, nil
}

func reportScan() (rows [][]string, err error) {
	rules, warn, err := clLoadRules()
	if err != nil {
		return nil, err
	}
	if warn != nil {
		fmt.Fprintln(os.Stderr, "warning:", warn)
	}
	var b bytes.Buffer
	if err := clScanWith(&b, clFlagSet{json: true}, rules, clEnvNow()); err != nil {
		return nil, err
	}
	var v struct{ Items []*clItem }
	if err := json.Unmarshal(b.Bytes(), &v); err != nil {
		return nil, err
	}
	for _, it := range v.Items {
		if it.Size > 0 || it.Skip != "" { // the rows that scan prints
			rows = append(rows, []string{human(it.Size), it.Kind, it.Name, strings.TrimSpace(clNotes(it) + " " + it.Skip)})
		}
	}
	return rows, nil
}

func reportApps() (rows [][]string, err error) {
	for _, s := range stowaways() {
		rows = append(rows, []string{human(s.Size), s.Tier, s.Name, s.Dir})
	}
	return rows, nil
}

func reportGiants() (rows [][]string, err error) {
	for _, g := range giants() {
		size := human(g.Size)
		if g.Rating == "protected" {
			size = "-" // not measured
		}
		rows = append(rows, []string{size, g.Rating, g.Tool, g.Folder, strings.Join(g.Hints, "; ")})
	}
	return rows, nil
}

func reportOrphans() (rows [][]string, err error) {
	var b bytes.Buffer
	if err := orphansCmd([]string{"--json"}, &b, os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")); err != nil {
		return nil, err
	}
	var v struct{ Items []orphanJSON }
	if err := json.Unmarshal(b.Bytes(), &v); err != nil {
		return nil, err
	}
	// orphans sorts by score, the page shows the largest
	sort.SliceStable(v.Items, func(i, j int) bool { return v.Items[i].Bytes > v.Items[j].Bytes })
	for _, o := range v.Items {
		rows = append(rows, []string{human(o.Bytes), o.Level, o.Class, o.Path})
	}
	return rows, nil
}

func reportDoctor() (rows [][]string, err error) {
	// doctorJSON copies the text of doctor to stderr. The page has the same facts, so that copy goes nowhere.
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	defer null.Close()
	old := os.Stderr
	os.Stderr = null
	defer func() { os.Stderr = old }()
	var b bytes.Buffer
	_, derr := doctorJSON(&b, nil)
	var d doctorReport
	if err := json.Unmarshal(b.Bytes(), &d); err != nil {
		return nil, errors.Join(derr, err)
	}
	if derr != nil && len(d.Findings) == 0 { // with findings, the error only says that there are problems
		return nil, derr
	}
	// problems first, so that kept backups never push one out of the page
	sort.SliceStable(d.Findings, func(i, j int) bool { return d.Findings[i].Kind != dgKept && d.Findings[j].Kind == dgKept })
	for _, f := range d.Findings {
		rows = append(rows, []string{f.Kind, f.Message})
	}
	return rows, nil
}
