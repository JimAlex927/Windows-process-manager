//go:build !windows

package process

import (
	"os/exec"
	"syscall"
)

// killTree kills the process group so all descendants are terminated together.
// Requires Setpgid:true in SysProcAttr so the child gets its own process group.
func killTree(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err == nil {
		// Negative PID targets the whole process group.
		if kerr := syscall.Kill(-pgid, syscall.SIGKILL); kerr == nil {
			return nil
		}
	}
	return cmd.Process.Kill()
}
