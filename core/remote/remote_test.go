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
