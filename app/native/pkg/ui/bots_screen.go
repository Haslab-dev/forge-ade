package ui

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderBotsStandaloneScreen renders the standalone 3-column Bots mode:
// Left nav (Today, Schedule, Activity, Groups, Bots) · Center summary-only
// chat stream (Simple | Detailed) · Right inspector (Members, routing rules,
// Routines here, and full Task Session record viewer).
func (a *AppUI) renderBotsStandaloneScreen(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	if a.Bots == nil {
		ui.Column(c).Grow(1).FillHeight().Center().Background(tc.Canvas).Children(func() {
			ui.Text(c, "Bots store unavailable").FontSize(13).TextColor(tc.TextMuted)
		})
		return
	}
	bots := a.Bots.List()
	var groups []*agent.BotGroup
	if a.BotGroups != nil {
		if len(a.BotGroups.List()) == 0 && len(bots) >= 2 {
			a.BotGroups.EnsureDefaultGroup(bots)
		}
		groups = a.BotGroups.List()
	}
	if a.BotsNavSection == "" {
		if len(groups) > 0 {
			a.BotsNavSection = "group"
			if a.ActiveBotGroupID == "" {
				a.ActiveBotGroupID = groups[0].ID
			}
		} else if len(bots) > 0 {
			a.BotsNavSection = "bot"
			if a.ActiveStandaloneBotID == "" {
				a.ActiveStandaloneBotID = bots[0].ID
			}
		} else {
			a.BotsNavSection = "today"
		}
	}
	if a.BotsDetailMode == "" {
		a.BotsDetailMode = "simple"
	}

	ui.Row(c.Key("bots-standalone-root")).Grow(1).FillHeight().AlignItems(ui.Stretch).Background(tc.Canvas).Children(func() {
		if !a.BotsLeftSidebarHidden {
			a.renderBotsLeftSidebar(c, tc, bots, groups)
		}
		a.renderBotsCenterPane(c, tc, bots, groups)
		if a.BotsInspectorOpen {
			a.renderBotsRightInspector(c, tc, bots, groups)
		}
	})
	if a.ShowBotResetConfirm && a.Bots != nil {
		if bot := a.Bots.Get(a.ActiveStandaloneBotID); bot != nil {
			a.renderBotResetConfirmModal(c, tc, bot)
		} else {
			a.ShowBotResetConfirm = false
		}
	}
}

func (a *AppUI) renderBotResetConfirmModal(c *ui.Context, tc theme.ThemeColors, bot *agent.BotProfile) {
	a.modal(c, &a.ShowBotResetConfirm, func() {
		ui.Column(c.Key("bot-reset-confirm")).Width(380).Radius(theme.RadiusDialog).Padding(18).Gap(12).
			Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.TablerRefresh).Width(16).Height(16).TextColor(tc.Error)
				ui.Text(c, "Reset "+bot.Name+" session?").FontSize(14).FontWeight(600).TextColor(tc.Text)
			})
			ui.Text(c, "This clears all chat history in "+bot.Name+"'s active conversation and starts a fresh session with empty context. Completed subagent task logs stay preserved.").
				FontSize(12).TextColor(tc.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				cancel := ui.Row(c.Key("brc-cancel")).Height(28).Padding(0, 12).Radius(7).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.Border)
				cancel.Children(func() {
					ui.Text(c, "Cancel").FontSize(11.5).FontWeight(500).TextColor(tc.Text)
				})
				if cancel.Clicked() {
					a.ShowBotResetConfirm = false
				}
				confirm := ui.Row(c.Key("brc-confirm")).Height(28).Padding(0, 12).Radius(7).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Error)
				confirm.Children(func() {
					ui.Text(c, "Reset Session").FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground)
				})
				if confirm.Clicked() {
					a.ShowBotResetConfirm = false
					if a.Agent != nil {
						a.Agent.ResetBotSession(a.Bots, bot)
						a.queueToast(ui.Toast{Title: "Session Reset", Description: bot.Name + " started a fresh conversation.", Type: "success"})
					}
				}
			})
		})
	})
}

func (a *AppUI) botsPendingApprovalCount(groups []*agent.BotGroup, bots []*agent.BotProfile) int {
	n := 0
	for _, g := range groups {
		for _, m := range g.Messages {
			if m.Approval != nil && !m.Approval.Resolved {
				n++
			}
		}
	}
	if a.Agent != nil {
		for _, b := range bots {
			for _, t := range a.Agent.BotTasks(a.Bots, b.ID) {
				if t.Status == "needs_approval" {
					n++
				}
			}
		}
	}
	return n
}

func (a *AppUI) renderBotsLeftSidebar(c *ui.Context, tc theme.ThemeColors, bots []*agent.BotProfile, groups []*agent.BotGroup) {
	pending := a.botsPendingApprovalCount(groups, bots)

	ui.Column(c.Key("bots-left-sb")).Width(252).FillHeight().Shrink(0).
		Background(tc.Sidebar).BorderWidth(0, 1, 0, 0).BorderColor(tc.SidebarBorder).Clip().Children(func() {
		// CR-02: Safe top padding so macOS traffic lights (x < 78px, y < 36px) never touch "Bots" title.
		bar := c.TitleBar()
		topPadLeft := float32(36)
		if bar.Left > 0 {
			topPadLeft = max(bar.Left-NavRailWidth+16, 36)
		} else if runtime.GOOS == "darwin" {
			topPadLeft = 36
		}
		ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 12, 0, topPadLeft).Gap(8).AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Text(c, "Bots").FontSize(13.5).FontWeight(600).TextColor(tc.SidebarForeground).Grow(1).SingleLine()
		})

		// Top filters: Today, Schedule, Activity
		topItem := func(key, label string, ic *ui.SVG, badge int) {
			active := a.BotsNavSection == key
			row := ui.Row(c.Key("bots-nav-"+key)).Height(29).Margin(0, 8).Padding(0, 9).Radius(7).Gap(8).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if active {
				row.Background(tc.SidebarRowActive)
			} else if row.Hovered() {
				row.Background(tc.SidebarRowHover)
			}
			row.Children(func() {
				fg := tc.SidebarMutedForeground
				if active {
					fg = tc.SidebarForeground
				}
				ui.Icon(c, ic).Width(14).Height(14).TextColor(fg).Shrink(0)
				txt := ui.Text(c, label).FontSize(12.5).Grow(1).SingleLine()
				if active {
					txt.FontWeight(600).TextColor(tc.Text)
				} else {
					txt.FontWeight(500).TextColor(tc.SidebarForeground)
				}
				if badge > 0 {
					ui.Row(c).Height(17).MinWidth(18).Padding(0, 5).Radius(999).
						Background(tc.Warning.Alpha(0.18)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("• %d", badge)).FontSize(10).FontWeight(600).TextColor(tc.Warning)
					})
				}
			})
			if row.Clicked() {
				a.BotsNavSection = key
				a.BotsTaskRecordID = ""
			}
		}

		ui.Column(c).Padding(4, 0, 8, 0).Gap(2).Children(func() {
			topItem("today", "Today", icons.TablerSun, pending)
			topItem("schedule", "Schedule", icons.TablerClock, 0)
			topItem("activity", "Activity", icons.TablerActivity, 0)
		})

		ui.Scroll(c.Key("bots-sb-scroll")).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Padding(6, 8, 12, 8).Gap(10).Children(func() {
				// Groups section
				ui.Column(c).Gap(3).Children(func() {
					ui.Row(c).Padding(0, 6, 2, 6).AlignItems(ui.Center).Children(func() {
						zSectionEyebrow(c, tc, "GROUPS")
						ui.Box(c).Grow(1)
						addG := ui.Row(c.Key("bots-add-group")).Size(20, 20).Radius(5).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("New Bot Group")
						if addG.Hovered() {
							addG.Background(tc.SidebarRowHover)
						}
						addG.Children(func() {
							ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.SidebarMutedForeground)
						})
						if addG.Clicked() {
							a.NewBotGroupName = ""
							a.NewBotGroupLeadID = ""
							a.NewBotGroupMemberIDs = make(map[string]bool)
							if len(bots) > 0 {
								a.NewBotGroupLeadID = bots[0].ID
								a.NewBotGroupMemberIDs[bots[0].ID] = true
							}
							a.ShowNewBotGroupModal = true
						}
					})
					if len(groups) == 0 {
						ui.Text(c, "No groups yet").FontSize(11.5).TextColor(tc.SidebarMutedForeground).Padding(4, 8)
					}
					for _, grp := range groups {
						g := grp
						active := a.BotsNavSection == "group" && a.ActiveBotGroupID == g.ID
						gPending := 0
						for _, m := range g.Messages {
							if m.Approval != nil && !m.Approval.Resolved {
								gPending++
							}
						}
						row := ui.Row(c.Key("bots-grp-"+g.ID)).Height(34).Padding(0, 8).Radius(8).Gap(8).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if active {
							row.Background(tc.SidebarRowActive)
						} else if row.Hovered() {
							row.Background(tc.SidebarRowHover)
						}
						row.Children(func() {
							if lead := a.Bots.Get(g.LeadBotID); lead != nil {
								a.renderBotAvatar(c, tc, lead, 22, 6)
							} else {
								ui.Box(c).Size(22, 22).Radius(6).Background(tc.ToolbarControl).
									AlignItems(ui.Center).Justify(ui.Center).Children(func() {
									ui.Icon(c, icons.TablerUsers).Width(12).Height(12).TextColor(tc.TextMuted)
								})
							}
							ui.Text(c, g.Name).FontSize(12.5).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
							if gPending > 0 {
								ui.Row(c).Height(16).Padding(0, 5).Radius(999).
									Background(tc.Warning.Alpha(0.18)).AlignItems(ui.Center).Children(func() {
									ui.Text(c, fmt.Sprintf("• %d", gPending)).FontSize(9.5).FontWeight(600).TextColor(tc.Warning)
								})
							}
						})
						if row.Clicked() {
							a.BotsNavSection = "group"
							a.ActiveBotGroupID = g.ID
							a.BotsTaskRecordID = ""
						}
					}
				})

				// Bots (DM) section
				ui.Column(c).Gap(3).Children(func() {
					ui.Row(c).Padding(0, 6, 2, 6).AlignItems(ui.Center).Children(func() {
						zSectionEyebrow(c, tc, "BOTS")
						ui.Box(c).Grow(1)
						addB := ui.Row(c.Key("bots-add-bot")).Size(20, 20).Radius(5).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("New Bot")
						if addB.Hovered() {
							addB.Background(tc.SidebarRowHover)
						}
						addB.Children(func() {
							ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.SidebarMutedForeground)
						})
						if addB.Clicked() {
							a.OpenNewBotModal()
						}
					})
					for _, bt := range bots {
						b := bt
						active := a.BotsNavSection == "bot" && a.ActiveStandaloneBotID == b.ID
						workingCnt, needsCnt := a.botLiveCounts(b)
						row := ui.Row(c.Key("bots-dm-"+b.ID)).Height(40).Padding(0, 8).Radius(8).Gap(8).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if active {
							row.Background(tc.SidebarRowActive)
						} else if row.Hovered() {
							row.Background(tc.SidebarRowHover)
						}
						row.Children(func() {
							// Restored real Bot avatar icon in left Bot directory.
							a.renderBotAvatar(c, tc, b, 28, 7)
							ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								ui.Text(c, b.Name).FontSize(12.5).FontWeight(500).TextColor(tc.Text).SingleLine()
								if b.Role != "" {
									ui.Text(c, b.Role).FontSize(10.5).TextColor(tc.SidebarMutedForeground).SingleLine()
								}
							})
							if needsCnt > 0 {
								ui.Row(c).Height(16).Padding(0, 5).Radius(999).
									Background(tc.Warning.Alpha(0.18)).AlignItems(ui.Center).Children(func() {
									ui.Text(c, fmt.Sprintf("• %d", needsCnt)).FontSize(9.5).FontWeight(600).TextColor(tc.Warning)
								})
							} else if workingCnt > 0 {
								ui.Spinner(c).Size(11, 11).Label("")
							}
						})
						if row.Clicked() {
							a.BotsNavSection = "bot"
							a.ActiveStandaloneBotID = b.ID
							a.BotsTaskRecordID = ""
						}
					}
				})
			})
		})

		// CR-06: Removed stray workspace footer label ("mobile-asn").
	})
}

func (a *AppUI) renderBotsCenterPane(c *ui.Context, tc theme.ThemeColors, bots []*agent.BotProfile, groups []*agent.BotGroup) {
	ui.Column(c.Key("bots-center")).Grow(1).FillHeight().Background(tc.Canvas).Children(func() {
		switch a.BotsNavSection {
		case "today":
			a.renderBotsTodayView(c, tc, bots, groups)
		case "schedule":
			a.renderBotsScheduleView(c, tc)
		case "activity":
			a.renderBotsActivityView(c, tc, bots)
		case "bot":
			if b := a.Bots.Get(a.ActiveStandaloneBotID); b != nil {
				a.renderBotsDMView(c, tc, b)
			}
		default:
			var grp *agent.BotGroup
			if a.BotGroups != nil {
				grp = a.BotGroups.Get(a.ActiveBotGroupID)
			}
			if grp == nil && len(groups) > 0 {
				grp = groups[0]
				a.ActiveBotGroupID = grp.ID
			}
			if grp != nil {
				a.renderBotsGroupView(c, tc, grp, bots)
			} else {
				a.renderBotsTodayView(c, tc, bots, groups)
			}
		}
	})
}

func (a *AppUI) renderBotsDetailToggle(c *ui.Context, tc theme.ThemeColors) {
	ui.Row(c).Height(26).Radius(7).Padding(2).Gap(2).Background(tc.ToolbarControl).Children(func() {
		seg := func(id, lbl, tip string) {
			active := a.BotsDetailMode == id
			btn := ui.Row(c.Key("bots-mode-"+id)).Height(22).Radius(5).Padding(0, 9).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
			if active {
				btn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Input)
			}
			btn.Children(func() {
				col := tc.TextMuted
				if active {
					col = tc.Text
				}
				ui.Text(c, lbl).FontSize(11).FontWeight(500).TextColor(col).SingleLine()
			})
			if btn.Clicked() {
				a.BotsDetailMode = id
			}
		}
		seg("simple", "Simple", "Clean Muse-style summary chat")
		seg("detailed", "Detailed", "Show inline tool steps & live swarm workers when active")
	})
}

// renderBotsFloatingAvatar draws the Meta Muse-style floating top-center bot avatar pill
// that toggles the right Bot Info sidebar cleanly when collapsed.
func (a *AppUI) renderBotsFloatingAvatar(c *ui.Context, tc theme.ThemeColors, key string, bot *agent.BotProfile, name string) {
	if a.BotsInspectorOpen {
		return
	}
	var clicked bool
	ui.Row(c.Key("bots-float-bar-"+key)).Absolute().Top(0).Left(0).Right(0).Height(66).
		Padding(8, 0, 0, 0).Justify(ui.Center).AlignItems(ui.Start).
		Background(tc.Canvas.Alpha(0.78)).Children(func() {
		pill := ui.Column(c.Key("bots-float-av-" + key)).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Open " + name + " info & tasks")
		pill.Children(func() {
			avWrap := ui.Box(c).Size(44, 44).Radius(22).
				Background(tc.Elevated).BorderWidth(1.5).BorderColor(tc.BorderStrong).
				Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.28)).
				AlignItems(ui.Center).Justify(ui.Center).Clip()
			avWrap.Children(func() {
				if bot != nil {
					a.renderBotAvatar(c, tc, bot, 40, 20)
				} else {
					ui.Icon(c, icons.TablerUsers).Width(18).Height(18).TextColor(tc.Text)
				}
			})
			if pill.Hovered() {
				avWrap.BorderColor(tc.Running)
			}
			ui.Box(c).Margin(-8, 0, 0, 0).Padding(2, 8).Radius(999).
				Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).
				Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.22)).Children(func() {
				ui.Text(c, name).FontSize(10).FontWeight(600).TextColor(tc.Text).SingleLine()
			})
		})
		if pill.Clicked() {
			clicked = true
		}
	})
	if clicked {
		a.BotsInspectorOpen = true
		a.BotsTaskRecordID = ""
	}
}

func (a *AppUI) renderBotsGroupView(c *ui.Context, tc theme.ThemeColors, g *agent.BotGroup, bots []*agent.BotProfile) {
	lead := a.Bots.Get(g.LeadBotID)
	leadName := "Lead"
	if lead != nil {
		leadName = lead.Name
	}

	// Header
	ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 16).Gap(9).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).DragWindow().Children(func() {
		if lead != nil {
			a.renderBotAvatar(c, tc, lead, 22, 6)
		}
		ui.Text(c, g.Name).FontSize(13).FontWeight(600).TextColor(tc.Text).SingleLine()
		ui.Text(c, fmt.Sprintf("%d members · %s leads", len(g.MemberBotIDs), leadName)).
			FontSize(11.5).TextColor(tc.TextMuted).Grow(1).SingleLine()
		a.renderBotsDetailToggle(c, tc)
	})

	// Summary-only message stream with Muse-style floating top avatar toggle
	grpScrollKey := "grp:" + g.ID
	grpSS := a.botGroupScrollState(g.ID)
	if a.shouldAutoScrollBot(grpScrollKey, grpSS, len(g.Messages)) {
		grpSS.Y = math.MaxFloat32
	}
	ui.Box(c).Grow(1).FillWidth().Clip().Children(func() {
		ui.Scroll(c.Key("bots-grp-scroll-" + g.ID)).Fill().TrackScroll(grpSS).Children(func() {
			topPad := float32(20)
			if !a.BotsInspectorOpen {
				topPad = 68
			}
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Column(c).Padding(topPad, 28, 20, 28).Gap(14).MaxWidth(760).FillWidth().Children(func() {
					if len(g.Messages) == 0 {
						ui.Column(c).Padding(36, 16).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, fmt.Sprintf("Start a conversation with %s", g.Name)).FontSize(14).FontWeight(600).TextColor(tc.Text)
							ui.Text(c, "Bots reply with summaries only. All tools & progress live in Task Sessions.").FontSize(12).TextColor(tc.TextMuted)
						})
					}
					for _, msg := range g.Messages {
						m := msg
						if m.SenderKind == "user" {
							ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
								ui.Column(c).MaxWidth(520).Padding(10, 14).Radius(12).
									Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
									ui.Text(c, m.Text).FontSize(13).TextColor(tc.Text)
								})
							})
							continue
						}
						sender := a.Bots.Get(m.BotID)
						senderName := "Bot"
						if sender != nil {
							senderName = sender.Name
						}
						meta := senderName + "  " + m.Timestamp.Format("15:04")
						if m.ForBotID != "" {
							if fb := a.Bots.Get(m.ForBotID); fb != nil {
								meta += " · for " + fb.Name
							}
						}
						ui.Row(c).Gap(10).AlignItems(ui.Start).FillWidth().Children(func() {
							if sender != nil {
								a.renderBotAvatar(c, tc, sender, 28, 7)
							} else {
								ui.Box(c).Size(28, 28).Radius(7).Background(tc.ToolbarControl)
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
								ui.Text(c, meta).FontSize(11.5).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
								if strings.TrimSpace(m.Text) != "" {
									a.renderBotsMarkdown(c, m.Text)
								}
								// Compact Task Session status cards (zero tool noise in chat!)
								if len(m.Tasks) > 0 {
									ui.Column(c).Padding(6).Gap(4).Radius(10).
										Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
										for _, tref := range m.Tasks {
											tr := tref
											row := ui.Row(c.Key("btask-card-"+tr.SessionID)).Height(32).Padding(0, 10).Gap(8).
												Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer)
											if row.Hovered() {
												row.Background(tc.ToolbarControlHover)
											}
											row.Children(func() {
												if tb := a.Bots.Get(tr.BotID); tb != nil {
													a.renderBotAvatar(c, tc, tb, 18, 5)
												}
												ui.Text(c, tr.Title).FontSize(12).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
												statusLbl, statusCol := "Working", tc.TextMuted
												switch tr.Status {
												case "done", "complete":
													statusLbl, statusCol = "● Done", tc.Success
												case "needs_approval":
													statusLbl, statusCol = "● Needs you", tc.Warning
												case "failed":
													statusLbl, statusCol = "● Failed", tc.Error
												}
												ui.Text(c, statusLbl).FontSize(11).FontWeight(500).TextColor(statusCol).SingleLine()
											})
											if row.Clicked() {
												a.BotsTaskRecordID = tr.SessionID
												a.BotsInspectorOpen = true
											}
										}
									})
								}
								// Inline approval card
								if m.Approval != nil {
									appr := m.Approval
									ui.Column(c).Padding(12).Gap(8).Radius(12).
										Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.45)).Children(func() {
										ui.Text(c, appr.Title).FontSize(12.5).FontWeight(600).TextColor(tc.Text)
										ui.Text(c, appr.Summary).FontSize(12).TextColor(tc.TextMuted)
										if appr.Resolved {
											ui.Text(c, "Decision: "+appr.Decision).FontSize(11).FontWeight(500).TextColor(tc.Success)
										} else {
											ui.Row(c).Gap(6).Children(func() {
												if zPrimaryCTA(c, tc, "gappr-ok-"+m.ID, icons.TablerCheck, "Run it").Clicked() {
													a.BotGroups.ResolveApproval(g.ID, m.ID, "approved")
													if appr.TaskPrompt != "" && a.Agent != nil {
														if targetBot := a.Bots.Get(appr.BotID); targetBot != nil {
															_, _ = a.Agent.SpawnBotTask(a.Bots, targetBot, appr.Title, appr.TaskPrompt, "", "", false)
														}
													}
												}
												if zSecondaryCTA(c, tc, "gappr-skip-"+m.ID, nil, "Skip").Clicked() {
													a.BotGroups.ResolveApproval(g.ID, m.ID, "skipped")
												}
											})
										}
									})
								}
							})
						})
					}
				})
			})
		})
		a.renderBotsFloatingAvatar(c, tc, "grp-"+g.ID, lead, g.Name)
	})

	// Composer
	a.renderBotsComposer(c, tc, lead, nil, fmt.Sprintf("Message %s · @ to ask someone", g.Name),
		fmt.Sprintf("%s picks who answers unless you @mention someone", leadName),
		func(text string) {
			a.requestBotScrollToEnd(grpScrollKey)
			mentions := agent.ParseBotMentions(text, bots)
			msg := agent.BotGroupMessage{
				SenderKind: "user",
				Text:       text,
				Mentions:   mentions,
			}
			a.BotGroups.AppendMessage(g.ID, msg)
			targets := agent.RouteGroupTargets(g, msg, bots, 0)
			for _, tid := range targets {
				tb := a.Bots.Get(tid)
				if tb == nil {
					continue
				}
				reply := fmt.Sprintf("Got it — noted for **%s**.", tb.Name)
				var appr *agent.BotGroupApproval
				if g.BeforeAct == "ask" {
					appr = &agent.BotGroupApproval{
						ID:         fmt.Sprintf("appr-%s", tb.ID),
						Title:      fmt.Sprintf("Spawn task for %s?", tb.Name),
						Summary:    "Runs in a dedicated Task Session. All tool calls stay in Task records.",
						TaskPrompt: text,
						BotID:      tb.ID,
					}
					reply = "Ready to delegate this to a dedicated Task Session once you confirm."
				} else if a.Agent != nil {
					if sess, err := a.Agent.SpawnBotTask(a.Bots, tb, tb.Name+": "+truncateSimple(text, 32), text, "", "", false); err == nil && sess != nil {
						a.BotGroups.AppendMessage(g.ID, agent.BotGroupMessage{
							SenderKind: "bot",
							BotID:      tb.ID,
							ForBotID:   g.LeadBotID,
							Text:       "Started a background Task Session. Summary will appear here when finished.",
							Tasks: []agent.BotGroupTaskRef{
								{SessionID: sess.ID, BotID: tb.ID, Title: sess.Title, Status: "running"},
							},
						})
						continue
					}
				}
				a.BotGroups.AppendMessage(g.ID, agent.BotGroupMessage{
					SenderKind: "bot",
					BotID:      tb.ID,
					Text:       reply,
					Approval:   appr,
				})
			}
		})
}

func (a *AppUI) renderBotsDMView(c *ui.Context, tc theme.ThemeColors, bot *agent.BotProfile) {
	var home *agent.AgentSession
	if a.Agent != nil {
		home = a.Agent.EnsureBotHomeSession(a.Bots, bot)
	}

	ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 16).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).DragWindow().Children(func() {
		a.renderBotAvatar(c, tc, bot, 22, 6)
		ui.Text(c, bot.Name).FontSize(13).FontWeight(600).TextColor(tc.Text).SingleLine()
		ui.Text(c, bot.Role).FontSize(11.5).TextColor(tc.TextMuted).Grow(1).SingleLine()
		// Compact & Reset Session actions (Meta Muse lightweight context hygiene)
		compactHdr := ui.Row(c.Key("bdm-hdr-compact")).Size(26, 26).Radius(6).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Compact session context")
		if compactHdr.Hovered() {
			compactHdr.Background(tc.Hover)
		}
		compactHdr.Children(func() {
			ui.Icon(c, icons.TablerBolt).Width(13).Height(13).TextColor(tc.TextMuted)
		})
		if compactHdr.Clicked() && a.Agent != nil {
			if removed, err := a.Agent.CompactBotSession(a.Bots, bot); err != nil {
				a.queueToast(ui.Toast{Title: "Compact", Description: err.Error(), Type: "info"})
			} else {
				a.queueToast(ui.Toast{Title: "Session Compacted", Description: fmt.Sprintf("Removed %d older messages.", removed), Type: "success"})
			}
		}

		resetHdr := ui.Row(c.Key("bdm-hdr-reset")).Size(26, 26).Radius(6).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Reset session (clear chat & start fresh)")
		if resetHdr.Hovered() {
			resetHdr.Background(tc.Hover)
		}
		resetHdr.Children(func() {
			ui.Icon(c, icons.TablerRefresh).Width(13).Height(13).TextColor(tc.TextMuted)
		})
		if resetHdr.Clicked() {
			a.ShowBotResetConfirm = true
		}

		a.renderBotsDetailToggle(c, tc)
	})

	var orchData *orchBSPData
	if a.BotsDetailMode == "detailed" {
		orchData = a.prepareBotOrchestratorBSP(c)
	}

	ui.Row(c).Grow(1).FillHeight().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(func() {
			if a.BotsDetailMode == "detailed" && orchData == nil {
				ui.Row(c.Key("bots-det-strip")).Height(28).Padding(0, 16).Gap(6).AlignItems(ui.Center).
					Background(tc.PaneSubtle).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
					ui.Icon(c, icons.TablerActivity).Width(12).Height(12).TextColor(tc.Running)
					ui.Text(c, "Detailed view · Inline tool steps shown below · No active subagent workers").
						FontSize(11).TextColor(tc.TextMuted).SingleLine()
				})
			}
			dmScrollKey := "dm:" + bot.ID
			dmSS := a.botDMScrollState(bot.ID)
			dmMsgCount := 0
			if home != nil {
				dmMsgCount = len(home.Messages)
			}
			if a.shouldAutoScrollBot(dmScrollKey, dmSS, dmMsgCount) {
				dmSS.Y = math.MaxFloat32
			}
			ui.Box(c).Grow(1).FillWidth().Clip().Children(func() {
				ui.Scroll(c.Key("bots-dm-scroll-" + bot.ID)).Fill().TrackScroll(dmSS).Children(func() {
					topPad := float32(20)
					if !a.BotsInspectorOpen {
						topPad = 68
					}
					ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Column(c).Padding(topPad, 28, 20, 28).Gap(14).MaxWidth(760).FillWidth().Children(func() {
							var msgs []*agent.ChatMessage
							if home != nil {
								msgs = home.Messages
							}
							var tasks []agent.BotTaskSummary
							if a.Agent != nil {
								tasks = a.Agent.BotTasks(a.Bots, bot.ID)
							}
							if len(msgs) == 0 && len(tasks) == 0 {
								ui.Column(c).Padding(36, 16).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, fmt.Sprintf("Message %s directly", bot.Name)).FontSize(14).FontWeight(600).TextColor(tc.Text)
									ui.Text(c, "Quick chats stay clean here. Switch to Detailed to inspect inline tool steps and live subagents.").FontSize(12).TextColor(tc.TextMuted)
								})
							}

							// Merge persistent home messages with any legacy orphaned child task replies,
							// strictly sorted chronologically so user and assistant turns alternate properly.
							type dmEntry struct {
								role          string
								text          string
								timestamp     string
								sortKey       int64
								taskID        string
								subagentTitle string
								toolCount     int
								tools         []*agent.ToolExecution
								msgID         int
								running       bool
								fromLegacy    bool
							}
							var entries []dmEntry
							seenReplies := map[string]bool{}
							for _, m := range msgs {
								if m == nil {
									continue
								}
								txt := strings.TrimSpace(m.Text)
								if a.BotsDetailMode != "detailed" && m.Role != "model-change" {
									if isBotSystemNoiseMessage(m.Role, txt) {
										continue
									}
									txt = agent.StripBotToolNoise(txt)
									txt = stripWorkerLines(txt)
								}
								isRun := m.Role == "assistant" && !m.Done
								toolCnt := len(m.Tools)
								if txt == "" && !isRun && toolCnt == 0 && m.SubagentSessionID == "" {
									continue
								}
								ts := ""
								var sk int64
								if !m.Timestamp.IsZero() {
									ts = m.Timestamp.Format("15:04")
									sk = m.Timestamp.UnixNano()
								}
								if m.Role != "user" && txt != "" {
									seenReplies[strings.TrimSpace(txt)] = true
								}
								taskID := m.SubagentSessionID
								if taskID == "" && m.Role == "assistant" && home != nil && (toolCnt > 0 || len(m.Changes) > 0) {
									taskID = fmt.Sprintf("%s#turn-%d", home.ID, m.ID)
								}
								entries = append(entries, dmEntry{
									role:          m.Role,
									text:          txt,
									timestamp:     ts,
									sortKey:       sk,
									taskID:        taskID,
									subagentTitle: m.SubagentTitle,
									toolCount:     toolCnt,
									tools:         m.Tools,
									msgID:         m.ID,
									running:       isRun,
								})
							}
							for _, tk := range tasks {
								// Home-turn summaries are already represented by home.Messages above.
								if _, _, isTurn := agent.ParseTurnTaskID(tk.SessionID); isTurn {
									continue
								}
								var child *agent.AgentSession
								if tk.SessionID != "" && a.Agent != nil {
									child = a.Agent.EnsureSessionHydrated(tk.SessionID)
								}
								replyText := strings.TrimSpace(agent.StripBotToolNoise(tk.Summary))
								if replyText == "" && child != nil {
									for j := len(child.Messages) - 1; j >= 0; j-- {
										cm := child.Messages[j]
										if cm != nil && cm.Role == "assistant" && strings.TrimSpace(cm.Text) != "" {
											replyText = strings.TrimSpace(agent.StripBotToolNoise(cm.Text))
											break
										}
									}
								}
								isRun := tk.Status == "running" || tk.Status == "working" || tk.Status == "streaming"
								if replyText == "" && !isRun {
									continue
								}
								if replyText != "" && seenReplies[replyText] {
									continue
								}
								if replyText != "" {
									seenReplies[replyText] = true
								}
								ts := ""
								var sk int64
								if !tk.UpdatedAt.IsZero() {
									ts = tk.UpdatedAt.Format("15:04")
									sk = tk.UpdatedAt.UnixNano()
								}
								entries = append(entries, dmEntry{
									role:       "assistant",
									text:       replyText,
									timestamp:  ts,
									sortKey:    sk,
									taskID:     tk.SessionID,
									toolCount:  len(tk.Steps),
									running:    isRun,
									fromLegacy: true,
								})
							}

							sort.SliceStable(entries, func(i, j int) bool {
								if entries[i].sortKey != entries[j].sortKey {
									if entries[i].sortKey == 0 {
										return true
									}
									if entries[j].sortKey == 0 {
										return false
									}
									return entries[i].sortKey < entries[j].sortKey
								}
								if entries[i].msgID != entries[j].msgID && entries[i].msgID > 0 && entries[j].msgID > 0 {
									return entries[i].msgID < entries[j].msgID
								}
								if entries[i].role != entries[j].role {
									return entries[i].role == "user"
								}
								return false
							})

							for ei, ent := range entries {
								if ent.role == "model-change" {
									a.renderBotModelChangeDivider(c, tc, ei, ent.text)
									continue
								}
								if ent.role == "user" {
									ui.Row(c.Key(fmt.Sprintf("bdm-u-%d", ei))).FillWidth().Justify(ui.End).Children(func() {
										ui.Column(c).MaxWidth(520).Padding(10, 14).Radius(12).
											Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).Children(func() {
											ui.Text(c, ent.text).FontSize(13).TextColor(tc.Text)
										})
									})
									continue
								}
								timeLbl := ""
								if ent.timestamp != "" {
									timeLbl = "  " + ent.timestamp
								}
								e := ent
								ui.Row(c.Key(fmt.Sprintf("bdm-a-%d", ei))).Gap(10).AlignItems(ui.Start).FillWidth().Children(func() {
									a.renderBotAvatar(c, tc, bot, 28, 7)
									ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
										ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
											ui.Text(c, bot.Name+timeLbl).FontSize(11.5).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
											if e.running {
												ui.Spinner(c).Size(10, 10).Label("")
												ui.Text(c, "Thinking…").FontSize(10.5).TextColor(tc.Running)
											}
											if e.taskID != "" {
												chipLbl := "Details"
												if e.toolCount > 0 {
													chipLbl = fmt.Sprintf("Subagent · %d steps", e.toolCount)
												}
												openChip := ui.Row(c.Key(fmt.Sprintf("bdm-tk-%d", ei))).Height(18).Padding(0, 6).Radius(4).
													AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.PaneSubtle).
													BorderWidth(1).BorderColor(tc.BorderSubtle)
												openChip.Children(func() {
													ui.Text(c, chipLbl).FontSize(9.5).TextColor(tc.TextMuted)
												})
												if openChip.Clicked() {
													a.TaskInspectSessionID = e.taskID
													a.TaskInspectSelectedIdx = 0
													a.ShowTaskInspectModal = true
												}
											}
										})
										// In Detailed mode, show inline tool execution steps directly inside the chat bubble.
										if a.BotsDetailMode == "detailed" && len(e.tools) > 0 {
											ui.Column(c.Key(fmt.Sprintf("bdm-tools-%d", ei))).FillWidth().Padding(8, 10).Gap(4).Radius(8).
												Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
												for ti, tl := range e.tools {
													if tl == nil {
														continue
													}
													dotCol := tc.Ok
													if tl.Status == "running" {
														dotCol = tc.Running
													} else if tl.Status == "failed" || tl.Status == "error" {
														dotCol = tc.Danger
													}
													ui.Row(c.Key(fmt.Sprintf("bdm-tl-%d-%d", ei, ti))).Gap(6).AlignItems(ui.Center).Children(func() {
														ui.Box(c).Size(6, 6).Radius(3).Background(dotCol).Shrink(0)
														ui.Text(c, tl.ToolName).FontSize(11).FontWeight(600).Font(theme.FontMono).TextColor(tc.Text).Shrink(0)
														if cmd := truncateSimple(tl.Command, 60); cmd != "" {
															ui.Text(c, cmd).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted).Grow(1).SingleLine()
														}
													})
												}
											})
										}
										if e.text != "" {
											if diag, ok := ParseDiagnosticError(e.text); ok {
												a.renderDiagnosticErrorCard(c, tc, fmt.Sprintf("bot-%s-%d", bot.ID, ei), diag)
											} else if isSystemModelEcho(e.text) {
												ui.Box(c).Padding(3, 8).Radius(theme.RadiusPillV2).
													Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
													ui.Text(c, e.text).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine()
												})
											} else {
												a.renderBotsMarkdown(c, e.text)
											}
										}
										// Compact Muse-style Subagent Task Card
										if e.subagentTitle != "" && e.taskID != "" {
											stLabel, stCol := "Subagent", tc.Running
											if sub := a.findAgentSessionByID(e.taskID); sub != nil {
												switch sub.Status {
												case "running":
													stLabel, stCol = "Running", tc.Running
												case "completed", "done", "idle":
													stLabel, stCol = "Complete", tc.Ok
												case "failed", "error":
													stLabel, stCol = "Failed", tc.Danger
												}
											}
											card := ui.Row(c.Key(fmt.Sprintf("bdm-subcard-%d", ei))).Padding(8, 11).Gap(9).Radius(9).
												Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).
												AlignItems(ui.Center).Cursor(ui.CursorPointer)
											if card.Hovered() {
												card.Background(tc.Hover)
											}
											card.Children(func() {
												ui.Box(c).Size(7, 7).Radius(4).Background(stCol)
												ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
													ui.Text(c, e.subagentTitle).FontSize(12).FontWeight(600).TextColor(tc.Text).SingleLine()
													ui.Text(c, stLabel+" · Click to inspect steps").FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
												})
												ui.Icon(c, icons.TablerChevronRight).Width(13).Height(13).TextColor(tc.TextMuted)
											})
											if card.Clicked() {
												a.TaskInspectSessionID = e.taskID
												a.TaskInspectSelectedIdx = 0
												a.ShowTaskInspectModal = true
											}
										}
									})
								})
							}

							// Tasks live strictly in the right inspector Tasks tab (never leaked into chat).
						})
					})
				})
				a.renderBotsFloatingAvatar(c, tc, "dm-"+bot.ID, bot, bot.Name)
			})

			a.renderBotsComposer(c, tc, bot, home, fmt.Sprintf("Message %s…", bot.Name), "",
				func(text string) {
					a.requestBotScrollToEnd(dmScrollKey)
					if a.Agent != nil {
						// Meta Muse model: send directly into the bot's persistent Home Chat
						// session so conversation history/memory is chained across turns.
						// Real tool runs & subagents surface in the right Tasks timeline.
						_, _ = a.Agent.SendBotMessage(a.Bots, bot, text)
					}
				})
		})

		// Only show the side-by-side Swarm Grid in Detailed mode when active workers exist.
		// Never steal half the screen with an empty placeholder column.
		if a.BotsDetailMode == "detailed" && orchData != nil {
			ui.Box(c).Grow(1).FillHeight().BorderWidth(0, 0, 0, 1).BorderColor(tc.BorderSubtle).Children(func() {
				a.renderBotOrchestratorBSPGrid(c, tc, orchData)
			})
		}
	})
}

func (a *AppUI) renderBotsMarkdown(c *ui.Context, text string) {
	if a.Agent != nil {
		if a.Agent.MdOpts.Theme == nil {
			a.Agent.MdOpts.Theme = a.ThemeMgr.MarkdownTheme()
		}
		markdown.View(c, text, &a.Agent.MdOpts)
		return
	}
	tc := a.ThemeMgr.Colors()
	ui.Text(c, text).FontSize(12.5).TextColor(tc.Text)
}

func (a *AppUI) botDMScrollState(botID string) *ui.ScrollState {
	if a.BotDMScrollStates == nil {
		a.BotDMScrollStates = map[string]*ui.ScrollState{}
	}
	ss, ok := a.BotDMScrollStates[botID]
	if !ok {
		ss = &ui.ScrollState{Y: math.MaxFloat32}
		a.BotDMScrollStates[botID] = ss
	}
	return ss
}

func (a *AppUI) botGroupScrollState(grpID string) *ui.ScrollState {
	if a.BotGroupScrollStates == nil {
		a.BotGroupScrollStates = map[string]*ui.ScrollState{}
	}
	ss, ok := a.BotGroupScrollStates[grpID]
	if !ok {
		ss = &ui.ScrollState{Y: math.MaxFloat32}
		a.BotGroupScrollStates[grpID] = ss
	}
	return ss
}

func (a *AppUI) requestBotScrollToEnd(key string) {
	if a.BotPendingScrollEnd == nil {
		a.BotPendingScrollEnd = map[string]bool{}
	}
	if a.BotFollowEnd == nil {
		a.BotFollowEnd = map[string]bool{}
	}
	a.BotPendingScrollEnd[key] = true
	a.BotFollowEnd[key] = true
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

func (a *AppUI) shouldAutoScrollBot(key string, ss *ui.ScrollState, msgCount int) bool {
	if a.BotLastMessageCounts == nil {
		a.BotLastMessageCounts = map[string]int{}
	}
	if a.BotFollowEnd == nil {
		a.BotFollowEnd = map[string]bool{}
	}
	prevCount, seen := a.BotLastMessageCounts[key]
	a.BotLastMessageCounts[key] = msgCount

	if a.BotPendingScrollEnd != nil && a.BotPendingScrollEnd[key] {
		delete(a.BotPendingScrollEnd, key)
		a.BotFollowEnd[key] = true
		return true
	}
	if !seen {
		a.BotFollowEnd[key] = true
		return true
	}
	if msgCount > prevCount && a.BotFollowEnd[key] {
		return true
	}
	// Follow the streaming agent continuously while parked at the bottom;
	// release immediately if the user scrolls upward away from the end.
	if ss != nil && ss.MaxY > 0 {
		if ss.Y >= ss.MaxY-24 {
			a.BotFollowEnd[key] = true
		} else {
			a.BotFollowEnd[key] = false
		}
	}
	return a.BotFollowEnd[key]
}

func (a *AppUI) renderBotModelChangeDivider(c *ui.Context, tc theme.ThemeColors, idx int, text string) {
	parts := strings.SplitN(text, "\n", 2)
	fromModel := strings.TrimSpace(parts[0])
	toModel := ""
	if len(parts) > 1 {
		toModel = strings.TrimSpace(parts[1])
	}
	ui.Row(c.Key(fmt.Sprintf("bdm-mchg-%d", idx))).FillWidth().Padding(4, 8).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).Height(1).Background(tc.Border.Alpha(0.7))
		ui.Row(c).Height(24).Radius(999).Padding(0, 10).Gap(5).AlignItems(ui.Center).
			Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).Children(func() {
			ui.Icon(c, icons.TablerSparkles).Width(11).Height(11).TextColor(tc.Accent)
			ui.Text(c, "Model changed").FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
			if fromModel != "" {
				ui.Text(c, shortModelName(fromModel)).FontSize(10.5).FontWeight(600).TextColor(tc.Text).SingleLine()
				ui.Icon(c, icons.TablerArrowRight).Width(10).Height(10).TextColor(tc.IconMuted)
			}
			if toModel != "" {
				ui.Text(c, shortModelName(toModel)).FontSize(10.5).FontWeight(600).TextColor(tc.Accent).SingleLine()
			}
		})
		ui.Box(c).Grow(1).Height(1).Background(tc.Border.Alpha(0.7))
	})
}

func (a *AppUI) renderBotsComposer(c *ui.Context, tc theme.ThemeColors, bot *agent.BotProfile, home *agent.AgentSession, placeholder, hint string, onSend func(string)) {
	// Resolve live bot-scoped configuration pills (independent from Agent Mode).
	permLabel := "Auto"
	permColor := tc.TextMuted
	modelLabel := "Model"
	effortLabel := "Med"
	curEffort := agent.EffortMedium
	curAgentID := ""
	if home != nil {
		curAgentID = strings.TrimSpace(home.AgentID)
		if strings.TrimSpace(home.Model) != "" {
			modelLabel = shortModelName(home.Model)
		}
		if home.ReasoningEffort != "" {
			curEffort = home.ReasoningEffort
		}
	}
	if curAgentID == "" && bot != nil {
		curAgentID = strings.TrimSpace(bot.AgentID)
	}
	if modelLabel == "Model" && bot != nil && strings.TrimSpace(bot.Model) != "" {
		modelLabel = shortModelName(bot.Model)
	}
	if home == nil && bot != nil && strings.TrimSpace(bot.ReasoningEffort) != "" {
		curEffort = agent.ReasoningEffort(bot.ReasoningEffort)
	}
	if a.Agent != nil {
		switch a.Agent.ExecutionMode {
		case agent.ModeAsk:
			permLabel, permColor = "Ask", tc.TextMuted
		case agent.ModeCode:
			permLabel, permColor = "Edits", tc.Success
		case agent.ModePlan:
			permLabel, permColor = "Plan", tc.TextMuted
		case agent.ModeBypass:
			permLabel, permColor = "Full access", tc.Warning
		}
		if curAgentID == "" && strings.TrimSpace(a.Agent.ActiveAgentID) != "" {
			curAgentID = a.Agent.ActiveAgentID
		}
		if modelLabel == "Model" && strings.TrimSpace(a.Agent.ActiveModel) != "" {
			modelLabel = shortModelName(a.Agent.ActiveModel)
		}
	}
	switch curEffort {
	case agent.EffortLow:
		effortLabel = "Low"
	case agent.EffortHigh:
		effortLabel = "High"
	default:
		effortLabel = "Med"
	}

	// Adaptive icon-only composer pills based strictly on actual chat column width (not Detailed toggle).
	winW, _ := c.Size()
	availW := winW - NavRailWidth
	if !a.BotsLeftSidebarHidden {
		availW -= 252
	}
	if a.BotsInspectorOpen {
		availW -= 292
	}
	compactToolbar := winW > 0 && availW < 460

	ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Padding(8, 24, 14, 24).Gap(6).MaxWidth(808).FillWidth().Children(func() {
			ui.Column(c.Key("bots-composer-card")).Radius(theme.RadiusDialog).Padding(12, 14, 10, 14).Gap(8).
				Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).Children(func() {
				in := ui.TextAreaBase(c.Key("bots-composer-in"), &a.BotsDraftText).Lines(1, 8).Placeholder(placeholder).FillWidth().Padding(2, 0).FontSize(13)
				in.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						if txt := strings.TrimSpace(a.BotsDraftText); txt != "" {
							a.BotsDraftText = ""
							k.SetText("")
							onSend(txt)
						}
						return true
					}
					return false // Shift+Enter inserts a newline
				})

				// Full Agent/ACP-style toolbar row (auto-collapses to crisp icons when narrow)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					// Attach (+)
					attachBtn := ui.Row(c.Key("bots-cmp-attach")).Size(28, 28).Radius(7).
						Background(tc.ToolbarControl).AlignItems(ui.Center).Justify(ui.Center).
						Cursor(ui.CursorPointer).Tooltip("Attach context")
					if attachBtn.Hovered() {
						attachBtn.Background(tc.ToolbarControlHover)
					}
					attachBtn.Children(func() {
						ui.Icon(c, icons.TablerPlus).Width(13).Height(13).TextColor(tc.IconMuted)
					})

					// Permission selector pill (icon-only with tooltip when narrow)
					permBtn := ui.Row(c.Key("bots-cmp-perm")).Height(28).Padding(0, 8).Gap(5).Radius(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Permission: " + permLabel)
					if compactToolbar {
						permBtn.Width(28).Padding(0, 0).Justify(ui.Center)
					}
					if permBtn.Hovered() {
						permBtn.Background(tc.ToolbarControlHover)
					}
					permBtn.Children(func() {
						ui.Icon(c, icons.TablerShield).Width(12).Height(12).TextColor(permColor)
						if !compactToolbar {
							ui.Text(c, permLabel).FontSize(11.5).FontWeight(500).TextColor(permColor).SingleLine()
							ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
						}
					})
					permBtn.Menu(func(m *ui.Menu) {
						if a.Agent == nil {
							return
						}
						if m.Item(menuChecked(a.Agent.ExecutionMode == agent.ModeAsk, "Ask before acting")).Chosen() {
							a.Agent.ExecutionMode = agent.ModeAsk
						}
						if m.Item(menuChecked(a.Agent.ExecutionMode == agent.ModeCode, "Auto-edit files")).Chosen() {
							a.Agent.ExecutionMode = agent.ModeCode
						}
						if m.Item(menuChecked(a.Agent.ExecutionMode == agent.ModePlan, "Plan mode")).Chosen() {
							a.Agent.ExecutionMode = agent.ModePlan
						}
						if m.Item(menuChecked(a.Agent.ExecutionMode == agent.ModeBypass, "Full access")).Chosen() {
							a.Agent.ExecutionMode = agent.ModeBypass
						}
					})

					ui.Box(c).Grow(1)

					// Model picker pill (icon-only with tooltip when narrow)
					modelBtn := ui.Row(c.Key("bots-cmp-model")).Height(28).Padding(0, 8).Gap(5).Radius(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Model: " + modelLabel)
					if compactToolbar {
						modelBtn.Width(28).Padding(0, 0).Justify(ui.Center)
					}
					if modelBtn.Hovered() {
						modelBtn.Background(tc.ToolbarControlHover)
					}
					modelBtn.Children(func() {
						ui.Icon(c, icons.TablerSparkles).Width(12).Height(12).TextColor(tc.IconMuted)
						if !compactToolbar {
							ui.Text(c, modelLabel).FontSize(11.5).FontWeight(500).TextColor(tc.Text).MaxWidth(150).SingleLine()
							ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
						}
					})
					if modelBtn.Clicked() {
						if bot != nil {
							a.ModelPaletteTargetBotID = bot.ID
						} else {
							a.ModelPaletteTargetBotID = ""
						}
						a.ShowModelPalette = true
						a.ModelSearchQuery = ""
						if curAgentID != "" {
							a.SelectedHarnessID = curAgentID
						}
					}

					// Reasoning effort selector pill (compact badge when narrow)
					effBtn := ui.Row(c.Key("bots-cmp-effort")).Height(28).Padding(0, 7).Gap(4).Radius(7).
						Background(tc.ToolbarControl).AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Tooltip("Reasoning effort: " + effortLabel)
					if effBtn.Hovered() {
						effBtn.Background(tc.ToolbarControlHover)
					}
					effBtn.Children(func() {
						shortEff := effortLabel
						if compactToolbar && len(shortEff) > 1 {
							shortEff = shortEff[:1]
						}
						ui.Text(c, shortEff).FontSize(11).FontWeight(600).TextColor(tc.Text).SingleLine()
						if !compactToolbar {
							ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
						}
					})
					effBtn.Menu(func(m *ui.Menu) {
						for _, lvl := range []struct {
							id    agent.ReasoningEffort
							label string
						}{
							{agent.EffortLow, "Low"},
							{agent.EffortMedium, "Medium"},
							{agent.EffortHigh, "High"},
						} {
							l := lvl
							if m.Item(menuChecked(curEffort == l.id, l.label)).Chosen() {
								if home != nil && a.Agent != nil {
									a.Agent.Lock()
									home.ReasoningEffort = l.id
									a.Agent.Unlock()
									a.Agent.SaveSessionToDiskAsync(home)
								}
								if bot != nil && a.Bots != nil {
									a.Bots.UpdateConfig(
										bot.ID, bot.Name, bot.Role, bot.SystemPrompt, bot.Limitations,
										bot.WorkspacePath, bot.AgentID, bot.AgentType, bot.Provider, bot.Model, string(l.id),
									)
									if a.BotPersonaEditID == bot.ID {
										a.syncBotPersonaDraft(a.Bots.Get(bot.ID))
									}
								}
							}
						}
					})

					// Send circular button
					send := ui.Row(c.Key("bots-composer-send")).Size(28, 28).Radius(999).
						Background(tc.Accent).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					send.Children(func() {
						ui.Icon(c, icons.TablerArrowUp).Width(14).Height(14).TextColor(tc.AccentForeground)
					})
					if send.Clicked() && strings.TrimSpace(a.BotsDraftText) != "" {
						txt := strings.TrimSpace(a.BotsDraftText)
						a.BotsDraftText = ""
						onSend(txt)
					}
				})
			})
			if hint != "" {
				ui.Text(c, hint).FontSize(11).TextColor(tc.TextMuted).Padding(0, 6)
			}
		})
	})
}

func shortModelName(id string) string {
	s := strings.TrimSpace(id)
	if idx := strings.LastIndex(s, "/"); idx >= 0 && idx+1 < len(s) {
		s = s[idx+1:]
	}
	if len(s) > 22 {
		return s[:22] + "…"
	}
	return s
}

func (a *AppUI) renderBotsTodayView(c *ui.Context, tc theme.ThemeColors, bots []*agent.BotProfile, groups []*agent.BotGroup) {
	ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 20).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).DragWindow().Children(func() {
		ui.Text(c, "Today").FontSize(13.5).FontWeight(600).TextColor(tc.Text)
	})
	ui.Scroll(c.Key("bots-today-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Padding(20, 24).Gap(10).MaxWidth(760).Children(func() {
			found := 0
			for _, g := range groups {
				for _, m := range g.Messages {
					if m.Approval != nil && !m.Approval.Resolved {
						found++
						grp := g
						msg := m
						ui.Row(c.Key("today-appr-"+msg.ID)).Padding(12, 14).Gap(10).Radius(12).
							Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.45)).
							AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, msg.Approval.Title).FontSize(13).FontWeight(600).TextColor(tc.Text)
								ui.Text(c, grp.Name+" · "+msg.Approval.Summary).FontSize(11.5).TextColor(tc.TextMuted)
							})
							if zPrimaryCTA(c, tc, "td-open-"+msg.ID, nil, "Open").Clicked() {
								a.BotsNavSection = "group"
								a.ActiveBotGroupID = grp.ID
							}
						})
					}
				}
			}
			if found == 0 {
				ui.Text(c, "All clear — no pending bot approvals right now.").FontSize(12.5).TextColor(tc.TextMuted)
			}
		})
	})
}

func (a *AppUI) renderBotsScheduleView(c *ui.Context, tc theme.ThemeColors) {
	ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 20).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).DragWindow().Children(func() {
		ui.Text(c, "Schedule").FontSize(13.5).FontWeight(600).TextColor(tc.Text)
	})
	ui.Column(c).Padding(24).Gap(8).Children(func() {
		ui.Text(c, "Routines linked to groups and bots appear here.").FontSize(12.5).TextColor(tc.TextMuted)
		if zSecondaryCTA(c, tc, "bots-open-auto", icons.TablerClock, "Open Automations").Clicked() {
			a.setMode(ModeAgent)
			a.openAutomationsSurface()
		}
	})
}

func (a *AppUI) renderBotsActivityView(c *ui.Context, tc theme.ThemeColors, bots []*agent.BotProfile) {
	ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 20).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).DragWindow().Children(func() {
		ui.Text(c, "Activity").FontSize(13.5).FontWeight(600).TextColor(tc.Text)
	})
	ui.Scroll(c.Key("bots-act-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Padding(20, 24).Gap(8).MaxWidth(760).Children(func() {
			cnt := 0
			if a.Agent != nil {
				for _, b := range bots {
					for _, tk := range a.Agent.BotTasks(a.Bots, b.ID) {
						t := tk
						cnt++
						row := ui.Row(c.Key("bact-"+t.SessionID)).Padding(10, 14).Gap(10).Radius(10).
							Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						row.Children(func() {
							a.renderBotAvatar(c, tc, b, 22, 6)
							ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								ui.Text(c, t.Title).FontSize(12.5).FontWeight(500).TextColor(tc.Text).SingleLine()
								ui.Text(c, b.Name+" · "+t.HarnessLabel).FontSize(11).TextColor(tc.TextMuted).SingleLine()
							})
							zStatusGlyph(c, tc, t.Status)
						})
						if row.Clicked() {
							a.BotsTaskRecordID = t.SessionID
							a.BotsInspectorOpen = true
						}
					}
				}
			}
			if cnt == 0 {
				ui.Text(c, "No bot task session records yet.").FontSize(12.5).TextColor(tc.TextMuted)
			}
		})
	})
}

func (a *AppUI) renderBotsRightInspector(c *ui.Context, tc theme.ThemeColors, bots []*agent.BotProfile, groups []*agent.BotGroup) {
	ui.Column(c.Key("bots-right-insp")).Width(292).FillHeight().Shrink(0).
		Background(tc.Sidebar).BorderWidth(0, 0, 0, 1).BorderColor(tc.SidebarBorder).Children(func() {
		// If a Task Session record is selected, show its full tools & progress log here!
		if a.BotsTaskRecordID != "" {
			baseID, turnMsgID, _ := agent.ParseTurnTaskID(a.BotsTaskRecordID)
			var sess *agent.AgentSession
			if a.Agent != nil {
				sess = a.Agent.EnsureSessionHydrated(baseID)
			} else {
				sess = a.findAgentSessionByID(baseID)
			}
			ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 12).Gap(6).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.SidebarBorder).Children(func() {
				ui.Text(c, "Task Session").FontSize(12.5).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
				if ui.Button(c, "×").Clicked() {
					a.BotsTaskRecordID = ""
				}
			})
			ui.Scroll(c.Key("bots-task-rec-scroll")).Grow(1).Padding(12).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					if sess == nil {
						ui.Text(c, "Task session not found").FontSize(12).TextColor(tc.TextMuted)
						return
					}
					ui.Text(c, sess.Title).FontSize(12.5).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, fmt.Sprintf("Status: %s · %s", sess.Status, sess.Model)).FontSize(11).TextColor(tc.TextMuted)
					if zPrimaryCTA(c, tc, "bots-open-full-sess", nil, "Open full session").Clicked() {
						a.setMode(ModeAgent)
						a.selectAgentSession(sess)
					}
					ui.Box(c).Height(1).FillWidth().Background(tc.Border)
					steps := buildTaskInspectStepsForTurn(sess, turnMsgID)
					ui.Text(c, fmt.Sprintf("Steps & tool calls (%d)", len(steps))).FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
					for _, st := range steps {
						ui.Column(c).Padding(8, 10).Radius(8).Background(tc.SurfaceRaised).Children(func() {
							ui.Text(c, strings.ToUpper(st.Kind)+" · "+st.Title).FontSize(9.5).FontWeight(600).TextColor(tc.TextMuted)
							if st.Output != "" {
								ui.Text(c, truncateSimple(st.Output, 220)).FontSize(11.5).TextColor(tc.Text)
							}
						})
					}
				})
			})
			return
		}

		// When a Bot DM is selected (and no task record overlay is open),
		// render the centered profile inspector (large avatar + edit badge,
		// status, 3-icon segmented tabs: Tasks / Approvals / Persona).
		if a.BotsNavSection == "bot" {
			if bot := a.Bots.Get(a.ActiveStandaloneBotID); bot != nil {
				a.renderStandaloneBotInspector(c, tc, bot)
				return
			}
		}

		// Group / Bot inspector
		var grp *agent.BotGroup
		if a.BotGroups != nil {
			grp = a.BotGroups.Get(a.ActiveBotGroupID)
		}
		if a.BotsNavSection != "group" || grp == nil {
			ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 14).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.SidebarBorder).Children(func() {
				ui.Text(c, "About").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
			})
			ui.Column(c).Padding(14).Gap(6).Children(func() {
				ui.Text(c, "Select a group or task card to inspect members, routing rules, and full tool records.").
					FontSize(12).TextColor(tc.TextMuted)
			})
			return
		}

		ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 14).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.SidebarBorder).Children(func() {
			ui.Text(c, "About this group").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
		})

		ui.Scroll(c.Key("bots-insp-scroll")).Grow(1).Padding(14).Children(func() {
			ui.Column(c).Gap(16).Children(func() {
				// Members
				ui.Column(c).Gap(6).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Members").FontSize(11.5).FontWeight(600).TextColor(tc.TextMuted).Grow(1)
						addM := ui.Row(c.Key("bots-insp-add-m")).Size(20, 20).Radius(5).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						addM.Children(func() {
							ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.TextMuted)
						})
						if addM.Clicked() {
							a.ShowBotMemberPicker = !a.ShowBotMemberPicker
						}
					})
					for _, mid := range grp.MemberBotIDs {
						mb := a.Bots.Get(mid)
						if mb == nil {
							continue
						}
						sub := mb.Role
						if mb.ID == grp.LeadBotID {
							sub = "Leads · picks who answers"
						}
						ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(3, 0).Children(func() {
							a.renderBotAvatar(c, tc, mb, 24, 6)
							ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								ui.Text(c, mb.Name).FontSize(12.5).FontWeight(500).TextColor(tc.Text).SingleLine()
								if sub != "" {
									ui.Text(c, sub).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
								}
							})
						})
					}
					if a.ShowBotMemberPicker {
						for _, b := range bots {
							already := false
							for _, mid := range grp.MemberBotIDs {
								if mid == b.ID {
									already = true
								}
							}
							if already {
								continue
							}
							cand := b
							addBtn := ui.Row(c.Key("add-mem-"+cand.ID)).Height(26).Padding(0, 8).Radius(6).
								Background(tc.ToolbarControl).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
							addBtn.Children(func() {
								ui.Icon(c, icons.TablerPlus).Width(10).Height(10).TextColor(tc.Text)
								ui.Text(c, cand.Name).FontSize(11.5).TextColor(tc.Text)
							})
							if addBtn.Clicked() {
								a.BotGroups.AddMember(grp.ID, cand.ID)
								a.ShowBotMemberPicker = false
							}
						}
					}
				})

				// Routing rules
				policyRow := func(label, value string, cycle func()) {
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(tc.TextMuted)
						btn := ui.Row(c.Key("bpol-"+label)).Height(30).Padding(0, 10).Radius(8).
							Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.Border).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						btn.Children(func() {
							ui.Text(c, value).FontSize(12).TextColor(tc.Text).Grow(1).SingleLine()
							ui.Icon(c, icons.TablerChevronDown).Width(12).Height(12).TextColor(tc.TextMuted)
						})
						if btn.Clicked() {
							cycle()
						}
					})
				}

				whoLbl := "Lead decides"
				switch grp.WhoAnswers {
				case "all":
					whoLbl = "All respond"
				case "mention_only":
					whoLbl = "Only @mentioned"
				}
				policyRow("Who answers", whoLbl, func() {
					next := "all"
					if grp.WhoAnswers == "all" {
						next = "mention_only"
					} else if grp.WhoAnswers == "mention_only" {
						next = "lead"
					}
					a.BotGroups.UpdatePolicy(grp.ID, next, grp.BeforeAct, grp.MaxHandoffs)
				})

				actLbl := "Ask me first"
				if grp.BeforeAct == "auto" {
					actLbl = "Act automatically"
				}
				policyRow("Before anyone acts", actLbl, func() {
					next := "auto"
					if grp.BeforeAct == "auto" {
						next = "ask"
					}
					a.BotGroups.UpdatePolicy(grp.ID, grp.WhoAnswers, next, grp.MaxHandoffs)
				})

				hoLbl := "Unlimited"
				if grp.MaxHandoffs > 0 {
					hoLbl = fmt.Sprintf("Up to %d", grp.MaxHandoffs)
				}
				policyRow("Hand-offs before asking you", hoLbl, func() {
					next := 3
					switch grp.MaxHandoffs {
					case 1:
						next = 3
					case 3:
						next = 5
					case 5:
						next = 0
					default:
						next = 1
					}
					a.BotGroups.UpdatePolicy(grp.ID, grp.WhoAnswers, grp.BeforeAct, next)
				})

				// Routines here
				ui.Column(c).Gap(6).Children(func() {
					ui.Text(c, "Routines here").FontSize(11.5).FontWeight(600).TextColor(tc.TextMuted)
					ui.Text(c, "No linked automations yet").FontSize(11.5).TextColor(tc.TextMuted)
				})
			})
		})
	})
}

func truncateSimple(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxLen {
		return string(r)
	}
	return string(r[:maxLen]) + "…"
}

// plainPreviewText strips common markdown markers so compact single-line
// Task Session previews stay crisp without raw "**", "`", or "#" tokens.
func plainPreviewText(s string) string {
	r := strings.NewReplacer("**", "", "__", "", "`", "", "## ", "", "# ", "", "\n", " ")
	return strings.TrimSpace(r.Replace(s))
}

// isBotSystemNoiseMessage returns true for synthetic worker lifecycle messages
// that belong in Task Session records, not in the clean Bot conversation UI.
func isBotSystemNoiseMessage(role, text string) bool {
	t := strings.TrimSpace(text)
	// Strip leading markdown blockquote/emphasis/code markers so
	// "> Started worker ..." and "Noted—`session-...`" are caught reliably.
	plain := strings.TrimLeft(t, "> `*_-")
	if role == "user" {
		if strings.HasPrefix(plain, "## Background Worker Update") ||
			strings.HasPrefix(plain, "Background Worker Update") ||
			strings.HasPrefix(plain, "## Task from Coordinator") ||
			strings.HasPrefix(plain, "[Background Worker Update]") {
			return true
		}
	}
	if role != "user" {
		if strings.HasPrefix(plain, "Started worker") ||
			strings.HasPrefix(plain, "Spawned worker") {
			return true
		}
		if strings.HasPrefix(plain, "Noted") && strings.Contains(t, "session-") {
			return true
		}
		// Suppress raw internal relay chatter containing "(session-XXXX)" IDs.
		if strings.Contains(t, "(session-") && strings.Contains(strings.ToLower(t), "completed") {
			return true
		}
	}
	return false
}

// stripWorkerLines removes inline "Started worker ..." lines from assistant
// replies so the chat UI displays only the clean agent response.
func stripWorkerLines(text string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		trim := strings.TrimLeft(strings.TrimSpace(ln), "> `*_-")
		if strings.HasPrefix(trim, "Started worker") || strings.HasPrefix(trim, "Spawned worker") {
			continue
		}
		out = append(out, ln)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// renderStandaloneBotInspector draws the ForgeADE v2 compact horizontal Bot
// profile inspector: 72px header (44px avatar + name + status + harness),
// 3 underline tabs (Tasks | Schedules | Profile), strict isTaskSession filter,
// and borderless grouped task timeline opening the 2-Pane Task Inspection Modal.
func (a *AppUI) renderStandaloneBotInspector(c *ui.Context, tc theme.ThemeColors, bot *agent.BotProfile) {
	if a.BotDrawerSubTab == "" {
		a.BotDrawerSubTab = "tasks"
	}
	var allTasks []agent.BotTaskSummary
	if a.Agent != nil {
		allTasks = a.Agent.BotTasks(a.Bots, bot.ID)
	}
	// Hard filter: drop casual greetings ("hi", "?", "thanks") without task/tool runs.
	var tasks []agent.BotTaskSummary
	for _, tk := range allTasks {
		baseID, _, _ := agent.ParseTurnTaskID(tk.SessionID)
		var sess *agent.AgentSession
		if baseID != "" && baseID == tk.SessionID {
			if a.Agent != nil {
				sess = a.Agent.EnsureSessionHydrated(baseID)
			} else {
				sess = a.findAgentSessionByID(baseID)
			}
		}
		if isTaskSession(tk, sess) {
			tasks = append(tasks, tk)
		}
	}
	pendingApprovals := 0
	for _, tk := range tasks {
		if tk.Status == "needs_approval" {
			pendingApprovals++
		}
	}

	ui.Scroll(c.Key("bots-dm-insp-scroll-" + bot.ID)).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Padding(10, 14, 18, 14).Gap(12).FillWidth().Children(func() {
			// Muse-style top-right close button (mirrors floating top bot avatar trigger)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Children(func() {
				cls := ui.Box(c.Key("binsp-close")).Size(26, 26).Radius(6).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Close info")
				if cls.Hovered() {
					cls.Background(tc.Hover)
				}
				cls.Children(func() {
					ui.Icon(c, icons.TablerX).Width(14).Height(14).TextColor(tc.TextMuted)
				})
				if cls.Clicked() {
					a.BotsInspectorOpen = false
				}
			})

			// Muse-style centered Profile Header: large avatar + edit pencil + name + Connected dot
			ui.Column(c.Key("binsp-center-hdr")).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				avatarWrap := ui.Box(c.Key("binsp-av-wrap")).Size(64, 64).Shrink(0)
				avatarWrap.Children(func() {
					a.renderBotAvatar(c, tc, bot, 62, 31)
					editBtn := ui.Box(c.Key("binsp-av-edit")).Absolute().Right(0).Bottom(0).Size(20, 20).Radius(10).
						Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Change Avatar")
					if editBtn.Hovered() {
						editBtn.Background(tc.Hover)
					}
					editBtn.Children(func() {
						ui.Icon(c, icons.TablerPencil).Width(10).Height(10).TextColor(tc.Text)
					})
					if editBtn.Clicked() {
						a.OpenBotAvatarModal(bot.ID)
					}
				})
				ui.Text(c, bot.Name).FontSize(15.5).FontWeight(700).TextColor(tc.Text).SingleLine()
				statusText, statusColor := "Connected", tc.Ok
				if bot.Paused {
					statusText, statusColor = "Paused", tc.TextMuted
				}
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(statusColor)
					ui.Text(c, statusText).FontSize(11).FontWeight(500).TextColor(statusColor)
				})
				if bot.Model != "" {
					ui.Text(c, truncateSimple(bot.Model, 28)).FontSize(10).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine()
				}
			})

			// 3 Muse-style icon+label segmented tabs: Tasks | Schedules | Profile
			ui.Row(c.Key("binsp-seg-tabs")).Height(32).Padding(3).Gap(3).FillWidth().Radius(999).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
				tab := func(id, label string, ic *ui.SVG, badge int) {
					active := a.BotDrawerSubTab == id || (id == "tasks" && a.BotDrawerSubTab == "approvals")
					btn := ui.Row(c.Key("binsp-tab-" + id)).Grow(1).FillHeight().Gap(4).Radius(999).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(label)
					if active {
						btn.Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border)
					} else if btn.Hovered() {
						btn.Background(tc.Hover)
					}
					btn.Children(func() {
						fg := tc.TextMuted
						if active {
							fg = tc.Text
						}
						ui.Icon(c, ic).Width(12).Height(12).TextColor(fg)
						ui.Text(c, label).FontSize(10.5).FontWeight(500).TextColor(fg).SingleLine()
						if badge > 0 {
							ui.Text(c, fmt.Sprintf("%d", badge)).FontSize(9.5).FontWeight(700).TextColor(tc.Warn)
						}
					})
					if btn.Clicked() {
						a.BotDrawerSubTab = id
					}
				}
				tab("tasks", "Tasks", icons.TablerChecklist, pendingApprovals)
				tab("schedules", "Sched", icons.TablerClock, 0)
				tab("persona", "Profile", icons.TablerUser, 0)
			})

			// Sub-tab body
			switch a.BotDrawerSubTab {
			case "persona":
				a.renderBotPersonaTab(c, tc, bot)
			case "schedules":
				ui.Column(c.Key("binsp-schedules")).Gap(8).Padding(4, 0).Children(func() {
					ui.Text(c, "No active cron schedules for "+bot.Name+".").FontSize(11.5).TextColor(tc.TextMuted)
					ui.Text(c, "Create recurring routines from Automations to see them here.").FontSize(10.5).TextColor(tc.TextMuted)
				})
			default: // "tasks" (borderless grouped timeline)
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%d subagent tasks", len(tasks))).FontSize(11).FontWeight(600).TextColor(tc.TextMuted).Grow(1)
					newSess := ui.Row(c.Key("binsp-new-sess")).Height(22).Padding(0, 8).Radius(theme.RadiusPillV2).Gap(4).
						Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).
						Cursor(ui.CursorPointer).Tooltip("New conversation thread with handoff")
					newSess.Children(func() {
						ui.Icon(c, icons.TablerPlus).Width(10).Height(10).TextColor(tc.Text)
						ui.Text(c, "New").FontSize(10.5).FontWeight(500).TextColor(tc.Text)
					})
					if newSess.Clicked() {
						a.newBotSessionWithHandoff(c, bot)
					}
				})
				if len(tasks) == 0 {
					ui.Text(c, "No subagent tasks yet. Tasks appear here when "+bot.Name+" runs tools or spawns background subagents.").FontSize(11.5).TextColor(tc.TextMuted)
					return
				}

				groupsOrder := []string{"SCHEDULED", "TODAY", "YESTERDAY", "OLDER"}
				grouped := map[string][]agent.BotTaskSummary{}
				now := a.timelineNow()
				for _, tk := range tasks {
					g := groupBotTimelineEntry(tk.Status, tk.UpdatedAt, now)
					grouped[g] = append(grouped[g], tk)
				}

				for _, grpName := range groupsOrder {
					list := grouped[grpName]
					if len(list) == 0 {
						continue
					}
					ui.Text(c, grpName).FontSize(10).FontWeight(600).LetterSpacing(0.6).TextColor(tc.TextMuted).Padding(6, 0, 2, 0)
					for _, tk := range list {
						t := tk
						title := strings.TrimPrefix(t.Title, bot.Name+": ")
						row := ui.Row(c.Key("binsp-tk-"+t.SessionID)).Padding(6, 6).Gap(8).Radius(theme.RadiusPillV2).
							AlignItems(ui.Start).Cursor(ui.CursorPointer)
						if row.Hovered() {
							row.Background(tc.Hover)
						}
						row.Children(func() {
							ui.Column(c).AlignItems(ui.Center).Gap(2).Padding(2, 0, 0, 0).Children(func() {
								zStatusGlyph(c, tc, t.Status)
								ui.Box(c).Width(1).Height(22).Background(tc.BorderSubtle)
							})
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, title).FontSize(12).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
									if !t.UpdatedAt.IsZero() {
										ui.Text(c, t.UpdatedAt.Format("15:04")).FontSize(10).Font(theme.FontMono).TextColor(tc.TextMuted).Shrink(0)
									}
								})
								if t.Summary != "" {
									sub := truncateSimple(plainPreviewText(agent.StripBotToolNoise(t.Summary)), 58)
									if sub != "" {
										ui.Text(c, sub).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
									}
								}
							})
						})
						if row.Clicked() {
							a.TaskInspectSessionID = t.SessionID
							a.TaskInspectSelectedIdx = 0
							a.ShowTaskInspectModal = true
						}
					}
				}
			}
		})
	})
}
