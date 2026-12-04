package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func TestNormalizeBrowserAddress(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"localhost:3000", "http://localhost:3000"},
		{"127.0.0.1:5173/app", "http://127.0.0.1:5173/app"},
		{"myhost:8080", "http://myhost:8080"},
		{"example.com", "https://example.com"},
		{"https://forge.dev", "https://forge.dev"},
		{"react testing library", "https://duckduckgo.com/?q=react+testing+library"},
	}
	for _, tc := range cases {
		if got := normalizeBrowserAddress(tc.in); got != tc.want {
			t.Errorf("normalizeBrowserAddress(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBrowserViewerDualModeAndControls(t *testing.T) {
	appUI := &AppUI{
		ThemeMgr:            theme.NewThemeManager(),
		BrowserViewportMode: "auto",
		BrowserAutoFollow:   true,
	}
	appUI.Settings = settings.NewSettingsManager(nil, nil)

	// Empty state offers both Docked Drawer and Dedicated Window options.
	tester := ui.NewTesterWith(func(c *ui.Context) {
		appUI.renderBrowserPane(c)
	}, 420, 760, ui.TesterOptions{Dark: true})

	if !tester.HasText("Open in Drawer") {
		t.Fatalf("expected 'Open in Drawer' button in empty browser pane")
	}
	if !tester.HasText("Open in Window") {
		t.Fatalf("expected 'Open in Window' button in empty browser pane")
	}

	// Viewport cycling
	if appUI.browserViewportLabel() != "Auto" {
		t.Fatalf("expected initial Auto label, got %q", appUI.browserViewportLabel())
	}
	appUI.cycleBrowserViewportMode()
	if appUI.browserViewportLabel() != "1280×800" {
		t.Fatalf("expected 1280×800 after first cycle, got %q", appUI.browserViewportLabel())
	}
	appUI.cycleBrowserViewportMode()
	if appUI.browserViewportLabel() != "390×844" {
		t.Fatalf("expected 390×844 after second cycle, got %q", appUI.browserViewportLabel())
	}
	appUI.cycleBrowserViewportMode()
	if appUI.browserViewportLabel() != "844×390" {
		t.Fatalf("expected 844×390 after third cycle, got %q", appUI.browserViewportLabel())
	}
	appUI.cycleBrowserViewportMode()
	if appUI.browserViewportLabel() != "Auto" {
		t.Fatalf("expected Auto after fourth cycle, got %q", appUI.browserViewportLabel())
	}

	// Live event sync updates URL & active status
	appUI.handleBrowserEvent("browser:status", map[string]any{
		"state": "navigated",
		"url":   "http://localhost:5173/dashboard",
	})
	if !appUI.BrowserAgentActive || appUI.BrowserURLCurrent != "http://localhost:5173/dashboard" {
		t.Fatalf("expected handleBrowserEvent to update active status and URL, got active=%v url=%q", appUI.BrowserAgentActive, appUI.BrowserURLCurrent)
	}

	// Diagnostics panel renders items cleanly
	appUI.BrowserDiagItems = []browserDiagItem{
		{Kind: "console", Detail: "TypeError: cannot read properties of undefined"},
		{Kind: "network", Detail: "GET http://localhost:5173/api/me (HTTP 500)"},
	}
	appUI.BrowserDiagErrorCount = len(appUI.BrowserDiagItems)
	tc := appUI.ThemeMgr.Colors()
	diagTester := ui.NewTesterWith(func(c *ui.Context) {
		appUI.renderBrowserDiagnosticsPanel(c, tc, nil)
	}, 420, 300, ui.TesterOptions{Dark: true})

	if !diagTester.HasText("Runtime Diagnostics (2)") {
		t.Fatalf("expected diagnostics header with count 2")
	}
	if !diagTester.HasText("HTTP 500") {
		t.Fatalf("expected network error detail in diagnostics panel")
	}
}
