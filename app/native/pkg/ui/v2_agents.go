package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// DiagnosticErrorInfo captures a parsed CLI/ACP failure so the UI renders a
// structured Diagnostic Error Card instead of raw stderr text.
type DiagnosticErrorInfo struct {
	Harness     string
	Title       string
	Summary     string
	NeedsAuth   bool
	AuthCommand string
	RawStderr   string
}

// ParseDiagnosticError detects raw ACP/CLI stderr failures (such as
// "stream-json agent '.../agy' failed to emit init" or auth errors) and returns
// structured info for rendering a Diagnostic Error Card.
func ParseDiagnosticError(text string) (DiagnosticErrorInfo, bool) {
	t := strings.TrimSpace(text)
	if t == "" {
		return DiagnosticErrorInfo{}, false
	}
	low := strings.ToLower(t)
	isACP := strings.Contains(low, "stream-json agent") ||
		strings.Contains(low, "failed to emit init") ||
		strings.Contains(low, "acp error:") ||
		(strings.HasPrefix(low, "acp agent ") && strings.Contains(low, "error:"))
	isAuth := strings.Contains(low, "authentication required") ||
		strings.Contains(low, "not authenticated") ||
		strings.Contains(low, "unauthorized") ||
		strings.Contains(low, "please login") ||
		strings.Contains(low, "auth token") ||
		strings.Contains(low, "401")
	if !isACP && !(isAuth && strings.Contains(low, "stderr")) {
		return DiagnosticErrorInfo{}, false
	}
	harness := "ACP CLI"
	authCmd := ""
	switch {
	case strings.Contains(low, "/agy") || strings.Contains(low, "'agy'") || strings.Contains(low, "antigravity"):
		harness = "agy"
		authCmd = "agy login"
	case strings.Contains(low, "claude"):
		harness = "claude"
		authCmd = "claude login"
	case strings.Contains(low, "codex"):
		harness = "codex"
		authCmd = "codex login"
	case strings.Contains(low, "gemini"):
		harness = "gemini"
		authCmd = "gemini auth"
	}
	title := fmt.Sprintf("ACP Harness '%s' failed to start", harness)
	summary := "The external CLI process exited before completing initialization."
	if isAuth {
		title = fmt.Sprintf("ACP Harness '%s' requires authentication", harness)
		summary = "Sign in to this CLI harness in Terminal, or switch seamlessly to the Internal Agent."
	}
	return DiagnosticErrorInfo{
		Harness:     harness,
		Title:       title,
		Summary:     summary,
		NeedsAuth:   isAuth,
		AuthCommand: authCmd,
		RawStderr:   t,
	}, true
}

// renderDiagnosticErrorCard renders a calm rose-tinted Diagnostic Error Card
// with primary recovery actions and a collapsed raw stderr disclosure.
func (a *AppUI) renderDiagnosticErrorCard(c *ui.Context, tc theme.ThemeColors, key string, info DiagnosticErrorInfo) {
	if a.diagStderrExpanded == nil {
		a.diagStderrExpanded = make(map[string]bool)
	}
	expanded := a.diagStderrExpanded[key]

	ui.Column(c.Key("diag-card-"+key)).FillWidth().Padding(12, 14).Gap(8).Radius(theme.RadiusCardV2).
		Background(tc.DangerBg).BorderWidth(1).BorderColor(tc.Danger.Alpha(0.35)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerAlertTriangle).Width(15).Height(15).TextColor(tc.Danger)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, info.Title).FontSize(12.5).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, info.Summary).FontSize(11.5).TextColor(tc.TextMuted)
			})
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			authLbl := fmt.Sprintf("Authenticate %s in Terminal", info.Harness)
			authBtn := ui.Row(c.Key("diag-auth-"+key)).Height(26).Padding(0, 10).Radius(theme.RadiusPillV2).Gap(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Danger).BorderWidth(1).BorderColor(tc.Danger)
			authBtn.Children(func() {
				ui.Icon(c, icons.TablerTerminal).Width(12).Height(12).TextColor(tc.TextInverse)
				ui.Text(c, authLbl).FontSize(11).FontWeight(600).TextColor(tc.TextInverse).NoWrap()
			})
			if authBtn.Clicked() {
				a.ShowAgentBottomTerminal = true
				if ts := a.displayedTerminal(); ts != nil && info.AuthCommand != "" {
					ts.SendInput(info.AuthCommand + "\n")
				}
			}

			swBtn := ui.Row(c.Key("diag-fallback-"+key)).Height(26).Padding(0, 10).Radius(theme.RadiusPillV2).Gap(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong)
			swBtn.Children(func() {
				ui.Icon(c, icons.TablerSparkles).Width(12).Height(12).TextColor(tc.Running)
				ui.Text(c, "Switch to Internal Agent").FontSize(11).FontWeight(500).TextColor(tc.Text).NoWrap()
			})
			if swBtn.Hovered() {
				swBtn.Background(tc.Hover)
			}
			if swBtn.Clicked() && a.Agent != nil {
				a.Agent.ActiveAgentID = "internal"
				a.queueToast(ui.Toast{Title: "Switched to Internal Agent", Description: "Ready to continue your thread.", Type: "info"})
			}

			discBtn := ui.Row(c.Key("diag-stderr-toggle-"+key)).Height(26).Padding(0, 8).Radius(theme.RadiusPillV2).Gap(4).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			discBtn.Children(func() {
				chev := icons.TablerChevronRight
				if expanded {
					chev = icons.TablerChevronDown
				}
				ui.Icon(c, chev).Width(11).Height(11).TextColor(tc.TextMuted)
				ui.Text(c, "View raw CLI stderr").FontSize(11).TextColor(tc.TextMuted).NoWrap()
			})
			if discBtn.Hovered() {
				discBtn.Background(tc.Hover)
			}
			if discBtn.Clicked() {
				a.diagStderrExpanded[key] = !expanded
			}
		})

		if expanded {
			ui.Box(c.Key("diag-stderr-raw-"+key)).FillWidth().Padding(8, 10).Radius(theme.RadiusPillV2).
				Background(tc.CodeBackground).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
				ui.Text(c, info.RawStderr).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted)
			})
		}
	})
}

// collectGlobalPendingApprovals gathers all unresolved approval gates across sessions.
type globalApprovalItem struct {
	Session *agent.AgentSession
	Message *agent.ChatMessage
	Label   string
	Detail  string
}

func (a *AppUI) collectGlobalPendingApprovals() []globalApprovalItem {
	if a.Agent == nil {
		return nil
	}
	var out []globalApprovalItem
	for _, s := range a.Agent.Sessions {
		if s == nil || s.Archived {
			continue
		}
		for _, m := range s.Messages {
			if m == nil || m.PendingApproval == nil || m.PendingApproval.Resolved {
				continue
			}
			lbl := m.PendingApproval.ToolName
			if lbl == "" {
				lbl = "Tool execution"
			}
			detail := strings.TrimSpace(m.PendingApproval.Arguments)
			if detail == "" {
				detail = m.PendingApproval.Summary
			}
			out = append(out, globalApprovalItem{
				Session: s,
				Message: m,
				Label:   lbl,
				Detail:  detail,
			})
		}
	}
	return out
}

// renderGlobalApprovalQueueModal renders the ⌘⇧A Global Approval Queue so pending
// approvals across multiple parallel agents can be reviewed sequentially.
func (a *AppUI) renderGlobalApprovalQueueModal(c *ui.Context) {
	if !a.ShowApprovalQueueModal {
		return
	}
	tc := a.ThemeMgr.Colors()
	items := a.collectGlobalPendingApprovals()

	a.modal(c, &a.ShowApprovalQueueModal, func() {
		ui.Column(c.Key("approval-queue-modal")).Width(560).MaxHeight(520).Radius(theme.RadiusDialog).
			Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).Clip().Children(func() {
			ui.Row(c).Height(44).Padding(0, 16).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
				ui.Icon(c, icons.TablerShieldCheck).Width(15).Height(15).TextColor(tc.Warn)
				ui.Text(c, fmt.Sprintf("Approval Queue (%d)", len(items))).FontSize(13.5).FontWeight(600).TextColor(tc.Text).Grow(1)
				ui.Text(c, "⌘⇧A").FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted)
				if IconButton(c, tc, icons.TablerX, 14).Clicked() {
					a.ShowApprovalQueueModal = false
				}
			})

			ui.Scroll(c.Key("approval-queue-scroll")).Grow(1).Padding(12).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					if len(items) == 0 {
						ui.Column(c).Padding(24).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Icon(c, icons.TablerCheck).Width(20).Height(20).TextColor(tc.Ok)
							ui.Text(c, "All caught up — no pending approval gates.").FontSize(12.5).TextColor(tc.TextMuted)
						})
						return
					}
					for i, it := range items {
						item := it
						ui.Column(c.Key(fmt.Sprintf("aq-item-%d", i))).Padding(10, 12).Gap(6).Radius(theme.RadiusCardV2).
							Background(tc.WarnBg).BorderWidth(1).BorderColor(tc.Warn.Alpha(0.35)).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warn)
								ui.Text(c, item.Session.Title).FontSize(12).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
								ui.Text(c, item.Label).FontSize(10.5).Font(theme.FontMono).TextColor(tc.Warn)
							})
							if item.Detail != "" {
								ui.Box(c).FillWidth().Padding(6, 8).Radius(theme.RadiusPillV2).Background(tc.CodeBackground).Children(func() {
									ui.Text(c, truncateSimple(item.Detail, 180)).FontSize(11).Font(theme.FontMono).TextColor(tc.TextMuted)
								})
							}
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								openBtn := ui.Row(c.Key(fmt.Sprintf("aq-open-%d", i))).Height(24).Padding(0, 9).Radius(theme.RadiusPillV2).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Pane).BorderWidth(1).BorderColor(tc.Border)
								openBtn.Children(func() {
									ui.Text(c, "Jump to Thread").FontSize(11).FontWeight(500).TextColor(tc.Text)
								})
								if openBtn.Clicked() {
									a.ShowApprovalQueueModal = false
									a.setMode(ModeAgent)
									a.AgentViewMode = AgentViewChat
									a.selectAgentSession(item.Session)
								}
								ui.Box(c).Grow(1)
								denyBtn := ui.Row(c.Key(fmt.Sprintf("aq-deny-%d", i))).Height(24).Padding(0, 9).Radius(theme.RadiusPillV2).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.DangerBg).BorderWidth(1).BorderColor(tc.Danger.Alpha(0.35))
								denyBtn.Children(func() {
									ui.Text(c, "Deny").FontSize(11).FontWeight(600).TextColor(tc.Danger)
								})
								if denyBtn.Clicked() {
									a.resolvePendingApproval(item.Message, false, false)
								}
								appBtn := ui.Row(c.Key(fmt.Sprintf("aq-ok-%d", i))).Height(24).Padding(0, 10).Radius(theme.RadiusPillV2).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Ok).BorderWidth(1).BorderColor(tc.Ok)
								appBtn.Children(func() {
									ui.Text(c, "Approve Once").FontSize(11).FontWeight(600).TextColor(tc.TextInverse)
								})
								if appBtn.Clicked() {
									a.resolvePendingApproval(item.Message, true, false)
								}
							})
						})
					}
				})
			})
		})
	})
}

// sliceProposedFixFiles enforces ForgeADE v2's max-5-files cap unless expanded.
func sliceProposedFixFiles(files []string, expanded bool) (visible []string, hidden int) {
	const limit = 5
	if expanded || len(files) <= limit {
		return files, 0
	}
	return files[:limit], len(files) - limit
}
