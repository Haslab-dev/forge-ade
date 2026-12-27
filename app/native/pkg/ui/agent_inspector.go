package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func (a *AppUI) terminalSessionCount() int {
	if a.AgentTerminal == nil {
		return 0
	}
	count := a.AgentTerminal.TabCount()
	if count == 0 && a.AgentTerminal.ActiveSessionID != "" {
		return 1
	}
	return count
}

// renderInspectorBody renders the Plans, Progress, Terminals, and Agents sections
// shared between the floating ZCode card and the Right Sidebar Plans pane.
func (a *AppUI) renderInspectorBody(c *ui.Context, tc theme.ThemeColors, isFloating bool) {
	if a.Agent == nil {
		return
	}
	tm := a.Agent.TaskManager
	var tasks []agent.TaskItem
	var completed, total int
	if tm != nil {
		tasks = tm.GetTasks()
		completed, total = tm.Progress()
	}

	// 1. Plans header + active goal
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Plans").FontSize(13).FontWeight(600).Grow(1)
			menuBtn := ui.Row(c.Key("insp-plans-more")).Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			menuBtn.Children(func() {
				ui.Icon(c, icons.TablerDots).Width(13).Height(13).TextColor(tc.IconMuted)
			})
			if menuBtn.Hovered() {
				menuBtn.Background(tc.Text.Alpha(0.06))
			}
			menuBtn.Menu(func(m *ui.Menu) {
				if m.Item("Open Agents Drawer").Chosen() {
					a.ShowRightDrawer = true
					a.RightDrawerTab = RightTabSubagent
				}
				if tm != nil && len(tasks) > 0 {
					m.Separator()
					if m.Item("Clear tasks").Danger().Chosen() {
						tm.Clear()
					}
				}
			})

			if isFloating {
				collapseBtn := ui.Row(c.Key("insp-collapse")).Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				collapseBtn.Children(func() {
					ui.Icon(c, icons.TablerMinimize2).Width(13).Height(13).TextColor(tc.IconMuted)
				})
				if collapseBtn.Hovered() {
					collapseBtn.Background(tc.Text.Alpha(0.06))
				}
				if collapseBtn.Clicked() {
					a.InspectorCollapsed = true
				}
			}
		})

		goal := ""
		if tm != nil {
			goal = tm.Goal
		}
		if goal == "" {
			if activeSess := a.Agent.ActiveSession(); activeSess != nil && activeSess.Title != "" && activeSess.Title != "New Task" {
				goal = activeSess.Title
			} else {
				goal = "No active plan"
			}
		}
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerList).Width(13).Height(13).TextColor(tc.IconMuted)
			ui.Text(c, goal).FontSize(12).TextColor(tc.Text).SingleLine().Grow(1)
		})
	})

	// 2. Progress section
	ui.Box(c).FillWidth().Height(1).Background(tc.Border)
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Progress").FontSize(13).FontWeight(600)
			countColor := tc.Success
			if total == 0 {
				countColor = tc.TextMuted
			}
			ui.Text(c, fmt.Sprintf("%d/%d", completed, total)).FontSize(12).FontWeight(600).TextColor(countColor)
		})

		if len(tasks) == 0 {
			ui.Text(c, "No tasks tracked yet").FontSize(12).TextColor(tc.TextMuted)
		} else {
			ui.Column(c).Gap(6).Children(func() {
				for _, task := range tasks {
					tid := task.ID
					isDone := task.Status == agent.TaskCompleted
					isCurrent := task.Status == agent.TaskInProgress
					row := ui.Row(c.Key("trk-"+tid)).Gap(8).AlignItems(ui.Center).MinHeight(22).Padding(2, 4).Radius(6).Cursor(ui.CursorPointer)
					row.Children(func() {
						if isDone {
							ui.Icon(c, icons.TablerCircleCheck).Width(14).Height(14).TextColor(tc.Success)
						} else if isCurrent {
							ui.Icon(c, icons.TablerArrowRight).Width(14).Height(14).TextColor(tc.Accent)
						} else {
							ui.Icon(c, icons.TablerCircle).Width(14).Height(14).TextColor(tc.TextMuted)
						}
						txt := ui.Text(c, task.Title).FontSize(12).LineHeight(theme.LineHeightTight).Grow(1)
						if isDone {
							txt.TextColor(tc.TextMuted)
						} else if isCurrent {
							txt.FontWeight(600).TextColor(tc.Accent)
						}
					})
					if row.Hovered() {
						row.Background(tc.Text.Alpha(0.04))
					}
					if row.Clicked() && tm != nil {
						tm.ToggleTask(tid)
					}
				}
			})
		}
	})

	// 2b. Job Timers & Schedules section (shown when active or recently fired)
	if schedules := a.Agent.VisibleSchedules(a.Agent.ActiveSessionID, time.Now()); len(schedules) > 0 {
		now := time.Now()
		ui.Box(c).FillWidth().Height(1).Background(tc.Border)
		ui.Column(c).Gap(6).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Job Timers").FontSize(13).FontWeight(600).Grow(1)
				ui.Text(c, fmt.Sprintf("%d", len(schedules))).FontSize(12).FontWeight(600).TextColor(tc.TextMuted)
			})
			for _, item := range schedules {
				s := item
				badgeText, badgeColor, badgeIcon := scheduleStatusBadge(s, tc, now)
				sRow := ui.Column(c.Key("insp-sched-"+s.ID)).Padding(6, 8).Radius(8).Gap(4).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.BorderSubtle)
				sRow.Children(func() {
					top := ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth()
					top.Children(func() {
						ui.Icon(c, badgeIcon).Width(12).Height(12).TextColor(badgeColor)
						ui.Text(c, badgeText).FontSize(11).FontWeight(600).TextColor(badgeColor)
						if s.TaskID != "" {
							ui.Text(c, "· "+s.TaskID).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine()
						}
						ui.Box(c).Grow(1)
						if s.Active && a.Engine != nil && a.Engine.AgentMgr != nil {
							cBtn := ui.Row(c.Key("insp-sched-cancel-"+s.ID)).Height(18).Radius(4).Padding(0, 6).
								AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.SurfaceRaised)
							cBtn.Children(func() {
								ui.Text(c, "Cancel").FontSize(10).FontWeight(500).TextColor(tc.TextMuted)
							})
							if cBtn.Hovered() {
								cBtn.Background(tc.Error.Alpha(0.14))
							}
							if cBtn.Clicked() {
								a.Engine.AgentMgr.CancelSchedule(s.ID)
								a.invalidateUI()
							}
						}
					})
					if s.Prompt != "" {
						ui.Text(c, s.Prompt).FontSize(11).TextColor(tc.TextMuted).LineHeight(theme.LineHeightBody)
					}
				})
			}
		})
	}

	// 3. Terminals section
	ui.Box(c).FillWidth().Height(1).Background(tc.Border)
	termCount := a.terminalSessionCount()
	termRow := ui.Row(c.Key("insp-terminals")).Padding(4, 4).Radius(6).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	termRow.Children(func() {
		ui.Text(c, "Terminals").FontSize(13).FontWeight(600).Grow(1)
		termMeta := "0 background"
		if termCount > 0 {
			termMeta = fmt.Sprintf("%d background", termCount)
		}
		ui.Text(c, termMeta).FontSize(12).TextColor(tc.TextMuted)
	})
	if termRow.Hovered() {
		termRow.Background(tc.Text.Alpha(0.04))
	}
	if termRow.Clicked() {
		a.ShowAgentBottomTerminal = !a.ShowAgentBottomTerminal
	}

	// 4. Agents / Orchestrator Personas section
	ui.Box(c).FillWidth().Height(1).Background(tc.Border)
	subs := a.Agent.Subagents(a.Agent.ActiveSessionID)
	ui.Column(c).Gap(6).Children(func() {
		agentsHdr := ui.Row(c.Key("insp-agents-hdr")).Padding(2, 4).Radius(6).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		agentsHdr.Children(func() {
			ui.Text(c, "Agents").FontSize(13).FontWeight(600).Grow(1)
			if len(subs) > 0 {
				ui.Text(c, fmt.Sprintf("%d", len(subs))).FontSize(12).TextColor(tc.TextMuted)
			}
		})
		if agentsHdr.Hovered() {
			agentsHdr.Background(tc.Text.Alpha(0.04))
		}
		if agentsHdr.Clicked() {
			if len(subs) > 0 {
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabSubagent
			} else {
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabBot
			}
		}

		if len(subs) > 0 {
			limit := len(subs)
			if limit > 5 {
				limit = 5
			}
			for i := 0; i < limit; i++ {
				sub := subs[i]
				_, statusColor := subagentStatus(string(sub.State), tc)
				subRow := ui.Row(c.Key("insp-sub-"+sub.ID)).Padding(3, 6).Radius(6).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				subRow.Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(statusColor)
					name := sub.Name
					if name == "" {
						name = "Subagent"
					}
					ui.Text(c, name).FontSize(12).SingleLine().Grow(1)
					if sub.RoleFilter != "" {
						ui.Text(c, string(sub.RoleFilter)).FontSize(11).TextColor(tc.TextMuted)
					}
				})
				if subRow.Hovered() {
					subRow.Background(tc.Text.Alpha(0.04))
				}
				if subRow.Clicked() {
					a.SelectedSubagentID = sub.ID
					a.ShowRightDrawer = true
					a.RightDrawerTab = RightTabSubagent
				}
			}
		} else {
			_, personaName := a.Agent.EffectivePersona(a.Agent.ActiveSession())
			if personaName == "" {
				personaName = "Orchestrator"
			}
			leadRow := ui.Row(c.Key("insp-lead-persona")).Padding(3, 6).Radius(6).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			leadRow.Children(func() {
				ui.Icon(c, icons.TablerBot).Width(13).Height(13).TextColor(tc.IconMuted)
				ui.Text(c, personaName).FontSize(12).TextColor(tc.TextMuted).SingleLine().Grow(1)
				ui.Icon(c, icons.TablerChevronRight).Width(12).Height(12).TextColor(tc.IconMuted)
			})
			if leadRow.Hovered() {
				leadRow.Background(tc.Text.Alpha(0.04))
			}
			if leadRow.Clicked() {
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabBot
			}
		}
	})
}

func (a *AppUI) renderTerminalSessionSurface(c *ui.Context, sessionID string) {
	if a.CLIMgr == nil {
		return
	}
	t := c.Theme()
	sess := a.CLIMgr.ActiveSession()

	if sess == nil {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "No active CLI session").FontSize(16).Bold().TextColor(t.TextMuted)
		})
		return
	}

	ui.Column(c).Fill().Children(func() {
		a.CLIMgr.SyncExitStatus()
		isRunning := sess.Status == "running" && sess.Terminal != nil && !sess.Terminal.IsExited()

		// Session Top Bar: one title, real status, elapsed, Stop/Restart.
		ui.Row(c).Gap(10).Padding(8, 14).AlignItems(ui.Center).Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			TablerIcon(c, icons.TablerTerminal, 16)
			title := sess.Title
			if title == "" || title == sess.AgentName {
				title = sess.AgentName
				ui.Text(c, title).Bold().FontSize(13)
			} else {
				ui.Text(c, sess.AgentName).Bold().FontSize(13)
				ui.Text(c, title).FontSize(12).TextColor(t.TextMuted)
			}

			ui.Box(c).Grow(1)

			if isRunning {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(7, 7).Radius(4).Background(t.Accent)
					ui.Text(c, "Running").FontSize(11).TextColor(t.Accent)
				})
			} else {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					TablerIcon(c, icons.TablerCircle, 13)
					ui.Text(c, fmt.Sprintf("Stopped (code %d)", sess.ExitCode)).FontSize(11).TextColor(t.TextMuted)
				})
			}

			elapsed := time.Since(sess.StartedAt).Truncate(time.Second)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				TablerIcon(c, icons.TablerClock, 13)
				ui.Text(c, fmt.Sprintf("%s", elapsed)).FontSize(11).TextColor(t.TextMuted)
			})

			if isRunning {
				stopBtn := ui.Button(c, "")
				stopBtn.Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						TablerIcon(c, icons.TablerSquare, 12)
						ui.Text(c, "Stop").FontSize(11)
					})
				})
				if stopBtn.Clicked() {
					a.CLIMgr.StopSession(sess.ID)
				}
			} else {
				restartBtn := ui.Button(c, "")
				restartBtn.Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerRotate).Width(12).Height(12)
						ui.Text(c, "Restart").FontSize(11)
					})
				})
				if restartBtn.Clicked() {
					a.CLIMgr.RestartSession(sess.ID)
				}
			}
		})

		// Terminal viewport
		ui.Box(c).Grow(1).FillHeight().Children(func() {
			if sess.Terminal != nil && sess.Terminal.Term() != nil {
				a.renderTerminal(c, sess.Terminal)
			} else {
				// Empty state for restored / ended CLI session
				ui.Column(c).Grow(1).Fill().Center().Gap(14).Children(func() {
					ui.Box(c).Size(56, 56).Radius(14).Background(t.Surface).BorderWidth(1).BorderColor(t.Border).
						AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						icons.RenderProviderIcon(c, sess.AgentID, 28)
					})
					ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
						ui.Text(c, sess.Title).FontSize(16).FontWeight(600).TextColor(t.Text)
						ui.Text(c, fmt.Sprintf("Agent CLI session in %s", sess.Cwd)).FontSize(12).TextColor(t.TextMuted)
					})
					resumeBtn := ui.Row(c.Key("cli-resume-btn")).Height(32).Radius(8).Padding(0, 16).Gap(6).
						AlignItems(ui.Center).Background(t.Accent).Cursor(ui.CursorPointer)
					resumeBtn.Children(func() {
						fg := a.ThemeMgr.Colors().AccentForeground
						ui.Icon(c, icons.TablerRotate).Width(14).Height(14).TextColor(fg)
						ui.Text(c, "Resume Session").FontSize(12).FontWeight(600).TextColor(fg)
					})
					if resumeBtn.Clicked() {
						a.CLIMgr.RestartSession(sess.ID)
					}
				})
			}

			// Floating Session Ended Overlay matching webview's SessionEndedOverlay
			if !isRunning {
				ui.Row(c).Absolute().Bottom(16).FillWidth().Justify(ui.Center).Children(func() {
					ui.Row(c.Key("cli-ended-overlay")).Radius(theme.RadiusMd).Padding(4, 12).Gap(8).AlignItems(ui.Center).
						Background(t.Surface.Alpha(0.95)).BorderWidth(1).BorderColor(t.Border).
						Shadow(0, 8, 24, 0, a.ThemeMgr.Colors().ShadowMd).Children(func() {
						statusText := "Session ended"
						if sess.ExitCode != 0 {
							statusText = fmt.Sprintf("Session ended · exit %d", sess.ExitCode)
						}
						ui.Text(c, statusText).FontSize(11).TextColor(t.TextMuted)
						reBtn := ui.Row(c.Key("overlay-re-btn")).Height(22).Radius(999).Padding(0, 10).Gap(4).
							AlignItems(ui.Center).Background(t.Accent).Cursor(ui.CursorPointer)
						reBtn.Children(func() {
							fg := a.ThemeMgr.Colors().AccentForeground
							ui.Icon(c, icons.TablerRotate).Width(11).Height(11).TextColor(fg)
							ui.Text(c, "Restart").FontSize(11).FontWeight(600).TextColor(fg)
						})
						if reBtn.Clicked() {
							a.CLIMgr.RestartSession(sess.ID)
						}
					})
				})
			}
		})
	})
}
