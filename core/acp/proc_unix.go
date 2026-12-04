//go:build !windows

package acp

import (
	"os/exec"
	"syscall"
)

func setProcGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func interruptProcGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGINT)
}

func terminateProcGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGTERM)
}

func killProcGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
