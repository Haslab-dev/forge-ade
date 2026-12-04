//go:build !windows

package terminal

import "testing"

// TestBuildCommandUsesProcessGroup verifies children are started in their own
// process group so Stop can kill the whole tree, not just the direct PID.
func TestBuildCommandUsesProcessGroup(t *testing.T) {
	sess := NewRemoteShell("r", "ssh://c/x", "echo", []string{"hi"}, nil)
	cmd, err := BuildCommand(sess)
	if err != nil {
		t.Fatalf("BuildCommand: %v", err)
	}
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Error("expected SysProcAttr.Setpgid=true so the process runs in its own group")
	}

	local := NewShell("s", "")
	cmd2, err := BuildCommand(local)
	if err != nil {
		t.Fatalf("BuildCommand local: %v", err)
	}
	if cmd2.SysProcAttr == nil || !cmd2.SysProcAttr.Setpgid {
		t.Error("expected SysProcAttr.Setpgid=true for local shells too")
	}
}
