package acp

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Haslab-dev/RakitKode/events"
)

func TestRPCSerialization(t *testing.T) {
	req := RPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  MethodInitialize,
		Params:  json.RawMessage(`{"protocolVersion":2}`),
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var parsed RPCRequest
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if parsed.Method != MethodInitialize {
		t.Errorf("expected method %s, got %s", MethodInitialize, parsed.Method)
	}
}

func TestManagerSessionLifecycle(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	// List sessions initially empty
	sessions := mgr.ListSessions()
	if len(sessions) != 0 {
		t.Errorf("expected 0 sessions, got %d", len(sessions))
	}

	// Verify lookups fail for unknown session
	err := mgr.Prompt("non-existent", "hello")
	if err == nil {
		t.Error("expected error for non-existent session prompt")
	}

	err = mgr.Cancel("non-existent")
	if err == nil {
		t.Error("expected error for non-existent session cancel")
	}
}

func TestManagerPermissionHandling(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "test-session"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:             sessionID,
		AgentID:        "agy",
		PermissionMode: "supervised",
		Status:         "running",
	}
	mgr.mu.Unlock()

	// Handle a simulated incoming request permission
	reqID := "req-123"

	// Manually invoke handleRequest with a dummy channel
	decisionCh := make(chan string, 1)
	mgr.mu.Lock()
	mgr.pendingDecisions[reqID] = decisionCh
	mgr.sessions[sessionID].Status = "waiting_permission"
	mgr.sessions[sessionID].PendingPerms = append(mgr.sessions[sessionID].PendingPerms, &PendingPerm{
		RequestID: reqID,
		Title:     "Execute bash command",
		Tool:      "run_command",
	})
	mgr.mu.Unlock()

	// Verify session is waiting permission
	s := mgr.sessions[sessionID]
	if s.Status != "waiting_permission" {
		t.Errorf("expected status waiting_permission, got %s", s.Status)
	}
	if len(s.PendingPerms) != 1 {
		t.Fatalf("expected 1 pending perm, got %d", len(s.PendingPerms))
	}

	// Respond with permission allow
	err := mgr.RespondPermission(sessionID, reqID, true)
	if err != nil {
		t.Fatalf("unexpected error responding permission: %v", err)
	}

	select {
	case decision := <-decisionCh:
		if decision != "allow" {
			t.Errorf("expected decision allow, got %s", decision)
		}
	case <-time.After(1 * time.Second):
		t.Error("timeout waiting for permission decision")
	}

	if s.Status != "running" {
		t.Errorf("expected status running after resolving perms, got %s", s.Status)
	}
	if len(s.PendingPerms) != 0 {
		t.Errorf("expected 0 pending perms remaining, got %d", len(s.PendingPerms))
	}
}

func TestNotificationRouting(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "notif-session"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:      sessionID,
		AgentID: "agy",
		Status:  "running",
	}
	mgr.mu.Unlock()

	var receivedDelta string
	bus.Subscribe("agent:message_delta", func(e events.Event) {
		if d, ok := e.Data["delta"].(string); ok {
			receivedDelta = d
		}
	})

	updateParams, _ := json.Marshal(SessionUpdateParams{
		SessionID:  sessionID,
		UpdateType: "content",
		Content:    "Hello ACP stream!",
	})

	mgr.handleNotification(sessionID, MethodSessionUpdate, updateParams)

	// Allow event propagation
	time.Sleep(50 * time.Millisecond)

	if receivedDelta != "Hello ACP stream!" {
		t.Errorf("expected 'Hello ACP stream!', got '%s'", receivedDelta)
	}
}

func TestCommandCodeAgentConfig(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "cmdcode-session"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:             sessionID,
		AgentID:        "agent-commandcode",
		Protocol:       "acp",
		PermissionMode: "supervised",
		Status:         "running",
	}
	mgr.mu.Unlock()

	// Verify update notifications route properly
	var receivedDelta string
	bus.Subscribe("agent:message_delta", func(e events.Event) {
		if d, ok := e.Data["delta"].(string); ok {
			receivedDelta = d
		}
	})

	updateParams, _ := json.Marshal(map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "agent_message_delta",
			"delta": map[string]interface{}{
				"content": "Command Code response via ACP",
			},
		},
	})

	mgr.handleNotification(sessionID, MethodSessionUpdate, updateParams)
	time.Sleep(50 * time.Millisecond)

	if receivedDelta != "Command Code response via ACP" {
		t.Errorf("expected 'Command Code response via ACP', got '%s'", receivedDelta)
	}

	// Verify resolveExecutablePath handles empty string
	if _, err := resolveExecutablePath(""); err == nil {
		t.Error("expected error for empty command name")
	}
}

func TestAvailableCommandsUpdate(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "cmdcode-commands-session"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:             sessionID,
		AgentID:        "agent-commandcode",
		Protocol:       "acp",
		PermissionMode: "supervised",
		Status:         "running",
	}
	mgr.mu.Unlock()

	var receivedCmds []AvailableCommand
	bus.Subscribe("agent:available_commands", func(e events.Event) {
		if raw, ok := e.Data["commands"].([]AvailableCommand); ok {
			receivedCmds = raw
		}
	})

	updateParams, _ := json.Marshal(map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "available_commands_update",
			"availableCommands": []map[string]interface{}{
				{
					"name":        "usage",
					"description": "Show token usage and context breakdown",
					"input": map[string]interface{}{
						"hint": "",
					},
				},
				{
					"name":        "compact",
					"description": "Compact conversation history",
				},
			},
		},
	})

	mgr.handleNotification(sessionID, MethodSessionUpdate, updateParams)
	time.Sleep(50 * time.Millisecond)

	if len(receivedCmds) != 2 {
		t.Fatalf("expected 2 received commands, got %d", len(receivedCmds))
	}
	if receivedCmds[0].Name != "usage" {
		t.Errorf("expected command name 'usage', got '%s'", receivedCmds[0].Name)
	}

	stored := mgr.GetAvailableCommands(sessionID)
	if len(stored) != 2 || stored[0].Name != "usage" {
		t.Errorf("expected stored commands to contain 'usage', got %+v", stored)
	}
}

func TestSessionResumeOpts(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	// Verify that if a session with SessionID is already running, StartSession reuses it
	existingID := "existing-acp-session"
	mgr.mu.Lock()
	mgr.sessions[existingID] = &Session{
		ID:       existingID,
		AgentID:  "agent-opencode",
		Protocol: "acp",
		Status:   "idle",
	}
	mgr.clients[existingID] = &Client{}
	mgr.mu.Unlock()

	opts := SessionOpts{
		SessionID:       existingID,
		ResumeSessionID: "remote-123",
		AgentID:         "agent-opencode",
		Command:         "opencode",
	}
	reused, err := mgr.StartSession(opts)
	if err != nil {
		t.Fatalf("expected StartSession to reuse running session, got err: %v", err)
	}
	if reused.ID != existingID {
		t.Errorf("expected reused session ID %s, got %s", existingID, reused.ID)
	}

	// Verify Prompt checks closed status
	closedID := "closed-session"
	mgr.mu.Lock()
	mgr.sessions[closedID] = &Session{
		ID:     closedID,
		Status: "closed",
	}
	mgr.mu.Unlock()

	err = mgr.Prompt(closedID, "hello")
	if err == nil || !strings.Contains(err.Error(), "session not found") {
		t.Errorf("expected 'session not found' error for closed session, got %v", err)
	}

	// Test RestartSession on unknown session
	_, err = mgr.RestartSession("non-existent-session")
	if err == nil || !strings.Contains(err.Error(), "session not found") {
		t.Errorf("expected 'session not found' error for non-existent session, got %v", err)
	}

	// Test RestartSession closes existing client
	fakeCli := &Client{}
	mgr.mu.Lock()
	mgr.sessions["restart-me"] = &Session{
		ID:              "restart-me",
		AgentID:         "agent-opencode",
		RemoteSessionID: "convo-999",
	}
	mgr.clients["restart-me"] = fakeCli
	mgr.mu.Unlock()

	_, _ = mgr.RestartSession("restart-me")
	if !fakeCli.IsClosed() {
		t.Errorf("expected old client to be closed by RestartSession")
	}

	// Test RestartSession on idle session (no running client) returns session without respawning
	mgr.mu.Lock()
	mgr.sessions["idle-session"] = &Session{
		ID:      "idle-session",
		AgentID: "agent-opencode",
	}
	mgr.mu.Unlock()
	sess, err := mgr.RestartSession("idle-session")
	if err != nil {
		t.Errorf("expected no error restarting idle session, got: %v", err)
	}
	if sess == nil || sess.ID != "idle-session" {
		t.Errorf("expected idle session to be returned unchanged")
	}
	mgr.mu.Lock()
	_, spawned := mgr.clients["idle-session"]
	mgr.mu.Unlock()
	if spawned {
		t.Errorf("idle session should not spawn a new client")
	}
}

func TestCommandCodeToolLifecycle(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "cmd-tool-test"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:             sessionID,
		AgentID:        "commandcode",
		Protocol:       "acp",
		PermissionMode: "supervised",
		Status:         "running",
	}
	mgr.mu.Unlock()

	var startName string
	var startArgs interface{}
	bus.Subscribe("agent:tool_start", func(e events.Event) {
		startName, _ = e.Data["name"].(string)
		startArgs = e.Data["args"]
	})

	var endName string
	var endResult string
	var endArgs interface{}
	var endErr bool
	bus.Subscribe("agent:tool_end", func(e events.Event) {
		endName, _ = e.Data["name"].(string)
		endResult, _ = e.Data["result"].(string)
		endArgs = e.Data["args"]
		endErr, _ = e.Data["is_error"].(bool)
	})

	// 1. Tool start notification from Command Code
	startPayload, _ := json.Marshal(map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "tool_call",
			"toolCallId":    "call_abc",
			"title":         "Read: .forge/board_instructions.md",
			"kind":          "read",
			"status":        "pending",
			"rawInput": map[string]interface{}{
				"file_path": ".forge/board_instructions.md",
			},
		},
	})
	mgr.handleNotification(sessionID, MethodSessionUpdate, startPayload)
	time.Sleep(20 * time.Millisecond)

	if startName != "read_file" {
		t.Errorf("expected startName to be 'read_file', got '%s'", startName)
	}
	if m, ok := startArgs.(map[string]interface{}); !ok || m["file_path"] != ".forge/board_instructions.md" {
		t.Errorf("expected file_path in startArgs, got %v", startArgs)
	}

	// 2. Tool completed notification from Command Code (omits title and rawInput per spec)
	endPayload, _ := json.Marshal(map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "tool_call_update",
			"toolCallId":    "call_abc",
			"status":        "completed",
			"content": []interface{}{
				map[string]interface{}{
					"type": "content",
					"content": map[string]interface{}{
						"type": "text",
						"text": "# Forge ADE Workflow Kanban Board\nIntro content",
					},
				},
			},
		},
	})
	mgr.handleNotification(sessionID, MethodSessionUpdate, endPayload)
	time.Sleep(20 * time.Millisecond)

	if endName != "read_file" {
		t.Errorf("expected endName to be retained as 'read_file', got '%s'", endName)
	}
	if endErr {
		t.Errorf("expected endErr to be false, got true")
	}
	if !strings.Contains(endResult, "Forge ADE Workflow Kanban Board") {
		t.Errorf("expected endResult to contain Kanban Board text, got '%s'", endResult)
	}
	if m, ok := endArgs.(map[string]interface{}); !ok || m["file_path"] != ".forge/board_instructions.md" {
		t.Errorf("expected retained file_path in endArgs, got %v", endArgs)
	}
}

func TestACPUsageTracking(t *testing.T) {
	bus := events.NewBus()
	tempDir, err := os.MkdirTemp("", "acp_usage_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	mgr := NewManager(bus)
	mgr.SetDataDir(tempDir)

	sessionID := "acp-usage-sess-1"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:          sessionID,
		Title:       "Test ACP Task",
		AgentID:     "agy",
		Model:       "gemini-2.5-pro",
		Cwd:         "/work/project-a",
		Status:      "idle",
		PromptCount: 2,
		CreatedAt:   time.Now().UnixMilli(),
		UpdatedAt:   time.Now().UnixMilli(),
	}
	mgr.recordUsageLocked(sessionID, &ContextUsage{
		InputTokens:  1500,
		OutputTokens: 300,
		CachedTokens: 200,
		TotalTokens:  1800,
		CostUSD:      0.005,
	})
	mgr.mu.Unlock()

	summary := mgr.GetUsageSummary()
	totals, ok := summary["totals"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected totals in summary, got %v", summary["totals"])
	}

	if totals["total_tokens"] != 1800 {
		t.Errorf("expected 1800 total tokens, got %v", totals["total_tokens"])
	}
	if totals["prompt_tokens"] != 1500 {
		t.Errorf("expected 1500 prompt tokens, got %v", totals["prompt_tokens"])
	}
	if totals["completion_tokens"] != 300 {
		t.Errorf("expected 300 completion tokens, got %v", totals["completion_tokens"])
	}
	if totals["cached_tokens"] != 200 {
		t.Errorf("expected 200 cached tokens, got %v", totals["cached_tokens"])
	}
	if totals["turn_count"] != 2 {
		t.Errorf("expected 2 turns, got %v", totals["turn_count"])
	}

	// Verify persistence: create a new manager on the same directory
	mgr2 := NewManager(bus)
	mgr2.SetDataDir(tempDir)

	summary2 := mgr2.GetUsageSummary()
	totals2, ok := summary2["totals"].(map[string]interface{})
	if !ok || totals2["total_tokens"] != 1800 {
		t.Errorf("expected restored total tokens 1800, got %v", totals2["total_tokens"])
	}
}

func TestACPResponseTextVariants(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "acp-variants-session"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:       sessionID,
		AgentID:  "agent-pi",
		Protocol: "acp",
		Status:   "running",
	}
	mgr.mu.Unlock()

	var receivedDeltas []string
	bus.Subscribe("agent:message_delta", func(e events.Event) {
		if d, ok := e.Data["delta"].(string); ok {
			receivedDeltas = append(receivedDeltas, d)
		}
	})

	// 1. Array content in agent_message_chunk
	arrayContentParams, _ := json.Marshal(map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "agent_message_chunk",
			"content": []interface{}{
				map[string]interface{}{
					"type": "text",
					"text": "Chunk from array block",
				},
			},
		},
	})
	mgr.handleNotification(sessionID, "session/update", arrayContentParams)

	// 2. CamelCase agentMessageChunk
	camelCaseParams, _ := json.Marshal(map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "agentMessageChunk",
			"content": map[string]interface{}{
				"type": "text",
				"text": "Chunk from camelCase",
			},
		},
	})
	mgr.handleNotification(sessionID, "session/update", camelCaseParams)

	// 3. agent_message with text
	agentMsgParams, _ := json.Marshal(map[string]interface{}{
		"sessionId": sessionID,
		"update": map[string]interface{}{
			"sessionUpdate": "agent_message",
			"content":       "Full agent message content",
		},
	})
	mgr.handleNotification(sessionID, "session/update", agentMsgParams)

	// 4. Flat notification (no nested "update" key)
	flatParams, _ := json.Marshal(map[string]interface{}{
		"sessionId":     sessionID,
		"sessionUpdate": "agent_message_chunk",
		"content":       "Flat params chunk",
	})
	mgr.handleNotification(sessionID, "session/update", flatParams)

	time.Sleep(50 * time.Millisecond)

	expected := []string{
		"Chunk from array block",
		"Chunk from camelCase",
		"Full agent message content",
		"Flat params chunk",
	}

	if len(receivedDeltas) != len(expected) {
		t.Fatalf("expected %d deltas, got %d: %v", len(expected), len(receivedDeltas), receivedDeltas)
	}

	for i, exp := range expected {
		if receivedDeltas[i] != exp {
			t.Errorf("delta[%d]: expected '%s', got '%s'", i, exp, receivedDeltas[i])
		}
	}
}

func TestManagerCancelStopsProcessAndSuppressesEvents(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "test-cancel-session"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:       sessionID,
		AgentID:  "agent-agy",
		Protocol: "agy-stream",
		Status:   "running",
	}
	mgr.clients[sessionID] = &Client{}
	mgr.mu.Unlock()

	var stoppedEmitted bool
	var turnEndEmitted bool
	var deltaEmitted bool

	bus.Subscribe("agent:stopped", func(e events.Event) {
		stoppedEmitted = true
	})
	bus.Subscribe("agent:turn_end", func(e events.Event) {
		turnEndEmitted = true
	})
	bus.Subscribe("agent:message_delta", func(e events.Event) {
		deltaEmitted = true
	})

	err := mgr.Cancel(sessionID)
	if err != nil {
		t.Fatalf("unexpected cancel error: %v", err)
	}

	mgr.mu.RLock()
	sess := mgr.sessions[sessionID]
	_, hasCli := mgr.clients[sessionID]
	mgr.mu.RUnlock()

	if sess.Status != "idle" {
		t.Errorf("expected session status 'idle', got '%s'", sess.Status)
	}
	if hasCli {
		t.Errorf("expected agy client to be removed from mgr.clients after cancel")
	}
	if !stoppedEmitted {
		t.Errorf("expected agent:stopped event to be emitted")
	}
	if !turnEndEmitted {
		t.Errorf("expected agent:turn_end event to be emitted")
	}

	// Verify subsequent stream events are suppressed when session is idle
	stepRaw := []byte(`{"event":"step_update","step_update":{"step_index":1,"step_type":"text","text_delta":"leaked text"}}`)
	mgr.handleStreamEvent(sessionID, "step_update", stepRaw, nil, nil)

	if deltaEmitted {
		t.Errorf("expected stream event delta to be suppressed after cancellation")
	}
}

func TestStreamResultExtractsNestedConversationID(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "test-agy-result-sess"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:       sessionID,
		AgentID:  "agent-agy",
		Protocol: "agy-stream",
		Status:   "running",
	}
	mgr.mu.Unlock()

	var turnEndData map[string]interface{}
	bus.Subscribe(events.EventType("agent:turn_end"), func(e events.Event) {
		turnEndData = e.Data
	})

	rawResult := []byte(`{
		"event": "result",
		"result": {
			"conversation_id": "conv-nested-uuid-1234",
			"status": "SUCCESS",
			"response": "Done!",
			"duration_seconds": 1.25,
			"usage": {
				"input_tokens": 500,
				"output_tokens": 20
			}
		}
	}`)

	mgr.handleStreamEvent(sessionID, "result", rawResult, nil, nil)

	mgr.mu.RLock()
	sess := mgr.sessions[sessionID]
	mgr.mu.RUnlock()

	if sess.RemoteSessionID != "conv-nested-uuid-1234" {
		t.Errorf("expected RemoteSessionID 'conv-nested-uuid-1234', got '%s'", sess.RemoteSessionID)
	}
	if sess.Status != "idle" {
		t.Errorf("expected session status 'idle', got '%s'", sess.Status)
	}
	if turnEndData == nil {
		t.Fatalf("expected agent:turn_end event to be emitted")
	}
	if turnEndData["remoteSessionId"] != "conv-nested-uuid-1234" {
		t.Errorf("expected turnEndData remoteSessionId 'conv-nested-uuid-1234', got '%v'", turnEndData["remoteSessionId"])
	}
}

func TestClientOnCloseEmitsTurnEndWhenRunning(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "test-close-running-sess"
	sess := &Session{
		ID:              sessionID,
		AgentID:         "agent-claude",
		Protocol:        "claude-stream",
		RemoteSessionID: "claude-uuid-789",
		Status:          "running",
	}
	client := &Client{}

	mgr.mu.Lock()
	mgr.sessions[sessionID] = sess
	mgr.clients[sessionID] = client
	mgr.mu.Unlock()

	var turnEndEmitted bool
	var turnEndStatus string
	var stoppedEmitted bool
	bus.Subscribe(events.EventType("agent:turn_end"), func(e events.Event) {
		turnEndEmitted = true
		if s, ok := e.Data["status"].(string); ok {
			turnEndStatus = s
		}
	})
	bus.Subscribe(events.EventType("agent:stopped"), func(e events.Event) {
		stoppedEmitted = true
	})

	// Simulate client closing while running
	client.OnClose = func(err error) {
		mgr.mu.Lock()
		s, ok := mgr.sessions[sessionID]
		var wasRunning bool
		var remoteSessID string
		if ok {
			wasRunning = (s.Status == "running")
			s.Status = "closed"
			s.UpdatedAt = time.Now().UnixMilli()
			remoteSessID = s.RemoteSessionID
		}
		mgr.mu.Unlock()

		if wasRunning {
			mgr.emitEvent("agent:turn_end", map[string]interface{}{
				"sessionId":       sessionID,
				"session_id":      sessionID,
				"remoteSessionId": remoteSessID,
				"status":          "closed",
			})
		}
		mgr.emitEvent("agent:stopped", map[string]interface{}{
			"sessionId":  sessionID,
			"session_id": sessionID,
		})
	}

	client.OnClose(errors.New("process exited with status 1"))

	if !turnEndEmitted {
		t.Errorf("expected agent:turn_end to be emitted on close during running turn")
	}
	if turnEndStatus != "closed" {
		t.Errorf("expected turn_end status 'closed', got '%s'", turnEndStatus)
	}
	if !stoppedEmitted {
		t.Errorf("expected agent:stopped to be emitted")
	}
}

type testNopWriteCloser struct {
	io.Writer
}

func (testNopWriteCloser) Close() error { return nil }

func TestTurnStepsPerTaskNotCumulative(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "test-per-task-steps"
	sess := &Session{
		ID:       sessionID,
		AgentID:  "agent-agy",
		Protocol: "agy-stream",
		Status:   "idle",
	}
	cli := &Client{stdin: testNopWriteCloser{io.Discard}}
	mgr.mu.Lock()
	mgr.sessions[sessionID] = sess
	mgr.clients[sessionID] = cli
	mgr.mu.Unlock()

	var turnEndTotalSteps int
	bus.Subscribe(events.EventType("agent:turn_end"), func(e events.Event) {
		if val, ok := e.Data["total_steps"].(int); ok {
			turnEndTotalSteps = val
		}
	})

	// === Turn 1: steps 1, 2, 3 ===
	_ = mgr.Prompt(sessionID, "Task 1")
	mgr.handleStreamEvent(sessionID, "step_update", []byte(`{"event":"step_update","step_update":{"step_index":1,"state":"ACTIVE"}}`), nil, nil)
	mgr.handleStreamEvent(sessionID, "step_update", []byte(`{"event":"step_update","step_update":{"step_index":1,"state":"DONE"}}`), nil, nil)
	mgr.handleStreamEvent(sessionID, "step_update", []byte(`{"event":"step_update","step_update":{"step_index":2,"state":"DONE"}}`), nil, nil)
	mgr.handleStreamEvent(sessionID, "step_update", []byte(`{"event":"step_update","step_update":{"step_index":3,"state":"DONE"}}`), nil, nil)

	mgr.mu.RLock()
	if sess.StepCount != 3 {
		t.Errorf("expected Turn 1 StepCount to be 3, got %d", sess.StepCount)
	}
	mgr.mu.RUnlock()

	mgr.handleStreamEvent(sessionID, "result", []byte(`{"event":"result","result":{"status":"SUCCESS"}}`), nil, nil)
	if turnEndTotalSteps != 3 {
		t.Errorf("expected Turn 1 turn_end total_steps 3, got %d", turnEndTotalSteps)
	}

	// === Turn 2: steps 4, 5 (cumulative index continues from agy) ===
	_ = mgr.Prompt(sessionID, "Task 2")
	mgr.handleStreamEvent(sessionID, "step_update", []byte(`{"event":"step_update","step_update":{"step_index":4,"state":"ACTIVE"}}`), nil, nil)
	mgr.handleStreamEvent(sessionID, "step_update", []byte(`{"event":"step_update","step_update":{"step_index":4,"state":"DONE"}}`), nil, nil)
	mgr.handleStreamEvent(sessionID, "step_update", []byte(`{"event":"step_update","step_update":{"step_index":5,"state":"DONE"}}`), nil, nil)

	mgr.mu.RLock()
	// Turn 2 MUST only have 2 steps, NOT 5 (cumulative sum) and NOT 0
	if sess.StepCount != 2 {
		t.Errorf("expected Turn 2 StepCount to be 2 for Task 2, got %d", sess.StepCount)
	}
	mgr.mu.RUnlock()

	mgr.handleStreamEvent(sessionID, "result", []byte(`{"event":"result","result":{"status":"SUCCESS"}}`), nil, nil)
	if turnEndTotalSteps != 2 {
		t.Errorf("expected Turn 2 turn_end total_steps 2, got %d", turnEndTotalSteps)
	}
}

func TestTurnStepsForAllAgents(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "test-all-agents-steps"
	sess := &Session{
		ID:       sessionID,
		AgentID:  "agent-codex",
		Protocol: "codex-appserver",
		Status:   "running",
	}
	cli := &Client{stdin: testNopWriteCloser{io.Discard}}
	mgr.mu.Lock()
	mgr.sessions[sessionID] = sess
	mgr.clients[sessionID] = cli
	if mgr.turnStepSeen == nil {
		mgr.turnStepSeen = make(map[string]map[int]bool)
	}
	mgr.turnStepSeen[sessionID] = make(map[int]bool)
	if mgr.turnToolSeen == nil {
		mgr.turnToolSeen = make(map[string]map[string]bool)
	}
	mgr.turnToolSeen[sessionID] = make(map[string]bool)
	mgr.mu.Unlock()

	var turnEndTotalSteps int
	bus.Subscribe(events.EventType("agent:turn_end"), func(e events.Event) {
		if val, ok := e.Data["total_steps"].(int); ok {
			turnEndTotalSteps = val
		}
	})

	// Simulate Codex app-server item/started
	mgr.handleNotification(sessionID, "item/started", []byte(`{"item":{"id":"call-1","type":"commandExecution","toolName":"bash","command":"go test"}}`))
	mgr.handleNotification(sessionID, "item/started", []byte(`{"item":{"id":"call-2","type":"toolCall","toolName":"readFile","command":"src/main.go"}}`))

	mgr.mu.RLock()
	if sess.StepCount != 2 {
		t.Errorf("expected StepCount to be 2 for Codex agent, got %d", sess.StepCount)
	}
	mgr.mu.RUnlock()

	// Simulate turn completion
	mgr.handleNotification(sessionID, "turn/completed", []byte(`{"turn":{"status":"completed"}}`))

	if turnEndTotalSteps != 2 {
		t.Errorf("expected turn_end total_steps 2 for Codex agent, got %d", turnEndTotalSteps)
	}
}

func TestIsResumeFailure(t *testing.T) {
	cases := []struct {
		reason string
		want   bool
	}{
		{`conversation "deff787e-0000" not found`, true},
		{"no such conversation", true},
		{"unknown conversation id", true},
		{"CONVERSATION \"X\" NOT FOUND", true},
		{"", false},
		{"rate limited", false},
		{"context deadline exceeded", false},
	}
	for _, tc := range cases {
		if got := isResumeFailure(tc.reason); got != tc.want {
			t.Errorf("isResumeFailure(%q) = %v, want %v", tc.reason, got, tc.want)
		}
	}
}

// A stale resume id makes agy exit immediately with a result event carrying
// an error and no init. The failure must reach failCh so StartSession can stop
// waiting for init and report the real reason (or retry fresh).
func TestStreamResultErrorReachesFailCh(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "test-agy-resume-fail"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:       sessionID,
		AgentID:  "agent-agy",
		Protocol: "agy-stream",
		Status:   "running",
	}
	mgr.mu.Unlock()

	failCh := make(chan string, 1)
	raw := []byte(`{
		"event": "result",
		"result": {
			"conversation_id": "deff787e-0000-0000-0000-000000000000",
			"status": "ERROR",
			"response": "",
			"error": "conversation \"deff787e-0000-0000-0000-000000000000\" not found"
		}
	}`)

	mgr.handleStreamEvent(sessionID, "result", raw, nil, failCh)

	select {
	case reason := <-failCh:
		if !strings.Contains(reason, "not found") {
			t.Errorf("expected 'not found' reason, got %q", reason)
		}
		if !isResumeFailure(reason) {
			t.Errorf("expected reason to classify as resume failure: %q", reason)
		}
	default:
		t.Fatal("expected failure reason on failCh, got none")
	}
}

// A successful result must never be mistaken for a handshake failure.
func TestStreamResultSuccessDoesNotFillFailCh(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)

	sessionID := "test-agy-result-ok"
	mgr.mu.Lock()
	mgr.sessions[sessionID] = &Session{
		ID:       sessionID,
		AgentID:  "agent-agy",
		Protocol: "agy-stream",
		Status:   "running",
	}
	mgr.mu.Unlock()

	failCh := make(chan string, 1)
	raw := []byte(`{"event":"result","result":{"conversation_id":"conv-ok","status":"SUCCESS","response":"hi"}}`)
	mgr.handleStreamEvent(sessionID, "result", raw, nil, failCh)

	select {
	case reason := <-failCh:
		t.Fatalf("unexpected failure reason for successful result: %q", reason)
	default:
	}
}
