package ui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
	mygoeditor "github.com/egoist/mygo/ui/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/git"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/board"
	internalgit "github.com/hasdev/forge-ade/core/git"
)

// Full-window surfaces opened from the sidebar dock, as forge-ade opens the
// Workflow Board and the Git Client as the agent area's main view.

// Agent area view modes.
const (
	AgentViewChat        = "chat"
	AgentViewBoard       = "board"
	AgentViewGit         = "git"
	AgentViewAutomations = "automations"
)

// openAutomationsSurface switches the agent area to the Automations tab.
func (a *AppUI) openAutomationsSurface() {
	a.setMode(ModeAgent)
	a.EditorPaneOpen = false
	a.IsGitClientOpen = false
	a.AgentViewMode = AgentViewAutomations
}

// openBoardSurface switches the agent area to the workflow board.
func (a *AppUI) openBoardSurface() {
	a.setMode(ModeAgent)
	a.AgentViewMode = AgentViewBoard
	a.RefreshBoard()
}

// openGitClientSurface switches the agent area or editor to the main full Git Client.
// When launched from Agent Mode (e.g. composer branch pill), it targets Agent's active
// repository; when launched from Editor Mode, it targets Editor's independent workspace.
func (a *AppUI) openGitClientSurface() {
	targetWs := ""
	if a.Mode == ModeEditor {
		a.IsGitClientOpen = true
		targetWs = a.EditorWorkspacePath
		if targetWs == "" && a.ExplorerWorkspace != nil {
			targetWs = a.ExplorerWorkspace.RootDir
		}
	} else {
		a.setMode(ModeAgent)
		a.AgentViewMode = AgentViewGit
		targetWs = a.AgentWorkspacePath
		if targetWs == "" && a.Workspace != nil {
			targetWs = a.Workspace.RootDir
		}
	}
	if a.Git != nil {
		if targetWs != "" {
			a.Git.SetWorkspace(targetWs)
		}
		a.Git.RefreshAsync()
	}
	a.loadGitRemoteURL()
}

// renderAgentView routes the agent area's main view, mirroring forge-ade's
// AgentContainer (chat / WorkflowBoardView / GitClientView).
func (a *AppUI) renderAgentView(c *ui.Context) {
	switch a.AgentViewMode {
	case AgentViewBoard:
		a.renderBoardSurface(c)
	case AgentViewGit:
		a.renderGitClientSurface(c)
	case AgentViewAutomations:
		a.renderAutomationsSurface(c)
	default:
		a.renderAgentChat(c)
	}
}

// ---------------------------------------------------------------------------
// Agent Workflow Board
// ---------------------------------------------------------------------------

// renderBoardSurface renders the full-width Agent Workflow Board kanban.
func (a *AppUI) renderBoardSurface(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	if a.Board == nil {
		a.RefreshBoard()
	}

	// Clean single-row top bar (drops bulky 64px icon-tile banner for Linear-style calm layout).
	ui.Column(c).Fill().Background(tc.Canvas).Children(func() {
		totalCount, activeCount, reviewCount, doneCount := 0, 0, 0, 0
		if a.Board != nil && a.Board.Data != nil {
			for _, col := range a.Board.Data.Columns {
				totalCount += len(col.Tasks)
				switch col.Status {
				case "in_progress":
					activeCount += len(col.Tasks)
				case "in_review", "in_testing":
					reviewCount += len(col.Tasks)
				case "done":
					doneCount += len(col.Tasks)
				}
			}
		}
		_ = reviewCount
		_ = doneCount

		ui.Row(c.Key("board-v2-hdr")).Height(42).Padding(0, 18, 0, 38).Gap(10).AlignItems(ui.Center).
			Background(tc.Pane).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).DragWindow().Children(func() {
			ui.Text(c, "Board").FontSize(14).FontWeight(600).TextColor(tc.Text)

			if totalCount > 0 {
				pillLbl := fmt.Sprintf("%d tasks", totalCount)
				if reviewCount > 0 {
					pillLbl = fmt.Sprintf("%d tasks · %d needs approval", totalCount, reviewCount)
				} else if activeCount > 0 {
					pillLbl = fmt.Sprintf("%d tasks · %d running", totalCount, activeCount)
				}
				ui.Row(c).Height(22).Padding(0, 8).Radius(999).Gap(6).AlignItems(ui.Center).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
					dotCol := tc.TextMuted
					if reviewCount > 0 {
						dotCol = tc.Warn
					} else if activeCount > 0 {
						dotCol = tc.Running
					}
					ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
					ui.Text(c, pillLbl).FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
				})
			}

			ui.Box(c).Grow(1)

			ui.Row(c).Width(210).Height(28).Radius(8).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Icon(c, icons.TablerSearch).Width(12).Height(12).TextColor(tc.IconMuted)
				ui.TextInputBase(c, &a.BoardSearchQuery).Placeholder("Search tasks…").Grow(1)
			})

			seg := ui.Row(c).Height(28).Radius(8).Background(tc.PaneSubtle).Gap(2).Padding(2).
				BorderWidth(1).BorderColor(tc.BorderSubtle)
			seg.Children(func() {
				segBtn := func(label string, icon *ui.SVG, active bool, onPick func()) {
					b := ui.Row(c).Height(22).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					icColor, txtColor := tc.IconMuted, tc.TextMuted
					weight := 500
					if active {
						b.Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border)
						icColor, txtColor = tc.Text, tc.Text
						weight = 600
					}
					b.Children(func() {
						ui.Icon(c, icon).Width(11).Height(11).TextColor(icColor)
						ui.Text(c, label).FontSize(11).FontWeight(weight).TextColor(txtColor)
					})
					if b.Clicked() {
						onPick()
					}
				}
				segBtn("Kanban", icons.TablerLayoutKanban, a.BoardViewMode != "list", func() { a.BoardViewMode = "" })
				segBtn("List", icons.TablerList, a.BoardViewMode == "list", func() { a.BoardViewMode = "list" })
			})

			newBtn := ui.Row(c).Height(28).Radius(6).Padding(0, 11).Gap(5).AlignItems(ui.Center).Justify(ui.Center).
				Background(tc.Accent).Cursor(ui.CursorPointer)
			newBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.TextInverse)
				ui.Text(c, "New Task").FontSize(11.5).FontWeight(600).TextColor(tc.TextInverse)
			})
			if newBtn.Hovered() {
				newBtn.Opacity(0.9)
			}
			if newBtn.Clicked() {
				a.NewBoardTaskTitle = ""
				a.NewBoardTaskDesc = ""
				a.NewBoardTaskPriority = "medium"
				a.NewBoardTaskStatus = "todo"
				a.ShowNewBoardTaskModal = true
			}
		})

		// Body
		if a.Board == nil || a.Board.Data == nil || len(a.Board.Data.Columns) == 0 {
			ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
				ui.Icon(c, icons.TablerLayoutKanban).Width(36).Height(36).TextColor(tc.IconMuted)
				ui.Text(c, "No board tasks").FontSize(14).FontWeight(600).TextColor(tc.TextMuted)
				ui.Text(c, "Tasks in .forge/board_tasks.json appear here.").FontSize(12).TextColor(tc.TextMuted)
				emptyNewBtn := ui.Row(c).Padding(6, 12).Radius(6).Background(tc.Accent).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				emptyNewBtn.Children(func() {
					ui.Icon(c, icons.TablerPlus).Width(13).Height(13).TextColor(tc.AccentForeground)
					ui.Text(c, "New Task").FontSize(12).FontWeight(500).TextColor(tc.AccentForeground)
				})
				if emptyNewBtn.Clicked() {
					a.NewBoardTaskTitle = ""
					a.NewBoardTaskDesc = ""
					a.NewBoardTaskPriority = "medium"
					a.NewBoardTaskStatus = "todo"
					a.ShowNewBoardTaskModal = true
				}
			})
			return
		}

		if a.BoardViewMode == "list" {
			a.renderBoardList(c, tc)
		} else {
			a.renderBoardColumns(c, tc)
		}
	})

}

func boardPriorityColor(tc theme.ThemeColors, priority string) ui.Color {
	switch strings.ToLower(strings.TrimSpace(priority)) {
	case "urgent":
		return tc.Error
	case "high":
		return tc.Warning
	case "low":
		return tc.TextMuted
	default:
		return tc.Accent
	}
}

func boardTaskMatchesQuery(t *board.Task, query string) bool {
	if query == "" {
		return true
	}
	return strings.Contains(strings.ToLower(t.Title), query) ||
		strings.Contains(strings.ToLower(t.Key), query) ||
		strings.Contains(strings.ToLower(t.Branch), query) ||
		strings.Contains(strings.ToLower(t.Assignee), query)
}

// renderBoardColumns draws the five-lane kanban with per-column create.
// renderBoardColumns draws CR-05's equal-width 4-column flex Kanban grid
// (To Do | In Progress | In Review | Done) with neutral surfaces and calm empty states.
func (a *AppUI) renderBoardColumns(c *ui.Context, tc theme.ThemeColors) {
	query := strings.ToLower(strings.TrimSpace(a.BoardSearchQuery))

	// Group into 4 canonical lanes so empty space never collapses or wastes 50% canvas.
	type lane struct {
		status string
		name   string
		tasks  []*board.Task
	}
	lanes := []lane{
		{status: "todo", name: "To Do"},
		{status: "in_progress", name: "In Progress"},
		{status: "in_review", name: "In Review"},
		{status: "done", name: "Done"},
	}
	for _, col := range a.Board.Data.Columns {
		idx := 0
		switch col.Status {
		case "in_progress":
			idx = 1
		case "in_review", "needs_approval", "in_testing":
			idx = 2
		case "done":
			idx = 3
		default:
			idx = 0
		}
		for _, t := range col.Tasks {
			if query == "" || boardTaskMatchesQuery(t, query) {
				lanes[idx].tasks = append(lanes[idx].tasks, t)
			}
		}
	}

	ui.Row(c.Key("board-4col-grid")).Grow(1).FillWidth().Padding(16).Gap(12).AlignItems(ui.Stretch).Children(func() {
		for ci, col := range lanes {
			ci := ci
			tasks := col.tasks

			colIcon := icons.TablerCircle
			colColor := tc.TextMuted
			switch col.status {
			case "in_progress":
				colIcon, colColor = icons.TablerBolt, tc.Running
			case "in_review":
				colIcon, colColor = icons.TablerShieldCheck, tc.Warn
			case "done":
				colIcon, colColor = icons.TablerCircleCheck, tc.Ok
			}

			// Neutral column surface for ALL 4 columns; semantic accent lives only on cards/badges.
			ui.Column(c.Key("board-col-" + col.status)).Grow(1).MinWidth(220).FillHeight().
				Radius(theme.RadiusPaneV2).Background(tc.PaneSubtle).
				BorderWidth(1).BorderColor(tc.BorderSubtle).Gap(0).Clip().Children(func() {
				// Full-width uppercase quiet column header
				ui.Row(c).Height(38).Padding(0, 12).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, colIcon).Width(13).Height(13).TextColor(colColor)
					ui.Text(c, strings.ToUpper(col.name)).FontSize(11).FontWeight(600).
						TextColor(tc.TextMuted).LetterSpacing(0.6).Grow(1).SingleLine()
					ui.Row(c).Height(18).Radius(999).Padding(0, 7).AlignItems(ui.Center).Justify(ui.Center).
						Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
						ui.Text(c, fmt.Sprintf("%d", len(tasks))).FontSize(10.5).FontWeight(600).TextColor(tc.TextMuted)
					})
					addBtn := ui.Row(c).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					addBtn.Children(func() {
						ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.IconMuted)
					})
					if addBtn.Hovered() {
						addBtn.Background(tc.Hover)
					}
					if addBtn.Clicked() {
						a.NewBoardTaskTitle = ""
						a.NewBoardTaskDesc = ""
						a.NewBoardTaskPriority = "medium"
						a.NewBoardTaskStatus = col.status
						a.ShowNewBoardTaskModal = true
					}
				})

				// Cards or calm full-width placeholder
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Column(c).Padding(4, 10, 12, 10).Gap(8).Children(func() {
						if len(tasks) == 0 {
							empty := ui.Column(c.Key("board-empty-"+col.status)).FillWidth().Center().Gap(6).
								Padding(24, 12).Radius(theme.RadiusCardV2).
								BorderWidth(1).BorderColor(tc.BorderSubtle)
							empty.Children(func() {
								ui.Text(c, "No active tasks").FontSize(11.5).TextColor(tc.TextMuted)
								create := ui.Row(c).Padding(4, 10).Radius(theme.RadiusPillV2).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer).
									Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border)
								create.Children(func() {
									ui.Icon(c, icons.TablerPlus).Width(11).Height(11).TextColor(tc.Text)
									ui.Text(c, "Add task").FontSize(11).FontWeight(500).TextColor(tc.Text)
								})
								if create.Hovered() {
									create.Background(tc.ToolbarControlHover)
								}
								if create.Clicked() {
									a.NewBoardTaskTitle = ""
									a.NewBoardTaskDesc = ""
									a.NewBoardTaskPriority = "medium"
									a.NewBoardTaskStatus = col.status
									a.ShowNewBoardTaskModal = true
								}
							})
							_ = empty
							return
						}
						for _, task := range tasks {
							t := task
							moveTask := func(targetStatus string) {
								go func() {
									_ = a.Board.MoveTaskStatus(t.ID, targetStatus)
									a.RefreshBoard()
									if a.Window != nil {
										a.Window.Invalidate()
									}
								}()
							}

							compact := a.BoardViewMode == "compact"
							cardPadV, cardPadH, cardGap := float32(10), float32(11), float32(7)
							if compact {
								cardPadV, cardPadH, cardGap = 7, 9, 4
							}
							isNeedsApproval := col.status == "in_review" || col.status == "needs_approval"
							isRunning := col.status == "in_progress"
							cardBorder := tc.Border
							if isNeedsApproval {
								cardBorder = tc.Warn.Alpha(0.42)
							} else if isRunning {
								cardBorder = tc.Running.Alpha(0.36)
							}
							card := ui.Column(c.Key("bcard-"+t.ID)).Radius(theme.RadiusCardV2).Padding(cardPadV+1, cardPadH+1).Gap(cardGap).
								Background(tc.Elevated).BorderWidth(1).BorderColor(cardBorder)
							if isNeedsApproval {
								card.BorderWidth(1, 1, 1, 3).BorderColor(tc.Warn)
							}
							if card.Hovered() {
								card.BorderColor(tc.FocusPaneRing)
							}
							card.Children(func() {
								// Top metadata row: Priority dot + Key + Quick Move
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									if t.Priority != "" {
										pCol := boardPriorityColor(tc, t.Priority)
										ui.Box(c).Size(6, 6).Radius(3).Background(pCol).Shrink(0)
									}
									if t.Key != "" {
										ui.Text(c, t.Key).FontSize(11).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
									}
									ui.Box(c).Grow(1)
									if ci > 0 {
										prevBtn := ui.Row(c.Key("bprev-"+t.ID)).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
										prevBtn.Tooltip("Move to " + a.Board.Data.Columns[ci-1].Name)
										prevBtn.Children(func() {
											ui.Icon(c, icons.TablerChevronLeft).Width(11).Height(11).TextColor(tc.IconMuted)
										})
										if prevBtn.Hovered() {
											prevBtn.Background(tc.Text.Alpha(0.08))
										}
										if prevBtn.Clicked() {
											moveTask(a.Board.Data.Columns[ci-1].Status)
										}
									}
									if ci < len(a.Board.Data.Columns)-1 {
										nextBtn := ui.Row(c.Key("bnext-"+t.ID)).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
										nextBtn.Tooltip("Move to " + a.Board.Data.Columns[ci+1].Name)
										nextBtn.Children(func() {
											ui.Icon(c, icons.TablerChevronRight).Width(11).Height(11).TextColor(tc.IconMuted)
										})
										if nextBtn.Hovered() {
											nextBtn.Background(tc.Text.Alpha(0.08))
										}
										if nextBtn.Clicked() {
											moveTask(a.Board.Data.Columns[ci+1].Status)
										}
									}
								})

								// Title
								ui.Text(c, t.Title).FontSize(12.5).FontWeight(600).TextColor(tc.Text)

								// Optional description preview (hidden in Compact density)
								if !compact {
									if desc := strings.TrimSpace(t.Description); desc != "" {
										if len(desc) > 96 {
											desc = strings.TrimSpace(desc[:96]) + "…"
										}
										ui.Text(c, desc).FontSize(11).TextColor(tc.TextMuted)
									}
								}

								// ForgeADE v2 Live Status & Approval Gate Strip (strict 4-layer density)
								if isRunning {
									ui.Row(c.Key("brun-"+t.ID)).Padding(4, 7).Gap(6).Radius(theme.RadiusPillV2).
										Background(tc.RunningBg).AlignItems(ui.Center).Children(func() {
										ui.Box(c).Size(6, 6).Radius(3).Background(tc.Running)
										ui.Text(c, "Agent executing").FontSize(10).FontWeight(600).TextColor(tc.Running).Grow(1)
										if t.SessionID != "" {
											insp := ui.Row(c.Key("binsp-run-"+t.ID)).Height(18).Padding(0, 6).Radius(4).
												AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border)
											insp.Children(func() {
												ui.Text(c, "Inspect").FontSize(9.5).FontWeight(600).TextColor(tc.Text)
											})
											if insp.Clicked() {
												a.TaskInspectSessionID = t.SessionID
												a.TaskInspectSelectedIdx = 0
												a.ShowTaskInspectModal = true
											}
										}
									})
								} else if isNeedsApproval {
									ui.Row(c.Key("bappr-"+t.ID)).Padding(4, 7).Gap(6).Radius(theme.RadiusPillV2).
										Background(tc.WarnBg).AlignItems(ui.Center).Children(func() {
										ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warn)
										ui.Text(c, "Needs approval").FontSize(10).FontWeight(600).TextColor(tc.Warn).Grow(1)
										cta := ui.Row(c.Key("bappr-cta-"+t.ID)).Height(18).Padding(0, 7).Radius(4).
											AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Warn)
										cta.Children(func() {
											ui.Text(c, "Inspect & Approve").FontSize(9.5).FontWeight(700).TextColor(tc.TextInverse)
										})
										if cta.Clicked() {
											if t.SessionID != "" {
												a.TaskInspectSessionID = t.SessionID
												a.TaskInspectSelectedIdx = 0
												a.ShowTaskInspectModal = true
											} else {
												a.ShowApprovalQueueModal = true
											}
										}
									})
								}

								// Footer: Worker avatar + Branch pill + Files touched + inline Start on todo cards
								isTodo := strings.EqualFold(col.status, "todo")
								hasFooter := isTodo || t.Branch != "" || t.Assignee != "" || t.SessionID != "" || t.FilesTouched > 0
								if hasFooter {
									ui.Row(c).Gap(6).Padding(2, 0, 0, 0).AlignItems(ui.Center).Children(func() {
										if t.Assignee != "" || t.SessionID != "" {
											workerLabel := t.Assignee
											if workerLabel == "" {
												workerLabel = "agent"
											}
											faceStatus := "idle"
											switch col.status {
											case "in_progress":
												faceStatus = "running"
											case "in_review", "in_testing", "done":
												faceStatus = "done"
											}
											wBtn := ui.Row(c.Key("bw-" + t.ID)).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer)
											wBtn.Children(func() {
												renderSubagentAvatar(c, tc, workerLabel, faceStatus, "", 18)
												ui.Text(c, workerLabel).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).MaxWidth(76).SingleLine()
											})
											if wBtn.Clicked() && t.SessionID != "" && a.Agent != nil {
												if sess := a.Agent.FindSession(t.SessionID); sess != nil {
													a.selectAgentSession(sess)
												}
											}
										}
										ui.Box(c).Grow(1)
										if t.FilesTouched > 0 {
											ui.Text(c, fmt.Sprintf("%df", t.FilesTouched)).FontSize(9.5).TextColor(tc.TextMuted).SingleLine()
										}
										if t.Branch != "" {
											ui.Row(c).Height(18).Radius(4).Padding(0, 5).Gap(3).AlignItems(ui.Center).
												Background(tc.Accent.Alpha(0.10)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.22)).
												Children(func() {
													ui.Icon(c, icons.TablerGitBranch).Width(9.5).Height(9.5).TextColor(tc.Accent)
													ui.Text(c, t.Branch).FontSize(9.5).FontWeight(500).TextColor(tc.Accent).MaxWidth(95).SingleLine()
												})
										}
										if isTodo {
											startBtn := ui.Row(c.Key("bstart-"+t.ID)).Height(20).Radius(5).Padding(0, 7).Gap(3).
												AlignItems(ui.Center).Cursor(ui.CursorPointer).
												Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
											if startBtn.Hovered() {
												startBtn.Background(tc.Accent.Alpha(0.14)).BorderColor(tc.Accent.Alpha(0.45))
											}
											startBtn.Children(func() {
												ui.Icon(c, icons.TablerPlayerPlay).Width(9).Height(9).TextColor(tc.Text)
												ui.Text(c, "Start").FontSize(10).FontWeight(600).TextColor(tc.Text).SingleLine()
											})
											if startBtn.Clicked() {
												moveTask("in_progress")
											}
										}
									})
								}
							})
							// Move + delete actions
							card.ContextMenu(func(m *ui.Menu) {
								if ci > 0 {
									if m.Item(fmt.Sprintf("Move to %s", a.Board.Data.Columns[ci-1].Name)).Chosen() {
										moveTask(a.Board.Data.Columns[ci-1].Status)
									}
								}
								if ci < len(a.Board.Data.Columns)-1 {
									if m.Item(fmt.Sprintf("Move to %s", a.Board.Data.Columns[ci+1].Name)).Chosen() {
										moveTask(a.Board.Data.Columns[ci+1].Status)
									}
								}
								m.Separator()
								if m.Item("Delete").Danger().Chosen() {
									go func() {
										_ = a.Board.DeleteTask(t.ID)
										a.RefreshBoard()
										if a.Window != nil {
											a.Window.Invalidate()
										}
									}()
								}
							})
						}
					})
				})
			})
		}
	})
}

// renderBoardList draws the list view of all tasks.
func (a *AppUI) renderBoardList(c *ui.Context, tc theme.ThemeColors) {
	query := strings.ToLower(strings.TrimSpace(a.BoardSearchQuery))
	ui.Scroll(c).Grow(1).Padding(12, 24).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			for ci, col := range a.Board.Data.Columns {
				ci := ci
				for _, t := range col.Tasks {
					if !boardTaskMatchesQuery(t, query) {
						continue
					}
					t := t
					row := ui.Row(c.Key("blist-"+t.ID)).Height(40).Radius(8).Padding(0, 12).Gap(10).AlignItems(ui.Center).
						Background(tc.Surface.Alpha(0.85)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.65))
					row.Children(func() {
						ui.Text(c, col.Name).FontSize(10.5).FontWeight(600).TextColor(tc.TextMuted).Width(86).SingleLine()
						if t.Key != "" {
							ui.Text(c, t.Key).FontSize(10.5).FontWeight(700).TextColor(tc.Accent).SingleLine()
						}
						ui.Text(c, t.Title).FontSize(12).FontWeight(500).Grow(1).MinWidth(0).SingleLine()
						if t.Assignee != "" {
							renderSubagentAvatar(c, tc, t.Assignee, "done", "", 18)
							ui.Text(c, t.Assignee).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
						}
						if t.Branch != "" {
							ui.Row(c).Height(18).Radius(4).Padding(0, 5).Gap(3).AlignItems(ui.Center).
								Background(tc.Accent.Alpha(0.10)).Children(func() {
								ui.Icon(c, icons.TablerGitBranch).Width(9.5).Height(9.5).TextColor(tc.Accent)
								ui.Text(c, t.Branch).FontSize(9.5).FontWeight(500).TextColor(tc.Accent).MaxWidth(110).SingleLine()
							})
						}
						if t.Priority != "" {
							Badge(c, tc, t.Priority, boardPriorityColor(tc, t.Priority))
						}
						if ci < len(a.Board.Data.Columns)-1 {
							nextBtn := ui.Row(c.Key("blnext-"+t.ID)).Size(20, 20).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
							nextBtn.Tooltip("Move to " + a.Board.Data.Columns[ci+1].Name)
							nextBtn.Children(func() {
								ui.Icon(c, icons.TablerChevronRight).Width(12).Height(12).TextColor(tc.IconMuted)
							})
							if nextBtn.Clicked() {
								targetStatus := a.Board.Data.Columns[ci+1].Status
								go func() {
									_ = a.Board.MoveTaskStatus(t.ID, targetStatus)
									a.RefreshBoard()
									if a.Window != nil {
										a.Window.Invalidate()
									}
								}()
							}
						}
					})
					if row.Hovered() {
						row.Background(tc.SurfaceRaised)
					}
				}
			}
		})
	})
}

// ---------------------------------------------------------------------------
// Git Client
// ---------------------------------------------------------------------------

func (a *AppUI) gitCenterPaneWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	if w <= 0 {
		return 960
	}
	if a.ShowLeftSidebar && a.Mode != ModeAgent {
		w -= a.LeftSidebarWidth
	}
	if a.ShowRightDrawer && a.SideToolsPinned {
		w -= a.RightDrawerWidth + 4
	}
	if w < 320 {
		w = 320
	}
	return w
}

// renderGitClientSurface renders forge-ade's full GitClientView: responsive
// toolbar with branch + remote ops, and Changes / History / Branches / PRs / Worktrees panes.
func (a *AppUI) renderGitClientSurface(c *ui.Context) {
	gm := a.Git
	if gm == nil {
		return
	}
	tc := a.ThemeMgr.Colors()
	// Render from a point-in-time snapshot: Refresh/Fetch/Pull/Push goroutines
	// write the manager's exported fields under its lock.
	snap := gm.Snapshot()
	availW := a.gitCenterPaneWidth(c)
	compact := availW < 920
	twoRow := availW < 760

	prLabel := "Pull Requests"
	if src, err := gm.RemoteSource(); err == nil && src != nil && src.IsGitLab {
		prLabel = "Merge Requests"
		if compact {
			prLabel = "MRs"
		}
	} else if compact {
		prLabel = "PRs"
	}

	remoteHost := ""
	if a.GitRemoteURL != "" {
		host := a.GitRemoteURL
		if i := strings.Index(host, "://"); i != -1 {
			host = host[i+3:]
		}
		if i := strings.IndexAny(host, "/:"); i != -1 {
			host = host[:i]
		}
		remoteHost = host
	}

	renderRemoteBtn := func(icon *ui.SVG, label, tooltip string, busy bool, run func() error) {
		padX := float32(10)
		if compact {
			padX = 8
		}
		b := ui.Row(c).Height(28).Radius(7).Padding(0, padX).Gap(5).AlignItems(ui.Center).Shrink(0).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).Tooltip(tooltip)
		b.Children(func() {
			if busy {
				ui.Spinner(c).Size(12, 12).Label("")
			} else {
				ui.Icon(c, icon).Width(13).Height(13).TextColor(tc.IconMuted).Shrink(0)
			}
			ui.Text(c, label).FontSize(11.5).FontWeight(500).SingleLine()
		})
		if b.Hovered() {
			b.Background(tc.SurfaceRaised)
		}
		if b.Clicked() && !busy {
			go func() {
				if err := run(); err != nil {
					a.queueToast(ui.Toast{Title: tooltip + " Failed", Description: err.Error(), Type: "error"})
				} else {
					a.queueToast(ui.Toast{Title: tooltip + " Completed", Type: "success"})
				}
			}()
		}
	}

	renderRefreshAndClose := func(includeRefresh, includeClose bool) {
		if includeRefresh {
			refreshBtn := ui.Row(c).Size(28, 28).Radius(7).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).Tooltip("Refresh Git Status")
			refreshBtn.Children(func() {
				ui.Icon(c, icons.TablerRefresh).Width(13).Height(13).TextColor(tc.IconMuted)
			})
			if refreshBtn.Hovered() {
				refreshBtn.Background(tc.SurfaceRaised)
			}
			if refreshBtn.Clicked() {
				gm.RefreshAsync()
				a.loadGitRemoteURL()
			}
		}
		if includeClose {
			closeBtn := ui.Row(c).Size(28, 28).Radius(7).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).Tooltip("Close Git Client")
			closeBtn.Children(func() {
				ui.Icon(c, icons.TablerX).Width(13).Height(13).TextColor(tc.IconMuted)
			})
			if closeBtn.Hovered() {
				closeBtn.Background(tc.Text.Alpha(0.05))
			}
			if closeBtn.Clicked() {
				if a.Mode == ModeEditor {
					a.IsGitClientOpen = false
				} else {
					a.AgentViewMode = AgentViewChat
				}
			}
		}
	}

	renderRemoteBadge := func() {
		if remoteHost == "" {
			return
		}
		ui.Row(c).Height(24).Radius(999).Padding(0, 9).Gap(5).AlignItems(ui.Center).Shrink(0).
			Background(tc.Success.Alpha(0.1)).BorderWidth(1).BorderColor(tc.Success.Alpha(0.3)).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(tc.Success).Shrink(0)
			ui.Text(c, remoteHost).FontSize(11).TextColor(tc.Success).MaxWidth(150).SingleLine()
		})
	}

	ui.Column(c).Fill().Background(tc.Canvas).Children(func() {
		// Row 1: Traffic-light clearance + Independent Project Selector + Branch switcher + tabs
		gcLeftPad := float32(12)
		bar := c.TitleBar()
		if bar.Left > 0 {
			gcLeftPad = max(bar.Left-NavRailWidth+16, 36)
		} else if runtime.GOOS == "darwin" {
			gcLeftPad = 36
		}
		gitRepoDir := ""
		if a.Mode == ModeEditor && a.EditorWorkspacePath != "" {
			gitRepoDir = a.EditorWorkspacePath
		} else if a.Workspace != nil {
			gitRepoDir = a.Workspace.RootDir
		}
		gitProjName := resolveProjectName(gitRepoDir)

		ui.Row(c).Height(46).Padding(0, 12, 0, gcLeftPad).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).DragWindow().Children(func() {
			projPill := ui.Row(c.Key("gc-proj-sel")).Height(28).Radius(7).Padding(0, 9).Gap(5).AlignItems(ui.Center).Shrink(0).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).
				Tooltip("Switch Git / Editor Project: " + gitRepoDir)
			projPill.Children(func() {
				ui.Icon(c, icons.TablerFolder).Width(13).Height(13).TextColor(tc.TextMuted).Shrink(0)
				ui.Text(c, gitProjName).FontSize(11.5).FontWeight(600).MaxWidth(110).SingleLine()
				ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted).Shrink(0)
			})
			if projPill.Hovered() {
				projPill.Background(tc.SurfaceRaised)
			}
			if projPill.Clicked() {
				a.openEditorProjectSwitcher()
			}

			if snap.Branch != "" {
				branchPill := ui.Row(c).Height(28).Radius(7).Padding(0, 9).Gap(5).AlignItems(ui.Center).Shrink(0).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).Tooltip("Switch Git Branch: " + snap.Branch)
				branchPill.Children(func() {
					ui.Icon(c, icons.TablerGitBranch).Width(13).Height(13).TextColor(tc.Accent).Shrink(0)
					ui.Text(c, snap.Branch).FontSize(11.5).FontWeight(600).MaxWidth(120).SingleLine()
					ui.Icon(c, icons.TablerChevronDown).Width(11).Height(11).TextColor(tc.IconMuted).Shrink(0)
				})
				if branchPill.Hovered() {
					branchPill.Background(tc.SurfaceRaised)
				}
				if branchPill.Clicked() {
					a.ShowBranchModal = true
				}
			}

			tabs := []struct {
				Tab  int
				Name string
			}{
				{git.GitTabChanges, fmt.Sprintf("Changes (%d)", len(snap.Staged)+len(snap.Unstaged)+len(snap.Untracked))},
				{git.GitTabHistory, "History"},
				{git.GitTabBranches, "Branches"},
				{git.GitTabPRs, prLabel},
				{git.GitTabWorktrees, "Worktrees"},
			}
			ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Scrollbars(false).Children(func() {
				ui.Row(c).Height(46).Gap(4).AlignItems(ui.Center).Children(func() {
					tabPadX := float32(10)
					if compact {
						tabPadX = 8
					}
					for _, tab := range tabs {
						t := tab
						active := gm.ActiveTab == t.Tab
						b := ui.Row(c.Key(fmt.Sprintf("gctab-%d", t.Tab))).Height(28).Radius(7).Padding(0, tabPadX).
							AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Cursor(ui.CursorPointer)
						b.Children(func() {
							txt := ui.Text(c, t.Name).FontSize(11.5).SingleLine()
							if active {
								txt.FontWeight(600).TextColor(tc.Accent)
							} else {
								txt.FontWeight(500).TextColor(tc.Text)
							}
						})
						if active {
							b.Background(tc.Accent.Alpha(0.15)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
						} else if b.Hovered() {
							b.Background(tc.Text.Alpha(0.05))
						}
						if b.Clicked() {
							gm.ActiveTab = t.Tab
						}
					}
				})
			})

			if !twoRow {
				if availW >= 1040 {
					renderRemoteBadge()
				}
				fetchLbl := "Fetch Origin"
				if compact {
					fetchLbl = "Fetch"
				}
				renderRemoteBtn(icons.TablerArrowDown, fetchLbl, "Fetch Origin", snap.IsFetching, func() error { return gm.Fetch() })
				renderRemoteBtn(icons.TablerArrowDown, "Pull", "Pull", snap.IsPulling, func() error { return gm.Pull() })
				renderRemoteBtn(icons.TablerArrowUp, "Push", "Push", snap.IsPushing, func() error { return gm.Push() })
				renderRefreshAndClose(true, true)
			} else {
				renderRefreshAndClose(false, true)
			}
		})

		// Row 2 (narrow/sidebars-open mode): dedicated remote actions bar so nothing is clipped
		if twoRow {
			ui.Row(c).Height(38).Padding(0, 12).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface.Alpha(0.6)).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				renderRemoteBadge()
				ui.Box(c).Grow(1)
				renderRemoteBtn(icons.TablerArrowDown, "Fetch", "Fetch Origin", snap.IsFetching, func() error { return gm.Fetch() })
				renderRemoteBtn(icons.TablerArrowDown, "Pull", "Pull", snap.IsPulling, func() error { return gm.Pull() })
				renderRemoteBtn(icons.TablerArrowUp, "Push", "Push", snap.IsPushing, func() error { return gm.Push() })
				renderRefreshAndClose(true, false)
			})
		}

		// Body per tab
		switch gm.ActiveTab {
		case git.GitTabHistory:
			a.renderGitHistorySurface(c, tc, gm)
		case git.GitTabBranches:
			a.renderGitBranchesSurface(c, tc, gm)
		case git.GitTabPRs:
			a.renderGitPRsSurface(c, tc, gm)
		case git.GitTabWorktrees:
			a.renderGitWorktreesSurface(c, tc, gm)
		default:
			a.renderGitChangesSurface(c, tc, gm)
		}
	})
}

// renderGitChangesSurface renders a full-width two-column working-tree view:
// file list + commit form on the left, wide diff viewer (Split/Unified) on the right.
func (a *AppUI) renderGitChangesSurface(c *ui.Context, tc theme.ThemeColors, gm *git.GitManager) {
	hasRepo := (a.Mode == ModeEditor && a.EditorWorkspacePath != "") || (a.Workspace != nil && a.Workspace.RootDir != "")
	if !hasRepo {
		ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
			ui.Icon(c, icons.TablerFolder).Width(24).Height(24).TextColor(tc.IconMuted)
			ui.Text(c, "No folder opened").FontSize(12.5).TextColor(tc.TextMuted)
		})
		return
	}

	snap := gm.Snapshot()
	conflicts := snap.Conflicts
	staged := snap.Staged
	unstaged := append(append([]internalgit.FileStatus(nil), snap.Unstaged...), snap.Untracked...)
	totalFiles := len(conflicts) + len(staged) + len(unstaged)

	if totalFiles == 0 {
		ui.Column(c).Grow(1).Center().Gap(8).Padding(24).Children(func() {
			ui.Icon(c, icons.TablerFileDiff).Width(34).Height(34).TextColor(tc.IconMuted)
			ui.Text(c, "Working tree is clean").FontSize(14).FontWeight(600).TextColor(tc.Text)
			ui.Text(c, "Modified, staged, and untracked files will appear here.").FontSize(12).TextColor(tc.TextMuted)
			if ContrastCTA(c, tc, "Refresh changes").Clicked() {
				gm.RefreshAsync()
			}
		})
		return
	}

	if a.SelectedDiffPath != "" {
		stillExists := false
		for _, f := range conflicts {
			if f.Path == a.SelectedDiffPath {
				stillExists = true
				break
			}
		}
		if !stillExists {
			for _, f := range staged {
				if f.Path == a.SelectedDiffPath {
					stillExists = true
					break
				}
			}
		}
		if !stillExists {
			for _, f := range unstaged {
				if f.Path == a.SelectedDiffPath {
					stillExists = true
					break
				}
			}
		}
		if !stillExists {
			a.SelectedDiffPath = ""
		}
	}
	if a.SelectedDiffPath == "" {
		if len(conflicts) > 0 {
			a.SelectedDiffPath = conflicts[0].Path
		} else if len(staged) > 0 {
			a.SelectedDiffPath = staged[0].Path
		} else if len(unstaged) > 0 {
			a.SelectedDiffPath = unstaged[0].Path
		}
	}

	availW := a.gitCenterPaneWidth(c)
	leftW := availW * 0.32
	if leftW < 220 {
		leftW = 220
	} else if leftW > 320 {
		leftW = 320
	}
	diffW := availW - leftW

	ui.Row(c).Grow(1).FillHeight().AlignItems(ui.Stretch).Children(func() {
		// Left Column (responsive 220–320px): Staged/Unstaged file list + Commit Form
		ui.Column(c).Width(leftW).Shrink(0).FillHeight().Background(tc.Sidebar).
			BorderWidth(0, 1, 0, 0).BorderColor(tc.SidebarBorder).Children(func() {
			ui.Row(c).Height(36).Padding(0, 12).Gap(6).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.SidebarBorder).Children(func() {
				ui.Text(c, "Working Tree").FontSize(12).FontWeight(600).TextColor(tc.Text)
				ui.Box(c).Grow(1)
				ui.Text(c, fmt.Sprintf("%d files", totalFiles)).FontSize(11).TextColor(tc.TextMuted)
			})

			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Padding(6, 8).Gap(4).Children(func() {
					if len(conflicts) > 0 {
						ui.Row(c).Padding(2, 4).AlignItems(ui.Center).Children(func() {
							ui.Text(c, fmt.Sprintf("MERGE CONFLICTS (%d)", len(conflicts))).FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.Error)
						})
						for _, f := range conflicts {
							f := f
							isSel := a.SelectedDiffPath == f.Path
							acted := false
							row := ui.Row(c.Key("gc-conflict-"+f.Path)).Height(28).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							row.Children(func() {
								ui.Icon(c, icons.TablerAlertTriangle).Width(12).Height(12).TextColor(tc.Error)
								ui.Text(c, filepath.Base(f.Path)).FontSize(11.5).Grow(1).SingleLine()
								oursBtn := ui.Row(c.Key("gc-ours-"+f.Path)).Height(18).Radius(4).Padding(0, 5).AlignItems(ui.Center).
									Background(tc.Accent.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35))
								oursBtn.Children(func() {
									ui.Text(c, "Ours").FontSize(9).FontWeight(600).TextColor(tc.Accent)
								})
								if oursBtn.Clicked() && gitOpsBusy.CompareAndSwap(false, true) {
									acted = true
									go func(p string) {
										_ = gm.ResolveConflict(p, "ours")
										a.runOnUI(func() { gitOpsBusy.Store(false) })
									}(f.Path)
								}
								theirsBtn := ui.Row(c.Key("gc-theirs-"+f.Path)).Height(18).Radius(4).Padding(0, 5).AlignItems(ui.Center).
									Background(tc.Warning.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.35))
								theirsBtn.Children(func() {
									ui.Text(c, "Theirs").FontSize(9).FontWeight(600).TextColor(tc.Warning)
								})
								if theirsBtn.Clicked() && gitOpsBusy.CompareAndSwap(false, true) {
									acted = true
									go func(p string) {
										_ = gm.ResolveConflict(p, "theirs")
										a.runOnUI(func() { gitOpsBusy.Store(false) })
									}(f.Path)
								}
							})
							if isSel {
								row.Background(tc.Error.Alpha(0.14))
							} else if row.Hovered() {
								row.Background(tc.SidebarRowHover)
							}
							if !acted && row.Clicked() {
								a.SelectedDiffPath = f.Path
							}
						}
					}
					if len(staged) > 0 {
						ui.Row(c).Padding(2, 4).AlignItems(ui.Center).Children(func() {
							ui.Text(c, fmt.Sprintf("STAGED (%d)", len(staged))).FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted)
							ui.Box(c).Grow(1)
							unstageAll := ui.Row(c.Key("gc-unstage-all")).Radius(4).Padding(2, 6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							unstageAll.Children(func() {
								ui.Text(c, "Unstage All").FontSize(10).TextColor(tc.TextMuted)
							})
							if unstageAll.Hovered() {
								unstageAll.Background(tc.SidebarRowHover)
							}
							if unstageAll.Clicked() && gitOpsBusy.CompareAndSwap(false, true) {
								go func() {
									gm.UnstageAll()
									a.runOnUI(func() { gitOpsBusy.Store(false) })
								}()
							}
						})
						for _, f := range staged {
							f := f
							isSel := a.SelectedDiffPath == f.Path
							acted := false
							row := ui.Row(c.Key("gc-staged-"+f.Path)).Height(28).Radius(6).Padding(0, 8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							row.Children(func() {
								icons.RenderFileIcon(c, f.Path, 13, tc.IconMuted)
								ui.Text(c, filepath.Base(f.Path)).FontSize(11.5).Grow(1).SingleLine()
								DiffStatText(c, tc, int(f.Additions), int(f.Deletions))
								Badge(c, tc, "S", tc.Success)
								uBtn := ui.Row(c.Key("gc-u-"+f.Path)).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Unstage")
								uBtn.Children(func() { ui.Icon(c, icons.TablerMinus).Width(10).Height(10).TextColor(tc.IconMuted) })
								if uBtn.Hovered() {
									uBtn.Background(tc.ToolbarControlHover)
								}
								if uBtn.Clicked() && gitOpsBusy.CompareAndSwap(false, true) {
									acted = true
									go func(p string) {
										gm.Unstage(p)
										a.runOnUI(func() { gitOpsBusy.Store(false) })
									}(f.Path)
								}
							})
							if isSel {
								row.Background(tc.SidebarRowSelected)
							} else if row.Hovered() {
								row.Background(tc.SidebarRowHover)
							}
							if !acted && row.Clicked() {
								a.SelectedDiffPath = f.Path
							}
						}
					}

					if len(unstaged) > 0 {
						ui.Row(c).Padding(6, 4, 2, 4).AlignItems(ui.Center).Children(func() {
							ui.Text(c, fmt.Sprintf("CHANGES (%d)", len(unstaged))).FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted)
							ui.Box(c).Grow(1)
							stageAll := ui.Row(c.Key("gc-stage-all")).Radius(4).Padding(2, 6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							stageAll.Children(func() {
								ui.Text(c, "Stage All").FontSize(10).TextColor(tc.TextMuted)
							})
							if stageAll.Hovered() {
								stageAll.Background(tc.SidebarRowHover)
							}
							if stageAll.Clicked() && gitOpsBusy.CompareAndSwap(false, true) {
								go func() {
									gm.StageAll()
									a.runOnUI(func() { gitOpsBusy.Store(false) })
								}()
							}
						})
						for _, f := range unstaged {
							f := f
							isSel := a.SelectedDiffPath == f.Path
							acted := false
							row := ui.Row(c.Key("gc-unstaged-"+f.Path)).Height(28).Radius(6).Padding(0, 8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							row.Children(func() {
								icons.RenderFileIcon(c, f.Path, 13, tc.IconMuted)
								ui.Text(c, filepath.Base(f.Path)).FontSize(11.5).Grow(1).SingleLine()
								DiffStatText(c, tc, int(f.Additions), int(f.Deletions))
								stLbl := string(f.Status)
								if stLbl == "" {
									stLbl = "M"
								}
								Badge(c, tc, stLbl, tc.Accent)
								dBtn := ui.Row(c.Key("gc-d-"+f.Path)).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Discard changes")
								dBtn.Children(func() { ui.Icon(c, icons.TablerRotate).Width(10).Height(10).TextColor(tc.Error.Alpha(0.8)) })
								if dBtn.Hovered() {
									dBtn.Background(tc.Error.Alpha(0.14))
								}
								if dBtn.Clicked() && gitOpsBusy.CompareAndSwap(false, true) {
									acted = true
									go func(p string) {
										gm.Discard(p)
										a.runOnUI(func() { gitOpsBusy.Store(false) })
									}(f.Path)
								}
								sBtn := ui.Row(c.Key("gc-s-"+f.Path)).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Stage")
								sBtn.Children(func() { ui.Icon(c, icons.TablerPlus).Width(10).Height(10).TextColor(tc.IconMuted) })
								if sBtn.Hovered() {
									sBtn.Background(tc.ToolbarControlHover)
								}
								if sBtn.Clicked() && gitOpsBusy.CompareAndSwap(false, true) {
									acted = true
									go func(p string) {
										gm.Stage(p)
										a.runOnUI(func() { gitOpsBusy.Store(false) })
									}(f.Path)
								}
							})
							if isSel {
								row.Background(tc.SidebarRowSelected)
							} else if row.Hovered() {
								row.Background(tc.SidebarRowHover)
							}
							if !acted && row.Clicked() {
								a.SelectedDiffPath = f.Path
							}
						}
					}
				})
			})

			// Commit Form docked at bottom of left column
			ui.Column(c).Padding(10, 12).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(tc.SidebarBorder).
				Background(tc.Surface).Children(func() {
				ui.TextInput(c.Key("gc-commit-summary"), &gm.CommitSummary).Placeholder("Commit summary (required)").FillWidth()
				ui.Box(c.Key("gc-commit-desc-wrap")).FillWidth().Radius(8).Padding(6, 10).
					Background(tc.Input).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.TextAreaBase(c.Key("gc-commit-desc"), &gm.CommitDesc).
						Placeholder("Description (optional)").
						FontSize(12).TextColor(tc.Text).Lines(2, 4).FillWidth()
				})
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					aiLabel := "AI Message"
					if leftW < 260 {
						aiLabel = "AI Msg"
					}
					aiBtn := ui.Row(c.Key("gc-ai-msg")).Height(28).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).Shrink(0).
						Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).Tooltip("Generate Commit Message with AI")
					aiBtn.Children(func() {
						ui.Icon(c, icons.TablerSparkles).Width(12).Height(12).TextColor(tc.Accent).Shrink(0)
						ui.Text(c, aiLabel).FontSize(11).FontWeight(500).TextColor(tc.Text).SingleLine()
					})
					if aiBtn.Hovered() {
						aiBtn.Background(tc.SurfaceRaised)
					}
					if aiBtn.Clicked() {
						go gm.GenerateAICommit("")
					}
					ui.Box(c).Grow(1).MinWidth(0)
					busy := gitOpsBusy.Load()
					canCommit := strings.TrimSpace(gm.CommitSummary) != "" && totalFiles > 0
					branchName := snap.Branch
					if branchName == "" {
						branchName = "main"
					}
					btnText := "Commit"
					if leftW >= 320 {
						btnText = fmt.Sprintf("Commit (%s)", branchName)
					}
					cBtn := ui.Row(c.Key("gc-commit")).Height(28).Radius(6).Padding(0, 10).Gap(5).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Tooltip(fmt.Sprintf("Commit to %s", branchName))
					if busy {
						cBtn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
						cBtn.Children(func() { ui.Spinner(c).Size(11, 11).Label("Committing…") })
					} else if canCommit {
						cBtn.Background(tc.Accent).Cursor(ui.CursorPointer)
						cBtn.Children(func() {
							ui.Icon(c, icons.TablerCheck).Width(11).Height(11).TextColor(tc.AccentForeground).Shrink(0)
							ui.Text(c, btnText).FontSize(11).FontWeight(600).TextColor(tc.AccentForeground).MaxWidth(130).SingleLine()
						})
						if cBtn.Clicked() && gitOpsBusy.CompareAndSwap(false, true) {
							summary, desc := gm.CommitSummary, gm.CommitDesc
							stageFirst := len(staged) == 0 && len(unstaged) > 0
							go func() {
								if stageFirst {
									gm.StageAll()
								}
								fullMsg := summary
								if strings.TrimSpace(desc) != "" {
									fullMsg += "\n\n" + desc
								}
								err := gm.Commit(fullMsg)
								a.runOnUI(func() {
									gitOpsBusy.Store(false)
									if err != nil {
										a.queueToast(ui.Toast{Title: "Commit Error", Description: err.Error(), Type: "error"})
									} else {
										a.queueToast(ui.Toast{Title: "Committed", Description: summary, Type: "success"})
										gm.ClearCommitDraft()
										a.SelectedDiffPath = ""
									}
								})
							}()
						}
					} else {
						cBtn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
						cBtn.Children(func() { ui.Text(c, btnText).FontSize(11).TextColor(tc.TextMuted) })
					}
				})
			})
		})

		// Right Column (Grow 1): Wide Diff Viewer with Split/Unified toggle + Hunk Revert
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Clip().Children(func() {
			diffTitle := a.SelectedDiffPath
			narrowDiff := diffW < 520
			ui.Row(c).Height(36).Padding(0, 12).Gap(6).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Background(tc.Surface).Children(func() {
				ui.Icon(c, icons.TablerGitCompare).Width(13).Height(13).TextColor(tc.Accent).Shrink(0)
				ui.Text(c, diffTitle).FontSize(12).FontWeight(600).TextColor(tc.Text).Grow(1).MinWidth(0).SingleLine()
				if a.Editor != nil {
					layoutLbl := "Unified"
					layoutTip := "Toggle Unified / Split Diff"
					if narrowDiff {
						layoutLbl = "Unified (Auto)"
						layoutTip = "Unified diff auto-selected in narrow pane"
					} else if a.Editor.DiffLayout == int(mygoeditor.DiffSplit) {
						layoutLbl = "Split"
					}
					lBtn := ui.Row(c.Key("gc-diff-layout")).Height(24).Radius(6).Padding(0, 8).AlignItems(ui.Center).Shrink(0).
						Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).Tooltip(layoutTip)
					lBtn.Children(func() { ui.Text(c, layoutLbl).FontSize(11).FontWeight(500).TextColor(tc.Text).SingleLine() })
					if lBtn.Hovered() {
						lBtn.Background(tc.SurfaceRaised)
					}
					if lBtn.Clicked() && !narrowDiff {
						if a.Editor.DiffLayout == int(mygoeditor.DiffSplit) {
							a.Editor.DiffLayout = int(mygoeditor.DiffUnified)
						} else {
							a.Editor.DiffLayout = int(mygoeditor.DiffSplit)
						}
					}
				}
				openLbl := "Open in Editor"
				if diffW < 420 {
					openLbl = "Editor"
				}
				openBtn := ui.Row(c.Key("gc-open-ed")).Height(24).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).Shrink(0).
					Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).Tooltip("Open in Editor")
				openBtn.Children(func() {
					ui.Icon(c, icons.TablerCode).Width(11).Height(11).TextColor(tc.IconMuted).Shrink(0)
					ui.Text(c, openLbl).FontSize(11).TextColor(tc.Text).SingleLine()
				})
				if openBtn.Hovered() {
					openBtn.Background(tc.SurfaceRaised)
				}
				if openBtn.Clicked() {
					fullPath := filepath.Join(a.Workspace.RootDir, diffTitle)
					a.setMode(ModeEditor)
					a.IsGitClientOpen = false
					_, _ = a.Editor.OpenFile(fullPath, diffTitle)
				}
			})

			patch, diffReady := gm.GetCachedFileDiff(diffTitle)
			if !diffReady {
				ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
					ui.Spinner(c).Size(14, 14).Label("Loading diff")
				})
			} else if patch == "" {
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Text(c, "No diff available for this file").FontSize(12).TextColor(tc.TextMuted)
				})
			} else {
				if d := a.Editor.OpenPatchDiff(diffTitle, patch, a.ThemeMgr); d != nil {
					if narrowDiff {
						d.Layout = mygoeditor.DiffUnified
					} else {
						d.Layout = mygoeditor.DiffLayout(a.Editor.DiffLayout)
					}
					mygoeditor.DiffView(c, d).Grow(1).FillWidth()
				}
			}
		})
	})
}

// renderGitBranchesSurface renders branch list + create at full width.
func (a *AppUI) renderGitBranchesSurface(c *ui.Context, tc theme.ThemeColors, gm *git.GitManager) {
	snap := gm.Snapshot()
	ui.Column(c).Grow(1).Children(func() {
		ui.Row(c).Padding(12, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			// Safe to bind: NewBranchName is only ever written from the
			// render thread (this binding and the create-branch handler).
			ui.TextInput(c, &gm.NewBranchName).Placeholder("New branch name…").Grow(1).MaxWidth(280)
			createBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 12).Gap(5).AlignItems(ui.Center).Shrink(0).
				Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3)).Cursor(ui.CursorPointer)
			createBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.Accent)
				ui.Text(c, "Create").FontSize(11).FontWeight(600).TextColor(tc.Accent)
			})
			if createBtn.Hovered() {
				createBtn.Background(tc.Accent.Alpha(0.2))
			}
			if createBtn.Clicked() && strings.TrimSpace(gm.NewBranchName) != "" {
				name := strings.TrimSpace(gm.NewBranchName)
				gm.NewBranchName = ""
				go func() {
					if err := gm.CreateBranch(name); err != nil {
						a.queueToast(ui.Toast{Title: "Branch Error", Description: err.Error(), Type: "error"})
					} else {
						a.queueToast(ui.Toast{Title: "Branch Created", Description: name, Type: "success"})
					}
				}()
			}
		})
		ui.Scroll(c).Grow(1).Padding(8, 16).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for _, b := range snap.Branches {
					branch := b
					isCurrent := branch == snap.Branch
					row := ui.Row(c.Key("gbr-"+branch)).Height(34).Radius(6).Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					row.Children(func() {
						ui.Icon(c, icons.TablerGitBranch).Width(13).Height(13).TextColor(tc.IconMuted)
						ui.Text(c, branch).FontSize(12).FontWeight(500).Grow(1).SingleLine()
						if isCurrent {
							Badge(c, tc, "HEAD", tc.Accent)
						}
					})
					if isCurrent {
						row.Background(tc.Accent.Alpha(0.12))
					} else if row.Hovered() {
						row.Background(tc.Text.Alpha(0.04))
					}
					if row.Clicked() && !isCurrent {
						a.checkoutBranch(branch)
					}
				}
			})
		})
	})
}

// renderGitHistorySurface renders the two-pane history: commit list with
// search on the left, selected commit detail with per-file diffs on the right.
func (a *AppUI) renderGitHistorySurface(c *ui.Context, tc theme.ThemeColors, gm *git.GitManager) {
	if a.GitHistoryWidth == 0 {
		a.GitHistoryWidth = 420
	}
	availW := a.gitCenterPaneWidth(c)
	histW := a.GitHistoryWidth
	if maxHist := availW * 0.48; histW > maxHist {
		histW = maxHist
	}
	if histW < 220 {
		histW = 220
	}
	// Render from a point-in-time snapshot; SelectCommit's goroutine publishes
	// SelectedCommit* fields under the manager's lock.
	snap := gm.Snapshot()
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		// Left: search + commit list (drag-resizable, GitClientView parity)
		ui.Column(c).Width(histW).Shrink(0).BorderWidth(0, 1, 0, 0).BorderColor(tc.Border).Children(func() {
			ui.Row(c).Padding(10, 12).Children(func() {
				ui.Row(c).Height(30).Radius(6).Padding(0, 8).Gap(6).AlignItems(ui.Center).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Grow(1).Children(func() {
					ui.Icon(c, icons.TablerSearch).Width(12).Height(12).TextColor(tc.IconMuted)
					// Safe to bind: SearchQuery is only ever written from the
					// render thread (this binding) — no goroutine touches it.
					ui.TextInputBase(c, &gm.SearchQuery).Placeholder("Search commits by message, author, SHA...").Grow(1)
				})
			})
			if len(snap.Commits) == 0 {
				ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
					ui.Icon(c, icons.TablerGitCommit).Width(28).Height(28).TextColor(tc.IconMuted)
					ui.Text(c, "No commits yet").FontSize(12).TextColor(tc.TextMuted)
				})
				return
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Padding(4, 8).Gap(2).Children(func() {
					query := strings.ToLower(strings.TrimSpace(gm.SearchQuery))
					for _, commit := range snap.Commits {
						cm := commit
						if query != "" &&
							!strings.Contains(strings.ToLower(cm.Message), query) &&
							!strings.Contains(strings.ToLower(cm.AuthorName), query) &&
							!strings.Contains(strings.ToLower(cm.Hash), query) {
							continue
						}
						isSel := snap.SelectedCommitHash == cm.Hash
						row := ui.Column(c.Key("gcm-"+cm.Hash)).Radius(8).Padding(8, 10).Gap(2).Cursor(ui.CursorPointer)
						row.Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								renderGraphLanes(c, tc, cm.GraphPrefix)
								ui.Text(c, cm.Message).FontSize(12).FontWeight(500).Grow(1).SingleLine()
							})
							ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(0, 16).Children(func() {
								ui.Text(c, cm.AuthorName).FontSize(11).TextColor(tc.TextMuted)
								ui.Box(c).Grow(1)
								if cm.Decorations != "" {
									ui.Text(c, cm.Decorations).FontSize(9).TextColor(tc.Success)
								}
								ui.Text(c, cm.ShortHash).FontSize(10).FontWeight(600).TextColor(tc.Accent)
							})
						})
						if isSel {
							row.Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
						} else if row.Hovered() {
							row.Background(tc.Text.Alpha(0.04))
						}
						if row.Clicked() {
							gm.SelectCommit(cm.Hash)
						}
					}
				})
			})
		})

		// Drag resizer between the commit list and the detail pane.
		handle := ui.Box(c.Key("git-history-resizer")).Width(4).FillHeight().Background(tc.Border).Cursor(ui.CursorResizeEW)
		if handle.Hovered() {
			handle.Background(tc.Accent.Alpha(0.6))
		}
		if _, dx, dragging := handle.Dragged(); dragging {
			a.GitHistoryWidth += dx
			if winW, _ := c.Size(); winW > 0 {
				if max := winW * 0.6; a.GitHistoryWidth > max {
					a.GitHistoryWidth = max
				}
			}
			if a.GitHistoryWidth < 280 {
				a.GitHistoryWidth = 280
			}
		}

		// Right: commit detail
		ui.Column(c).Grow(1).Children(func() {
			if snap.SelectedCommitHash == "" {
				ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
					ui.Icon(c, icons.TablerGitCommit).Width(32).Height(32).TextColor(tc.IconMuted)
					ui.Text(c, "Select a commit to inspect").FontSize(13).TextColor(tc.TextMuted)
				})
				return
			}

			// Detail header: message, author, hash, stats + diff layout / expand controls
			ui.Column(c).Padding(14, 16).Gap(6).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, snap.SelectedCommitMessage).FontSize(14).FontWeight(700).Grow(1).SingleLine()
					shortH := snap.SelectedCommitHash
					if len(shortH) > 8 {
						shortH = shortH[:8]
					}
					Badge(c, tc, shortH, tc.Accent)
				})
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerUser).Width(12).Height(12).TextColor(tc.IconMuted)
					ui.Text(c, snap.SelectedCommitAuthor).FontSize(12).TextColor(tc.TextMuted)
					if len(snap.SelectedCommitFiles) > 0 {
						add, del := 0, 0
						for _, f := range snap.SelectedCommitFiles {
							add += f.Additions
							del += f.Deletions
						}
						ui.Text(c, fmt.Sprintf("%d files changed", len(snap.SelectedCommitFiles))).FontSize(12).TextColor(tc.TextMuted)
						ui.Text(c, fmt.Sprintf("+%d", add)).FontSize(12).FontWeight(600).TextColor(tc.DiffAdditionForeground)
						ui.Text(c, fmt.Sprintf("-%d", del)).FontSize(12).FontWeight(600).TextColor(tc.DiffDeletionForeground)
					}
					ui.Box(c).Grow(1)
					if a.Editor != nil {
						layoutLbl := "Unified"
						if a.Editor.DiffLayout == int(mygoeditor.DiffSplit) {
							layoutLbl = "Split"
						}
						lBtn := ui.Row(c.Key("ghist-diff-layout")).Height(24).Radius(6).Padding(0, 8).AlignItems(ui.Center).
							Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer).Tooltip("Toggle Unified / Split Diff")
						lBtn.Children(func() {
							ui.Text(c, layoutLbl).FontSize(11).FontWeight(500).TextColor(tc.Text)
						})
						if lBtn.Hovered() {
							lBtn.Background(tc.SurfaceRaised)
						}
						if lBtn.Clicked() {
							if a.Editor.DiffLayout == int(mygoeditor.DiffSplit) {
								a.Editor.DiffLayout = int(mygoeditor.DiffUnified)
							} else {
								a.Editor.DiffLayout = int(mygoeditor.DiffSplit)
							}
						}
					}
					if len(snap.SelectedCommitFiles) > 1 {
						expBtn := ui.Row(c.Key("ghist-expand-all")).Height(24).Radius(6).Padding(0, 8).AlignItems(ui.Center).
							Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
						expBtn.Children(func() {
							ui.Text(c, "Expand All").FontSize(11).TextColor(tc.TextMuted)
						})
						if expBtn.Hovered() {
							expBtn.Background(tc.SurfaceRaised)
						}
						if expBtn.Clicked() {
							if a.gitHistoryExpanded == nil {
								a.gitHistoryExpanded = make(map[string]bool)
							}
							for _, f := range snap.SelectedCommitFiles {
								a.gitHistoryExpanded[f.Path] = true
							}
						}
						colBtn := ui.Row(c.Key("ghist-collapse-all")).Height(24).Radius(6).Padding(0, 8).AlignItems(ui.Center).
							Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
						colBtn.Children(func() {
							ui.Text(c, "Collapse All").FontSize(11).TextColor(tc.TextMuted)
						})
						if colBtn.Hovered() {
							colBtn.Background(tc.SurfaceRaised)
						}
						if colBtn.Clicked() {
							a.gitHistoryExpanded = make(map[string]bool)
							for _, f := range snap.SelectedCommitFiles {
								a.gitHistoryExpanded[f.Path] = false
							}
						}
					}
				})
			})

			// Per-file diffs (lazy & collapsible so large commits stay smooth)
			if snap.LoadingCommitDiff {
				ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
					ui.Spinner(c).Size(16, 16).Label("Loading commit diff...")
				})
				return
			}
			if len(snap.SelectedCommitFiles) == 0 {
				ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
					ui.Icon(c, icons.TablerGitCommit).Width(26).Height(26).TextColor(tc.IconMuted)
					ui.Text(c, "No file changes in this commit").FontSize(12).TextColor(tc.TextMuted)
				})
				return
			}
			if a.gitHistoryExpandedCommit != snap.SelectedCommitHash {
				a.gitHistoryExpandedCommit = snap.SelectedCommitHash
				a.gitHistoryExpanded = make(map[string]bool, len(snap.SelectedCommitFiles))
				autoLimit := 5
				if len(snap.SelectedCommitFiles) <= 8 {
					autoLimit = len(snap.SelectedCommitFiles)
				}
				for i, f := range snap.SelectedCommitFiles {
					a.gitHistoryExpanded[f.Path] = i < autoLimit
				}
			}
			ui.Scroll(c).Grow(1).Padding(12, 16).Children(func() {
				ui.Column(c).Gap(10).Children(func() {
					for i := range snap.SelectedCommitFiles {
						f := &snap.SelectedCommitFiles[i]
						isExpanded := a.gitHistoryExpanded[f.Path]
						ui.Column(c.Key("ghist-file-" + f.Path)).Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Gap(0).Clip().Children(func() {
							hdr := ui.Row(c.Key("ghist-fhdr-"+f.Path)).Height(34).Padding(0, 12).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							if isExpanded {
								hdr.BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.5))
							}
							if hdr.Hovered() {
								hdr.Background(tc.SurfaceRaised)
							}
							hdr.Children(func() {
								chev := icons.TablerChevronRight
								if isExpanded {
									chev = icons.TablerChevronDown
								}
								ui.Icon(c, chev).Width(12).Height(12).TextColor(tc.IconMuted)
								icons.RenderFileIcon(c, f.Path, 13, tc.IconMuted)
								ui.Text(c, filepath.Base(f.Path)).FontSize(12).FontWeight(600).Grow(1).SingleLine()
								dir := filepath.Dir(f.Path)
								if dir != "." {
									ui.Text(c, dir).FontSize(10).TextColor(tc.TextMuted).SingleLine()
								}
								if f.Additions > 0 {
									ui.Text(c, fmt.Sprintf("+%d", f.Additions)).FontSize(11).FontWeight(600).TextColor(tc.DiffAdditionForeground)
								}
								if f.Deletions > 0 {
									ui.Text(c, fmt.Sprintf("-%d", f.Deletions)).FontSize(11).FontWeight(600).TextColor(tc.DiffDeletionForeground)
								}
							})
							if hdr.Clicked() {
								a.gitHistoryExpanded[f.Path] = !isExpanded
							}
							if isExpanded {
								if f.Diff == nil && a.Editor != nil {
									key := "commit/" + snap.SelectedCommitHash + "/" + f.Path
									f.Diff = a.Editor.OpenPatchDiffKeyed(key, f.Patch, a.ThemeMgr)
								}
								if d, ok := f.Diff.(*mygoeditor.DiffState); ok && d != nil {
									if a.Editor != nil {
										d.Layout = mygoeditor.DiffLayout(a.Editor.DiffLayout)
										a.Editor.ApplyDiffTheme(d)
									}
									mygoeditor.DiffView(c, d).Height(340).FillWidth().Clip()
								}
							}
						})
					}
				})
			})
		})
	})
}

// renderGraphLanes draws the commit-graph lane glyphs with the per-lane
// colors of index.css (--graph-c0..c9): each non-space rune takes the color
// of its column, GitGraphPane parity for the history list.
func renderGraphLanes(c *ui.Context, tc theme.ThemeColors, prefix string) {
	if strings.TrimSpace(prefix) == "" {
		ui.Box(c).Size(8, 8).Radius(4).Background(tc.Accent.Alpha(0.7))
		return
	}
	runes := []rune(prefix)
	ui.Row(c).Gap(1).AlignItems(ui.Center).Children(func() {
		for col, r := range runes {
			r := r
			if r == ' ' {
				ui.Box(c).Width(6)
				continue
			}
			color := tc.GraphColors[col%len(tc.GraphColors)]
			if r == '│' || r == '|' || r == '/' || r == '\\' {
				ui.Text(c, string(r)).FontSize(10).Font("monospace").TextColor(color.Alpha(0.8))
				continue
			}
			ui.Text(c, string(r)).FontSize(10).Font("monospace").TextColor(color)
		}
	})
}
