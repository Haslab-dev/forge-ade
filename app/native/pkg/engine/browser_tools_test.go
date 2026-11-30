package engine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hasdev/forge-ade/core/browseruse"
)

type stubEngineBrowserPage struct {
	url string
}

func (s *stubEngineBrowserPage) LoadURL(u string) error { s.url = u; return nil }
func (s *stubEngineBrowserPage) LoadHTML(string) error  { return nil }
func (s *stubEngineBrowserPage) URL() string            { return s.url }
func (s *stubEngineBrowserPage) Title() string          { return "Test Frontend" }
func (s *stubEngineBrowserPage) IsLoading() bool        { return false }
func (s *stubEngineBrowserPage) GoBack() error          { return nil }
func (s *stubEngineBrowserPage) GoForward() error       { return nil }
func (s *stubEngineBrowserPage) Reload() error          { return nil }
func (s *stubEngineBrowserPage) SetZoom(float64) error  { return nil }
func (s *stubEngineBrowserPage) Close()                 {}
func (s *stubEngineBrowserPage) ScreenshotPNG(context.Context) ([]byte, error) {
	return []byte("png"), nil
}
func (s *stubEngineBrowserPage) Eval(ctx context.Context, code string) (string, error) {
	switch {
	case strings.Contains(code, "document.readyState") && strings.Contains(code, "ready: document.readyState"):
		b, _ := json.Marshal(map[string]string{"url": s.url, "title": "Test Frontend", "ready": "complete"})
		return string(b), nil
	case strings.Contains(code, "consoleErrors:") && strings.Contains(code, "networkErrors:"):
		return `{"url":"` + s.url + `","title":"Test Frontend","readyState":"complete","loads":1,"consoleErrors":[],"consoleWarnings":[],"pageErrors":[],"networkErrors":[]}`, nil
	case strings.Contains(code, "window.__forgeLoads"):
		if strings.Contains(code, "window.__forgeBootstrapped") {
			return "ok", nil
		}
		if strings.Contains(code, "page:") {
			return "page: Test Frontend (load 1)\n- ref=e1: button \"Save\"", nil
		}
		return "1", nil
	case strings.Contains(code, "const vis ="):
		return `{"found":true,"visible":true,"tag":"button","text":"Save"}`, nil
	default:
		return `{"ok":true,"value":true}`, nil
	}
}

func TestEngineRegistersInternalBrowserTools(t *testing.T) {
	t.Setenv("FORGE_ADE_BROWSER_ENGINE", "webview")

	eng := NewEngine(t.TempDir())
	defer eng.Close()

	eng.BrowserUse.SetNativePageFactory(func() (browseruse.NativePage, error) {
		return &stubEngineBrowserPage{}, nil
	})

	defs := eng.ToolReg.Definitions()
	have := make(map[string]bool, len(defs))
	for _, d := range defs {
		have[d.Function.Name] = true
	}

	required := []string{
		"forge_browser_open",
		"forge_browser_snapshot",
		"forge_browser_screenshot",
		"forge_browser_click",
		"forge_browser_type",
		"forge_browser_key",
		"forge_browser_scroll",
		"forge_browser_eval",
		"forge_browser_wait",
		"forge_browser_diagnostics",
		"forge_browser_run",
		"forge_browser_status",
	}
	for _, name := range required {
		if !have[name] {
			t.Fatalf("internal ToolReg missing %q", name)
		}
	}

	res, err := eng.ToolReg.Execute(context.Background(), "forge_browser_open", `{"url":"localhost:3000"}`)
	if err != nil {
		t.Fatalf("execute forge_browser_open: %v", err)
	}
	m, ok := res.(map[string]any)
	if !ok || m["url"] != "http://localhost:3000" {
		t.Fatalf("unexpected forge_browser_open result: %#v", res)
	}
}
