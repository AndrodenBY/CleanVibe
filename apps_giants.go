//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// CV-APPS-13: hidden giants on C: (developer and runtime folders) with the safest way to relocate each.
// Report only. Nothing here rates SAFE: env var first, junction only as fallback.

const giantMin = 100 << 20 // below this a folder is not reported

type giantRule struct {
	Base, Rel, Tool string // Base: USERPROFILE, LOCALAPPDATA or PROGRAMDATA
	Env, Hint       string // Env: variable that relocates it ("" for none). Hint: the tool setting or advice.
	Rating          string // "prefer-env", "tool-setting", "special" or "protected"
	Fallback        bool   // a junction with `move` is an acceptable fallback
}

var giantRules = []giantRule{
	{"USERPROFILE", ".cargo", "Cargo", "CARGO_HOME", `set CARGO_HOME=D:\Dev\cargo`, "prefer-env", true},
	{"USERPROFILE", ".rustup", "Rustup", "RUSTUP_HOME", `set RUSTUP_HOME=D:\Dev\rustup`, "prefer-env", true},
	{"USERPROFILE", ".ollama", "Ollama", "OLLAMA_MODELS", `set OLLAMA_MODELS=D:\AI\ollama\models`, "prefer-env", true},
	{"USERPROFILE", ".gradle", "Gradle", "GRADLE_USER_HOME", `set GRADLE_USER_HOME=D:\Dev\gradle`, "prefer-env", true},
	{"USERPROFILE", `.nuget\packages`, "NuGet", "NUGET_PACKAGES", `set NUGET_PACKAGES=D:\Dev\nuget`, "prefer-env", true},
	{"LOCALAPPDATA", "npm-cache", "npm", "npm_config_cache", `set npm_config_cache=D:\Dev\npm-cache`, "prefer-env", true},
	{"LOCALAPPDATA", `pnpm\store`, "pnpm", "", `pnpm config set store-dir D:\Dev\pnpm-store`, "tool-setting", true},
	{"USERPROFILE", `.vscode\extensions`, "VS Code", "", "code --extensions-dir <folder>", "tool-setting", true},
	{"LOCALAPPDATA", "JetBrains", "JetBrains IDEs", "", "idea.properties: idea.system.path", "tool-setting", true},
	{"LOCALAPPDATA", "Packages", "MSIX / Store apps and WSL distros", "", "do not move or junction. Move a Store app in Settings > Apps. Export a WSL distro with `wsl --export` and `wsl --import`", "special", false},
	{"LOCALAPPDATA", "Docker", "Docker Desktop", "", "Docker Desktop > Settings > Resources > Disk image location. Do not junction the VHDX", "special", false},
	{"PROGRAMDATA", "Package Cache", "Windows installers", "", "do not move or delete: installers and repairs need it", "special", false},
	{"USERPROFILE", ".ssh", "SSH keys", "", "", "protected", false},
	{"USERPROFILE", ".aws", "AWS credentials", "", "", "protected", false},
	{"USERPROFILE", ".kube", "Kubernetes credentials", "", "", "protected", false},
}

type giant struct {
	Folder string   `json:"folder"`
	Tool   string   `json:"tool"`
	Size   int64    `json:"size"`
	Rating string   `json:"rating"`
	Env    string   `json:"env,omitempty"`
	Hints  []string `json:"hints"` // env var or tool setting first, junction fallback last
}

// giantSizeFn is a seam for tests (a fake 2 GB folder).
var giantSizeFn = dirSize

func giants() []giant {
	var res []giant
	c := defaultScope().Drive
	for _, r := range giantRules {
		base := os.Getenv(r.Base)
		if base == "" {
			continue
		}
		dir := filepath.Join(base, r.Rel)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		g := giant{Folder: dir, Tool: r.Tool, Rating: r.Rating, Env: r.Env, Hints: []string{}}
		if r.Rating != "protected" { // protected folders are listed at any size, with no size scan and no hint
			if offCFn(dir) {
				continue
			}
			if v := filepath.VolumeName(os.Getenv(r.Env)); r.Env != "" && v != "" && !strings.EqualFold(v, c) {
				continue // already relocated by its env var
			}
			if g.Size = giantSizeFn(dir); g.Size < giantMin {
				continue
			}
			g.Hints = append(g.Hints, r.Hint)
			if r.Fallback {
				g.Hints = append(g.Hints, "fallback: junction with `cleanvibe move`")
			}
		}
		res = append(res, g)
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].Size > res[j].Size })
	return res
}

func printGiants(w io.Writer, gs []giant) {
	if len(gs) == 0 {
		return
	}
	fmt.Fprintln(w, "\nHidden giants on C: (report only)")
	for _, g := range gs {
		if g.Rating == "protected" {
			fmt.Fprintf(w, "%10s  %-12s  %-40.40s  %s\n", "-", "protected", g.Tool, g.Folder)
			continue
		}
		lead := g.Rating
		if g.Env != "" {
			lead += ": " + g.Env
		}
		fmt.Fprintf(w, "%10s  %-12s  %-40.40s  %s\n", human(g.Size), g.Rating, g.Tool, g.Folder)
		fmt.Fprintf(w, "            %s  %s\n", lead, strings.Join(g.Hints, "; "))
	}
}

func jsonOnC(w io.Writer) error {
	return json.NewEncoder(w).Encode(map[string]any{"apps": stowaways(), "giants": giants()})
}
