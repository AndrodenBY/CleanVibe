//go:build windows

package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildVersioned(t *testing.T, ldflags string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds the binary, skipped with -short")
	}
	exe := filepath.Join(t.TempDir(), "cv.exe")
	args := []string{"build", "-o", exe}
	if ldflags != "" {
		args = append(args, "-ldflags", ldflags)
	}
	if out, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return exe
}

// CV-QA-7: was TestVersion.
func TestCLI_Version(t *testing.T) { // CV-CI-1 AC1-AC3
	dev := buildVersioned(t, "")
	set := buildVersioned(t, "-X main.version=1.2.3")
	for _, c := range []struct{ exe, arg, want string }{
		{dev, "--version", "cleanvibe dev"},
		{set, "version", "cleanvibe 1.2.3"},
	} {
		out, err := exec.Command(c.exe, c.arg).Output()
		if err != nil || strings.TrimSpace(string(out)) != c.want {
			t.Errorf("%s %s = %q, %v; want %q", c.exe, c.arg, out, err, c.want)
		}
	}
	err := exec.Command(dev, "version", "extra").Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 {
		t.Errorf("version extra: got %v, want exit code 2", err)
	}
}
