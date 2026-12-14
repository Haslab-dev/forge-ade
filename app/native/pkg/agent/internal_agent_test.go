package agent

import (
	"context"
	"os"
	"testing"
	"time"

	rakitagent "github.com/Haslab-dev/RakitKode/agent"
	"github.com/Haslab-dev/RakitKode/llm"
	"github.com/Haslab-dev/RakitKode/tools"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestInternalAgentNoDeadlock(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "internal-agent-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	eng := engine.NewEngine(tempDir)
	as := NewAgentState(eng, tempDir, func() {})

	// Create internal session
	sess := as.NewSession("Internal Test")
	sess.AgentID = "agent-internal"
	sess.AgentType = "internal"
	sess.Model = "mimo-v2-6-flash"

	as.mu.Lock()
	as.ActiveAgentID = "agent-internal"
	as.ActiveAgentType = "internal"
	as.ActiveModel = "mimo-v2-6-flash"
	as.mu.Unlock()

	// 1. ensureInternalManagerSession must create a valid backing manager session
	mgrID, err := as.ensureInternalManagerSession(sess)
	if err != nil {
		t.Fatalf("ensureInternalManagerSession failed: %v", err)
	}
	if mgrID == "" {
		t.Fatalf("expected non-empty manager ID")
	}

	// 2. syncInternalSessionState must not deadlock (previously it called
	// into the RK manager while as.mu was held; now it takes no locks at all
	// and the snapshot is captured separately).
	snap := as.internalTurnSnapshotForTest(sess)
	done := make(chan bool, 1)
	go func() {
		as.syncInternalSessionState(mgrID, snap)
		done <- true
	}()

	select {
	case <-done:
		// Passed, no deadlock!
	case <-time.After(2 * time.Second):
		t.Fatalf("syncInternalSessionState deadlocked!")
	}

	// 3. MapInternalSession must map correctly
	mapped := as.MapInternalSession(mgrID)
	if mapped != sess.ID {
		t.Errorf("expected mapped session ID %s, got %s", sess.ID, mapped)
	}

	// 4. IsInternalSession must return true
	if !as.IsInternalSession(sess.ID) {
		t.Errorf("expected IsInternalSession(%s) to be true", sess.ID)
	}

	// 5. internalManagerID must return mgrID
	if id := as.internalManagerID(sess.ID); id != mgrID {
		t.Errorf("expected internalManagerID %s, got %s", mgrID, id)
	}

	// 6. CancelStreaming must not deadlock
	as.mu.Lock()
	as.IsStreaming = true
	as.ActiveSessionID = sess.ID
	as.mu.Unlock()

	cancelDone := make(chan bool, 1)
	go func() {
		as.CancelStreaming()
		cancelDone <- true
	}()

	select {
	case <-cancelDone:
		// Passed
	case <-time.After(2 * time.Second):
		t.Fatalf("CancelStreaming deadlocked!")
	}

	// 7. HandleTurnDone must not deadlock
	turnDone := make(chan bool, 1)
	go func() {
		as.HandleTurnDone(sess.ID, TurnEndInfo{
			Status: "completed",
		})
		turnDone <- true
	}()

	select {
	case <-turnDone:
		// Passed
	case <-time.After(2 * time.Second):
		t.Fatalf("HandleTurnDone deadlocked!")
	}
}

func TestInternalAgentOrchestratorAndPersona(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	eng := engine.NewEngine(tempDir)
	as := NewAgentState(eng, tempDir, func() {})
	sess := as.NewSession("Orchestrator Test")
	sess.AgentID = "agent-internal"
	sess.AgentType = "internal"

	as.mu.Lock()
	as.ActiveAgentID = "agent-internal"
	as.ActiveAgentType = "internal"
	as.mu.Unlock()

	if pid, _ := as.EffectivePersona(sess); pid != "orchestrator" {
		t.Fatalf("expected default EffectivePersona orchestrator, got %q", pid)
	}

	mgrID, err := as.ensureInternalManagerSession(sess)
	if err != nil {
		t.Fatalf("ensureInternalManagerSession failed: %v", err)
	}
	mgrSess, ok := eng.AgentMgr.GetSession(mgrID)
	if !ok {
		t.Fatalf("expected backing session %s to exist", mgrID)
	}
	if mgrSess.RoleFilter != rakitagent.RoleOrchestrator {
		t.Fatalf("expected manager session role %q, got %q", rakitagent.RoleOrchestrator, mgrSess.RoleFilter)
	}

	// Switching to ModePlan resolves to planning without error.
	as.mu.Lock()
	as.ExecutionMode = ModePlan
	as.mu.Unlock()
	if pid, _ := as.EffectivePersona(sess); pid != "planning" {
		t.Fatalf("expected ModePlan EffectivePersona planning, got %q", pid)
	}

	// Returning to ModeBypass and selecting reviewer persona applies reviewer definition.
	as.mu.Lock()
	as.ExecutionMode = ModeBypass
	as.mu.Unlock()
	as.SetSessionPersona(sess.ID, "reviewer")
	as.syncInternalSessionState(mgrID, as.internalTurnSnapshotForTest(sess))

	mgrSess, _ = eng.AgentMgr.GetSession(mgrID)
	if mgrSess.RoleFilter != rakitagent.RoleReviewer {
		t.Fatalf("expected manager session role %q after SetSessionPersona, got %q", rakitagent.RoleReviewer, mgrSess.RoleFilter)
	}
	if !mgrSess.ReadOnly {
		t.Fatalf("expected reviewer persona to set ReadOnly=true on manager session")
	}
}

// internalTurnSnapshotForTest captures the turn inputs exactly like
// TriggerInternalTurn does under as.mu.
func (as *AgentState) internalTurnSnapshotForTest(sess *AgentSession) *internalTurnSnapshot {
	as.mu.Lock()
	defer as.mu.Unlock()
	return &internalTurnSnapshot{
		appliedPersonaKey: sess.appliedPersonaKey,
		personaID:         sess.PersonaID,
		planMode:          as.ExecutionMode == ModePlan,
		sessModel:         sess.Model,
		sessProvider:      sess.Provider,
		activeModel:       as.ActiveModel,
		activeProvider:    as.ActiveProvider,
		permissionMode:    as.ExecutionMode.InternalPermissionMode(),
		autoApprove:       as.ExecutionMode == ModeBypass,
		wsPath:            sess.WorkspacePath,
	}
}

func TestAgentSnapshotsDisabledByDefault(t *testing.T) {
	dir := t.TempDir()
	eng := engine.NewEngine(dir)
	as := NewAgentState(eng, dir, func() {})
	if as.SnapshotsEnabled() {
		t.Fatalf("expected SnapshotsEnabled() to be false by default")
	}
	as.SetSnapshotsEnabled(true)
	if !as.SnapshotsEnabled() {
		t.Fatalf("expected SnapshotsEnabled() to be true after SetSnapshotsEnabled(true)")
	}
}

type fakeMCPCaller struct{}

func (fakeMCPCaller) CallTool(_ context.Context, fullName string, _ map[string]any) (string, error) {
	return fullName, nil
}

type stubSessionBridge struct {
	tools.SessionBridge
	id string
}

func (b stubSessionBridge) SessionID() string { return b.id }

func TestInternalLazyMCPAndTPS(t *testing.T) {
	dir := t.TempDir()
	eng := engine.NewEngine(dir)
	as := NewAgentState(eng, dir, func() {})

	sess := as.NewSession("Lazy MCP & TPS")
	sess.AgentID = "agent-internal"
	sess.AgentType = "internal"
	sess.WorkspacePath = dir

	mgrID, err := as.ensureInternalManagerSession(sess)
	if err != nil {
		t.Fatalf("ensureInternalManagerSession failed: %v", err)
	}

	// Register a mock MCP tool on server "atlassian".
	eng.ToolReg.RegisterMCPToolWithCaller(llm.MCPTool{
		ServerName:  "atlassian",
		Name:        "jira_get_issue",
		Description: "Get Jira issue",
		InputSchema: map[string]interface{}{"type": "object"},
	}, fakeMCPCaller{})

	// By default, jira_get_issue is deferred while load_mcp_tools is offered.
	hasLoad := false
	hasJira := false
	for _, d := range eng.ToolReg.DefinitionsWithDeferredMCP(nil) {
		if d.Function.Name == "load_mcp_tools" {
			hasLoad = true
		}
		if d.Function.Name == "jira_get_issue" {
			hasJira = true
		}
	}
	if !hasLoad {
		t.Fatalf("expected load_mcp_tools in deferred definitions")
	}
	if hasJira {
		t.Fatalf("expected jira_get_issue to be deferred before load_mcp_tools")
	}

	// Calling load_mcp_tools activates the server on the manager session.
	ctx := tools.WithSessionBridge(context.Background(), stubSessionBridge{id: mgrID})
	if _, err := eng.ToolReg.Execute(ctx, "load_mcp_tools", `{"server":"atlassian"}`); err != nil {
		t.Fatalf("load_mcp_tools execute failed: %v", err)
	}
	mgrSess, ok := eng.AgentMgr.GetSession(mgrID)
	if !ok || !mgrSess.ActiveMCPServers["atlassian"] {
		t.Fatalf("expected ActiveMCPServers[atlassian] to be true after load_mcp_tools")
	}

	// Verify SessionLastTurnTPS reads LastTurnTPS from the manager session.
	mgrSess.LastTurnTPS = 42.5
	if got := as.SessionLastTurnTPS(sess.ID); got != 42.5 {
		t.Fatalf("expected SessionLastTurnTPS 42.5, got %v", got)
	}
}
