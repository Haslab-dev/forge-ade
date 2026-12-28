package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/accounts"
	"github.com/hasdev/forge-ade/core/quota"
)

// sessionMonogram returns a crisp 2-character badge monogram (e.g. "RC", "BM")
// from a session title or workspace name.
func sessionMonogram(title string) string {
	clean := strings.TrimSpace(title)
	if clean == "" {
		return "AG"
	}
	words := strings.FieldsFunc(clean, func(r rune) bool {
		return r == ' ' || r == '-' || r == '_' || r == '/' || r == ':' || r == '.'
	})
	var letters []rune
	for _, w := range words {
		for _, r := range w {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
				letters = append(letters, r)
				break
			}
		}
		if len(letters) == 2 {
			break
		}
	}
	if len(letters) == 0 {
		return "AG"
	}
	if len(letters) == 1 {
		for _, r := range clean {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
				if len(letters) == 1 && r != letters[0] {
					letters = append(letters, r)
					break
				}
			}
		}
	}
	return strings.ToUpper(string(letters))
}

// railProviderQuota holds one compact provider quota summary for the left rail & popover.
type railProviderQuota struct {
	ID      string
	Name    string
	UsedPct float64
	Known   bool
	Windows []railQuotaWindow
}

type railQuotaWindow struct {
	Label  string
	RemPct float64
	Reset  string
	Known  bool
}

// collectRailQuotas gathers live quota data across Antigravity (AGY), Z.AI / GLM,
// Claude Code, and Codex so the left rail and popover reflect every configured provider.
func (a *AppUI) collectRailQuotas() []railProviderQuota {
	var out []railProviderQuota
	now := time.Now()

	// 1. Antigravity (AGY)
	agy := railProviderQuota{ID: "agy", Name: "Antigravity"}
	if a.QuotaData != nil {
		known, _ := a.QuotaData["quotaKnown"].(bool)
		var lastUpd int64
		if a.Settings != nil {
			if agyMgr := a.Settings.AntigravityAccountMgr(); agyMgr != nil {
				for _, acc := range agyMgr.Accounts() {
					if acc != nil && acc.IsActive {
						lastUpd = acc.LastUpdated
						break
					}
				}
			}
		}
		for _, spec := range []struct{ key, lbl string }{
			{"fiveHour", "5h Window"},
			{"weekly", "Weekly"},
		} {
			if m, ok := a.QuotaData[spec.key].(map[string]interface{}); ok {
				rem, okR := m["remainingPercent"].(float64)
				rst, _ := m["resetsIn"].(string)
				if lastUpd > 0 && rst != "" {
					if live, elapsed := liveQuotaResetText(rst, lastUpd, now); live != "" {
						rst = live
						if elapsed {
							rem = 100
						}
					}
				}
				if known && okR {
					agy.Known = true
					if u := 100 - rem; u > agy.UsedPct {
						agy.UsedPct = u
					}
				}
				agy.Windows = append(agy.Windows, railQuotaWindow{Label: spec.lbl, RemPct: rem, Reset: rst, Known: known && okR})
			}
		}
	}
	if agy.Known || len(agy.Windows) > 0 {
		out = append(out, agy)
	}

	// 2. Z.AI / GLM Coding Plan
	if a.Settings != nil && len(a.Settings.GLMQuotas) > 0 {
		for _, res := range a.Settings.GLMQuotas {
			if res == nil || !res.UpstreamOK || len(res.Limits) == 0 {
				continue
			}
			name := strings.TrimSpace(res.ProviderName)
			if name == "" {
				name = "Z.AI / GLM"
			}
			item := railProviderQuota{ID: "glm-" + res.ProviderID, Name: name, Known: true}
			for i, lim := range res.Limits {
				used := lim.Percentage
				if used < 0 {
					used = 0
				}
				if used > 100 {
					used = 100
				}
				if used > item.UsedPct {
					item.UsedPct = used
				}
				lbl := quota.FormatGLMLimitLabel(lim, i)
				rst := quota.FormatGLMResetCountdown(lim.NextResetTime, now)
				item.Windows = append(item.Windows, railQuotaWindow{Label: lbl, RemPct: 100 - used, Reset: rst, Known: true})
			}
			out = append(out, item)
		}
	}

	// 3. Accounts Manager providers (Z.AI API-key, Claude Code, Codex)
	if a.Engine != nil && a.Engine.AccountsMgr != nil {
		mgr := a.Engine.AccountsMgr
		for _, spec := range []struct{ prov, name string }{
			{accounts.ProviderZAI, "Z.AI"},
			{accounts.ProviderClaude, "Claude"},
			{accounts.ProviderCodex, "Codex"},
			{accounts.ProviderGrok, "Grok"},
		} {
			accs := mgr.List(spec.prov)
			if len(accs) == 0 {
				continue
			}
			var best *accounts.Account
			for i := range accs {
				if accs[i].SignedIn && len(accs[i].UsageBars) > 0 {
					best = &accs[i]
					break
				}
			}
			if best == nil {
				// Skip duplicate Z.AI entry when Settings.GLMQuotas already shows it.
				if spec.prov == accounts.ProviderZAI && a.Settings != nil && len(a.Settings.GLMQuotas) > 0 {
					continue
				}
				for i := range accs {
					if accs[i].SignedIn {
						best = &accs[i]
						break
					}
				}
			}
			if best == nil {
				continue
			}
			pq := railProviderQuota{ID: spec.prov, Name: spec.name}
			for _, bar := range best.UsageBars {
				rem := bar.RemainingPct
				if rem <= 0 && bar.UsedPct > 0 {
					rem = 100 - bar.UsedPct
				}
				if rem < 0 {
					rem = 0
				}
				if rem > 100 {
					rem = 100
				}
				pq.Known = true
				if u := 100 - rem; u > pq.UsedPct {
					pq.UsedPct = u
				}
				pq.Windows = append(pq.Windows, railQuotaWindow{Label: bar.Label, RemPct: rem, Reset: bar.ResetText, Known: true})
			}
			out = append(out, pq)
		}
	}
	return out
}

// criticalQuotaUsedPct computes the highest used percentage (0..100) across
// all active providers so the 28x28px rail donut ring reflects pressure at a glance.
func (a *AppUI) criticalQuotaUsedPct() (usedPct float64, known bool) {
	for _, pq := range a.collectRailQuotas() {
		if pq.Known && (!known || pq.UsedPct > usedPct) {
			usedPct = pq.UsedPct
			known = true
		}
	}
	return usedPct, known
}

// activeSSHHostStatus returns connected state and label for the rail SSH health icon.
func (a *AppUI) activeSSHHostStatus() (connected bool, host string) {
	if a.Workspace != nil && strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
		connID, _, disp, _ := parseSSHWorkspaceURI(a.Workspace.RootDir)
		if resolved := a.resolveSSHDisplayHost(connID); resolved != "" {
			return true, resolved
		}
		if disp != "" {
			return true, disp
		}
		return true, "SSH"
	}
	if a.Engine != nil {
		for _, conn := range a.Engine.ListSSHConnections() {
			if conn.Connected {
				if resolved := a.resolveSSHDisplayHost(conn.ID); resolved != "" {
					return true, resolved
				}
				if conn.Host != "" {
					return true, conn.Host
				}
				return true, "SSH"
			}
		}
	}
	if len(a.RemoteMainTabs) > 0 {
		if a.RemoteMainTabs[0].Title != "" {
			return true, a.RemoteMainTabs[0].Title
		}
		return true, "SSH"
	}
	return false, "Local"
}

// renderQuotaRingButton draws the single clean 28x28px donut ring at the bottom
// of the left rail reflecting peak pressure across AGY, Z.AI/GLM, Claude, and Codex.
func (a *AppUI) renderQuotaRingButton(c *ui.Context, tc theme.ThemeColors) {
	providers := a.collectRailQuotas()
	var usedPct float64
	known := false
	var tipParts []string
	for _, pq := range providers {
		if pq.Known {
			if !known || pq.UsedPct > usedPct {
				usedPct = pq.UsedPct
				known = true
			}
			tipParts = append(tipParts, fmt.Sprintf("%s: %.0f%% used", pq.Name, pq.UsedPct))
		} else {
			tipParts = append(tipParts, pq.Name+": connected")
		}
	}

	ringColor := tc.Ok
	if !known {
		ringColor = tc.TextMuted
	} else if usedPct > 90 {
		ringColor = tc.Danger
	} else if usedPct >= 70 {
		ringColor = tc.Warn
	}

	tip := "Quota & Accounts"
	if len(tipParts) > 0 {
		tip = strings.Join(tipParts, " · ") + " — Click for details"
	}

	btn := ui.Box(c.Key("v2-rail-quota-ring")).Size(34, 34).Radius(9).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
	if a.ShowQuotaPopover {
		btn.Background(tc.Active)
	} else if btn.Hovered() {
		btn.Background(tc.Hover)
	}
	btn.Draw(func(p *ui.Painter, box ui.Rect) {
		const size = float32(28)
		const stroke = float32(3)
		rx := box.X + (box.W-size)/2
		ry := box.Y + (box.H-size)/2
		outer := ui.Rect{X: rx, Y: ry, W: size, H: size}
		inner := ui.Rect{X: rx + stroke, Y: ry + stroke, W: size - stroke*2, H: size - stroke*2}
		if known && usedPct > 0 {
			frac := float32(math.Min(math.Max(usedPct/100.0, 0.04), 1.0))
			stops := []ui.GradientStop{
				{Color: ringColor, At: 0},
				{Color: ringColor, At: frac},
				{Color: tc.BorderStrong, At: frac},
				{Color: tc.BorderStrong, At: 1},
			}
			p.FillConicGradient(outer, ui.ConicGradient{Angle: 0, Stops: stops}, size/2)
		} else {
			p.Fill(outer, tc.BorderStrong, size/2)
		}
		p.Fill(inner, tc.Rail, inner.W/2)
	})
	btn.Children(func() {
		lbl := "–"
		if known {
			lbl = fmt.Sprintf("%.0f", usedPct)
		}
		ui.Text(c, lbl).FontSize(8.5).FontWeight(700).Font(theme.FontMono).TextColor(tc.Text)
	})
	if btn.Clicked() {
		a.ShowQuotaPopover = !a.ShowQuotaPopover
		if a.ShowQuotaPopover {
			a.ShowSSHPopover = false
			a.ShowSessionHistoryFlyout = false
			a.refreshQuotaAsync()
			a.refreshAllGLMQuotasAsync()
		}
	}
}

// renderRailQuotaPopover renders the multi-provider Quota & Account popover next to the rail footer.
func (a *AppUI) renderRailQuotaPopover(c *ui.Context, tc theme.ThemeColors) {
	if !a.ShowQuotaPopover {
		return
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowQuotaPopover = false
		return
	}
	scrim := ui.Box(c.Key("v2-quota-popover-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		ZIndex(40).Background(tc.Canvas.Alpha(0))
	if scrim.Clicked() {
		a.ShowQuotaPopover = false
		return
	}
	providers := a.collectRailQuotas()
	ui.Column(c.Key("v2-quota-popover")).Absolute().Left(theme.RailWidth+8).Bottom(16).ZIndex(41).
		Width(300).MaxHeight(480).Padding(12).Gap(10).Radius(theme.RadiusPopover).
		Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).
		Shadow(0, 12, 32, 0, tc.ShadowMd).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, "Quota & Accounts").FontSize(12.5).FontWeight(600).TextColor(tc.Text).Grow(1)
			ref := IconButton(c.Key("qp-ref"), tc, icons.TablerRefresh, 12).Tooltip("Force refresh all quotas")
			if ref.Clicked() {
				a.refreshQuotaForceAsync()
				a.refreshAllGLMQuotasAsync()
			}
			cls := IconButton(c.Key("qp-cls"), tc, icons.TablerX, 12).Tooltip("Close")
			if cls.Clicked() {
				a.ShowQuotaPopover = false
			}
		})

		meterRow := func(label string, remPct float64, known bool, reset string) {
			ui.Column(c).Gap(2).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, label).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).Grow(1).SingleLine()
					if known {
						val := fmt.Sprintf("%.0f%% left", remPct)
						if reset != "" && !strings.HasPrefix(reset, "Quota") {
							val += " · " + reset
						}
						ui.Text(c, val).FontSize(10).Font(theme.FontMono).TextColor(tc.Text).Shrink(0)
					} else {
						ui.Text(c, "Unavailable").FontSize(10).TextColor(tc.TextMuted)
					}
				})
				ui.Box(c).FillWidth().Height(4).Radius(2).Background(tc.BorderSubtle).Clip().Children(func() {
					if known {
						used := 100.0 - remPct
						col := tc.Ok
						if used > 90 {
							col = tc.Danger
						} else if used >= 70 {
							col = tc.Warn
						}
						ui.Box(c).WidthPercent(float32(remPct)).Height(4).Radius(2).Background(col)
					}
				})
			})
		}

		ui.Scroll(c.Key("qp-scroll")).MaxHeight(360).FillWidth().Children(func() {
			ui.Column(c).Gap(10).FillWidth().Children(func() {
				if len(providers) == 0 {
					meterRow("5h Window", 0, false, "")
					meterRow("Weekly", 0, false, "")
					return
				}
				for idx, pq := range providers {
					if idx > 0 {
						ui.Box(c).Height(1).FillWidth().Background(tc.BorderSubtle)
					}
					ui.Column(c.Key("qp-prov-" + pq.ID)).Gap(6).FillWidth().Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, strings.ToUpper(pq.Name)).FontSize(9.5).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted).Grow(1).SingleLine()
							if pq.Known {
								col := tc.Ok
								if pq.UsedPct > 90 {
									col = tc.Danger
								} else if pq.UsedPct >= 70 {
									col = tc.Warn
								}
								ui.Text(c, fmt.Sprintf("%.0f%% peak used", pq.UsedPct)).FontSize(9.5).Font(theme.FontMono).TextColor(col)
							} else {
								ui.Text(c, "Signed in").FontSize(9.5).TextColor(tc.TextMuted)
							}
						})
						if len(pq.Windows) == 0 {
							ui.Text(c, "No live quota windows reported yet").FontSize(10).TextColor(tc.TextMuted)
						} else {
							for _, w := range pq.Windows {
								meterRow(w.Label, w.RemPct, w.Known, w.Reset)
							}
						}
					})
				}
			})
		})

		ui.Box(c).Height(1).FillWidth().Background(tc.BorderSubtle)
		ui.Row(c).Gap(6).Children(func() {
			fullBtn := ui.Row(c.Key("qp-open-full")).Grow(1).Height(26).Radius(theme.RadiusPill).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border)
			fullBtn.Children(func() {
				ui.Text(c, "Usage & Accounts").FontSize(11).FontWeight(500).TextColor(tc.Text)
			})
			if fullBtn.Hovered() {
				fullBtn.Background(tc.Hover)
			}
			if fullBtn.Clicked() {
				a.ShowQuotaPopover = false
				a.openSettings(settings.SettingsTabAccounts)
			}
		})
	})
}

// renderRailSSHPopover renders the compact SSH & Ports popover above the rail footer.
func (a *AppUI) renderRailSSHPopover(c *ui.Context, tc theme.ThemeColors) {
	if !a.ShowSSHPopover {
		return
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowSSHPopover = false
		return
	}
	scrim := ui.Box(c.Key("v2-ssh-popover-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		ZIndex(40).Background(tc.Canvas.Alpha(0))
	if scrim.Clicked() {
		a.ShowSSHPopover = false
		return
	}
	connected, host := a.activeSSHHostStatus()
	ui.Column(c.Key("v2-ssh-popover")).Absolute().Left(theme.RailWidth+8).Bottom(16).ZIndex(41).
		Width(270).Padding(12).Gap(10).Radius(theme.RadiusPopover).
		Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).
		Shadow(0, 12, 32, 0, tc.ShadowMd).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			dotCol := tc.TextMuted
			if connected {
				dotCol = tc.Ok
			}
			ui.Box(c).Size(7, 7).Radius(3.5).Background(dotCol)
			ui.Text(c, "SSH & Remote Hosts").FontSize(12.5).FontWeight(600).TextColor(tc.Text).Grow(1)
			if IconButton(c.Key("sp-cls"), tc, icons.TablerX, 12).Clicked() {
				a.ShowSSHPopover = false
			}
		})
		ui.Column(c).Gap(2).Padding(8, 10).Radius(theme.RadiusCard).Background(tc.PaneSubtle).
			BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
			ui.Text(c, host).FontSize(12).FontWeight(600).Font(theme.FontMono).TextColor(tc.Text).SingleLine()
			st := "Running locally"
			if connected {
				st = "Connected"
			}
			ui.Text(c, st).FontSize(10.5).TextColor(tc.TextMuted)
		})
		ui.Row(c).Gap(6).Children(func() {
			if connected {
				disc := ui.Row(c.Key("sp-disc")).Grow(1).Height(26).Radius(theme.RadiusPill).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.DangerBg).BorderWidth(1).BorderColor(tc.Danger.Alpha(0.35))
				disc.Children(func() {
					ui.Text(c, "Disconnect").FontSize(11).FontWeight(600).TextColor(tc.Danger)
				})
				if disc.Clicked() {
					a.ShowSSHPopover = false
					a.DisconnectSSH()
				}
			}
			mgrBtn := ui.Row(c.Key("sp-mgr")).Grow(1).Height(26).Radius(theme.RadiusPill).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border)
			mgrBtn.Children(func() {
				ui.Text(c, "Manage SSH").FontSize(11).FontWeight(500).TextColor(tc.Text)
			})
			if mgrBtn.Hovered() {
				mgrBtn.Background(tc.Hover)
			}
			if mgrBtn.Clicked() {
				a.ShowSSHPopover = false
				a.OpenSSHModal()
			}
		})
	})
}

// filterSessionsFuzzy filters sessions by query matching title, workspace, or branch.
func filterSessionsFuzzy(sessions []*agent.AgentSession, query string) []*agent.AgentSession {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []*agent.AgentSession
	for _, s := range sessions {
		if s == nil || s.Archived || s.BotID != "" || s.ParentSessionID != "" {
			continue
		}
		if q == "" {
			out = append(out, s)
			continue
		}
		hay := strings.ToLower(s.Title + " " + s.WorkspacePath + " " + s.WorktreeBranch)
		if strings.Contains(hay, q) {
			out = append(out, s)
		}
	}
	return out
}

// renderSessionAgentIcon draws the internal ForgeADE icon or ACP provider icon for sess.
func renderSessionAgentIcon(c *ui.Context, sess *agent.AgentSession, size float32) {
	if sess == nil {
		return
	}
	if sess.AgentType == "internal" || strings.Contains(strings.ToLower(sess.AgentID), "internal") {
		ui.Icon(c, icons.ProviderForgeADE).Width(size).Height(size).Shrink(0)
		return
	}
	lookup := strings.TrimSpace(sess.AgentID + " " + sess.Model)
	if lookup != "" {
		icons.RenderProviderIcon(c, lookup, size)
	}
}

// sessionAgentBadgeLabel returns a short human-readable tag ("Internal", "ACP", or model hint).
func sessionAgentBadgeLabel(sess *agent.AgentSession) string {
	if sess == nil {
		return ""
	}
	if sess.AgentType == "internal" || strings.Contains(strings.ToLower(sess.AgentID), "internal") {
		return "Internal"
	}
	if sess.AgentType == "acp" {
		return "ACP"
	}
	if m := shortModelLabel(sess.Model); m != "" {
		return m
	}
	if sess.AgentID != "" {
		return sess.AgentID
	}
	return ""
}

// renderSessionHistoryFlyout renders the 292px floating SessionHistoryFlyout (⌘H)
// anchored to the right edge of the 56px Adaptive Rail, showing agent/ACP icon +
// project name on every row.
func (a *AppUI) renderSessionHistoryFlyout(c *ui.Context, tc theme.ThemeColors) {
	if !a.ShowSessionHistoryFlyout || a.Agent == nil {
		return
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowSessionHistoryFlyout = false
		return
	}
	scrim := ui.Box(c.Key("v2-session-flyout-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		ZIndex(40).Background(tc.Canvas.Alpha(0))
	if scrim.Clicked() {
		a.ShowSessionHistoryFlyout = false
		return
	}
	filtered := filterSessionsFuzzy(a.Agent.AllSessions(), a.SessionHistoryQuery)
	now := time.Now()
	var active, today, older []*agent.AgentSession
	for _, s := range filtered {
		if s.Status == "running" || s.Status == "working" || s.Status == "streaming" || a.sessionNeedsApproval(s) {
			active = append(active, s)
			continue
		}
		if !s.UpdatedAt.IsZero() && now.Sub(s.UpdatedAt) < 24*time.Hour {
			today = append(today, s)
		} else {
			older = append(older, s)
		}
	}

	ui.Column(c.Key("v2-session-flyout")).Absolute().Left(theme.RailWidth+8).Top(44).Bottom(24).ZIndex(41).
		Width(292).Radius(theme.RadiusPopover).
		Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).
		Shadow(0, 12, 32, 0, tc.ShadowMd).Clip().Children(func() {
		// Search input header (borderless TextInputBase inside clean header row)
		ui.Row(c).Height(40).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
			ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.TextMuted)
			in := ui.TextInputBase(c, &a.SessionHistoryQuery).Placeholder("Search sessions or projects...").Grow(1).AutoFocus()
			if in.Submitted() && len(filtered) > 0 {
				a.setMode(ModeAgent)
				a.AgentViewMode = AgentViewChat
				a.selectAgentSession(filtered[0])
				a.ShowSessionHistoryFlyout = false
			}
			if IconButton(c.Key("fly-close"), tc, icons.TablerX, 12).Clicked() {
				a.ShowSessionHistoryFlyout = false
			}
		})

		renderGroup := func(label string, list []*agent.AgentSession) {
			if len(list) == 0 {
				return
			}
			ui.Text(c, label).FontSize(10).FontWeight(600).LetterSpacing(0.6).TextColor(tc.TextMuted).Padding(8, 10, 4, 10)
			for _, s := range list {
				sess := s
				isAct := a.Agent.ActiveSessionID == sess.ID
				projName := resolveProjectName(sess.WorkspacePath)
				agentTag := sessionAgentBadgeLabel(sess)
				row := ui.Row(c.Key("fly-s-"+sess.ID)).Padding(7, 10).Gap(8).Margin(0, 4).Radius(theme.RadiusPill).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				row.Drag(paneSessionDrag{SessionID: sess.ID, SourcePane: "rail"})
				if isAct {
					row.Background(tc.Active)
				} else if row.Hovered() {
					row.Background(tc.Hover)
				}
				row.Children(func() {
					dot := tc.TextMuted.Alpha(0.5)
					if a.sessionNeedsApproval(sess) {
						dot = tc.Warn
					} else if sess.Status == "running" || sess.Status == "working" || sess.Status == "streaming" {
						dot = tc.Running
					} else if sess.Status == "error" || sess.Status == "failed" {
						dot = tc.Danger
					}
					ui.Box(c).Size(6, 6).Radius(3).Background(dot).Shrink(0)
					renderSessionAgentIcon(c, sess, 13)
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, sess.Title).FontSize(12).FontWeight(500).TextColor(tc.Text).SingleLine()
						meta := projName
						if agentTag != "" {
							if meta != "" {
								meta += " · " + agentTag
							} else {
								meta = agentTag
							}
						}
						if sess.WorktreeBranch != "" {
							meta += " · " + sess.WorktreeBranch
						}
						if meta != "" {
							ui.Text(c, meta).FontSize(10).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine()
						}
					})
				})
				if row.Clicked() {
					a.setMode(ModeAgent)
					a.AgentViewMode = AgentViewChat
					a.selectAgentSession(sess)
					a.ShowSessionHistoryFlyout = false
				}
				row.ContextMenu(func(m *ui.Menu) {
					if m.Item("Open in Split Pane").Chosen() {
						a.setMode(ModeAgent)
						a.AgentViewMode = AgentViewChat
						a.AgentSplitSessionID = sess.ID
						a.ShowSessionHistoryFlyout = false
					}
				})
			}
		}

		ui.Scroll(c.Key("fly-scroll")).Grow(1).Padding(0, 0, 8, 0).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				if len(filtered) == 0 {
					ui.Text(c, "No matching sessions").FontSize(12).TextColor(tc.TextMuted).Padding(16, 12)
					return
				}
				renderGroup("ACTIVE", active)
				renderGroup("TODAY", today)
				renderGroup("HISTORY", older)
			})
		})
	})
}
