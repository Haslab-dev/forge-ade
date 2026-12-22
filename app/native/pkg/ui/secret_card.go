package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// OpenSecretPrompt queues a manual secret isolation card on the active session
// so the user can store an API key or env var directly into git-ignored .env.
func (a *AppUI) OpenSecretPrompt(varName, label, reason string) {
	if a.Agent == nil {
		return
	}
	sess := a.Agent.ActiveSession()
	if sess == nil {
		return
	}
	if strings.TrimSpace(varName) == "" {
		varName = "API_KEY"
	}
	if strings.TrimSpace(label) == "" {
		label = "Store Secret in .env"
	}
	if strings.TrimSpace(reason) == "" {
		reason = "Saved directly to git-ignored .env; never sent to chat history."
	}
	sess.PendingSecrets = append(sess.PendingSecrets, &agent.SecretRequest{
		ID:      fmt.Sprintf("sec-%d", len(sess.PendingSecrets)+1),
		VarName: varName,
		Label:   label,
		Reason:  reason,
		EnvFile: ".env",
	})
	a.SecretDraftVarName = varName
	a.SecretDraftValue = ""
}

// renderSecretIsolationCard renders an in-place masked secret entry card above/in
// the composer when the active session has a pending secret request.
func (a *AppUI) renderSecretIsolationCard(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState, sess *agent.AgentSession) bool {
	if as == nil || sess == nil || len(sess.PendingSecrets) == 0 {
		return false
	}
	req := sess.PendingSecrets[0]
	if req == nil {
		return false
	}
	if strings.TrimSpace(a.SecretDraftVarName) == "" {
		a.SecretDraftVarName = req.VarName
	}

	card := ui.Column(c.Key("secret-isolation-card")).Padding(12, 14).Gap(8).
		Radius(12).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
	card.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerLock).Width(14).Height(14).TextColor(tc.Accent)
			ui.Text(c, req.Label).FontSize(12.5).FontWeight(600).TextColor(tc.Text).Grow(1)
			ui.Text(c, ".env (isolated)").FontSize(10.5).TextColor(tc.TextMuted)
		})
		if req.Reason != "" {
			ui.Text(c, req.Reason).FontSize(11.5).TextColor(tc.TextMuted)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Width(160).Height(30).Radius(7).Padding(0, 8).AlignItems(ui.Center).
				Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.TextInputBase(c, &a.SecretDraftVarName).Placeholder("ENV_VAR_NAME").Grow(1)
			})
			ui.Row(c).Grow(1).Height(30).Radius(7).Padding(0, 8).AlignItems(ui.Center).
				Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.TextInputBase(c, &a.SecretDraftValue).Placeholder("Paste secret value...").Password().Grow(1).AutoFocus()
			})
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1)
			decBtn := ui.Row(c.Key("sec-decline")).Height(28).Padding(0, 10).Radius(7).
				BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			decBtn.Children(func() {
				ui.Text(c, "Decline").FontSize(11.5).TextColor(tc.TextMuted)
			})
			if decBtn.Clicked() {
				sess.PendingSecrets = sess.PendingSecrets[1:]
				a.SecretDraftValue = ""
				a.SecretDraftVarName = ""
			}

			saveBtn := ui.Row(c.Key("sec-save")).Height(28).Padding(0, 12).Radius(7).
				Background(tc.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			saveBtn.Children(func() {
				ui.Text(c, "Save securely").FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground)
			})
			if saveBtn.Clicked() {
				ws := sess.WorkspacePath
				if ws == "" {
					ws = a.activeWorkspaceRoot()
				}
				err := agent.SaveIsolatedSecretToEnv(ws, req.EnvFile, a.SecretDraftVarName, a.SecretDraftValue)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Secret Not Saved", Description: err.Error(), Type: "warning"})
				} else {
					savedKey := strings.TrimSpace(a.SecretDraftVarName)
					sess.PendingSecrets = sess.PendingSecrets[1:]
					a.SecretDraftValue = ""
					a.SecretDraftVarName = ""
					c.AddToast(ui.Toast{
						Title:       "Secret Saved to .env",
						Description: fmt.Sprintf("%s written to .env ([redacted] from chat)", savedKey),
						Type:        "success",
					})
				}
			}
		})
	})
	return true
}
