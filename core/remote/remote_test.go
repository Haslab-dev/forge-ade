package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Haslab-dev/RakitKode/events"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/hasdev/forge-ade/core/acp"
	"github.com/hasdev/forge-ade/core/board"
	"github.com/hasdev/forge-ade/core/terminal"
)

func TestDeviceStoreAuthPersistenceAndPairing(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "remote_devices.json")

	store, err := NewDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewDeviceStore: %v", err)
	}

	pairing, err := store.CreatePairing("forge-remote.pages.dev", "https://host.example.ts.net", RoleFullControl, "Pixel 9")
	if err != nil {
		t.Fatalf("CreatePairing: %v", err)
	}
	if !strings.HasPrefix(pairing.URL, "https://forge-remote.pages.dev/#host=") {
		t.Fatalf("unexpected pairing URL: %q", pairing.URL)
	}
	if !strings.Contains(pairing.URL, "&token="+pairing.Token) {
		t.Fatalf("pairing URL missing token: %q", pairing.URL)
	}

	info, err := os.Stat(storePath)
	if err != nil {
		t.Fatalf("stat storePath: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Fatalf("expected 0600 permissions, got %o", mode)
	}

	// Default role when empty should be view_only.
	roRec, roTok, err := store.CreateDevice("Viewer", "")
	if err != nil {
		t.Fatalf("CreateDevice default role: %v", err)
	}
	if roRec.Role != RoleViewOnly {
		t.Fatalf("expected default role view_only, got %q", roRec.Role)
	}

	// Reload from disk and verify tokens.
	reloaded, err := NewDeviceStore(storePath)
	if err != nil {
		t.Fatalf("reload NewDeviceStore: %v", err)
	}
	if dev, ok := reloaded.VerifyToken(pairing.Token); !ok || dev.Role != RoleFullControl {
		t.Fatalf("expected valid full_control token, got ok=%v role=%q", ok, dev.Role)
	}
	if dev, ok := reloaded.VerifyToken(roTok); !ok || dev.Role != RoleViewOnly {
		t.Fatalf("expected valid view_only token, got ok=%v role=%q", ok, dev.Role)
	}
	if _, ok := reloaded.VerifyToken("fgd_wrong_token"); ok {
		t.Fatal("expected wrong token to fail verification")
	}

	// Revoke and verify rejection.
	if err := reloaded.RevokeDevice(pairing.Device.ID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	if _, ok := reloaded.VerifyToken(pairing.Token); ok {
		t.Fatal("expected revoked token to fail verification")
	}
}

func TestStrictOriginRejection(t *testing.T) {
	policy := NewOriginPolicy([]string{
		"https://forge-remote.pages.dev",
		"https://*.pages.dev", // must be ignored
		"*",                   // must be ignored
	})

	if !policy.IsAllowed("https://forge-remote.pages.dev") {
		t.Fatal("expected exact origin to be allowed")
	}
	for _, bad := range []string{
		"https://evil.pages.dev",
		"https://forge-remote.pages.dev.evil.com",
		"http://forge-remote.pages.dev",
		"*",
		"null",
	} {
		if policy.IsAllowed(bad) {
			t.Fatalf("expected origin %q to be rejected", bad)
		}
	}

	srv, err := NewServer(Config{
		AllowedOrigins:  []string{"https://forge-remote.pages.dev", "https://*.pages.dev", "*"},
		DeviceStorePath: filepath.Join(t.TempDir(), "devices.json"),
	}, Deps{})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// HTTP CORS check with disallowed origin.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/health", nil)
	req.Header.Set("Origin", "https://attacker.pages.dev")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed origin, got %d", resp.StatusCode)
	}

	// HTTP CORS check with allowed exact origin.
	req2, _ := http.NewRequest(http.MethodGet, ts.URL+"/health", nil)
	req2.Header.Set("Origin", "https://forge-remote.pages.dev")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("GET /health allowed: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for allowed origin, got %d", resp2.StatusCode)
	}
	if got := resp2.Header.Get("Access-Control-Allow-Origin"); got != "https://forge-remote.pages.dev" {
		t.Fatalf("unexpected ACAO header: %q", got)
	}

	// WebSocket upgrade with disallowed origin must fail.
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/agent"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, wsResp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"https://attacker.pages.dev"}},
	})
	if err == nil {
		t.Fatal("expected WS dial with disallowed origin to fail")
	}
	if wsResp != nil && wsResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on disallowed WS origin, got %d", wsResp.StatusCode)
	}
}

func TestCapabilityGatingHTTPAndWS(t *testing.T) {
	wsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(wsDir, "hello.txt"), []byte("hello remote"), 0600); err != nil {
		t.Fatal(err)
	}

	bus := events.NewBus()
	boardMgr := board.NewManager(wsDir)
	shellMgr := terminal.NewManager(bus)
	defer shellMgr.StopAll()

	var promptCalls atomic.Int32
	srv, err := NewServer(Config{
		AllowedOrigins:  []string{"https://forge-remote.pages.dev"},
		DeviceStorePath: filepath.Join(t.TempDir(), "devices.json"),
	}, Deps{
		Bus:           bus,
		ShellMgr:      shellMgr,
		BoardMgr:      boardMgr,
		WorkspaceRoot: wsDir,
		SendPrompt: func(ctx context.Context, sessionID, prompt string) error {
			promptCalls.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	_, viewTok, err := srv.Devices().CreateDevice("Read Only", RoleViewOnly)
	if err != nil {
		t.Fatal(err)
	}
	fullRec, fullTok, err := srv.Devices().CreateDevice("Full Control", RoleFullControl)
	if err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Path traversal blocked on /api/fs/read.
	reqTraversal, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/fs/read?path=../secret.txt", nil)
	reqTraversal.Header.Set("Authorization", "Bearer "+viewTok)
	respTrav, err := http.DefaultClient.Do(reqTraversal)
	if err != nil {
		t.Fatal(err)
	}
	respTrav.Body.Close()
	if respTrav.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for path traversal, got %d", respTrav.StatusCode)
	}

	// Valid file read allowed for view_only.
	reqRead, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/fs/read?path=hello.txt", nil)
	reqRead.Header.Set("Authorization", "Bearer "+viewTok)
	respRead, err := http.DefaultClient.Do(reqRead)
	if err != nil {
		t.Fatal(err)
	}
	respRead.Body.Close()
	if respRead.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid fs/read, got %d", respRead.StatusCode)
	}

	// view_only blocked from POST /api/devices/revoke.
	revokeBody, _ := json.Marshal(map[string]string{"id": fullRec.ID})
	reqRevoke, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/devices/revoke", bytes.NewReader(revokeBody))
	reqRevoke.Header.Set("Authorization", "Bearer "+viewTok)
	respRevoke, err := http.DefaultClient.Do(reqRevoke)
	if err != nil {
		t.Fatal(err)
	}
	respRevoke.Body.Close()
	if respRevoke.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for view_only revoke, got %d", respRevoke.StatusCode)
	}

	// WS /ws/agent: view_only cannot send_prompt.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsAgentURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/agent"
	connView, _, err := websocket.Dial(ctx, wsAgentURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"https://forge-remote.pages.dev"}},
	})
	if err != nil {
		t.Fatalf("dial /ws/agent view_only: %v", err)
	}
	defer connView.CloseNow()

	if err := wsjson.Write(ctx, connView, AuthFrame{Type: FrameAuth, Token: viewTok}); err != nil {
		t.Fatal(err)
	}
	var authOK AuthOKFrame
	if err := wsjson.Read(ctx, connView, &authOK); err != nil {
		t.Fatal(err)
	}
	if authOK.Role != RoleViewOnly || authOK.ProtocolVersion != ProtocolVersion {
		t.Fatalf("unexpected auth_ok: %+v", authOK)
	}

	if err := wsjson.Write(ctx, connView, ReqFrame{
		Type:      FrameReq,
		ID:        "r1",
		CommandID: "cmd-1",
		Method:    "send_prompt",
		Params:    json.RawMessage(`{"sessionId":"s1","prompt":"hi"}`),
	}); err != nil {
		t.Fatal(err)
	}
	var resView ResFrame
	if err := wsjson.Read(ctx, connView, &resView); err != nil {
		t.Fatal(err)
	}
	if resView.OK || resView.Error == nil || resView.Error.Code != "forbidden" {
		t.Fatalf("expected forbidden for view_only send_prompt, got %+v", resView)
	}
	if promptCalls.Load() != 0 {
		t.Fatalf("expected 0 prompt calls, got %d", promptCalls.Load())
	}

	// WS /ws/terminal: view_only cannot create terminal, full_control can.
	wsTermURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/terminal"
	connTermView, _, err := websocket.Dial(ctx, wsTermURL, nil)
	if err != nil {
		t.Fatalf("dial /ws/terminal: %v", err)
	}
	defer connTermView.CloseNow()
	_ = wsjson.Write(ctx, connTermView, AuthFrame{Type: FrameAuth, Token: viewTok})
	var termAuth AuthOKFrame
	_ = wsjson.Read(ctx, connTermView, &termAuth)
	_ = wsjson.Write(ctx, connTermView, ReqFrame{Type: FrameReq, ID: "t1", Method: "create"})
	var termRes ResFrame
	if err := wsjson.Read(ctx, connTermView, &termRes); err != nil {
		t.Fatal(err)
	}
	if termRes.OK || termRes.Error == nil || termRes.Error.Code != "forbidden" {
		t.Fatalf("expected forbidden for view_only terminal create, got %+v", termRes)
	}

	// full_control succeeds on send_prompt.
	connFull, _, err := websocket.Dial(ctx, wsAgentURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connFull.CloseNow()
	_ = wsjson.Write(ctx, connFull, AuthFrame{Type: FrameAuth, Token: fullTok})
	_ = wsjson.Read(ctx, connFull, &authOK)
	_ = wsjson.Write(ctx, connFull, ReqFrame{
		Type:      FrameReq,
		ID:        "r2",
		CommandID: "cmd-full-1",
		Method:    "send_prompt",
		Params:    json.RawMessage(`{"sessionId":"s1","prompt":"hello"}`),
	})
	var resFull ResFrame
	if err := wsjson.Read(ctx, connFull, &resFull); err != nil {
		t.Fatal(err)
	}
	if !resFull.OK || promptCalls.Load() != 1 {
		t.Fatalf("expected full_control send_prompt to succeed once, got res=%+v calls=%d", resFull, promptCalls.Load())
	}
}

func TestCommandIDIdempotency(t *testing.T) {
	var calls atomic.Int32
	srv, err := NewServer(Config{
		DeviceStorePath: filepath.Join(t.TempDir(), "devices.json"),
	}, Deps{
		SendPrompt: func(ctx context.Context, sessionID, prompt string) error {
			calls.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	_, tok, err := srv.Devices().CreateDevice("Phone", RoleFullControl)
	if err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/agent"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	_ = wsjson.Write(ctx, conn, AuthFrame{Type: FrameAuth, Token: tok})
	var authOK AuthOKFrame
	_ = wsjson.Read(ctx, conn, &authOK)

	// Send same commandId twice with different request IDs.
	for i, reqID := range []string{"req-a", "req-b"} {
		if err := wsjson.Write(ctx, conn, ReqFrame{
			Type:      FrameReq,
			ID:        reqID,
			CommandID: "idem-123",
			Method:    "send_prompt",
			Params:    json.RawMessage(`{"sessionId":"s1","prompt":"run once"}`),
		}); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
		var res ResFrame
		if err := wsjson.Read(ctx, conn, &res); err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		if !res.OK || res.ID != reqID {
			t.Fatalf("unexpected res %d: %+v", i, res)
		}
	}

	if calls.Load() != 1 {
		t.Fatalf("expected SendPrompt to execute once due to commandId idempotency, got %d", calls.Load())
	}
}

func TestEventBufferReplayGapAndWSStreaming(t *testing.T) {
	// Unit test EventBuffer ring eviction + gap detection.
	buf := NewEventBuffer(3)
	for i := 1; i <= 5; i++ {
		buf.Append("agent:message_delta", map[string]any{"n": i})
	}
	// Buffer now holds seq 3, 4, 5.
	replayed, gap, latest := buf.Replay(buf.Epoch(), 3)
	if gap != nil || latest != 5 || len(replayed) != 2 || replayed[0].Seq != 4 || replayed[1].Seq != 5 {
		t.Fatalf("unexpected replay from seq 3: len=%d gap=%+v latest=%d", len(replayed), gap, latest)
	}

	// Requesting seq 1 (evicted) must return gap.
	replayed, gap, _ = buf.Replay(buf.Epoch(), 1)
	if len(replayed) != 0 || gap == nil || gap.ExpectedSeq != 3 || gap.LatestSeq != 5 {
		t.Fatalf("expected gap(expected=3, latest=5), got replayed=%d gap=%+v", len(replayed), gap)
	}

	// Mismatched epoch must return gap.
	_, gap, _ = buf.Replay("old-epoch", 4)
	if gap == nil || gap.Epoch != buf.Epoch() {
		t.Fatalf("expected gap on epoch mismatch, got %+v", gap)
	}

	// End-to-end WS /ws/agent streaming + reconnect replay.
	bus := events.NewBus()
	srv, err := NewServer(Config{
		DeviceStorePath: filepath.Join(t.TempDir(), "devices.json"),
		EventBufferSize: 16,
	}, Deps{Bus: bus})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	_, tok, err := srv.Devices().CreateDevice("Phone", RoleViewOnly)
	if err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/agent"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn1, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = wsjson.Write(ctx, conn1, AuthFrame{Type: FrameAuth, Token: tok})
	var authOK AuthOKFrame
	if err := wsjson.Read(ctx, conn1, &authOK); err != nil {
		t.Fatal(err)
	}

	// Publish live event #1.
	bus.PublishSync(events.Event{
		Type: events.AgentMessageDelta,
		Data: map[string]any{"session_id": "s1", "delta": "hello"},
	})

	var ev1 EventFrame
	if err := wsjson.Read(ctx, conn1, &ev1); err != nil {
		t.Fatal(err)
	}
	if ev1.Type != FrameEvent || ev1.EventType != string(events.AgentMessageDelta) || ev1.Seq != 1 {
		t.Fatalf("unexpected live event 1: %+v", ev1)
	}
	conn1.Close(websocket.StatusNormalClosure, "bye")

	// Publish event #2 while disconnected.
	bus.PublishSync(events.Event{
		Type: events.AgentTurnEnd,
		Data: map[string]any{"session_id": "s1", "error": ""},
	})

	// Reconnect with epoch + lastSeq=1 and verify event #2 is replayed.
	conn2, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.CloseNow()
	_ = wsjson.Write(ctx, conn2, AuthFrame{
		Type:    FrameAuth,
		Token:   tok,
		Epoch:   authOK.Epoch,
		LastSeq: ev1.Seq,
	})
	var authOK2 AuthOKFrame
	if err := wsjson.Read(ctx, conn2, &authOK2); err != nil {
		t.Fatal(err)
	}
	var ev2 EventFrame
	if err := wsjson.Read(ctx, conn2, &ev2); err != nil {
		t.Fatal(err)
	}
	if ev2.Seq != 2 || ev2.EventType != string(events.AgentTurnEnd) {
		t.Fatalf("expected replayed seq 2 AgentTurnEnd, got %+v", ev2)
	}
}

func TestSessionAndModelRPCs(t *testing.T) {
	var deleted, modelSet string
	srv, err := NewServer(Config{DeviceStorePath: filepath.Join(t.TempDir(), "devices.json")}, Deps{
		CreateSession: func(_ context.Context, title, model string) (AgentSessionSummary, error) {
			return AgentSessionSummary{ID: "s-new", Title: title, Model: model, Status: "idle"}, nil
		},
		DeleteSession: func(_ context.Context, id string) error { deleted = id; return nil },
		GetSessionHistory: func(_ context.Context, id string) ([]AgentMessageSummary, error) {
			return []AgentMessageSummary{{ID: "m1", Role: "user", Content: "hi"}}, nil
		},
		ListModels: func(context.Context) ([]ModelSummary, error) {
			return []ModelSummary{{ID: "p/a", Name: "a", Provider: "P"}, {ID: "p/b", Name: "b", Provider: "P", Active: true}}, nil
		},
		SetSessionModel: func(_ context.Context, id, model string) error { modelSet = id + ":" + model; return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	_, fullTok, _ := srv.Devices().CreateDevice("Full", RoleFullControl)
	_, roTok, _ := srv.Devices().CreateDevice("RO", RoleViewOnly)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	dial := func(tok string) (*websocket.Conn, context.Context, context.CancelFunc) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/ws/agent", nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = wsjson.Write(ctx, conn, AuthFrame{Type: FrameAuth, Token: tok})
		var ok AuthOKFrame
		_ = wsjson.Read(ctx, conn, &ok)
		return conn, ctx, cancel
	}
	call := func(conn *websocket.Conn, ctx context.Context, method, params string) ResFrame {
		_ = wsjson.Write(ctx, conn, ReqFrame{Type: FrameReq, ID: "r", Method: method, Params: json.RawMessage(params)})
		var res ResFrame
		if err := wsjson.Read(ctx, conn, &res); err != nil {
			t.Fatal(err)
		}
		return res
	}

	conn, ctx, cancel := dial(fullTok)
	defer cancel()
	defer conn.CloseNow()

	res := call(conn, ctx, "create_session", `{"title":"T","model":"p/a"}`)
	if !res.OK {
		t.Fatalf("create_session: %+v", res.Error)
	}
	if b, _ := json.Marshal(res.Result); !strings.Contains(string(b), `"id":"s-new"`) || !strings.Contains(string(b), `"model":"p/a"`) {
		t.Fatalf("unexpected create result %s", b)
	}
	if res = call(conn, ctx, "get_session_history", `{"sessionId":"s-new"}`); !res.OK {
		t.Fatalf("history: %+v", res.Error)
	} else if b, _ := json.Marshal(res.Result); !strings.Contains(string(b), `"id":"m1"`) {
		t.Fatalf("unexpected history %s", b)
	}
	if res = call(conn, ctx, "get_session_history", `{}`); res.OK {
		t.Fatal("expected invalid params")
	}
	if res = call(conn, ctx, "list_models", `{}`); !res.OK {
		t.Fatalf("list_models: %+v", res.Error)
	} else if b, _ := json.Marshal(res.Result); !strings.Contains(string(b), `"activeModel":"p/b"`) {
		t.Fatalf("unexpected models %s", b)
	}
	if res = call(conn, ctx, "set_model", `{"sessionId":"s1","model":"p/a"}`); !res.OK || modelSet != "s1:p/a" {
		t.Fatalf("set_model: %+v %q", res, modelSet)
	}
	if res = call(conn, ctx, "delete_session", `{"sessionId":"s1"}`); !res.OK || deleted != "s1" {
		t.Fatalf("delete_session: %+v %q", res, deleted)
	}

	// View-only: reads OK, mutations forbidden.
	ro, roCtx, roCancel := dial(roTok)
	defer roCancel()
	defer ro.CloseNow()
	if res = call(ro, roCtx, "list_models", `{}`); !res.OK {
		t.Fatalf("view-only list_models: %+v", res.Error)
	}
	if res = call(ro, roCtx, "get_session_history", `{"sessionId":"s1"}`); !res.OK {
		t.Fatalf("view-only history: %+v", res.Error)
	}
	for _, m := range []string{"create_session", "delete_session", "set_model"} {
		if res = call(ro, roCtx, m, `{"sessionId":"s1","model":"x"}`); res.OK || res.Error.Code != "forbidden" {
			t.Fatalf("view-only %s should be forbidden: %+v", m, res)
		}
	}

	// HTTP endpoints.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/models", nil)
	req.Header.Set("Authorization", "Bearer "+roTok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/models: %v %v", err, resp)
	}
	resp.Body.Close()
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/sessions", nil)
	req.Header.Set("Authorization", "Bearer "+roTok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/sessions: %v %v", err, resp)
	}
	resp.Body.Close()
}

func TestListModelsForAgentRPC(t *testing.T) {
	var gotSess, gotAgent string
	srv, err := NewServer(Config{DeviceStorePath: filepath.Join(t.TempDir(), "devices.json")}, Deps{
		ListModelsForAgent: func(_ context.Context, sessionID, agentID string) ([]ModelSummary, error) {
			gotSess = sessionID
			gotAgent = agentID
			if agentID == "agent-codex" {
				return []ModelSummary{
					{ID: "gpt-5.4", Name: "gpt-5.4", Provider: "Codex CLI", AgentID: "agent-codex", Active: true},
				}, nil
			}
			return []ModelSummary{
				{ID: "claude-sonnet-4-5", Name: "claude-sonnet-4-5", Provider: "Anthropic", AgentID: "agent-internal", Active: true},
			}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	_, tok, _ := srv.Devices().CreateDevice("Full", RoleFullControl)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/ws/agent", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	_ = wsjson.Write(ctx, conn, AuthFrame{Type: FrameAuth, Token: tok})
	var ok AuthOKFrame
	_ = wsjson.Read(ctx, conn, &ok)

	_ = wsjson.Write(ctx, conn, ReqFrame{
		Type:   FrameReq,
		ID:     "r1",
		Method: "list_models",
		Params: json.RawMessage(`{"sessionId":"s-42","agentId":"agent-codex"}`),
	})
	var res ResFrame
	if err := wsjson.Read(ctx, conn, &res); err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("list_models failed: %+v", res.Error)
	}
	if gotSess != "s-42" || gotAgent != "agent-codex" {
		t.Fatalf("got (%q, %q), want (s-42, agent-codex)", gotSess, gotAgent)
	}
	b, _ := json.Marshal(res.Result)
	if !strings.Contains(string(b), `"agentId":"agent-codex"`) || !strings.Contains(string(b), `"activeModel":"gpt-5.4"`) {
		t.Fatalf("unexpected result: %s", b)
	}
}

func TestThemeEndpoints(t *testing.T) {
	store, err := NewDeviceStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatalf("NewDeviceStore: %v", err)
	}
	_, tok, err := store.CreateDevice("Phone", RoleViewOnly)
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}

	var bgData []byte
	var bgMIME string
	srv, err := NewServer(Config{}, Deps{
		DeviceStore: store,
		GetTheme: func(ctx context.Context) (ThemeSummary, error) {
			return ThemeSummary{
				Appearance:         "dark",
				PaletteID:          "obsidian",
				GlassEnabled:       true,
				GlassOpacity:       0.42,
				BackgroundKind:     "preset",
				BackgroundPreset:   "aurora",
				BackgroundOpacity:  0.85,
				BackgroundBlur:     12,
				HasBackgroundImage: len(bgData) > 0,
				Colors: map[string]string{
					"bg":     "#090d16",
					"accent": "#38bdf8",
				},
			}, nil
		},
		GetBackgroundImage: func(ctx context.Context) ([]byte, string, error) {
			return bgData, bgMIME, nil
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Unauthenticated requests must be rejected.
	resp, err := http.Get(ts.URL + "/api/theme")
	if err != nil {
		t.Fatalf("GET /api/theme unauth: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauth /api/theme, got %d", resp.StatusCode)
	}

	// Authenticated GET /api/theme.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/theme", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/theme: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/theme, got %d", resp.StatusCode)
	}
	var got ThemeSummary
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode /api/theme: %v", err)
	}
	if got.PaletteID != "obsidian" || !got.GlassEnabled || got.Colors["accent"] != "#38bdf8" {
		t.Fatalf("unexpected ThemeSummary: %+v", got)
	}

	// GET /api/theme/background returns 404 when no image is configured.
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/theme/background", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/theme/background empty: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 when no background image, got %d", resp2.StatusCode)
	}

	// Configure image bytes and verify streaming + headers.
	bgData = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	bgMIME = "image/png"
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/theme/background", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp3, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/theme/background image: %v", err)
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/theme/background, got %d", resp3.StatusCode)
	}
	if ct := resp3.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", ct)
	}
	if cc := resp3.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", cc)
	}
}

func TestAgentSelectorAndPromptRoutingRPCs(t *testing.T) {
	dir := t.TempDir()
	// Pre-populate acp_sessions.json with a stale session (no live client process).
	acpData := `[{"id":"session-stale","agentId":"agent-agy","title":"Stale ACP","status":"idle","cwd":"/tmp"}]`
	if err := os.WriteFile(filepath.Join(dir, "acp_sessions.json"), []byte(acpData), 0o600); err != nil {
		t.Fatalf("write acp_sessions.json: %v", err)
	}
	acpMgr := acp.NewManager(events.NewBus())
	acpMgr.SetDataDir(dir)
	if _, ok := acpMgr.GetSession("session-stale"); !ok {
		t.Fatalf("expected stale session to be loaded in ACPMgr")
	}

	var gotPromptSess, gotCancelSess, gotPermSess, gotSetAgentSess, gotSetAgentID, gotCreateAgentID string
	srv, err := NewServer(Config{
		AllowedOrigins:  []string{"https://forge-remote.pages.dev"},
		DeviceStorePath: filepath.Join(dir, "devices.json"),
		PingInterval:    time.Hour,
	}, Deps{
		ACPMgr: acpMgr,
		CreateSessionWithOpts: func(_ context.Context, opts CreateSessionOpts) (AgentSessionSummary, error) {
			gotCreateAgentID = opts.AgentID
			return AgentSessionSummary{ID: "session-new", AgentID: opts.AgentID, Status: "idle"}, nil
		},
		ListAgents: func(_ context.Context) ([]AgentSummary, string, error) {
			return []AgentSummary{
				{ID: "agent-internal", Name: "ForgeADE Internal", Kind: "internal", Available: true},
				{ID: "agent-agy", Name: "Google Antigravity (AGY)", Kind: "acp", Available: true},
			}, "agent-internal", nil
		},
		SetSessionAgent: func(_ context.Context, sessionID, agentID string) error {
			gotSetAgentSess = sessionID
			gotSetAgentID = agentID
			return nil
		},
		SendPrompt: func(_ context.Context, sessionID, _ string) error {
			gotPromptSess = sessionID
			return nil
		},
		StopTurn: func(_ context.Context, sessionID string) error {
			gotCancelSess = sessionID
			return nil
		},
		RespondApproval: func(_ context.Context, sessionID, _ string, _ bool, _ string) error {
			gotPermSess = sessionID
			return nil
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	viewPair, _ := srv.Devices().CreatePairing("https://forge-remote.pages.dev", "https://host.ts.net", RoleViewOnly, "Tablet")
	fullPair, _ := srv.Devices().CreatePairing("https://forge-remote.pages.dev", "https://host.ts.net", RoleFullControl, "Phone")

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/agent"

	callWS := func(conn *websocket.Conn, id, method string, params map[string]any) ResFrame {
		raw, _ := json.Marshal(params)
		if err := wsjson.Write(context.Background(), conn, ReqFrame{Type: FrameReq, ID: id, Method: method, Params: raw}); err != nil {
			t.Fatalf("write %s: %v", method, err)
		}
		var res ResFrame
		if err := wsjson.Read(context.Background(), conn, &res); err != nil {
			t.Fatalf("read %s: %v", method, err)
		}
		return res
	}

	dial := func(tok string) *websocket.Conn {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
			HTTPHeader: http.Header{"Origin": []string{"https://forge-remote.pages.dev"}},
		})
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		_ = wsjson.Write(ctx, conn, AuthFrame{Type: FrameAuth, Token: tok})
		var okFrame AuthOKFrame
		if err := wsjson.Read(ctx, conn, &okFrame); err != nil {
			t.Fatalf("auth_ok: %v", err)
		}
		return conn
	}

	// View-only can list_agents but cannot set_agent.
	vConn := dial(viewPair.Token)
	defer vConn.CloseNow()
	res := callWS(vConn, "1", "list_agents", nil)
	if !res.OK {
		t.Fatalf("list_agents failed: %+v", res.Error)
	}
	resMap := res.Result.(map[string]any)
	if resMap["activeAgent"] != "agent-internal" {
		t.Fatalf("activeAgent = %v, want agent-internal", resMap["activeAgent"])
	}
	agents := resMap["agents"].([]any)
	if len(agents) != 2 {
		t.Fatalf("agents len = %d, want 2", len(agents))
	}
	forb := callWS(vConn, "2", "set_agent", map[string]any{"sessionId": "session-stale", "agentId": "agent-agy"})
	if forb.OK || forb.Error == nil || forb.Error.Code != "forbidden" {
		t.Fatalf("expected forbidden for view_only set_agent, got %+v", forb)
	}

	// Full control: set_agent, create_session with agentId, and stale-ACP prompt/cancel/permission routing.
	fConn := dial(fullPair.Token)
	defer fConn.CloseNow()

	resSet := callWS(fConn, "3", "set_agent", map[string]any{"sessionId": "session-stale", "agentId": "agent-agy"})
	if !resSet.OK || gotSetAgentSess != "session-stale" || gotSetAgentID != "agent-agy" {
		t.Fatalf("set_agent failed: %+v (%s, %s)", resSet, gotSetAgentSess, gotSetAgentID)
	}
	resCreate := callWS(fConn, "4", "create_session", map[string]any{"title": "ACP Chat", "agentId": "agent-agy"})
	if !resCreate.OK || gotCreateAgentID != "agent-agy" {
		t.Fatalf("create_session with agentId failed: %+v (got=%q)", resCreate, gotCreateAgentID)
	}
	resPrompt := callWS(fConn, "5", "send_prompt", map[string]any{"sessionId": "session-stale", "prompt": "hello"})
	if !resPrompt.OK || gotPromptSess != "session-stale" {
		t.Fatalf("send_prompt should route to SendPrompt instead of stale ACPMgr: %+v", resPrompt)
	}
	resCancel := callWS(fConn, "6", "cancel", map[string]any{"sessionId": "session-stale"})
	if !resCancel.OK || gotCancelSess != "session-stale" {
		t.Fatalf("cancel should route to StopTurn instead of stale ACPMgr: %+v", resCancel)
	}
	resPerm := callWS(fConn, "7", "respond_permission", map[string]any{"sessionId": "session-stale", "requestId": "req-1", "allow": true})
	if !resPerm.OK || gotPermSess != "session-stale" {
		t.Fatalf("respond_permission should route to RespondApproval instead of stale ACPMgr: %+v", resPerm)
	}
}
