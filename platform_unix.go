//go:build unix

package main

import (
	"os"
	"syscall"
)

var lockBusy = syscall.EWOULDBLOCK

func lockRefresh(f *os.File, wait bool) error {
	mode := syscall.LOCK_EX
	if !wait {
		mode |= syscall.LOCK_NB
	}
	return syscall.Flock(int(f.Fd()), mode)
}
func workerAttrs() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

func providerAttrs() *syscall.SysProcAttr { return nil }
