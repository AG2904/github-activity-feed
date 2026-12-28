//go:build windows

package test

import "syscall"

// detachedProcess is DETACHED_PROCESS: the child is started with no console at
// all, so CONOUT$ does not exist for it.
const detachedProcess = 0x00000008

func noConsoleAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: detachedProcess}
}
