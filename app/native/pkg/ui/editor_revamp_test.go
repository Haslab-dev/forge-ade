package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/palette"
	"github.com/hasdev/forge-ade/app/native/pkg/workspace"
)

func TestEditorRevampEnterFromRailInheritsActiveWorkspace(t *testing.T) {
	wsDir := t.TempDir()
	eng := engine.NewEngine(t.TempDir())
	app := NewAppUI(eng, wsDir)
	defer app.Close()

	app.EditorWorkspacePath = ""
	app.enterEditorModeFromRail()

	if app.Mode != ModeEditor {
		t.Fatalf("expected ModeEditor, got %d", app.Mode)
	}
	if app.EditorWorkspacePath != wsDir {
		t.Fatalf("expected EditorWorkspacePath=%q, got %q", wsDir, app.EditorWorkspacePath)
	}
	if !app.ShowLeftSidebar || app.ShowRightDrawer {
		t.Fatalf("expected left sidebar open and right drawer closed (left=%v right=%v)", app.ShowLeftSidebar, app.ShowRightDrawer)
	}
}

func TestEditorRevampSearchModesAndRegexValidation(t *testing.T) {
	wsDir := t.TempDir()
	filePath := filepath.Join(wsDir, "sample.go")
	if err := os.WriteFile(filePath, []byte("package main\nfunc Hello() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eng := engine.NewEngine(t.TempDir())
	app := NewAppUI(eng, wsDir)
	defer app.Close()

	app.FileSearchMode = "symbols"
	app.SymbolSearchHits = []palette.SymbolHit{{Path: "sample.go", Line: 2, Content: "func Hello()"}}
	if got := app.editorSearchResultCount(); got != 1 {
		t.Fatalf("symbols count: got %d, want 1", got)
	}

	app.FileSearchMode = "content"
	app.FileSearchRegex = true
	app.FileSearchQuery = "[unclosed"
	app.runEditorSearch()
	if app.FileSearchError == "" {
		t.Fatal("expected inline regex validation error for invalid pattern")
	}

	app.FileSearchQuery = `func\s+Hello`
	if errMsg := app.validateEditorSearchRegex(); errMsg != "" {
		t.Fatalf("expected valid regex, got error %q", errMsg)
	}

	tw := ui.NewTesterWith(func(c *ui.Context) {
		app.renderFileSearch(c)
	}, 320, 600, ui.TesterOptions{Dark: true})
	for _, label := range []string{"Files", "Symbols", "Content"} {
		if _, ok := tw.Find(label); !ok {
			t.Fatalf("expected search mode tab %q in renderFileSearch", label)
		}
	}
}

func TestEditorRevampOpenSearchHitPreservesStandaloneEditorMode(t *testing.T) {
	wsDir := t.TempDir()
	filePath := filepath.Join(wsDir, "main.go")
	if err := os.WriteFile(filePath, []byte("package main\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eng := engine.NewEngine(t.TempDir())
	app := NewAppUI(eng, wsDir)
	defer app.Close()

	app.Mode = ModeEditor
	app.EditorPaneOpen = false
	app.Workspace = workspace.NewWorkspaceState(wsDir)
	app.openSearchHitAtLine("main.go", 2, "Run")

	if app.EditorPaneOpen {
		t.Fatal("openSearchHitAtLine must not set EditorPaneOpen=true in standalone ModeEditor")
	}
	if app.SelectedFile != "main.go" {
		t.Fatalf("expected SelectedFile='main.go', got %q", app.SelectedFile)
	}
}

func TestEditorRevampExplorerShowsOpenFiles(t *testing.T) {
	wsDir := t.TempDir()
	filePath := filepath.Join(wsDir, "alpha.go")
	if err := os.WriteFile(filePath, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eng := engine.NewEngine(t.TempDir())
	app := NewAppUI(eng, wsDir)
	defer app.Close()

	app.Mode = ModeEditor
	if _, err := app.Editor.OpenFile(filePath, "alpha.go"); err != nil {
		t.Fatal(err)
	}
	tw := ui.NewTesterWith(func(c *ui.Context) {
		app.renderFileTree(c)
	}, 320, 600, ui.TesterOptions{Dark: true})
	// ForgeADE v2 removes the duplicate OPEN FILES header (tabs live in PaneTabBar).
	if _, ok := tw.Find("OPEN FILES · 1"); ok {
		t.Fatal("expected duplicate OPEN FILES section to be removed in ForgeADE v2")
	}
	if _, ok := tw.Find("alpha.go"); !ok {
		t.Fatal("expected alpha.go listed in workspace file tree")
	}
}
