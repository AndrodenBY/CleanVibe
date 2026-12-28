package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type mut struct{ id, file, old, new string }

var muts = []mut{
	{"M1 deny-list check skipped in delete", "clean_safe.go", "if clDenied(p) {\n\t\tst.Denied++", "if false && clDenied(p) {\n\t\tst.Denied++"},
	{"M2 drive root not denied", "internal/safefs/deny.go", "if len(p) <= 3 { // drive root\n\t\treturn true", "if len(p) <= 3 { // drive root\n\t\treturn false"},
	{"M3 Program Files tree not denied", "internal/safefs/deny.go", "if normUnder(p, r) {", "if false && normUnder(p, r) {"},
	{"M4 junction not skipped in delete", "clean_safe.go", "case clLinkAttrs(fi, attrs):\n\t\tst.Links++", "case false && clLinkAttrs(fi, attrs):\n\t\tst.Links++"},
	{"M5 free-space compare off", "move_space.go", "free < need", "free < 0"},
	{"M6 5 percent margin removed", "move_space.go", "return n + n/20 }", "return n }"},
	{"M7 verify step skipped", "move_copy.go", "if err := verifyFn(src, dst); err != nil {\n\t\tos.RemoveAll(dst)", "if err := verifyFn(src, dst); err != nil && false {\n\t\tos.RemoveAll(dst)"},
	{"M8 running-app check skipped", "move.go", "if err := checkNotRunning(src); err != nil {\n\t\treturn err\n\t}\n\trec :=", "if err := checkNotRunning(src); err != nil && false {\n\t\treturn err\n\t}\n\trec :="},
	{"M9 existing destination allowed", "move.go", "if exists(dst) {\n\t\treturn fmt.Errorf(\"%s already exists\"", "if false && exists(dst) {\n\t\treturn fmt.Errorf(\"%s already exists\""},
	{"M10 journal not written first (same drive)", "move.go", "if err := rec.save(); err != nil { // journal first: no record, no move", "if err := error(nil); err != nil { // journal first: no record, no move"},
	{"M11 rollback keeps target copy", "move_journal.go", "if !r.Same {\n\t\tif err := os.RemoveAll(r.Dst)", "if false && !r.Same {\n\t\tif err := os.RemoveAll(r.Dst)"},
	{"M12 target inside source allowed", "move.go", "if underOrEq(dst, src) {", "if false && underOrEq(dst, src) {"},
	{"M13 system path WINDIR move allowed", "move.go", "if bad != \"\" && underOrEq(p, canonOrRaw(bad)) {", "if false && bad != \"\" && underOrEq(p, canonOrRaw(bad)) {"},
	{"M14 recent files not kept", "clean_safe.go", "fi.ModTime().After(o.Cutoff)", "fi.ModTime().After(o.Cutoff.AddDate(100, 0, 0))"},
	{"M15 junction-skip at rule root", "clean.go", "if clIsLink(fi) && it.mode != \"glob\" {", "if false && clIsLink(fi) && it.mode != \"glob\" {"},
	{"M16 recovery skips live-process check", "move_journal.go", "(r.PID != os.Getpid() && pidAlive(r.PID))", "false"},
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "reports") {
			return fs.SkipDir
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if strings.HasSuffix(p, ".exe") {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(filepath.Join(dst, rel))
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

func main() {
	src := os.Args[1]
	skip := os.Args[2]
	only := map[string]bool{}
	for _, a := range os.Args[3:] {
		only[a] = true
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 3)
	var mu sync.Mutex
	for _, m := range muts {
		if len(only) > 0 && !only[strings.Fields(m.id)[0]] {
			continue
		}
		wg.Add(1)
		go func(m mut) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			dir, _ := os.MkdirTemp("", "mut")
			defer os.RemoveAll(dir)
			res := ""
			if err := copyTree(src, dir); err != nil {
				res = "COPY ERROR " + err.Error()
			} else {
				f := filepath.Join(dir, m.file)
				b, _ := os.ReadFile(f)
				s := strings.ReplaceAll(string(b), "\r\n", "\n")
				if strings.Count(s, m.old) != 1 {
					res = fmt.Sprintf("PATTERN COUNT %d", strings.Count(s, m.old))
				} else {
					os.WriteFile(f, []byte(strings.Replace(s, m.old, m.new, 1)), 0o644)
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
					defer cancel()
					c := exec.CommandContext(ctx, "go", "test", "-count=1", "-failfast", "-timeout", "15m", "-skip", skip, "./...")
					c.Dir = dir
					var out bytes.Buffer
					c.Stdout, c.Stderr = &out, &out
					err := c.Run()
					o := out.String()
					switch {
					case err == nil:
						res = "SURVIVED"
					case strings.Contains(o, "[build failed]") || strings.Contains(o, "[setup failed]"):
						res = "BUILD ERROR: " + firstLine(o, "")
					default:
						res = "KILLED by " + firstLine(o, "--- FAIL")
						if strings.HasSuffix(res, "by ") {
							res += "OTHER: " + strings.Join(strings.Fields(o)[max(0, len(strings.Fields(o))-40):], " ")
						}
					}
				}
			}
			mu.Lock()
			fmt.Printf("%s => %s\n", m.id, res)
			mu.Unlock()
		}(m)
	}
	wg.Wait()
}

func firstLine(s, pat string) string {
	for _, l := range strings.Split(s, "\n") {
		if pat == "" && strings.TrimSpace(l) != "" || pat != "" && strings.Contains(l, pat) {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
