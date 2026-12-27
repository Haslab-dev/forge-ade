package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// renderStudioCanvasSurface renders CR-S04 Universal Canvas Mode:
// - Neutral Studio Mat backdrop (color-accurate dark/light toggle)
// - Preview | Split | Code view modes
// - Adaptive Floating Translucent Stage HUD (3D / Motion / Slides / HTML Art)
// - Spatial Pin Note (#N) overlay (Option+Click or Pin mode)
// - Collapsible Bottom Artifact Filmstrip (76px)
// - Optional Right Live Parameters Inspector (264px)
func (a *AppUI) renderStudioCanvasSurface(c *ui.Context, tc theme.ThemeColors, project *corestudio.StudioProject) {
	st := a.studioState()
	active := st.activeManifest()

	// External view-only preview takes precedence over stored artifact without mutating the store.
	isExternalPreview := false
	assetPath := ""
	kind := corestudio.KindHTMLArt
	if pp := strings.TrimSpace(a.StudioPreviewPath); pp != "" {
		if fileExists(pp) {
			isExternalPreview = true
			assetPath = pp
		} else {
			a.StudioPreviewPath = ""
		}
	}
	if !isExternalPreview && active != nil && active.Kind != corestudio.KindPaint {
		kind = active.Kind
		if p := st.Store.EntryHTMLPath(active.ID); fileExists(p) {
			assetPath = p
		}
	}
	if assetPath == "" && project != nil && project.Type != corestudio.ArtifactTypePaint {
		if ver := project.ActiveVersion(); ver != nil && ver.Data.EntryHTML != "" && fileExists(ver.Data.EntryHTML) {
			assetPath = ver.Data.EntryHTML
		} else {
			assetPath = a.ensureStudioAssetFile(project)
		}
		if active == nil {
			switch project.Type {
			case corestudio.ArtifactTypeSlides:
				kind = corestudio.KindSlides
			case corestudio.ArtifactTypeMotion:
				kind = corestudio.KindMotion
			case corestudio.ArtifactTypeCodeJS:
				kind = corestudio.Kind3D
			}
		}
	}

	matBg := tc.StudioMat
	if st.ShowDarkMat && !a.ThemeMgr.IsDark() {
		matBg = tc.StudioMatAlt
	}

	// Open WebView only when in Preview or Split mode.
	showPreview := st.CanvasViewMode != "code"
	if showPreview && assetPath != "" && mygo.WebViewAvailable() {
		bg := colorToCSS(matBg)
		a.openStudioWebView(assetPath, bg)
		if project != nil {
			a.studioSyncWebView(project)
		}
	} else if a.StudioWebView != nil {
		a.closeStudioWebView()
	}

	ui.Row(c.Key("studio-canvas-root")).Grow(1).FillHeight().MinWidth(0).Clip().Children(func() {
		ui.Column(c.Key("studio-canvas-main")).Grow(1).FillHeight().MinWidth(0).Clip().Children(func() {
			// Compute responsive stage dimensions so 16:9 / 9:16 / 1:1 NEVER overflow or push Split Code off-screen.
			winW, winH := c.Size()
			availW := winW - NavRailWidth
			if !a.StudioChatCollapsed {
				availW -= a.StudioLeftChatWidth + 4
			} else {
				availW -= 36
			}
			if st.ShowInspector {
				availW -= StudioInspectorWidth
			}
			availH := winH - StudioHeaderHeight
			if st.ShowFilmstrip {
				availH -= StudioFilmstripHeight
			}
			if availW < 240 {
				availW = 240
			}
			if availH < 180 {
				availH = 180
			}

			// External view-only preview banner (never imports or mutates artifacts)
			if isExternalPreview {
				ui.Row(c.Key("studio-ext-preview-bar")).Height(32).FillWidth().Padding(0, 12).Gap(8).
					AlignItems(ui.Center).Background(tc.PaneSubtle).
					BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
					ui.Row(c).Padding(2, 6).Radius(4).Background(tc.WarnBg).Children(func() {
						ui.Text(c, "VIEW ONLY").FontSize(9.5).FontWeight(700).TextColor(tc.Warn)
					})
					ui.Text(c, filepath.Base(assetPath)).FontSize(11.5).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine().Tooltip(assetPath)
					if KitButton(c, tc, KitButtonOpts{Key: "studio-close-preview", Label: "Close Preview", Style: KitBtnSecondary, Compact: true}).Clicked() {
						a.closeStudioPreview()
					}
				})
			}

			// ── Viewport Area ──
			ui.Row(c.Key("studio-canvas-stage-row")).Grow(1).FillWidth().MinWidth(0).MinHeight(0).Clip().Children(func() {
				if showPreview {
					stageGrow := float32(1.0)
					stageW := availW
					if st.CanvasViewMode == "split" {
						stageGrow = 0.58
						stageW = availW * 0.58
					}
					ui.Box(c.Key("studio-canvas-mat")).Grow(stageGrow).FillHeight().MinWidth(0).Background(matBg).Clip().Children(func() {
						// Viewport frame with responsive aspect ratio fitting inside stageW × availH
						ui.Box(c.Key("studio-canvas-viewport")).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(14, 14, 58, 14).Children(func() {
							maxFW := max(160, stageW-28)
							maxFH := max(120, availH-72)
							frame := ui.Column(c.Key("studio-stage-frame")).Radius(10).
								BorderWidth(1).BorderColor(tc.Border).Background(tc.Pane).Clip()
							switch st.AspectRatio {
							case "16:9":
								fw, fh := fitAspectBox(maxFW, maxFH, 16.0/9.0)
								frame.Width(fw).Height(fh)
							case "9:16":
								fw, fh := fitAspectBox(maxFW, maxFH, 9.0/16.0)
								frame.Width(fw).Height(fh)
							case "1:1":
								fw, fh := fitAspectBox(maxFW, maxFH, 1.0)
								frame.Width(fw).Height(fh)
							default:
								frame.Fill()
							}
							frame.Children(func() {
								if assetPath != "" && mygo.WebViewAvailable() && a.StudioWebView != nil {
									ui.WebView(c.Key("studio-canvas-webview"), a.StudioWebView).Fill()
								} else if assetPath != "" {
									ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Padding(24).Children(func() {
										ui.Icon(c, icons.TablerBrowser).Width(28).Height(28).TextColor(tc.TextMuted)
										ui.Text(c, filepath.Base(assetPath)).FontSize(13).FontWeight(600).TextColor(tc.Text)
										ui.Text(c, "Switch to Code mode or open in browser to inspect source.").FontSize(11).TextColor(tc.TextMuted)
									})
								} else {
									renderStudioEmptyState(c, tc, a)
								}
							})
						})

						// Spatial Pin Note overlay (click to place pin when PinModeActive)
						if st.PinModeActive || len(st.Pins) > 0 {
							a.renderStudioCanvasPins(c, tc, st)
						}

						// Floating Translucent Stage HUD (bottom-center, z-20)
						a.renderStudioStageHUD(c, tc, st, kind, assetPath)
					})
				}

				if st.CanvasViewMode == "split" || st.CanvasViewMode == "code" {
					codeGrow := float32(1.0)
					if st.CanvasViewMode == "split" {
						codeGrow = 0.42
					}
					ui.Column(c.Key("studio-canvas-code-pane")).Grow(codeGrow).FillHeight().MinWidth(0).Clip().
						Background(tc.Pane).BorderWidth(0, 0, 0, 1).BorderColor(tc.BorderSubtle).Children(func() {
						a.renderStudioCodeView(c, tc, assetPath)
					})
				}
			})

			// Collapsible Bottom Artifact Filmstrip
			a.renderStudioFilmstrip(c, tc)
		})

		// Right Live Parameters Inspector (264px)
		a.renderStudioInspectorPanel(c, tc)
	})
}

func fitAspectBox(maxW, maxH, aspect float32) (float32, float32) {
	if maxW <= 0 || maxH <= 0 || aspect <= 0 {
		return maxW, maxH
	}
	w := maxW
	h := w / aspect
	if h > maxH {
		h = maxH
		w = h * aspect
	}
	return w, h
}

func (a *AppUI) renderStudioCanvasPins(c *ui.Context, tc theme.ThemeColors, st *StudioState) {
	overlay := ui.Box(c.Key("studio-pin-overlay")).Absolute().Left(0).Top(0).Right(0).Bottom(0)
	if st.PinModeActive {
		overlay.Cursor(ui.CursorCrosshair)
		if overlay.Clicked() {
			b := overlay.Bounds()
			if b.W > 0 && b.H > 0 {
				mx, my, ok := overlay.PointerPosition()
				nx, ny := 0.5, 0.5
				if ok {
					nx = float64((mx - b.X) / b.W)
					ny = float64((my - b.Y) / b.H)
				}
				if nx < 0 {
					nx = 0
				} else if nx > 1 {
					nx = 1
				}
				if ny < 0 {
					ny = 0
				} else if ny > 1 {
					ny = 1
				}
				nextID := len(st.Pins) + 1
				st.Pins = append(st.Pins, corestudio.CanvasPinNote{
					ID:    nextID,
					NormX: nx,
					NormY: ny,
				})
				token := formatStudioPinTokens(st.Pins[len(st.Pins)-1:])
				if a.StudioPromptInput != "" && !strings.HasSuffix(a.StudioPromptInput, " ") {
					a.StudioPromptInput += " "
				}
				a.StudioPromptInput += token
				a.queueToast(ui.Toast{Title: fmt.Sprintf("Placed Pin #%d", nextID), Description: token, Type: "info"})
			}
		}
	}
	overlay.Children(func() {
		b := overlay.Bounds()
		if b.W <= 0 || b.H <= 0 {
			return
		}
		for _, pin := range st.Pins {
			px := float32(pin.NormX) * b.W
			py := float32(pin.NormY) * b.H
			p := pin
			badge := ui.Box(c.Key(fmt.Sprintf("canvas-pin-%d", p.ID))).Absolute().
				Left(px-12).Top(py-12).Size(24, 24).Radius(12).
				Background(tc.Running).BorderWidth(2).BorderColor(tc.MediaOverlayText).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Tooltip(fmt.Sprintf("Pin #%d (%.2f, %.2f) — Click to remove", p.ID, p.NormX, p.NormY))
			badge.Children(func() {
				ui.Text(c, fmt.Sprintf("%d", p.ID)).FontSize(10).FontWeight(700).TextColor(tc.TextInverse)
			})
			if badge.Clicked() {
				filtered := st.Pins[:0]
				for _, item := range st.Pins {
					if item.ID != p.ID {
						filtered = append(filtered, item)
					}
				}
				st.Pins = filtered
			}
		}
	})
}

// renderStudioStageHUD renders the floating bottom-center 36px glassmorphic capsule
// adapting its controls to artifact Kind (3D, Motion, Slides, HTML Art).
func (a *AppUI) renderStudioStageHUD(c *ui.Context, tc theme.ThemeColors, st *StudioState, kind corestudio.ArtifactKind, assetPath string) {
	ui.Row(c.Key("studio-stage-hud-anchor")).Absolute().Left(8).Right(8).Bottom(12).
		Justify(ui.Center).AlignItems(ui.Center).Clip().Children(func() {

		ui.Row(c.Key("studio-stage-hud")).Height(36).Padding(0, 10).Gap(6).Radius(10).MaxWidth(1000).
			Background(tc.HudBg).BorderWidth(1).BorderColor(tc.BorderStrong).AlignItems(ui.Center).Children(func() {

			// Aspect ratio selector
			arLabel := st.AspectRatio
			if arLabel == "" || arLabel == "responsive" {
				arLabel = "Responsive"
			}
			arBtn := ui.Row(c.Key("hud-aspect-btn")).Height(24).Padding(0, 7).Gap(3).Radius(6).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Stage aspect ratio")
			arBtn.Children(func() {
				ui.Text(c, arLabel).FontSize(10.5).FontWeight(600).TextColor(tc.Text)
				ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
			})
			arBtn.Menu(func(m *ui.Menu) {
				for _, opt := range []string{"responsive", "16:9", "9:16", "1:1"} {
					ov := opt
					lbl := ov
					if ov == "responsive" {
						lbl = "Responsive"
					}
					if m.Item(lbl).Chosen() {
						st.AspectRatio = ov
					}
				}
			})

			ui.Box(c).Size(1, 16).Background(tc.BorderSubtle)

			// Domain-specific HUD controls
			switch kind {
			case corestudio.Kind3D:
				camBtn := ui.Row(c.Key("hud-3d-cam")).Height(24).Padding(0, 7).Gap(4).Radius(6).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Camera preset")
				camBtn.Children(func() {
					ui.Icon(c, icons.TablerCompass).Width(12).Height(12).TextColor(tc.IconMuted)
					ui.Text(c, st.CameraPreset).FontSize(10.5).FontWeight(500).TextColor(tc.Text)
					ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
				})
				camBtn.Menu(func(m *ui.Menu) {
					for _, preset := range []string{"Camera 1", "Hero 3/4", "Top Down", "Reset Orbit"} {
						pv := preset
						if m.Item(pv).Chosen() {
							st.CameraPreset = pv
							a.studioWebViewRun("if(window.resetCamera)window.resetCamera();")
						}
					}
				})
				wireBtn := ToggleIconButton(c, tc, icons.TablerLayoutGrid, 13, st.ShowWireframe)
				wireBtn.Tooltip("Toggle wireframe")
				if wireBtn.Clicked() {
					st.ShowWireframe = !st.ShowWireframe
					a.studioWebViewRun(fmt.Sprintf("if(window.forgeStudio&&window.forgeStudio.__applyParam)window.forgeStudio.__applyParam('wireframe',%t);", st.ShowWireframe))
				}
				fps := st.CanvasFPS
				if fps <= 0 {
					fps = 60
				}
				ui.Row(c).Height(20).Padding(0, 6).Radius(4).Background(tc.OkBg).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%d FPS", fps)).FontSize(10).FontWeight(700).TextColor(tc.Ok)
				})

			case corestudio.KindMotion:
				playIc := icons.TablerPlayerPlay
				if st.MotionPlaying {
					playIc = icons.TablerPlayerPause
				}
				playBtn := IconButton(c, tc, playIc, 14)
				playBtn.Tooltip("Play / Pause (Space)")
				if playBtn.Clicked() {
					st.MotionPlaying = !st.MotionPlaying
				}
				ui.Text(c, fmt.Sprintf("%02d:%02d / %02d:%02d",
					int(st.MotionTimeSec)/60, int(st.MotionTimeSec)%60,
					int(st.MotionDuration)/60, int(st.MotionDuration)%60)).
					FontSize(10.5).FontWeight(600).TextColor(tc.Text)
				ui.Slider(c.Key("hud-motion-scrub"), &st.MotionTimeSec, 0, max(st.MotionDuration, 1)).Width(100)
				loopBtn := ToggleIconButton(c, tc, icons.TablerRepeat, 13, st.MotionLoop)
				loopBtn.Tooltip("Loop playback")
				if loopBtn.Clicked() {
					st.MotionLoop = !st.MotionLoop
				}
				recBtn := ui.Row(c.Key("hud-motion-rec")).Height(24).Padding(0, 8).Gap(4).Radius(6).
					Background(tc.DangerBg).BorderWidth(1).BorderColor(tc.Danger.Alpha(0.4)).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Record MP4 / GIF")
				recBtn.Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(tc.Danger)
					ui.Text(c, "Record MP4").FontSize(10).FontWeight(600).TextColor(tc.Danger)
				})
				if recBtn.Clicked() {
					st.ShowExportModal = true
				}
				chkBtn := ui.Row(c.Key("hud-motion-check")).Height(24).Padding(0, 8).Gap(4).Radius(6).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Check Motion determinism & craft rules")
				chkBtn.Children(func() {
					ui.Icon(c, icons.TablerCircleCheck).Width(11).Height(11).TextColor(tc.Ok)
					ui.Text(c, "Check").FontSize(10).FontWeight(600).TextColor(tc.TextMuted)
				})
				if chkBtn.Clicked() && assetPath != "" {
					if raw, err := os.ReadFile(assetPath); err == nil {
						issues := corestudio.LintMotionHTML(string(raw))
						errs, warns := corestudio.CountMotionIssues(issues)
						if errs == 0 && warns == 0 {
							a.queueToast(ui.Toast{Title: "Motion Check Passed", Description: "0 errors, 0 warnings (deterministic)", Type: "success"})
						} else {
							first := issues[0].Code + ": " + issues[0].Message
							a.queueToast(ui.Toast{Title: fmt.Sprintf("Motion Check: %d err, %d warn", errs, warns), Description: first, Type: "warning"})
						}
					}
				}

			case corestudio.KindSlides:
				total := st.SlideCount
				if total <= 0 {
					total = 12
				}
				prevBtn := IconButton(c, tc, icons.TablerChevronLeft, 13)
				if prevBtn.Clicked() && st.SlideIndex > 0 {
					st.SlideIndex--
					a.studioWebViewRun(fmt.Sprintf("if(window.forgeStudio)window.forgeStudio.setSlide(%d);", st.SlideIndex))
				}
				ui.Text(c, fmt.Sprintf("Slide %d / %d", st.SlideIndex+1, total)).
					FontSize(10.5).FontWeight(600).TextColor(tc.Text)
				nextBtn := IconButton(c, tc, icons.TablerChevronRight, 13)
				if nextBtn.Clicked() && st.SlideIndex < total-1 {
					st.SlideIndex++
					a.studioWebViewRun(fmt.Sprintf("if(window.forgeStudio)window.forgeStudio.setSlide(%d);", st.SlideIndex))
				}
				presBtn := ui.Row(c.Key("hud-slides-present")).Height(24).Padding(0, 8).Gap(4).Radius(6).
					Background(tc.RunningBg).BorderWidth(1).BorderColor(tc.Running.Alpha(0.4)).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Present Fullscreen (⌘⇧P)")
				presBtn.Children(func() {
					ui.Icon(c, icons.TablerPresentation).Width(11).Height(11).TextColor(tc.Running)
					ui.Text(c, "Present").FontSize(10).FontWeight(600).TextColor(tc.Running)
				})
				if presBtn.Clicked() {
					st.PresentMode = !st.PresentMode
					a.StudioChatCollapsed = st.PresentMode
				}
			}

			ui.Box(c).Size(1, 16).Background(tc.BorderSubtle)

			// Pin Note toggle
			pinBtn := ToggleIconButton(c, tc, icons.TablerPin, 13, st.PinModeActive)
			pinBtn.Tooltip("Pin Note on Canvas (⌥+Click)")
			if pinBtn.Clicked() {
				st.PinModeActive = !st.PinModeActive
			}

			// Dark/Light studio mat toggle
			matIc := icons.TablerMoon
			if !st.ShowDarkMat {
				matIc = icons.TablerSun
			}
			matBtn := IconButton(c, tc, matIc, 13)
			matBtn.Tooltip("Toggle Dark / Neutral Mat")
			if matBtn.Clicked() {
				st.ShowDarkMat = !st.ShowDarkMat
			}

			// Filmstrip toggle
			stripBtn := ToggleIconButton(c, tc, icons.TablerMovie, 13, st.ShowFilmstrip)
			stripBtn.Tooltip("Toggle Artifact Filmstrip (⌘⇧F)")
			if stripBtn.Clicked() {
				st.ShowFilmstrip = !st.ShowFilmstrip
			}

			// Scene Controls (Live Parameters Inspector)
			ctrlBtn := ui.Row(c.Key("hud-scene-controls")).Height(24).Padding(0, 8).Gap(4).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).
				Tooltip("Open Live Parameters Inspector (⌘\\)")
			if st.ShowInspector {
				ctrlBtn.Background(tc.RunningBg).BorderColor(tc.Running.Alpha(0.45))
			} else {
				ctrlBtn.Background(tc.PaneSubtle).BorderColor(tc.BorderSubtle)
			}
			ctrlBtn.Children(func() {
				col := tc.TextMuted
				if st.ShowInspector {
					col = tc.Running
				}
				ui.Icon(c, icons.TablerWand).Width(11).Height(11).TextColor(col)
				ui.Text(c, "Controls").FontSize(10.5).FontWeight(600).TextColor(col)
			})
			if ctrlBtn.Clicked() {
				st.ShowInspector = !st.ShowInspector
			}

			_ = assetPath
		})
	})
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}
