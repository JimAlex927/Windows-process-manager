//go:build !windows

package process

import (
	"os"
	"path/filepath"
	"strings"
)

// resolveCommand adapts the command for Unix:
//  1. .sh / .bash files → wrap with /bin/sh <abs-path> [args...]
//  2. Relative path containing a separator → resolve to absolute
//  3. Everything else → leave as-is
func resolveCommand(command string, args []string, cwd string) (string, []string) {
	ext := strings.ToLower(filepath.Ext(command))
	if ext == ".sh" || ext == ".bash" {
		return "/bin/sh", append([]string{absPath(command, cwd)}, args...)
	}
	if !filepath.IsAbs(command) && strings.Contains(command, "/") {
		return absPath(command, cwd), args
	}
	return command, args
}

func absPath(path, cwd string) string {
	if filepath.IsAbs(path) {
		return path
	}
	base := cwd
	if base == "" {
		base, _ = os.Getwd()
	}
	return filepath.Join(base, path)
}
