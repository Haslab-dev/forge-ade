package agent

import (
	"testing"

	"github.com/Haslab-dev/RakitKode/events"
)

func TestRouteBotMessageSmartRouter(t *testing.T) {
	personal := &BotProfile{Name: "Bewustein", Role: "Personal Bot"}
	orch := &BotProfile{Name: "Orchestrator", IsOrchestrator: true}

	directCases := []string{
		"hi",
		"halo",
		"halo ges",
		"waduh",
		"ok",
		"thanks",
		"how are you?",
		"what i ask before?",
		"tadi saya tanya apa?",
		"siapa kamu?",
		"jelaskan apa itu goroutine secara singkat",
	}
	for _, msg := range directCases {
		d := RouteBotMessage(personal, msg)
		if d.Mode != BotRouteDirect {
			t.Errorf("RouteBotMessage(%q) = %s (%s), want direct", msg, d.Mode, d.Reason)
		}
	}

	subagentCases := []string{
		"tolong cek storage saya",
		"hapus runtime simulator lama",
		"run go test ./app/native/...",
		"refactor auth handler in auth.go",
		"check https://github.com/hasdev/forge-ade",
		"kerjakan di background analisis performa app",
		"spawn subagent untuk audit kode",
	}
	for _, msg := range subagentCases {
		d := RouteBotMessage(personal, msg)
		if d.Mode != BotRouteSubagent {
			t.Errorf("RouteBotMessage(%q) = %s (%s), want subagent", msg, d.Mode, d.Reason)
		}
		if d.TaskTitle == "" {
			t.Errorf("expected TaskTitle for subagent route %q", msg)
		}
	}

	orchGoal := "please plan and coordinate all modules for the next mobile release milestone"
	if d := RouteBotMessage(orch, orchGoal); d.Mode != BotRouteSubagent {
		t.Fatalf("expected orchestrator multi-step goal to route to subagent, got %s (%s)", d.Mode, d.Reason)
	}
}

func TestBotConfigPersistenceResetAndEchoLoopGuard(t *testing.T) {
	dir := t.TempDir()
	store := NewBotStore(dir)
	bot := store.Create(BotProfile{Name: "Muse", Role: "Assistant"})

	updated := store.UpdateConfig(
		bot.ID, "Muse", "Assistant", "Helpful bot", "Stay concise",
		dir, "agent-internal", "internal", "zai", "glm-5.3-flash", "high",
	)
	if updated == nil {
		t.Fatal("UpdateConfig returned nil")
	}

	reloaded := NewBotStore(dir)
	got := reloaded.Get(bot.ID)
	if got == nil || got.AgentID != "agent-internal" || got.Provider != "zai" || got.Model != "glm-5.3-flash" || got.ReasoningEffort != "high" {
		t.Fatalf("unexpected reloaded bot config: %+v", got)
	}

	var emittedFromNative bool
	as := &AgentState{
		workspacePath: dir,
		OnRemoteEvent: func(_ events.EventType, data map[string]any) {
			if v, ok := data["fromNativeUI"].(bool); ok && v {
				emittedFromNative = true
			}
		},
	}
	t.Cleanup(as.WaitForSaves)

	home := as.OpenBotHomeSession(reloaded, got)
	if home.Provider != "zai" || home.Model != "glm-5.3-flash" || home.ReasoningEffort != EffortHigh {
		t.Fatalf("expected home session to inherit bot config, got prov=%q model=%q eff=%q",
			home.Provider, home.Model, home.ReasoningEffort)
	}

	// Smart routing: casual DM stays in home session with 0 child subagents.
	if _, err := as.SendBotMessage(reloaded, got, "halo ges"); err != nil {
		t.Fatalf("SendBotMessage direct failed: %v", err)
	}
	// Smart routing: heavy action spawns 1 subagent with clean ack card.
	if _, err := as.SendBotMessage(reloaded, got, "tolong cek storage saya"); err != nil {
		t.Fatalf("SendBotMessage subagent failed: %v", err)
	}
	childCount := 0
	for _, s := range as.Sessions {
		if s != nil && s.ParentSessionID == home.ID {
			childCount++
		}
	}
	if childCount != 1 {
		t.Fatalf("expected exactly 1 subagent spawned (only for action message), got %d", childCount)
	}

	// Echo loop regression: HandleTurnDone on already-idle finalized session must NOT append phantom empty messages.
	home.Status = "idle"
	home.Messages = []*ChatMessage{{ID: 1, Role: "assistant", Text: "hi", Done: true}}
	beforeLen := len(home.Messages)
	as.HandleTurnDone(home.ID, TurnEndInfo{Status: "completed"})
	if len(home.Messages) != beforeLen {
		t.Fatalf("HandleTurnDone created phantom message on idle session: got %d, want %d", len(home.Messages), beforeLen)
	}

	// Verify emitRemoteEvent stamps fromNativeUI=true so ACPManager skips echoed events.
	as.emitRemoteEvent(events.AgentMessageDelta, map[string]any{"sessionId": home.ID, "delta": "hi"})
	if !emittedFromNative {
		t.Fatal("expected emitRemoteEvent to stamp fromNativeUI=true")
	}

	// ResetBotSession creates fresh clean home session preserving config and archiving old home.
	fresh := as.ResetBotSession(reloaded, got)
	if fresh == nil || fresh.ID == home.ID || len(fresh.Messages) != 0 {
		t.Fatalf("expected fresh empty home session, got %+v", fresh)
	}
	if !home.Archived {
		t.Fatal("expected previous home session to be archived after reset")
	}
	if fresh.Provider != "zai" || fresh.Model != "glm-5.3-flash" || fresh.ReasoningEffort != EffortHigh {
		t.Fatalf("expected reset session to preserve bot config, got prov=%q model=%q eff=%q",
			fresh.Provider, fresh.Model, fresh.ReasoningEffort)
	}
}

func TestConvertDiskMessagesDeduplicatesEchoLoopCards(t *testing.T) {
	raw := []diskMessageRaw{
		{Role: "user", Text: "fix bug"},
		{Role: "agent", Text: "Working summary", ToolExecutions: []ToolExecution{{ID: "t1", ToolName: "read_file"}}},
		{Role: "agent", Text: "", ToolExecutions: []ToolExecution{{ID: "t1", ToolName: "read_file"}}},
		{Role: "agent", Text: "Working summary", ToolExecutions: []ToolExecution{{ID: "t1", ToolName: "read_file"}, {ID: "t2", ToolName: "edit_file"}}},
		{Role: "agent", Text: "", ToolExecutions: []ToolExecution{{ID: "t1", ToolName: "read_file"}, {ID: "t2", ToolName: "edit_file"}}},
		{Role: "user", Text: "next turn"},
		{Role: "agent", Text: "Working summary", ToolExecutions: []ToolExecution{{ID: "t3", ToolName: "bash"}}},
	}
	msgs, _ := convertDiskMessages(raw)
	if len(msgs) != 4 {
		t.Fatalf("expected 4 deduplicated messages across 2 turns, got %d", len(msgs))
	}
	if len(msgs[1].Tools) != 2 {
		t.Fatalf("expected duplicate merge to retain richer 2-tool list, got %d", len(msgs[1].Tools))
	}
}

func TestCollapseRepeatedEchoText(t *testing.T) {
	// Inline repeat (like Bewustein greeting loop)
	unit := "Halo! Ada yang bisa saya bantu?"
	got := collapseRepeatedEchoText(unit + unit + unit + "Pertanyaan Anda sebelumnya:")
	want := unit + "Pertanyaan Anda sebelumnya:"
	if got != want {
		t.Fatalf("inline collapse mismatch:\n got: %q\nwant: %q", got, want)
	}

	// Line-separated repeat (like msg-43 8MB echo loop)
	para := "Sudah menemukan akar masalahnya: echo-loop lama menulis kartu duplikat."
	gotLine := collapseRepeatedEchoText(para + "\n" + para + "\n" + para + "\n" + para)
	if gotLine != para {
		t.Fatalf("line collapse mismatch:\n got: %q\nwant: %q", gotLine, para)
	}
}
