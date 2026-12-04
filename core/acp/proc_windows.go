//go:build windows

package acp

import (
	"os/exec"
	"syscall"
)

func setProcGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

func interruptProcGroup(pid int) {}

func terminateProcGroup(pid int) {}

func killProcGroup(pid int) {}
