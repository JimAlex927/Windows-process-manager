//go:build !windows

package process

import "syscall"

// newSysProcAttr detaches the child from the terminal and puts it in its own
// process group so killTree can target the whole tree with a negative PID.
func newSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		Setsid:  true,
		Setpgid: true,
	}
}
