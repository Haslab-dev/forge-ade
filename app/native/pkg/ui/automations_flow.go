package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// parseNaturalCron maps common natural-language schedule phrases to standard
// 5-field cron expressions.
func parseNaturalCron(phrase string) (string, bool) {
	p := strings.ToLower(strings.TrimSpace(phrase))
	switch {
	case p == "":
		return "", false
	case strings.Contains(p, "weekday") && strings.Contains(p, "9"):
		return "0 9 * * 1-5", true
	case strings.Contains(p, "every hour") || p == "hourly":
		return "0 * * * *", true
	case strings.Contains(p, "30 min"):
		return "*/30 * * * *", true
	case strings.Contains(p, "15 min"):
		return "*/15 * * * *", true
	case strings.Contains(p, "midnight"):
		return "0 0 * * *", true
	case strings.Contains(p, "daily") && strings.Contains(p, "9"):
		return "0 9 * * *", true
	default:
		return "", false
	}
}

// renderAutomationStepFlow renders a 3-node read-only visual flow diagram
// (Trigger -> Agent Step -> Notify/Output) for an automation.
func renderAutomationStepFlow(c *ui.Context, tc theme.ThemeColors, key, cronExpr, prompt, lastStatus string) {
	triggerText := "Manual trigger"
	if strings.TrimSpace(cronExpr) != "" {
		triggerText = "Cron: " + strings.TrimSpace(cronExpr)
	}
	promptPreview := strings.TrimSpace(prompt)
	if promptPreview == "" {
		promptPreview = "Run workspace prompt"
	}
	if runes := []rune(promptPreview); len(runes) > 36 {
		promptPreview = string(runes[:33]) + "…"
	}

	stepColor := tc.Accent
	if lastStatus == "error" || lastStatus == "failed" {
		stepColor = tc.Error
	} else if lastStatus == "success" || lastStatus == "completed" {
		stepColor = tc.Success
	}

	node := func(nKey, title, sub string, ic *ui.SVG, dot ui.Color) {
		ui.Row(c.Key(key+"-"+nKey)).Padding(6, 10).Gap(7).Radius(8).AlignItems(ui.Center).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75)).Children(func() {
			ui.Box(c).Size(7, 7).Radius(4).Background(dot)
			ui.Icon(c, ic).Width(13).Height(13).TextColor(tc.IconMuted)
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, sub).FontSize(10).TextColor(tc.TextMuted).SingleLine()
			})
		})
	}

	ui.Row(c.Key(key+"-flow")).Padding(6, 0).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		node("trig", "Trigger", triggerText, icons.TablerClock, tc.Info)
		ui.Icon(c, icons.TablerArrowRight).Width(12).Height(12).TextColor(tc.TextMuted)
		node("agent", "Agent Step", promptPreview, icons.TablerBot, stepColor)
		ui.Icon(c, icons.TablerArrowRight).Width(12).Height(12).TextColor(tc.TextMuted)
		node("out", "Result", "History & Notify", icons.TablerCheck, stepColor)
	})
}
