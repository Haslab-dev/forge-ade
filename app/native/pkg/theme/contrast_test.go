package theme

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func relLuminance(c ui.Color) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255.0
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

// ContrastRatio computes the WCAG 2.x contrast ratio between two opaque colors.
func ContrastRatio(fg, bg ui.Color) float64 {
	l1 := relLuminance(fg)
	l2 := relLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func TestGraphiteContrastAA(t *testing.T) {
	check := func(name string, fg, bg ui.Color, minRatio float64) {
		t.Helper()
		if got := ContrastRatio(fg, bg); got < minRatio {
			t.Errorf("%s contrast ratio %.2f < %.2f (fg=%+v bg=%+v)", name, got, minRatio, fg, bg)
		}
	}

	dark := BasePaletteColors(ThemePaletteObsidian, true)
	check("dark text/canvas", dark.Text, dark.Canvas, 7.0)
	check("dark textMuted/canvas", dark.TextMuted, dark.Canvas, 4.5)
	check("dark accentFg/accent", dark.AccentForeground, dark.Accent, 7.0)
	check("dark successFg/canvas", dark.SuccessForeground, dark.Canvas, 4.5)
	check("dark warningFg/canvas", dark.WarningForeground, dark.Canvas, 4.5)
	check("dark errorFg/canvas", dark.ErrorForeground, dark.Canvas, 4.5)
	check("dark sidebarFg/sidebar", dark.SidebarForeground, dark.Sidebar, 7.0)

	light := BasePaletteColors(ThemePaletteObsidian, false)
	check("light text/canvas", light.Text, light.Canvas, 7.0)
	check("light textMuted/canvas", light.TextMuted, light.Canvas, 4.5)
	check("light accentFg/accent", light.AccentForeground, light.Accent, 7.0)
	check("light successFg/canvas", light.SuccessForeground, light.Canvas, 4.5)
	check("light warningFg/canvas", light.WarningForeground, light.Canvas, 4.5)
	check("light errorFg/canvas", light.ErrorForeground, light.Canvas, 4.5)
	check("light sidebarFg/sidebar", light.SidebarForeground, light.Sidebar, 7.0)
}
