package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// renderStudioChatPanel renders the revamped CR-S03 AI Co-Creator left panel:
// - Compact 34px header (✦ AI Co-Creator, model/version badge, « collapse ⌘B)
// - Visual Snapshot Cards for the active artifact's versions (no raw absolute paths)
// - Embedded real Agent Chat transcript with token telemetry tucked in hover popover
// - Creative context targeting pill (Target: Active Canvas / Layer X) + Pin on Canvas
func (a *AppUI) renderStudioChatPanel(c *ui.Context, tc theme.ThemeColors, width float32) {
	st := a.studioState()
	active := st.activeManifest()

	ui.Column(c.Key("studio-v2-chat-panel")).Width(width).FillHeight().Shrink(0).
		Background(tc.Pane).BorderWidth(0, 1, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {

		// ── Compact 36px Header with History, + New Session, and Collapse ──
		ui.Row(c.Key("studio-chat-hdr")).Height(36).Padding(0, 8, 0, 10).Gap(5).AlignItems(ui.Center).
			Background(tc.PaneSubtle).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Clip().Children(func() {
			ui.Icon(c, icons.TablerSparkles).Width(13).Height(13).TextColor(tc.Running).Shrink(0)
			ui.Text(c, "AI Co-Creator").FontSize(12).FontWeight(600).TextColor(tc.Text).SingleLine().Shrink(0)

			verBadge := ""
			if active != nil {
				verBadge = fmt.Sprintf("v%d", active.ActiveVersion)
			}
			modelLabel := "Studio"
			if a.Agent != nil && strings.TrimSpace(a.Agent.ActiveModel) != "" {
				parts := strings.Split(a.Agent.ActiveModel, "/")
				modelLabel = parts[len(parts)-1]
			}
			badgeTxt := modelLabel
			if verBadge != "" {
				badgeTxt += " · " + verBadge
			}
			ui.Row(c).Height(20).Padding(0, 6).Radius(5).Background(tc.RunningBg).
				AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				ui.Text(c, badgeTxt).
					FontSize(10).FontWeight(600).TextColor(tc.Running).MaxWidth(110).SingleLine()
			})

			ui.Box(c).Grow(1).MinWidth(2)

			histBtn := ToggleIconButton(c, tc, icons.TablerHistory, 13, a.ShowLeftSidebar)
			histBtn.Tooltip("Session History")
			if histBtn.Clicked() {
				a.ShowLeftSidebar = !a.ShowLeftSidebar
			}

			newBtn := ui.Row(c.Key("studio-chat-new-session")).Height(24).Padding(0, 7).Gap(3).Radius(6).Shrink(0).
				Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("New Studio Chat Session")
			if newBtn.Hovered() {
				newBtn.Background(tc.Hover)
			}
			newBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(11).Height(11).TextColor(tc.Text)
				ui.Text(c, "New").FontSize(10.5).FontWeight(600).TextColor(tc.Text).SingleLine()
			})
			if newBtn.Clicked() {
				a.handleNewStudioTask()
			}

			collapseBtn := IconButton(c, tc, icons.TablerChevronLeft, 13)
			collapseBtn.Tooltip("Collapse AI Co-Creator (⌘B)")
			if collapseBtn.Clicked() {
				a.StudioChatCollapsed = true
			}
		})

		// ── Visual Snapshot Card Strip (latest version thumbnail + Restore/Diff) ──
		if active != nil && st.Store != nil {
			a.renderStudioLatestSnapshotCard(c, tc, st, active)
		}

		// ── Real Agent Chat Transcript & Composer ──
		ui.Column(c.Key("studio-real-agent-chat-container")).Grow(1).FillHeight().Clip().Children(func() {
			a.renderAgentChat(c)
		})

		// ── Creative Context Targeting Bar (replaces Git Local/branch footer) ──
		ui.Row(c.Key("studio-chat-context-bar")).Height(32).Padding(0, 8).Gap(6).AlignItems(ui.Center).
			Background(tc.PaneSubtle).BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
			targetPill := ui.Row(c.Key("studio-target-pill")).Height(22).Padding(0, 8).Gap(4).Radius(999).
				Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Shrink(1).MinWidth(0)
			targetPill.Children(func() {
				ui.Icon(c, icons.TablerPin).Width(11).Height(11).TextColor(tc.Running)
				ui.Text(c, a.studioTargetBadgeLabel()).FontSize(10.5).FontWeight(500).TextColor(tc.Text).SingleLine()
			})
			if st.SubMode == corestudio.SubModePaint {
				targetPill.Menu(func(m *ui.Menu) {
					if canvas := a.activePaintCanvas(); canvas != nil {
						for _, l := range canvas.ListLayers() {
							lyr := l
							mark := "  "
							if lyr.Active {
								mark = "● "
							}
							if lyr.Locked {
								mark += "🔒 "
							}
							if m.Item(mark + lyr.Name).Chosen() {
								_ = canvas.SelectLayer(lyr.ID)
								st.TargetLayerName = lyr.Name
							}
						}
					}
				})
			}

			ui.Box(c).Grow(1)

			// Pin on Canvas toggle
			if st.SubMode == corestudio.SubModeCanvas {
				pinBtn := ui.Row(c.Key("studio-chat-pin-btn")).Height(22).Padding(0, 7).Gap(4).Radius(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).
					Tooltip("Place spatial pin notes on the canvas (⌥+Click)")
				if st.PinModeActive {
					pinBtn.Background(tc.RunningBg).BorderColor(tc.Running.Alpha(0.5))
				} else {
					pinBtn.Background(tc.Elevated).BorderColor(tc.Border)
				}
				pinBtn.Children(func() {
					col := tc.TextMuted
					if st.PinModeActive {
						col = tc.Running
					}
					ui.Icon(c, icons.TablerPinFilled).Width(10).Height(10).TextColor(col)
					lbl := "Pin"
					if len(st.Pins) > 0 {
						lbl = fmt.Sprintf("Pin (%d)", len(st.Pins))
					}
					ui.Text(c, lbl).FontSize(10).FontWeight(600).TextColor(col).SingleLine()
				})
				if pinBtn.Clicked() {
					st.PinModeActive = !st.PinModeActive
				}
			}

			// Hoverable "Worked · ⓘ" token telemetry pill (keeps raw cost/tokens out of narrow chat)
			infoBtn := ui.Row(c.Key("studio-telemetry-info")).Height(22).Padding(0, 6).Gap(3).Radius(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(a.studioTurnTelemetryTooltip())
			infoBtn.Children(func() {
				ui.Icon(c, icons.TablerInfoCircle).Width(12).Height(12).TextColor(tc.IconMuted)
			})
		})
	})
}

func (a *AppUI) studioTurnTelemetryTooltip() string {
	if a.Agent == nil {
		return "No turn telemetry yet"
	}
	sess := a.Agent.ActiveSession()
	if sess == nil || sess.LastUsage == nil {
		return "No turn telemetry yet"
	}
	u := sess.LastUsage
	if u.CostUSD > 0 || u.InputTokens > 0 || u.OutputTokens > 0 {
		return fmt.Sprintf("Tokens: %dk in / %dk out · Est. $%.4f",
			u.InputTokens/1000, u.OutputTokens/1000, u.CostUSD)
	}
	return "Turn telemetry shown on hover"
}

// renderStudioLatestSnapshotCard displays a compact visual snapshot card inside
// AI Co-Creator with thumbnail, version label, Restore, and Diff micro-actions.
func (a *AppUI) renderStudioLatestSnapshotCard(c *ui.Context, tc theme.ThemeColors, st *StudioState, active *corestudio.ArtifactManifest) {
	vers, _ := st.Store.ListVersions(active.ID)
	if len(vers) == 0 {
		return
	}
	latest := vers[0]
	thumbPath := filepath.Join(st.Store.ArtifactDir(active.ID), latest.ThumbPath)
	if _, err := filepath.Abs(thumbPath); err != nil {
		return
	}
	thumbSrc := st.loadThumb(thumbPath)
	if thumbSrc == nil {
		thumbSrc = st.loadThumb(st.Store.CoverPath(active.ID))
	}

	ui.Row(c.Key("studio-snapshot-card")).Margin(8, 10, 4, 10).Padding(8, 8).Gap(8).Radius(9).
		Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Children(func() {
		thumbW, thumbH := float32(64), float32(36)
		if active.Kind == corestudio.KindPaint {
			thumbW, thumbH = 40, 40
		}
		ui.Box(c).Size(thumbW, thumbH).Radius(5).Background(tc.StudioMat).
			BorderWidth(1).BorderColor(tc.BorderSubtle).Clip().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			if thumbSrc != nil {
				ui.Image(c, thumbSrc).Fit(ui.Cover).Fill()
			} else {
				ui.Text(c, active.Kind.DisplayLabel()).FontSize(8).FontWeight(700).TextColor(tc.TextMuted)
			}
		})

		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			lbl := fmt.Sprintf("v%d · %s", latest.Number, latest.Label)
			ui.Text(c, lbl).FontSize(11).FontWeight(600).TextColor(tc.Text).SingleLine()
			ts := latest.CreatedAt.Format("3:04 PM")
			ui.Text(c, ts).FontSize(10).TextColor(tc.TextMuted).SingleLine()
		})

		ui.Row(c).Gap(4).Shrink(0).Children(func() {
			restBtn := ui.Row(c.Key("studio-snap-restore")).Height(24).Padding(0, 7).Radius(5).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderStrong).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Restore this snapshot")
			if restBtn.Hovered() {
				restBtn.Background(tc.Hover)
			}
			restBtn.Children(func() {
				ui.Text(c, "↺ Restore").FontSize(10).FontWeight(600).TextColor(tc.Text).SingleLine()
			})
			if restBtn.Clicked() {
				if _, err := st.Store.RestoreVersion(active.ID, latest.Number); err == nil {
					st.LoadedPaintArtifactID = ""
					st.LoadedPaintVersion = 0
					a.queueToast(ui.Toast{Title: fmt.Sprintf("Restored v%d", latest.Number), Type: "success"})
				}
			}

			diffBtn := ui.Row(c.Key("studio-snap-diff")).Height(24).Padding(0, 7).Radius(5).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderStrong).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Inspect diff / compare")
			if diffBtn.Hovered() {
				diffBtn.Background(tc.Hover)
			}
			diffBtn.Children(func() {
				ui.Text(c, "⊕ Diff").FontSize(10).FontWeight(600).TextColor(tc.Text).SingleLine()
			})
			if diffBtn.Clicked() {
				if active.Kind == corestudio.KindPaint {
					st.PaintCompareBefore = !st.PaintCompareBefore
				} else {
					st.CanvasViewMode = "split"
				}
			}
		})
	})
}
