//go:build windows

package process

import (
	"os/exec"
	"strconv"
)

// killTree kills the process and all its descendants using taskkill /F /T.
// This is necessary because cmd.exe spawns child processes (e.g. java.exe from
// startup.cmd) that would otherwise survive after the parent is killed.
func killTree(cmd *exec.Cmd) error {
	pid := cmd.Process.Pid
	out, err := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid)).CombinedOutput()
	if err != nil {
		// taskkill exits non-zero if the process is already gone; that's fine.
		_ = cmd.Process.Kill()
		_ = out
	}
	return nil
}
