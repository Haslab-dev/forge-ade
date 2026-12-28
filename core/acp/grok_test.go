package acp

import (
	"testing"

	"github.com/Haslab-dev/RakitKode/events"
)

func TestHandleGrokStreamLine(t *testing.T) {
	bus := events.NewBus()
	mgr := NewManager(bus)
	sessID := "test-grok-sess"
	mgr.mu.Lock()
	mgr.sessions[sessID] = &Session{
		ID:       sessID,
		AgentID:  "agent-grok",
		Protocol: "grok-stream",
		Status:   "running",
	}
	mgr.mu.Unlock()

	var deltas []string
	var thoughts []string
	var turnEnded bool
	var endRemoteID string

	bus.Subscribe("agent:message_delta", func(ev events.Event) {
		if d, ok := ev.Data["delta"].(string); ok {
			deltas = append(deltas, d)
		}
	})
	bus.Subscribe("agent:thinking_delta", func(ev events.Event) {
		if d, ok := ev.Data["delta"].(string); ok {
			thoughts = append(thoughts, d)
		}
	})
	bus.Subscribe("agent:turn_end", func(ev events.Event) {
		turnEnded = true
		if id, ok := ev.Data["remoteSessionId"].(string); ok {
			endRemoteID = id
		}
	})

	lines := []string{
		`{"type":"available_commands","commands":["compact","review"]}`,
		`{"type":"thought","data":"Checking files"}`,
		`{"type":"text","data":"OK"}`,
		`{"type":"usage","usage":{"input_tokens":100,"output_tokens":12,"cache_read_input_tokens":50,"reasoning_tokens":8}}`,
		`{"type":"end","stopReason":"end_turn","sessionId":"grok-uuid-123","usage":{"input_tokens":100,"output_tokens":12}}`,
	}
	for i, line := range lines {
		done, errMsg := mgr.handleGrokStreamLine(sessID, []byte(line))
		if errMsg != "" {
			t.Fatalf("unexpected error on line %d: %s", i, errMsg)
		}
		if i == len(lines)-1 && !done {
			t.Fatalf("expected end line to return done=true")
		}
	}

	if len(thoughts) != 1 || thoughts[0] != "Checking files" {
		t.Fatalf("unexpected thoughts: %v", thoughts)
	}
	if len(deltas) != 1 || deltas[0] != "OK" {
		t.Fatalf("unexpected deltas: %v", deltas)
	}
	if !turnEnded || endRemoteID != "grok-uuid-123" {
		t.Fatalf("expected turnEnded=true remoteSessionId=grok-uuid-123, got %v %q", turnEnded, endRemoteID)
	}
	mgr.mu.RLock()
	gotRemote := mgr.sessions[sessID].RemoteSessionID
	mgr.mu.RUnlock()
	if gotRemote != "grok-uuid-123" {
		t.Fatalf("session RemoteSessionID not persisted: %q", gotRemote)
	}
}
