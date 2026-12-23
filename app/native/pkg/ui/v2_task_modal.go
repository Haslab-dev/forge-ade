package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// isTaskSession enforces ForgeADE v2's strict noise filter for the Bots right timeline:
// casual greetings ("hi", "halo", "?", "thanks", "ok") without tool execution or
// background task state MUST NOT appear as task timeline entries.
func (a *AppUI) timelineNow() time.Time { return time.Now() }

// isTrivialGreeting identifies casual one-liners that should not pollute task timelines.
func isTrivialGreeting(prompt string) bool {
	p := strings.ToLower(strings.TrimSpace(prompt))
	p = strings.Trim(p, ".!?,:;\"' ")
	switch p {
	case "", "hi", "hi there", "hey", "hey there", "hello", "halo", "hai",
		"test", "test halo", "halo test", "ping", "yo", "ok", "okay",
		"thanks", "thank you", "thx", "ty", "good", "nice", "cool",
		"okay i just asking", "okay, i just asking", "just asking":
		return true
	}
	if len([]rune(p)) <= 4 && !strings.ContainsAny(p, "0123456789") {
		return true
	}
	return false
}

// isSystemModelEcho detects bare internal model-id echoes like "gemini-4-hydrogen-low glm-5.3-flash".
func isSystemModelEcho(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" || len(t) > 96 || strings.Contains(t, "\n") {
		return false
	}
	tokens := strings.Fields(t)
	if len(tokens) == 0 || len(tokens) > 4 {
		return false
	}
	for _, tok := range tokens {
		low := strings.ToLower(tok)
		if !strings.Contains(low, "gemini") && !strings.Contains(low, "glm") &&
			!strings.Contains(low, "claude") && !strings.Contains(low, "gpt") &&
			!strings.Contains(low, "deepseek") && !strings.Contains(low, "codex") {
			return false
		}
	}
	return true
}

// isTaskSession enforces CR-06's strict filter for Bots right timeline & Delegated panel:
// only sessions with tool calls, file changes, scheduled triggers, subagents, or
// substantive long-running prompts pass. Casual greetings never clutter timelines.
func isTaskSession(t agent.BotTaskSummary, sess *agent.AgentSession) bool {
	if len(t.Steps) > 0 || len(t.Changes) > 0 || len(t.PendingApprovals) > 0 {
		return true
	}
	toolCount := 0
	var firstUserPrompt string
	var totalDurationMs int64
	if sess != nil {
		for _, m := range sess.Messages {
			if m == nil {
				continue
			}
			toolCount += len(m.Tools)
			for _, tool := range m.Tools {
				if tool != nil {
					totalDurationMs += tool.DurationMs
				}
			}
			if m.PendingApproval != nil {
				return true
			}
			if firstUserPrompt == "" && m.Role == "user" {
				firstUserPrompt = strings.TrimSpace(m.Text)
			}
		}
		if toolCount > 0 {
			return true
		}
		if sess.Status == "running" || sess.Status == "working" || sess.Status == "needs_approval" {
			return true
		}
	}
	if t.Status == "running" || t.Status == "working" || t.Status == "needs_approval" || t.Status == "scheduled" {
		return true
	}
	// Check BOTH prompt text and normalized title against trivial greetings so
	// bot tasks spawned with ParentSessionID never bypass the filter.
	title := strings.TrimSpace(t.Title)
	if idx := strings.Index(title, ": "); idx >= 0 {
		title = strings.TrimSpace(title[idx+2:])
	}
	if isTrivialGreeting(title) {
		return false
	}
	prompt := firstUserPrompt
	if prompt == "" {
		prompt = title
	}
	if isTrivialGreeting(prompt) {
		return false
	}
	if sess != nil && totalDurationMs > 0 {
		return len([]rune(prompt)) >= 24 && totalDurationMs >= 2500
	}
	return len([]rune(prompt)) >= 12
}

// groupBotTimelineEntry classifies a task timestamp into SCHEDULED / TODAY / YESTERDAY / OLDER.
func groupBotTimelineEntry(status string, updatedAt time.Time, now time.Time) string {
	if status == "scheduled" {
		return "SCHEDULED"
	}
	if updatedAt.IsZero() {
		return "OLDER"
	}
	diff := now.Sub(updatedAt)
	if diff < 24*time.Hour {
		return "TODAY"
	}
	if diff < 48*time.Hour {
		return "YESTERDAY"
	}
	return "OLDER"
}

// taskInspectStep represents one chronological step inside the 2-Pane Task Inspection Modal.
type taskInspectStep struct {
	ID       string
	Kind     string // "tool" | "message" | "approval"
	Title    string
	WorkDir  string
	Output   string
	ExitCode string
	Status   string
}

func buildTaskInspectSteps(sess *agent.AgentSession) []taskInspectStep {
	return buildTaskInspectStepsForTurn(sess, 0)
}

func buildTaskInspectStepsForTurn(sess *agent.AgentSession, turnMsgID int) []taskInspectStep {
	if sess == nil {
		return nil
	}
	var msgs []*agent.ChatMessage
	if turnMsgID > 0 {
		var prevUser *agent.ChatMessage
		for _, m := range sess.Messages {
			if m == nil {
				continue
			}
			if m.Role == "user" {
				prevUser = m
			}
			if m.ID == turnMsgID {
				if prevUser != nil && prevUser != m {
					msgs = append(msgs, prevUser)
				}
				msgs = append(msgs, m)
				break
			}
		}
	} else {
		msgs = sess.Messages
	}

	var steps []taskInspectStep
	seq := 1
	for _, m := range msgs {
		if m == nil {
			continue
		}
		for _, tool := range m.Tools {
			if tool == nil {
				continue
			}
			st := "done"
			if tool.Status == "error" || tool.Status == "failed" {
				st = "failed"
			} else if tool.Status == "running" || tool.Status == "pending" {
				st = "running"
			}
			cmd := strings.TrimSpace(tool.Command)
			out := strings.TrimSpace(tool.Output)
			if cmd != "" && out != "" && cmd != out {
				out = "$ " + cmd + "\n\n" + out
			} else if out == "" {
				out = cmd
			}
			exitLbl := "Exit code 0"
			if st == "failed" {
				exitLbl = "Exit code 1"
			}
			if tool.DurationMs > 0 {
				exitLbl = fmt.Sprintf("%s in %d ms", exitLbl, tool.DurationMs)
			}
			title := tool.ToolName
			if title == "" {
				title = "tool"
			}
			steps = append(steps, taskInspectStep{
				ID:       fmt.Sprintf("step-%d", seq),
				Kind:     "tool",
				Title:    title,
				WorkDir:  sess.WorkspacePath,
				Output:   out,
				ExitCode: exitLbl,
				Status:   st,
			})
			seq++
		}
		if len(m.Tools) == 0 && strings.TrimSpace(m.Text) != "" {
			kind := "message"
			prefix := "Reply"
			exitLbl := "Completed"
			if m.Role == "user" {
				kind = "prompt"
				prefix = "Prompt"
				exitLbl = "Sent"
			}
			preview := truncateSimple(plainPreviewText(m.Text), 40)
			if preview == "" {
				preview = prefix
			}
			steps = append(steps, taskInspectStep{
				ID:       fmt.Sprintf("step-%d", seq),
				Kind:     kind,
				Title:    preview,
				WorkDir:  sess.WorkspacePath,
				Output:   strings.TrimSpace(m.Text),
				ExitCode: exitLbl,
				Status:   "done",
			})
			seq++
		}
	}
	return steps
}

// renderTaskInspectionModal renders ForgeADE v2's 2-Pane Subagent Task Inspection Modal
// (min(960px, 86vw) x 76vh): chronological steps left (38%), detail/output/exit code right (62%).
func (a *AppUI) renderTaskInspectionModal(c *ui.Context) {
	if !a.ShowTaskInspectModal || a.TaskInspectSessionID == "" {
		return
	}
	tc := a.ThemeMgr.Colors()
	baseID, turnMsgID, isTurn := agent.ParseTurnTaskID(a.TaskInspectSessionID)
	var sess *agent.AgentSession
	if a.Agent != nil {
		sess = a.Agent.EnsureSessionHydrated(baseID)
	} else {
		sess = a.findAgentSessionByID(baseID)
	}
	winW, winH := c.Size()
	modalW := float32(960)
	if winW > 0 && winW*0.86 < modalW {
		modalW = winW * 0.86
	}
	if modalW < 640 {
		modalW = 640
	}
	modalH := float32(600)
	if winH > 0 {
		modalH = winH * 0.76
	}

	steps := buildTaskInspectStepsForTurn(sess, turnMsgID)
	if a.TaskInspectSelectedIdx < 0 || a.TaskInspectSelectedIdx >= len(steps) {
		a.TaskInspectSelectedIdx = 0
	}

	a.modal(c, &a.ShowTaskInspectModal, func() {
		ui.Column(c.Key("v2-task-inspect-modal")).Width(modalW).Height(modalH).Radius(theme.RadiusDialog).
			Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).Clip().Children(func() {
			// Header
			title := "Task Inspection"
			status := "complete"
			if sess != nil {
				if isTurn && len(steps) > 0 && steps[0].Kind == "prompt" {
					title = steps[0].Title
				} else if strings.TrimSpace(sess.Title) != "" {
					title = sess.Title
				}
				if sess.Status != "" && !isTurn {
					status = sess.Status
				}
				if isTurn {
					for _, st := range steps {
						if st.Status == "running" {
							status = "running"
							break
						}
						if st.Status == "failed" {
							status = "failed"
						}
					}
				}
			}
			stCol := tc.Ok
			stBg := tc.OkBg
			if status == "running" || status == "working" {
				stCol = tc.Running
				stBg = tc.RunningBg
			} else if status == "error" || status == "failed" {
				stCol = tc.Danger
				stBg = tc.DangerBg
			} else if status == "needs_approval" {
				stCol = tc.Warn
				stBg = tc.WarnBg
			}

			ui.Row(c).Height(48).Padding(0, 16).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
				ui.Box(c).Padding(2, 8).Radius(theme.RadiusPillV2).Background(stBg).Children(func() {
					ui.Text(c, strings.ToUpper(status)).FontSize(10).FontWeight(700).TextColor(stCol)
				})
				ui.Text(c, title).FontSize(15).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()

				if IconButton(c.Key("ti-close"), tc, icons.TablerX, 15).Clicked() {
					a.ShowTaskInspectModal = false
				}
			})

			// 2-Column Body: 38% Steps | 62% Step Detail
			ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Stretch).Children(func() {
				leftW := modalW * 0.38
				ui.Column(c.Key("ti-left-col")).Width(leftW).FillHeight().Shrink(0).
					Background(tc.PaneSubtle).BorderWidth(0, 1, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
					ui.Text(c, fmt.Sprintf("STEPS (%d)", len(steps))).FontSize(10).FontWeight(600).
						LetterSpacing(0.6).TextColor(tc.TextMuted).Padding(10, 14, 6, 14)
					ui.Scroll(c.Key("ti-steps-scroll")).Grow(1).Padding(0, 8, 10, 8).Children(func() {
						ui.Column(c).Gap(3).Children(func() {
							if len(steps) == 0 {
								ui.Text(c, "No tool steps recorded for this session.").FontSize(12).TextColor(tc.TextMuted).Padding(10, 6)
								return
							}
							for i, st := range steps {
								idx := i
								sel := idx == a.TaskInspectSelectedIdx
								row := ui.Row(c.Key("ti-step-"+st.ID)).Padding(8, 10).Gap(8).Radius(theme.RadiusPillV2).
									AlignItems(ui.Center).Cursor(ui.CursorPointer)
								if sel {
									row.Background(tc.Active).BorderWidth(1).BorderColor(tc.FocusPaneRing)
								} else if row.Hovered() {
									row.Background(tc.Hover)
								}
								row.Children(func() {
									ic := icons.TablerTerminal
									if st.Kind == "message" {
										ic = icons.TablerBot
									} else if st.Kind == "prompt" {
										ic = icons.TablerUser
									}
									col := tc.Ok
									if st.Status == "running" {
										col = tc.Running
									} else if st.Status == "failed" {
										col = tc.Danger
									}
									ui.Icon(c, ic).Width(13).Height(13).TextColor(col)
									ui.Text(c, st.Title).FontSize(12).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
								})
								if row.Clicked() {
									a.TaskInspectSelectedIdx = idx
								}
							}
						})
					})
				})

				// Right 62% Detail Column
				ui.Column(c.Key("ti-right-col")).Grow(1).FillHeight().Background(tc.Pane).Children(func() {
					if len(steps) == 0 {
						ui.Column(c).Fill().Center().Children(func() {
							ui.Text(c, "Select a step to inspect output").FontSize(12).TextColor(tc.TextMuted)
						})
						return
					}
					sel := steps[a.TaskInspectSelectedIdx]
					ui.Row(c).Height(38).Padding(0, 14).Gap(8).AlignItems(ui.Center).
						BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
						ui.Text(c, sel.Title).FontSize(13).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
						if sel.WorkDir != "" {
							ui.Text(c, sel.WorkDir).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted).MaxWidth(240).SingleLine()
						}
					})
					ui.Scroll(c.Key("ti-out-scroll")).Grow(1).Padding(14).Children(func() {
						ui.Box(c).FillWidth().Padding(10, 12).Radius(theme.RadiusCardV2).
							Background(tc.CodeBackground).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
							out := sel.Output
							if out == "" {
								out = "(no output)"
							}
							ui.Text(c, out).FontSize(11.5).Font(theme.FontMono).TextColor(tc.Text)
						})
					})
					ui.Row(c).Height(36).Padding(0, 14).Gap(8).AlignItems(ui.Center).
						BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
						ui.Text(c, sel.ExitCode).FontSize(11).Font(theme.FontMono).TextColor(tc.TextMuted).Grow(1)
						copyBtn := ui.Row(c.Key("ti-copy")).Height(24).Padding(0, 9).Radius(theme.RadiusPillV2).Gap(4).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.PaneSubtle).
							BorderWidth(1).BorderColor(tc.Border)
						copyBtn.Children(func() {
							ui.Icon(c, icons.TablerCopy).Width(11).Height(11).TextColor(tc.Text)
							ui.Text(c, "Copy Output").FontSize(11).FontWeight(500).TextColor(tc.Text)
						})
						if copyBtn.Clicked() {
							mygo.Clipboard.WriteText(sel.Output)
							a.queueToast(ui.Toast{Title: "Copied", Description: "Step output copied to clipboard.", Type: "info"})
						}
					})
				})
			})
		})
	})
}
