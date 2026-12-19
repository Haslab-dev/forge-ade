package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/core/voice"
)

// activeComputerToolRunning reports whether the session currently has an
// in-flight tool execution related to desktop Computer Use, so the guard banner
// never pops up during normal text/code streaming.
func (a *AppUI) activeComputerToolRunning(sess *agent.AgentSession) bool {
	if sess == nil {
		return false
	}
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		m := sess.Messages[i]
		if m == nil {
			continue
		}
		if m.Role == "user" {
			break
		}
		for _, t := range m.Tools {
			if t == nil {
				continue
			}
			if t.Status != "running" && t.Status != "pending" && t.Status != "" {
				continue
			}
			name := strings.ToLower(t.ToolName)
			if strings.Contains(name, "forge_computer") || strings.Contains(name, "computer_use") {
				return true
			}
		}
	}
	return false
}

// toggleVoiceInput starts or stops live macOS voice dictation into the composer.
// Trailing "sudah", "kirim", or "enter" automatically submits the prompt.
func (a *AppUI) toggleVoiceInput(_ *ui.Context, as *agent.AgentState) {
	if as == nil {
		return
	}
	if a.VoiceRec == nil {
		a.VoiceRec = voice.NewRecorder()
	}
	if a.VoiceRec.Active() {
		a.VoiceRec.Stop()
		if a.Window != nil {
			a.Window.Invalidate()
		}
		return
	}
	err := a.VoiceRec.Start(func(raw string, _ bool) {
		cleaned, autoSend := voice.ParseAutoSend(raw)
		a.runOnUI(func() {
			if cleaned != "" {
				if cur := strings.TrimSpace(as.InputText); cur != "" {
					as.InputText = cur + " " + cleaned
				} else {
					as.InputText = cleaned
				}
			}
			if autoSend && strings.TrimSpace(as.InputText) != "" {
				trimmed := strings.TrimSpace(as.InputText)
				if !a.tryHandleSlashCommand(trimmed) {
					as.ListState.FollowEnd = true
					as.SubmitMessage()
				}
			}
			if a.Window != nil {
				a.Window.Invalidate()
			}
		})
	}, func(err error) {
		a.runOnUI(func() {
			a.queueToast(ui.Toast{Title: "Voice Input", Description: err.Error(), Type: "warning"})
			if a.Window != nil {
				a.Window.Invalidate()
			}
		})
	})
	if err != nil {
		a.queueToast(ui.Toast{Title: "Voice Input", Description: err.Error(), Type: "warning"})
	}
}
