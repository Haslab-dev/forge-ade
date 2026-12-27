package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// KitButtonStyle selects the semantic emphasis of a Crisp Rounded button
// (standardized on 6-8px radius across ForgeADE).
type KitButtonStyle uint8

const (
	KitBtnPrimary KitButtonStyle = iota
	KitBtnSecondary
	KitBtnGhost
	KitBtnDanger
)

// KitButtonOpts configures a standardized ForgeADE UI Kit button.
type KitButtonOpts struct {
	Key      string
	Label    string
	Icon     *ui.SVG
	Style    KitButtonStyle
	Compact  bool // 28px height instead of 30px
	Disabled bool
	Tooltip  string
}

// KitButton renders a standardized Crisp Rounded (Radius 6px) button with
// semantic tokens, hover feedback, pointer cursor, and >=28px hit target.
func KitButton(c *ui.Context, tc theme.ThemeColors, opts KitButtonOpts) ui.Element {
	h := float32(30)
	padX := float32(12)
	fontSize := float32(12)
	iconSize := float32(13)
	if opts.Compact {
		h = theme.HitTargetMin
		padX = 10
		fontSize = 11.5
		iconSize = 12
	}

	var bg, hoverBg, fg, border ui.Color
	hasBorder := false
	switch opts.Style {
	case KitBtnPrimary:
		bg = tc.Accent
		hoverBg = tc.Accent.Alpha(0.88)
		fg = tc.AccentForeground
	case KitBtnSecondary:
		bg = tc.PaneSubtle
		hoverBg = tc.Hover
		fg = tc.Text
		border = tc.Border
		hasBorder = true
	case KitBtnDanger:
		bg = tc.DangerBg
		hoverBg = tc.Danger.Alpha(0.22)
		fg = tc.Danger
		border = tc.Danger.Alpha(0.35)
		hasBorder = true
	default: // KitBtnGhost
		bg = tc.Canvas.Alpha(0)
		hoverBg = tc.Hover
		fg = tc.TextMuted
	}

	el := ui.Row(c.Key(opts.Key)).Height(h).Padding(0, padX).Gap(6).
		Radius(theme.RadiusButton).AlignItems(ui.Center).Justify(ui.Center).
		Background(bg).Shrink(0)
	if hasBorder {
		el.BorderWidth(theme.BorderHairline).BorderColor(border)
	}
	if opts.Tooltip != "" {
		el.Tooltip(opts.Tooltip)
	}
	if opts.Disabled {
		fg = tc.TextMuted.Alpha(0.6)
		el.Opacity(0.55)
	} else {
		el.Cursor(ui.CursorPointer)
		if el.Hovered() {
			el.Background(hoverBg)
			if opts.Style == KitBtnSecondary {
				el.BorderColor(tc.BorderStrong)
			}
			if opts.Style == KitBtnGhost {
				fg = tc.Text
			}
		}
	}

	el.Children(func() {
		if opts.Icon != nil {
			ui.Icon(c, opts.Icon).Width(iconSize).Height(iconSize).TextColor(fg)
		}
		if opts.Label != "" {
			ui.Text(c, opts.Label).FontSize(fontSize).FontWeight(600).TextColor(fg).SingleLine()
		}
	})
	return el
}

// KitIconButton renders a >=28x28 Crisp Rounded (Radius 6px) icon button
// with guaranteed hover feedback and pointer cursor.
func KitIconButton(c *ui.Context, tc theme.ThemeColors, key string, icon *ui.SVG, tooltip string, active bool) ui.Element {
	el := ui.Row(c.Key(key)).Size(theme.HitTargetMin, theme.HitTargetMin).Radius(theme.RadiusButton).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Shrink(0)
	if tooltip != "" {
		el.Tooltip(tooltip)
	}
	fg := tc.IconMuted
	if active {
		el.Background(tc.Active)
		fg = tc.Text
	} else if el.Hovered() {
		el.Background(tc.Hover)
		fg = tc.Text
	}
	el.Children(func() {
		ui.Icon(c, icon).Width(14).Height(14).TextColor(fg)
	})
	return el
}

// KitDividerH draws a clean 1px horizontal divider using BorderSubtle.
func KitDividerH(c *ui.Context, tc theme.ThemeColors) {
	ui.Box(c).FillWidth().Height(theme.BorderHairline).Background(tc.BorderSubtle)
}

// KitDividerV draws a clean 1px vertical divider using BorderSubtle.
func KitDividerV(c *ui.Context, tc theme.ThemeColors, height float32) {
	ui.Box(c).Width(theme.BorderHairline).Height(height).Background(tc.BorderSubtle)
}

// KitInputBox wraps a text input with standardized Crisp Rounded geometry
// and an explicit FocusInputRing when focused.
func KitInputBox(c *ui.Context, tc theme.ThemeColors, key string, focused bool, body func()) ui.Element {
	borderCol := tc.Border
	bg := tc.PaneSubtle
	if focused {
		borderCol = tc.FocusInputRing
	}
	box := ui.Row(c.Key(key)).Height(32).Padding(0, 10).Gap(6).Radius(theme.RadiusInput).
		AlignItems(ui.Center).Background(bg).BorderWidth(theme.BorderHairline).BorderColor(borderCol)
	if focused {
		box.Shadow(0, 0, 0, 2, tc.FocusInputRing)
	} else if box.Hovered() {
		box.BorderColor(tc.BorderStrong)
	}
	box.Children(body)
	return box
}

// KitEmptyState renders a calm, consistent empty state with icon badge,
// title, and muted description.
func KitEmptyState(c *ui.Context, tc theme.ThemeColors, icon *ui.SVG, title, subtitle string) {
	ui.Column(c).Grow(1).FillWidth().Center().Padding(24).Gap(8).Children(func() {
		if icon != nil {
			ui.Box(c).Size(44, 44).Radius(theme.RadiusLg).
				Background(tc.PaneSubtle).BorderWidth(theme.BorderHairline).BorderColor(tc.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, icon).Width(20).Height(20).TextColor(tc.IconMuted)
			})
		}
		ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(tc.Text)
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(12).TextColor(tc.TextMuted).MaxWidth(340).LineHeight(theme.LineHeightBody)
		}
	})
}
