//go:build !windows

package test

import "syscall"

// Setsid puts the child in a new session with no controlling terminal, so
// /dev/tty cannot be opened for it.
func noConsoleAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
