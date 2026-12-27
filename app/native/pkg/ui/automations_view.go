package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/automations"
)

func (a *AppUI) automationSecretsStore() *automations.SecretsStore {
	if a.AutomationSecrets != nil {
		return a.AutomationSecrets
	}
	if a.Engine != nil && a.Engine.DataDir != "" {
		a.AutomationSecrets = automations.NewSecretsStore(a.Engine.DataDir)
	}
	return a.AutomationSecrets
}

func (a *AppUI) automationAttentionCount() int {
	if a.Engine == nil || a.Engine.AutoMgr == nil {
		return 0
	}
	n := 0
	for _, it := range a.Engine.AutoMgr.List() {
		if it.NeedsApproval || it.UnreadFailures > 0 {
			n++
			continue
		}
		if len(it.Runs) > 0 && it.Runs[0].Status == "waiting_approval" {
			n++
		}
	}
	return n
}

func (a *AppUI) repeatableAutomationSuggestions() []automations.Suggestion {
	if a.Agent == nil {
		return nil
	}
	var samples []automations.PromptSample
	for _, sess := range a.Agent.AllSessions() {
		if sess == nil {
			continue
		}
		for _, m := range sess.Messages {
			if m != nil && m.Role == "user" && strings.TrimSpace(m.Text) != "" {
				ts := m.Timestamp
				if ts.IsZero() {
					ts = sess.UpdatedAt
				}
				samples = append(samples, automations.PromptSample{Text: m.Text, Timestamp: ts})
			}
		}
	}
	now := time.Now()
	raw := automations.DetectRepeatablePrompts(samples, now)
	var out []automations.Suggestion
	for _, s := range raw {
		if a.AutomationDismissed != nil && a.AutomationDismissed[s.ID] {
			continue
		}
		if a.AutomationSnoozed != nil {
			if until, ok := a.AutomationSnoozed[s.ID]; ok && now.Before(until) {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

func (a *AppUI) renderAutomationsSurface(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	if a.Engine == nil || a.Engine.AutoMgr == nil {
		ui.Column(c.Key("auto-unavail")).Fill().Center().Children(func() {
			ui.Text(c, "Automations manager unavailable").FontSize(12).TextColor(tc.TextMuted)
		})
		return
	}
	autoMgr := a.Engine.AutoMgr
	list := autoMgr.List()

	if a.SelectedAutomationID == "" && len(list) > 0 {
		a.SelectedAutomationID = list[0].ID
	}
	var selected *automations.Automation
	for i := range list {
		if list[i].ID == a.SelectedAutomationID {
			cp := list[i]
			selected = &cp
			break
		}
	}

	ui.Column(c.Key("automations-surface")).Fill().Background(tc.Canvas).Children(func() {
		// Seamless Top Header Bar
		ui.Row(c.Key("auto-top-hdr")).Height(50).Padding(0, 24).Gap(10).AlignItems(ui.Center).
			Background(tc.Canvas).Children(func() {
			if a.AutomationDetailOpen || a.AutomationEditing {
				backBtn := ui.Row(c.Key("auto-back-grid")).Height(28).Padding(0, 11).Gap(5).Radius(999).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.ToolbarControl)
				if backBtn.Hovered() {
					backBtn.Background(tc.ToolbarControlHover)
				}
				backBtn.Children(func() {
					ui.Icon(c, icons.TablerArrowLeft).Width(12).Height(12).TextColor(tc.IconMuted)
					ui.Text(c, "Automations").FontSize(12).FontWeight(500).TextColor(tc.Text)
				})
				if backBtn.Clicked() {
					a.AutomationDetailOpen = false
					a.AutomationEditing = false
				}
				if selected != nil && !a.AutomationEditing {
					ui.Icon(c, icons.TablerChevronRight).Width(12).Height(12).TextColor(tc.IconMuted)
					ui.Text(c, selected.Name).FontSize(13).FontWeight(600).TextColor(tc.Text).SingleLine()
				} else if a.AutomationEditing {
					ui.Icon(c, icons.TablerChevronRight).Width(12).Height(12).TextColor(tc.IconMuted)
					ui.Text(c, "Edit Draft").FontSize(13).FontWeight(600).TextColor(tc.Text)
				}
			} else {
				ui.Text(c, "Automations").FontSize(14).FontWeight(600).TextColor(tc.Text)
			}
			ui.Box(c).Grow(1)
			askBtn := ui.Row(c.Key("auto-ask-agent-btn")).Height(30).Padding(0, 12).Radius(999).Gap(5).
				Shrink(0).AlignItems(ui.Center).Background(tc.ToolbarControl).
				Cursor(ui.CursorPointer).Tooltip("Describe an automation in chat")
			if askBtn.Hovered() {
				askBtn.Background(tc.ToolbarControlHover)
			}
			askBtn.Children(func() {
				ui.Icon(c, icons.TablerSparkles).Width(12).Height(12).TextColor(tc.IconMuted).Shrink(0)
				ui.Text(c, "Ask Agent").FontSize(11.5).FontWeight(500).TextColor(tc.Text).SingleLine()
			})
			if askBtn.Clicked() {
				a.handleNewTask()
				a.AgentViewMode = AgentViewChat
				if a.Agent != nil {
					a.Agent.InputText = "Build a scheduled automation: "
				}
			}
			newBtn := ui.Row(c.Key("auto-new-btn")).Height(30).Padding(0, 13).Radius(999).Gap(5).
				Shrink(0).AlignItems(ui.Center).Background(tc.Accent).Cursor(ui.CursorPointer)
			if newBtn.Hovered() {
				newBtn.Opacity(0.9)
			}
			newBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.AccentForeground).Shrink(0)
				ui.Text(c, "New").FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground).SingleLine()
			})
			if newBtn.Clicked() {
				a.AutomationDraft = automations.Automation{
					Name:            "New Automation",
					Prompt:          "Summarize open pull requests and recent changes.",
					CronExpr:        "0 9 * * 1-5",
					RequireApproval: true,
					Revision:        1,
					Steps: []automations.AutomationStep{
						{ID: "step-1", Kind: "agent", Label: "Agent Step", Prompt: "Summarize open pull requests."},
					},
				}
				a.AutomationDraftUndo = nil
				a.AutomationDraftRedo = nil
				a.AutomationSelectedStepIdx = 0
				a.AutomationEditing = true
				a.AutomationDetailOpen = false
			}
			closeBtn := ui.Row(c.Key("auto-close-btn")).Size(30, 30).Radius(999).AlignItems(ui.Center).Justify(ui.Center).
				Shrink(0).Cursor(ui.CursorPointer).Background(tc.ToolbarControl).Tooltip("Back to Agent Chat")
			closeBtn.Children(func() {
				ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.IconMuted)
			})
			if closeBtn.Hovered() {
				closeBtn.Background(tc.ToolbarControlHover)
			}
			if closeBtn.Clicked() {
				a.AgentViewMode = AgentViewChat
			}
		})

		// Detail / Canvas Editor subview
		if a.AutomationEditing {
			a.renderAutomationCanvasEditor(c, tc, autoMgr)
			a.renderAutomationSecretsModal(c, tc, selected)
			return
		}
		if a.AutomationDetailOpen && selected != nil {
			a.renderAutomationDetail(c, tc, autoMgr, *selected)
			a.renderAutomationSecretsModal(c, tc, selected)
			return
		}

		// 4-card KPI summary strip
		activeCnt, runs7d, failed7d, needsYou := 0, 0, 0, 0
		cutoff := time.Now().Add(-7 * 24 * time.Hour)
		for _, it := range list {
			st := it.State()
			if st == "armed" || st == "active" || st == "running" {
				activeCnt++
			}
			if st == "needs_approval" {
				needsYou++
			}
			for _, r := range it.Runs {
				if r.StartedAt.IsZero() || r.StartedAt.After(cutoff) {
					runs7d++
					if r.Status == "failed" {
						failed7d++
					}
				}
			}
		}
		kpiPill := func(key, label, value string, dotCol ui.Color, valCol ui.Color) {
			ui.Row(c.Key("auto-kpi-"+key)).Height(28).Padding(0, 11).Gap(6).Radius(999).
				AlignItems(ui.Center).Shrink(0).Background(tc.ToolbarControl).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(dotCol).Shrink(0)
				ui.Text(c, value).FontSize(12).FontWeight(600).TextColor(valCol).SingleLine()
				ui.Text(c, label).FontSize(11).TextColor(tc.TextMuted).SingleLine()
			})
		}
		failedCol := tc.Text
		if failed7d > 0 {
			failedCol = tc.Error
		}
		needsCol := tc.Text
		if needsYou > 0 {
			needsCol = tc.Warning
		}

		// Clean overview & starter gallery
		ui.Scroll(c.Key("auto-grid-scroll")).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Padding(18, 24, 32, 24).Gap(20).MaxWidth(1080).FillWidth().Children(func() {
				ui.Row(c.Key("auto-kpi-strip")).Gap(8).Wrap().FillWidth().Children(func() {
					kpiPill("active", fmt.Sprintf("of %d active", len(list)), fmt.Sprintf("%d", activeCnt), tc.Success, tc.Text)
					kpiPill("runs", "runs (7d)", fmt.Sprintf("%d", runs7d), tc.TextMuted, tc.Text)
					kpiPill("failed", "failed", fmt.Sprintf("%d", failed7d), tc.Error, failedCol)
					kpiPill("needs", "need you", fmt.Sprintf("%d", needsYou), tc.Warning, needsCol)
				})

				if len(list) == 0 {
					ui.Column(c).Padding(18, 0, 8, 0).Gap(6).Children(func() {
						ui.Text(c, "Automations run on a schedule").FontSize(17).FontWeight(600).TextColor(tc.Text)
						ui.Text(c, "Pick a starter template below or click New to build a custom workflow.").FontSize(12.5).TextColor(tc.TextMuted)
					})
					type starterSpec struct {
						id, name, cron, desc, prompt string
						icon                         *ui.SVG
					}
					starters := []starterSpec{
						{
							id: "standup", name: "Daily Standup Digest", cron: "0 9 * * 1-5",
							desc:   "Summarize recent commits, open tasks, and blockers every weekday morning.",
							prompt: "Summarize git commits from the last 24 hours, pending board tasks, and any blockers.",
							icon:   icons.TablerClock,
						},
						{
							id: "review", name: "PR Review Sweep", cron: "0 */4 * * *",
							desc:   "Inspect changed files for bugs, missing tests, and security edge cases.",
							prompt: "Review all uncommitted or recent branch changes and report bugs, edge cases, and missing tests.",
							icon:   icons.TablerGitBranch,
						},
						{
							id: "health", name: "Build & Test Guard", cron: "0 18 * * 1-5",
							desc:   "Run build checks, vet, and unit tests then report any regressions.",
							prompt: "Run the project build, linter/vet, and unit tests. Summarize failures with exact file references.",
							icon:   icons.TablerTerminal,
						},
					}
					ui.Column(c.Key("auto-starter-gallery")).Gap(10).FillWidth().Children(func() {
						for _, st := range starters {
							s := st
							row := ui.Row(c.Key("auto-starter-"+s.id)).Padding(14, 16).Gap(12).Radius(14).
								AlignItems(ui.Center).Cursor(ui.CursorPointer).
								Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
							if row.Hovered() {
								row.Background(tc.ToolbarControlHover).BorderColor(tc.Input)
							}
							row.Children(func() {
								ui.Box(c).Size(34, 34).Radius(9).Shrink(0).
									Background(tc.ToolbarControl).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
									ui.Icon(c, s.icon).Width(15).Height(15).TextColor(tc.Text)
								})
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
										ui.Text(c, s.name).FontSize(13).FontWeight(600).TextColor(tc.Text).SingleLine()
										ui.Row(c).Height(18).Padding(0, 7).Radius(999).AlignItems(ui.Center).
											Background(tc.ToolbarControl).Children(func() {
											ui.Text(c, s.cron).FontSize(10).TextColor(tc.TextMuted).SingleLine()
										})
									})
									ui.Text(c, s.desc).FontSize(12).TextColor(tc.TextMuted)
								})
								ui.Icon(c, icons.TablerChevronRight).Width(14).Height(14).TextColor(tc.IconMuted).Shrink(0)
							})
							if row.Clicked() {
								a.AutomationDraft = automations.Automation{
									Name:     s.name,
									CronExpr: s.cron,
									Prompt:   s.prompt,
									Enabled:  true,
									Steps: []automations.AutomationStep{
										{ID: "step-1", Kind: "agent", Label: s.name, Prompt: s.prompt},
									},
								}
								a.AutomationSelectedStepIdx = 0
								a.AutomationEditing = true
								a.AutomationDetailOpen = false
							}
						}
					})
					return
				}

				// 2-column paired cards
				renderCard := func(it automations.Automation) {
					initial := "A"
					if strings.TrimSpace(it.Name) != "" {
						initial = strings.ToUpper(string([]rune(strings.TrimSpace(it.Name))[0]))
					}
					card := ui.Column(c.Key("auto-card-" + it.ID)).Grow(1).Padding(16).Gap(12).Radius(12).
						Background(tc.Surface.Alpha(0.8)).BorderWidth(1).BorderColor(tc.Border)
					card.Children(func() {
						// Header: monogram + name + green toggle switch
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(34, 34).Radius(8).Shrink(0).
								Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).
								AlignItems(ui.Center).Justify(ui.Center).Children(func() {
								ui.Text(c, initial).FontSize(13).FontWeight(700).TextColor(tc.Text)
							})
							ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								ui.Text(c, it.Name).FontSize(13.5).FontWeight(600).TextColor(tc.Text).SingleLine()
								sub := "Manual schedule"
								if it.CronExpr != "" {
									sub = it.CronExpr
								}
								ui.Text(c, sub).FontSize(11).TextColor(tc.TextMuted).SingleLine()
							})
							en := it.Enabled
							ui.Switch(c.Key("auto-sw-"+it.ID), &en)
							if en != it.Enabled {
								_, _ = autoMgr.SetEnabled(it.ID, en)
							}
						})

						// Aligned key-value metadata rows
						kv := func(k, v string) {
							ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
								ui.Text(c, k).Width(68).FontSize(11.5).TextColor(tc.TextMuted).Shrink(0)
								ui.Text(c, v).FontSize(11.5).TextColor(tc.Text).Grow(1).SingleLine()
							})
						}
						trigVal := "Manual"
						if it.CronExpr != "" {
							trigVal = it.CronExpr
						}
						nextVal := "Not scheduled"
						if it.NextRunAt != nil {
							nextVal = it.NextRunAt.Format("Mon 15:04")
						}
						kv("Trigger", trigVal)
						kv("Next", nextVal)
						kv("Status", strings.ReplaceAll(it.State(), "_", " "))

						// Embedded last-run strip with 6-tick green/red sparkline
						lastLabel := "No runs yet"
						lastCol := tc.TextMuted
						if len(it.Runs) > 0 {
							r := it.Runs[0]
							switch r.Status {
							case "succeeded":
								lastLabel = "Done"
								lastCol = tc.Success
							case "failed":
								lastLabel = "Failed"
								lastCol = tc.Error
							case "waiting_approval":
								lastLabel = "Needs approval"
								lastCol = tc.Warning
							default:
								lastLabel = r.Status
							}
							if !r.StartedAt.IsZero() {
								lastLabel += " · " + r.StartedAt.Format("Jan 2 15:04")
							}
						}
						ui.Row(c).Padding(8, 10).Gap(8).Radius(8).AlignItems(ui.Center).
							Background(tc.Canvas.Alpha(0.75)).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
							ui.Box(c).Size(7, 7).Radius(3.5).Background(lastCol).Shrink(0)
							ui.Text(c, lastLabel).FontSize(11).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
							ui.Row(c.Key("auto-hist-" + it.ID)).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
								const maxTicks = 6
								for ti := 0; ti < maxTicks; ti++ {
									col := tc.BorderSubtle
									runIdx := maxTicks - 1 - ti
									if runIdx < len(it.Runs) {
										switch it.Runs[runIdx].Status {
										case "succeeded":
											col = tc.Success
										case "failed":
											col = tc.Error
										case "waiting_approval", "running":
											col = tc.Warning
										default:
											col = tc.TextMuted
										}
									}
									ui.Box(c).Size(4, 12).Radius(1.5).Background(col)
								}
							})
						})

						// Action row: high-contrast inverted Run now + Edit
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							runBtn := ui.Row(c.Key("auto-grid-run-"+it.ID)).Height(28).Padding(0, 12).Radius(999).Gap(5).
								AlignItems(ui.Center).Background(tc.Text).Cursor(ui.CursorPointer)
							if runBtn.Hovered() {
								runBtn.Opacity(0.9)
							}
							runBtn.Children(func() {
								ui.Icon(c, icons.TablerPlayerPlay).Width(10).Height(10).TextColor(tc.AccentForeground)
								ui.Text(c, "Run now").FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
							})
							if runBtn.Clicked() {
								a.SelectedAutomationID = it.ID
								a.AutomationDetailOpen = true
								autoMgr.MarkFailuresSeen(it.ID)
							}

							editBtn := ui.Row(c.Key("auto-grid-edit-"+it.ID)).Height(28).Padding(0, 11).Radius(999).Gap(5).
								AlignItems(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
							if editBtn.Hovered() {
								editBtn.Background(tc.Text.Alpha(0.08))
							}
							editBtn.Children(func() {
								ui.Icon(c, icons.TablerPencil).Width(11).Height(11).TextColor(tc.IconMuted)
								ui.Text(c, "Edit").FontSize(11).FontWeight(500).TextColor(tc.Text)
							})
							if editBtn.Clicked() {
								a.SelectedAutomationID = it.ID
								a.AutomationDetailOpen = true
								a.AutomationEditing = false
								autoMgr.MarkFailuresSeen(it.ID)
							}
							ui.Box(c).Grow(1)
							if it.UnreadFailures > 0 {
								Badge(c, tc, fmt.Sprintf("%d failed", it.UnreadFailures), tc.Error)
							}
						})
					})
				}

				for i := 0; i < len(list); i += 2 {
					idx := i
					ui.Row(c.Key(fmt.Sprintf("auto-grid-row-%d", idx))).Gap(14).FillWidth().Children(func() {
						renderCard(list[idx])
						if idx+1 < len(list) {
							renderCard(list[idx+1])
						} else {
							ui.Box(c).Grow(1)
						}
					})
				}
			})
		})
	})

	a.renderAutomationSecretsModal(c, tc, selected)
	return
}

func (a *AppUI) renderAutomationStateBadge(c *ui.Context, tc theme.ThemeColors, state string) {
	lbl := "Disabled"
	col := tc.TextMuted
	switch state {
	case "needs_approval":
		lbl = "Needs approval"
		col = tc.Warning
	case "armed":
		lbl = "Armed"
		col = tc.Success
	}
	ui.Row(c).Padding(1, 6).Radius(4).Background(col.Alpha(0.15)).Children(func() {
		ui.Text(c, lbl).FontSize(9.5).FontWeight(600).TextColor(col).SingleLine()
	})
}

func (a *AppUI) renderAutomationDetail(c *ui.Context, tc theme.ThemeColors, autoMgr *automations.Manager, item automations.Automation) {
	issues := item.ValidationIssues()

	// Header bar
	ui.Row(c.Key("auto-det-hdr")).Padding(12, 18).Gap(8).AlignItems(ui.Center).
		Background(tc.Surface).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, item.Name).FontSize(14).FontWeight(600).TextColor(tc.Text)
				a.renderAutomationStateBadge(c, tc, item.State())
				if item.Revision > 0 {
					ui.Text(c, fmt.Sprintf("rev %d", item.Revision)).FontSize(10).TextColor(tc.TextMuted)
				}
			})
			if item.Description != "" {
				ui.Text(c, item.Description).FontSize(11).TextColor(tc.TextMuted).SingleLine()
			}
		})

		if item.NeedsApproval {
			btnLbl := "Approve and arm"
			if !item.Enabled && item.CronExpr == "" {
				btnLbl = "Approve"
			}
			appBtn := ui.Row(c.Key("auto-approve-btn")).Height(28).Padding(0, 12).Radius(6).
				Background(tc.Success).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if len(issues) > 0 {
				appBtn.Background(tc.TextMuted.Alpha(0.25))
			}
			appBtn.Children(func() {
				ui.Text(c, btnLbl).FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
			})
			if appBtn.Clicked() && len(issues) == 0 {
				if _, err := autoMgr.Approve(item.ID, item.CronExpr != ""); err != nil {
					a.queueToast(ui.Toast{Title: "Approval failed", Description: err.Error(), Type: "error"})
				} else {
					a.queueToast(ui.Toast{Title: "Automation Approved", Description: item.Name, Type: "success"})
				}
			}
		}

		runBtn := ui.Row(c.Key("auto-run-now-btn")).Height(28).Padding(0, 10).Radius(6).Gap(5).
			AlignItems(ui.Center).Cursor(ui.CursorPointer)
		if item.NeedsApproval {
			runBtn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Tooltip("Approve revision before running")
		} else {
			runBtn.Background(tc.Accent)
		}
		runBtn.Children(func() {
			col := tc.Canvas
			if item.NeedsApproval {
				col = tc.TextMuted
			}
			ui.Icon(c, icons.TablerPlayerPlay).Width(11).Height(11).TextColor(col)
			ui.Text(c, "Run now").FontSize(11).FontWeight(600).TextColor(col)
		})
		if runBtn.Clicked() && !item.NeedsApproval {
			runStatus := "succeeded"
			for _, st := range item.Steps {
				if st.Kind == "approval" {
					runStatus = "waiting_approval"
					break
				}
			}
			wsDir := item.Workspace
			if wsDir == "" && a.Workspace != nil {
				wsDir = a.Workspace.RootDir
			}
			_, _ = autoMgr.RecordRun(item.ID, automations.Run{
				Workspace:   wsDir,
				TriggerKind: "manual",
				Status:      runStatus,
				Revision:    item.Revision,
				ApprovalMsg: "Approve automation run?",
			})
			if a.Agent != nil && runStatus != "waiting_approval" {
				sess := a.Agent.NewSession(item.Name)
				sess.WorkspacePath = wsDir
				a.Agent.SelectSession(sess.ID)
				a.AgentViewMode = AgentViewChat
				go func(p string) {
					_ = a.Agent.TriggerInternalTurn(sess, p)
				}(item.Prompt)
			}
			a.queueToast(ui.Toast{Title: "Automation Started", Description: item.Name, Type: "info"})
		}

		enLbl := "Enable"
		if item.Enabled {
			enLbl = "Disable"
		}
		enBtn := ui.Row(c.Key("auto-enable-btn")).Height(28).Padding(0, 10).Radius(6).
			BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		enBtn.Children(func() {
			ui.Text(c, enLbl).FontSize(11).TextColor(tc.Text)
		})
		if enBtn.Clicked() {
			_, _ = autoMgr.SetEnabled(item.ID, !item.Enabled)
		}

		editBtn := ui.Row(c.Key("auto-edit-btn")).Height(28).Padding(0, 10).Radius(6).
			BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		editBtn.Children(func() {
			ui.Text(c, "Edit").FontSize(11).TextColor(tc.Text)
		})
		if editBtn.Clicked() {
			a.AutomationDraft = item
			if len(a.AutomationDraft.Steps) == 0 {
				a.AutomationDraft.Steps = []automations.AutomationStep{
					{ID: "step-1", Kind: "agent", Label: "Agent Step", Prompt: item.Prompt, Tools: append([]string(nil), item.Tools...)},
				}
			}
			a.AutomationDraftUndo = nil
			a.AutomationDraftRedo = nil
			a.AutomationSelectedStepIdx = 0
			a.AutomationEditing = true
		}

		secBtn := ui.Row(c.Key("auto-secrets-btn")).Height(28).Padding(0, 10).Radius(6).
			BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		secBtn.Children(func() {
			ui.Text(c, "Secrets").FontSize(11).TextColor(tc.Text)
		})
		if secBtn.Clicked() {
			a.AutomationSecretModalOpen = true
		}

		delBtn := IconButton(c, tc, icons.TablerTrash, 13).Tooltip("Delete automation")
		if delBtn.Clicked() {
			a.confirmDialogLabeled("Delete Automation?", fmt.Sprintf("Delete “%s” and its run history?", item.Name), "Delete", func() {
				_ = autoMgr.Delete(item.ID)
				if a.SelectedAutomationID == item.ID {
					a.SelectedAutomationID = ""
				}
			}, nil)
		}
	})

	ui.Scroll(c.Key("auto-det-scroll")).Grow(1).Children(func() {
		ui.Column(c).Padding(16, 18).Gap(14).Children(func() {
			if len(issues) > 0 {
				ui.Column(c).Padding(10, 12).Gap(4).Radius(8).
					Background(tc.Error.Alpha(0.1)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.35)).Children(func() {
					ui.Text(c, fmt.Sprintf("%d issue(s) to fix before approval", len(issues))).FontSize(12).FontWeight(600).TextColor(tc.Error)
					for _, iss := range issues {
						ui.Text(c, "• "+iss).FontSize(11).TextColor(tc.Text)
					}
				})
			}

			// Run policy card
			ui.Column(c).Padding(12, 14).Gap(8).Radius(10).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Text(c, "Run policy").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
				trigDesc := "Run manually"
				if item.CronExpr != "" {
					trigDesc = fmt.Sprintf("Schedule: %s (local)", item.CronExpr)
				}
				ui.Text(c, "Trigger: "+trigDesc).FontSize(11.5).TextColor(tc.TextMuted)
				if nexts := item.NextRunTimes(3); len(nexts) > 0 {
					var ns []string
					for _, nt := range nexts {
						ns = append(ns, nt.Format("Mon Jan 2 15:04"))
					}
					ui.Text(c, "Next runs: "+strings.Join(ns, "  ·  ")).FontSize(11).TextColor(tc.TextMuted)
				}
				toolsDesc := "no tools (answer only)"
				if len(item.Tools) > 0 {
					toolsDesc = strings.Join(item.Tools, ", ")
				}
				ui.Text(c, "Tools: "+toolsDesc).FontSize(11).TextColor(tc.TextMuted)
				if len(item.AllowedHosts) > 0 {
					ui.Text(c, "Outbound hosts: "+strings.Join(item.AllowedHosts, ", ")).FontSize(11).TextColor(tc.TextMuted)
				}
				if len(item.Secrets) > 0 {
					store := a.automationSecretsStore()
					var secStates []string
					for _, sk := range item.Secrets {
						if store != nil && store.Has(sk) {
							secStates = append(secStates, sk+" (Saved)")
						} else {
							secStates = append(secStates, sk+" (Missing)")
						}
					}
					ui.Text(c, "Secrets: "+strings.Join(secStates, ", ")).FontSize(11).TextColor(tc.TextMuted)
				}
				ui.Text(c, "On failure: exponential backoff from 30s up to 1h").FontSize(10.5).TextColor(tc.TextMuted)
			})

			// Diagram card
			ui.Column(c).Padding(12, 14).Gap(8).Radius(10).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Text(c, "Diagram").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
				if len(item.Steps) <= 1 {
					lastSt := ""
					if len(item.Runs) > 0 {
						lastSt = item.Runs[0].Status
					}
					renderAutomationStepFlow(c, tc, "auto-diag-"+item.ID, item.CronExpr, item.Prompt, lastSt)
				} else {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
						trig := "Manual"
						if item.CronExpr != "" {
							trig = item.CronExpr
						}
						ui.Column(c).Padding(6, 10).Radius(8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
							ui.Text(c, "Trigger").FontSize(11).FontWeight(600).TextColor(tc.Text)
							ui.Text(c, trig).FontSize(10).TextColor(tc.TextMuted)
						})
						for _, st := range item.Steps {
							ui.Icon(c, icons.TablerArrowRight).Width(12).Height(12).TextColor(tc.TextMuted)
							ui.Column(c.Key("diag-st-"+st.ID)).Padding(6, 10).Radius(8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
								ui.Text(c, st.Label).FontSize(11).FontWeight(600).TextColor(tc.Text)
								ui.Text(c, st.Kind).FontSize(10).TextColor(tc.Accent)
							})
						}
					})
				}
			})

			// Runs list
			ui.Column(c).Padding(12, 14).Gap(8).Radius(10).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Text(c, fmt.Sprintf("Runs (%d)", len(item.Runs))).FontSize(12.5).FontWeight(600).TextColor(tc.Text)
				if len(item.Runs) == 0 {
					ui.Text(c, "No runs recorded yet.").FontSize(11).TextColor(tc.TextMuted)
				}
				for _, r := range item.Runs {
					run := r
					stCol := tc.Success
					switch run.Status {
					case "running":
						stCol = tc.Accent
					case "waiting_approval":
						stCol = tc.Warning
					case "failed":
						stCol = tc.Error
					case "cancelled", "skipped":
						stCol = tc.TextMuted
					}
					rRow := ui.Column(c.Key("run-"+run.ID)).Padding(8, 10).Gap(4).Radius(6).
						Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
					rRow.Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Row(c).Padding(1, 6).Radius(4).Background(stCol.Alpha(0.15)).Children(func() {
								ui.Text(c, run.Status).FontSize(9.5).FontWeight(600).TextColor(stCol)
							})
							trig := run.TriggerKind
							if trig == "" {
								trig = "manual"
							}
							ui.Text(c, trig).FontSize(10.5).TextColor(tc.TextMuted)
							ui.Text(c, run.StartedAt.Format("Jan 2 15:04:05")).FontSize(10.5).TextColor(tc.TextMuted).Grow(1)
							if run.DurationMs > 0 {
								ui.Text(c, fmt.Sprintf("%dms", run.DurationMs)).FontSize(10).TextColor(tc.TextMuted)
							}
						})
						if run.Status == "waiting_approval" {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								msg := run.ApprovalMsg
								if msg == "" {
									msg = "A run is waiting for your approval."
								}
								ui.Text(c, msg).FontSize(11).TextColor(tc.Text).Grow(1)
								appRun := ui.Row(c.Key("run-app-"+run.ID)).Height(22).Padding(0, 8).Radius(4).Background(tc.Success).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								appRun.Children(func() { ui.Text(c, "Approve").FontSize(10).FontWeight(600).TextColor(tc.AccentForeground) })
								if appRun.Clicked() {
									_, _ = autoMgr.DecideRunApproval(item.ID, run.ID, true)
								}
								rejRun := ui.Row(c.Key("run-rej-"+run.ID)).Height(22).Padding(0, 8).Radius(4).Background(tc.Error.Alpha(0.18)).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								rejRun.Children(func() { ui.Text(c, "Reject").FontSize(10).FontWeight(600).TextColor(tc.Error) })
								if rejRun.Clicked() {
									_, _ = autoMgr.DecideRunApproval(item.ID, run.ID, false)
								}
							})
						}
						if run.Error != "" {
							ui.Text(c, run.Error).FontSize(10.5).TextColor(tc.Error)
						}
					})
					if rRow.Clicked() {
						a.AutomationSelectedRunID = run.ID
					}
				}
			})
		})
	})
}

func (a *AppUI) pushAutomationUndo() {
	cp := a.AutomationDraft
	cp.Steps = append([]automations.AutomationStep(nil), a.AutomationDraft.Steps...)
	a.AutomationDraftUndo = append(a.AutomationDraftUndo, cp)
	a.AutomationDraftRedo = nil
}

func (a *AppUI) renderAutomationCanvasEditor(c *ui.Context, tc theme.ThemeColors, autoMgr *automations.Manager) {
	ui.Row(c.Key("auto-ed-hdr")).Padding(10, 18).Gap(8).AlignItems(ui.Center).
		Background(tc.Canvas).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Text(c, "Canvas Editor").FontSize(13).FontWeight(600).TextColor(tc.Text)
		ui.Row(c).Height(20).Padding(0, 8).Radius(999).AlignItems(ui.Center).Background(tc.Warning.Alpha(0.15)).Children(func() {
			ui.Text(c, "Draft").FontSize(10).FontWeight(600).TextColor(tc.Warning)
		})
		ui.Box(c).Grow(1)
		if ui.Button(c, "Undo").Disabled(len(a.AutomationDraftUndo) == 0).Clicked() {
			n := len(a.AutomationDraftUndo)
			a.AutomationDraftRedo = append(a.AutomationDraftRedo, a.AutomationDraft)
			a.AutomationDraft = a.AutomationDraftUndo[n-1]
			a.AutomationDraftUndo = a.AutomationDraftUndo[:n-1]
		}
		if ui.Button(c, "Redo").Disabled(len(a.AutomationDraftRedo) == 0).Clicked() {
			n := len(a.AutomationDraftRedo)
			a.AutomationDraftUndo = append(a.AutomationDraftUndo, a.AutomationDraft)
			a.AutomationDraft = a.AutomationDraftRedo[n-1]
			a.AutomationDraftRedo = a.AutomationDraftRedo[:n-1]
		}
		if ui.Button(c, "Discard").Clicked() {
			a.AutomationEditing = false
		}
		saveBtn := ui.Row(c.Key("auto-ed-save")).Height(28).Padding(0, 13).Radius(999).Shrink(0).
			Background(tc.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		saveBtn.Children(func() {
			ui.Text(c, "Save Revision").FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground).SingleLine()
		})
		if saveBtn.Hovered() {
			saveBtn.Opacity(0.9)
		}
		if saveBtn.Clicked() {
			a.AutomationDraft.RequireApproval = true
			if saved, err := autoMgr.Save(a.AutomationDraft); err != nil {
				a.queueToast(ui.Toast{Title: "Save failed", Description: err.Error(), Type: "error"})
			} else {
				a.SelectedAutomationID = saved.ID
				a.AutomationEditing = false
				a.queueToast(ui.Toast{Title: "Saved Draft Revision", Description: "Review and approve before running", Type: "info"})
			}
		}
	})

	ui.Row(c).Grow(1).Children(func() {
		// Left: Step list / canvas
		ui.Column(c).Grow(1).FillHeight().Padding(16).Gap(12).Children(func() {
			ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Add step:").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
				for _, kind := range []string{"agent", "http", "mcp", "condition", "foreach", "wait", "approval", "transform", "fail"} {
					k := kind
					chip := ui.Row(c.Key("add-step-"+k)).Height(24).Padding(0, 10).Radius(999).
						Background(tc.ToolbarControl).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if chip.Hovered() {
						chip.Background(tc.ToolbarControlHover)
					}
					chip.Children(func() { ui.Text(c, "+ "+k).FontSize(10.5).FontWeight(500).TextColor(tc.Text).SingleLine() })
					if chip.Clicked() {
						a.pushAutomationUndo()
						a.AutomationDraft.Steps = append(a.AutomationDraft.Steps, automations.AutomationStep{
							ID:    fmt.Sprintf("step-%d", time.Now().UnixNano()),
							Kind:  k,
							Label: strings.ToUpper(k[:1]) + k[1:] + " Step",
						})
						a.AutomationSelectedStepIdx = len(a.AutomationDraft.Steps) - 1
					}
				}
			})

			ui.Scroll(c.Key("auto-ed-steps")).Grow(1).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					if len(a.AutomationDraft.Steps) == 0 {
						ui.Column(c).Padding(48, 24).Gap(8).Radius(14).Center().
							Background(tc.SidebarControlSurface).Children(func() {
							ui.Box(c).Size(38, 38).Radius(10).Background(tc.ToolbarControl).
								AlignItems(ui.Center).Justify(ui.Center).Children(func() {
								ui.Icon(c, icons.TablerPlus).Width(16).Height(16).TextColor(tc.IconMuted)
							})
							ui.Text(c, "No steps yet").FontSize(13.5).FontWeight(600).TextColor(tc.Text)
							ui.Text(c, "Click any step type above (e.g. + agent) to build this workflow.").FontSize(12).TextColor(tc.TextMuted)
						})
					}
					for i := range a.AutomationDraft.Steps {
						idx := i
						st := a.AutomationDraft.Steps[idx]
						isSel := idx == a.AutomationSelectedStepIdx
						card := ui.Row(c.Key(fmt.Sprintf("ed-step-%d", idx))).Padding(10, 12).Gap(8).Radius(8).
							AlignItems(ui.Center).BorderWidth(1).Cursor(ui.CursorPointer)
						if isSel {
							card.Background(tc.Accent.Alpha(0.1)).BorderColor(tc.Accent)
						} else {
							card.Background(tc.Surface).BorderColor(tc.Border)
						}
						card.Children(func() {
							ui.Text(c, fmt.Sprintf("%d.", idx+1)).FontSize(11).TextColor(tc.TextMuted)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, st.Label).FontSize(12).FontWeight(600).TextColor(tc.Text)
								ui.Text(c, st.Kind).FontSize(10).TextColor(tc.Accent)
							})
							del := IconButton(c, tc, icons.TablerTrash, 12).Tooltip("Delete step")
							if del.Clicked() && len(a.AutomationDraft.Steps) > 1 {
								a.pushAutomationUndo()
								a.AutomationDraft.Steps = append(a.AutomationDraft.Steps[:idx], a.AutomationDraft.Steps[idx+1:]...)
								if a.AutomationSelectedStepIdx >= len(a.AutomationDraft.Steps) {
									a.AutomationSelectedStepIdx = len(a.AutomationDraft.Steps) - 1
								}
							}
						})
						if card.Clicked() {
							a.AutomationSelectedStepIdx = idx
						}
					}
				})
			})
		})

		// Right: Step & Trigger Inspector
		ui.Column(c).Width(300).FillHeight().Background(tc.Surface).
			BorderWidth(0, 0, 0, 1).BorderColor(tc.Border).Padding(14).Gap(10).Children(func() {
			ui.Text(c, "Inspector").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
			ui.Text(c, "Automation Name").FontSize(10.5).TextColor(tc.TextMuted)
			ui.TextInput(c, &a.AutomationDraft.Name).FillWidth()
			ui.Text(c, "Schedule (Cron or empty = Manual)").FontSize(10.5).TextColor(tc.TextMuted)
			ui.TextInput(c, &a.AutomationDraft.CronExpr).Placeholder("0 9 * * 1-5").FillWidth()
			ui.Text(c, "Prompt").FontSize(10.5).TextColor(tc.TextMuted)
			ui.TextInput(c, &a.AutomationDraft.Prompt).FillWidth()

			if a.AutomationSelectedStepIdx >= 0 && a.AutomationSelectedStepIdx < len(a.AutomationDraft.Steps) {
				st := &a.AutomationDraft.Steps[a.AutomationSelectedStepIdx]
				ui.Box(c).Height(1).FillWidth().Background(tc.Border)
				ui.Text(c, "Step: "+st.Kind).FontSize(11.5).FontWeight(600).TextColor(tc.Accent)
				ui.Text(c, "Label").FontSize(10.5).TextColor(tc.TextMuted)
				ui.TextInput(c, &st.Label).FillWidth()
				if st.Kind == "http" {
					ui.Text(c, "URL").FontSize(10.5).TextColor(tc.TextMuted)
					ui.TextInput(c, &st.URL).Placeholder("https://api.example.com/...").FillWidth()
				}
			}
		})
	})
}

func (a *AppUI) renderAutomationSecretsModal(c *ui.Context, tc theme.ThemeColors, selected *automations.Automation) {
	if !a.AutomationSecretModalOpen {
		return
	}
	store := a.automationSecretsStore()
	a.modal(c, &a.AutomationSecretModalOpen, func() {
		ui.Column(c.Key("auto-secrets-modal")).Width(440).Radius(12).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Padding(16).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Automation Secrets").FontSize(13).FontWeight(600).TextColor(tc.Text).Grow(1)
				if IconButton(c, tc, icons.TablerX, 13).Clicked() {
					a.AutomationSecretModalOpen = false
				}
			})
			ui.Text(c, "Values are stored locally (0600) and never shown to AI agents.").FontSize(11).TextColor(tc.TextMuted)

			if store != nil {
				keys := store.ListKeys()
				if selected != nil {
					used := map[string]bool{}
					for _, s := range selected.Secrets {
						used[s] = true
						status := "Missing"
						col := tc.Warning
						if store.Has(s) {
							status = "Saved"
							col = tc.Success
						}
						ui.Row(c.Key("sec-req-" + s)).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, s).FontSize(11).Font(theme.FontMono).TextColor(tc.Text).Grow(1)
							ui.Text(c, status).FontSize(10.5).FontWeight(600).TextColor(col)
						})
					}
					for _, k := range keys {
						if !used[k] {
							key := k
							ui.Row(c.Key("sec-un-" + key)).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, key).FontSize(11).Font(theme.FontMono).TextColor(tc.Text).Grow(1)
								ui.Text(c, "Saved (Unused)").FontSize(10).TextColor(tc.TextMuted)
								if IconButton(c, tc, icons.TablerTrash, 11).Clicked() {
									_ = store.Delete(key)
								}
							})
						}
					}
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &a.AutomationSecretKey).Placeholder("SECRET_NAME").Grow(1)
					ui.TextInput(c, &a.AutomationSecretVal).Placeholder("Value").Password().Grow(1)
					if ui.PrimaryButton(c, "Save").Clicked() && strings.TrimSpace(a.AutomationSecretKey) != "" {
						_ = store.Set(a.AutomationSecretKey, a.AutomationSecretVal)
						a.AutomationSecretKey = ""
						a.AutomationSecretVal = ""
						a.queueToast(ui.Toast{Title: "Secret Saved", Type: "success"})
					}
				})
			}
		})
	})
	_ = mygo.Clipboard
}
