package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestChildAgentsDrawerShowsACPSubagentsAndHybridWorkers(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "child-agents-*")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	eng := engine.NewEngine(tempDir)
	app := NewAppUI(eng, tempDir)
	defer app.Close()
	app.Bots = agent.NewBotStore(tempDir)

	now := time.Now()
	parent := &agent.AgentSession{
		ID:            "sess-acp-parent",
		Title:         "Research Automations",
		Status:        "running",
		AgentID:       "agent-agy",
		AgentType:     "acp",
		WorkspacePath: tempDir,
		Tasks:         agent.NewTaskManager(),
		CreatedAt:     now,
		UpdatedAt:     now,
		Messages: []*agent.ChatMessage{
			{
				ID:        1,
				Role:      "assistant",
				Timestamp: now,
				Tools: []*agent.ToolExecution{
					{
						ID:       "sub-1",
						ToolName: "Subagent",
						Command:  `{"Role":"Core Automations Researcher","Prompt":"Inspect core/automations/"}`,
						Output:   "Found Manager and StartScheduler in core/automations/automations.go",
						Status:   "completed",
					},
				},
			},
		},
	}
	worker := &agent.AgentSession{
		ID:              "sess-worker-1",
		ParentSessionID: parent.ID,
		WorkerName:      "ui-auditor",
		Title:           "ui-auditor",
		Status:          "running",
		AgentID:         "agent-agy",
		AgentType:       "acp",
		WorkspacePath:   tempDir,
		Tasks:           agent.NewTaskManager(),
		CreatedAt:       now,
		UpdatedAt:       now,
		Messages: []*agent.ChatMessage{
			{ID: 1, Role: "user", Text: "Audit UI automations", Timestamp: now},
		},
	}

	app.Agent.Lock()
	app.Agent.Sessions = []*agent.AgentSession{worker, parent}
	app.Agent.ActiveSessionID = parent.ID
	app.Agent.Unlock()

	app.ShowLeftSidebar = false
	app.ShowRightDrawer = true
	app.RightDrawerTab = RightTabSubagent

	tw := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})

	subs := app.snapshotSubagents(parent.ID)
	if len(subs) != 2 {
		t.Fatalf("expected 2 subagents (1 hybrid worker + 1 ACP subagent), got %d", len(subs))
	}
	if _, ok := tw.Find("Delegated"); !ok {
		t.Fatalf("expected Delegated drawer header")
	}
	// Active and Ended sections both appear in the Delegated drawer directory.
	if _, ok := tw.Find("Active"); !ok {
		t.Fatalf("expected Active group in Delegated directory")
	}
	if _, ok := tw.Find("Ended"); !ok {
		t.Fatalf("expected Ended group in Delegated directory")
	}
	if _, ok := tw.Find("ui-auditor"); !ok {
		t.Fatalf("expected running ui-auditor in Delegated directory")
	}
	// Clicking a completed subagent from chat sets SelectedSubagentID and still opens its detail view.
	app.SelectedSubagentID = "sub-1"
	twDetail := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	if _, ok := twDetail.Find("Core Automations Researcher"); !ok {
		t.Fatalf("expected completed subagent detail view when selected from chat")
	}
	if _, ok := twDetail.Find("All agents"); !ok {
		t.Fatalf("expected All agents back button in subagent detail view")
	}
}

func TestChildAgentsDrawerLoadsAgySwarmTranscript(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "swarm-transcript-*")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	prevOverride := agyTranscriptRootOverride
	agyTranscriptRootOverride = tempDir
	defer func() { agyTranscriptRootOverride = prevOverride }()

	convID := "conv-swarm-123"
	logDir := filepath.Join(tempDir, convID, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	jsonl := "{\"step_index\":0,\"source\":\"MODEL\",\"type\":\"PLANNER_RESPONSE\",\"created_at\":\"2026-11-29T01:39:23Z\",\"thinking\":\"Checking core/automations\",\"content\":\"@coordinator [done] Automation research complete.\"}\n"
	if err := os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(jsonl), 0o644); err != nil {
		t.Fatal(err)
	}

	eng := engine.NewEngine(tempDir)
	app := NewAppUI(eng, tempDir)
	defer app.Close()
	app.Bots = agent.NewBotStore(tempDir)

	now := time.Now()
	parent := &agent.AgentSession{
		ID:            "sess-swarm-parent",
		Title:         "/swarm research",
		Status:        "completed",
		AgentID:       "agent-agy",
		AgentType:     "acp",
		WorkspacePath: tempDir,
		Tasks:         agent.NewTaskManager(),
		CreatedAt:     now,
		UpdatedAt:     now,
		Messages: []*agent.ChatMessage{
			{
				ID:        1,
				Role:      "assistant",
				Timestamp: now,
				Tools: []*agent.ToolExecution{
					{
						ID:       "sw-1",
						ToolName: "swarm",
						Output:   `{"status":"added","name":"automations","model_display_name":"Gemini 4 Hydrogen (Medium)","conversation_id":"conv-swarm-123"}`,
						Status:   "completed",
					},
				},
			},
		},
	}

	app.Agent.Lock()
	app.Agent.Sessions = []*agent.AgentSession{parent}
	app.Agent.ActiveSessionID = parent.ID
	app.Agent.Unlock()

	subs := app.snapshotSubagents(parent.ID)
	if len(subs) != 1 || subs[0].name != "automations" {
		t.Fatalf("expected 1 swarm worker named automations, got %+v", subs)
	}
	if len(subs[0].messages) != 1 || subs[0].messages[0].thinking != "Checking core/automations" {
		t.Fatalf("expected loaded transcript thinking & content, got %+v", subs[0].messages)
	}
}

func TestIsQuotaExceededMessage(t *testing.T) {
	// Normal prose mentioning "0 error" and "Antigravity Quota" must NOT trigger the banner.
	normal := &agent.ChatMessage{
		Role: "assistant",
		Text: "go build lulus bersih (0 error). Antigravity Quota masih tersedia.",
		Done: true,
	}
	if isQuotaExceededMessage(normal) {
		t.Fatalf("expected normal prose not to trigger quota exceeded banner")
	}

	// Genuine API 429 / quota error must trigger the banner.
	realErr := &agent.ChatMessage{
		Role: "assistant",
		Text: "⚠️ Error: HTTP 429 RESOURCE_EXHAUSTED: You have exhausted your capacity / quota exceeded.",
		Done: true,
	}
	if !isQuotaExceededMessage(realErr) {
		t.Fatalf("expected genuine 429 quota error to trigger banner")
	}
}
