package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderSwitchDivider renders an in-transcript divider marker when the user
// executes an in-chat agent hand-off / armed switch.
func (a *AppUI) renderSwitchDivider(c *ui.Context, tc theme.ThemeColors, m *agent.ChatMessage) bool {
	if m == nil || m.Role != "system" || !strings.HasPrefix(m.Title, "Switched ") {
		return false
	}
	ui.Row(c.Key(fmt.Sprintf("switch-div-%d", m.ID))).Padding(10, 24).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).Height(1).Background(tc.Border.Alpha(0.7))
		ui.Row(c).Height(22).Padding(0, 10).Gap(5).Radius(999).AlignItems(ui.Center).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
			ui.Icon(c, icons.TablerArrowsExchange).Width(11).Height(11).TextColor(tc.Accent)
			ui.Text(c, m.Title).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted)
		})
		ui.Box(c).Grow(1).Height(1).Background(tc.Border.Alpha(0.7))
	})
	return true
}

// renderTurnActivityBadge renders a consolidated disclosure pill for a turn's
// thoughts + tool executions (with warning dot when any tool failed).
func (a *AppUI) renderTurnActivityBadge(c *ui.Context, tc theme.ThemeColors, sessionID string, m *agent.ChatMessage) {
	if m == nil || m.Role != "assistant" || (len(m.Tools) == 0 && strings.TrimSpace(m.Thinking) == "") {
		return
	}
	errCount := 0
	for _, t := range m.Tools {
		if t != nil && (t.Status == "error" || t.Status == "failed") {
			errCount++
		}
	}
	label := fmt.Sprintf("%d tool calls", len(m.Tools))
	if len(m.Tools) == 1 {
		label = "1 tool call"
	} else if len(m.Tools) == 0 {
		label = "Reasoning"
	}
	if m.ThinkingTimeSec > 0 || len(m.Tools) > 0 {
		label = fmt.Sprintf("Worked for %s · %s", formatWorkDuration(effectiveWorkDuration(m)), label)
	}
	if errCount > 0 {
		label = fmt.Sprintf("%s (%d failed)", label, errCount)
	}

	expanded := m.ShowTools || m.ShowThinking
	pill := ui.Row(c.Key(fmt.Sprintf("turn-act-%d", m.ID))).Height(22).Padding(0, 8).Gap(5).Radius(6).
		AlignItems(ui.Center).Shrink(0).Cursor(ui.CursorPointer).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
	pill.Tooltip("Toggle consolidated turn activity")
	pill.Children(func() {
		if errCount > 0 {
			ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warning).Shrink(0)
		} else {
			ui.Icon(c, icons.TablerTerminal).Width(11).Height(11).TextColor(tc.IconMuted).Shrink(0)
		}
		ui.Text(c, label).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
		chev := icons.TablerChevronRight
		if expanded {
			chev = icons.TablerChevronDown
		}
		ui.Icon(c, chev).Width(10).Height(10).TextColor(tc.IconMuted).Shrink(0)
	})
	if pill.Hovered() {
		pill.Background(tc.Text.Alpha(0.05))
	}
	if pill.Clicked() && a.Agent != nil {
		next := !expanded
		a.Agent.MutateMessage(sessionID, m.ID, func(lm *agent.ChatMessage) {
			lm.ShowTools = next
			lm.ShowThinking = next
		})
	}
}
