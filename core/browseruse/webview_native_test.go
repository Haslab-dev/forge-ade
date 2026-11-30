package browseruse

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeNativePage struct {
	mu          sync.Mutex
	url         string
	title       string
	html        string
	zoom        float64
	loading     bool
	diagnostics map[string]any
	elements    map[string]bool
	history     []string
	closed      bool
}

func newFakeNativePage() *fakeNativePage {
	return &fakeNativePage{
		elements: map[string]bool{"#app": true, "button": true},
		diagnostics: map[string]any{
			"url":             "http://localhost:3000",
			"title":           "Test App",
			"readyState":      "complete",
			"loads":           1,
			"consoleErrors":   []any{},
			"consoleWarnings": []any{},
			"pageErrors":      []any{},
			"networkErrors":   []any{},
		},
	}
}

func (f *fakeNativePage) LoadURL(rawURL string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.url = rawURL
	f.title = "Frontend Test App"
	f.history = append(f.history, rawURL)
	return nil
}

func (f *fakeNativePage) LoadHTML(html string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.html = html
	f.url = "about:blank"
	f.title = "Inline HTML"
	return nil
}

func (f *fakeNativePage) Eval(ctx context.Context, code string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	switch {
	case strings.Contains(code, "document.readyState") && strings.Contains(code, "ready: document.readyState"):
		b, _ := json.Marshal(map[string]string{
			"url":   f.url,
			"title": f.title,
			"ready": "complete",
		})
		return string(b), nil
	case strings.Contains(code, "consoleErrors:") && strings.Contains(code, "networkErrors:"):
		b, _ := json.Marshal(f.diagnostics)
		if strings.Contains(code, "(true)") {
			f.diagnostics["consoleErrors"] = []any{}
			f.diagnostics["pageErrors"] = []any{}
			f.diagnostics["networkErrors"] = []any{}
		}
		return string(b), nil
	case strings.Contains(code, "window.__forgeLoads"):
		if strings.Contains(code, "window.__forgeBootstrapped") {
			return "ok", nil
		}
		if strings.Contains(code, "page:") {
			return "page: " + f.title + " (load 1)\n#1 Hello\n- ref=e1: button \"Submit\"\n- ref=e2: textbox \"Email\" [empty]", nil
		}
		return "1", nil
	case strings.Contains(code, "el.scrollIntoView"):
		if strings.Contains(code, "clicked_label") {
			return `{"found":true,"clicked_label":"Submit","href":"` + f.url + `","loads":1}`, nil
		}
		return `{"found":true,"x":100,"y":50,"w":80,"h":30}`, nil
	case strings.Contains(code, "InputEvent"):
		return `{"found":true}`, nil
	case strings.Contains(code, "KeyboardEvent"):
		return "ok", nil
	case strings.Contains(code, "window.scrollBy"):
		return `{"scrollX":0,"scrollY":500}`, nil
	case strings.Contains(code, "new Function"):
		if strings.Contains(code, "boom()") {
			return `{"ok":false,"error":"ReferenceError: boom is not defined"}`, nil
		}
		return `{"ok":true,"value":{"count":42}}`, nil
	case strings.Contains(code, "const vis ="):
		if strings.Contains(code, "missing-el") {
			return `{"found":false}`, nil
		}
		return `{"found":true,"visible":true,"tag":"div","text":"Loaded!"}`, nil
	default:
		return "ok", nil
	}
}

func (f *fakeNativePage) URL() string     { f.mu.Lock(); defer f.mu.Unlock(); return f.url }
func (f *fakeNativePage) Title() string   { f.mu.Lock(); defer f.mu.Unlock(); return f.title }
func (f *fakeNativePage) IsLoading() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.loading }
func (f *fakeNativePage) GoBack() error   { return nil }
func (f *fakeNativePage) GoForward() error {
	return nil
}
func (f *fakeNativePage) Reload() error           { return nil }
func (f *fakeNativePage) SetZoom(z float64) error { f.zoom = z; return nil }
func (f *fakeNativePage) Close()                  { f.mu.Lock(); f.closed = true; f.mu.Unlock() }
func (f *fakeNativePage) ScreenshotPNG(ctx context.Context) ([]byte, error) {
	return []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x01}, nil
}

func TestNativeWebViewEngineAndTestingFlow(t *testing.T) {
	t.Setenv("FORGE_ADE_BROWSER_ENGINE", "webview")

	fake := newFakeNativePage()
	m := NewManager(t.TempDir())
	m.SetNativePageFactory(func() (NativePage, error) {
		return fake, nil
	})
	defer m.Close()

	if got := m.EngineName(); got != "in-app" {
		t.Fatalf("EngineName() = %q, want %q", got, "in-app")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Navigate to localhost frontend app (scheme normalization -> http://localhost:3000)
	nav, err := m.Navigate(ctx, "localhost:3000")
	if err != nil {
		t.Fatalf("Navigate failed: %v", err)
	}
	if nav["url"] != "http://localhost:3000" {
		t.Fatalf("expected normalized url http://localhost:3000, got %v", nav["url"])
	}
	if snap, _ := nav["snapshot"].(string); !strings.Contains(snap, "ref=e1") {
		t.Fatalf("expected snapshot refs, got %q", snap)
	}

	// 2. Eval JS
	val, err := m.Eval(ctx, "return {count: 42}")
	if err != nil {
		t.Fatalf("Eval failed: %v", err)
	}
	if mv, ok := val.(map[string]any); !ok || mv["count"] != float64(42) {
		t.Fatalf("unexpected Eval result: %#v", val)
	}
	if _, err := m.Eval(ctx, "boom()"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected Eval error for boom(), got %v", err)
	}

	// 3. WaitFor
	waitRes, err := m.WaitFor(ctx, "#app", 1000)
	if err != nil || waitRes["found"] != true {
		t.Fatalf("WaitFor failed: res=%v err=%v", waitRes, err)
	}
	if _, err := m.WaitFor(ctx, "missing-el", 200); err == nil {
		t.Fatalf("expected WaitFor timeout on missing-el")
	}

	// 4. RunSteps batch workflow including assert_no_errors
	batch, err := m.RunSteps(ctx, []ActionStep{
		{Action: "type", Ref: "@e2", Text: "qa@forge.dev", Submit: false},
		{Action: "click", Ref: "e1"},
		{Action: "assert_text", Text: "Loaded!", TimeoutMs: 500},
		{Action: "assert_no_errors"},
		{Action: "screenshot"},
	})
	if err != nil {
		t.Fatalf("RunSteps failed: %v (res=%+v)", err, batch)
	}
	if batch["passed"] != true || batch["completed_steps"] != 5 {
		t.Fatalf("unexpected RunSteps summary: %+v", batch)
	}

	// 5. Diagnostics detects console error when present
	fake.mu.Lock()
	fake.diagnostics["consoleErrors"] = []any{map[string]any{"msg": "TypeError: undefined is not a function"}}
	fake.mu.Unlock()
	if _, err := m.RunSteps(ctx, []ActionStep{{Action: "assert_no_errors", Clear: true}}); err == nil {
		t.Fatalf("expected assert_no_errors to fail when console error exists")
	}

	// 6. Screenshot writes valid file
	shotPath, err := m.Screenshot(ctx)
	if err != nil {
		t.Fatalf("Screenshot failed: %v", err)
	}
	if _, err := os.Stat(shotPath); err != nil {
		t.Fatalf("screenshot file missing: %v", err)
	}
}
