package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderStudioPaintDock renders CR-S07 floating vertical 44px translucent micro tool dock
// on the left edge of the Paint canvas viewport:
// Brush (B), Airbrush (A), Eraser (E), Fill (G), Eyedropper (I), Lasso (L), Color Wheel Swatch.
func (a *AppUI) renderStudioPaintDock(c *ui.Context, tc theme.ThemeColors) {
	st := a.studioState()

	ui.Column(c.Key("studio-paint-dock")).Absolute().Left(14).Top(18).Width(44).
		Padding(6, 0).Gap(4).Radius(12).AlignItems(ui.Center).
		Background(tc.HudBg).BorderWidth(1).BorderColor(tc.Border).Children(func() {

		toolBtn := func(tool StudioPaintTool, ic *ui.SVG, tip string) {
			active := st.ActiveTool == tool
			b := ui.Box(c.Key("paint-tool-"+string(tool))).Size(32, 32).Radius(8).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
			if active {
				b.Background(tc.RunningBg).BorderWidth(1).BorderColor(tc.Running.Alpha(0.6))
			} else if b.Hovered() {
				b.Background(tc.Hover)
			}
			b.Children(func() {
				col := tc.TextMuted
				if active {
					col = tc.Running
				}
				ui.Icon(c, ic).Width(15).Height(15).TextColor(col)
			})
			if b.Clicked() {
				st.ActiveTool = tool
				st.ShowColorPopover = false
			}
		}

		toolBtn(PaintToolBrush, icons.TablerBrush, "Brush (B)")
		toolBtn(PaintToolAirbrush, icons.TablerSparkles, "Airbrush (A)")
		toolBtn(PaintToolEraser, icons.TablerEraser, "Eraser (E)")
		toolBtn(PaintToolFill, icons.TablerPalette, "Fill / Bucket (G)")
		toolBtn(PaintToolEyedropper, icons.TablerPencil, "Eyedropper (I)")
		toolBtn(PaintToolLasso, icons.TablerSquare, "Selection / Lasso (L)")

		ui.Box(c).Width(24).Height(1).Background(tc.BorderSubtle).Margin(2, 0)

		// Active Color Swatch button
		curHex := st.PaintColorHex
		if curHex == "" {
			curHex = "#38BDF8"
		}
		swatch := ui.Box(c.Key("paint-color-swatch")).Size(26, 26).Radius(13).
			Background(ui.Hex(curHex)).BorderWidth(2).BorderColor(tc.Text.Alpha(0.85)).
			Cursor(ui.CursorPointer).Tooltip("Color Swatch & Palette (" + curHex + ")")
		if swatch.Clicked() {
			st.ShowColorPopover = !st.ShowColorPopover
		}
	})

	// Floating Color Picker Popover
	if st.ShowColorPopover {
		ui.Column(c.Key("paint-color-popover")).Absolute().Left(66).Top(180).Width(210).
			Padding(12).Gap(10).Radius(10).Background(tc.Elevated).
			BorderWidth(1).BorderColor(tc.Border).Children(func() {

			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Color Palette").FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1)
				if IconButton(c, tc, icons.TablerX, 12).Clicked() {
					st.ShowColorPopover = false
				}
			})

			// Quick swatches grid
			ui.Row(c).Wrap().Gap(6).Children(func() {
				palette := []string{
					"#F8FAFC", "#CBD5E1", "#64748B", "#0F172A",
					"#38BDF8", "#0284C7", "#6366F1", "#A78BFA",
					"#F43F5E", "#FB7185", "#F59E0B", "#FB923C",
					"#22C55E", "#10B981", "#14B8A6", "#FDE047",
				}
				for _, hx := range palette {
					h := hx
					sw := ui.Box(c.Key("sw-"+h)).Size(20, 20).Radius(5).Background(ui.Hex(h)).
						BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
					if st.PaintColorHex == h {
						sw.BorderWidth(2).BorderColor(tc.Running)
					}
					if sw.Clicked() {
						st.PaintColorHex = h
						recordRecentSwatch(st, h)
					}
				}
			})

			// Hex input
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Hex").FontSize(10.5).TextColor(tc.TextMuted)
				ui.TextInput(c.Key("paint-color-hex-input"), &st.PaintColorHex).Grow(1).FontSize(11)
			})
		})
	}
}

func recordRecentSwatch(st *StudioState, hex string) {
	for _, s := range st.RecentSwatches {
		if s == hex {
			return
		}
	}
	st.RecentSwatches = append([]string{hex}, st.RecentSwatches...)
	if len(st.RecentSwatches) > 12 {
		st.RecentSwatches = st.RecentSwatches[:12]
	}
}
