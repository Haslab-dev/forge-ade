package ui

import (
	"context"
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
	st := a.studioV2()
	if !st.ShowExportModal {
		return
	}
	active := st.activeManifest()
	caps := corestudio.DetectExportCapabilities()

	scrim := ui.Box(c.Key("studio-export-scrim")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Background(tc.Scrim).AlignItems(ui.Center).Justify(ui.Center)
	scrim.Children(func() {
		card := ui.Column(c.Key("studio-export-card")).Width(420).Radius(12).
			Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).Padding(18, 20).Gap(14)
		card.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, icons.TablerDownload).Width(16).Height(16).TextColor(tc.Running)
				title := "Export Artifact"
				if active != nil {
					title = "Export " + active.Title
				}
				ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
				cls := IconButton(c, tc, icons.TablerX, 14)
				if cls.Clicked() {
					st.ShowExportModal = false
				}
			})

			exportOpt := func(key, title, desc string, disabled bool, onClick func()) {
				row := ui.Row(c.Key("exp-"+key)).Padding(10, 12).Gap(10).Radius(8).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).
					AlignItems(ui.Center)
				if !disabled {
					row.Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(tc.Hover).BorderColor(tc.BorderStrong)
					}
				}
				row.Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						col := tc.Text
						if disabled {
							col = tc.TextMuted
						}
						ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(col)
						ui.Text(c, desc).FontSize(10.5).TextColor(tc.TextMuted)
					})
					ui.Icon(c, icons.TablerArrowUpRight).Width(14).Height(14).TextColor(tc.IconMuted)
				})
				if !disabled && row.Clicked() {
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
					exportOpt("paint-png", "Flattened PNG (Alpha)", "Lossless raster export preserving transparency.", canvas == nil, func() {
						st.ShowExportModal = false
						go a.studioExportPaintFile(canvas, a.Studio.ActiveProject(), "png")
					})
					exportOpt("paint-jpg", "Flattened JPEG", "Compact export on white backdrop (Q92).", canvas == nil, func() {
						st.ShowExportModal = false
						go a.studioExportPaintFile(canvas, a.Studio.ActiveProject(), "jpeg")
					})
					exportOpt("paint-zip", "Layered Bundle ZIP", "Full layers/*.png + artifact.json manifest.", active == nil, func() {
						go a.runStudioBundleZIPExport(active)
					})

				case corestudio.KindSlides:
					exportOpt("slides-pdf", "Export PDF Deck", "Headless Chromium 16:9 presentation PDF.", active == nil || !caps.HasHeadlessBrowser, func() {
						go a.runStudioPDFExport(active)
					})
					exportOpt("slides-html", "Standalone Presentation HTML", "Self-contained HTML with live params baked in.", active == nil, func() {
						go a.runStudioHTMLExport(active)
					})
					exportOpt("slides-zip", "Project ZIP Bundle", "Archive current files, assets, and version history.", active == nil, func() {
						go a.runStudioBundleZIPExport(active)
					})

				case corestudio.KindMotion:
					mp4Desc := "H.264 60fps MP4 via headless capture + ffmpeg."
					if !caps.HasFFmpeg {
						mp4Desc = "ffmpeg not detected on PATH — install via 'brew install ffmpeg'."
					}
					exportOpt("motion-mp4", "Record MP4 Video", mp4Desc, active == nil || !caps.HasFFmpeg, func() {
						go a.runStudioMP4Export(active)
					})
					exportOpt("motion-gif", "Animated GIF (720p / 24fps)", "Fast sharing loop via ffmpeg.", active == nil || !caps.HasFFmpeg, func() {
						go a.runStudioGIFExport(active)
					})
					exportOpt("motion-html", "Self-Contained HTML", "Standalone HTML with window.forgeStudio shim.", active == nil, func() {
						go a.runStudioHTMLExport(active)
					})

				default: // 3D / HTML Art
					exportOpt("html-single", "Self-Contained HTML", "Single file with current Live Parameters baked in.", active == nil, func() {
						go a.runStudioHTMLExport(active)
					})
					exportOpt("html-zip", "Project ZIP Bundle", "Full bundle including assets/ and versions/.", active == nil, func() {
						go a.runStudioBundleZIPExport(active)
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
	st := a.studioV2()
	if !st.ShowNewArtifact {
		return
	}
	scrim := ui.Box(c.Key("studio-new-art-scrim")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Background(tc.Scrim).AlignItems(ui.Center).Justify(ui.Center)
	scrim.Children(func() {
		ui.Column(c.Key("studio-new-art-card")).Width(400).Radius(12).
			Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).Padding(18, 20).Gap(14).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "New Studio Artifact").FontSize(14).FontWeight(600).TextColor(tc.Text).Grow(1)
				if IconButton(c, tc, icons.TablerX, 14).Clicked() {
					st.ShowNewArtifact = false
				}
			})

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
						chip := ui.Row(c.Key("new-kind-"+string(kind))).Height(26).Padding(0, 10).Radius(6).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
						if active {
							chip.Background(tc.RunningBg).BorderColor(tc.Running.Alpha(0.5))
						} else {
							chip.Background(tc.PaneSubtle).BorderColor(tc.BorderSubtle)
						}
						chip.Children(func() {
							col := tc.TextMuted
							if active {
								col = tc.Running
							}
							ui.Text(c, kind.DisplayLabel()).FontSize(10.5).FontWeight(600).TextColor(col)
						})
						if chip.Clicked() {
							st.NewArtifactKind = kind
						}
					}
				})
			})

			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				cancel := ui.Row(c.Key("new-art-cancel")).Height(30).Padding(0, 12).Radius(7).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				cancel.Children(func() {
					ui.Text(c, "Cancel").FontSize(11.5).TextColor(tc.TextMuted)
				})
				if cancel.Clicked() {
					st.ShowNewArtifact = false
				}

				create := ui.Row(c.Key("new-art-create")).Height(30).Padding(0, 14).Radius(7).
					Background(tc.Running).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				create.Children(func() {
					ui.Text(c, "Create").FontSize(11.5).FontWeight(600).TextColor(tc.TextInverse)
				})
				if create.Clicked() {
					title := strings.TrimSpace(st.NewArtifactTitle)
					if title == "" {
						title = "Untitled " + st.NewArtifactKind.DisplayLabel()
					}
					var content []byte
					if st.NewArtifactKind != corestudio.KindPaint {
						content = []byte(fmt.Sprintf("<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>%s</title></head><body style=\"margin:0;background:#0D1016;color:#E6ECF5;display:grid;place-items:center;height:100vh;font-family:system-ui\"><h1>%s</h1></body></html>", title, title))
					}
					if m, err := st.Store.Create(title, st.NewArtifactKind, "", content, nil, "Created in Studio v2", nil); err == nil {
						st.openArtifact(m.ID)
						st.ShowNewArtifact = false
					}
				}
			})
		})
	})
}

func (a *AppUI) runStudioHTMLExport(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioV2()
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
	if err := corestudio.ExportSelfContainedHTML(st.Store, m.ID, dest); err != nil {
		a.runOnUI(func() { a.queueToast(ui.Toast{Title: "Export Failed", Description: err.Error(), Type: "error"}) })
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported HTML", Description: filepath.Base(dest), Type: "success"})
	})
}

func (a *AppUI) runStudioBundleZIPExport(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioV2()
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
	if err := corestudio.ExportBundleZIP(st.Store.ArtifactDir(m.ID), dest); err != nil {
		a.runOnUI(func() { a.queueToast(ui.Toast{Title: "Export Failed", Description: err.Error(), Type: "error"}) })
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported ZIP Bundle", Description: filepath.Base(dest), Type: "success"})
	})
}

func (a *AppUI) runStudioPDFExport(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioV2()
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
	if err := corestudio.ExportHTMLToPDF(context.Background(), st.Store.EntryHTMLPath(m.ID), dest); err != nil {
		a.runOnUI(func() { a.queueToast(ui.Toast{Title: "PDF Export Failed", Description: err.Error(), Type: "error"}) })
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported PDF", Description: filepath.Base(dest), Type: "success"})
	})
}

func (a *AppUI) runStudioMP4Export(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioV2()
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
	if err := corestudio.ExportMotionToMP4(context.Background(), st.Store.EntryHTMLPath(m.ID), dest, m.DurationSec, m.FPS); err != nil {
		a.runOnUI(func() { a.queueToast(ui.Toast{Title: "MP4 Export Failed", Description: err.Error(), Type: "error"}) })
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported MP4", Description: filepath.Base(dest), Type: "success"})
	})
}

func (a *AppUI) runStudioGIFExport(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioV2()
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
	if err := corestudio.ExportAnimatedGIF(context.Background(), st.Store.EntryHTMLPath(m.ID), dest); err != nil {
		a.runOnUI(func() { a.queueToast(ui.Toast{Title: "GIF Export Failed", Description: err.Error(), Type: "error"}) })
		return
	}
	mygo.Shell.ShowItemInFolder(dest)
	a.runOnUI(func() {
		st.ShowExportModal = false
		a.queueToast(ui.Toast{Title: "Exported GIF", Description: filepath.Base(dest), Type: "success"})
	})
}
