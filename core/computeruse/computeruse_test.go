package computeruse

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Haslab-dev/RakitKode/sandbox"
)

func TestValidateClick(t *testing.T) {
	// Empty button defaults to left.
	spec, err := ValidateClick(10, 20, "", false)
	if err != nil {
		t.Fatalf("ValidateClick: %v", err)
	}
	if spec.Button != "left" || spec.X != 10 || spec.Y != 20 {
		t.Fatalf("unexpected spec %+v", spec)
	}

	if _, err := ValidateClick(1, 2, "sideways", false); err == nil {
		t.Error("invalid button accepted")
	}
	if _, err := ValidateClick(-1, 2, "left", false); err == nil {
		t.Error("negative x accepted")
	}
	// Case-insensitive.
	if spec, _ := ValidateClick(0, 0, "RIGHT", true); spec.Button != "right" || !spec.Double {
		t.Error("button normalization failed")
	}
}

func TestValidateScroll(t *testing.T) {
	spec, err := ValidateScroll(5, 6, "", 0)
	if err != nil {
		t.Fatalf("ValidateScroll: %v", err)
	}
	if spec.Direction != "down" || spec.Amount != 3 {
		t.Fatalf("defaults not applied: %+v", spec)
	}

	if spec, _ := ValidateScroll(0, 0, "UP", 99); spec.Direction != "up" || spec.Amount != 50 {
		t.Fatalf("normalize/clamp failed: %+v", spec)
	}
	if spec, _ := ValidateScroll(0, 0, "down", -7); spec.Amount != 7 {
		t.Fatalf("negative amount not abs(): %+v", spec)
	}
	if _, err := ValidateScroll(0, 0, "sideways", 1); err == nil {
		t.Error("invalid direction accepted")
	}
	if _, err := ValidateScroll(-3, 0, "down", 1); err == nil {
		t.Error("negative x accepted")
	}
}

func TestValidateRegion(t *testing.T) {
	region, err := ValidateRegion(0, 0, 0, 0)
	if err != nil || region.W != 0 {
		t.Fatalf("full-screen region: %+v err=%v", region, err)
	}
	if region, err = ValidateRegion(10, 20, 300, 200); err != nil || region.W != 300 {
		t.Fatalf("region: %+v err=%v", region, err)
	}
	for _, bad := range [][4]int{{0, 0, -5, 100}, {0, 0, 100, 0}, {-1, 0, 100, 100}, {0, 0, 100, -1}} {
		if _, err := ValidateRegion(bad[0], bad[1], bad[2], bad[3]); err == nil {
			t.Errorf("invalid region %v accepted", bad)
		}
	}
}

func TestParseKeyChord(t *testing.T) {
	mods, base, err := ParseKeyChord("cmd+shift+t")
	if err != nil {
		t.Fatalf("ParseKeyChord: %v", err)
	}
	if len(mods) != 2 || mods[0] != "cmd" || mods[1] != "shift" || base != "t" {
		t.Fatalf("mods=%v base=%q", mods, base)
	}

	// Aliases normalize.
	if _, base, _ = ParseKeyChord("Control+ALT+Delete"); base != "delete" {
		t.Fatalf("alias parsing failed: base=%q", base)
	}

	// Single key, no modifiers.
	mods, base, err = ParseKeyChord("Return")
	if err != nil || len(mods) != 0 || base != "return" {
		t.Fatalf("plain key: mods=%v base=%q err=%v", mods, base, err)
	}

	for _, bad := range []string{"", "  ", "cmd+", "meta+ctrl+bogus+*"} {
		if _, _, err := ParseKeyChord(bad); err == nil {
			t.Errorf("invalid chord %q accepted", bad)
		}
	}
}

func TestKeyCodeFor(t *testing.T) {
	for _, name := range []string{"a", "return", "tab", "space", "escape", "up", "f5", "1", "-"} {
		if _, ok := keyCodeFor(name); !ok {
			t.Errorf("known key %q missing from table", name)
		}
	}
	if vk, _ := keyCodeFor("return"); vk != 0x24 {
		t.Errorf("return keycode = %#x, want 0x24", vk)
	}
	if _, ok := keyCodeFor("notakey"); ok {
		t.Error("unknown key found in table")
	}
}

func TestSplitKeepNewlines(t *testing.T) {
	// NOTE: never call TypeText/Click/Key in tests — with Accessibility
	// granted to the test binary they would act on the real desktop.
	lines := splitKeepNewlines("a\n\nb")
	if len(lines) != 3 || lines[0].text != "a" || !lines[0].newline || lines[1].text != "" || !lines[1].newline || lines[2].text != "b" || lines[2].newline {
		t.Fatalf("splitKeepNewlines: %+v", lines)
	}
	last := splitKeepNewlines("abc")
	if len(last) != 1 || last[0].newline {
		t.Fatalf("trailing text split wrong: %+v", last)
	}
}

func TestPngSizeAndUnder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir, err := sandbox.Sub(home, sandbox.DirTmp)
	if err != nil {
		t.Fatalf("Sub: %v", err)
	}
	// Real 3x2 PNG generated in-process.
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	w, h, err := pngSize(p)
	if err != nil || w != 3 || h != 2 {
		t.Fatalf("pngSize = %d,%d err=%v", w, h, err)
	}
	if _, _, err := pngSize(filepath.Join(dir, "missing.png")); err == nil {
		t.Error("pngSize succeeded on missing file")
	}
}

func TestSettingsShape(t *testing.T) {
	m := NewManager()
	info := m.Settings()
	// Shape only — permission values are machine-dependent.
	if info.ScreenW < 0 || info.ScreenH < 0 {
		t.Fatalf("negative screen size: %+v", info)
	}
	if info.ScreenW > 0 && !info.Supported {
		t.Fatal("Supported=false despite a known display size")
	}
	if !info.Enabled {
		t.Fatal("expected Enabled=true by default in Settings()")
	}
}

func TestEnabledToggle(t *testing.T) {
	m := NewManager()
	if !m.IsEnabled() {
		t.Fatal("NewManager should default to Enabled=true")
	}
	m.SetEnabled(false)
	if m.IsEnabled() {
		t.Fatal("expected IsEnabled=false after SetEnabled(false)")
	}
	if m.Settings().Enabled {
		t.Fatal("expected Settings().Enabled=false")
	}

	// Disabled manager must block action methods with ErrDisabled before posting any OS events.
	if err := m.Click(ClickSpec{X: 10, Y: 10, Button: "left"}); !errors.Is(err, ErrDisabled) {
		t.Errorf("Click when disabled = %v, want ErrDisabled", err)
	}
	if err := m.MoveCursor(10, 10); !errors.Is(err, ErrDisabled) {
		t.Errorf("MoveCursor when disabled = %v, want ErrDisabled", err)
	}
	if err := m.Drag(10, 10, 20, 20); !errors.Is(err, ErrDisabled) {
		t.Errorf("Drag when disabled = %v, want ErrDisabled", err)
	}
	if err := m.Scroll(ScrollSpec{X: 10, Y: 10, Direction: "down", Amount: 3}); !errors.Is(err, ErrDisabled) {
		t.Errorf("Scroll when disabled = %v, want ErrDisabled", err)
	}
	if err := m.TypeText("hello"); !errors.Is(err, ErrDisabled) {
		t.Errorf("TypeText when disabled = %v, want ErrDisabled", err)
	}
	if err := m.Key("Return"); !errors.Is(err, ErrDisabled) {
		t.Errorf("Key when disabled = %v, want ErrDisabled", err)
	}
	if _, _, _, err := m.Screenshot(t.TempDir(), Region{}); !errors.Is(err, ErrDisabled) {
		t.Errorf("Screenshot when disabled = %v, want ErrDisabled", err)
	}
	if _, _, err := m.ScreenshotBase64(context.Background()); !errors.Is(err, ErrDisabled) {
		t.Errorf("ScreenshotBase64 when disabled = %v, want ErrDisabled", err)
	}

	m.SetEnabled(true)
	if !m.IsEnabled() {
		t.Fatal("expected IsEnabled=true after SetEnabled(true)")
	}

	var nilMgr *Manager
	if nilMgr.IsEnabled() {
		t.Fatal("nil Manager should report IsEnabled=false")
	}
}

func TestIsPointInSelfWindow(t *testing.T) {
	const selfPID = 4242
	windows := []WindowInfo{
		{Title: "Other", App: "Safari", PID: 1001, X: 0, Y: 0, Width: 800, Height: 600},
		{Title: "ForgeADE", App: "forge-ade", PID: selfPID, X: 100, Y: 100, Width: 400, Height: 300},
	}

	if !IsPointInSelfWindow(250, 250, selfPID, windows) {
		t.Error("point inside self window should be blocked")
	}
	if !IsPointInSelfWindow(100, 100, selfPID, windows) {
		t.Error("point on self window top-left edge should be blocked")
	}
	if !IsPointInSelfWindow(500, 400, selfPID, windows) {
		t.Error("point on self window bottom-right edge should be blocked")
	}
	if IsPointInSelfWindow(50, 50, selfPID, windows) {
		t.Error("point inside other app window only should not be blocked")
	}
	if IsPointInSelfWindow(600, 500, selfPID, windows) {
		t.Error("point outside self window should not be blocked")
	}
	if IsPointInSelfWindow(250, 250, 0, windows) {
		t.Error("invalid selfPID=0 should not match")
	}
}

func TestValidatePointAndDrag(t *testing.T) {
	if err := ValidatePoint(0, 0); err != nil {
		t.Errorf("ValidatePoint(0, 0) failed: %v", err)
	}
	if err := ValidatePoint(-1, 5); err == nil {
		t.Error("ValidatePoint accepted negative x")
	}
	if err := ValidatePoint(5, -1); err == nil {
		t.Error("ValidatePoint accepted negative y")
	}

	if err := ValidateDrag(0, 0, 100, 200); err != nil {
		t.Errorf("ValidateDrag valid failed: %v", err)
	}
	if err := ValidateDrag(-1, 0, 100, 200); err == nil {
		t.Error("ValidateDrag accepted negative x1")
	}
	if err := ValidateDrag(0, 0, 100, -5); err == nil {
		t.Error("ValidateDrag accepted negative y2")
	}
}
