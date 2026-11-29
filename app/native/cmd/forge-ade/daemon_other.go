//go:build windows

package main

import (
	"os"
	"os/exec"
)

func configureDetachedProc(cmd *exec.Cmd) {}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	_, err := os.FindProcess(pid)
	return err == nil
}

func terminateProcess(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}
