package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderInPlaceElicitationForm replaces the composer card when the active
// session has unresolved PendingQuestions, presenting a structured form with
// one primary Submit action. Returns true when rendered.
func (a *AppUI) renderInPlaceElicitationForm(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState, sess *agent.AgentSession) bool {
	if as == nil || sess == nil || len(sess.Messages) == 0 {
		return false
	}
	var targetMsg *agent.ChatMessage
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		m := sess.Messages[i]
		if m != nil && len(m.PendingQuestions) > 0 {
			targetMsg = m
			break
		}
	}
	if targetMsg == nil {
		return false
	}
	q := targetMsg.PendingQuestions[0]
	if a.ElicitationAnswers == nil {
		a.ElicitationAnswers = make(map[string]string)
	}

	card := ui.Column(c.Key("elicitation-in-place")).Padding(14, 16).Gap(10).
		Radius(12).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.5))
	card.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerSparkles).Width(14).Height(14).TextColor(tc.Accent)
			ui.Text(c, q.Question).FontSize(13).FontWeight(600).TextColor(tc.Text).Grow(1)
		})

		if len(q.Options) > 0 {
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for idx, opt := range q.Options {
					optLabel := opt
					selected := a.ElicitationAnswers[q.ID] == optLabel
					bg := tc.Canvas.Alpha(0.45)
					bc := tc.Border.Alpha(0.7)
					fg := tc.Text
					if selected {
						bg = tc.Accent.Alpha(0.14)
						bc = tc.Accent
						fg = tc.Accent
					}
					chip := ui.Row(c.Key(fmt.Sprintf("el-opt-%d", idx))).Height(28).Padding(0, 10).Radius(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(bg).BorderWidth(1).BorderColor(bc)
					chip.Children(func() {
						ui.Text(c, optLabel).FontSize(12).FontWeight(500).TextColor(fg)
					})
					if chip.Clicked() {
						a.ElicitationAnswers[q.ID] = optLabel
					}
				}
			})
		}

		curVal := a.ElicitationAnswers[q.ID]
		in := ui.TextInput(c.Key("el-custom-input"), &curVal).
			Placeholder("Or type a custom response...").Height(34).Padding(0, 10).
			Radius(8).Background(tc.Canvas.Alpha(0.35)).BorderWidth(1).BorderColor(tc.Border).FontSize(12.5)
		_ = in
		a.ElicitationAnswers[q.ID] = curVal

		ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
			declineBtn := ui.Row(c.Key("el-decline")).Height(30).Padding(0, 12).Radius(7).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
			declineBtn.Children(func() {
				ui.Text(c, "Dismiss").FontSize(12).TextColor(tc.TextMuted)
			})
			if declineBtn.Clicked() {
				as.MutateMessage(sess.ID, targetMsg.ID, func(lm *agent.ChatMessage) {
					lm.PendingQuestions = nil
				})
				delete(a.ElicitationAnswers, q.ID)
			}

			// Single primary accent button per view
			submitBtn := ui.Row(c.Key("el-submit")).Height(30).Padding(0, 14).Radius(7).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
			submitBtn.Children(func() {
				ui.Text(c, "Submit").FontSize(12).FontWeight(600).TextColor(tc.Surface)
			})
			if submitBtn.Clicked() {
				ans := strings.TrimSpace(a.ElicitationAnswers[q.ID])
				if ans != "" {
					as.MutateMessage(sess.ID, targetMsg.ID, func(lm *agent.ChatMessage) {
						lm.PendingQuestions = nil
					})
					as.InputText = ans
					as.SubmitMessage()
					delete(a.ElicitationAnswers, q.ID)
				}
			}
		})
	})
	return true
}
