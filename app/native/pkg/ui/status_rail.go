package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderFloatingStatusRail renders a quiet vertical status rail anchored at the
// top-right of the chat pane (Subagents, Background Shells, and Workspace Changes).
func (a *AppUI) renderFloatingStatusRail(c *ui.Context, tc theme.ThemeColors, sess *agent.AgentSession) {
	if sess == nil || a.Agent == nil {
		return
	}
	subCount := 0
	for _, s := range a.Agent.AllSessions() {
		if s != nil && s.ParentSessionID == sess.ID {
			subCount++
		}
	}
	bgCount := 0
	if a.Engine != nil && a.Engine.ShellMgr != nil {
		bgCount = len(a.Engine.ShellMgr.List())
	}
	_, _, fileCount := a.refreshChatDiffStatDebounced(a.activeWorkspaceRoot(), a.Agent.StreamingSnapshot())

	if subCount == 0 && bgCount == 0 && fileCount == 0 {
		return
	}

	unseenChanges := fileCount > 0 && fileCount != a.ChangesSeenFileCount
	if a.ShowRightDrawer && a.RightDrawerTab == RightTabChanges {
		a.ChangesSeenFileCount = fileCount
		unseenChanges = false
	}

	rail := ui.Column(c.Key("chat-status-rail")).Absolute().
		Top(12).Right(12).Gap(4).Padding(4).Radius(10).
		Background(tc.Surface.Alpha(0.92)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75))
	rail.Children(func() {
		segment := func(key string, ic *ui.SVG, count int, tip string, showDot bool, onClick func()) {
			btn := ui.Row(c.Key("rail-seg-"+key)).Height(26).Padding(0, 8).Gap(5).Radius(7).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
			if btn.Hovered() {
				btn.Background(tc.Text.Alpha(0.06))
			}
			btn.Children(func() {
				ui.Icon(c, ic).Width(12).Height(12).TextColor(tc.IconMuted)
				ui.Text(c, fmt.Sprintf("%d", count)).FontSize(11).FontWeight(600).TextColor(tc.Text)
				if showDot {
					ui.Box(c).Size(6, 6).Radius(3).Background(tc.Accent)
				}
			})
			if btn.Clicked() {
				onClick()
			}
		}

		if subCount > 0 {
			segment("subs", icons.TablerBot, subCount, fmt.Sprintf("%d child agents", subCount), false, func() {
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabSubagent
			})
		}
		if bgCount > 0 {
			segment("shells", icons.TablerTerminal, bgCount, fmt.Sprintf("%d background shells", bgCount), false, func() {
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabTerminal
			})
		}
		if fileCount > 0 {
			segment("changes", icons.TablerGitBranch, fileCount, fmt.Sprintf("%d modified files", fileCount), unseenChanges, func() {
				a.ChangesSeenFileCount = fileCount
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabChanges
			})
		}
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
