package ui

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// StudioHeaderHeight is the single flush-top Studio header height (CR-S02: 36px).
const StudioHeaderHeight float32 = 36

// renderStudioHeader renders the unified single-row 36px flush-top Studio header.
// Left: segmented Canvas | Paint | Vault switcher
// Center: synced active artifact pill (or Vault search input)
// Right: mode-adaptive compact controls (Preview/Split/Code, Export, Inspector; Paint icons; Vault view/sort/+New)
func (a *AppUI) renderStudioHeader(c *ui.Context, tc theme.ThemeColors) {
	st := a.studioState()
	active := st.activeManifest()

	bar := c.TitleBar()
	leftPad := float32(16)
	if bar.Left > 0 {
		leftPad = max(bar.Left-NavRailWidth+16, 20)
	} else if runtime.GOOS == "darwin" {
		leftPad = 24
	}
	rightPad := float32(12)
	if bar.Right > 0 {
		rightPad = max(bar.Right+10, 120)
	}

	hdr := ui.Row(c.Key("studio-v2-header")).Height(StudioHeaderHeight).FillWidth().Clip().
		Padding(0, rightPad, 0, leftPad).Gap(8).AlignItems(ui.Center).
		Background(tc.Chrome).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle)
	hdr.DragWindow()

	hdr.Children(func() {
		// ── LEFT: Segmented Canvas | Paint | Vault ──
		ui.Row(c.Key("studio-submode-seg")).Height(26).Padding(2, 2).Gap(2).Radius(7).Shrink(0).
			Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Children(func() {
			segBtn := func(key, label string, mode corestudio.StudioSubMode, tip string) {
				isAct := st.SubMode == mode
				b := ui.Row(c.Key("studio-seg-"+key)).Height(22).Padding(0, 10).Radius(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
				if isAct {
					b.Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong)
				} else if b.Hovered() {
					b.Background(tc.Hover)
				}
				b.Children(func() {
					fg := tc.TextMuted
					fw := 500
					if isAct {
						fg = tc.Text
						fw = 600
					}
					ui.Text(c, label).FontSize(11.5).FontWeight(fw).TextColor(fg).SingleLine()
				})
				if b.Clicked() {
					a.setStudioSubMode(mode)
				}
			}
			segBtn("canvas", "Canvas", corestudio.SubModeCanvas, "Canvas (⌥1)")
			segBtn("paint", "Paint", corestudio.SubModePaint, "Paint (⌥2)")
			segBtn("vault", "Vault", corestudio.SubModeVault, "Vault (⌥3)")
		})

		// ── CENTER: Synced Active Artifact Pill / Vault Search (strictly shrinks so right controls never clip) ──
		ui.Row(c.Key("studio-hdr-center")).Grow(1).Shrink(1).MinWidth(0).Clip().Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			switch st.SubMode {
			case corestudio.SubModeVault:
				ui.Row(c.Key("studio-vault-search-bar")).Height(26).MaxWidth(400).Grow(1).MinWidth(0).Padding(0, 8).Gap(6).Radius(7).
					Background(tc.Pane).BorderWidth(1).BorderColor(tc.BorderStrong).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.IconMuted).Shrink(0)
					ui.TextInput(c.Key("studio-vault-search"), &st.VaultQuery).
						Placeholder("Search artifacts, tags, or prompts... ⌘K").FontSize(11.5).Grow(1).MinWidth(0)
					if st.VaultQuery != "" {
						clr := ui.Box(c.Key("studio-vault-search-clr")).Cursor(ui.CursorPointer).Tooltip("Clear search")
						clr.Children(func() {
							ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.IconMuted)
						})
						if clr.Clicked() {
							st.VaultQuery = ""
						}
					}
				})

			case corestudio.SubModePaint:
				title := "No active canvas"
				dimStr := ""
				verStr := ""
				if active != nil && active.Kind == corestudio.KindPaint {
					title = active.Title
					verStr = fmt.Sprintf("v%d", active.ActiveVersion)
					if canvas := a.activePaintCanvas(); canvas != nil {
						dimStr = fmt.Sprintf("%d×%d", canvas.Width, canvas.Height)
					} else if active.Width > 0 && active.Height > 0 {
						dimStr = fmt.Sprintf("%d×%d", active.Width, active.Height)
					}
				}
				label := title
				if dimStr != "" {
					label += " · " + dimStr
				}
				if verStr != "" {
					label += " · " + verStr
				}
				pill := ui.Row(c.Key("studio-hdr-paint-pill")).Height(26).MaxWidth(340).MinWidth(0).Shrink(1).Padding(0, 10).Gap(6).Radius(7).
					Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Switch Paint document or version")
				pill.Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(tc.Running).Shrink(0)
					ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(tc.Text).MinWidth(0).Shrink(1).SingleLine()
					ui.Icon(c, icons.TablerChevronDown).Width(11).Height(11).TextColor(tc.IconMuted).Shrink(0)
				})
				pill.Menu(func(m *ui.Menu) {
					a.populateArtifactSwitchMenu(m, corestudio.KindPaint)
				})

			default: // Canvas
				label := "Empty Canvas"
				if active != nil && active.Kind != corestudio.KindPaint {
					label = fmt.Sprintf("%s · v%d", active.Title, active.ActiveVersion)
				}
				pill := ui.Row(c.Key("studio-hdr-canvas-pill")).Height(26).MaxWidth(340).MinWidth(0).Shrink(1).Padding(0, 10).Gap(6).Radius(7).
					Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Quick-switch artifact or version")
				pill.Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(tc.Running).Shrink(0)
					ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(tc.Text).MinWidth(0).Shrink(1).SingleLine()
					ui.Icon(c, icons.TablerChevronDown).Width(11).Height(11).TextColor(tc.IconMuted).Shrink(0)
				})
				pill.Menu(func(m *ui.Menu) {
					a.populateArtifactSwitchMenu(m, "")
				})
			}
		})

		// ── RIGHT: Mode-Adaptive Compact Controls (never clipped) ──
		ui.Row(c.Key("studio-hdr-right")).Shrink(0).Gap(5).AlignItems(ui.Center).Children(func() {
			switch st.SubMode {
			case corestudio.SubModeCanvas:
				// Preview | Split | Code
				ui.Row(c.Key("studio-canvas-view-seg")).Height(26).Padding(2, 2).Gap(1).Radius(7).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Children(func() {
					for _, opt := range []struct{ id, label string }{
						{"preview", "Preview"},
						{"split", "Split"},
						{"code", "Code"},
					} {
						mode := opt.id
						isAct := st.CanvasViewMode == mode
						b := ui.Row(c.Key("studio-vm-"+mode)).Height(22).Padding(0, 8).Radius(5).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if isAct {
							b.Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong)
						} else if b.Hovered() {
							b.Background(tc.Hover)
						}
						b.Children(func() {
							fg := tc.TextMuted
							fw := 500
							if isAct {
								fg = tc.Text
								fw = 600
							}
							ui.Text(c, opt.label).FontSize(11).FontWeight(fw).TextColor(fg).SingleLine()
						})
						if b.Clicked() {
							st.CanvasViewMode = mode
						}
					}
				})
				// Clear View button (explicit user request)
				clearBtn := IconButton(c, tc, icons.TablerEraser, 14)
				clearBtn.Tooltip("Clear View (reset stage to empty)")
				if clearBtn.Clicked() {
					a.studioClearActiveView()
				}
				a.renderStudioExportTrigger(c, tc)
				inspBtn := ToggleIconButton(c, tc, icons.TablerPanelRight, 14, st.ShowInspector)
				inspBtn.Tooltip("Toggle Live Parameters Inspector (⌘\\)")
				if inspBtn.Clicked() {
					st.ShowInspector = !st.ShowInspector
				}

			case corestudio.SubModePaint:
				// Icon-only Undo, Redo, Zoom ▾, Alpha Checkerboard, Clear View, Export ▾, Layers toggle
				undoBtn := IconButton(c, tc, icons.TablerArrowLeft, 14)
				undoBtn.Tooltip("Undo (⌘Z)")
				if undoBtn.Clicked() {
					if canvas := a.activePaintCanvas(); canvas != nil {
						canvas.Undo()
					}
				}
				redoBtn := IconButton(c, tc, icons.TablerArrowRight, 14)
				redoBtn.Tooltip("Redo (⌘⇧Z)")
				if redoBtn.Clicked() {
					if canvas := a.activePaintCanvas(); canvas != nil {
						canvas.Redo()
					}
				}
				zoomBtn := ui.Row(c.Key("studio-paint-zoom-btn")).Height(26).Padding(0, 8).Gap(3).Radius(6).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Canvas Zoom / Fit to Screen (⌘0)")
				zoomBtn.Children(func() {
					ui.Text(c, fmt.Sprintf("%d%%", int(st.PaintZoom*100+0.5))).FontSize(11).FontWeight(500).TextColor(tc.Text)
					ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
				})
				zoomBtn.Menu(func(m *ui.Menu) {
					for _, z := range []float64{0.5, 0.75, 1.0, 1.5, 2.0, 4.0} {
						zv := z
						if m.Item(fmt.Sprintf("%d%%", int(zv*100))).Chosen() {
							st.PaintZoom = zv
							st.PaintPanX, st.PaintPanY = 0, 0
						}
					}
					m.Separator()
					if m.Item("Fit to Screen (⌘0)").Chosen() {
						st.PaintZoom = 1.0
						st.PaintPanX, st.PaintPanY = 0, 0
					}
				})
				alphaBtn := ToggleIconButton(c, tc, icons.TablerLayoutGrid, 14, a.paintTransparentBg)
				alphaBtn.Tooltip("Toggle Alpha Checkerboard")
				if alphaBtn.Clicked() {
					a.paintTransparentBg = !a.paintTransparentBg
				}
				clearBtn := IconButton(c, tc, icons.TablerEraser, 14)
				clearBtn.Tooltip("Clear View (unlink active paint view)")
				if clearBtn.Clicked() {
					a.studioClearActiveView()
				}
				a.renderStudioExportTrigger(c, tc)
				layerTog := ToggleIconButton(c, tc, icons.TablerPanelRight, 14, st.ShowLayersPanel)
				layerTog.Tooltip("Toggle Layers Panel (⌘\\)")
				if layerTog.Clicked() {
					st.ShowLayersPanel = !st.ShowLayersPanel
				}

			case corestudio.SubModeVault:
				gridIc := icons.TablerLayoutGrid
				if st.VaultViewMode == "list" {
					gridIc = icons.TablerList
				}
				viewBtn := IconButton(c, tc, gridIc, 14)
				viewBtn.Tooltip("Toggle Grid / List View")
				if viewBtn.Clicked() {
					if st.VaultViewMode == "list" {
						st.VaultViewMode = "grid"
					} else {
						st.VaultViewMode = "list"
					}
				}
				sortLabel := "Newest"
				if st.VaultSort == "name" {
					sortLabel = "Name"
				} else if st.VaultSort == "size" {
					sortLabel = "Size"
				}
				sortBtn := ui.Row(c.Key("studio-vault-sort")).Height(26).Padding(0, 8).Gap(4).Radius(6).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				sortBtn.Children(func() {
					ui.Text(c, sortLabel).FontSize(11).FontWeight(500).TextColor(tc.Text)
					ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
				})
				sortBtn.Menu(func(m *ui.Menu) {
					if m.Item("Newest").Chosen() {
						st.VaultSort = "newest"
					}
					if m.Item("Name").Chosen() {
						st.VaultSort = "name"
					}
					if m.Item("Size").Chosen() {
						st.VaultSort = "size"
					}
				})
				newBtn := ui.Row(c.Key("studio-vault-new")).Height(26).Padding(0, 10).Gap(4).Radius(6).
					Background(tc.RunningBg).BorderWidth(1).BorderColor(tc.Running.Alpha(0.35)).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				newBtn.Children(func() {
					ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.Running)
					ui.Text(c, "New Artifact").FontSize(11).FontWeight(600).TextColor(tc.Running).SingleLine()
				})
				if newBtn.Clicked() {
					st.ShowNewArtifact = true
					st.NewArtifactTitle = ""
				}
			}
		})
	})
}

func (a *AppUI) renderStudioExportTrigger(c *ui.Context, tc theme.ThemeColors) {
	st := a.studioState()
	btn := ui.Row(c.Key("studio-hdr-export")).Height(26).Padding(0, 9).Gap(4).Radius(6).
		Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Export (⌘E)")
	if btn.Hovered() {
		btn.Background(tc.Hover)
	}
	btn.Children(func() {
		ui.Icon(c, icons.TablerDownload).Width(12).Height(12).TextColor(tc.Text)
		ui.Text(c, "Export").FontSize(11).FontWeight(600).TextColor(tc.Text).SingleLine()
		ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
	})
	if btn.Clicked() {
		st.ShowExportModal = !st.ShowExportModal
		st.ExportStatusMsg = ""
	}
}

func (a *AppUI) populateArtifactSwitchMenu(m *ui.Menu, filterKind corestudio.ArtifactKind) {
	st := a.studioState()
	if st.Store == nil {
		return
	}
	entries := st.Store.List(filterKind, false, "")
	for i, e := range entries {
		if i >= 12 {
			break
		}
		entry := e
		prefix := "  "
		if entry.ID == st.ActiveArtifactID {
			prefix = "● "
		}
		lbl := fmt.Sprintf("%s%s · v%d", prefix, entry.Title, entry.ActiveVersion)
		if m.Item(lbl).Chosen() {
			st.openArtifact(entry.ID)
		}
	}
	if len(entries) > 0 {
		m.Separator()
	}
	if m.Item("+ New Artifact...").Chosen() {
		st.ShowNewArtifact = true
		st.NewArtifactTitle = ""
		if filterKind != "" {
			st.NewArtifactKind = filterKind
		}
	}
	if m.Item("Open Vault (⌥3)").Chosen() {
		a.setStudioSubMode(corestudio.SubModeVault)
	}
}

// studioClearActiveView resets the active stage viewer to a clean empty canvas
// without deleting any saved artifact bundles in Vault.
func (a *AppUI) studioClearActiveView() {
	st := a.studioState()
	a.closeStudioWebView()
	st.ActiveArtifactID = ""
	st.LoadedPaintArtifactID = ""
	st.LoadedPaintVersion = 0
	st.CanvasViewMode = "preview"
	st.Pins = nil
	st.PinModeActive = false
	st.DraftParams = nil
	st.ParamsDirty = false
	a.StudioPreviewPath = ""
	if canvas := a.activePaintCanvas(); canvas != nil && st.SubMode == corestudio.SubModePaint {
		canvas.ResetWithLayers(1024, 1024, canvas.BgColor, nil)
		a.paintCachedVersion = 0
		a.paintCachedImg = nil
	}
	a.queueToast(ui.Toast{Title: "View cleared", Description: "Select an artifact from Vault or Filmstrip anytime.", Type: "info"})
}

func (a *AppUI) setStudioSubMode(mode corestudio.StudioSubMode) {
	st := a.studioState()
	st.SubMode = mode
	if mode != corestudio.SubModeCanvas {
		a.closeStudioWebView()
	}
	if mode == corestudio.SubModePaint {
		if a.Studio != nil {
			a.studioEnsureProjectForType(corestudio.ArtifactTypePaint)
		}
	}
}
