package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func TestPetAnimationDoesNotRebuildView(t *testing.T) {
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	defer app.Close()

	if !app.ShowPet || app.Pet == nil || app.Pet.bitmap == nil {
		t.Fatalf("expected default coding pet bitmap to be active")
	}

	var builds atomic.Int32
	tw := ui.NewTesterWith(func(c *ui.Context) {
		builds.Add(1)
		app.View(c)
	}, 1280, 800, ui.TesterOptions{Dark: true})

	initial := builds.Load()
	// Advance across multiple pet frames (~12fps = 83ms/frame).
	// Painter.After repaints the scene without rebuilding AppUI.View.
	tw.Advance(350 * time.Millisecond)
	after := builds.Load()
	if after != initial {
		t.Fatalf("pet animation triggered %d full AppUI.View rebuilds during idle Advance; want 0", after-initial)
	}
}

func TestChatDiffStatAsyncNonBlocking(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	app := &AppUI{}
	start := time.Now()
	_, _, _ = app.refreshChatDiffStatDebounced(wd, false)
	elapsed := time.Since(start)
	if elapsed > 20*time.Millisecond {
		t.Fatalf("refreshChatDiffStatDebounced blocked UI thread for %v", elapsed)
	}
	// Wait briefly for the background goroutine to clear inFlight cleanly.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.ChatDiffCache.mu.Lock()
		busy := app.ChatDiffCache.inFlight
		app.ChatDiffCache.mu.Unlock()
		if !busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestGetImageScaledDownscalesAndCachesStat(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "big.png")

	src := image.NewRGBA(image.Rect(0, 0, 256, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 256; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, src); err != nil {
		f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	app := &AppUI{imageCache: make(map[string]*cachedImage)}
	ci := app.getImageScaled(imgPath, 64)
	if ci == nil || !ci.loading {
		t.Fatalf("expected async loading placeholder on first getImageScaled call, got %+v", ci)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		ci = app.getImageScaled(imgPath, 64)
		if !ci.loading {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if ci.loading || ci.err != nil {
		t.Fatalf("expected decoded image, got loading=%v err=%v", ci.loading, ci.err)
	}
	if ci.width != 64 || ci.height != 32 {
		t.Fatalf("expected downscaled dimensions (64, 32), got (%d, %d)", ci.width, ci.height)
	}

	// Remove the backing file; the 2s stat TTL cache keeps returning the cached
	// entry without hitting os.Stat every frame.
	if err := os.Remove(imgPath); err != nil {
		t.Fatal(err)
	}
	cached := app.getImageScaled(imgPath, 64)
	if cached.err != nil || cached.src == nil {
		t.Fatalf("expected TTL stat cache hit after file removal, got %+v", cached)
	}
}

func TestThemeColorsCacheInvalidation(t *testing.T) {
	tm := theme.NewThemeManager()
	c1 := tm.Colors()
	c2 := tm.Colors()
	if c1.Canvas != c2.Canvas || c1.Accent != c2.Accent {
		t.Fatalf("expected identical cached colors")
	}
	tm.PaletteID = theme.ThemePaletteOcean
	c3 := tm.Colors()
	if c3.Accent == c1.Accent {
		t.Fatalf("expected palette change to invalidate Colors cache")
	}
	tm.Appearance = "light"
	c4 := tm.Colors()
	if c4.Canvas == c3.Canvas {
		t.Fatalf("expected appearance change to invalidate Colors cache")
	}
}
