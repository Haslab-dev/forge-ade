package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func formatCompactTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// renderTurnCostPill renders a compact token & cost summary pill on the last
// completed assistant message of a session, with click-to-expand breakdown.
func (a *AppUI) renderTurnCostPill(c *ui.Context, tc theme.ThemeColors, sess *agent.AgentSession, msg *agent.ChatMessage) {
	if sess == nil || msg == nil || !msg.Done || msg.Role != "assistant" || sess.LastUsage == nil {
		return
	}
	// Show on the latest assistant message so the breakdown reflects LastUsage accurately.
	isLast := false
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		if sess.Messages[i] != nil && sess.Messages[i].Role == "assistant" {
			isLast = sess.Messages[i].ID == msg.ID
			break
		}
	}
	if !isLast {
		return
	}

	u := sess.LastUsage
	if u.InputTokens == 0 && u.OutputTokens == 0 && u.TotalTokens == 0 && u.CostUSD == 0 {
		return
	}

	summary := fmt.Sprintf("%s in · %s out", formatCompactTokens(u.InputTokens), formatCompactTokens(u.OutputTokens))
	if u.CostUSD > 0 {
		summary += fmt.Sprintf(" · $%.4f", u.CostUSD)
	}

	pill := ui.Row(c.Key(fmt.Sprintf("turn-cost-%d", msg.ID))).Height(20).Padding(0, 7).Gap(4).Radius(5).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.55))
	pill.Tooltip("Click for token & cost breakdown")
	pill.Children(func() {
		ui.Text(c, summary).FontSize(10).Font("monospace").TextColor(tc.TextMuted)
	})
	if pill.Hovered() {
		pill.Background(tc.Text.Alpha(0.05))
	}
	if pill.Clicked() {
		a.ExpandedCostMsgID = func() int {
			if a.ExpandedCostMsgID == msg.ID {
				return 0
			}
			return msg.ID
		}()
	}

	if a.ExpandedCostMsgID == msg.ID {
		ui.Row(c.Key(fmt.Sprintf("turn-cost-detail-%d", msg.ID))).Padding(5, 8).Gap(10).Radius(6).
			Background(tc.Canvas.Alpha(0.55)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
			ui.Text(c, fmt.Sprintf("In: %d", u.InputTokens)).FontSize(10).TextColor(tc.TextMuted)
			if u.CachedTokens > 0 {
				ui.Text(c, fmt.Sprintf("Cached: %d", u.CachedTokens)).FontSize(10).TextColor(tc.Success)
			}
			ui.Text(c, fmt.Sprintf("Out: %d", u.OutputTokens)).FontSize(10).TextColor(tc.TextMuted)
			if u.TotalTokens > 0 {
				ui.Text(c, fmt.Sprintf("Total: %d", u.TotalTokens)).FontSize(10).TextColor(tc.Text)
			}
			if u.CostUSD > 0 {
				ui.Text(c, fmt.Sprintf("$%.5f", u.CostUSD)).FontSize(10).FontWeight(600).TextColor(tc.Accent)
			}
		})
	}
}
