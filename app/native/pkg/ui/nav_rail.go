package ui

import (
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
)

// NavRailWidth is the width of the persistent far-left navigation rail
// (Chat / Board / Automations / Editor at top, Settings gear at bottom).
const NavRailWidth = float32(46)

// renderNavRail draws the persistent far-left icon rail.
func (a *AppUI) renderNavRail(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	topPad := float32(12)
	if runtime.GOOS == "darwin" {
		// Clear macOS traffic lights cleanly when the sidebar is collapsed;
		// when open, traffic lights sit above the left column.
		topPad = 40
	}

	ui.Column(c.Key("nav-left-rail")).Width(NavRailWidth).FillHeight().Shrink(0).
		Padding(topPad, 0, 12, 0).Gap(6).AlignItems(ui.Center).
		Background(tc.Sidebar).BorderWidth(0, 1, 0, 0).BorderColor(tc.SidebarBorder).
		Children(func() {
			railBtn := func(key string, ic *ui.SVG, tip string, active bool, onClick func()) {
				btn := ui.Box(c.Key("zrail-"+key)).Size(32, 32).Radius(9).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
				if active {
					btn.Background(tc.SidebarRowActive)
				} else if btn.Hovered() {
					btn.Background(tc.SidebarRowHover)
				}
				btn.Children(func() {
					fg := tc.SidebarMutedForeground
					if active || btn.Hovered() {
						fg = tc.SidebarForeground
					}
					ui.Icon(c, ic).Width(17).Height(17).TextColor(fg)
				})
				if btn.Clicked() {
					onClick()
				}
			}

			inChat := a.Mode == ModeAgent && a.AgentViewMode == AgentViewChat && !a.IsGitClientOpen && !a.EditorPaneOpen
			inBoard := a.Mode == ModeAgent && a.AgentViewMode == AgentViewBoard
			inAuto := a.Mode == ModeAgent && a.AgentViewMode == AgentViewAutomations

			railBtn("chat", icons.TablerBot, "Agent Chat", inChat, func() {
				a.setMode(ModeAgent)
				a.IsGitClientOpen = false
				a.EditorPaneOpen = false
				a.AgentViewMode = AgentViewChat
				a.ActiveTaskKind = "agent"
			})
			railBtn("bots", icons.TablerUsers, "Bots", a.Mode == ModeBots, func() {
				a.setMode(ModeBots)
				a.IsGitClientOpen = false
				a.EditorPaneOpen = false
				if a.Bots != nil && a.BotGroups != nil {
					if g := a.BotGroups.EnsureDefaultGroup(a.Bots.List()); g != nil && a.ActiveBotGroupID == "" {
						a.ActiveBotGroupID = g.ID
						a.BotsNavSection = "group"
					}
				}
			})
			railBtn("board", icons.TablerLayoutKanban, "Board", inBoard, func() {
				a.IsGitClientOpen = false
				a.ActiveTaskKind = "agent"
				a.openBoardSurface()
			})
			railBtn("automations", icons.TablerClock, "Automations", inAuto, func() {
				a.ActiveTaskKind = "agent"
				a.openAutomationsSurface()
			})
			railBtn("editor", icons.TablerCode, "Editor Mode", a.Mode == ModeEditor, func() {
				a.setMode(ModeEditor)
				a.IsGitClientOpen = false
				a.ShowLeftSidebar = true
				a.ShowRightDrawer = false
				a.EditorActivity = ActivityExplorer
			})

			ui.Box(c).Grow(1)

			railBtn("settings", icons.TablerSettings, "Settings (⌘,)", a.Mode == ModeSettings, func() {
				a.openSettings(settings.SettingsTabGeneral)
			})
		})
}
