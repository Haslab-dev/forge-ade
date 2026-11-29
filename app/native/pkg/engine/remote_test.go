package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Haslab-dev/RakitKode/agent"
	"github.com/hasdev/forge-ade/core/remote"
)

func TestEngineRemoteLifecycleAndEndpoints(t *testing.T) {
	dataDir := t.TempDir()
	wsDir := t.TempDir()
	eng := NewEngine(dataDir)
	eng.WorkspaceRoot = wsDir
	defer eng.Close()

	if eng.Remote() != nil {
		t.Fatal("expected nil Remote() before StartRemote")
	}

	if err := eng.StartRemote(remote.Config{ListenAddr: "127.0.0.1:0"}); err != nil {
		t.Fatalf("StartRemote: %v", err)
	}

	srv := eng.Remote()
	if srv == nil || srv.Addr() == "" {
		t.Fatal("expected running RemoteServer with bound address")
	}

	if err := eng.StartRemote(remote.Config{ListenAddr: "127.0.0.1:0"}); err == nil {
		t.Fatal("expected second StartRemote to fail while already running")
	}

	// Health endpoint works without auth.
	resp, err := http.Get("http://" + srv.Addr() + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health status = %d, want 200", resp.StatusCode)
	}

	// Paired device can query /api/info and see workspace root.
	_, token, err := srv.Devices().CreateDevice("test-device", remote.RoleFullControl)
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	req, err := http.NewRequest(http.MethodGet, "http://"+srv.Addr()+"/api/info", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	infoResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/info: %v", err)
	}
	defer infoResp.Body.Close()
	if infoResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/info status = %d, want 200", infoResp.StatusCode)
	}

	var payload struct {
		Workspace string `json:"workspace"`
		Role      string `json:"role"`
	}
	if err := json.NewDecoder(infoResp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode /api/info: %v", err)
	}
	if payload.Workspace != wsDir {
		t.Fatalf("workspace = %q, want %q", payload.Workspace, wsDir)
	}
	if payload.Role != string(remote.RoleFullControl) {
		t.Fatalf("role = %q, want %q", payload.Role, remote.RoleFullControl)
	}

	eng.Close()
	if eng.Remote() != nil {
		t.Fatal("expected nil Remote() after Engine.Close()")
	}
}

func TestEngineRemoteCallbacks(t *testing.T) {
	eng := NewEngine(t.TempDir())
	defer eng.Close()

	sess, err := eng.AgentMgr.CreateSession("Remote Test", agent.RoleCoding, t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	ctx := context.Background()
	list, err := eng.remoteListSessions(ctx)
	if err != nil {
		t.Fatalf("remoteListSessions: %v", err)
	}
	var found bool
	for _, s := range list {
		if s.ID == sess.ID && s.Source == "internal" && s.Title == "Remote Test" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected session %q in remoteListSessions, got %+v", sess.ID, list)
	}

	if err := eng.remoteSendPrompt(ctx, "missing-session", "hi"); err == nil {
		t.Fatal("expected error for missing session in remoteSendPrompt")
	}
	if err := eng.remoteRespondApproval(ctx, "missing-session", "req-1", true, ""); err == nil {
		t.Fatal("expected error for missing session in remoteRespondApproval")
	}
	if err := eng.remoteRespondQuestion(ctx, "missing-session", map[string]any{"q": "a"}); err == nil {
		t.Fatal("expected error for missing session in remoteRespondQuestion")
	}
	if err := eng.remoteStopTurn(ctx, "missing-session"); err == nil {
		t.Fatal("expected error for missing session in remoteStopTurn")
	}
	if err := eng.remoteStopTurn(ctx, sess.ID); err != nil {
		t.Fatalf("remoteStopTurn on existing session: %v", err)
	}
}

func TestEngineRemoteStatusPairingAndRevoke(t *testing.T) {
	eng := NewEngine(t.TempDir())
	defer eng.Close()

	st := eng.RemoteStatus()
	if st.Running {
		t.Fatal("expected Running=false initially")
	}
	if _, err := eng.CreateRemotePairing(remote.RoleFullControl, "Phone"); err == nil {
		t.Fatal("expected CreateRemotePairing to fail when server is stopped")
	}

	if err := eng.StartRemote(remote.Config{
		ListenAddr:     "127.0.0.1:0",
		AllowedOrigins: []string{DefaultRemotePWAOrigin},
	}); err != nil {
		t.Fatalf("StartRemote: %v", err)
	}

	st = eng.RemoteStatus()
	if !st.Running || st.ListenAddr == "" || st.HostURL == "" {
		t.Fatalf("unexpected RemoteStatus while running: %+v", st)
	}

	pairing, err := eng.CreateRemotePairing(remote.RoleViewOnly, "iPad")
	if err != nil {
		t.Fatalf("CreateRemotePairing: %v", err)
	}
	if pairing.URL == "" || pairing.Device.Name != "iPad" || pairing.Device.Role != remote.RoleViewOnly {
		t.Fatalf("unexpected pairing result: %+v", pairing)
	}

	st = eng.RemoteStatus()
	if len(st.Devices) != 1 || st.Devices[0].ID != pairing.Device.ID || st.Devices[0].Revoked {
		t.Fatalf("expected 1 active device in RemoteStatus, got %+v", st.Devices)
	}

	if err := eng.RevokeRemoteDevice(pairing.Device.ID); err != nil {
		t.Fatalf("RevokeRemoteDevice: %v", err)
	}
	st = eng.RemoteStatus()
	if len(st.Devices) != 1 || !st.Devices[0].Revoked {
		t.Fatalf("expected device to be revoked in RemoteStatus, got %+v", st.Devices)
	}

	if err := eng.StopRemote(); err != nil {
		t.Fatalf("StopRemote: %v", err)
	}
	st = eng.RemoteStatus()
	if st.Running || len(st.Devices) != 1 || !st.Devices[0].Revoked {
		t.Fatalf("expected stopped status with persisted revoked device, got %+v", st)
	}
}

func TestEngineRemoteSessionManagement(t *testing.T) {
	eng := NewEngine(t.TempDir())
	defer eng.Close()
	eng.WorkspaceRoot = t.TempDir()
	ctx := context.Background()

	sess, err := eng.remoteCreateSession(ctx, "Phone Chat", "openai/gpt-4o")
	if err != nil {
		t.Fatalf("remoteCreateSession: %v", err)
	}
	if sess.ID == "" || sess.Title != "Phone Chat" || sess.Model != "openai/gpt-4o" {
		t.Fatalf("unexpected session %+v", sess)
	}

	hist, err := eng.remoteGetSessionHistory(ctx, sess.ID)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if hist == nil {
		t.Fatal("expected non-nil history slice")
	}
	if _, err := eng.remoteGetSessionHistory(ctx, "missing"); err == nil {
		t.Fatal("expected error for missing session history")
	}

	if err := eng.remoteSetSessionModel(ctx, sess.ID, "deepseek/deepseek-chat"); err != nil {
		t.Fatalf("remoteSetSessionModel: %v", err)
	}
	if err := eng.remoteSetSessionModel(ctx, "missing", "x/y"); err == nil {
		t.Fatal("expected error for missing session")
	}
	if got, _ := eng.AgentMgr.GetSession(sess.ID); got.Model != "deepseek/deepseek-chat" {
		t.Fatalf("model not applied: %q", got.Model)
	}

	if _, err := eng.remoteListModels(ctx); err != nil {
		t.Fatalf("remoteListModels: %v", err)
	}

	if err := eng.remoteDeleteSession(ctx, sess.ID); err != nil {
		t.Fatalf("remoteDeleteSession: %v", err)
	}
	if _, ok := eng.AgentMgr.GetSession(sess.ID); ok {
		t.Fatal("session still present after delete")
	}
	if err := eng.remoteDeleteSession(ctx, sess.ID); err == nil {
		t.Fatal("expected error deleting missing session")
	}
}

func TestConvertAgentMessages(t *testing.T) {
	msgs := []agent.AgentMessage{
		{ID: "1", Role: "user", Content: []agent.ContentBlock{{Type: "text", Text: "hello"}}},
		{ID: "2", Role: "assistant", Content: []agent.ContentBlock{
			{Type: "thinking", Text: "hmm"},
			{Type: "text", Text: "ok"},
			{Type: "tool_call", ToolCallID: "t1", Name: "read", Arguments: map[string]any{"path": "a.go"}},
		}},
		{ID: "3", Role: "tool", Content: []agent.ContentBlock{{Type: "tool_result", ToolCallID: "t1"}}},
	}
	out := convertAgentMessages(msgs)
	if len(out) != 2 {
		t.Fatalf("expected 2 messages, got %+v", out)
	}
	a := out[1]
	if a.Thinking != "hmm" || a.Content != "ok" || len(a.ToolCalls) != 1 ||
		a.ToolCalls[0].Status != "completed" || a.ToolCalls[0].Summary != "a.go" {
		t.Fatalf("unexpected assistant summary %+v", a)
	}
}
