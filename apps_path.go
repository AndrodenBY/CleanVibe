//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// pathEcosystem maps a tool name on %PATH% to the data folder names its ecosystem uses.
// Names are normName form. Short names (uv) are allowed here only because the table is explicit.
var pathEcosystem = map[string][]string{
	"uv": {"uv"}, "uvx": {"uv"},
	"node": {"npm", "npmcache", "nodegyp", "node"}, "npm": {"npm", "npmcache", "nodegyp"}, "npx": {"npm", "npmcache"},
	"pnpm": {"pnpm", "pnpmstate"}, "yarn": {"yarn"},
	"go":    {"gobuild"},
	"cargo": {"cargo", "rustup"}, "rustup": {"cargo", "rustup"}, "rustc": {"rustup"},
	"scoop": {"scoop"}, "fnm": {"fnm"}, "nvm": {"nvm"}, "pip": {"pip"}, "python": {"pip"},
}

// pathFolderOwners maps a folder name found in a %PATH% entry to the owners it implies.
var pathFolderOwners = map[string][]string{
	"scoop": {"scoop"}, ".cargo": {"cargo", "rustup"}, ".rustup": {"rustup"}, "nvm": {"nvm"}, "fnm": {"fnm"},
}

// pathOwners scans %PATH% and returns normalised folder-name tokens -> tool name.
// Bad segments (empty, malformed quotes, missing folders, UNC paths, Windows folders) are skipped.
// ponytail: UNC entries are skipped because a dead share can hang ReadDir; add a timeout if they matter.
func pathOwners() map[string]string {
	out := map[string]string{}
	seen := map[string]bool{}
	win := strings.ToLower(filepath.Clean(os.Getenv("WINDIR")))
	for _, seg := range filepath.SplitList(os.Getenv("PATH")) {
		seg = strings.TrimSpace(seg)
		if seg == "" || strings.Contains(seg, `"`) || strings.HasPrefix(seg, `\\`) {
			continue
		}
		dir := filepath.Clean(seg)
		key := strings.ToLower(dir)
		if seen[key] || (win != "." && (key == win || strings.HasPrefix(key, win+`\`))) {
			continue
		}
		seen[key] = true
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, part := range strings.Split(key, `\`) {
			for _, o := range pathFolderOwners[part] {
				out[o] = part
			}
		}
		for _, e := range ents {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if e.IsDir() || (ext != ".exe" && ext != ".cmd" && ext != ".bat") {
				continue
			}
			stem := normName(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
			for _, o := range pathEcosystem[stem] {
				out[o] = stem
			}
			if len(stem) >= 3 {
				out[stem] = stem
			}
		}
	}
	return out
}

// addPathOwners lets %PATH% tool names own a folder by exact name only (never by substring).
func (ix *ownerIndex) addPathOwners(m map[string]string) {
	ix.pathToks = m
}
