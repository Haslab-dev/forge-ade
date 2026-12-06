package acp

import (
	"path/filepath"
	"testing"
)

func TestCheckDestructiveAction(t *testing.T) {
	ws := t.TempDir()

	cases := []struct {
		name      string
		tool      string
		args      map[string]any
		whitelist []string
		wantBlock bool
	}{
		{
			name:      "safe ls command",
			tool:      "run_command",
			args:      map[string]any{"command": "ls -la"},
			wantBlock: false,
		},
		{
			name:      "rm -rf blocked",
			tool:      "run_command",
			args:      map[string]any{"command": "rm -rf /tmp/foo"},
			wantBlock: true,
		},
		{
			name:      "git push --force blocked",
			tool:      "run_command",
			args:      map[string]any{"command": "git push --force origin main"},
			wantBlock: true,
		},
		{
			name:      "DROP TABLE blocked",
			tool:      "run_command",
			args:      map[string]any{"command": "psql -c 'DROP TABLE users;'"},
			wantBlock: true,
		},
		{
			name:      "write inside workspace allowed",
			tool:      "write_to_file",
			args:      map[string]any{"TargetFile": filepath.Join(ws, "main.go")},
			wantBlock: false,
		},
		{
			name:      "write outside workspace blocked",
			tool:      "write_to_file",
			args:      map[string]any{"TargetFile": "/etc/hosts"},
			wantBlock: true,
		},
		{
			name:      "whitelisted rm -rf allowed",
			tool:      "run_command",
			args:      map[string]any{"command": "rm -rf ./dist"},
			whitelist: []string{"rm -rf ./dist"},
			wantBlock: false,
		},
		{
			name:      "whitelisted outside path allowed",
			tool:      "write_to_file",
			args:      map[string]any{"TargetFile": "/tmp/shared/out.txt"},
			whitelist: []string{"/tmp/shared/"},
			wantBlock: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, reason := CheckDestructiveAction(ws, tc.tool, tc.args, tc.whitelist)
			if got != tc.wantBlock {
				t.Fatalf("CheckDestructiveAction(%s) = (%v, %q), want %v", tc.name, got, reason, tc.wantBlock)
			}
		})
	}
}
