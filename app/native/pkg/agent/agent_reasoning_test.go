package agent

import (
	"testing"

	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestPerSessionReasoningEffortAndModelCapabilities(t *testing.T) {
	eng := &engine.Engine{}
	// Use a lightweight AgentState with a real LLMClient via NewAgentState or direct struct.
	as := NewAgentState(eng, t.TempDir(), func() {})
	if as == nil {
		t.Fatal("NewAgentState returned nil")
	}

	s1 := &AgentSession{
		ID:              "sess-1",
		AgentID:         "agent-internal",
		AgentType:       "internal",
		Model:           "inadigital-pro",
		ReasoningEffort: EffortOff,
	}
	s2 := &AgentSession{
		ID:              "sess-2",
		AgentID:         "agent-internal",
		AgentType:       "internal",
		Model:           "glm-5.3-flash",
		ReasoningEffort: EffortLow,
	}
	as.Sessions = []*AgentSession{s1, s2}

	as.ActiveSessionID = s1.ID
	as.syncActiveSession()
	if as.ReasoningEffort != EffortOff {
		t.Fatalf("s1 effort = %q, want %q", as.ReasoningEffort, EffortOff)
	}

	as.ActiveSessionID = s2.ID
	as.syncActiveSession()
	if as.ReasoningEffort != EffortLow {
		t.Fatalf("s2 effort = %q, want %q", as.ReasoningEffort, EffortLow)
	}

	// Mutating s2 must not overwrite s1.
	as.SetReasoningEffort(EffortHigh)
	if s2.ReasoningEffort != EffortHigh {
		t.Fatalf("s2.ReasoningEffort = %q, want %q", s2.ReasoningEffort, EffortHigh)
	}
	if s1.ReasoningEffort != EffortOff {
		t.Fatalf("s1.ReasoningEffort mutated to %q, want %q", s1.ReasoningEffort, EffortOff)
	}

	// Switching back to s1 restores EffortOff.
	as.ActiveSessionID = s1.ID
	as.syncActiveSession()
	if as.ReasoningEffort != EffortOff {
		t.Fatalf("restored s1 effort = %q, want %q", as.ReasoningEffort, EffortOff)
	}
	if lbl, _ := as.EffectiveEffortDisplay(); lbl != "Off" {
		t.Fatalf("EffectiveEffortDisplay() = %q, want Off", lbl)
	}
}
