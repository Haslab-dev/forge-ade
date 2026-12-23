package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/core/paint"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

func TestStudioV2SingleHeaderAndNoLegacyChrome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()

	app.setMode(ModeStudio)
	st := newStudioV2StateAt(filepath.Join(dir, "studio_v2"), filepath.Join(dir, "legacy"))
	m, err := st.Store.Create("Cliffside Villa 3D", corestudio.Kind3D, "16:9", []byte("<html><head></head><body>3d</body></html>"), nil, "initial", []string{"threejs"})
	if err != nil {
		t.Fatalf("create artifact failed: %v", err)
	}
	st.openArtifact(m.ID)
	app.StudioV2 = st

	// Ensure active header pill uses manifest title, not stale session title.
	if app.Agent != nil && app.Agent.ActiveSession() != nil {
		app.Agent.ActiveSession().Title = "Studio: Fluid 3D Torus Knot"
	}

	tester := ui.NewTester(func(c *ui.Context) {
		app.renderMainColumn(c)
	}, 1280, 800)
	tester.Frame()

	// Unified 36px Studio header shows Canvas | Paint | Vault + active manifest title + responsive right controls.
	for _, want := range []string{"Canvas", "Paint", "Vault", "Cliffside Villa 3D", "Preview", "Split", "Code", "Export", "New"} {
		if !tester.HasText(want) {
			t.Fatalf("expected %q in Studio v2 header/surface, got texts=%v", want, tester.Texts())
		}
	}
	// Verify right-hand header controls are NOT pushed off-screen at 1280px.
	if rect, ok := tester.Find("Export"); ok && rect.X+rect.W > 1280 {
		t.Fatalf("Export button clipped past 1280px: ends at %.0f", rect.X+rect.W)
	}
	// Verify Clear View resets active artifact cleanly without panic.
	app.studioClearActiveView()
	if st.ActiveArtifactID != "" {
		t.Fatalf("expected ActiveArtifactID cleared, got %q", st.ActiveArtifactID)
	}
	if tester.HasText("Studio: Fluid 3D Torus Knot") {
		t.Fatal("stale chat session title must NOT appear in Studio header")
	}
	for _, banned := range []string{"Image Studio", "Video Studio", "Image (Nodes)", "Video (Nodes)"} {
		if tester.HasText(banned) {
			t.Fatalf("legacy generator label %q must be removed from Studio", banned)
		}
	}

	// Verify no music player trigger remains in left nav rail (CR-S01).
	railTester := ui.NewTester(func(c *ui.Context) {
		app.renderNavRail(c)
	}, 1280, 800)
	railTester.Frame()
	if _, ok := railTester.Find("Music Player"); ok {
		t.Fatal("legacy music icon must be removed from left nav rail (CR-S01)")
	}
}

func TestStudioV2PaintCleanToolbarAndAIGuards(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()

	app.setMode(ModeStudio)
	st := newStudioV2StateAt(filepath.Join(dir, "studio_v2"), "")
	st.SubMode = corestudio.SubModePaint
	app.StudioV2 = st

	tester := ui.NewTester(func(c *ui.Context) {
		app.renderStudioSurface(c)
	}, 1280, 800)
	tester.Frame()

	// Negative assertion: legacy Paint bulky text buttons must NOT exist.
	for _, banned := range []string{"Alpha BG", "Clear Layer", "Reset Viewer", "Image Studio", "Video Studio"} {
		if tester.HasText(banned) {
			t.Fatalf("legacy bulky Paint/Generator button %q must be removed (CR-S07)", banned)
		}
	}
	// Positive assertions: Layers panel & Brush Dynamics exist.
	if !tester.HasText("Layers") || !tester.HasText("Brush") && !tester.HasText("Tapered Ink Brush") {
		t.Fatalf("expected Layers panel and Brush Dynamics card, got texts=%v", tester.Texts())
	}

	// Layer-safe AI guard: locking a layer blocks edits AND blocks forge_paint_create reset.
	pm := paint.NewManager()
	canvas := pm.Active()
	baseLayer := canvas.ListLayers()[0]
	if err := canvas.SetLayerLocked(baseLayer.ID, true); err != nil {
		t.Fatalf("lock failed: %v", err)
	}
	if err := canvas.ClearLayer(baseLayer.ID); err == nil {
		t.Fatal("expected ClearLayer on locked layer to fail")
	}
	if err := canvas.DrawStroke(paint.StrokeOpts{Brush: paint.BrushInk, Size: 8, Color: color.NRGBA{R: 255, A: 255}}, []paint.Point{{X: 10, Y: 10}, {X: 20, Y: 20}}); err == nil {
		t.Fatal("expected DrawStroke on locked layer to fail")
	}

	// Verify context import not needed in ui test
	if !canvas.HasLockedLayers() {
		t.Fatal("expected HasLockedLayers to return true when base layer is locked")
	}

	// Single-step batch undo for AI multi-stroke turn.
	l2 := canvas.AddLayer("Lighting", paint.BlendScreen, 0.85, true)
	if err := canvas.SelectLayer(l2.ID); err != nil {
		t.Fatal(err)
	}
	canvas.BeginBatchUndo()
	_ = canvas.DrawStroke(paint.StrokeOpts{Brush: paint.BrushInk, Size: 6, Color: color.NRGBA{G: 255, A: 255}}, []paint.Point{{X: 5, Y: 5}, {X: 15, Y: 15}})
	_ = canvas.DrawStroke(paint.StrokeOpts{Brush: paint.BrushInk, Size: 6, Color: color.NRGBA{B: 255, A: 255}}, []paint.Point{{X: 25, Y: 25}, {X: 35, Y: 35}})
	canvas.EndBatchUndo()
	if !canvas.Undo() {
		t.Fatal("expected single Undo to revert entire AI batch")
	}
	if canvas.Undo() {
		t.Fatal("expected only 1 undo snapshot for the entire batch")
	}
}

func TestStudioV2VaultHidesChatAndCrossModeBridge(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()

	app.setMode(ModeStudio)
	st := newStudioV2StateAt(filepath.Join(dir, "studio_v2"), "")
	m, err := st.Store.Create("Sunset Shader", corestudio.KindHTMLArt, "16:9", []byte("<html><body>shader</body></html>"), nil, "sunset", []string{"webgl"})
	if err != nil {
		t.Fatal(err)
	}
	st.SubMode = corestudio.SubModeVault
	st.VaultSelectedID = m.ID
	app.StudioV2 = st

	tester := ui.NewTester(func(c *ui.Context) {
		app.renderStudioSurface(c)
	}, 1280, 800)
	tester.Frame()

	if tester.HasText("AI Co-Creator") {
		t.Fatal("Vault mode must hide left AI Co-Creator panel (CR-S09)")
	}
	for _, want := range []string{"All (1)", "Sunset Shader", "VERSION HISTORY", "Open in Canvas", "Export Bundle", "Send to Agent"} {
		if !tester.HasText(want) {
			t.Fatalf("expected %q in Vault surface, got texts=%v", want, tester.Texts())
		}
	}

	// Send to Agent attaches @artifact:<slug>@v<N> and switches to ModeAgent.
	app.studioSendArtifactToAgent(m)
	if app.Mode != ModeAgent {
		t.Fatalf("expected ModeAgent after Send to Agent, got %d", app.Mode)
	}
	if !strings.Contains(app.Agent.InputText, "@artifact:sunset-shader@v1") {
		t.Fatalf("expected @artifact mention in composer draft, got %q", app.Agent.InputText)
	}

	// Open Source in Code Editor opens current/index.html cleanly.
	app.studioOpenArtifactInCodeEditor(m)
	if app.Mode != ModeEditor {
		t.Fatalf("expected ModeEditor after Open Source in Editor, got %d", app.Mode)
	}
	doc := app.Editor.ActiveDoc()
	if doc == nil || filepath.Base(doc.FullPath) != "index.html" {
		t.Fatalf("expected index.html open in editor, got %+v", doc)
	}
	if _, err := os.Stat(doc.FullPath); err != nil {
		t.Fatalf("expected opened artifact file to exist: %v", err)
	}
}

func TestStudioV2OpenPaintFromVaultLoadsRealPixels(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()

	// Create a real 64x64 PNG with a distinctive magenta pixel at (10,10).
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	want := color.NRGBA{R: 255, G: 20, B: 147, A: 255}
	img.SetNRGBA(10, 10, want)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	st := newStudioV2StateAt(filepath.Join(dir, "studio_v2"), "")
	m, err := st.Store.Create("Anime Pink Bust", corestudio.KindPaint, "1:1", buf.Bytes(), buf.Bytes(), "test portrait", []string{"anime"})
	if err != nil {
		t.Fatal(err)
	}
	app.StudioV2 = st
	app.setMode(ModeStudio)

	// Open from Vault -> switches to Paint sub-mode and hydrates real layer PNG into PaintMgr.
	st.openArtifact(m.ID)
	tester := ui.NewTester(func(c *ui.Context) {
		app.renderStudioSurface(c)
	}, 1280, 800)
	tester.Frame()

	if st.SubMode != corestudio.SubModePaint {
		t.Fatalf("expected SubModePaint, got %s", st.SubMode)
	}
	canvas := app.activePaintCanvas()
	if canvas == nil {
		t.Fatal("expected active paint canvas")
	}
	if canvas.Width != 64 || canvas.Height != 64 {
		t.Fatalf("expected loaded PNG dimensions 64x64, got %dx%d", canvas.Width, canvas.Height)
	}
	got := canvas.Composite().NRGBAAt(10, 10)
	if got != want {
		t.Fatalf("expected pixel (10,10)=%v loaded from Vault PNG, got %v", want, got)
	}
	if label := app.studioTargetBadgeLabel(); label == "Target: Layer Layer 1" {
		t.Fatalf("duplicate Layer prefix in target badge: %q", label)
	}
}
