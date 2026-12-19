package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestGroupPopoverModelsAndReasoning(t *testing.T) {
	raw := []string{
		"gemini-helium-high",
		"gemini-helium-xhigh",
		"gemini-helium-medium",
		"gemini-helium-low",
		"claude-opus-5-5-high",
		"claude-opus-5-5-low",
		"sonnet",
	}
	groups := groupPopoverModels(raw)
	if len(groups) != 3 {
		t.Fatalf("expected 3 grouped base models, got %d: %+v", len(groups), groups)
	}
	he := groups[0]
	if he.base != "gemini-helium" || he.display != "Gemini Helium" {
		t.Fatalf("unexpected helium group: %+v", he)
	}
	if len(he.efforts) != 4 || he.efforts[0] != "low" || he.efforts[3] != "xhigh" {
		t.Fatalf("expected ordered efforts [low medium high xhigh], got %v", he.efforts)
	}
	if he.defaultID != "gemini-helium-high" {
		t.Fatalf("expected defaultID gemini-helium-high, got %q", he.defaultID)
	}
}

func TestActiveComputerToolRunning(t *testing.T) {
	app := &AppUI{}
	sess := &agent.AgentSession{
		Messages: []*agent.ChatMessage{
			{Role: "user", Text: "check code"},
			{Role: "assistant", Tools: []*agent.ToolExecution{{ToolName: "read_file", Status: "running"}}},
		},
	}
	if app.activeComputerToolRunning(sess) {
		t.Fatal("expected false when only non-computer tool is running")
	}
	sess.Messages[1].Tools = append(sess.Messages[1].Tools, &agent.ToolExecution{ToolName: "forge_computer_click", Status: "running"})
	if !app.activeComputerToolRunning(sess) {
		t.Fatal("expected true when forge_computer_* tool is running")
	}
}

func TestModelPopoverRendersAndMaximizedFilesIDE(t *testing.T) {
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	app.ShowModelPopover = true

	twPop := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	if _, ok := twPop.Find("All Providers (⌘M)"); !ok {
		t.Fatal("expected model popover to render when ShowModelPopover is true")
	}

	// Maximizing RightTabFiles must render the VSCode-like split (Explorer left + Editor right), never a 1280px stretched tree.
	app.ShowModelPopover = false
	app.ShowRightDrawer = true
	app.RightDrawerMaximized = true
	app.RightDrawerTab = RightTabFiles
	twIDE := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	emptyRect, ok := twIDE.Find("Select a file from Explorer to open")
	if !ok {
		t.Fatal("expected IDE Editor empty pane beside Explorer when RightTabFiles is maximized")
	}
	if emptyRect.X < 240 {
		t.Fatalf("expected Editor pane to the right of the 260px Explorer, got x=%.0f", emptyRect.X)
	}
}
