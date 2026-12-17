//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"syscall"
	"time"
)

const recentUsage = "usage: cleanvibe apps --recent [N] [--days D]"

// birthFn returns the creation time of a folder. Seam for tests.
var birthFn = func(dir string) (time.Time, bool) {
	fi, err := os.Stat(dir)
	if err != nil {
		return time.Time{}, false
	}
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return time.Unix(0, a.CreationTime.Nanoseconds()), true
	}
	return time.Time{}, false
}

// installTime returns the install time of an app and where it came from:
// "InstallDate" when the registry value is a valid past date, else "folder time".
func installTime(a appInfo, now time.Time) (time.Time, string, bool) {
	if t, err := time.ParseInLocation("20060102", a.InstallDate, time.Local); err == nil && !t.After(now) {
		return t, "InstallDate", true
	}
	if t, ok := birthFn(a.Dir); ok {
		return t, "folder time", true
	}
	return time.Time{}, "", false
}

func parseRecentArgs(args []string) (n, days int, err error) {
	days = 7
	for i := 0; i < len(args); i++ {
		if args[i] == "--days" {
			if i+1 >= len(args) {
				return 0, 0, fmt.Errorf("--days needs a number. %s", recentUsage)
			}
			i++
			if days, err = strconv.Atoi(args[i]); err != nil || days < 1 {
				return 0, 0, fmt.Errorf("--days needs a positive number. %s", recentUsage)
			}
		} else if v, e := strconv.Atoi(args[i]); e == nil && v > 0 && n == 0 {
			n = v
		} else {
			return 0, 0, fmt.Errorf("unknown argument %q. %s", args[i], recentUsage)
		}
	}
	return
}

func recentCmd(args []string, w io.Writer, now time.Time) error {
	n, days, err := parseRecentArgs(args)
	if err != nil {
		return err
	}
	type row struct {
		a   appInfo
		t   time.Time
		src string
	}
	var rows []row
	cut := now.AddDate(0, 0, -days)
	for _, a := range installedAppsFn() {
		if t, src, ok := installTime(a, now); ok && !t.Before(cut) {
			rows = append(rows, row{a, t, src})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].t.After(rows[j].t) })
	if n > 0 && len(rows) > n {
		rows = rows[:n]
	}
	apps := make([]appInfo, len(rows))
	for i, r := range rows {
		apps[i] = r.a
	}
	fillSizes(apps)
	for i, r := range rows {
		r.a = apps[i]
		fmt.Fprintf(w, "%10s  %s  %-11s  %-40.40s  %s\n", human(r.a.Size), r.t.Format("2006-01-02"), r.src, r.a.Name, r.a.Dir)
	}
	if len(rows) == 0 {
		fmt.Fprintf(w, "no apps installed in the last %d days\n", days)
	}
	return nil
}
