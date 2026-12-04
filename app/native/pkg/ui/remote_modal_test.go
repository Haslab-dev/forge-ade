package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/remote"
)

func TestBuildQRImageSource(t *testing.T) {
	src, err := buildQRImageSource("https://forge-ade-remote.pages.dev/#host=https%3A%2F%2Fexample.ts.net&token=abc", 220)
	if err != nil {
		t.Fatalf("buildQRImageSource: %v", err)
	}
	if src == nil {
		t.Fatal("expected non-nil ImageSource")
	}
}

func TestRemoteHeaderPillAndModalFlow(t *testing.T) {
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	defer app.Close()

	tw := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})

	// Open the Remote modal directly: the header pill is now hidden while
	// idle (quiet headers), so there is no "Remote: Off" element to click.
	app.openRemoteModal()
	if !app.ShowRemoteModal {
		t.Fatal("expected ShowRemoteModal to be true after openRemoteModal")
	}

	// Start remote server directly on 127.0.0.1:0 to avoid port conflicts in tests.
	if err := eng.StartRemote(remote.Config{
		ListenAddr:     "127.0.0.1:0",
		AllowedOrigins: []string{engine.DefaultRemotePWAOrigin},
	}); err != nil {
		t.Fatalf("StartRemote: %v", err)
	}
	// Trigger a frame render so the running state's controls appear.
	tw.Frame()
	if !tw.HasText("Remote Access") {
		t.Fatal("expected modal to render 'Remote Access' after frame")
	}

	// Switch role to View Only and generate a pairing QR.
	if err := tw.Click("View Only"); err != nil {
		t.Fatalf("click View Only: %v", err)
	}
	if app.RemotePairingRole != string(remote.RoleViewOnly) {
		t.Fatalf("RemotePairingRole = %q, want %q", app.RemotePairingRole, remote.RoleViewOnly)
	}

	if err := tw.Click("New QR"); err != nil {
		t.Fatalf("click New QR: %v", err)
	}
	if !strings.HasPrefix(app.RemotePairingURL, engine.DefaultRemotePWAOrigin+"/#host=") {
		t.Fatalf("unexpected RemotePairingURL: %q", app.RemotePairingURL)
	}
	if app.RemotePairingQRImg == nil {
		t.Fatal("expected RemotePairingQRImg to be populated after New QR")
	}
	if len(app.RemoteStatusCache.Devices) != 1 {
		t.Fatalf("expected 1 paired device, got %d", len(app.RemoteStatusCache.Devices))
	}

	// Revoke the device from the UI.
	if err := tw.Click("Revoke"); err != nil {
		t.Fatalf("click Revoke: %v", err)
	}
	if !app.RemoteStatusCache.Devices[0].Revoked {
		t.Fatal("expected device to be marked revoked after clicking Revoke")
	}
}

func TestRemoteThemeBridge(t *testing.T) {
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	defer app.Close()

	// Initialize UI tester so a.runOnUI works via app.View.
	_ = ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})

	app.ThemeMgr.Appearance = "dark"
	app.ThemeMgr.PaletteID = theme.ThemePaletteOcean
	app.ThemeMgr.GlassEnabled = true
	app.ThemeMgr.GlassOpacity = 0.55
	app.ThemeMgr.GlassOpacitySet = true
	app.ThemeMgr.BackgroundKind = theme.BackgroundKindPreset
	app.ThemeMgr.BackgroundPreset = theme.BackgroundPresetAurora
	app.ThemeMgr.BackgroundOpacity = 0.75
	app.ThemeMgr.BackgroundOpacitySet = true
	app.ThemeMgr.BackgroundBlur = 10

	sum, err := app.remoteGetTheme(context.Background())
	if err != nil {
		t.Fatalf("remoteGetTheme: %v", err)
	}
	if sum.Appearance != "dark" || sum.PaletteID != theme.ThemePaletteOcean || !sum.GlassEnabled {
		t.Fatalf("unexpected summary metadata: %+v", sum)
	}
	if sum.BackgroundKind != theme.BackgroundKindPreset || sum.BackgroundPreset != theme.BackgroundPresetAurora {
		t.Fatalf("unexpected background metadata: %+v", sum)
	}
	for _, k := range []string{"bg", "surface", "surfaceRaised", "surfaceOverlay", "border", "text", "textMuted", "accent", "success", "warning", "error", "glowA", "glowB"} {
		if sum.Colors[k] == "" {
			t.Fatalf("missing color key %q in %+v", k, sum.Colors)
		}
	}

	// No image when BackgroundKind is preset.
	data, _, err := app.remoteGetBackgroundImage(context.Background())
	if err != nil || len(data) != 0 {
		t.Fatalf("expected empty background image for preset, got len=%d err=%v", len(data), err)
	}

	// Image background.
	imgPath := filepath.Join(tmpDir, "bg.png")
	wantBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	if err := os.WriteFile(imgPath, wantBytes, 0600); err != nil {
		t.Fatalf("write bg.png: %v", err)
	}
	app.ThemeMgr.BackgroundKind = theme.BackgroundKindImage
	app.ThemeMgr.BackgroundImage = imgPath

	data, mime, err := app.remoteGetBackgroundImage(context.Background())
	if err != nil {
		t.Fatalf("remoteGetBackgroundImage: %v", err)
	}
	if mime != "image/png" || string(data) != string(wantBytes) {
		t.Fatalf("got mime=%q len=%d, want image/png len=%d", mime, len(data), len(wantBytes))
	}
}

func TestRemoteListModelsBridge(t *testing.T) {
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	defer app.Close()

	_ = ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})

	app.Agent.AvailableModels = []string{"claude-sonnet-4-5", "gpt-4o"}
	sess := app.Agent.NewSession("Test")
	sess.AgentID = "agent-internal"
	sess.Model = "gpt-4o"

	models, err := app.remoteListModels(context.Background(), sess.ID, "")
	if err != nil {
		t.Fatalf("remoteListModels internal: %v", err)
	}
	foundActive := false
	for _, m := range models {
		if m.AgentID != "agent-internal" {
			t.Fatalf("expected agent-internal, got %+v", m)
		}
		if m.ID == "gpt-4o" && m.Active {
			foundActive = true
		}
	}
	if !foundActive {
		t.Fatalf("expected gpt-4o to be active in %+v", models)
	}

	if len(app.ACPMgr.Agents) > 0 {
		ag := app.ACPMgr.Agents[0]
		if len(ag.SupportedModels) > 0 {
			sess.AgentID = ag.ID
			sess.Model = ag.SupportedModels[0]
			acpModels, err := app.remoteListModels(context.Background(), sess.ID, "")
			if err != nil {
				t.Fatalf("remoteListModels ACP: %v", err)
			}
			if len(acpModels) == 0 || acpModels[0].AgentID != ag.ID || !acpModels[0].Active {
				t.Fatalf("unexpected ACP models for %s: %+v", ag.ID, acpModels)
			}
		}
	}
}
