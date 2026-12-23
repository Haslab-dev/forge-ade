package ui

// status_panel.go renders the ZCode-style centered status pills directly above
// the chat composer ("In progress X/Y" and "Active N"), each opening a floating
// popover card above the pill on click.

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

const statusPopoverWidth float32 = 340

// statusData snapshots tasks, running subagents, and schedule timers for the
// above-input pills.
type statusData struct {
	tasks       []agent.TaskItem
	runningSubs []*agentSubRow
	schedules   []agent.SessionSchedule
}

// agentSubRow is a display row for one running subagent.
type agentSubRow struct {
	id      string
	name    string
	role    string
	elapsed time.Duration
}

func (st *statusData) isEmpty() bool {
	return len(st.tasks) == 0 && len(st.runningSubs) == 0 && len(st.schedules) == 0
}

// collectStatusData gathers the active session's task checklist and running subagents
// (both RakitKode internal subagents and running hybrid workers).
func (a *AppUI) collectStatusData(sessionID string) statusData {
	var st statusData
	st.tasks = a.agentProgressTasks()
	if a.Agent != nil {
		st.schedules = a.Agent.VisibleSchedules(sessionID, time.Now())
	}
	seen := make(map[string]bool)
	for _, s := range a.activeSubagents(sessionID) {
		if s == nil || seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		st.runningSubs = append(st.runningSubs, &agentSubRow{
			id:      s.ID,
			name:    subDisplayName(s),
			role:    strings.TrimSpace(string(s.RoleFilter)),
			elapsed: a.subagentSeenDuration(s.ID),
		})
	}
	if a.Agent != nil && sessionID != "" {
		for _, w := range a.Agent.WorkersForParent(sessionID) {
			if w == nil || seen[w.ID] || !subagentRunning(w.Status) {
				continue
			}
			seen[w.ID] = true
			wName := strings.TrimSpace(w.WorkerName)
			if wName == "" {
				wName = strings.TrimSpace(w.Title)
			}
			if wName == "" {
				wName = w.ID
			}
			st.runningSubs = append(st.runningSubs, &agentSubRow{
				id:      w.ID,
				name:    wName,
				role:    strings.TrimSpace(w.AgentID),
				elapsed: a.subagentSeenDuration(w.ID),
			})
		}
	}
	return st
}

// renderComposerStatusPills draws the centered ZCode-style pills ("In progress X/Y"
// and "Active N") above the composer, along with whichever pill's popover is open.
func (a *AppUI) renderComposerStatusPills(c *ui.Context, tc theme.ThemeColors, sess *agent.AgentSession) {
	if a.Mode == ModeStudio {
		return
	}
	sessionID := ""
	if sess != nil {
		sessionID = sess.ID
	} else if a.Agent != nil {
		sessionID = a.Agent.SnapshotActiveSessionID()
	}
	st := a.collectStatusData(sessionID)
	if st.isEmpty() {
		a.ActiveStatusPill = ""
		return
	}
	if a.ActiveStatusPill == "progress" && len(st.tasks) == 0 {
		a.ActiveStatusPill = ""
	}
	if a.ActiveStatusPill == "agents" && len(st.runningSubs) == 0 {
		a.ActiveStatusPill = ""
	}
	if a.ActiveStatusPill == "schedules" && len(st.schedules) == 0 {
		a.ActiveStatusPill = ""
	}

	leftPad, rightPad := a.composerHorizontalInsets(c, sess)
	wrap := ui.Box(c.Key("composer-status-pills-wrap")).
		MaxWidth(a.chatColumnWidth(c)).
		Padding(0, rightPad, 4, leftPad)
	wrap.Children(func() {
		// Floating popover anchored above the pills row.
		if a.ActiveStatusPill == "progress" && len(st.tasks) > 0 {
			ui.Row(c.Key("status-popover-anchor")).Absolute().Bottom(38).Left(0).Right(0).Justify(ui.Center).Children(func() {
				a.renderProgressPillPopover(c, tc, st.tasks)
			})
		} else if a.ActiveStatusPill == "agents" && len(st.runningSubs) > 0 {
			ui.Row(c.Key("status-popover-anchor")).Absolute().Bottom(38).Left(0).Right(0).Justify(ui.Center).Children(func() {
				a.renderAgentsPillPopover(c, tc, sessionID, st.runningSubs)
			})
		} else if a.ActiveStatusPill == "schedules" && len(st.schedules) > 0 {
			ui.Row(c.Key("status-popover-anchor")).Absolute().Bottom(38).Left(0).Right(0).Justify(ui.Center).Children(func() {
				a.renderSchedulePillPopover(c, tc, sessionID, st.schedules)
			})
		}

		// Centered horizontal pill row.
		ui.Row(c.Key("composer-status-pills")).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
			if len(st.tasks) > 0 {
				a.renderProgressPill(c, tc, st.tasks)
			}
			if len(st.runningSubs) > 0 {
				a.renderAgentsPill(c, tc, st.runningSubs)
			}
			if len(st.schedules) > 0 {
				a.renderSchedulePill(c, tc, st.schedules)
			}
		})
	})
}

func (a *AppUI) renderProgressPill(c *ui.Context, tc theme.ThemeColors, tasks []agent.TaskItem) {
	done := countDoneTasks(tasks)
	label := taskProgressLabel(tasks, done)
	isOpen := a.ActiveStatusPill == "progress"

	bg := tc.SurfaceOverlay
	border := tc.Border
	if isOpen {
		bg = tc.SurfaceRaised
		border = tc.Accent.Alpha(0.55)
	}

	pill := ui.Row(c.Key("status-pill-progress")).Height(28).Radius(999).
		Padding(0, 12).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Background(bg).BorderWidth(1).BorderColor(border).
		Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.16))
	pill.Children(func() {
		ui.Icon(c, icons.TablerChecklist).Width(13).Height(13).TextColor(tc.TextMuted)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(tc.Text)
		ui.Text(c, fmt.Sprintf("%d/%d", done, len(tasks))).FontSize(12).FontWeight(500).TextColor(tc.TextMuted)
	})
	if pill.Hovered() && !isOpen {
		pill.Background(tc.SurfaceRaised)
	}
	if pill.Clicked() {
		if isOpen {
			a.ActiveStatusPill = ""
		} else {
			a.ActiveStatusPill = "progress"
		}
		a.invalidateUI()
	}
}

func (a *AppUI) renderAgentsPill(c *ui.Context, tc theme.ThemeColors, subs []*agentSubRow) {
	isOpen := a.ActiveStatusPill == "agents"

	bg := tc.SurfaceOverlay
	border := tc.Border
	if isOpen {
		bg = tc.SurfaceRaised
		border = tc.Accent.Alpha(0.55)
	}

	pill := ui.Row(c.Key("status-pill-agents")).Height(28).Radius(999).
		Padding(0, 11, 0, 8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Background(bg).BorderWidth(1).BorderColor(border).
		Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.16))
	pill.Children(func() {
		// Overlapping blue agent face circles (up to 3), matching ZCode's Active pill.
		n := len(subs)
		if n > 3 {
			n = 3
		}
		const faceSz float32 = 18
		const step float32 = 11
		stackW := faceSz + step*float32(n-1)
		ui.Box(c.Key("status-pill-agents-faces")).Size(stackW, faceSz).Children(func() {
			for i := 0; i < n; i++ {
				idx := i
				ui.Box(c.Key(fmt.Sprintf("pill-face-%d", idx))).Absolute().
					Left(float32(idx) * step).Top(0).Children(func() {
					renderStatusPillFaceCircle(c, tc, faceSz, bg)
				})
			}
		})
		ui.Text(c, "Active").FontSize(12).FontWeight(500).TextColor(tc.Text)
		ui.Text(c, fmt.Sprintf("%d", len(subs))).FontSize(12).FontWeight(500).TextColor(tc.TextMuted)
	})
	if pill.Hovered() && !isOpen {
		pill.Background(tc.SurfaceRaised)
	}
	if pill.Clicked() {
		if isOpen {
			a.ActiveStatusPill = ""
		} else {
			a.ActiveStatusPill = "agents"
		}
		a.invalidateUI()
	}
}

// renderStatusPillFaceCircle draws a compact blue circular agent face with two
// white eye dots, matching ZCode's Active agent avatar style.
func renderStatusPillFaceCircle(c *ui.Context, tc theme.ThemeColors, size float32, ringColor ui.Color) {
	eyeW := maxF(2, size*0.13)
	eyeH := maxF(3, size*0.20)
	eyeGap := maxF(2, size*0.14)
	ui.Row(c).Size(size, size).Radius(size / 2).
		Background(tc.Accent).BorderWidth(1.5).BorderColor(ringColor).
		AlignItems(ui.Center).Justify(ui.Center).Gap(eyeGap).Children(func() {
		ui.Box(c).Size(eyeW, eyeH).Radius(eyeW / 2).Background(ui.RGBA(255, 255, 255, 0.92))
		ui.Box(c).Size(eyeW, eyeH).Radius(eyeW / 2).Background(ui.RGBA(255, 255, 255, 0.92))
	})
}

func (a *AppUI) renderProgressPillPopover(c *ui.Context, tc theme.ThemeColors, tasks []agent.TaskItem) {
	card := ui.Column(c.Key("status-popover-progress")).
		Width(statusPopoverWidth).MaxHeight(380).Radius(14).
		Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).
		Shadow(0, 16, 44, -12, ui.RGBA(0, 0, 0, 0.52)).Clip()
	card.Children(func() {
		ui.Scroll(c.Key("status-popover-progress-scroll")).MaxHeight(360).Children(func() {
			ui.Column(c).Padding(10, 14).Gap(6).Children(func() {
				for i, t := range tasks {
					task := t
					row := ui.Row(c.Key(fmt.Sprintf("pill-task-%s-%d", task.ID, i))).
						Padding(4, 2).Gap(10).AlignItems(ui.Start)
					row.Children(func() {
						ui.Box(c).Padding(2, 0, 0, 0).Children(func() {
							switch task.Status {
							case agent.TaskCompleted:
								ui.Icon(c, icons.TablerCircleCheck).Width(15).Height(15).TextColor(tc.Success)
							case agent.TaskInProgress:
								ui.Icon(c, icons.TablerArrowRight).Width(15).Height(15).TextColor(tc.Text)
							default:
								ui.Icon(c, icons.TablerCircle).Width(15).Height(15).TextColor(tc.TextMuted.Alpha(0.65))
							}
						})
						label := task.Title
						if task.Status == agent.TaskInProgress && task.ActiveForm != "" {
							label = task.ActiveForm
						}
						txt := ui.Text(c, label).FontSize(12.5).Grow(1)
						switch task.Status {
						case agent.TaskCompleted:
							txt.TextColor(tc.TextMuted.Alpha(0.75))
						case agent.TaskInProgress:
							txt.TextColor(tc.Text)
						default:
							txt.TextColor(tc.Text.Alpha(0.88))
						}
					})
				}
			})
		})
	})
}

func (a *AppUI) renderAgentsPillPopover(c *ui.Context, tc theme.ThemeColors, sessionID string, subs []*agentSubRow) {
	card := ui.Column(c.Key("status-popover-agents")).
		Width(statusPopoverWidth).MaxHeight(380).Radius(14).
		Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).
		Shadow(0, 16, 44, -12, ui.RGBA(0, 0, 0, 0.52)).Clip()
	card.Children(func() {
		ui.Scroll(c.Key("status-popover-agents-scroll")).MaxHeight(360).Children(func() {
			ui.Column(c).Padding(8, 10).Gap(4).Children(func() {
				for _, sub := range subs {
					s := sub
					row := ui.Column(c.Key("pill-agent-"+s.id)).
						Padding(8, 10).Radius(10).Gap(4).Cursor(ui.CursorPointer)
					row.Children(func() {
						top := ui.Row(c).Gap(10).AlignItems(ui.Start).FillWidth()
						top.Children(func() {
							ui.Box(c).Padding(1, 0, 0, 0).Children(func() {
								renderStatusPillFaceCircle(c, tc, 20, tc.SurfaceOverlay)
							})
							ui.Text(c, s.name).FontSize(12.5).FontWeight(500).TextColor(tc.Text).Grow(1)
						})
						bottom := ui.Row(c).Padding(0, 0, 0, 30).Gap(8).AlignItems(ui.Center).FillWidth()
						bottom.Children(func() {
							ui.Text(c, fmt.Sprintf("Running for %s", formatWorkDuration(s.elapsed))).
								FontSize(11.5).TextColor(tc.TextMuted).Grow(1).SingleLine()
							stopBtn := ui.Row(c.Key("pill-agent-stop-"+s.id)).Height(22).Radius(6).Padding(0, 7).Gap(4).
								AlignItems(ui.Center).Cursor(ui.CursorPointer)
							stopBtn.Children(func() {
								ui.Icon(c, icons.TablerCircleDot).Width(12).Height(12).TextColor(tc.TextMuted)
								ui.Text(c, "Stop").FontSize(11.5).FontWeight(500).TextColor(tc.TextMuted)
							})
							if stopBtn.Hovered() {
								stopBtn.Background(tc.Error.Alpha(0.14))
							}
							if stopBtn.Clicked() {
								if a.Agent != nil {
									a.Agent.StopSubagent(sessionID, s.id)
								}
								a.queueToast(ui.Toast{Title: "Subagent Stopped", Description: s.name, Type: "info"})
								a.invalidateUI()
							}
						})
					})
					if row.Hovered() {
						row.Background(tc.Text.Alpha(0.04))
					}
					if row.Clicked() {
						a.ActiveStatusPill = ""
						a.RightDrawerTab = RightTabSubagent
						a.ShowRightDrawer = true
						a.SelectedSubagentID = s.id
						a.invalidateUI()
					}
				}
			})
		})
	})
}

func taskProgressLabel(tasks []agent.TaskItem, done int) string {
	if len(tasks) > 0 && done == len(tasks) {
		return "Completed"
	}
	for _, t := range tasks {
		if t.Status == agent.TaskInProgress {
			return "In progress"
		}
	}
	return "Pending"
}

// countDoneTasks counts checklist items in the completed state.
func countDoneTasks(tasks []agent.TaskItem) int {
	done := 0
	for _, t := range tasks {
		if t.Status == agent.TaskCompleted {
			done++
		}
	}
	return done
}

// scheduleStatusBadge returns the display label, semantic color, and icon for
// an active or recently completed schedule timer.
func scheduleStatusBadge(s agent.SessionSchedule, tc theme.ThemeColors, now time.Time) (string, ui.Color, *ui.SVG) {
	if s.Active {
		if !s.NextRun.IsZero() {
			rem := s.NextRun.Sub(now)
			if rem < 0 {
				rem = 0
			}
			return agent.FormatScheduleRemaining(rem), tc.Accent, icons.TablerClock
		}
		return "scheduled", tc.Accent, icons.TablerClock
	}
	switch s.Status {
	case "fired":
		if s.Early {
			return "early done", tc.Success, icons.TablerCheck
		}
		return "timer fired", tc.Warning, icons.TablerClock
	case "cancelled":
		return "cancelled", tc.TextMuted, icons.TablerX
	case "error":
		return "error", tc.Error, icons.TablerAlertTriangle
	default:
		return s.Status, tc.TextMuted, icons.TablerClock
	}
}

// formatScheduleSummary renders a compact popover header count, e.g. "1 active · 2 done".
func formatScheduleSummary(active, done int) string {
	parts := make([]string, 0, 2)
	if active > 0 {
		parts = append(parts, fmt.Sprintf("%d active", active))
	}
	if done > 0 {
		parts = append(parts, fmt.Sprintf("%d done", done))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " · ")
}

func (a *AppUI) renderSchedulePill(c *ui.Context, tc theme.ThemeColors, schedules []agent.SessionSchedule) {
	now := time.Now()
	primary := schedules[0]
	label, tint, ic := scheduleStatusBadge(primary, tc, now)
	isOpen := a.ActiveStatusPill == "schedules"

	bg := tc.SurfaceOverlay
	border := tc.Border
	if !primary.Active && primary.Status == "fired" && primary.Early {
		border = tc.Success.Alpha(0.45)
	}
	if isOpen {
		bg = tc.SurfaceRaised
		border = tc.Accent.Alpha(0.55)
	}

	pill := ui.Row(c.Key("status-pill-schedules")).Height(28).Radius(999).
		Padding(0, 12).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Background(bg).BorderWidth(1).BorderColor(border).
		Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.16))
	pill.Children(func() {
		ui.Icon(c, ic).Width(13).Height(13).TextColor(tint)
		if primary.Active {
			ui.Text(c, "Timer").FontSize(12).FontWeight(500).TextColor(tc.Text)
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(tint)
		} else {
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(tint)
		}
		if len(schedules) > 1 {
			ui.Text(c, fmt.Sprintf("(%d)", len(schedules))).FontSize(11).TextColor(tc.TextMuted)
		}
	})
	if pill.Hovered() && !isOpen {
		pill.Background(tc.SurfaceRaised)
	}
	if pill.Clicked() {
		if isOpen {
			a.ActiveStatusPill = ""
		} else {
			a.ActiveStatusPill = "schedules"
		}
		a.invalidateUI()
	}
}

func (a *AppUI) renderSchedulePillPopover(c *ui.Context, tc theme.ThemeColors, sessionID string, schedules []agent.SessionSchedule) {
	now := time.Now()
	var activeCount, doneCount int
	if a.Agent != nil {
		act, early, fired, errC := a.Agent.ScheduleSummaryCounts(sessionID)
		activeCount = act
		doneCount = early + fired + errC
	}
	card := ui.Column(c.Key("status-popover-schedules")).
		Width(statusPopoverWidth).MaxHeight(380).Radius(14).
		Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).
		Shadow(0, 16, 44, -12, ui.RGBA(0, 0, 0, 0.52)).Clip()
	card.Children(func() {
		header := ui.Row(c).Height(40).Padding(0, 14).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.5))
		header.Children(func() {
			ui.Icon(c, icons.TablerClock).Width(14).Height(14).TextColor(tc.Accent)
			ui.Text(c, "Job Timers & Schedules").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
			ui.Text(c, formatScheduleSummary(activeCount, doneCount)).FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
			ui.Box(c).Grow(1)
			if doneCount > 0 {
				clearBtn := ui.Row(c.Key("sched-pop-clear-done")).Height(22).Radius(6).Padding(0, 8).Gap(4).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				clearBtn.Children(func() {
					ui.Icon(c, icons.TablerEraser).Width(12).Height(12).TextColor(tc.TextMuted)
					ui.Text(c, "Clear Done").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
				})
				if clearBtn.Hovered() {
					clearBtn.Background(tc.Text.Alpha(0.06))
				}
				if clearBtn.Clicked() {
					removed := 0
					if a.Agent != nil {
						removed = a.Agent.ClearCompletedSchedules(sessionID)
					}
					if removed > 0 {
						a.queueToast(ui.Toast{Title: "Timers Cleared", Description: fmt.Sprintf("%d completed timer(s) removed", removed), Type: "info"})
					}
					a.invalidateUI()
				}
			}
			closeBtn := ui.Row(c.Key("sched-pop-close")).Size(22, 22).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			closeBtn.Children(func() {
				ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.TextMuted)
			})
			if closeBtn.Clicked() {
				a.ActiveStatusPill = ""
				a.invalidateUI()
			}
		})

		ui.Scroll(c).MaxHeight(320).Children(func() {
			ui.Column(c).Padding(10, 12).Gap(8).Children(func() {
				for _, item := range schedules {
					s := item
					badgeText, badgeColor, badgeIcon := scheduleStatusBadge(s, tc, now)
					row := ui.Column(c.Key("sched-pop-"+s.ID)).Radius(10).Padding(8, 10).Gap(5).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.55))
					row.Children(func() {
						top := ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth()
						top.Children(func() {
							ui.Icon(c, badgeIcon).Width(13).Height(13).TextColor(badgeColor)
							ui.Text(c, badgeText).FontSize(11.5).FontWeight(600).TextColor(badgeColor)
							if s.TaskID != "" {
								ui.Text(c, "· "+s.TaskID).FontSize(11).Font("monospace").TextColor(tc.TextMuted).SingleLine()
							}
							ui.Box(c).Grow(1)
							if s.Active && a.Engine != nil && a.Engine.AgentMgr != nil {
								cancelBtn := ui.Row(c.Key("sched-cancel-"+s.ID)).Height(20).Radius(5).Padding(0, 7).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.SurfaceRaised)
								cancelBtn.Children(func() {
									ui.Text(c, "Cancel").FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted)
								})
								if cancelBtn.Hovered() {
									cancelBtn.Background(tc.Error.Alpha(0.15))
								}
								if cancelBtn.Clicked() {
									a.Engine.AgentMgr.CancelSchedule(s.ID)
									a.invalidateUI()
								}
							}
						})
						if s.Prompt != "" {
							ui.Text(c, s.Prompt).FontSize(11.5).TextColor(tc.TextMuted).LineHeight(15)
						}
						if !s.Active && s.Status == "fired" && !s.Early && s.TaskID != "" {
							ui.Text(c, "Waiting for task_output or timer extension…").FontSize(10.5).TextColor(tc.Warning)
						}
					})
				}
			})
		})
	})
}
