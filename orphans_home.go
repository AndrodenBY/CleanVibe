//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Home-folder audit (CV-ORPH-6). Report only: nothing here deletes or moves.

// homeStandard are the folders Windows creates in %USERPROFILE%. They are not listed.
var homeStandard = map[string]bool{
	"documents": true, "desktop": true, "downloads": true, "pictures": true, "music": true, "videos": true,
	"favorites": true, "links": true, "contacts": true, "saved games": true, "searches": true,
	"3d objects": true, "appdata": true, "onedrive": true, "application data": true,
}

// homeProtected folders can hold keys, credentials or the user's own work. Prefix match for ".git".
var homeProtected = []string{".ssh", ".aws", ".azure", ".kube", ".gnupg", ".config", ".git", "source", "repos"}

func isHomeProtected(name string) bool {
	n := strings.ToLower(name)
	for _, p := range homeProtected {
		if n == p || (p == ".git" && strings.HasPrefix(n, p)) {
			return true
		}
	}
	return false
}

// homeHints maps a tool folder to name parts of apps that use it, when the folder name is not an app name.
var homeHints = map[string][]string{
	".gradle": {"gradle", "android studio", "intellij"},
	".m2":     {"maven", "intellij", "eclipse"},
	".nuget":  {"visual studio", "dotnet", ".net"},
	".vscode": {"visual studio code"},
	".cargo":  {"rust"},
	".docker": {"docker"},
	".npm":    {"node"},
}

type homeRow struct {
	Name, Class, Owner string
	Size               int64
}

// homeAudit lists the non-standard folders directly under home with owner and class.
func homeAudit(ix *ownerIndex, apps []appInfo, home string) (rows []homeRow) {
	ents, _ := os.ReadDir(home) // ignored: unreadable home lists nothing
	for _, e := range ents {
		if !e.IsDir() || homeStandard[strings.ToLower(e.Name())] || strings.HasPrefix(strings.ToLower(e.Name()), "onedrive") {
			continue
		}
		p := filepath.Join(home, e.Name())
		r := homeRow{Name: e.Name()}
		if isHomeProtected(e.Name()) {
			r.Class = "protected" // checked first: no owner or size rule can change it
			rows = append(rows, r)
			continue
		}
		r.Class = "unmatched"
		if app, ok := ix.OwnerOf(p, []string{home}); ok {
			r.Class, r.Owner = "owned", app
		} else {
		hints:
			for _, part := range homeHints[strings.ToLower(e.Name())] {
				for _, a := range apps {
					if strings.Contains(strings.ToLower(a.Name), part) {
						r.Class, r.Owner = "owned", a.Name
						break hints
					}
				}
			}
		}
		rows = append(rows, r)
	}
	paths := make([]string, len(rows))
	for i := range rows {
		paths[i] = filepath.Join(home, rows[i].Name)
	}
	for i, n := range dirSizes(paths) {
		rows[i].Size = n
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Size > rows[j].Size })
	return
}

// homeJSON is one item of orphans --home --json.
type homeJSON struct {
	Class string `json:"class"` // owned | unmatched | protected
	Bytes int64  `json:"bytes"`
	Path  string `json:"path"`
	Owner string `json:"owner,omitempty"`
}

func homeToJSON(rows []homeRow, home string) []homeJSON {
	items := []homeJSON{}
	for _, r := range rows {
		items = append(items, homeJSON{r.Class, r.Size, filepath.Join(home, r.Name), r.Owner})
	}
	return items
}

func printHomeAudit(w io.Writer, rows []homeRow) {
	for _, r := range rows {
		o := r.Owner
		if o == "" {
			o = "-"
		}
		fmt.Fprintf(w, "%-10s %10s  %-22s %s\n", r.Class, human(r.Size), r.Name, o)
	}
	fmt.Fprintf(w, "%d folders. Report only: nothing was changed. Protected and unmatched folders are never offered for deletion.\n", len(rows))
}
