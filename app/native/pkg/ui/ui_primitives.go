package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// Shared monochrome UI primitives for ForgeADE's native interface:
// capsule pill tabs (h28 r999), rounded search pills (h32 r16), monochrome
// primary CTAs (Shrink(0) + SingleLine()), and shape+color status glyphs.

// zPrimaryCTA renders a monochrome primary action pill.
// Primary button variant (#ebebeb/#171717 dark, #111113/#ffffff light).
func zPrimaryCTA(c *ui.Context, tc theme.ThemeColors, key string, icon *ui.SVG, label string) ui.Element {
	btn := ui.Row(c.Key(key)).Height(30).Radius(999).Padding(0, 13).Gap(5).
		Shrink(0).AlignItems(ui.Center).Justify(ui.Center).
		Background(tc.Accent).Cursor(ui.CursorPointer)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Width(12).Height(12).TextColor(tc.AccentForeground).Shrink(0)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground).SingleLine()
	})
	if btn.Hovered() {
		btn.Opacity(0.9)
	}
	return btn
}

// zSecondaryCTA renders a quiet translucent secondary pill button matching
// Secondary/Glass pill variant.
func zSecondaryCTA(c *ui.Context, tc theme.ThemeColors, key string, icon *ui.SVG, label string) ui.Element {
	btn := ui.Row(c.Key(key)).Height(30).Radius(999).Padding(0, 12).Gap(5).
		Shrink(0).AlignItems(ui.Center).Justify(ui.Center).
		Background(tc.ToolbarControl).Cursor(ui.CursorPointer)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Width(12).Height(12).TextColor(tc.IconMuted).Shrink(0)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(tc.Text).SingleLine()
	})
	if btn.Hovered() {
		btn.Background(tc.ToolbarControlHover)
	}
	return btn
}

// zCircleIconBtn renders a 28×28 circular ghost/fill icon button (e.g. close,
// overflow ···, refresh).
func zCircleIconBtn(c *ui.Context, tc theme.ThemeColors, key string, icon *ui.SVG, size float32, tooltip string) ui.Element {
	btn := ui.Row(c.Key(key)).Size(28, 28).Radius(999).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
		Background(tc.ToolbarControl)
	if tooltip != "" {
		btn.Tooltip(tooltip)
	}
	btn.Children(func() {
		ui.Icon(c, icon).Width(size).Height(size).TextColor(tc.IconMuted)
	})
	if btn.Hovered() {
		btn.Background(tc.ToolbarControlHover)
	}
	return btn
}

// zSectionEyebrow renders a quiet uppercase sidebar micro-header
// (10.5px semibold, letter-spacing 0.6).
func zSectionEyebrow(c *ui.Context, tc theme.ThemeColors, label string) {
	ui.Text(c, label).FontSize(10.5).FontWeight(600).
		TextColor(tc.SidebarMutedForeground).LetterSpacing(0.6).SingleLine()
}

// zStatusGlyph renders a distinct shape + color status cue so state
// is never distinguished by hue alone).
func zStatusGlyph(c *ui.Context, tc theme.ThemeColors, status string) {
	switch status {
	case "running", "working", "streaming":
		ui.Spinner(c).Size(11, 11).Label("").Shrink(0)
	case "awaiting-approval", "waiting", "waiting_permission":
		ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warning).Shrink(0)
	case "completed", "complete", "done":
		ui.Icon(c, icons.TablerCheck).Width(11).Height(11).TextColor(tc.Success).Shrink(0)
	case "error", "failed":
		ui.Icon(c, icons.TablerX).Width(11).Height(11).TextColor(tc.Error).Shrink(0)
	default:
		ui.Box(c).Size(6, 6).Radius(3).Background(tc.SidebarMutedForeground.Alpha(0.5)).Shrink(0)
	}
}

// zSearchPill renders a rounded search field container (h30 r16).
func zSearchPill(c *ui.Context, tc theme.ThemeColors, key string, query *string, placeholder string) ui.Element {
	row := ui.Row(c.Key(key)).Height(30).Radius(16).Padding(0, 11).Gap(7).
		AlignItems(ui.Center).Background(tc.ToolbarControl).
		BorderWidth(1).BorderColor(tc.Border)
	row.Children(func() {
		ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.IconMuted).Shrink(0)
		ui.TextInputBase(c, query).Placeholder(placeholder).Grow(1)
	})
	return row
}

// zSegmentedItem renders one option inside a pill segmented control track.
func zSegmentedItem(c *ui.Context, tc theme.ThemeColors, key, label string, active bool) ui.Element {
	btn := ui.Row(c.Key(key)).Height(24).Radius(999).Padding(0, 9).Gap(4).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	txtCol, weight := tc.TextMuted, 500
	if active {
		btn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Input)
		txtCol, weight = tc.Text, 600
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(weight).TextColor(txtCol).SingleLine()
	})
	return btn
}

// zContextRing renders a compact context window meter: hidden when window is
// unknown (<=0), muted below 75%, warning 75..89%, danger >=90%, with a hover
// tooltip reporting exact tokens used and remaining.
func zContextRing(c *ui.Context, tc theme.ThemeColors, used, window int) ui.Element {
	if window <= 0 {
		return ui.Box(c).Size(0, 0)
	}
	pct := (used * 100) / window
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	ringCol := tc.IconMuted
	switch {
	case pct >= 90:
		ringCol = tc.Error
	case pct >= 75:
		ringCol = tc.Warning
	}
	rem := window - used
	if rem < 0 {
		rem = 0
	}
	tip := fmt.Sprintf("Context window · %s / %s tokens (%s remaining)", formatThousands(used), formatThousands(window), formatThousands(rem))
	pill := ui.Row(c.Key("z-ctx-ring")).Height(20).Padding(0, 7).Gap(5).Radius(999).
		AlignItems(ui.Center).Background(tc.ToolbarControl).Tooltip(tip)
	pill.Children(func() {
		ui.Box(c).Size(8, 8).Radius(4).BorderWidth(1.5).BorderColor(ringCol)
		ui.Text(c, fmt.Sprintf("%d%%", pct)).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
	})
	return pill
}

func formatThousands(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if len(s) > rem {
			out = append(out, ',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, ',')
		}
	}
	return string(out)
}
