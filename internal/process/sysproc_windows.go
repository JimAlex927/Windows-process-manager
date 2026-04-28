//go:build windows

package process

import "syscall"

// newSysProcAttr hides the console window on Windows.
func newSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}
