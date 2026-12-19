package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/quota"
)

// AgentBottomBarHeight is the slim status & quota strip height.
const AgentBottomBarHeight = float32(24)

// attentionSummary counts all sessions currently awaiting approval/input and
// returns the first one so the user can jump directly to it.
func (a *AppUI) attentionSummary() (int, *agent.AgentSession) {
	if a.Agent == nil {
		return 0, nil
	}
	count := 0
	var first *agent.AgentSession
	for _, s := range a.Agent.Sessions {
		if s == nil || s.Archived {
			continue
		}
		if a.sessionNeedsApproval(s) {
			count++
			if first == nil {
				first = s
			}
		}
	}
	return count, first
}

// renderAgentBottomBar draws the Orca-inspired slim bottom status & live quota
// strip in Agent Mode: per-window quota meters on the left, and host / branch /
// running-workers / "Needs you" indicators on the right.
func (a *AppUI) renderAgentBottomBar(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	// Bots act as general-purpose chat agents: they have no git surface and
	// no sub-agent workers, so branch/changes/worker chips stay hidden.
	isBotSession := false
	if a.Agent != nil {
		if sess := a.Agent.ActiveSession(); sess != nil && sess.BotID != "" {
			isBotSession = true
		}
	}

	ui.Row(c.Key("agent-bottom-bar")).Height(AgentBottomBarHeight).Shrink(0).
		Padding(0, 10).Gap(8).AlignItems(ui.Center).
		Background(tc.Chrome).
		BorderWidth(1, 0, 0, 0).BorderColor(tc.ToolbarBorder).
		Children(func() {
			// Left cluster: Live quota meters (click to open full Quota modal)
			a.renderBottomQuotaStrip(c, tc)

			ui.Box(c).Grow(1)

			// Compact Local Music Player pill
			a.renderBottomMusicPill(c, tc)

			// Right cluster: "Needs you" attention pill, running workers, git branch, host
			attnCount, attnSess := a.attentionSummary()
			if attnCount > 0 && attnSess != nil {
				label := fmt.Sprintf("%d needs you", attnCount)
				pill := ui.Row(c.Key("bot-needs-you")).Height(18).Radius(999).Padding(0, 7).Gap(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.Warning.Alpha(0.15)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.35))
				pill.Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warning)
					ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(tc.Warning).SingleLine()
				})
				if pill.Hovered() {
					pill.Background(tc.Warning.Alpha(0.24))
				}
				if pill.Clicked() {
					a.selectAgentSession(attnSess)
				}
			}

			// Active subagents / workers count (agents only)
			if a.Agent != nil && !isBotSession {
				activeSessID := a.Agent.SnapshotActiveSessionID()
				workingCount := len(a.activeSubagents(activeSessID))
				for _, w := range a.Agent.WorkersForParent(activeSessID) {
					if w != nil && (w.Status == "running" || w.Status == "working") {
						workingCount++
					}
				}
				if workingCount > 0 {
					wBtn := ui.Row(c.Key("bot-workers")).Height(18).Radius(5).Padding(0, 6).Gap(4).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					wBtn.Children(func() {
						ui.Box(c).Size(5, 5).Radius(2.5).Background(tc.Accent)
						ui.Text(c, fmt.Sprintf("%d working", workingCount)).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
					})
					if wBtn.Hovered() {
						wBtn.Background(tc.Text.Alpha(0.06))
					}
					if wBtn.Clicked() {
						a.RightDrawerTab = RightTabSubagent
						a.ShowRightDrawer = true
					}
				}
			}

			// CR-UX-01: Studio Mode isolates creative workflow from Git/Engineering
			// status chips (branch, checkout, Local host, Terminal).
			if a.Mode == ModeStudio {
				surfaceLbl := "Canvas"
				if a.Studio != nil {
					if ap := a.Studio.ActiveProject(); ap != nil && ap.Type != "" {
						surfaceLbl = strings.ToUpper(string(ap.Type[:1])) + string(ap.Type[1:])
					}
				}
				endpointLbl := a.StudioModel
				if strings.TrimSpace(endpointLbl) == "" {
					endpointLbl = "Native"
				}
				queueLbl := "Ready"
				queueCol := tc.Success
				if a.StudioIsGenerating {
					queueLbl = "Generating…"
					queueCol = tc.Accent
				}
				ui.Row(c.Key("bot-studio-status")).Height(18).Radius(5).Padding(0, 7).Gap(6).
					AlignItems(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(queueCol)
					ui.Text(c, fmt.Sprintf("Studio · %s · %s · %s", surfaceLbl, endpointLbl, queueLbl)).
						FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
				})
			} else {
				// Git branch & dirty count + host badge are tucked beneath the composer in
				// active Agent Chat; keep them in the global footer only on non-chat views
				// (or when an SSH remote session is active so Disconnect stays 1-click).
				inAgentChat := a.Mode == ModeAgent && a.AgentViewMode == AgentViewChat
				if !isBotSession && !inAgentChat {
					gitLabel := "Git"
					dirty := 0
					if a.Git != nil && a.Workspace != nil && a.Workspace.RootDir != "" {
						snap := a.Git.Snapshot()
						if snap.Branch != "" {
							gitLabel = snap.Branch
						}
						dirty, _, _ = a.gitDirtySummary()
					}
					gBtn := ui.Row(c.Key("bot-git")).Height(18).Radius(5).Padding(0, 6).Gap(4).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					gBtn.Tooltip("Open Git Client")
					gBtn.Children(func() {
						ui.Icon(c, icons.TablerGitBranch).Width(11).Height(11).TextColor(tc.IconMuted)
						ui.Text(c, gitLabel).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).MaxWidth(140).SingleLine()
						if dirty > 0 {
							ui.Text(c, fmt.Sprintf("• %d", dirty)).FontSize(10).FontWeight(600).TextColor(tc.Warning)
						}
					})
					if gBtn.Hovered() {
						gBtn.Background(tc.Text.Alpha(0.06))
					}
					if gBtn.Clicked() {
						a.IsGitClientOpen = false
						a.ActiveTaskKind = "agent"
						a.openGitClientSurface()
					}
				}

				// Execution host badge (Local vs active SSH remote — persistent even when viewing a local project)
				hostLabel := "Local"
				hostIcon := icons.TablerCpu
				sshRoot := ""
				activeSSH := false
				if a.Workspace != nil && strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
					sshRoot = a.Workspace.RootDir
				} else if expWs := a.activeExplorerWorkspace(); expWs != nil && strings.HasPrefix(expWs.RootDir, "ssh://") {
					sshRoot = expWs.RootDir
				}
				if sshRoot != "" {
					activeSSH = true
					connID, _, displayHost, _ := parseSSHWorkspaceURI(sshRoot)
					if resolved := a.resolveSSHDisplayHost(connID); resolved != "" {
						hostLabel = resolved
					} else if displayHost != "" {
						hostLabel = displayHost
					}
					hostIcon = icons.TablerServer
				} else if a.Engine != nil {
					for _, conn := range a.Engine.ListSSHConnections() {
						if conn.Connected {
							activeSSH = true
							if resolved := a.resolveSSHDisplayHost(conn.ID); resolved != "" {
								hostLabel = resolved
							} else if conn.Label != "" {
								hostLabel = conn.Label
							} else if conn.Host != "" {
								hostLabel = conn.Host
							} else {
								hostLabel = "SSH"
							}
							hostIcon = icons.TablerServer
							break
						}
					}
				}
				if !activeSSH && len(a.RemoteMainTabs) > 0 {
					activeSSH = true
					if a.RemoteMainTabs[0].Title != "" {
						hostLabel = a.RemoteMainTabs[0].Title
					} else {
						hostLabel = "SSH"
					}
					hostIcon = icons.TablerServer
				}
				if !inAgentChat || activeSSH {
					hBtn := ui.Row(c.Key("bot-host")).Height(18).Radius(5).Padding(0, 6).Gap(4).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if activeSSH {
						hBtn.Tooltip("Open SSH Quick Menu")
					} else {
						hBtn.Tooltip("Switch workspace or SSH host")
					}
					hBtn.Children(func() {
						ui.Icon(c, hostIcon).Width(11).Height(11).TextColor(tc.IconMuted)
						ui.Text(c, hostLabel).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).MaxWidth(120).SingleLine()
					})
					if hBtn.Hovered() {
						hBtn.Background(tc.Text.Alpha(0.06))
					}
					if hBtn.Clicked() {
						if activeSSH {
							a.ShowSSHQuickMenu = true
						} else {
							a.OpenProjectSwitcherModal()
						}
					}
				}
				if activeSSH {
					discBtn := ui.Row(c.Key("bot-ssh-disconnect")).Height(18).Radius(5).Padding(0, 6).Gap(3).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Background(tc.Error.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.3))
					discBtn.Tooltip("Disconnect SSH")
					discBtn.Children(func() {
						ui.Icon(c, icons.TablerUnplug).Width(10).Height(10).TextColor(tc.Error)
						ui.Text(c, "Disconnect").FontSize(10).FontWeight(600).TextColor(tc.Error).SingleLine()
					})
					if discBtn.Hovered() {
						discBtn.Background(tc.Error.Alpha(0.22))
					}
					if discBtn.Clicked() {
						a.DisconnectSSH()
					}
				}

				// Bottom Terminal drawer toggle
				termActive := a.isBottomTerminalVisible()
				tBtn := ui.Row(c.Key("bot-term")).Height(18).Radius(5).Padding(0, 6).Gap(4).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				tBtn.Tooltip("Toggle Bottom Terminal (⌘`)")
				tBtnFg := tc.IconMuted
				if termActive {
					tBtn.Background(tc.Accent.Alpha(0.14))
					tBtnFg = tc.Accent
				} else if tBtn.Hovered() {
					tBtn.Background(tc.Text.Alpha(0.06))
				}
				tBtn.Children(func() {
					ui.Icon(c, icons.TablerTerminal).Width(11).Height(11).TextColor(tBtnFg)
					ui.Text(c, "Terminal").FontSize(10.5).FontWeight(500).TextColor(tBtnFg).SingleLine()
				})
				if tBtn.Clicked() {
					a.toggleBottomTerminal()
				}
			}

			// Mode Selector (Agent / Studio) moved from header for a cleaner top bar
			modeLabel := "Agent"
			modeIcon := icons.TablerBot
			if a.Mode == ModeStudio {
				modeLabel = "Studio"
				modeIcon = icons.TablerSparkles
			}
			mBtn := ui.Row(c.Key("bot-mode-dropdown")).Height(18).Radius(5).Padding(0, 6).Gap(4).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
			if a.Mode == ModeStudio {
				mBtn.Background(tc.Accent.Alpha(0.14)).BorderColor(tc.Accent.Alpha(0.45))
			}
			mBtn.Tooltip("Switch Mode (⌘1 Agent / ⌘2 Studio)")
			mBtn.Children(func() {
				ui.Icon(c, modeIcon).Width(11).Height(11).TextColor(tc.Accent)
				ui.Text(c, modeLabel).FontSize(10.5).FontWeight(600).TextColor(tc.Text).SingleLine()
				ui.Icon(c, icons.TablerChevronDown).Width(9).Height(9).TextColor(tc.IconMuted)
			})
			if mBtn.Hovered() {
				mBtn.Background(tc.ToolbarControlHover)
			}
			mBtn.Menu(func(m *ui.Menu) {
				if m.Item(menuChecked(a.Mode == ModeAgent, "Agent")).Shortcut(ui.Cmd, ui.Key1).Chosen() {
					a.setMode(ModeAgent)
					a.IsGitClientOpen = false
					a.AgentViewMode = AgentViewChat
					a.ActiveTaskKind = "agent"
				}
				if m.Item(menuChecked(a.Mode == ModeStudio, "Studio")).Shortcut(ui.Cmd, ui.Key2).Chosen() {
					a.setMode(ModeStudio)
					a.IsGitClientOpen = false
				}
			})

			// Restore Right Rail pill when hidden in Zen Mode
			if a.HideRightEdgeRail {
				rrBtn := ui.Row(c.Key("bot-restore-right-rail")).Height(18).Radius(5).Padding(0, 6).Gap(4).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				rrBtn.Tooltip("Show Right Edge Rail")
				rrBtn.Children(func() {
					ui.Icon(c, icons.TablerPanelRight).Width(11).Height(11).TextColor(tc.Accent)
					ui.Text(c, "Rail").FontSize(10.5).FontWeight(500).TextColor(tc.Accent).SingleLine()
				})
				if rrBtn.Hovered() {
					rrBtn.Background(tc.Accent.Alpha(0.12))
				}
				if rrBtn.Clicked() {
					a.HideRightEdgeRail = false
				}
			}

			// Settings gear button moved from header to footer
			sBtn := ui.Row(c.Key("bot-settings")).Size(20, 18).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			sBtn.Tooltip("Settings (⌘,)")
			sBtn.Children(func() {
				ui.Icon(c, icons.TablerSettings).Width(12).Height(12).TextColor(tc.IconMuted)
			})
			if sBtn.Hovered() {
				sBtn.Background(tc.Text.Alpha(0.06))
			}
			if sBtn.Clicked() {
				if a.Mode == ModeStudio {
					a.openSettings(settings.SettingsTabStudio)
				} else {
					a.openSettings(settings.SettingsTabGeneral)
				}
			}
		})
}

func (a *AppUI) renderBottomQuotaStrip(c *ui.Context, tc theme.ThemeColors) {
	quotaData := a.QuotaData
	quotaKnown := false
	if quotaData != nil {
		if v, ok := quotaData["quotaKnown"].(bool); ok {
			quotaKnown = v
		} else if _, hasFive := quotaData["fiveHour"]; hasFive {
			quotaKnown = true
		} else if _, hasWeekly := quotaData["weekly"]; hasWeekly {
			quotaKnown = true
		}
	}

	// CR-UI-03: Adaptive color thresholds based on quota usage:
	// normal <=80% used (blue/accent), >80% used (yellow/warning), >95% used (red/error).
	pctColor := func(remPct float64) ui.Color {
		used := 100.0 - remPct
		if used > 95 {
			return tc.Error
		}
		if used > 80 {
			return tc.Warning
		}
		return tc.TextMuted
	}

	barColor := func(remPct float64) ui.Color {
		used := 100.0 - remPct
		if used > 95 {
			return tc.Error
		}
		if used > 80 {
			return tc.Warning
		}
		return tc.Accent
	}

	renderMeter := func(key, label string, m map[string]interface{}) bool {
		if m == nil {
			return false
		}
		pct, ok := m["remainingPercent"].(float64)
		if !ok || pct < 0 {
			return false
		}
		if pct > 100 {
			pct = 100
		}
		resetsIn, _ := m["resetsIn"].(string)
		color := pctColor(pct)
		fill := barColor(pct)
		tip := fmt.Sprintf("%s: %.0f%% remaining (%.0f%% used)", label, pct, 100.0-pct)
		if resetsIn != "" {
			tip += fmt.Sprintf(" · Reset: %s", resetsIn)
		}
		tip += " — Click for full Usage & Quota"

		item := ui.Row(c.Key("qmeter-"+key)).Height(18).Radius(4).Padding(0, 6).Gap(6).
			AlignItems(ui.Center).Cursor(ui.CursorPointer)
		item.Tooltip(tip)
		item.Children(func() {
			ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(tc.TextMuted)
			ui.Box(c).Width(40).Height(5).Radius(2.5).Background(tc.Border).Clip().Children(func() {
				ui.Box(c).WidthPercent(float32(pct)).Height(5).Radius(2.5).Background(fill)
			})
			val := fmt.Sprintf("%.0f%%", pct)
			if resetsIn != "" && !strings.HasPrefix(resetsIn, "Quota") {
				val += " " + resetsIn
			}
			ui.Text(c, val).FontSize(10.5).FontWeight(500).TextColor(color).SingleLine()
		})
		if item.Hovered() {
			item.Background(tc.Text.Alpha(0.06))
		}
		if item.Clicked() {
			a.openUsageModal()
		}
		return true
	}

	renderedAny := false
	ui.Row(c.Key("bot-quota-meters")).Gap(12).AlignItems(ui.Center).Children(func() {
		if quotaKnown && quotaData != nil {
			if five, ok := quotaData["fiveHour"].(map[string]interface{}); ok {
				if renderMeter("5h", "5h", five) {
					renderedAny = true
				}
			}
			if weekly, ok := quotaData["weekly"].(map[string]interface{}); ok {
				if renderMeter("7d", "7d", weekly) {
					renderedAny = true
				}
			}
		}

		// Also show Zhipu / Z.AI Coding Plan quota next to agy when available.
		if a.Settings != nil {
			for _, prof := range settings.CopyProfiles(a.Settings.GetProfiles()) {
				if !quota.IsGLMProvider(prof.ID, prof.Name, prof.BaseURL) || strings.TrimSpace(prof.APIKey) == "" {
					continue
				}
				var qRes *quota.GLMQuotaResult
				if a.Settings.GLMQuotas != nil {
					qRes = a.Settings.GLMQuotas[prof.ID]
				}
				if qRes == nil || !qRes.UpstreamOK || len(qRes.Limits) == 0 {
					continue
				}
				for idx, lim := range qRes.Limits {
					if lim.Type != "TOKENS_LIMIT" && lim.Type != "CREDIT_LIMIT" {
						continue
					}
					shortLbl := ""
					if lim.Unit == 3 {
						shortLbl = "Z.AI 5h"
					} else if lim.Unit == 6 {
						shortLbl = "Z.AI 7d"
					} else {
						continue
					}
					remPct := 100.0 - lim.Percentage
					if remPct < 0 {
						remPct = 0
					}
					if remPct > 100 {
						remPct = 100
					}
					m := map[string]interface{}{
						"remainingPercent": remPct,
					}
					if renderMeter(fmt.Sprintf("zai-%s-%d", prof.ID, idx), shortLbl, m) {
						renderedAny = true
					}
				}
				break // Keep footer compact: show primary Z.AI / GLM account meters; full list in modal
			}
		}
	})

	if !renderedAny {
		qBtn := ui.Row(c.Key("bot-quota-open")).Height(18).Radius(4).Padding(0, 5).Gap(4).
			AlignItems(ui.Center).Cursor(ui.CursorPointer)
		qBtn.Tooltip("Open Usage & Quota")
		qBtn.Children(func() {
			ui.Icon(c, icons.TablerChartBar).Width(11).Height(11).TextColor(tc.IconMuted)
			ui.Text(c, "Usage & Quota").FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted)
		})
		if qBtn.Hovered() {
			qBtn.Background(tc.Text.Alpha(0.06))
		}
		if qBtn.Clicked() {
			a.openUsageModal()
		}
	} else {
		refBtn := ui.Row(c.Key("bot-quota-refresh")).Size(18, 18).Radius(4).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
		refBtn.Tooltip("Refresh quota")
		refBtn.Children(func() {
			ui.Icon(c, icons.TablerRefresh).Width(10).Height(10).TextColor(tc.IconMuted)
		})
		if refBtn.Hovered() {
			refBtn.Background(tc.Text.Alpha(0.06))
		}
		if refBtn.Clicked() {
			a.refreshQuotaAsync()
		}
	}
}

// renderBottomMusicPill draws a compact Play/Pause + Track + Skip pill in the footer.
func (a *AppUI) renderBottomMusicPill(c *ui.Context, tc theme.ThemeColors) {
	if a.Engine == nil || a.Engine.MusicMgr == nil {
		return
	}
	mgr := a.Engine.MusicMgr
	snap := mgr.Snapshot()

	ui.Row(c.Key("bot-music-pill")).Height(18).Radius(4).Padding(0, 5).Gap(4).
		AlignItems(ui.Center).Background(tc.Text.Alpha(0.05)).Children(func() {
		// Play / Pause button
		playIcon := icons.TablerPlayerPlay
		playColor := tc.IconMuted
		if snap.Playing && !snap.Paused {
			playIcon = icons.TablerPlayerPause
			playColor = tc.Accent
		}
		ppBtn := ui.Row(c.Key("bot-mus-pp")).Size(16, 16).Radius(3).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Play / Pause")
		ppBtn.Children(func() {
			ui.Icon(c, playIcon).Width(10).Height(10).TextColor(playColor)
		})
		if ppBtn.Hovered() {
			ppBtn.Background(tc.Text.Alpha(0.08))
		}
		if ppBtn.Clicked() {
			if len(snap.Tracks) == 0 {
				a.ShowMusicModal = true
			} else {
				_ = mgr.TogglePlayPause()
			}
		}

		// Track title / Playlist trigger
		label := "Music"
		if snap.CurrentIdx >= 0 && snap.CurrentIdx < len(snap.Tracks) {
			label = snap.Tracks[snap.CurrentIdx].Title
		}
		lblBtn := ui.Row(c.Key("bot-mus-open")).Height(16).Padding(0, 3).Radius(3).Gap(4).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Open Local Music Playlist")
		lblBtn.Children(func() {
			ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(tc.TextMuted).MaxWidth(110).SingleLine()
		})
		if lblBtn.Hovered() {
			lblBtn.Background(tc.Text.Alpha(0.08))
		}
		if lblBtn.Clicked() {
			a.ShowMusicModal = !a.ShowMusicModal
		}

		if len(snap.Tracks) > 1 {
			nextBtn := ui.Row(c.Key("bot-mus-next")).Size(16, 16).Radius(3).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Next Track")
			nextBtn.Children(func() {
				ui.Icon(c, icons.TablerPlayerTrackNext).Width(9.5).Height(9.5).TextColor(tc.IconMuted)
			})
			if nextBtn.Hovered() {
				nextBtn.Background(tc.Text.Alpha(0.08))
			}
			if nextBtn.Clicked() {
				_ = mgr.Next()
			}
		}
	})
}
