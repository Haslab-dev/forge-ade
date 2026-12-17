package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/paint"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

func (a *AppUI) activePaintCanvas() *paint.Canvas {
	if a.Engine != nil && a.Engine.PaintMgr != nil {
		return a.Engine.PaintMgr.Active()
	}
	return nil
}

func (a *AppUI) getPaintPreviewImage(canvas *paint.Canvas) ui.ImageSource {
	if canvas == nil {
		return nil
	}
	ver := canvas.GetVersion()
	if a.paintCachedImg != nil && a.paintCachedVersion == ver && a.paintCachedBg == a.paintTransparentBg {
		return a.paintCachedImg
	}

	var comp *image.NRGBA
	if a.paintTransparentBg {
		comp = compositeOverCheckerboard(canvas.Composite(), 16)
	} else {
		comp = canvas.CompositeWithBg(canvas.BgColor)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, comp); err != nil {
		return a.paintCachedImg
	}
	src, err := ui.DecodeBitmap(buf.Bytes())
	if err != nil {
		return a.paintCachedImg
	}
	a.paintCachedImg = src
	a.paintCachedVersion = ver
	a.paintCachedBg = a.paintTransparentBg
	return src
}

func compositeOverCheckerboard(fg *image.NRGBA, cell int) *image.NRGBA {
	b := fg.Bounds()
	out := image.NewNRGBA(b)
	c1 := color.NRGBA{R: 232, G: 234, B: 238, A: 255}
	c2 := color.NRGBA{R: 206, G: 210, B: 218, A: 255}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			bg := c1
			if ((x/cell)+(y/cell))%2 == 1 {
				bg = c2
			}
			off := fg.PixOffset(x, y)
			sa := float64(fg.Pix[off+3]) / 255.0
			inv := 1.0 - sa
			outOff := out.PixOffset(x, y)
			out.Pix[outOff] = uint8(float64(fg.Pix[off])*sa + float64(bg.R)*inv + 0.5)
			out.Pix[outOff+1] = uint8(float64(fg.Pix[off+1])*sa + float64(bg.G)*inv + 0.5)
			out.Pix[outOff+2] = uint8(float64(fg.Pix[off+2])*sa + float64(bg.B)*inv + 0.5)
			out.Pix[outOff+3] = 255
		}
	}
	return out
}

// renderStudioPaintViewer renders the Clip Studio Paint-inspired layered canvas,
// toolbar, layer stack panel, and PNG/JPEG export controls.
func (a *AppUI) renderStudioPaintViewer(c *ui.Context, tc theme.ThemeColors, project *corestudio.StudioProject) {
	canvas := a.activePaintCanvas()

	ui.Column(c.Key("studio-paint-root")).Grow(1).FillHeight().Radius(12).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8)).Clip().Children(func() {

		// ── Top Paint Toolbar ──
		ui.Row(c.Key("studio-paint-toolbar")).Height(44).Padding(0, 12).Gap(8).
			AlignItems(ui.Center).Background(tc.Surface).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {

			ui.Icon(c, icons.TablerBrush).Width(15).Height(15).TextColor(tc.Accent)
			ui.Text(c, "Paint Studio").FontSize(13).FontWeight(600).TextColor(tc.Text)
			if canvas != nil {
				ui.Text(c, fmt.Sprintf("%d×%d", canvas.Width, canvas.Height)).
					FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
			}

			ui.Box(c).Grow(1)

			paintBtn := func(key, label string, active bool, icon *ui.SVG, onClick func()) {
				btn := ui.Row(c.Key(key)).Height(26).Padding(0, 8).Gap(4).Radius(6).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
				if active {
					btn.Background(tc.Accent.Alpha(0.16)).BorderColor(tc.Accent.Alpha(0.6))
				} else {
					btn.Background(tc.ToolbarControl).BorderColor(tc.ToolbarBorder)
					if btn.Hovered() {
						btn.Background(tc.ToolbarControlHover)
					}
				}
				btn.Children(func() {
					if icon != nil {
						col := tc.IconMuted
						if active {
							col = tc.Accent
						}
						ui.Icon(c, icon).Width(12).Height(12).TextColor(col)
					}
					if label != "" {
						col := tc.TextMuted
						if active {
							col = tc.Text
						}
						ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(col)
					}
				})
				if btn.Clicked() && onClick != nil {
					onClick()
				}
			}

			paintBtn("paint-undo", "Undo", false, nil, func() {
				if canvas != nil {
					canvas.Undo()
				}
			})
			paintBtn("paint-redo", "Redo", false, nil, func() {
				if canvas != nil {
					canvas.Redo()
				}
			})
			paintBtn("paint-alpha-bg", "Alpha BG", a.paintTransparentBg, icons.TablerPalette, func() {
				a.paintTransparentBg = !a.paintTransparentBg
			})
			paintBtn("paint-clear", "Clear Layer", false, icons.TablerEraser, func() {
				if canvas != nil {
					_ = canvas.ClearLayer("")
				}
			})
			paintBtn("paint-reset-viewer", "Reset Viewer", false, icons.TablerX, func() {
				a.clearStudioSpace(c)
			})

			ui.Box(c).Size(1, 16).Background(tc.Border)

			// Export PNG
			pngBtn := ui.Row(c.Key("paint-export-png")).Height(26).Padding(0, 10).Gap(4).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
			pngBtn.Children(func() {
				ui.Icon(c, icons.TablerDownload).Width(12).Height(12).TextColor(tc.AccentForeground)
				ui.Text(c, "PNG").FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
			})
			if pngBtn.Hovered() {
				pngBtn.Background(tc.Accent.Alpha(0.9))
			}
			if pngBtn.Clicked() {
				go a.studioExportPaintFile(canvas, project, "png")
			}

			// Export JPEG
			jpgBtn := ui.Row(c.Key("paint-export-jpg")).Height(26).Padding(0, 10).Gap(4).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.ToolbarControl).
				BorderWidth(1).BorderColor(tc.ToolbarBorder)
			jpgBtn.Children(func() {
				ui.Icon(c, icons.TablerDownload).Width(12).Height(12).TextColor(tc.IconMuted)
				ui.Text(c, "JPEG").FontSize(11).FontWeight(600).TextColor(tc.Text)
			})
			if jpgBtn.Hovered() {
				jpgBtn.Background(tc.ToolbarControlHover)
			}
			if jpgBtn.Clicked() {
				go a.studioExportPaintFile(canvas, project, "jpeg")
			}
		})

		// ── Main Split: Center Canvas + Right Layer Inspector ──
		ui.Row(c.Key("studio-paint-body")).Grow(1).FillHeight().Children(func() {

			// Center Canvas Viewport
			ui.Column(c.Key("studio-paint-viewport")).Grow(1).FillHeight().
				Background(tc.Canvas).Padding(16).AlignItems(ui.Center).Justify(ui.Center).Children(func() {

				img := a.getPaintPreviewImage(canvas)
				if img != nil {
					ui.Column(c.Key("studio-paint-frame")).Grow(1).FillWidth().Radius(8).
						BorderWidth(1).BorderColor(tc.Border).Clip().
						AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Image(c, img).Fit(ui.Contain).Grow(1)
					})
				} else {
					ui.Text(c, "Ask the Studio Agent on the left to draw an anime character, prop, or illustration.").
						FontSize(12).TextColor(tc.TextMuted)
				}
			})

			// Right Layer Panel (Clip Studio Paint style)
			a.renderStudioPaintLayersPanel(c, tc, canvas)
		})
	})
}

func (a *AppUI) renderStudioPaintLayersPanel(c *ui.Context, tc theme.ThemeColors, canvas *paint.Canvas) {
	ui.Column(c.Key("studio-paint-layers")).Width(230).FillHeight().
		Background(tc.Surface).BorderWidth(0, 0, 0, 1).BorderColor(tc.Border).Children(func() {

		// Layer Header
		ui.Row(c.Key("paint-layers-header")).Height(36).Padding(0, 10).Gap(6).
			AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
			ui.Text(c, "Layers").FontSize(12).FontWeight(600).TextColor(tc.Text)
			ui.Box(c).Grow(1)

			addBtn := ui.Row(c.Key("paint-layer-add")).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.ToolbarBorder)
			addBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.Text)
			})
			if addBtn.Clicked() && canvas != nil {
				canvas.AddLayer("", paint.BlendNormal, 1.0, false)
			}

			delBtn := ui.Row(c.Key("paint-layer-del")).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.ToolbarBorder)
			delBtn.Children(func() {
				ui.Icon(c, icons.TablerTrash).Width(12).Height(12).TextColor(tc.IconMuted)
			})
			if delBtn.Clicked() && canvas != nil {
				_ = canvas.DeleteLayer(canvas.ActiveLayerID)
			}
		})

		if canvas == nil {
			return
		}
		layers := canvas.ListLayers()
		var activeLayer *paint.LayerInfo

		// Active Layer Properties Strip
		for i := range layers {
			if layers[i].Active {
				activeLayer = &layers[i]
				break
			}
		}
		if activeLayer != nil {
			ui.Column(c.Key("paint-layer-props")).Padding(8, 10).Gap(6).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {

				ui.Row(c.Key("paint-layer-prop-row")).Gap(6).AlignItems(ui.Center).Children(func() {
					// Blend mode cycle button
					bmBtn := ui.Row(c.Key("paint-layer-blend")).Height(22).Padding(0, 8).Radius(4).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.ToolbarBorder)
					bmBtn.Children(func() {
						ui.Text(c, string(activeLayer.BlendMode)).FontSize(10).FontWeight(600).TextColor(tc.Text)
					})
					if bmBtn.Clicked() {
						next := nextPaintBlendMode(activeLayer.BlendMode)
						_ = canvas.SetLayerProps(activeLayer.ID, nil, nil, &next, nil, nil)
					}

					// Clip to below toggle
					clipBtn := ui.Row(c.Key("paint-layer-clip")).Height(22).Padding(0, 8).Radius(4).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
					if activeLayer.ClipToBelow {
						clipBtn.Background(tc.Accent.Alpha(0.18)).BorderColor(tc.Accent)
					} else {
						clipBtn.Background(tc.ToolbarControl).BorderColor(tc.ToolbarBorder)
					}
					clipBtn.Children(func() {
						col := tc.TextMuted
						if activeLayer.ClipToBelow {
							col = tc.Accent
						}
						ui.Text(c, "Clip").FontSize(10).FontWeight(600).TextColor(col)
					})
					if clipBtn.Clicked() {
						nextClip := !activeLayer.ClipToBelow
						_ = canvas.SetLayerProps(activeLayer.ID, nil, nil, nil, &nextClip, nil)
					}

					// Opacity cycle (100 -> 75 -> 50 -> 25)
					opBtn := ui.Row(c.Key("paint-layer-opacity")).Height(22).Padding(0, 8).Radius(4).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.ToolbarBorder)
					opBtn.Children(func() {
						ui.Text(c, fmt.Sprintf("%d%%", int(activeLayer.Opacity*100+0.5))).
							FontSize(10).FontWeight(500).TextColor(tc.TextMuted)
					})
					if opBtn.Clicked() {
						nextOp := activeLayer.Opacity - 0.25
						if nextOp <= 0.1 {
							nextOp = 1.0
						}
						_ = canvas.SetLayerProps(activeLayer.ID, nil, &nextOp, nil, nil, nil)
					}
				})
			})
		}

		// Layer Stack (top-to-bottom order, matching Clip Studio Paint)
		ui.Scroll(c.Key("paint-layers-scroll")).Grow(1).FillWidth().Padding(6, 6).Children(func() {
			ui.Column(c.Key("paint-layers-list")).Gap(4).FillWidth().Children(func() {
				for i := len(layers) - 1; i >= 0; i-- {
					l := layers[i]
					row := ui.Row(c.Key("paint-layer-"+l.ID)).Height(34).Padding(0, 8).Gap(6).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
					if l.Active {
						row.Background(tc.Accent.Alpha(0.14)).BorderColor(tc.Accent.Alpha(0.5))
					} else {
						row.Background(tc.Canvas.Alpha(0.5)).BorderColor(tc.Border.Alpha(0.5))
						if row.Hovered() {
							row.Background(tc.ToolbarControlHover)
						}
					}
					row.Children(func() {
						eyeBtn := ui.Row(c.Key("paint-eye-"+l.ID)).Size(20, 20).Radius(4).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						eyeBtn.Children(func() {
							if l.Visible {
								ui.Icon(c, icons.TablerEye).Width(12).Height(12).TextColor(tc.Text)
							} else {
								ui.Icon(c, icons.TablerEyeOff).Width(12).Height(12).TextColor(tc.TextMuted)
							}
						})
						if eyeBtn.Clicked() {
							nextVis := !l.Visible
							_ = canvas.SetLayerProps(l.ID, &nextVis, nil, nil, nil, nil)
						}

						if l.ClipToBelow {
							ui.Text(c, "↳").FontSize(11).FontWeight(700).TextColor(tc.Accent)
						}
						ui.Text(c, l.Name).FontSize(11).FontWeight(500).TextColor(tc.Text).Grow(1)
						if l.BlendMode != paint.BlendNormal {
							ui.Text(c, string(l.BlendMode)).FontSize(9).TextColor(tc.TextMuted)
						}
					})
					if row.Clicked() {
						_ = canvas.SelectLayer(l.ID)
					}
				}
			})
		})
	})
}

func nextPaintBlendMode(cur paint.BlendMode) paint.BlendMode {
	order := []paint.BlendMode{
		paint.BlendNormal,
		paint.BlendMultiply,
		paint.BlendScreen,
		paint.BlendOverlay,
		paint.BlendAdd,
	}
	for i, m := range order {
		if m == cur {
			return order[(i+1)%len(order)]
		}
	}
	return paint.BlendNormal
}

func (a *AppUI) studioExportPaintFile(canvas *paint.Canvas, project *corestudio.StudioProject, format string) {
	if canvas == nil {
		return
	}
	home, _ := os.UserHomeDir()
	ext := ".png"
	title := "Export Paint Canvas as PNG"
	btn := "Export PNG"
	if format == "jpeg" {
		ext = ".jpg"
		title = "Export Paint Canvas as JPEG"
		btn = "Export JPEG"
	}
	stem := studioSafeStem(project, "artwork")
	defaultPath := filepath.Join(home, "Downloads", stem+ext)
	destPath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.Window,
		Title:       title,
		DefaultPath: defaultPath,
		ButtonLabel: btn,
	})
	if err != nil || destPath == "" {
		return
	}
	lower := strings.ToLower(destPath)
	if format == "jpeg" {
		if !strings.HasSuffix(lower, ".jpg") && !strings.HasSuffix(lower, ".jpeg") {
			destPath += ".jpg"
		}
		err = canvas.ExportJPEG(destPath, 92, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	} else {
		if !strings.HasSuffix(lower, ".png") {
			destPath += ".png"
		}
		err = canvas.ExportPNG(destPath)
	}
	if err != nil {
		a.runOnUI(func() {
			a.queueToast(ui.Toast{Title: "Export Failed", Description: err.Error(), Type: "error"})
			a.invalidateUI()
		})
		return
	}
	mygo.Shell.ShowItemInFolder(destPath)
	a.runOnUI(func() {
		a.queueToast(ui.Toast{Title: "Exported " + strings.ToUpper(format), Description: filepath.Base(destPath), Type: "success"})
		a.invalidateUI()
	})
}
