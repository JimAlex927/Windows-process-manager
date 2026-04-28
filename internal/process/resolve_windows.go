//go:build windows

package process

import (
	"os"
	"path/filepath"
	"strings"
)

// resolveCommand adapts the command for Windows:
//  1. .bat / .cmd → wrap with cmd.exe /c <abs-path> [args...]
//  2. Relative path containing a separator → resolve to absolute
//     (Go 1.19+ refuses to exec relative paths found in the current dir)
//  3. Everything else → leave as-is, exec.LookPath handles PATH lookup
func resolveCommand(command string, args []string, cwd string) (string, []string) {
	ext := strings.ToLower(filepath.Ext(command))
	if ext == ".bat" || ext == ".cmd" {
		return "cmd.exe", append([]string{"/c", absPath(command, cwd)}, args...)
	}
	if !filepath.IsAbs(command) && strings.ContainsAny(command, `/\`) {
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
