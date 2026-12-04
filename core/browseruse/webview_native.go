package browseruse

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// NativePage abstracts a platform-native embedded webview (e.g. MyGo's WebView
// backed by WKWebView on macOS, WebView2 on Windows, WebKitGTK on Linux) so
// core/browseruse remains free of GUI framework imports.
type NativePage interface {
	LoadURL(rawURL string) error
	LoadHTML(html string) error
	Eval(ctx context.Context, code string) (string, error)
	URL() string
	Title() string
	IsLoading() bool
	GoBack() error
	GoForward() error
	Reload() error
	SetZoom(zoom float64) error
	ScreenshotPNG(ctx context.Context) ([]byte, error)
	Close()
}

// NativePageFactory creates a NativePage bound to the host application window.
type NativePageFactory func() (NativePage, error)

// nativeWebViewEngine drives a cross-platform NativePage without Playwright or
// Chromium DevTools.
type nativeWebViewEngine struct {
	mu      sync.Mutex
	dataDir string
	factory NativePageFactory
	emit    func(event string, data map[string]any)
	page    NativePage
	closed  bool

	lastURL       string
	lastTitle     string
	lastLoadCount int
}

func newNativeWebViewEngine(dataDir string, factory NativePageFactory, emit func(event string, data map[string]any)) *nativeWebViewEngine {
	return &nativeWebViewEngine{
		dataDir: dataDir,
		factory: factory,
		emit:    emit,
	}
}

func (e *nativeWebViewEngine) EngineName() string { return "in-app" }
func (e *nativeWebViewEngine) HasTabs() bool      { return false }

func (e *nativeWebViewEngine) setEmitter(fn func(event string, data map[string]any)) {
	e.mu.Lock()
	e.emit = fn
	e.mu.Unlock()
}

func (e *nativeWebViewEngine) SetRect(x, y, w, h float64, visible bool) {}

func (e *nativeWebViewEngine) Start() error {
	e.mu.Lock()
	if e.page != nil && !e.closed {
		e.mu.Unlock()
		return nil
	}
	factory := e.factory
	e.mu.Unlock()

	if factory == nil {
		return fmt.Errorf("native webview factory is unavailable")
	}
	page, err := factory()
	if err != nil {
		return fmt.Errorf("create native webview: %w", err)
	}
	e.mu.Lock()
	if e.closed {
		e.closed = false
	}
	e.page = page
	emit := e.emit
	e.mu.Unlock()

	if emit != nil {
		emit("browser:status", map[string]any{"state": "running", "engine": "in-app"})
	}
	return nil
}

func (e *nativeWebViewEngine) ensurePage() (NativePage, error) {
	if err := e.Start(); err != nil {
		return nil, err
	}
	e.mu.Lock()
	p := e.page
	e.mu.Unlock()
	if p == nil {
		return nil, fmt.Errorf("native webview is not available")
	}
	return p, nil
}

func (e *nativeWebViewEngine) evalString(ctx context.Context, code string) (string, error) {
	p, err := e.ensurePage()
	if err != nil {
		return "", err
	}
	return p.Eval(ctx, code)
}

func (e *nativeWebViewEngine) bootstrapPage(ctx context.Context) {
	_, _ = e.evalString(ctx, loadCounterScript+"; 'ok'")
}

func (e *nativeWebViewEngine) waitForSettle(ctx context.Context, targetURL string, max time.Duration) {
	p, err := e.ensurePage()
	if err != nil {
		return
	}
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if !p.IsLoading() {
			raw, evalErr := e.evalString(ctx, pageStatusScript)
			if evalErr == nil {
				var st struct {
					URL   string `json:"url"`
					Ready string `json:"ready"`
				}
				if json.Unmarshal([]byte(raw), &st) == nil {
					targetOK := targetURL == "" || targetURL == "about:blank" || (st.URL != "" && st.URL != "about:blank")
					if targetOK && (st.Ready == "complete" || st.Ready == "interactive") {
						time.Sleep(100 * time.Millisecond)
						return
					}
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (e *nativeWebViewEngine) describePage(ctx context.Context) (map[string]any, error) {
	p, err := e.ensurePage()
	if err != nil {
		return nil, err
	}
	e.bootstrapPage(ctx)
	url, title := p.URL(), p.Title()
	if raw, err := e.evalString(ctx, pageStatusScript); err == nil {
		var st struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		}
		if json.Unmarshal([]byte(raw), &st) == nil {
			if st.URL != "" {
				url = st.URL
			}
			if st.Title != "" {
				title = st.Title
			}
		}
	}
	e.mu.Lock()
	e.lastURL, e.lastTitle = url, title
	e.mu.Unlock()

	out := map[string]any{"url": url, "title": title}
	if raw, err := e.evalString(ctx, pageLoadCountExpr); err == nil {
		out["loads"] = parseLoadCount(json.RawMessage(raw))
	}
	snap, err := e.Snapshot(ctx)
	if err != nil {
		out["snapshot_error"] = err.Error()
	} else if snap != "" {
		out["snapshot"] = snap
	}
	return out, nil
}

func (e *nativeWebViewEngine) Navigate(ctx context.Context, rawURL string) (map[string]any, error) {
	p, err := e.ensurePage()
	if err != nil {
		return nil, err
	}
	targetURL := normalizeURL(rawURL)
	if strings.HasPrefix(rawURL, "data:text/html,") {
		html := strings.TrimPrefix(rawURL, "data:text/html,")
		html = strings.TrimPrefix(html, "charset=utf-8,")
		if err := p.LoadHTML(html); err != nil {
			return nil, fmt.Errorf("load html: %w", err)
		}
	} else {
		if err := p.LoadURL(targetURL); err != nil {
			return nil, fmt.Errorf("navigate: %w", err)
		}
	}

	nctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	e.waitForSettle(nctx, targetURL, 8*time.Second)
	e.bootstrapPage(nctx)

	res, err := e.describePage(nctx)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	emit := e.emit
	if loads, ok := res["loads"].(int); ok {
		e.lastLoadCount = loads
	}
	url, title := e.lastURL, e.lastTitle
	e.mu.Unlock()
	if emit != nil {
		emit("browser:status", map[string]any{"state": "navigated", "engine": "in-app", "url": url, "title": title})
	}
	return res, nil
}

func (e *nativeWebViewEngine) Snapshot(ctx context.Context) (string, error) {
	e.bootstrapPage(ctx)
	s, err := e.evalString(ctx, snapshotScript)
	if err != nil {
		return "", fmt.Errorf("snapshot: %w", err)
	}
	return s, nil
}

func (e *nativeWebViewEngine) resolveRefWithRetry(ctx context.Context, ref string) error {
	check := func() error {
		out, err := e.evalString(ctx, fmt.Sprintf(resolveRefScript, ref))
		if err != nil {
			return err
		}
		var r refRect
		if json.Unmarshal([]byte(out), &r) != nil || !r.Found {
			return fmt.Errorf("ref %s not found — take a fresh browser_snapshot and retry", ref)
		}
		return nil
	}
	if err := check(); err == nil {
		return nil
	}
	if _, serr := e.Snapshot(ctx); serr == nil {
		if retryErr := check(); retryErr == nil {
			return nil
		}
	}
	return check()
}

// clickResult is the JSON the page-side clickScript returns.
type clickResult struct {
	Found        bool   `json:"found"`
	ClickedLabel string `json:"clicked_label"`
	Href         string `json:"href"`
	Loads        int    `json:"loads"`
}

func (e *nativeWebViewEngine) Click(ctx context.Context, ref string) (map[string]any, error) {
	if err := e.resolveRefWithRetry(ctx, ref); err != nil {
		return nil, err
	}
	out, err := e.evalString(ctx, fmt.Sprintf(clickScript, ref))
	if err != nil {
		return nil, fmt.Errorf("click: %w", err)
	}
	var click clickResult
	_ = json.Unmarshal([]byte(out), &click)

	nctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	e.waitForSettle(nctx, "", 3*time.Second)

	res, err := e.describePage(nctx)
	if err != nil {
		return nil, err
	}
	if click.ClickedLabel != "" {
		res["clicked_label"] = click.ClickedLabel
	}
	return res, nil
}

func (e *nativeWebViewEngine) Type(ctx context.Context, ref, text string, submit bool) (map[string]any, error) {
	if err := e.resolveRefWithRetry(ctx, ref); err != nil {
		return nil, err
	}
	if _, err := e.evalString(ctx, fmt.Sprintf(typeScript, ref, text)); err != nil {
		return nil, fmt.Errorf("type: %w", err)
	}
	if submit {
		if _, err := e.evalString(ctx, submitScript); err != nil {
			return nil, fmt.Errorf("submit: %w", err)
		}
	}
	nctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	e.waitForSettle(nctx, "", 3*time.Second)
	return e.describePage(nctx)
}

func (e *nativeWebViewEngine) Key(ctx context.Context, name string) (map[string]any, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if descriptor, ok := cdpKeyMap[normalized]; ok {
		if _, err := e.evalString(ctx, fmt.Sprintf(keyScript, descriptor.key, descriptor.code, descriptor.windowsVK)); err != nil {
			return nil, fmt.Errorf("key: %w", err)
		}
	} else if len([]rune(name)) == 1 {
		if _, err := e.evalString(ctx, fmt.Sprintf(insertTextScript, name)); err != nil {
			return nil, fmt.Errorf("key: %w", err)
		}
	} else {
		return nil, fmt.Errorf("unsupported key %q", name)
	}
	nctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	e.waitForSettle(nctx, "", 2*time.Second)
	return e.describePage(nctx)
}

func (e *nativeWebViewEngine) Scroll(ctx context.Context, direction string, amount int) (map[string]any, error) {
	if amount <= 0 {
		amount = 5
	}
	if _, err := e.evalString(ctx, fmt.Sprintf(scrollPageScript, direction, amount)); err != nil {
		return nil, fmt.Errorf("scroll: %w", err)
	}
	time.Sleep(250 * time.Millisecond)
	return e.describePage(ctx)
}

func (e *nativeWebViewEngine) Screenshot(ctx context.Context) (string, error) {
	p, err := e.ensurePage()
	if err != nil {
		return "", err
	}
	png, err := p.ScreenshotPNG(ctx)
	if err != nil {
		return "", fmt.Errorf("screenshot: %w", err)
	}
	if len(png) == 0 {
		return "", fmt.Errorf("screenshot returned no image")
	}
	dir := filepath.Join(e.dataDir, "screenshots")
	_ = os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, fmt.Sprintf("browser-%s.png", uuid.New().String()[:8]))
	if err := os.WriteFile(path, png, 0644); err != nil {
		return "", err
	}
	return path, nil
}

func (e *nativeWebViewEngine) HistoryNav(ctx context.Context, action string) (map[string]any, error) {
	p, err := e.ensurePage()
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "back":
		err = p.GoBack()
	case "forward":
		err = p.GoForward()
	case "reload":
		err = p.Reload()
	default:
		return nil, fmt.Errorf("unknown navigation action %q (use back, forward, reload)", action)
	}
	if err != nil {
		return nil, err
	}
	nctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	e.waitForSettle(nctx, "", 8*time.Second)
	return e.describePage(nctx)
}

func (e *nativeWebViewEngine) PickElement(ctx context.Context) (map[string]any, error) {
	armed, err := e.evalString(ctx, pickElementScript)
	if err != nil {
		return nil, err
	}
	if armed != "armed" && armed != "already-armed" {
		return nil, fmt.Errorf("failed to arm the element picker")
	}
	deadline := time.Now().Add(35 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		raw, err := e.evalString(ctx, "window.__forgePickResult ? window.__forgePickResult : ''")
		if err == nil && raw != "" {
			return map[string]any{"picked": json.RawMessage(raw)}, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil, fmt.Errorf("element picking timed out (30s)")
}

func (e *nativeWebViewEngine) CancelPick(ctx context.Context) error {
	e.mu.Lock()
	p := e.page
	e.mu.Unlock()
	if p == nil {
		return nil
	}
	_, err := e.evalString(ctx, `if (typeof window.__forgePicker === 'function') { window.__forgePickResult = JSON.stringify({cancelled:true}); window.__forgePicker(); } 'ok'`)
	return err
}

func (e *nativeWebViewEngine) SetZoom(zoom float64) error {
	if zoom <= 0 {
		zoom = 1.0
	}
	e.mu.Lock()
	p := e.page
	e.mu.Unlock()
	if p != nil {
		return p.SetZoom(zoom)
	}
	return nil
}

func (e *nativeWebViewEngine) Status() map[string]any {
	e.mu.Lock()
	p := e.page
	closed := e.closed
	url, title := e.lastURL, e.lastTitle
	loads := e.lastLoadCount
	e.mu.Unlock()
	out := map[string]any{
		"running": p != nil && !closed,
		"engine":  "in-app",
	}
	if url != "" {
		out["url"] = url
	}
	if title != "" {
		out["title"] = title
	}
	if loads > 0 {
		out["loads"] = strconv.Itoa(loads)
	}
	return out
}

func (e *nativeWebViewEngine) Close() {
	e.mu.Lock()
	p := e.page
	e.page = nil
	e.closed = true
	emit := e.emit
	e.mu.Unlock()
	if p != nil {
		p.Close()
	}
	if emit != nil {
		emit("browser:status", map[string]any{"state": "stopped", "engine": "in-app"})
	}
}
