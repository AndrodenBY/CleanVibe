//go:build !windows

package orphan

import (
	"errors"
	"path"
	"strings"
)

// Windows-style path helpers for other systems, so the scoring tests run on Linux with C:\ paths.
// ponytail: covers the paths the tests use (separators, . and .., case); no UNC or \\?\ handling. Production runs on Windows only.

func toSlash(p string) string { return strings.ReplaceAll(p, `\`, "/") }

func clean(p string) string { return strings.ReplaceAll(path.Clean(toSlash(p)), "/", `\`) }

func base(p string) string { return path.Base(toSlash(p)) }

func rel(root, p string) (string, error) {
	root, p = clean(root), clean(p)
	switch {
	case strings.EqualFold(root, p):
		return ".", nil
	case len(p) > len(root) && p[len(root)] == '\\' && strings.EqualFold(p[:len(root)], root):
		return p[len(root)+1:], nil
	}
	return "", errors.New("not under root")
}
