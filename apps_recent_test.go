//go:build windows

package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func recentRun(t *testing.T, apps []appInfo, birth map[string]time.Time, args ...string) (string, error) {
	t.Helper()
	oldI, oldB := installedAppsFn, birthFn
	t.Cleanup(func() { installedAppsFn, birthFn = oldI, oldB })
	installedAppsFn = func() []appInfo { return apps }
	birthFn = func(d string) (time.Time, bool) { v, ok := birth[d]; return v, ok }
	var w bytes.Buffer
	err := recentCmd(args, &w, time.Date(2026, 6, 15, 12, 0, 0, 0, time.Local))
	return w.String(), err
}

func ago(d int) string {
	return time.Date(2026, 6, 15, 0, 0, 0, 0, time.Local).AddDate(0, 0, -d).Format("20060102")
}

// CV-QA-7: was TestRecentAC1.
func TestApps_RecentAC1(t *testing.T) {
	apps := []appInfo{
		{Name: "Old", Dir: `C:\a\old`, InstallDate: ago(30), Size: 1},
		{Name: "Three", Dir: `C:\a\three`, InstallDate: ago(3), Size: 1},
		{Name: "One", Dir: `C:\a\one`, InstallDate: ago(1), Size: 1},
	}
	out, err := recentRun(t, apps, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "Old") { // negative: 30 days old is hidden
		t.Errorf("old app shown: %s", out)
	}
	i1, i3 := strings.Index(out, "One"), strings.Index(out, "Three")
	if i1 < 0 || i3 < 0 || i1 > i3 || !strings.Contains(out, "InstallDate") {
		t.Errorf("want One before Three: %s", out)
	}
	out, _ = recentRun(t, apps, nil, "--days", "60") // wider window shows all three
	if !strings.Contains(out, "Old") {
		t.Errorf("--days 60 should show Old: %s", out)
	}
	out, _ = recentRun(t, apps, nil, "1", "--days", "60") // N limits
	if strings.Contains(out, "Three") || !strings.Contains(out, "One") {
		t.Errorf("N=1 should keep only newest: %s", out)
	}
}

// CV-QA-7: was TestRecentAC2.
func TestApps_RecentAC2(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.Local)
	apps := []appInfo{
		{Name: "NoDate", Dir: `C:\a\nodate`, Size: 1},
		{Name: "Dated", Dir: `C:\a\dated`, InstallDate: ago(2), Size: 1},
		{Name: "NoFolder", Dir: `C:\a\gone`, Size: 1}, // no date, no folder time: skipped
	}
	out, _ := recentRun(t, apps, map[string]time.Time{`C:\a\nodate`: now.AddDate(0, 0, -1)})
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "NoDate") && !strings.Contains(l, "folder time") {
			t.Errorf("fallback not marked: %s", l)
		}
		if strings.Contains(l, "Dated") && strings.Contains(l, "folder time") {
			t.Errorf("registry date must not be marked as folder time: %s", l)
		}
	}
	if !strings.Contains(out, "NoDate") || strings.Contains(out, "NoFolder") {
		t.Errorf("unexpected rows: %s", out)
	}
}

// CV-QA-7: was TestRecentAC3.
func TestApps_RecentAC3(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.Local)
	apps := []appInfo{}
	for i, bad := range []string{"garbage", "2026", "20261345", "99991231", ""} { // 99991231 is in the future
		apps = append(apps, appInfo{Name: "Bad" + string(rune('A'+i)), Dir: `C:\a\bad` + string(rune('A'+i)), InstallDate: bad, Size: 1})
	}
	birth := map[string]time.Time{}
	for _, a := range apps {
		birth[a.Dir] = now.AddDate(0, 0, -1)
	}
	out, err := recentRun(t, apps, birth)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "folder time") != len(apps) {
		t.Errorf("all malformed dates must fall back: %s", out)
	}
}

// CV-QA-7: was TestRecentArgs.
func TestApps_RecentArgs(t *testing.T) {
	if n, d, err := parseRecentArgs([]string{"5", "--days", "3"}); err != nil || n != 5 || d != 3 {
		t.Errorf("got %d %d %v", n, d, err)
	}
	if n, d, err := parseRecentArgs(nil); err != nil || n != 0 || d != 7 {
		t.Errorf("defaults: %d %d %v", n, d, err)
	}
	for _, bad := range [][]string{{"--days"}, {"--days", "x"}, {"--days", "0"}, {"x"}, {"1", "2"}, {"-3"}} {
		if _, _, err := parseRecentArgs(bad); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: want usage error, got %v", bad, err)
		}
	}
	if out, _ := recentRun(t, nil, nil); !strings.Contains(out, "no apps") {
		t.Errorf("empty result message: %q", out)
	}
}

// CV-QA-7: was TestRegistryAppsKeepsInstallDate.
func TestApps_RegistryAppsKeepsInstallDate(t *testing.T) {
	root := t.TempDir()
	d := tmkdir(t, root, "Apps", "X")
	old, oldM := readEntriesFn, msiPathsFn
	t.Cleanup(func() { readEntriesFn, msiPathsFn = old, oldM })
	readEntriesFn = func() []rawEntry {
		return []rawEntry{{Key: "x", Name: "X", InstallLocation: d, InstallDate: "20260101"}}
	}
	msiPathsFn = func(map[string]bool) map[string][]string { return nil }
	res := registryApps(tscope(root))
	if len(res) != 1 || res[0].InstallDate != "20260101" {
		t.Errorf("got %+v", res)
	}
}
