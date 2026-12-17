package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	internalgit "github.com/hasdev/forge-ade/core/git"
)

func (a *AppUI) collectStatusRailCounts(sess *agent.AgentSession) (subCount, subRunning, subFailed, bgCount int, changedFiles []internalgit.FileStatus, changesFP string, hasConflicts bool) {
	if sess == nil || a.Agent == nil {
		return
	}
	for _, s := range a.Agent.AllSessions() {
		if s != nil && s.ParentSessionID == sess.ID {
			subCount++
			switch s.Status {
			case "running", "working", "streaming":
				subRunning++
			case "error", "failed":
				subFailed++
			}
		}
	}
	if a.Engine != nil && a.Engine.ShellMgr != nil {
		bgCount = len(a.Engine.ShellMgr.List())
	}
	if a.Git != nil && a.Git.RootDir != "" {
		snap := a.Git.Snapshot()
		hasConflicts = len(snap.Conflicts) > 0
		seen := make(map[string]struct{})
		for _, f := range snap.Unstaged {
			if _, ok := seen[f.Path]; !ok {
				seen[f.Path] = struct{}{}
				changedFiles = append(changedFiles, f)
			}
		}
		for _, f := range snap.Untracked {
			if _, ok := seen[f.Path]; !ok {
				seen[f.Path] = struct{}{}
				changedFiles = append(changedFiles, f)
			}
		}
		for _, f := range snap.Staged {
			if _, ok := seen[f.Path]; !ok {
				seen[f.Path] = struct{}{}
				changedFiles = append(changedFiles, f)
			}
		}
		if len(changedFiles) > 0 {
			parts := make([]string, 0, len(changedFiles))
			for _, f := range changedFiles {
				parts = append(parts, fmt.Sprintf("%s:%d:%d:%s", f.Path, f.Additions, f.Deletions, f.Status))
			}
			sort.Strings(parts)
			changesFP = strings.Join(parts, "|")
		}
	}
	return
}

// statusRailRightGutter returns 72px when the chat pane is narrower than 892px
// and the status rail is visible, preventing the floating rail from overlapping messages.
func (a *AppUI) statusRailRightGutter(c *ui.Context, sess *agent.AgentSession) float32 {
	if a == nil || sess == nil {
		return 0
	}
	winW, _ := c.Size()
	if winW >= 892 {
		return 0
	}
	subCount, _, _, bgCount, changedFiles, _, _ := a.collectStatusRailCounts(sess)
	if subCount == 0 && bgCount == 0 && len(changedFiles) == 0 {
		return 0
	}
	return 72
}

// renderFloatingStatusRail renders a quiet vertical status rail anchored at the
// top-right of the chat pane (Subagents, Background Shells, and Workspace Changes).
func (a *AppUI) renderFloatingStatusRail(c *ui.Context, tc theme.ThemeColors, sess *agent.AgentSession) {
	if sess == nil || a.Agent == nil {
		return
	}
	subCount, subRunning, subFailed, bgCount, changedFiles, changesFP, hasConflicts := a.collectStatusRailCounts(sess)
	changesCount := len(changedFiles)

	if subCount == 0 && bgCount == 0 && changesCount == 0 && !a.StatusRailChangesOpen {
		return
	}

	if a.statusRailChangesSeenFP == nil {
		a.statusRailChangesSeenFP = make(map[string]string)
	}
	if a.ShowRightDrawer && a.RightDrawerTab == RightTabChanges && changesFP != "" {
		a.statusRailChangesSeenFP[sess.ID] = changesFP
	}
	hasUnseenChanges := changesCount > 0 && changesFP != "" && a.statusRailChangesSeenFP[sess.ID] != changesFP

	rail := ui.Column(c.Key("chat-status-rail")).Absolute().
		Top(12).Right(12).Gap(3).Padding(3).Radius(14).
		Background(tc.Muted.Alpha(0.95)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.85))
	rail.Children(func() {
		segment := func(key string, ic *ui.SVG, count int, tip string, dotColor *ui.Color, active bool, onClick func()) {
			btn := ui.Row(c.Key("rail-seg-"+key)).Height(26).Padding(0, 8).Gap(5).Radius(11).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
			if active {
				ApplyKeycapSurface(btn, tc)
			} else if btn.Hovered() {
				btn.Background(tc.Text.Alpha(0.06))
			}
			btn.Children(func() {
				iconColor := tc.IconMuted
				if active || btn.Hovered() {
					iconColor = tc.Text
				}
				ui.Icon(c, ic).Width(13).Height(13).TextColor(iconColor)
				ui.Text(c, FormatRailCount(count)).FontSize(11).Font("monospace").FontWeight(600).TextColor(tc.Text)
				if dotColor != nil {
					ui.Box(c).Size(6, 6).Radius(3).Background(*dotColor)
				}
			})
			if btn.Clicked() {
				onClick()
			}
		}

		if subCount > 0 {
			var dot *ui.Color
			if subRunning > 0 {
				d := tc.Accent
				dot = &d
			} else if subFailed > 0 {
				d := tc.Error
				dot = &d
			}
			segment("subs", icons.TablerBot, subCount, fmt.Sprintf("Subagents: %d total (%d running)", subCount, subRunning), dot, false, func() {
				a.StatusRailChangesOpen = false
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabSubagent
			})
		}
		if bgCount > 0 {
			d := tc.Accent
			segment("shells", icons.TablerTerminal, bgCount, fmt.Sprintf("%d background shells", bgCount), &d, false, func() {
				a.StatusRailChangesOpen = false
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabTerminal
			})
		}
		if changesCount > 0 || a.StatusRailChangesOpen {
			var dot *ui.Color
			if hasConflicts {
				d := tc.Error
				dot = &d
			} else if hasUnseenChanges {
				d := tc.Accent
				dot = &d
			}
			segment("changes", icons.TablerFileDiff, changesCount, fmt.Sprintf("%d changed files · Open list", changesCount), dot, a.StatusRailChangesOpen, func() {
				a.StatusRailChangesOpen = !a.StatusRailChangesOpen
				a.StatusRailDiscardConfirm = false
				if a.StatusRailChangesOpen && changesFP != "" {
					a.statusRailChangesSeenFP[sess.ID] = changesFP
				}
			})
		}
	})

	if a.StatusRailChangesOpen {
		a.renderStatusRailChangesPopover(c, tc, changedFiles)
	}
}

func (a *AppUI) renderStatusRailChangesPopover(c *ui.Context, tc theme.ThemeColors, files []internalgit.FileStatus) {
	pop := ui.Column(c.Key("rail-changes-popover")).Absolute().
		Top(12).Right(82).Width(296).Padding(10).Gap(8).Radius(12).
		Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border)
	pop.Children(func() {
		// Header
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, "Changes").FontSize(12.5).FontWeight(600).TextColor(tc.Text).Grow(1)
			ui.Text(c, fmt.Sprintf("%d files, uncommitted", len(files))).FontSize(10.5).TextColor(tc.TextMuted)
			closeBtn := ui.Row(c.Key("rail-chg-close")).Size(20, 20).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			closeBtn.Children(func() {
				ui.Icon(c, icons.TablerX).Width(11).Height(11).TextColor(tc.IconMuted)
			})
			if closeBtn.Hovered() {
				closeBtn.Background(tc.Text.Alpha(0.06))
			}
			if closeBtn.Clicked() {
				a.StatusRailChangesOpen = false
				a.StatusRailDiscardConfirm = false
			}
		})

		if len(files) == 0 {
			ui.Text(c, "No uncommitted changes").FontSize(11.5).TextColor(tc.TextMuted).Padding(6, 0)
		} else {
			limit := len(files)
			if limit > 4 {
				limit = 4
			}
			ui.Column(c).Gap(2).Children(func() {
				for i := 0; i < limit; i++ {
					f := files[i]
					row := ui.Row(c.Key("rail-chg-"+f.Path)).Height(28).Padding(0, 6).Gap(6).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(tc.Text.Alpha(0.05))
					}
					row.Children(func() {
						icons.RenderFileIcon(c, f.Path, 13, tc.IconMuted)
						ui.Text(c, filepath.Base(f.Path)).FontSize(11.5).TextColor(tc.SecondaryForeground).Grow(1).SingleLine()
						DiffStatText(c, tc, int(f.Additions), int(f.Deletions))
					})
					if row.Clicked() {
						a.SelectedDiffPath = f.Path
						a.ShowRightDrawer = true
						a.RightDrawerTab = RightTabChanges
						a.StatusRailChangesOpen = false
					}
				}
				if len(files) > 4 {
					moreBtn := ui.Row(c.Key("rail-chg-more")).Height(24).Padding(0, 6).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if moreBtn.Hovered() {
						moreBtn.Background(tc.Text.Alpha(0.04))
					}
					moreBtn.Children(func() {
						ui.Text(c, fmt.Sprintf("Show %d more in Git…", len(files)-4)).FontSize(11).TextColor(tc.Accent)
					})
					if moreBtn.Clicked() {
						a.ShowRightDrawer = true
						a.RightDrawerTab = RightTabChanges
						a.StatusRailChangesOpen = false
					}
				}
			})
		}

		// Footer
		isStreaming := a.Agent != nil && a.Agent.StreamingSnapshot()
		ui.Row(c).Padding(4, 0, 0, 0).Gap(6).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
			if a.StatusRailDiscardConfirm && len(files) > 0 {
				ui.Text(c, fmt.Sprintf("Discard %d files?", len(files))).FontSize(11).FontWeight(500).TextColor(tc.Error).Grow(1)
				cancelBtn := ui.Row(c.Key("rail-discard-cancel")).Height(24).Padding(0, 8).Radius(6).
					BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				cancelBtn.Children(func() {
					ui.Text(c, "Cancel").FontSize(11).TextColor(tc.Text)
				})
				if cancelBtn.Clicked() {
					a.StatusRailDiscardConfirm = false
				}
				confirmBtn := ui.Row(c.Key("rail-discard-ok")).Height(24).Padding(0, 8).Radius(6).
					Background(tc.Error).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				confirmBtn.Children(func() {
					ui.Text(c, "Discard").FontSize(11).FontWeight(600).TextColor(tc.ErrorForeground)
				})
				if confirmBtn.Clicked() && a.Git != nil {
					gm := a.Git
					paths := make([]string, 0, len(files))
					for _, f := range files {
						paths = append(paths, f.Path)
					}
					a.StatusRailDiscardConfirm = false
					go func() {
						for _, p := range paths {
							gm.Discard(p)
						}
					}()
				}
			} else {
				if len(files) > 0 && !isStreaming && a.Git != nil {
					discBtn := ui.Row(c.Key("rail-discard-btn")).Height(24).Padding(0, 6).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if discBtn.Hovered() {
						discBtn.Background(tc.Error.Alpha(0.10))
					}
					discBtn.Children(func() {
						ui.Text(c, "Discard all").FontSize(11).FontWeight(500).TextColor(tc.Error)
					})
					if discBtn.Clicked() {
						a.StatusRailDiscardConfirm = true
					}
				}
				ui.Box(c).Grow(1)
				openBtn := ui.Row(c.Key("rail-open-git")).Height(24).Padding(0, 10).Radius(6).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if openBtn.Hovered() {
					openBtn.Background(tc.Text.Alpha(0.06))
				}
				openBtn.Children(func() {
					ui.Text(c, "Open in Git").FontSize(11).FontWeight(500).TextColor(tc.Text)
				})
				if openBtn.Clicked() {
					a.ShowRightDrawer = true
					a.RightDrawerTab = RightTabChanges
					a.StatusRailChangesOpen = false
				}
			}
		})
	})
}

// renderDelayedSkeleton renders placeholder loading bars only after 400ms to
// prevent visual flicker on fast local operations.
func renderDelayedSkeleton(c *ui.Context, tc theme.ThemeColors, startedAt time.Time, widths ...float32) {
	if startedAt.IsZero() || time.Since(startedAt) < 400*time.Millisecond {
		return
	}
	ui.Column(c.Key("delayed-skeleton")).Gap(8).Padding(12, 0).Children(func() {
		for i, w := range widths {
			ui.Box(c.Key(fmt.Sprintf("skel-%d", i))).Width(w).Height(12).Radius(4).Background(tc.Text.Alpha(0.08))
		}
	})
}
