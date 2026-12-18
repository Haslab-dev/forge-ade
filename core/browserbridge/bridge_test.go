package browserbridge

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBridgeCallAndReply(t *testing.T) {
	b := New()
	gotReq := make(chan Request, 1)
	d := &Desktop{
		Send: func(_ context.Context, req Request) error {
			gotReq <- req
			return nil
		},
	}
	disconnect := b.Connect(d)
	defer disconnect()

	done := make(chan Result, 1)
	go func() {
		res, err := b.Call(context.Background(), "agent-1", "browser_click", json.RawMessage(`{"selector":"#ok"}`))
		if err != nil {
			t.Errorf("Call failed: %v", err)
			return
		}
		done <- res
	}()

	req := <-gotReq
	if !b.Busy("agent-1") {
		t.Fatal("expected agent-1 busy while call is in flight")
	}
	if ok := b.Reply(req.ID, Result{Value: json.RawMessage(`{"clicked":true}`)}); !ok {
		t.Fatal("expected Reply to match pending call")
	}
	res := <-done
	if string(res.Value) != `{"clicked":true}` {
		t.Fatalf("unexpected result: %s", res.Value)
	}
	if b.Busy("agent-1") {
		t.Fatal("expected agent-1 idle after Reply")
	}
}

func TestBridgeDisconnectSettlesPendingCall(t *testing.T) {
	b := New()
	sent := make(chan Request, 1)
	d := &Desktop{Send: func(_ context.Context, req Request) error { sent <- req; return nil }}
	disconnect := b.Connect(d)

	resCh := make(chan Result, 1)
	go func() {
		res, _ := b.Call(context.Background(), "agent-2", "browser_open", nil)
		resCh <- res
	}()

	<-sent
	disconnect()

	select {
	case res := <-resCh:
		if !strings.Contains(res.Error, "disconnected") {
			t.Fatalf("expected disconnect error, got %q", res.Error)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for disconnect settlement")
	}
	if b.Busy("agent-2") {
		t.Fatal("expected agent-2 cleared after disconnect")
	}
}
