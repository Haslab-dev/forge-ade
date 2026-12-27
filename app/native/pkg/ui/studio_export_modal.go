package ui

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// renderStudioExportModal renders CR-S06 contextual multi-format Export dialog.
func (a *AppUI) renderStudioExportModal(c *ui.Context, tc theme.ThemeColors) {
	st := a.studioState()
	if !st.ShowExportModal {
		return
	}
	active := st.activeManifest()
	caps := st.getExportCapabilities()

	title := "Export Artifact"
	if active != nil {
		title = "Export " + active.Title
	}
	a.renderKitModal(c, &st.ShowExportModal, KitModalOpts{
		Key:       "studio-export-card",
		Title:     title,
		Subtitle:  "Choose a format to export the active Studio artifact",
		Icon:      icons.TablerDownload,
		Width:     440,
		MaxHeight: 460,
	}, func() {
		ui.Column(c).Padding(14, 18).Gap(10).Children(func() {
			exportOpt := func(key, title, desc string, disabled bool, onClick func()) {
				row := ui.Row(c.Key("exp-"+key)).Padding(10, 12).Gap(10).Radius(theme.RadiusMd).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).
					AlignItems(ui.Center)
				if !disabled && !st.ExportBusy {
					row.Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(tc.Hover).BorderColor(tc.BorderStrong)
					}
				} else {
					row.Opacity(0.55)
				}
				row.Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						col := tc.Text
						if disabled || st.ExportBusy {
							col = tc.TextMuted
						}
						ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(col)
						ui.Text(c, desc).FontSize(10.5).TextColor(tc.TextMuted)
					})
					ui.Icon(c, icons.TablerArrowUpRight).Width(14).Height(14).TextColor(tc.IconMuted)
				})
				if !disabled && !st.ExportBusy && row.Clicked() {
					onClick()
				}
			}

			kind := corestudio.KindHTMLArt
			if active != nil {
				kind = active.Kind
			} else if st.SubMode == corestudio.SubModePaint {
				kind = corestudio.KindPaint
			}

			ui.Column(c).Gap(8).Children(func() {
				switch kind {
				case corestudio.KindPaint:
					canvas := a.activePaintCanvas()
					var activeProj *corestudio.StudioProject
					if a.Studio != nil {
						activeProj = a.Studio.ActiveProject()
					}
					exportOpt("paint-png", "Flattened PNG (Alpha)", "Lossless raster export preserving transparency.", canvas == nil, func() {
						st.ShowExportModal = false
						a.goSafe("studio-export-png", func() { a.studioExportPaintFile(canvas, activeProj, "png") })
					})
					exportOpt("paint-jpg", "Flattened JPEG", "Compact export on white backdrop (Q92).", canvas == nil, func() {
						st.ShowExportModal = false
						a.goSafe("studio-export-jpg", func() { a.studioExportPaintFile(canvas, activeProj, "jpeg") })
					})
					exportOpt("paint-zip", "Layered Bundle ZIP", "Full layers/*.png + artifact.json manifest.", active == nil, func() {
						a.goSafe("studio-export-zip", func() { a.runStudioBundleZIPExport(active) })
					})

				case corestudio.KindSlides:
					exportOpt("slides-pdf", "Export PDF Deck", "Headless Chromium 16:9 presentation PDF.", active == nil || !caps.HasHeadlessBrowser, func() {
						a.goSafe("studio-export-pdf", func() { a.runStudioPDFExport(active) })
					})
					exportOpt("slides-html", "Standalone Presentation HTML", "Self-contained HTML with live params baked in.", active == nil, func() {
						a.goSafe("studio-export-html", func() { a.runStudioHTMLExport(active) })
					})
					exportOpt("slides-zip", "Project ZIP Bundle", "Archive current files, assets, and version history.", active == nil, func() {
						a.goSafe("studio-export-zip", func() { a.runStudioBundleZIPExport(active) })
					})

				case corestudio.KindMotion:
					mp4Desc := "H.264 60fps MP4 via headless capture + ffmpeg."
					if !caps.HasFFmpeg {
						mp4Desc = "ffmpeg not detected on PATH — install via 'brew install ffmpeg'."
					}
					exportOpt("motion-mp4", "Record MP4 Video", mp4Desc, active == nil || !caps.HasFFmpeg, func() {
						a.goSafe("studio-export-mp4", func() { a.runStudioMP4Export(active) })
					})
					exportOpt("motion-gif", "Animated GIF (720p / 24fps)", "Fast sharing loop via ffmpeg.", active == nil || !caps.HasFFmpeg, func() {
						a.goSafe("studio-export-gif", func() { a.runStudioGIFExport(active) })
					})
					exportOpt("motion-html", "Self-Contained HTML", "Standalone HTML with window.forgeStudio shim.", active == nil, func() {
						a.goSafe("studio-export-html", func() { a.runStudioHTMLExport(active) })
					})

				default: // 3D / HTML Art
					exportOpt("html-single", "Self-Contained HTML", "Single file with current Live Parameters baked in.", active == nil, func() {
						a.goSafe("studio-export-html", func() { a.runStudioHTMLExport(active) })
					})
					exportOpt("html-zip", "Project ZIP Bundle", "Full bundle including assets/ and versions/.", active == nil, func() {
						a.goSafe("studio-export-zip", func() { a.runStudioBundleZIPExport(active) })
					})
				}
			})

			if st.ExportStatusMsg != "" {
				ui.Text(c, st.ExportStatusMsg).FontSize(11).TextColor(tc.Running)
			}
		})
	})
	_ = color.NRGBA{}
}

func (a *AppUI) renderStudioNewArtifactModal(c *ui.Context, tc theme.ThemeColors) {
	st := a.studioState()
	if !st.ShowNewArtifact {
		return
	}
	a.renderKitModal(c, &st.ShowNewArtifact, KitModalOpts{
		Key:       "studio-new-art-card",
		Title:     "New Studio Artifact",
		Subtitle:  "Create a new interactive canvas, motion deck, or layered paint document",
		Icon:      icons.TablerSparkles,
		Width:     420,
		MaxHeight: 400,
		Footer: func() {
			if KitButton(c, tc, KitButtonOpts{Key: "new-art-cancel", Label: "Cancel", Style: KitBtnSecondary, Compact: true}).Clicked() {
				st.ShowNewArtifact = false
			}
			if KitButton(c, tc, KitButtonOpts{Key: "new-art-create", Label: "Create", Style: KitBtnPrimary, Compact: true}).Clicked() {
				title := strings.TrimSpace(st.NewArtifactTitle)
				if title == "" {
					title = "Untitled " + st.NewArtifactKind.DisplayLabel()
				}
				var content []byte
				if st.NewArtifactKind != corestudio.KindPaint {
					content = []byte(fmt.Sprintf("<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>%s</title></head><body style=\"margin:0;background:#0D1016;color:#E6ECF5;display:grid;place-items:center;height:100vh;font-family:system-ui\"><h1>%s</h1></body></html>", title, title))
				}
				if m, err := st.Store.Create(title, st.NewArtifactKind, "", content, nil, "Created in Studio", nil); err == nil {
					st.openArtifact(m.ID)
					st.ShowNewArtifact = false
				}
			}
		},
	}, func() {
		ui.Column(c).Padding(16, 18).Gap(14).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "Title").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				ui.TextInput(c.Key("new-art-title"), &st.NewArtifactTitle).Placeholder("e.g. Cliffside Villa 3D").FillWidth()
			})

			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "Surface / Kind").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				ui.Row(c).Wrap().Gap(6).Children(func() {
					for _, k := range []corestudio.ArtifactKind{
						corestudio.Kind3D,
						corestudio.KindMotion,
						corestudio.KindSlides,
						corestudio.KindHTMLArt,
						corestudio.KindPaint,
					} {
						kind := k
						active := st.NewArtifactKind == kind
						chip := ui.Row(c.Key("new-kind-"+string(kind))).Height(theme.HitTargetMin).Padding(0, 10).Radius(theme.RadiusButton).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
						if active {
							chip.Background(tc.RunningBg).BorderColor(tc.Running.Alpha(0.5))
						} else {
							chip.Background(tc.PaneSubtle).BorderColor(tc.BorderSubtle)
							if chip.Hovered() {
								chip.Background(tc.Hover).BorderColor(tc.Border)
							}
						}
						chip.Children(func() {
							col := tc.TextMuted
							if active {
								col = tc.Running
							}
							ui.Text(c, kind.DisplayLabel()).FontSize(11).FontWeight(600).TextColor(col)
						})
						if chip.Clicked() {
							st.NewArtifactKind = kind
						}
					}
				})
			})
		})
	})
}

func (a *AppUI) runStudioHTMLExport(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioState()
	home, _ := os.UserHomeDir()
	dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.Window,
		Title:       "Export Self-Contained HTML",
		DefaultPath: filepath.Join(home, "Downloads", m.Slug+".html"),
		ButtonLabel: "Export HTML",
	})
	if err != nil || dest == "" {
		return
	}
	a.runOnUI(func() {
		st.ExportBusy = true
		st.ExportStatusMsg = "Exporting HTML…"
		a.invalidateUI()
	})
	if err := corestudio.ExportSelfContainedHTML(st.Store, m.ID, dest); err != nil {
		a.runOnUI(func() {
			st.ExportBusy = false
			st.ExportStatusMsg = ""
			a.queueToast(ui.Toast{Title: "Export Failed", Description: err.Error(), Type: "error"})
			a.invalidateUI()
		})
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ExportBusy = false
		st.ExportStatusMsg = ""
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported HTML", Description: filepath.Base(dest), Type: "success"})
		a.invalidateUI()
	})
}

func (a *AppUI) runStudioBundleZIPExport(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioState()
	home, _ := os.UserHomeDir()
	dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.Window,
		Title:       "Export Studio Bundle ZIP",
		DefaultPath: filepath.Join(home, "Downloads", m.Slug+".zip"),
		ButtonLabel: "Export ZIP",
	})
	if err != nil || dest == "" {
		return
	}
	a.runOnUI(func() {
		st.ExportBusy = true
		st.ExportStatusMsg = "Packaging ZIP bundle…"
		a.invalidateUI()
	})
	if err := corestudio.ExportBundleZIP(st.Store.ArtifactDir(m.ID), dest); err != nil {
		a.runOnUI(func() {
			st.ExportBusy = false
			st.ExportStatusMsg = ""
			a.queueToast(ui.Toast{Title: "Export Failed", Description: err.Error(), Type: "error"})
			a.invalidateUI()
		})
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ExportBusy = false
		st.ExportStatusMsg = ""
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported ZIP Bundle", Description: filepath.Base(dest), Type: "success"})
		a.invalidateUI()
	})
}

func (a *AppUI) runStudioPDFExport(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioState()
	home, _ := os.UserHomeDir()
	dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.Window,
		Title:       "Export PDF Deck",
		DefaultPath: filepath.Join(home, "Downloads", m.Slug+".pdf"),
		ButtonLabel: "Export PDF",
	})
	if err != nil || dest == "" {
		return
	}
	a.runOnUI(func() {
		st.ExportBusy = true
		st.ExportStatusMsg = "Rendering PDF deck…"
		a.invalidateUI()
	})
	if err := corestudio.ExportHTMLToPDF(a.lifecycleContext(), st.Store.EntryHTMLPath(m.ID), dest); err != nil {
		a.runOnUI(func() {
			st.ExportBusy = false
			st.ExportStatusMsg = ""
			a.queueToast(ui.Toast{Title: "PDF Export Failed", Description: err.Error(), Type: "error"})
			a.invalidateUI()
		})
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ExportBusy = false
		st.ExportStatusMsg = ""
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported PDF", Description: filepath.Base(dest), Type: "success"})
		a.invalidateUI()
	})
}

func (a *AppUI) runStudioMP4Export(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioState()
	home, _ := os.UserHomeDir()
	dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.Window,
		Title:       "Export MP4 Video",
		DefaultPath: filepath.Join(home, "Downloads", m.Slug+".mp4"),
		ButtonLabel: "Export MP4",
	})
	if err != nil || dest == "" {
		return
	}
	a.runOnUI(func() {
		st.ExportBusy = true
		st.ExportStatusMsg = "Recording MP4 video…"
		a.invalidateUI()
	})
	if err := corestudio.ExportMotionToMP4(a.lifecycleContext(), st.Store.EntryHTMLPath(m.ID), dest, m.DurationSec, m.FPS); err != nil {
		a.runOnUI(func() {
			st.ExportBusy = false
			st.ExportStatusMsg = ""
			a.queueToast(ui.Toast{Title: "MP4 Export Failed", Description: err.Error(), Type: "error"})
			a.invalidateUI()
		})
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ExportBusy = false
		st.ExportStatusMsg = ""
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported MP4", Description: filepath.Base(dest), Type: "success"})
		a.invalidateUI()
	})
}

func (a *AppUI) runStudioGIFExport(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioState()
	home, _ := os.UserHomeDir()
	dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.Window,
		Title:       "Export Animated GIF",
		DefaultPath: filepath.Join(home, "Downloads", m.Slug+".gif"),
		ButtonLabel: "Export GIF",
	})
	if err != nil || dest == "" {
		return
	}
	a.runOnUI(func() {
		st.ExportBusy = true
		st.ExportStatusMsg = "Encoding animated GIF…"
		a.invalidateUI()
	})
	if err := corestudio.ExportAnimatedGIF(a.lifecycleContext(), st.Store.EntryHTMLPath(m.ID), dest); err != nil {
		a.runOnUI(func() {
			st.ExportBusy = false
			st.ExportStatusMsg = ""
			a.queueToast(ui.Toast{Title: "GIF Export Failed", Description: err.Error(), Type: "error"})
			a.invalidateUI()
		})
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ExportBusy = false
		st.ExportStatusMsg = ""
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported GIF", Description: filepath.Base(dest), Type: "success"})
		a.invalidateUI()
	})
}
