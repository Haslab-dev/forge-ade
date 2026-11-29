package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/forgemcp"
)

func TestRenderSettingsTabMCPRealAndSync(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))
	if err := os.MkdirAll(filepath.Join(tmpHome, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmpHome, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}

	eng := engine.NewEngine(t.TempDir())
	defer eng.Close()

	appUI := &AppUI{
		Engine:                 eng,
		ThemeMgr:               theme.NewThemeManager(),
		forgeMCPStatusesLoaded: true,
		forgeMCPStatuses:       forgemcp.GetAgentMCPInstallStatuses(),
	}
	appUI.Settings = settings.NewSettingsManager(eng, nil)
	tc := appUI.ThemeMgr.Colors()

	tester := ui.NewTesterWith(func(c *ui.Context) {
		appUI.renderSettingsTabMCPReal(c, tc, appUI.Settings)
	}, 1280, 800, ui.TesterOptions{Dark: true})

	if err := tester.Click("Sync Forge-MCP to All Agents (incl. ACP)"); err != nil {
		t.Fatalf("expected Sync Forge-MCP to All Agents button to be clickable: %v", err)
	}

	// Wait briefly for the background sync goroutine to finish.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !appUI.forgeMCPSyncBusy && appUI.forgeMCPSyncSummary != "" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if appUI.forgeMCPSyncBusy {
		t.Fatalf("expected forgeMCPSyncBusy to clear after sync")
	}
	if appUI.forgeMCPSyncSummary == "" {
		t.Fatalf("expected forgeMCPSyncSummary to be populated")
	}
}

func TestRenderSettingsTabBrowser(t *testing.T) {
	eng := engine.NewEngine(t.TempDir())
	defer eng.Close()

	appUI := &AppUI{
		Engine:   eng,
		ThemeMgr: theme.NewThemeManager(),
	}
	appUI.Settings = settings.NewSettingsManager(eng, nil)
	tc := appUI.ThemeMgr.Colors()

	ui.NewTesterWith(func(c *ui.Context) {
		appUI.renderSettingsTabBrowser(c, tc, appUI.Settings)
	}, 1280, 800, ui.TesterOptions{Dark: true})
}
