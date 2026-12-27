package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// KitModalOpts configures a standardized ForgeADE modal dialog.
type KitModalOpts struct {
	Key           string
	Title         string
	Subtitle      string
	Icon          *ui.SVG
	Width         float32 // desired width; clamped to viewport width - 48
	MaxHeight     float32 // desired max height; clamped to viewport height - 64
	HeaderActions func()  // optional trailing header controls placed left of Close
	Footer        func()  // optional pinned footer row
}

// renderKitModal renders a unified modal dialog with guaranteed Escape and
// click-outside dismissal, responsive viewport clamping, a standardized 48px
// header with a >=28x28 close button, semantic BorderStrong & ShadowLg, and a
// scrollable body.
func (a *AppUI) renderKitModal(c *ui.Context, open *bool, opts KitModalOpts, body func()) {
	if open == nil || !*open {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		*open = false
		return
	}

	w := opts.Width
	if w <= 0 {
		w = 480
	}
	maxH := opts.MaxHeight
	if maxH <= 0 {
		maxH = 560
	}
	if winW, winH := c.Size(); winW > 0 && winH > 0 {
		if availW := winW - 48; availW > 280 && w > availW {
			w = availW
		}
		if availH := winH - 64; availH > 220 && maxH > availH {
			maxH = availH
		}
	}

	a.modal(c, open, func() {
		card := ui.Column(c.Key(opts.Key)).Width(w).MaxHeight(maxH).
			Radius(theme.RadiusModal).Background(modalOpaqueSurface(tc)).
			BorderWidth(theme.BorderHairline).BorderColor(tc.BorderStrong).
			Shadow(0, 24, 64, -20, tc.ShadowLg).Clip()
		card.Children(func() {
			// Standardized 48px Modal Header
			ui.Row(c.Key(opts.Key+"-hdr")).MinHeight(48).Padding(10, 16).Gap(10).
				AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
				if opts.Icon != nil {
					ui.Icon(c, opts.Icon).Width(16).Height(16).TextColor(tc.Accent).Shrink(0)
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, opts.Title).FontSize(14).FontWeight(600).TextColor(tc.Text).SingleLine()
					if opts.Subtitle != "" {
						ui.Text(c, opts.Subtitle).FontSize(11.5).TextColor(tc.TextMuted).SingleLine()
					}
				})
				if opts.HeaderActions != nil {
					opts.HeaderActions()
				}
				closeBtn := KitIconButton(c, tc, opts.Key+"-close", icons.TablerX, "Close (Esc)", false)
				if closeBtn.Clicked() {
					*open = false
				}
			})

			// Scrollable Body
			ui.Scroll(c.Key(opts.Key + "-scroll")).Grow(1).FillWidth().Children(func() {
				if body != nil {
					body()
				}
			})

			// Optional Pinned Footer
			if opts.Footer != nil {
				ui.Row(c.Key(opts.Key+"-footer")).Padding(10, 16).Gap(8).
					AlignItems(ui.Center).Justify(ui.End).
					BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).
					Background(tc.PaneSubtle).Children(opts.Footer)
			}
		})
	})
}

// renderKitPopover renders a floating popover anchored at (left, top) with a
// transparent click-outside scrim and Escape dismissal.
func (a *AppUI) renderKitPopover(c *ui.Context, open *bool, key string, left, top, width, maxHeight float32, body func()) {
	if open == nil || !*open {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		*open = false
		return
	}
	if winW, winH := c.Size(); winW > 0 && winH > 0 {
		if left+width > winW-12 {
			left = max(12, winW-width-12)
		}
		if maxHeight > 0 && top+maxHeight > winH-12 {
			top = max(12, winH-maxHeight-12)
		}
	}

	scrim := ui.Box(c.Key(key + "-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		ZIndex(40).Background(tc.Canvas.Alpha(0))
	if scrim.Clicked() {
		*open = false
		return
	}

	pop := ui.Column(c.Key(key)).Absolute().Left(left).Top(top).Width(width).
		ZIndex(41).Radius(theme.RadiusPopover).Background(tc.Elevated).
		BorderWidth(theme.BorderHairline).BorderColor(tc.BorderStrong).
		Shadow(0, 12, 32, 0, tc.ShadowMd).Clip()
	if maxHeight > 0 {
		pop.MaxHeight(maxHeight)
	}
	pop.Children(body)
}
