package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestTilingPaneManagerLifecycle(t *testing.T) {
	mgr := NewTilingPaneManager(PaneTab{
		ID:      "t1",
		Title:   "Agent",
		Surface: PaneSurface{Kind: SurfaceAgentThread, SessionID: "s1"},
	})
	if mgr.LeafCount() != 1 {
		t.Fatalf("expected 1 leaf, got %d", mgr.LeafCount())
	}

	// Splitting too small must be rejected (min 320px width).
	if _, ok := mgr.SplitPane(mgr.FocusedID, SplitHorizontal, PaneTab{ID: "t-tiny"}, 500, 400); ok {
		t.Fatal("expected horizontal split below min pane width to be rejected")
	}

	firstPane := mgr.FocusedID
	secondPane, ok := mgr.SplitPane(firstPane, SplitHorizontal, PaneTab{
		ID:      "t2",
		Title:   "Terminal",
		Surface: PaneSurface{Kind: SurfaceSSHTerminal},
	}, 1200, 700)
	if !ok || secondPane == "" {
		t.Fatal("expected horizontal split to succeed")
	}
	if mgr.LeafCount() != 2 || mgr.FocusedID != secondPane {
		t.Fatalf("expected 2 leaves focused on %s, got count=%d focus=%s", secondPane, mgr.LeafCount(), mgr.FocusedID)
	}

	// Geometry should respect 6px matte gutter.
	rects := mgr.ComputeRects(1206, 700)
	if len(rects) != 2 {
		t.Fatalf("expected 2 rects, got %d", len(rects))
	}
	if rects[0].W != 600 || rects[1].X != 606 || rects[1].W != 600 {
		t.Fatalf("unexpected gutter math: %+v", rects)
	}

	// Move focus left -> firstPane.
	if !mgr.MoveFocus("left", 1206, 700) || mgr.FocusedID != firstPane {
		t.Fatalf("expected focus move left to %s, got %s", firstPane, mgr.FocusedID)
	}

	// Zoom toggles single rect without destroying tree.
	if !mgr.ToggleZoom() {
		t.Fatal("expected zoom on")
	}
	if zRects := mgr.ComputeRects(1206, 700); len(zRects) != 1 || zRects[0].W != 1206 {
		t.Fatalf("expected single zoomed rect, got %+v", zRects)
	}
	if mgr.ToggleZoom() {
		t.Fatal("expected zoom off")
	}

	// Close last tab in second leaf collapses split back to 1 leaf.
	if !mgr.CloseTab(secondPane, "t2") {
		t.Fatal("expected closing tab to succeed")
	}
	if mgr.LeafCount() != 1 || mgr.FocusedID != firstPane {
		t.Fatalf("expected collapsed single leaf %s, got count=%d focus=%s", firstPane, mgr.LeafCount(), mgr.FocusedID)
	}
}

func TestDetectDropZone(t *testing.T) {
	cases := []struct {
		px, py float32
		want   DropZone
	}{
		{50, 10, DropZoneTop},
		{50, 90, DropZoneBottom},
		{10, 50, DropZoneLeft},
		{90, 50, DropZoneRight},
		{50, 50, DropZoneCenter},
		{-1, 50, DropZoneNone},
	}
	for _, tc := range cases {
		if got := DetectDropZone(tc.px, tc.py, 100, 100); got != tc.want {
			t.Errorf("DetectDropZone(%v,%v) = %v, want %v", tc.px, tc.py, got, tc.want)
		}
	}
}

func TestParseDiagnosticError(t *testing.T) {
	raw := "stream-json agent '/usr/local/bin/agy' failed to emit init: authentication required"
	info, ok := ParseDiagnosticError(raw)
	if !ok {
		t.Fatal("expected ACP auth stderr to be parsed as diagnostic card")
	}
	if info.Harness != "agy" || !info.NeedsAuth || info.AuthCommand != "agy login" {
		t.Fatalf("unexpected diagnostic info: %+v", info)
	}
	if _, ok := ParseDiagnosticError("Everything compiled cleanly."); ok {
		t.Fatal("normal assistant message must not trigger diagnostic card")
	}
	if _, ok := ParseDiagnosticError("Untuk **ACP Harness** (AGY, Claude, Codex): varian digabung jadi 1 baris bersih."); ok {
		t.Fatal("normal prose mentioning ACP Harness and Claude must not trigger diagnostic card")
	}
}

func TestIsTaskSessionAndTimelineGrouping(t *testing.T) {
	for _, trivial := range []string{"hi", "hi there", "halo", "test halo", "?", "ok", "thanks", "okay, i just asking", "Bot: hi"} {
		if isTaskSession(agent.BotTaskSummary{Title: trivial, Status: "completed"}, nil) {
			t.Errorf("expected trivial chat %q to be filtered out", trivial)
		}
		// Regression: spawned bot tasks with ParentSessionID and NO tool calls must ALSO be rejected.
		child := &agent.AgentSession{ParentSessionID: "home-bot", Title: trivial, Status: "completed"}
		if isTaskSession(agent.BotTaskSummary{Title: trivial, Status: "completed"}, child) {
			t.Errorf("expected trivial child session %q (with ParentSessionID, 0 tools) to be filtered out", trivial)
		}
	}
	if !isTaskSession(agent.BotTaskSummary{Title: "Audit SSH reconnect", Status: "completed"}, nil) {
		t.Fatal("expected real task title to be included")
	}
	withTools := &agent.AgentSession{
		Messages: []*agent.ChatMessage{{Tools: []*agent.ToolExecution{{ToolName: "bash", Status: "completed", DurationMs: 48}}}},
	}
	if !isTaskSession(agent.BotTaskSummary{Title: "hi", Status: "completed"}, withTools) {
		t.Fatal("session with tool executions must always pass isTaskSession filter")
	}
	// Synthesized home-turn task (#turn-ID) with Steps passes even when sess is nil.
	turnTask := agent.BotTaskSummary{
		SessionID: "home-1#turn-4",
		Title:     "hi",
		Status:    "complete",
		Steps:     []agent.BotTaskStep{{ID: "t1", Label: "bash", Status: "completed"}},
	}
	if !isTaskSession(turnTask, nil) {
		t.Fatal("home-turn task with recorded Steps must pass isTaskSession filter")
	}

	// buildTaskInspectStepsForTurn extracts ONLY the targeted turn's prompt + tool steps.
	home := &agent.AgentSession{
		ID:            "home-1",
		WorkspacePath: "/tmp/ws",
		Messages: []*agent.ChatMessage{
			{ID: 1, Role: "user", Text: "first question"},
			{ID: 2, Role: "assistant", Text: "first reply"},
			{ID: 3, Role: "user", Text: "check storage"},
			{ID: 4, Role: "assistant", Text: "storage low", Tools: []*agent.ToolExecution{
				{ID: "tool-1", ToolName: "bash", Command: "df -h", Output: "98% used", Status: "completed", DurationMs: 12},
			}},
		},
	}
	steps := buildTaskInspectStepsForTurn(home, 4)
	if len(steps) != 2 || steps[0].Kind != "prompt" || steps[1].Kind != "tool" {
		t.Fatalf("expected [prompt, tool] for turn 4, got %+v", steps)
	}
	if !strings.Contains(steps[1].Output, "$ df -h") || !strings.Contains(steps[1].Output, "98% used") {
		t.Fatalf("expected command and output in step detail, got %q", steps[1].Output)
	}

	now := time.Now()
	if got := groupBotTimelineEntry("scheduled", now, now); got != "SCHEDULED" {
		t.Fatalf("got %s, want SCHEDULED", got)
	}
	if got := groupBotTimelineEntry("completed", now.Add(-2*time.Hour), now); got != "TODAY" {
		t.Fatalf("got %s, want TODAY", got)
	}
	if got := groupBotTimelineEntry("completed", now.Add(-30*time.Hour), now); got != "YESTERDAY" {
		t.Fatalf("got %s, want YESTERDAY", got)
	}
	if got := groupBotTimelineEntry("completed", now.Add(-96*time.Hour), now); got != "OLDER" {
		t.Fatalf("got %s, want OLDER", got)
	}
}

func TestLiveQuotaResetText(t *testing.T) {
	now := time.Unix(1700000000, 0)

	disp, elapsed := liveQuotaResetText("Refreshes in 2h 3m", now.Add(-3*time.Hour).Unix(), now)
	if !elapsed || !strings.Contains(disp, "Ready") {
		t.Fatalf("expected elapsed Ready state, got %q elapsed=%v", disp, elapsed)
	}

	disp, elapsed = liveQuotaResetText("Refreshes in 5d 4h", now.Add(-3*time.Hour).Unix(), now)
	if elapsed || disp != "Refreshes in 5d 1h" {
		t.Fatalf("got %q elapsed=%v, want %q", disp, elapsed, "Refreshes in 5d 1h")
	}

	disp, elapsed = liveQuotaResetText("Refreshes in 5d 11h", now.Add(-23*time.Hour).Unix(), now)
	if elapsed || disp != "Refreshes in 4d 12h" {
		t.Fatalf("got %q elapsed=%v, want %q", disp, elapsed, "Refreshes in 4d 12h")
	}

	disp, elapsed = liveQuotaResetText("Quota available", now.Add(-5*time.Hour).Unix(), now)
	if elapsed || disp != "Quota available" {
		t.Fatalf("got %q elapsed=%v, want Quota available", disp, elapsed)
	}
}

func TestAgentModeRestoresGitWorkspaceFromEditor(t *testing.T) {
	dirAgent := t.TempDir()
	dirEditor := t.TempDir()
	eng := engine.NewEngine(dirAgent)
	app := NewAppUI(eng, dirAgent)
	defer app.Close()

	app.setMode(ModeAgent)
	app.AgentWorkspacePath = dirAgent
	app.setMode(ModeEditor)
	app.switchEditorWorkspace(dirEditor)

	if app.Git == nil || normalizeWorkspaceKey(app.Git.Snapshot().RootDir) != normalizeWorkspaceKey(dirEditor) {
		t.Fatalf("expected Editor git root %q, got %q", dirEditor, app.Git.Snapshot().RootDir)
	}

	// Simulate stale mismatched snapshot on Agent workspace: gitDirtySummary must return 0.
	app.Workspace.RootDir = dirAgent
	if files, _, _ := app.gitDirtySummary(); files != 0 {
		t.Fatalf("expected 0 dirty files when git snapshot root mismatches Agent workspace, got %d", files)
	}

	// Switching back to Agent Mode must restore a.Git back to dirAgent.
	app.setMode(ModeAgent)
	if normalizeWorkspaceKey(app.Git.Snapshot().RootDir) != normalizeWorkspaceKey(dirAgent) {
		t.Fatalf("expected Agent mode to restore git root %q, got %q", dirAgent, app.Git.Snapshot().RootDir)
	}
}

func TestSessionMonogramAndFuzzyFilter(t *testing.T) {
	if got := sessionMonogram("Race Condition Fix"); got != "RC" {
		t.Fatalf("got %q, want RC", got)
	}
	if got := sessionMonogram("bot-manager"); got != "BM" {
		t.Fatalf("got %q, want BM", got)
	}
	if got := sessionMonogram(""); got != "AG" {
		t.Fatalf("got %q, want AG", got)
	}

	sessions := []*agent.AgentSession{
		{ID: "1", Title: "Fix race condition", WorktreeBranch: "feat/race"},
		{ID: "2", Title: "Archived task", Archived: true},
		{ID: "3", Title: "Bot home", BotID: "bot-1"},
		{ID: "4", Title: "Subagent", ParentSessionID: "1"},
	}
	got := filterSessionsFuzzy(sessions, "race")
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("expected only session 1, got %+v", got)
	}
}

func TestSliceProposedFixFilesAndTaskInspectSteps(t *testing.T) {
	files := []string{"a.go", "b.go", "c.go", "d.go", "e.go", "f.go", "g.go"}
	vis, hidden := sliceProposedFixFiles(files, false)
	if len(vis) != 5 || hidden != 2 {
		t.Fatalf("expected 5 visible + 2 hidden, got %d + %d", len(vis), hidden)
	}
	visAll, hiddenAll := sliceProposedFixFiles(files, true)
	if len(visAll) != 7 || hiddenAll != 0 {
		t.Fatalf("expected all 7 visible, got %d + %d", len(visAll), hiddenAll)
	}

	sess := &agent.AgentSession{
		WorkspacePath: "/tmp/repo",
		Messages: []*agent.ChatMessage{
			{
				Role: "assistant",
				Tools: []*agent.ToolExecution{
					{ToolName: "run_tests", Status: "completed", DurationMs: 48, Output: "PASS"},
					{ToolName: "build", Status: "failed", Output: "exit 1"},
				},
			},
		},
	}
	steps := buildTaskInspectSteps(sess)
	if len(steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(steps))
	}
	if steps[0].ExitCode != "Exit code 0 in 48 ms" {
		t.Fatalf("unexpected step 0 exit label: %q", steps[0].ExitCode)
	}
	if steps[1].Status != "failed" || steps[1].ExitCode != "Exit code 1" {
		t.Fatalf("unexpected step 1: %+v", steps[1])
	}
}

func TestCR11NegativeUIAssertions(t *testing.T) {
	// 1. Model echo detector
	if !isSystemModelEcho("gemini-4-hydrogen-low glm-5.3-flash") {
		t.Fatal("expected bare model ID echo to be detected")
	}
	if isSystemModelEcho("Refactored gemini adapter to fix race condition.") {
		t.Fatal("normal prose mentioning a model must not be flagged as model echo")
	}

	// 2. Single left rail & zero session monograms outside ModeAgent chat
	dir := t.TempDir()
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()
	app.ShowLeftSidebar = false
	sess := app.Agent.NewSession("Race Condition")

	app.Mode = ModeAgent
	app.AgentViewMode = AgentViewBoard
	twBoard := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	if _, ok := twBoard.Find(sessionMonogram(sess.Title)); ok {
		t.Fatalf("session monogram %q must not appear in ModeBoard", sessionMonogram(sess.Title))
	}
	// All 4 canonical Kanban columns must be rendered full-width even when empty.
	for _, colLabel := range []string{"TO DO", "IN PROGRESS", "IN REVIEW", "DONE"} {
		r, ok := twBoard.Find(colLabel)
		if !ok {
			t.Fatalf("expected Kanban column %q to render full-width even when empty", colLabel)
		}
		if r.X < 56 {
			t.Fatalf("Kanban column %q overlaps left rail (x=%.1f)", colLabel, r.X)
		}
	}

	// 3. ModeBots hides session monograms too and uses monochrome directory.
	app.Mode = ModeBots
	twBots := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	if _, ok := twBots.Find(sessionMonogram(sess.Title)); ok {
		t.Fatalf("session monogram %q must not appear in ModeBots", sessionMonogram(sess.Title))
	}
}

func TestMultiSplitGridAndDragDrop(t *testing.T) {
	dir := t.TempDir()
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()

	s1 := app.Agent.NewSession("Primary")
	s2 := app.Agent.NewSession("Second")
	s3 := app.Agent.NewSession("Third")
	s4 := app.Agent.NewSession("Fourth")
	app.Agent.SelectSession(s1.ID)

	// Side-by-side (2 panes)
	app.addSessionToSplit(s2.ID, "side")
	if len(app.normalizedSplitSessions()) != 1 || app.SplitLayout != "side" || app.AgentSplitSessionID != s2.ID {
		t.Fatalf("expected 1 split side-by-side (%s), got ids=%v layout=%s", s2.ID, app.SplitSessionIDs, app.SplitLayout)
	}

	// Vertical drop adds 3rd pane -> "three"
	app.applyPaneDrop(paneSessionDrag{SessionID: s3.ID, SourcePane: "rail"}, s2.ID, false, DropZoneBottom)
	if len(app.normalizedSplitSessions()) != 2 || app.SplitLayout != "three" {
		t.Fatalf("expected 3-pane layout, got ids=%v layout=%s", app.SplitSessionIDs, app.SplitLayout)
	}

	// Another vertical drop adds 4th pane -> "grid" (2x2)
	app.applyPaneDrop(paneSessionDrag{SessionID: s4.ID, SourcePane: "rail"}, s3.ID, false, DropZoneRight)
	if len(app.normalizedSplitSessions()) != 3 || app.SplitLayout != "grid" {
		t.Fatalf("expected 2x2 grid (3 extra panes), got ids=%v layout=%s", app.SplitSessionIDs, app.SplitLayout)
	}

	// Center drop swaps s2 with primary s1
	app.applyPaneDrop(paneSessionDrag{SessionID: s2.ID, SourcePane: "split:" + s2.ID}, s1.ID, true, DropZoneCenter)
	if app.Agent.ActiveSessionID != s2.ID {
		t.Fatalf("expected primary swapped to %s, got %s", s2.ID, app.Agent.ActiveSessionID)
	}

	// Closing one pane shrinks 4 -> 3 ("three")
	app.removeSessionFromSplit(s4.ID)
	if len(app.normalizedSplitSessions()) != 2 || app.SplitLayout != "three" {
		t.Fatalf("expected shrink to 3-pane, got ids=%v layout=%s", app.SplitSessionIDs, app.SplitLayout)
	}

	// Presets cleanly switch to single pane
	app.applySplitPreset("")
	if len(app.normalizedSplitSessions()) != 0 || app.AgentSplitSessionID != "" {
		t.Fatalf("expected all splits closed, got ids=%v legacy=%q", app.SplitSessionIDs, app.AgentSplitSessionID)
	}
}

func TestRailProjectShortcutsAddRemoveUnlimited(t *testing.T) {
	dir := t.TempDir()
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()

	// Create 8 distinct projects (proves there is no max cap).
	for i := 1; i <= 8; i++ {
		ws := t.TempDir()
		s := app.Agent.NewSession("Task")
		s.WorkspacePath = ws
	}
	shortcuts := app.collectRailProjectShortcuts()
	if len(shortcuts) < 8 {
		t.Fatalf("expected all 8 projects in rail shortcuts (no cap), got %d", len(shortcuts))
	}

	first := shortcuts[0].ProjectName
	if !app.isProjectInRailShortcuts(first) {
		t.Fatalf("expected %q to be in rail shortcuts", first)
	}

	// Remove from rail shortcuts via right-click action
	app.removeProjectFromRailShortcut(first)
	if app.isProjectInRailShortcuts(first) {
		t.Fatalf("expected %q to be removed from rail shortcuts", first)
	}
	for _, g := range app.collectRailProjectShortcuts() {
		if g.ProjectName == first {
			t.Fatalf("removed project %q must not appear in collectRailProjectShortcuts", first)
		}
	}

	// Re-add from sidebar right-click action (pinned to front)
	app.addProjectToRailShortcut(first)
	if !app.isProjectInRailShortcuts(first) {
		t.Fatalf("expected %q to be re-added to rail shortcuts", first)
	}
	rebuilt := app.collectRailProjectShortcuts()
	if len(rebuilt) == 0 || rebuilt[0].ProjectName != first {
		t.Fatalf("expected pinned project %q first, got %+v", first, rebuilt)
	}
}

func TestBotAndAgentModelIndependenceAndModelChangeRecord(t *testing.T) {
	dir := t.TempDir()
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()
	t.Cleanup(app.Agent.WaitForSaves)

	// Configure Agent Mode session on ACP Gemini.
	agentSess := app.Agent.NewSession("Agent Work")
	app.Agent.Lock()
	agentSess.AgentID = "agent-agy"
	agentSess.AgentType = "acp"
	agentSess.Model = "gemini-4-hydrogen-high"
	agentSess.Provider = ""
	app.Agent.ActiveAgentID = "agent-agy"
	app.Agent.ActiveAgentType = "acp"
	app.Agent.ActiveModel = "gemini-4-hydrogen-high"
	app.Agent.ActiveProvider = ""
	app.Agent.ReasoningEffort = agent.EffortHigh
	app.Agent.Unlock()
	app.Agent.SelectSession(agentSess.ID)
	app.AgentActiveSessionID = agentSess.ID
	if app.Settings != nil {
		app.Settings.Model = "gemini-4-hydrogen-high"
		app.Settings.SelectedProviderID = ""
	}

	// Switch to Bot Mode and select an independent internal model on the bot.
	app.setMode(ModeBots)
	bot := app.Bots.Create(agent.BotProfile{
		Name:          "Bewustein",
		Role:          "Assistant",
		WorkspacePath: dir,
		AgentID:       "agent-agy",
		AgentType:     "acp",
		Model:         "gemini-4-hydrogen-medium",
	})
	app.ActiveStandaloneBotID = bot.ID
	app.BotsNavSection = "bot"
	app.ModelPaletteTargetBotID = bot.ID

	home := app.Agent.EnsureBotHomeSession(app.Bots, bot)
	if home == nil {
		t.Fatal("expected bot home session")
	}

	app.applyModelSelection("agent-internal", "prov-ina", "INA", "inadigital-flash")

	// Bot home session & profile must reflect the new internal model and record a model-change entry.
	if home.AgentID != "agent-internal" || home.AgentType != "internal" || home.Model != "inadigital-flash" || home.Provider != "prov-ina" {
		t.Fatalf("expected bot home updated to internal model, got agent=%q type=%q model=%q prov=%q",
			home.AgentID, home.AgentType, home.Model, home.Provider)
	}
	foundModelChange := false
	for _, m := range home.Messages {
		if m != nil && m.Role == "model-change" && m.Text == "gemini-4-hydrogen-medium\ninadigital-flash" {
			foundModelChange = true
			break
		}
	}
	if !foundModelChange {
		t.Fatalf("expected model-change divider recorded in bot home messages, got %+v", home.Messages)
	}

	// Agent Mode session, global Active* fields, and Settings must remain untouched!
	if agentSess.AgentID != "agent-agy" || agentSess.Model != "gemini-4-hydrogen-high" {
		t.Fatalf("bot model change mutated Agent session: agent=%q model=%q", agentSess.AgentID, agentSess.Model)
	}
	if app.Agent.ActiveAgentID != "agent-agy" || app.Agent.ActiveModel != "gemini-4-hydrogen-high" || app.Agent.ActiveProvider != "" {
		t.Fatalf("bot model change leaked into Agent Active* fields: agent=%q model=%q prov=%q",
			app.Agent.ActiveAgentID, app.Agent.ActiveModel, app.Agent.ActiveProvider)
	}
	if app.Settings != nil && (app.Settings.Model != "gemini-4-hydrogen-high" || app.Settings.SelectedProviderID != "") {
		t.Fatalf("bot model change leaked into Settings: model=%q prov=%q", app.Settings.Model, app.Settings.SelectedProviderID)
	}

	// Returning to Agent Mode preserves Agent's ACP model.
	app.setMode(ModeAgent)
	if app.Agent.ActiveAgentID != "agent-agy" || app.Agent.ActiveModel != "gemini-4-hydrogen-high" {
		t.Fatalf("returning to Agent Mode lost model: agent=%q model=%q", app.Agent.ActiveAgentID, app.Agent.ActiveModel)
	}
	if app.ModelPaletteTargetBotID != "" {
		t.Fatalf("expected ModelPaletteTargetBotID cleared on mode switch, got %q", app.ModelPaletteTargetBotID)
	}
}

func TestShouldAutoScrollBotFollowsStreamingReply(t *testing.T) {
	app := &AppUI{}
	ss := &ui.ScrollState{}
	key := "dm:bot-1"

	// First view scrolls to bottom.
	if !app.shouldAutoScrollBot(key, ss, 2) {
		t.Fatal("expected initial view to scroll to end")
	}

	// Simulate user sending prompt "A" (user + empty assistant placeholder).
	app.requestBotScrollToEnd(key)
	ss.MaxY = 400
	ss.Y = 400
	if !app.shouldAutoScrollBot(key, ss, 3) {
		t.Fatal("expected prompt send to scroll to end")
	}

	// Streaming reply grows the SAME assistant message (msgCount stays 3!).
	// Because user stayed at the end, scroll must continue following.
	if !app.shouldAutoScrollBot(key, ss, 3) {
		t.Fatal("expected streaming reply with unchanged msgCount to keep following bottom")
	}

	// User manually scrolls up to read earlier messages -> stop auto-scrolling.
	ss.MaxY = 900
	ss.Y = 600
	if app.shouldAutoScrollBot(key, ss, 3) {
		t.Fatal("expected auto-scroll to stop when user scrolled up")
	}

	// User scrolls back near bottom -> resume following streaming reply.
	ss.Y = 890
	if !app.shouldAutoScrollBot(key, ss, 3) {
		t.Fatal("expected auto-scroll to resume near bottom")
	}

	// Sending a new prompt while scrolled up forces follow back on.
	ss.Y = 200
	app.requestBotScrollToEnd(key)
	if !app.shouldAutoScrollBot(key, ss, 4) {
		t.Fatal("expected new prompt send to force scroll to end")
	}
}
