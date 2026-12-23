//go:build windows

package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// CV-CLEAN-21: Go keeps found fuzz inputs in %LOCALAPPDATA%\go-build\fuzz\<import path>\<FuzzName>.
// All fixtures live in the temp folders of clSandbox, never in the real go-build.

// fuzzInputs writes one fuzz input below a package folder of each risky name and returns the files.
func fuzzInputs(t *testing.T, local, goBuild string) (files []string) {
	t.Helper()
	for _, pkg := range []string{"cache", "logs", "temp", "tmp"} {
		f := filepath.Join(local, goBuild, `fuzz\mod\internal`, pkg, `FuzzX\in`)
		clWrite(t, f, "12345")
		files = append(files, f)
	}
	return files
}

func fuzzWantAll(t *testing.T, files []string) {
	t.Helper()
	for _, f := range files {
		if !clExists(f) {
			t.Errorf("fuzz input was deleted: %s", f)
		}
	}
}

func TestClean_DetectKeepsGoFuzzInputs(t *testing.T) {
	for _, goBuild := range []string{"go-build", "Go-Build"} { // AC1, AC3
		t.Run(goBuild, func(t *testing.T) {
			local, _ := clSandbox(t)
			files := fuzzInputs(t, local, goBuild)

			var scan, dry, real bytes.Buffer // AC2: scan and the dry run
			clRenderScan(&scan, clScanItems(nil, true, nil), clEnv{})
			if err := clCleanWith(&dry, clFlagSet{all: true}, nil, clEnv{}); err != nil {
				t.Fatal(err)
			}
			for name, out := range map[string]string{"scan": scan.String(), "dry run": dry.String()} {
				if strings.Contains(strings.ToLower(out), `\go-build\`) {
					t.Errorf("%s names a folder below go-build:\n%s", name, out)
				}
			}

			if err := clCleanWith(&real, clFlagSet{all: true, yes: true}, nil, clEnv{}); err != nil {
				t.Fatal(err)
			}
			fuzzWantAll(t, files)
		})
	}
}

// AC4: only the first-level go-build of LOCALAPPDATA is skipped.
func TestClean_DetectStillFindsOtherGoBuild(t *testing.T) {
	local, roam := clSandbox(t)
	want := []string{ // in walk order
		filepath.Join(local, `OtherApp\Cache`),
		filepath.Join(local, `OtherApp\go-build\Cache`),
		filepath.Join(local, `go-build-tool\Cache`),
		filepath.Join(roam, `go-build\Cache`),
	}
	for _, d := range want {
		clWrite(t, filepath.Join(d, "f.bin"), "12345")
	}
	var got []string
	for _, it := range clDetectItems(nil, nil) {
		got = append(got, it.Name)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// AC5: the rule go-build-cache still cleans the cache part. The rule is a copy of the one in CV-CLEAN-19.
func TestClean_GoBuildCacheRuleStillCleans(t *testing.T) {
	local, _ := clSandbox(t)
	files := fuzzInputs(t, local, "go-build")
	cached := filepath.Join(local, `go-build\00\00ab-d`)
	clWrite(t, cached, "12345")
	rs, err := clParseRules([]byte(`[{"id":"go-build-cache","name":"Go build cache","kind":"dir","paths":["%LOCALAPPDATA%\\go-buil?\\[0-9a-f][0-9a-f]"],"safe":true,"admin":false,"exes":["go.exe","gopls.exe"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := clCleanWith(&out, clFlagSet{yes: true}, rs, clEnv{}); err != nil {
		t.Fatal(err)
	}
	if clExists(cached) {
		t.Errorf("the rule did not clean %s:\n%s", cached, out.String())
	}
	fuzzWantAll(t, files)
}
