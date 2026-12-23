package ui

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// NavRailWidth is the width of the ForgeADE v2 Branded Adaptive Rail (56px).
const NavRailWidth = theme.RailWidthV2

// renderNavRail draws the 4-zone ForgeADE v2 Branded Adaptive Rail:
//
//	Zone A: Window Cap (macOS traffic lights) + ForgeADE Brand Squircle (⌘K)
//	Zone B: 4 Mode Switcher (Agents ⌘1, Bots ⌘2, Board ⌘3, Code ⌘4) + live dots
//	Zone C: Mode-Adaptive Middle Slot (Sessions / Editor Flyouts / Minimal)
//	Zone D: Pinned Utility Footer (Quota Donut Ring, SSH Health Icon, Settings)
func (a *AppUI) renderNavRail(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	topCap := float32(10)
	if runtime.GOOS == "darwin" {
		// CR-02: Unified Top Inset Rule (36px top cap; logo sits cleanly at y=40px below traffic lights).
		topCap = 40
	}

	// Count live background activity for micro-dots on inactive mode icons.
	agentRunning := false
	agentApproval := false
	if a.Agent != nil {
		for _, s := range a.Agent.Sessions {
			if s == nil || s.Archived || s.BotID != "" {
				continue
			}
			if a.sessionNeedsApproval(s) {
				agentApproval = true
			} else if s.Status == "running" || s.Status == "working" || s.Status == "streaming" {
				agentRunning = true
			}
		}
	}
	gitDirtyCount := 0
	if a.Git != nil && a.Workspace != nil && a.Workspace.RootDir != "" {
		gitDirtyCount, _, _ = a.gitDirtySummary()
	}

	ui.Column(c.Key("nav-left-rail")).Width(NavRailWidth).FillHeight().Shrink(0).
		Padding(topCap, 0, 10, 0).Gap(5).AlignItems(ui.Center).
		Background(tc.Rail).
		Children(func() {
			// CR-02: Vertical divider begins at y=36px so it never bisects macOS traffic lights.
			ui.Box(c).Absolute().Right(0).Top(36).Bottom(0).Width(1).Background(tc.BorderSubtle)
			// Zone A: Brand Anchor (click -> ⌘K Command Palette, right-click -> quick actions)
			brand := ui.Box(c.Key("v2-rail-brand")).Size(34, 34).Radius(9).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.RunningBg).BorderWidth(1).BorderColor(tc.Running.Alpha(0.32)).
				Tooltip("ForgeADE — Command & Workspace Launcher (⌘K)")
			brand.Children(func() {
				ui.Icon(c, icons.TablerSparkles).Width(17).Height(17).TextColor(tc.Running)
			})
			if brand.Clicked() && a.Palette != nil {
				a.Palette.Toggle()
			}
			brand.ContextMenu(func(m *ui.Menu) {
				if m.Item("Command Palette (⌘K)").Chosen() && a.Palette != nil {
					a.Palette.Toggle()
				}
				if m.Item("Toggle Light / Dark Theme").Chosen() && a.ThemeMgr != nil {
					if a.ThemeMgr.IsDark() {
						a.ThemeMgr.Appearance = "light"
					} else {
						a.ThemeMgr.Appearance = "dark"
					}
				}
				if m.Item("Workspace Switcher").Chosen() {
					a.OpenProjectSwitcherModal()
				}
			})

			ui.Box(c).Height(2)

			// Zone B: 4 Mode Switcher
			railBtn := func(key string, ic *ui.SVG, tip string, active bool, dotColor *ui.Color, onClick func()) {
				btn := ui.Box(c.Key("zrail-"+key)).Size(40, 36).Radius(theme.RadiusCardV2).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
				if active {
					btn.Background(tc.Active)
				} else if btn.Hovered() {
					btn.Background(tc.Hover)
				}
				btn.Children(func() {
					if active {
						ui.Box(c).Absolute().Left(-8).Top(7).Bottom(7).Width(2.5).Radius(2).Background(tc.Running)
					}
					fg := tc.TextMuted
					if active || btn.Hovered() {
						fg = tc.Text
					}
					ui.Icon(c, ic).Width(17).Height(17).TextColor(fg)
					if dotColor != nil && !active {
						ui.Box(c).Absolute().Top(5).Right(6).Size(6, 6).Radius(3).Background(*dotColor)
					}
				})
				if btn.Clicked() {
					onClick()
				}
			}

			inChat := a.Mode == ModeAgent && a.AgentViewMode == AgentViewChat && !a.IsGitClientOpen && !a.EditorPaneOpen
			inBoard := a.Mode == ModeAgent && a.AgentViewMode == AgentViewBoard

			var agentDot *ui.Color
			if agentApproval {
				d := tc.Warn
				agentDot = &d
			} else if agentRunning {
				d := tc.Running
				agentDot = &d
			}

			railBtn("chat", icons.TablerBolt, "Agents (⌘1)", inChat, agentDot, func() {
				a.setMode(ModeAgent)
				a.IsGitClientOpen = false
				a.EditorPaneOpen = false
				a.AgentViewMode = AgentViewChat
				a.ActiveTaskKind = "agent"
			})
			railBtn("bots", icons.TablerUsers, "Bots (⌘2)", a.Mode == ModeBots, nil, func() {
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
			railBtn("board", icons.TablerLayoutKanban, "Board (⌘3)", inBoard, nil, func() {
				a.IsGitClientOpen = false
				a.ActiveTaskKind = "agent"
				a.openBoardSurface()
			})
			railBtn("editor", icons.TablerCode, "Code Editor (⌘4)", a.Mode == ModeEditor, nil, func() {
				a.enterEditorModeFromRail()
			})

			// Thin divider before Zone C
			ui.Box(c).Width(24).Height(1).Background(tc.BorderSubtle).Margin(4, 0)

			// Zone C: Mode-Adaptive Middle Slot (CR-01: strict guard so session monograms ONLY render in ModeAgent chat)
			ui.Column(c.Key("v2-rail-middle")).Grow(1).FillWidth().AlignItems(ui.Center).Gap(5).Clip().Children(func() {
				switch {
				case a.Mode == ModeAgent && a.AgentViewMode != AgentViewBoard:
					// History Flyout trigger (⌘H)
					histBtn := ui.Box(c.Key("v2-rail-history")).Size(34, 34).Radius(theme.RadiusCardV2).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
						Tooltip("Session History (⌘H)")
					if a.ShowSessionHistoryFlyout {
						histBtn.Background(tc.Active)
					} else if histBtn.Hovered() {
						histBtn.Background(tc.Hover)
					}
					histBtn.Children(func() {
						ui.Icon(c, icons.TablerHistory).Width(16).Height(16).TextColor(tc.TextMuted)
					})
					if histBtn.Clicked() {
						a.ShowSessionHistoryFlyout = !a.ShowSessionHistoryFlyout
						if a.ShowSessionHistoryFlyout {
							a.ShowQuotaPopover = false
							a.ShowSSHPopover = false
						}
					}

					// Unlimited scrollable Workspace / Project Shortcuts (pinned + most-opened / recent).
					// Hover shows recent session history popover; right-click to remove from shortcuts.
					shortcuts := a.collectRailProjectShortcuts()
					if len(shortcuts) > 0 {
						ui.Scroll(c.Key("v2-rail-proj-scroll")).Grow(1).FillWidth().Scrollbars(false).Children(func() {
							ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(5).Padding(2, 0).Children(func() {
								activeWS := ""
								if a.Workspace != nil {
									activeWS = a.Workspace.RootDir
								}
								for _, grp := range shortcuts {
									g := grp
									isAct := false
									hasRunning := false
									hasApproval := false
									for _, s := range g.Sessions {
										if s == nil || s.Archived {
											continue
										}
										if a.Agent != nil && a.Agent.ActiveSessionID == s.ID && inChat {
											isAct = true
										}
										if a.sessionNeedsApproval(s) {
											hasApproval = true
										} else if s.Status == "running" || s.Status == "working" || s.Status == "streaming" {
											hasRunning = true
										}
									}
									if !isAct && g.FolderPath != "" && activeWS != "" && sameWorkspacePath(activeWS, g.FolderPath) && inChat {
										isAct = true
									}
									sq := ui.Box(c.Key("v2-proj-"+g.ProjectName)).Size(34, 34).Radius(9).
										AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
									if isAct {
										sq.Background(tc.Elevated).BorderWidth(1).BorderColor(tc.FocusPaneRing)
									} else if sq.Hovered() || strings.EqualFold(a.RailHoverProject, g.ProjectName) {
										sq.Background(tc.Hover).BorderWidth(1).BorderColor(tc.Border)
									} else {
										sq.Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle)
									}
									if sq.Hovered() {
										a.RailHoverProject = g.ProjectName
										a.RailHoverY = sq.Bounds().Y
										a.RailHoverAt = time.Now()
									}
									sq.Children(func() {
										a.renderRailProjectLogo(c, tc, g)
										var sDot *ui.Color
										if hasApproval {
											d := tc.Warn
											sDot = &d
										} else if hasRunning {
											d := tc.Running
											sDot = &d
										}
										if sDot != nil {
											ui.Box(c).Absolute().Top(-2).Right(-2).Size(8, 8).Radius(4).
												Background(*sDot).BorderWidth(1.5).BorderColor(tc.Rail)
										}
									})
									if sq.Clicked() {
										a.openRailProject(g)
									}
									sq.ContextMenu(func(m *ui.Menu) {
										if m.Item("New task in " + g.ProjectName).Chosen() {
											a.RailHoverProject = ""
											a.NewAgentTaskInProject(g.ProjectName, g.FolderPath)
										}
										if m.Item("Change project icon…").Chosen() {
											a.RailHoverProject = ""
											a.openProjectIconModal(g.ProjectName)
										}
										m.Separator()
										if m.Item("Remove from Shortcuts").Danger().Chosen() {
											a.removeProjectFromRailShortcut(g.ProjectName)
										}
									})
								}
							})
						})
					}

					// New Session (+)
					newBtn := ui.Box(c.Key("v2-rail-new-sess")).Size(34, 34).Radius(9).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
						BorderWidth(1).BorderColor(tc.BorderSubtle).Tooltip("New Agent Session (⌘N)")
					if newBtn.Hovered() {
						newBtn.Background(tc.Hover).BorderColor(tc.BorderStrong)
					}
					newBtn.Children(func() {
						ui.Icon(c, icons.TablerPlus).Width(15).Height(15).TextColor(tc.TextMuted)
					})
					if newBtn.Clicked() {
						a.handleNewTask()
					}

				case a.Mode == ModeEditor:
					edBtn := func(key string, ic *ui.SVG, tip string, active bool, badge int, onClick func()) {
						b := ui.Box(c.Key("v2-edrail-"+key)).Size(36, 34).Radius(theme.RadiusCardV2).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
						if active {
							b.Background(tc.Active)
						} else if b.Hovered() {
							b.Background(tc.Hover)
						}
						b.Children(func() {
							fg := tc.TextMuted
							if active {
								fg = tc.Text
							}
							ui.Icon(c, ic).Width(16).Height(16).TextColor(fg)
							if badge > 0 {
								lbl := fmt.Sprintf("%d", badge)
								if badge > 99 {
									lbl = "99+"
								}
								ui.Row(c).Absolute().Top(2).Right(2).Height(13).MinWidth(13).Padding(0, 3).Radius(999).
									Background(tc.Warn).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
									ui.Text(c, lbl).FontSize(8.5).FontWeight(700).TextColor(tc.TextInverse)
								})
							}
						})
						if b.Clicked() {
							onClick()
						}
					}
					// Removed redundant Folder icon in Editor rail (Files lives in Editor sidebar & ⌘B).
					edBtn("git", icons.TablerGitBranch, "Git Client (⇧⌘G)", a.IsGitClientOpen, gitDirtyCount, func() {
						a.IsGitClientOpen = !a.IsGitClientOpen
						if a.IsGitClientOpen {
							if a.Git != nil && a.EditorWorkspacePath != "" {
								a.Git.SetWorkspace(a.EditorWorkspacePath)
								a.Git.RefreshAsync()
							}
							a.loadGitRemoteURL()
						}
					})
					edBtn("search", icons.TablerSearch, "Search (⇧⌘F)", a.ShowLeftSidebar && !a.IsGitClientOpen && a.EditorActivity == ActivitySearch, 0, func() {
						a.IsGitClientOpen = false
						a.EditorActivity = ActivitySearch
						a.EditorSidebarTab = "search"
						a.ShowLeftSidebar = true
					})

				default:
					// Bots / Board: minimal sidebar toggle only (no session history clutter).
					tog := ui.Box(c.Key("v2-rail-sb-tog")).Size(34, 34).Radius(theme.RadiusCardV2).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Toggle Panel (⌘B)")
					if tog.Hovered() {
						tog.Background(tc.Hover)
					}
					tog.Children(func() {
						ui.Icon(c, icons.TablerPanelLeft).Width(16).Height(16).TextColor(tc.TextMuted)
					})
					if tog.Clicked() {
						if a.Mode == ModeBots {
							a.BotsLeftSidebarHidden = !a.BotsLeftSidebarHidden
						} else {
							a.ShowLeftSidebar = !a.ShowLeftSidebar
						}
					}
				}
			})

			// Thin divider before Zone D
			ui.Box(c).Width(24).Height(1).Background(tc.BorderSubtle).Margin(2, 0)

			// Zone D: Pinned Utility Footer (Music Player, Quota Donut Ring, SSH Health, Settings)
			if a.Engine != nil && a.Engine.MusicMgr != nil {
				mgr := a.Engine.MusicMgr
				snap := mgr.Snapshot()
				isPlaying := snap.Playing && !snap.Paused
				trackTitle := "Music Player"
				if snap.CurrentIdx >= 0 && snap.CurrentIdx < len(snap.Tracks) {
					trackTitle = snap.Tracks[snap.CurrentIdx].Title
				}
				ppTip := "Play Music"
				ppIcon := icons.TablerPlayerPlay
				ppColor := tc.TextMuted
				if isPlaying {
					ppTip = "Pause: " + trackTitle
					ppIcon = icons.TablerPlayerPause
					ppColor = tc.Accent
				} else if len(snap.Tracks) > 0 {
					ppTip = "Play: " + trackTitle
				}

				ui.Column(c.Key("v2-rail-music-box")).Width(36).Padding(2, 0).Gap(2).Radius(theme.RadiusCardV2).
					AlignItems(ui.Center).Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
					ppBtn := ui.Box(c.Key("v2-rail-music-pp")).Size(30, 22).Radius(6).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(ppTip)
					if ppBtn.Hovered() {
						ppBtn.Background(tc.Hover)
					}
					ppBtn.Children(func() {
						ui.Icon(c, ppIcon).Width(12).Height(12).TextColor(ppColor)
					})
					if ppBtn.Clicked() {
						if len(snap.Tracks) == 0 {
							a.ShowMusicModal = true
						} else {
							_ = mgr.TogglePlayPause()
						}
					}

					openTip := "Open Music Player"
					if trackTitle != "Music Player" {
						openTip = trackTitle + " — Open Player"
					}
					musBtn := ui.Box(c.Key("v2-rail-music-open")).Size(30, 22).Radius(6).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(openTip)
					if a.ShowMusicModal {
						musBtn.Background(tc.Active)
					} else if musBtn.Hovered() {
						musBtn.Background(tc.Hover)
					}
					musBtn.Children(func() {
						icCol := tc.TextMuted
						if isPlaying || a.ShowMusicModal {
							icCol = tc.Accent
						}
						ui.Icon(c, icons.TablerMusic).Width(12).Height(12).TextColor(icCol)
						if isPlaying {
							ui.Box(c).Absolute().Top(2).Right(4).Size(5, 5).Radius(3).Background(tc.Ok)
						}
					})
					if musBtn.Clicked() {
						a.ShowMusicModal = !a.ShowMusicModal
					}
					musBtn.ContextMenu(func(m *ui.Menu) {
						lbl := "Play"
						if isPlaying {
							lbl = "Pause"
						}
						if m.Item(lbl).Chosen() {
							if len(snap.Tracks) == 0 {
								a.ShowMusicModal = true
							} else {
								_ = mgr.TogglePlayPause()
							}
						}
						if len(snap.Tracks) > 1 {
							if m.Item("Next Track").Chosen() {
								_ = mgr.Next()
							}
						}
						m.Separator()
						if m.Item("Open Music Player").Chosen() {
							a.ShowMusicModal = true
						}
					})
				})
			}

			a.renderQuotaRingButton(c, tc)

			connected, host := a.activeSSHHostStatus()
			sshTip := "Local environment — click to configure SSH"
			if connected {
				sshTip = fmt.Sprintf("SSH connected: %s", host)
			}
			sshBtn := ui.Box(c.Key("v2-rail-ssh")).Size(34, 32).Radius(theme.RadiusCardV2).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(sshTip)
			if a.ShowSSHPopover {
				sshBtn.Background(tc.Active)
			} else if sshBtn.Hovered() {
				sshBtn.Background(tc.Hover)
			}
			sshBtn.Children(func() {
				ui.Icon(c, icons.TablerTerminal).Width(15).Height(15).TextColor(tc.TextMuted)
				dotCol := tc.TextMuted.Alpha(0.6)
				if connected {
					dotCol = tc.Ok
				}
				ui.Box(c).Absolute().Top(5).Right(6).Size(6, 6).Radius(3).Background(dotCol)
			})
			if sshBtn.Clicked() {
				a.ShowSSHPopover = !a.ShowSSHPopover
				if a.ShowSSHPopover {
					a.ShowQuotaPopover = false
					a.ShowSessionHistoryFlyout = false
				}
			}

			railBtn("settings", icons.TablerSettings, "Settings (⌘,)", a.Mode == ModeSettings, nil, func() {
				a.openSettings(settings.SettingsTabGeneral)
			})
		})
}

// enterEditorModeFromRail opens standalone Editor Mode, inheriting the active
// workspace when EditorWorkspacePath is unset or points to a missing local path.
func (a *AppUI) enterEditorModeFromRail() {
	edPath := strings.TrimSpace(a.EditorWorkspacePath)
	edValid := edPath != ""
	if edValid && !strings.HasPrefix(edPath, "ssh://") {
		if fi, err := os.Stat(edPath); err != nil || !fi.IsDir() {
			edValid = false
		}
	}
	if !edValid && a.Workspace != nil && strings.TrimSpace(a.Workspace.RootDir) != "" {
		a.EditorWorkspacePath = a.Workspace.RootDir
	}
	a.setMode(ModeEditor)
	a.IsGitClientOpen = false
	a.ShowLeftSidebar = true
	a.ShowRightDrawer = false
	if a.EditorActivity != ActivitySearch && a.EditorActivity != ActivityDatabase {
		a.EditorActivity = ActivityExplorer
	}
	if a.Git != nil && a.EditorWorkspacePath != "" {
		a.Git.SetWorkspace(a.EditorWorkspacePath)
		a.Git.RefreshAsync()
	}
	if a.EditorSidebarTab == "" {
		a.EditorSidebarTab = "files"
	}
}
