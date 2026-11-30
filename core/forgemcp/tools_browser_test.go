package forgemcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hasdev/forge-ade/core/browseruse"
)

type stubBrowserPage struct {
	url   string
	title string
}

func (s *stubBrowserPage) LoadURL(rawURL string) error {
	s.url = rawURL
	s.title = "Frontend App"
	return nil
}
func (s *stubBrowserPage) LoadHTML(html string) error {
	s.url = "about:blank"
	s.title = "HTML"
	return nil
}
func (s *stubBrowserPage) Eval(ctx context.Context, code string) (string, error) {
	switch {
	case strings.Contains(code, "document.readyState") && strings.Contains(code, "ready: document.readyState"):
		b, _ := json.Marshal(map[string]string{"url": s.url, "title": s.title, "ready": "complete"})
		return string(b), nil
	case strings.Contains(code, "consoleErrors:") && strings.Contains(code, "networkErrors:"):
		return `{"url":"` + s.url + `","title":"` + s.title + `","readyState":"complete","loads":1,"consoleErrors":[],"consoleWarnings":[],"pageErrors":[],"networkErrors":[]}`, nil
	case strings.Contains(code, "window.__forgeLoads"):
		if strings.Contains(code, "window.__forgeBootstrapped") {
			return "ok", nil
		}
		if strings.Contains(code, "page:") {
			return "page: Frontend App (load 1)\n- ref=e1: button \"Run Test\"", nil
		}
		return "1", nil
	case strings.Contains(code, "new Function"):
		return `{"ok":true,"value":"ok"}`, nil
	case strings.Contains(code, "const vis ="):
		return `{"found":true,"visible":true,"tag":"h1","text":"Ready"}`, nil
	default:
		return "ok", nil
	}
}
func (s *stubBrowserPage) URL() string           { return s.url }
func (s *stubBrowserPage) Title() string         { return s.title }
func (s *stubBrowserPage) IsLoading() bool       { return false }
func (s *stubBrowserPage) GoBack() error         { return nil }
func (s *stubBrowserPage) GoForward() error      { return nil }
func (s *stubBrowserPage) Reload() error         { return nil }
func (s *stubBrowserPage) SetZoom(float64) error { return nil }
func (s *stubBrowserPage) ScreenshotPNG(context.Context) ([]byte, error) {
	return []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, nil
}
func (s *stubBrowserPage) Close() {}

func TestRegisterBrowserToolsAndCall(t *testing.T) {
	t.Setenv("FORGE_ADE_BROWSER_ENGINE", "webview")

	bm := browseruse.NewManager(t.TempDir())
	bm.SetNativePageFactory(func() (browseruse.NativePage, error) {
		return &stubBrowserPage{}, nil
	})
	defer bm.Close()

	srv := NewServer(t.TempDir())
	srv.RegisterBrowserTools(bm)

	tools := srv.ListTools()
	expected := []string{
		"forge_browser_open",
		"forge_browser_snapshot",
		"forge_browser_screenshot",
		"forge_browser_click",
		"forge_browser_type",
		"forge_browser_status",
		"forge_browser_key",
		"forge_browser_scroll",
		"forge_browser_eval",
		"forge_browser_wait",
		"forge_browser_diagnostics",
		"forge_browser_run",
	}
	found := make(map[string]bool, len(tools))
	for _, tool := range tools {
		found[tool.Name] = true
	}
	for _, name := range expected {
		if !found[name] {
			t.Fatalf("missing browser MCP tool %q", name)
		}
	}

	ctx := context.Background()
	call := func(name string, args map[string]any) *ToolCallResult {
		raw, _ := json.Marshal(map[string]any{"name": name, "arguments": args})
		resp := srv.HandleRequest(ctx, &JSONRPCMessage{
			JSONRPC: JSONRPCVersion,
			ID:      1,
			Method:  "tools/call",
			Params:  raw,
		})
		if resp == nil || resp.Error != nil {
			t.Fatalf("%s RPC error: %+v", name, resp)
		}
		res, ok := resp.Result.(*ToolCallResult)
		if !ok || res.IsError {
			t.Fatalf("%s tool error: %+v", name, resp.Result)
		}
		return res
	}

	openRes := call("forge_browser_open", map[string]any{"url": "localhost:5173"})
	if !strings.Contains(openRes.Content[0].Text, "http://localhost:5173") {
		t.Fatalf("unexpected open result: %s", openRes.Content[0].Text)
	}

	shotRes := call("forge_browser_screenshot", map[string]any{})
	if len(shotRes.Content) < 2 || shotRes.Content[0].Type != "image" || shotRes.Content[1].Type != "text" {
		t.Fatalf("expected image + path from forge_browser_screenshot, got %+v", shotRes.Content)
	}

	runRes := call("forge_browser_run", map[string]any{
		"steps": []map[string]any{
			{"action": "assert_text", "text": "Ready"},
			{"action": "eval", "script": "1+1"},
			{"action": "assert_no_errors"},
		},
	})
	if !strings.Contains(runRes.Content[0].Text, `"passed": true`) {
		t.Fatalf("unexpected run result: %s", runRes.Content[0].Text)
	}
}
