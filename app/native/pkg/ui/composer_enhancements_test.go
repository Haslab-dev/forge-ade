package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestThreadNotesAndMentionExpansion(t *testing.T) {
	tmp := t.TempDir()
	eng := engine.NewEngine(tmp)
	defer eng.Close()
	app := NewAppUI(eng, tmp)
	defer app.Close()

	app.Agent.NewSession("Notes Test")
	note, ok := app.Agent.AddSessionNote("API Contract", "Keep v1 endpoints intact")
	if !ok || note.ID == "" {
		t.Fatalf("expected note to be added")
	}
	notes := app.Agent.SessionNotes()
	if len(notes) != 1 {
		t.Fatalf("expected 1 note, got %d", len(notes))
	}

	expanded := agent.ExpandNoteMentions("Please review @note:api-contract before editing", notes)
	if !strings.Contains(expanded, "<thread_notes>") || !strings.Contains(expanded, "Keep v1 endpoints intact") {
		t.Fatalf("expected expanded note content, got %q", expanded)
	}

	app.Agent.DeleteSessionNote(note.ID)
	if len(app.Agent.SessionNotes()) != 0 {
		t.Fatalf("expected 0 notes after delete")
	}
}

func TestKeepNotesPinColorUpdateAndModal(t *testing.T) {
	tmp := t.TempDir()
	eng := engine.NewEngine(tmp)
	defer eng.Close()
	app := NewAppUI(eng, tmp)
	defer app.Close()

	n1, ok1 := app.Agent.AddSessionNoteWithOptions("Regular Note", "Body 1", "", false)
	n2, ok2 := app.Agent.AddSessionNoteWithOptions("Pinned Note", "Body 2", "warning", true)
	if !ok1 || !ok2 {
		t.Fatalf("expected both notes to be added")
	}
	notes := app.Agent.SessionNotes()
	if len(notes) != 2 || notes[0].ID != n2.ID {
		t.Fatalf("expected pinned note %s first, got %+v", n2.ID, notes)
	}

	if !app.Agent.UpdateSessionNote(n1.ID, "Updated Regular", "Updated body", "info", true) {
		t.Fatalf("expected UpdateSessionNote to succeed")
	}
	if !app.Agent.SetSessionNoteColor(n2.ID, "success") {
		t.Fatalf("expected SetSessionNoteColor to succeed")
	}
	if !app.Agent.TogglePinSessionNote(n2.ID) {
		t.Fatalf("expected TogglePinSessionNote to succeed")
	}
	notes = app.Agent.SessionNotes()
	if notes[0].ID != n1.ID || !notes[0].Pinned || notes[0].Color != "info" {
		t.Fatalf("expected n1 pinned with info color first, got %+v", notes[0])
	}

	app.OpenThreadNotesModal()
	tw := ui.NewTesterWith(func(c *ui.Context) {
		app.renderThreadNotesModal(c)
	}, 1000, 720, ui.TesterOptions{Dark: true})
	tw.Frame()
	if err := tw.Click("Take a note..."); err != nil {
		t.Fatalf("expected Take a note... pill clickable: %v", err)
	}
	if !app.NoteComposerOpen {
		t.Fatalf("expected clicking Take a note... to open composer")
	}

	app.openExpandedNote(notes[0])
	tw.Frame()
	if err := tw.Click("Back"); err != nil {
		t.Fatalf("expected Back button in expanded note view: %v", err)
	}
	if app.NoteExpandedID != "" {
		t.Fatalf("expected Back button to close expanded note view")
	}
}

func TestArmedAgentSwitchAndUIDriver(t *testing.T) {
	tmp := t.TempDir()
	eng := engine.NewEngine(tmp)
	defer eng.Close()
	app := NewAppUI(eng, tmp)
	defer app.Close()

	app.armAgentSwitch("agent-custom", "Custom Agent", "acp", "custom-model-v1")
	if armed := app.currentArmedSwitch(); armed == nil || armed.AgentID != "agent-custom" {
		t.Fatalf("expected armed switch id agent-custom, got %+v", armed)
	}

	resp := app.Driver.Dispatch(AutomationRequest{Command: "set_input", Value: "Hello world"})
	if !resp.OK || resp.State == nil || resp.State.ComposerText != "Hello world" {
		t.Fatalf("unexpected driver set_input response: %+v", resp)
	}

	resp = app.Driver.Dispatch(AutomationRequest{Command: "open_modal", Value: "snapshots"})
	if !resp.OK || !app.ShowSnapshotsModal {
		t.Fatalf("expected snapshots modal open via driver")
	}

	// Render frames across new modals & popover to ensure zero UI panics.
	tw := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	tw.Frame()

	app.Driver.Dispatch(AutomationRequest{Command: "open_modal", Value: "notes"})
	tw.Frame()

	app.Driver.Dispatch(AutomationRequest{Command: "open_modal", Value: "model_popover"})
	tw.Frame()

	app.Driver.Dispatch(AutomationRequest{Command: "close_modals"})
	if app.ShowSnapshotsModal || app.ShowThreadNotesModal || app.ShowModelPopover {
		t.Fatalf("expected all modals closed via driver")
	}
}

func TestContextSnippetsCompareAndZoom(t *testing.T) {
	tmp := t.TempDir()
	eng := engine.NewEngine(tmp)
	defer eng.Close()
	app := NewAppUI(eng, tmp)
	defer app.Close()

	snip, ok := app.Agent.AddContextSnippet("Assistant", "func foo() {}")
	if !ok || snip.ID == "" {
		t.Fatalf("expected context snippet added")
	}
	expanded := agent.ExpandContextSnippets("Refactor this", app.Agent.ContextSnippetsSnapshot())
	if !strings.Contains(expanded, "<quoted_context>") || !strings.Contains(expanded, "func foo() {}") {
		t.Fatalf("expected expanded quoted context, got %q", expanded)
	}
	app.Agent.RemoveContextSnippet(0)
	if len(app.Agent.ContextSnippetsSnapshot()) != 0 {
		t.Fatalf("expected 0 snippets after removal")
	}

	app.ZoomIn()
	if app.UIScaleLabel() != "110%" {
		t.Fatalf("expected 110%% zoom, got %q", app.UIScaleLabel())
	}
	app.ResetZoom()
	if app.UIScaleLabel() != "" {
		t.Fatalf("expected empty zoom label at 100%%, got %q", app.UIScaleLabel())
	}

	app.toggleCompareMode()
	if !app.CompareModeEnabled {
		t.Fatalf("expected compare mode enabled")
	}
}

func TestOutlineExportAttentionAndModals(t *testing.T) {
	items := extractOutlineItems("main.go", "package main\n\ntype Config struct{}\nfunc Run() {}\n")
	if len(items) != 2 || items[0].Kind != "type" || items[1].Kind != "func" {
		t.Fatalf("unexpected go outline items: %+v", items)
	}
	mdItems := extractOutlineItems("README.md", "# Title\n## Section\n")
	if len(mdItems) != 2 || mdItems[0].Kind != "heading" {
		t.Fatalf("unexpected md outline items: %+v", mdItems)
	}

	tmp := t.TempDir()
	eng := engine.NewEngine(tmp)
	defer eng.Close()
	app := NewAppUI(eng, tmp)
	defer app.Close()

	sess := app.Agent.NewSession("Export Test")
	sess.Messages = append(sess.Messages, &agent.ChatMessage{
		ID: 1, Role: "assistant", Text: "Done!", Done: true,
		PendingQuestions: []agent.AgentQuestion{{ID: "q1", Question: "Proceed?", Options: []string{"Yes", "No"}}},
	})
	if !sessionNeedsAttention(sess) {
		t.Fatalf("expected session with pending question to need attention")
	}
	md := FormatSessionMarkdown(sess)
	if !strings.Contains(md, "# Export Test") || !strings.Contains(md, "Done!") {
		t.Fatalf("unexpected markdown export: %q", md)
	}

	tw := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	tw.Frame()
	app.OpenShortcutsModal()
	tw.Frame()
	app.ShowShortcutsModal = false

	app.OpenWorktreeManagerModal()
	tw.Frame()
	app.ShowWorktreeManagerModal = false

	if expr, ok := parseNaturalCron("every weekday at 9am"); !ok || expr != "0 9 * * 1-5" {
		t.Fatalf("expected weekday 9am cron, got %q (ok=%v)", expr, ok)
	}

	// Fork from turn + Sticky scope + Keybinding conflict + New modals
	forked := app.Agent.ForkSessionFromMessage(sess.ID, 1)
	if forked == nil || !strings.HasPrefix(forked.Title, "Fork · ") || len(forked.Messages) != 1 {
		t.Fatalf("unexpected forked session: %+v", forked)
	}
	scope := enclosingScopeForLine("main.go", "package main\nfunc Alpha() {\n}\nfunc Beta() {\n}\n", 2)
	if scope == nil || !strings.Contains(scope.Name, "Alpha") {
		t.Fatalf("expected Alpha enclosing scope, got %+v", scope)
	}
	if conflict := detectKeybindingConflict(map[string]string{}, "Open Settings", "⌘K / ⌘P"); conflict == "" {
		t.Fatalf("expected conflict with Quick Open & Command Palette")
	}

	app.OpenQuickFixModal()
	tw.Frame()
	app.ShowQuickFixModal = false

	app.OpenMCPPlaygroundModal()
	tw.Frame()
	app.ShowMCPPlaygroundModal = false
}
