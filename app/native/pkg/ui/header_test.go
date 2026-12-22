package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hasdev/forge-ade/app/native/pkg/workspace"
)

func TestResolveExternalTargetDir(t *testing.T) {
	wsDir := t.TempDir()
	subDir := filepath.Join(wsDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(subDir, "main.go")
	if err := os.WriteFile(filePath, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no user home dir")
	}

	app := &AppUI{
		Workspace: &workspace.WorkspaceState{RootDir: wsDir},
	}

	if got := app.resolveExternalTargetDir(""); got != wsDir {
		t.Fatalf("empty target: got %q, want %q", got, wsDir)
	}
	if got := app.resolveExternalTargetDir(subDir); got != subDir {
		t.Fatalf("dir target: got %q, want %q", got, subDir)
	}
	if got := app.resolveExternalTargetDir(filePath); got != subDir {
		t.Fatalf("file target: got %q, want %q", got, subDir)
	}
	if got := app.resolveExternalTargetDir("ssh://host/var/www"); got != home {
		t.Fatalf("ssh target: got %q, want %q", got, home)
	}
	if got := app.resolveExternalTargetDir(filepath.Join(wsDir, "missing-dir")); got != home {
		t.Fatalf("missing target: got %q, want %q", got, home)
	}
}
