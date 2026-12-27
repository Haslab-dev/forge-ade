package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestDesignSystemStaticGuard enforces ForgeADE's semantic design system rules
// across all non-test Go files in app/native/pkg/ui:
//  1. Zero hardcoded hex/RGB/RGBA color literals (must use theme.ThemeColors tokens)
//  2. Zero raw .Font("monospace") / .Font("Geist Mono") calls (must use theme.FontMono)
//  3. Zero pixel-sized LineHeight(>=10) calls (MyGo LineHeight is a multiplier, e.g. 1.45)
func TestDesignSystemStaticGuard(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob ui files: %v", err)
	}

	rawColorRe := regexp.MustCompile(`ui\.(Hex\("#|RGB\(|RGBA\()`)
	rawMonoRe := regexp.MustCompile(`\.Font\("(monospace|Geist Mono)"\)`)
	pixelLHRe := regexp.MustCompile(`\.LineHeight\(([1-9][0-9]+(\.[0-9]+)?)\)`)

	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		lines := strings.Split(string(raw), "\n")
		for idx, line := range lines {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "//") {
				continue
			}
			if rawColorRe.MatchString(line) {
				t.Errorf("%s:%d: hardcoded color literal found (use theme.ThemeColors token): %s", f, idx+1, trim)
			}
			if rawMonoRe.MatchString(line) {
				t.Errorf("%s:%d: raw monospace font string found (use theme.FontMono): %s", f, idx+1, trim)
			}
			if pixelLHRe.MatchString(line) {
				t.Errorf("%s:%d: pixel-like LineHeight multiplier found (use theme.LineHeight*): %s", f, idx+1, trim)
			}
		}
	}
}
