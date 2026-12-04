//go:build !windows

package watcher

import "syscall"

func init() {
	// Try to increase open file limit — fsnotify needs 1 FD per watched dir.
	var rLimit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rLimit); err == nil {
		if rLimit.Cur < 10240 {
			rLimit.Cur = 10240
			_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &rLimit)
		}
	}
}
