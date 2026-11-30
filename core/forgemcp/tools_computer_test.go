package forgemcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hasdev/forge-ade/core/computeruse"
)

func callMCPTool(t *testing.T, srv *Server, name string, args map[string]interface{}) *ToolCallResult {
	t.Helper()
	params, err := json.Marshal(map[string]interface{}{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	resp := srv.HandleRequest(context.Background(), &JSONRPCMessage{
		JSONRPC: JSONRPCVersion,
		ID:      1,
		Method:  "tools/call",
		Params:  params,
	})
	if resp == nil {
		t.Fatalf("nil response for %s", name)
	}
	if resp.Error != nil {
		t.Fatalf("unexpected JSON-RPC error for %s: %+v", name, resp.Error)
	}
	res, ok := resp.Result.(*ToolCallResult)
	if !ok {
		t.Fatalf("unexpected result type %T for %s", resp.Result, name)
	}
	return res
}

func TestRegisterComputerTools(t *testing.T) {
	srvNil := NewServer(t.TempDir())
	srvNil.RegisterComputerTools(nil)
	if len(srvNil.ListTools()) != 0 {
		t.Fatalf("expected 0 tools when manager is nil, got %d", len(srvNil.ListTools()))
	}

	srv := NewServer(t.TempDir())
	mgr := computeruse.NewManager()
	srv.RegisterComputerTools(mgr)

	expected := []string{
		"forge_computer_status",
		"forge_computer_windows",
		"forge_computer_screenshot",
		"forge_computer_click",
		"forge_computer_move",
		"forge_computer_drag",
		"forge_computer_scroll",
		"forge_computer_type",
		"forge_computer_key",
	}

	got := make(map[string]bool)
	for _, tool := range srv.ListTools() {
		got[tool.Name] = true
	}
	for _, name := range expected {
		if !got[name] {
			t.Errorf("missing registered computer tool %q", name)
		}
	}
}

func TestComputerToolsStatusAndDisabled(t *testing.T) {
	srv := NewServer(t.TempDir())
	mgr := computeruse.NewManager()
	srv.RegisterComputerTools(mgr)

	// Status reports enabled=true by default.
	res := callMCPTool(t, srv, "forge_computer_status", map[string]interface{}{})
	if res.IsError || len(res.Content) == 0 {
		t.Fatalf("forge_computer_status failed: %+v", res)
	}
	var info computeruse.SettingsInfo
	if err := json.Unmarshal([]byte(res.Content[0].Text), &info); err != nil {
		t.Fatalf("unmarshal status JSON: %v", err)
	}
	if !info.Enabled {
		t.Fatal("expected status enabled=true by default")
	}

	// Disable manager and verify status reflects it.
	mgr.SetEnabled(false)
	res = callMCPTool(t, srv, "forge_computer_status", map[string]interface{}{})
	if res.IsError || len(res.Content) == 0 {
		t.Fatalf("forge_computer_status when disabled failed: %+v", res)
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), &info); err != nil {
		t.Fatalf("unmarshal status JSON: %v", err)
	}
	if info.Enabled {
		t.Fatal("expected status enabled=false after SetEnabled(false)")
	}

	// All action tools must return a clear disabled error without executing.
	actionCalls := []struct {
		name string
		args map[string]interface{}
	}{
		{"forge_computer_windows", map[string]interface{}{}},
		{"forge_computer_screenshot", map[string]interface{}{}},
		{"forge_computer_click", map[string]interface{}{"x": 100.0, "y": 200.0}},
		{"forge_computer_move", map[string]interface{}{"x": 100.0, "y": 200.0}},
		{"forge_computer_drag", map[string]interface{}{"x1": 10.0, "y1": 10.0, "x2": 50.0, "y2": 50.0}},
		{"forge_computer_scroll", map[string]interface{}{"x": 100.0, "y": 200.0, "direction": "down", "amount": 3.0}},
		{"forge_computer_type", map[string]interface{}{"text": "hello"}},
		{"forge_computer_key", map[string]interface{}{"chord": "Return"}},
	}

	for _, tc := range actionCalls {
		r := callMCPTool(t, srv, tc.name, tc.args)
		if !r.IsError {
			t.Errorf("%s succeeded when manager disabled, want IsError=true", tc.name)
			continue
		}
		if len(r.Content) == 0 || !strings.Contains(r.Content[0].Text, "disabled") {
			t.Errorf("%s error text %+v does not mention disabled", tc.name, r.Content)
		}
	}
}
