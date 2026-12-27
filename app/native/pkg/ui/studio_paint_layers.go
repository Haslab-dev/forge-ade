package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/paint"
)

// StudioPaintLayersWidth is the CR-S08 right Layers panel width (256px).
const StudioPaintLayersWidth float32 = 256

// renderStudioPaintLayersPanel renders CR-S08 Live-Thumbnail Layers Panel
// (blend mode, clip mask, opacity, 36×36 checkerboard live thumbnails, eye/lock,
// layer actions menu incl. Clear Layer / Duplicate / Merge Down / Delete)
// and the bottom Brush Dynamics mini-card.
func (a *AppUI) renderStudioPaintLayersPanel(c *ui.Context, tc theme.ThemeColors, canvas *paint.Canvas) {
	st := a.studioState()
	if !st.ShowLayersPanel {
		return
	}

	ui.Column(c.Key("studio-paint-layers")).Width(StudioPaintLayersWidth).FillHeight().Shrink(0).
		Background(tc.Pane).BorderWidth(0, 0, 0, 1).BorderColor(tc.BorderSubtle).Children(func() {

		// ── Header ──
		ui.Row(c.Key("paint-layers-header")).Height(36).Padding(0, 10).Gap(6).
			AlignItems(ui.Center).Background(tc.PaneSubtle).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
			ui.Text(c, "Layers").FontSize(12).FontWeight(600).TextColor(tc.Text)
			ui.Box(c).Grow(1)

			addBtn := IconButton(c, tc, icons.TablerPlus, 14)
			addBtn.Tooltip("New Layer")
			if addBtn.Clicked() && canvas != nil {
				canvas.AddLayer("", paint.BlendNormal, 1.0, false)
			}

			gearBtn := IconButton(c, tc, icons.TablerDots, 14)
			gearBtn.Tooltip("Layer Actions")
			gearBtn.Menu(func(m *ui.Menu) {
				if canvas == nil {
					return
				}
				if m.Item("Duplicate Active Layer").Chosen() {
					_, _ = canvas.DuplicateLayer(canvas.ActiveLayerID)
				}
				if m.Item("Merge Down").Chosen() {
					if err := canvas.MergeDown(canvas.ActiveLayerID); err != nil {
						a.queueToast(ui.Toast{Title: "Merge failed", Description: err.Error(), Type: "error"})
					}
				}
				if m.Item("Clear Active Layer").Chosen() {
					if err := canvas.ClearLayer(canvas.ActiveLayerID); err != nil {
						a.queueToast(ui.Toast{Title: "Clear blocked", Description: err.Error(), Type: "error"})
					}
				}
				m.Separator()
				if m.Item("Delete Active Layer").Danger().Chosen() {
					_ = canvas.DeleteLayer(canvas.ActiveLayerID)
				}
			})
		})

		// ── Quick Blend Bar ──
		var layers []paint.LayerInfo
		var activeLayer *paint.LayerInfo
		if canvas != nil {
			layers = canvas.ListLayers()
			for i := range layers {
				if layers[i].Active {
					activeLayer = &layers[i]
					break
				}
			}
		}

		if activeLayer != nil {
			ui.Row(c.Key("paint-quick-blend-bar")).Height(34).Padding(0, 10).Gap(6).
				AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {

				// Blend mode dropdown
				bmBtn := ui.Row(c.Key("paint-layer-blend")).Height(22).Padding(0, 7).Gap(3).Radius(5).
					Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				bmBtn.Children(func() {
					ui.Text(c, string(activeLayer.BlendMode)).FontSize(10.5).FontWeight(600).TextColor(tc.Text)
					ui.Icon(c, icons.TablerChevronDown).Width(9).Height(9).TextColor(tc.IconMuted)
				})
				bmBtn.Menu(func(m *ui.Menu) {
					for _, bm := range []paint.BlendMode{
						paint.BlendNormal, paint.BlendMultiply, paint.BlendScreen, paint.BlendOverlay, paint.BlendAdd,
					} {
						mode := bm
						if m.Item(string(mode)).Chosen() {
							_ = canvas.SetLayerProps(activeLayer.ID, nil, nil, &mode, nil, nil)
						}
					}
				})

				// Clipping mask toggle
				clipBtn := ui.Row(c.Key("paint-layer-clip")).Height(22).Padding(0, 7).Radius(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
				if activeLayer.ClipToBelow {
					clipBtn.Background(tc.RunningBg).BorderColor(tc.Running.Alpha(0.5))
				} else {
					clipBtn.Background(tc.Elevated).BorderColor(tc.Border)
				}
				clipBtn.Children(func() {
					col := tc.TextMuted
					if activeLayer.ClipToBelow {
						col = tc.Running
					}
					ui.Text(c, "↳ Clip").FontSize(10).FontWeight(600).TextColor(col)
				})
				if clipBtn.Clicked() {
					nextClip := !activeLayer.ClipToBelow
					_ = canvas.SetLayerProps(activeLayer.ID, nil, nil, nil, &nextClip, nil)
				}

				ui.Box(c).Grow(1)

				// Opacity pill
				opVal := activeLayer.Opacity
				opBtn := ui.Row(c.Key("paint-layer-opacity")).Height(22).Padding(0, 7).Radius(5).
					Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Click to cycle opacity")
				opBtn.Children(func() {
					ui.Text(c, fmt.Sprintf("%d%%", int(opVal*100+0.5))).
						FontSize(10).FontWeight(600).TextColor(tc.Text)
				})
				if opBtn.Clicked() {
					nextOp := opVal - 0.25
					if nextOp <= 0.1 {
						nextOp = 1.0
					}
					_ = canvas.SetLayerProps(activeLayer.ID, nil, &nextOp, nil, nil, nil)
				}
			})
		}

		// ── Layer Rows (52px height, 36×36 checkerboard live thumbnails) ──
		ui.Scroll(c.Key("paint-layers-scroll")).Grow(1).FillWidth().Padding(6, 6).Children(func() {
			ui.Column(c.Key("paint-layers-list")).Gap(4).FillWidth().Children(func() {
				for i := len(layers) - 1; i >= 0; i-- {
					l := layers[i]
					row := ui.Row(c.Key("paint-layer-"+l.ID)).Height(52).Padding(0, 8).Gap(8).Radius(8).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
					if l.Active {
						row.Background(tc.RunningBg).BorderColor(tc.Running.Alpha(0.55))
					} else {
						row.Background(tc.PaneSubtle).BorderColor(tc.BorderSubtle)
						if row.Hovered() {
							row.Background(tc.Hover)
						}
					}
					row.Children(func() {
						// Live 36×36 thumbnail on checkerboard
						ui.Box(c).Size(36, 36).Radius(5).Background(tc.StudioMat).
							BorderWidth(1).BorderColor(tc.Border).Clip().Shrink(0).Children(func() {
							if thumb := st.getPaintLayerThumbSrc(canvas, l.ID); thumb != nil {
								ui.Image(c, thumb).Fit(ui.Cover).Fill()
							}
						})

						// Name + Metadata
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
								if l.ClipToBelow {
									ui.Text(c, "↳").FontSize(10).FontWeight(700).TextColor(tc.Running)
								}
								ui.Text(c, l.Name).FontSize(11.5).FontWeight(600).TextColor(tc.Text).SingleLine()
							})
							meta := fmt.Sprintf("%s · %d%%", string(l.BlendMode), int(l.Opacity*100+0.5))
							if l.ClipToBelow {
								meta += " · Clip"
							}
							ui.Text(c, meta).FontSize(9.5).TextColor(tc.TextMuted).SingleLine()
						})

						// Visibility Eye Toggle
						eyeBtn := ui.Box(c.Key("paint-eye-"+l.ID)).Size(22, 22).Radius(4).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
							Tooltip("Toggle Visibility")
						eyeBtn.Children(func() {
							if l.Visible {
								ui.Icon(c, icons.TablerEye).Width(13).Height(13).TextColor(tc.Text)
							} else {
								ui.Icon(c, icons.TablerEyeOff).Width(13).Height(13).TextColor(tc.IconMuted)
							}
						})
						if eyeBtn.Clicked() {
							nextVis := !l.Visible
							_ = canvas.SetLayerProps(l.ID, &nextVis, nil, nil, nil, nil)
						}

						// Lock Toggle (protects layer from manual & AI edits)
						lockBtn := ui.Box(c.Key("paint-lock-"+l.ID)).Size(22, 22).Radius(4).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
							Tooltip("Lock Layer (blocks manual & AI edits)")
						lockBtn.Children(func() {
							col := tc.IconMuted.Alpha(0.55)
							if l.Locked {
								col = tc.Warn
							}
							ui.Icon(c, icons.TablerLock).Width(12).Height(12).TextColor(col)
						})
						if lockBtn.Clicked() {
							_ = canvas.SetLayerLocked(l.ID, !l.Locked)
						}
					})
					if row.Clicked() {
						_ = canvas.SelectLayer(l.ID)
						st.TargetLayerName = l.Name
					}
					row.ContextMenu(func(m *ui.Menu) {
						if m.Item("Move Up").Chosen() {
							_ = canvas.MoveLayer(l.ID, 1)
						}
						if m.Item("Move Down").Chosen() {
							_ = canvas.MoveLayer(l.ID, -1)
						}
						if m.Item("Duplicate").Chosen() {
							_, _ = canvas.DuplicateLayer(l.ID)
						}
						if m.Item("Clear Layer").Chosen() {
							if err := canvas.ClearLayer(l.ID); err != nil {
								a.queueToast(ui.Toast{Title: "Layer locked", Description: err.Error(), Type: "error"})
							}
						}
						m.Separator()
						if m.Item("Delete Layer").Danger().Chosen() {
							_ = canvas.DeleteLayer(l.ID)
						}
					})
				}
			})
		})

		// ── Brush Dynamics Mini-Card ──
		ui.Column(c.Key("paint-brush-dynamics")).Padding(10, 12).Gap(8).
			Background(tc.PaneSubtle).BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {

			brushLabel := "Tapered Ink Brush"
			switch st.ActiveTool {
			case PaintToolAirbrush:
				brushLabel = "Soft Round Airbrush"
			case PaintToolEraser:
				brushLabel = "Hard Eraser"
			case PaintToolFill:
				brushLabel = "Flood Fill Bucket"
			case PaintToolEyedropper:
				brushLabel = "Color Eyedropper"
			case PaintToolLasso:
				brushLabel = "Lasso Selection"
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, brushLabel).FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1)
				ui.Text(c, fmt.Sprintf("Flow %d%%", int(st.BrushFlow*100+0.5))).FontSize(9.5).TextColor(tc.TextMuted)
			})

			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Size").FontSize(10.5).TextColor(tc.TextMuted).Width(42)
				ui.Slider(c.Key("brush-size-sl"), &st.BrushSize, 1, 256).Grow(1)
				ui.Text(c, fmt.Sprintf("%dpx", int(st.BrushSize+0.5))).FontSize(10).FontWeight(600).TextColor(tc.Text).Width(36)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Opacity").FontSize(10.5).TextColor(tc.TextMuted).Width(42)
				ui.Slider(c.Key("brush-opacity-sl"), &st.BrushOpacity, 0.05, 1.0).Grow(1)
				ui.Text(c, fmt.Sprintf("%d%%", int(st.BrushOpacity*100+0.5))).FontSize(10).FontWeight(600).TextColor(tc.Text).Width(36)
			})
		})
	})
}

func (st *StudioState) getPaintLayerThumbSrc(canvas *paint.Canvas, layerID string) ui.ImageSource {
	if canvas == nil {
		return nil
	}
	ver := canvas.GetVersion()
	if st != nil {
		if st.paintLayerThumbVer != ver {
			st.paintLayerThumbVer = ver
			if st.paintLayerThumbCache != nil {
				clear(st.paintLayerThumbCache)
			}
		}
		if st.paintLayerThumbCache != nil {
			if src, ok := st.paintLayerThumbCache[layerID]; ok {
				return src
			}
		}
	}
	thumb := compositeOverCheckerboard(canvas.RenderLayerThumbnail(layerID, 36), 6)
	src := ui.NewBitmap(thumb)
	if src == nil {
		return nil
	}
	if st != nil {
		if st.paintLayerThumbCache == nil {
			st.paintLayerThumbCache = make(map[string]ui.ImageSource, 16)
		}
		st.paintLayerThumbCache[layerID] = src
	}
	return src
}
