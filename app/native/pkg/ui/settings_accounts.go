package ui

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Haslab-dev/RakitKode/llm"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/accounts"
	"github.com/hasdev/forge-ade/core/quota"
)

const (
	zaiGlobalURL = "https://api.z.ai/api/coding/paas/v4"
	zaiChinaURL  = "https://open.bigmodel.cn/api/coding/paas/v4"
)

func (a *AppUI) renderSettingsTabAccounts(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	// Top Header + Refresh All action
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "Accounts & Quota").FontSize(17).FontWeight(700).TextColor(tc.Text)
			ui.Text(c, "Connected logins, Z.AI Coding Plan API keys, and live quota limits.").
				FontSize(11.5).TextColor(tc.TextMuted)
		})
		if a.Engine != nil && a.Engine.AccountsMgr != nil {
			refBtn := ui.Row(c.Key("acc-refresh-all-quotas")).Height(28).Padding(0, 10).Radius(6).Gap(5).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			refBtn.Children(func() {
				ui.Icon(c, icons.TablerRefresh).Width(12).Height(12).TextColor(tc.Accent)
				ui.Text(c, "Refresh All").FontSize(11.5).FontWeight(500).TextColor(tc.Text).NoWrap()
			})
			if refBtn.Hovered() {
				refBtn.Background(tc.SurfaceRaised)
			}
			if refBtn.Clicked() && (sm == nil || !sm.IsRefreshingQuota) {
				a.refreshAllAntigravityAccountsAsync()
				a.refreshAllGLMQuotasAsync()
				a.refreshAllGrokQuotasAsync()
				c.AddToast(ui.Toast{Title: "Refreshing Quotas", Description: "Syncing Antigravity, Z.AI, and Grok Build quotas…", Type: "info"})
			}
		}
	})

	if a.Engine == nil || a.Engine.AccountsMgr == nil {
		ui.Text(c, "Accounts manager unavailable").FontSize(12).TextColor(tc.TextMuted)
		return
	}
	mgr := a.Engine.AccountsMgr

	allAccs := mgr.List("")
	var agySaved []*quota.AntigravityAccount
	if sm != nil {
		if agyMgr := sm.AntigravityAccountMgr(); agyMgr != nil {
			agySaved = agyMgr.Accounts()
		}
	}
	var glmProfs []llm.ProviderProfile
	if sm != nil {
		for _, prof := range settings.CopyProfiles(sm.GetProfiles()) {
			if quota.IsGLMProvider(prof.ID, prof.Name, prof.BaseURL) && strings.TrimSpace(prof.APIKey) != "" {
				glmProfs = append(glmProfs, prof)
			}
		}
	}
	zaiAccCount := len(mgr.List(accounts.ProviderZAI)) + len(glmProfs)

	signedCount := 0
	totalCount := 0
	limitedCount := 0
	for _, ac := range allAccs {
		if ac.ID == "default-antigravity" && len(agySaved) > 0 {
			continue
		}
		totalCount++
		if ac.SignedIn {
			signedCount++
		}
		if ac.Limited {
			limitedCount++
		}
	}
	for _, agyAcc := range agySaved {
		if agyAcc == nil {
			continue
		}
		totalCount++
		if agyAcc.Status != "expired" && agyAcc.Status != "forbidden" {
			signedCount++
		}
	}
	totalCount += len(glmProfs)
	signedCount += len(glmProfs)

	// Minimalist 1-row KPI Strip with hairline dividers
	ui.Row(c.Key("acc-kpi-strip")).FillWidth().Padding(10, 14).Radius(10).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
		AlignItems(ui.Center).Children(func() {
		kpiCell := func(key, label, val string, col ui.Color) {
			ui.Column(c.Key("acc-kpi-" + key)).Grow(1).Gap(2).Children(func() {
				ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(tc.TextMuted)
				ui.Text(c, val).FontSize(13).FontWeight(700).TextColor(col)
			})
		}
		kpiCell("conn", "Connected", fmt.Sprintf("%d / %d accounts", signedCount, totalCount), tc.Text)
		ui.Box(c).Size(1, 24).Background(tc.Border).Margin(0, 14, 0, 0)
		kpiCell("zai", "Z.AI Coding Plan", fmt.Sprintf("%d configured", zaiAccCount), tc.Accent)
		ui.Box(c).Size(1, 24).Background(tc.Border).Margin(0, 14, 0, 0)
		statTxt := "All Healthy"
		statCol := tc.Success
		if limitedCount > 0 {
			statTxt = fmt.Sprintf("%d Limited", limitedCount)
			statCol = tc.Warning
		}
		kpiCell("stat", "Quota Health", statTxt, statCol)
	})

	groups := []struct {
		provider string
		iconID   string
		title    string
		subtitle string
	}{
		{accounts.ProviderAntigravity, "antigravity", "Antigravity", "Google & Gemini Enterprise (GEMINI_HOME)"},
		{accounts.ProviderZAI, "zai", "Zhipu / Z.AI Coding Plan", "API key plans with 5h & weekly quota"},
		{accounts.ProviderClaude, "claude", "Claude Code", "Anthropic subscriptions (CLAUDE_CONFIG_DIR)"},
		{accounts.ProviderCodex, "codex", "Codex", "ChatGPT logins (CODEX_HOME)"},
		{accounts.ProviderGrok, "grok", "Grok Build", "Grok Build CLI logins & quota (GROK_HOME)"},
	}

	curProj := ""
	if a.Workspace != nil {
		curProj = a.Workspace.RootDir
	}

	for _, g := range groups {
		grp := g
		list := mgr.List(grp.provider)
		defID := mgr.DefaultID(grp.provider)
		projAccID := mgr.ProjectAccountID(curProj, grp.provider)

		badgeCount := len(list)
		if grp.provider == accounts.ProviderAntigravity && len(agySaved) > 0 {
			badgeCount = len(agySaved)
			for _, ac := range list {
				if !ac.IsDefault {
					badgeCount++
				}
			}
		} else if grp.provider == accounts.ProviderZAI {
			badgeCount += len(glmProfs)
		}

		ui.Column(c.Key("acc-grp-" + grp.provider)).FillWidth().Radius(10).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
			// Group Header
			ui.Row(c).FillWidth().Padding(11, 14).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
				if grp.provider == accounts.ProviderZAI {
					ui.Icon(c, icons.TablerCpu).Width(15).Height(15).TextColor(tc.Accent)
				} else {
					icons.RenderProviderIcon(c, grp.iconID, 15)
				}
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, grp.title).FontSize(13).FontWeight(600).TextColor(tc.Text)
						ui.Text(c, fmt.Sprintf("(%d)", badgeCount)).FontSize(11).TextColor(tc.TextMuted)
					})
					ui.Text(c, grp.subtitle).FontSize(10.5).TextColor(tc.TextMuted)
				})

				if curProj != "" && len(list) > 0 {
					projLbl := "Project: Default"
					if projAccID != "" {
						if pa, ok := mgr.Get(projAccID); ok {
							projLbl = "Project: " + pa.Name
						}
					}
					projBtn := ui.Row(c.Key("acc-proj-"+grp.provider)).Height(24).Padding(0, 8).Radius(6).
						BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					projBtn.Children(func() {
						ui.Text(c, projLbl).FontSize(10.5).TextColor(tc.TextMuted)
					})
					projBtn.Menu(func(m *ui.Menu) {
						if m.Item("Follow default").Chosen() {
							mgr.SetProjectAccount(curProj, grp.provider, "")
						}
						m.Separator()
						for _, acc := range list {
							ac := acc
							if m.Item(ac.Name).Chosen() {
								mgr.SetProjectAccount(curProj, grp.provider, ac.ID)
							}
						}
					})
				}

				addBtn := ui.Row(c.Key("acc-add-"+grp.provider)).Height(24).Padding(0, 9).Radius(6).Gap(4).
					Background(tc.Accent.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35)).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				addBtn.Children(func() {
					ui.Icon(c, icons.TablerPlus).Width(11).Height(11).TextColor(tc.Accent)
					ui.Text(c, "Add").FontSize(11).FontWeight(600).TextColor(tc.Accent)
				})
				if addBtn.Hovered() {
					addBtn.Background(tc.Accent.Alpha(0.22))
				}
				if addBtn.Clicked() {
					a.AccountAddProvider = grp.provider
					a.AccountAddName = ""
					a.AccountAddAPIKey = ""
					a.AccountAddBaseURL = ""
					switch grp.provider {
					case accounts.ProviderAntigravity:
						a.AccountAddMethod = "google"
					case accounts.ProviderZAI:
						a.AccountAddMethod = "zai_global"
						a.AccountAddBaseURL = zaiGlobalURL
					case accounts.ProviderClaude:
						a.AccountAddMethod = "claude_oauth"
					case accounts.ProviderCodex:
						a.AccountAddMethod = "chatgpt"
					case accounts.ProviderGrok:
						a.AccountAddMethod = "grok_oauth"
					}
					a.AccountAddOpen = true
				}
			})

			rowIdx := 0
			addDivider := func() {
				if rowIdx > 0 {
					ui.Box(c).FillWidth().Height(1).Background(tc.BorderSubtle)
				}
				rowIdx++
			}

			// 1. Saved Antigravity OAuth/CLI profiles (AntigravityAccountMgr)
			if grp.provider == accounts.ProviderAntigravity && len(agySaved) > 0 {
				for _, agyAcc := range agySaved {
					if agyAcc == nil {
						continue
					}
					addDivider()
					a.renderMinimalAgyRow(c, tc, sm, agyAcc)
				}
			}

			// 2. AccountsMgr rows
			for _, acc := range list {
				if grp.provider == accounts.ProviderAntigravity && acc.IsDefault && len(agySaved) > 0 {
					continue
				}
				addDivider()
				ac := acc
				isDef := ac.ID == defID
				a.renderMinimalAccountRow(c, tc, sm, mgr, grp.provider, ac, isDef)
			}

			// 3. Configured GLM Coding Plan profiles from Providers & Models
			if grp.provider == accounts.ProviderZAI {
				for _, prof := range glmProfs {
					addDivider()
					a.renderMinimalGLMProfileRow(c, tc, sm, prof)
				}
				if len(list) == 0 && len(glmProfs) == 0 {
					ui.Row(c).Padding(14, 14).Children(func() {
						ui.Text(c, "No Z.AI / BigModel Coding Plan accounts yet. Click + Add to connect via API key.").
							FontSize(11).TextColor(tc.TextMuted)
					})
				}
			}

			// 4. Switch automatically footer toggle (when 2+ accounts exist)
			if len(list) >= 2 {
				autoOn := mgr.AutoSwitchEnabled(grp.provider)
				ui.Row(c).Padding(9, 14).Gap(8).AlignItems(ui.Center).
					BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
					ui.Text(c, "Auto-switch on limit").FontSize(11).FontWeight(500).TextColor(tc.TextMuted).Grow(1)
					togLbl := "Off"
					togBg := tc.Canvas
					togCol := tc.TextMuted
					if autoOn {
						togLbl = "On"
						togBg = tc.Warning.Alpha(0.16)
						togCol = tc.Warning
					}
					togBtn := ui.Row(c.Key("acc-auto-"+grp.provider)).Height(22).Padding(0, 9).Radius(5).
						Background(togBg).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					togBtn.Children(func() {
						ui.Text(c, togLbl).FontSize(10).FontWeight(600).TextColor(togCol)
					})
					if togBtn.Clicked() {
						if autoOn {
							mgr.SetAutoSwitch(grp.provider, false)
						} else {
							a.AccountAutoSwitchWarnProvider = grp.provider
						}
					}
				})
			}
		})
	}

	a.renderAccountModals(c, tc, mgr)
}

func (a *AppUI) renderMinimalAgyRow(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, acc *quota.AntigravityAccount) {
	ui.Column(c.Key("min-agy-"+acc.ID)).Padding(11, 14).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			dotCol := tc.Success
			if acc.Status == "expired" || acc.Status == "forbidden" {
				dotCol = tc.Error
			} else if sm.RefreshingAccountID == acc.ID {
				dotCol = tc.Warning
			}
			ui.Box(c).Size(7, 7).Radius(4).Background(dotCol).Shrink(0)

			ui.Text(c, acc.Email).FontSize(12.5).FontWeight(600).TextColor(tc.Text).SingleLine()

			var meta []string
			if tier := strings.ToUpper(strings.TrimSpace(acc.Tier)); tier != "" && tier != "FREE" {
				meta = append(meta, tier)
			}
			if acc.Label != "" {
				meta = append(meta, acc.Label)
			}
			if acc.LastUpdated > 0 {
				meta = append(meta, formatLastUpdated(acc.LastUpdated))
			}
			if len(meta) > 0 {
				ui.Text(c, strings.Join(meta, " · ")).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
			}
			if acc.IsActive {
				Badge(c, tc, "Active", tc.Accent)
			}
			ui.Box(c).Grow(1)

			if !acc.IsActive {
				switching := sm != nil && sm.IsRefreshingQuota
				swBtn := ui.Row(c.Key("agy-sw-"+acc.ID)).Height(24).Padding(0, 8).Radius(5).
					Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				swBtn.Children(func() {
					lbl := "Switch"
					if switching {
						lbl = "…"
					}
					ui.Text(c, lbl).FontSize(10.5).FontWeight(500).TextColor(tc.Text)
				})
				if swBtn.Clicked() && !switching {
					a.switchAntigravityAccountAsync(acc.ID)
				}
			} else {
				refBtn := ui.Row(c.Key("agy-ref-"+acc.ID)).Height(24).Padding(0, 8).Radius(5).Gap(4).
					Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				refBtn.Children(func() {
					ui.Icon(c, icons.TablerRefresh).Width(11).Height(11).TextColor(tc.Accent)
					lbl := "Check"
					if sm.RefreshingAccountID == acc.ID || sm.IsRefreshingQuota {
						lbl = "…"
					}
					ui.Text(c, lbl).FontSize(10.5).FontWeight(500).TextColor(tc.Text)
				})
				if refBtn.Clicked() && sm.RefreshingAccountID != acc.ID && !sm.IsRefreshingQuota {
					a.refreshSingleAntigravityAccountAsync(acc.ID)
				}
			}

			moreBtn := ui.Row(c.Key("agy-more-"+acc.ID)).Size(24, 24).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			moreBtn.Children(func() {
				ui.Text(c, "⋯").FontSize(13).FontWeight(700).TextColor(tc.TextMuted)
			})
			if moreBtn.Hovered() {
				moreBtn.Background(tc.ToolbarControlHover)
			}
			moreBtn.Menu(func(m *ui.Menu) {
				if !acc.IsActive {
					if m.Item("Switch to this account").Chosen() {
						a.switchAntigravityAccountAsync(acc.ID)
					}
				} else {
					if m.Item("Refresh Quota").Chosen() {
						a.refreshSingleAntigravityAccountAsync(acc.ID)
					}
				}
				m.Separator()
				if m.Item("Remove").Danger().Chosen() {
					a.removeAntigravityAccount(acc.ID)
				}
			})
		})

		if q := acc.Quota; q != nil && q.QuotaKnown {
			bars := []accounts.UsageBar{
				{Label: "Gemini 5h", RemainingPct: q.Gemini5hPercent, ResetText: q.Gemini5hReset},
				{Label: "Gemini Weekly", RemainingPct: q.GeminiWeeklyPercent, ResetText: q.GeminiWeeklyReset},
			}
			if q.Claude5hPercent > 0 || q.ClaudeWeeklyPercent > 0 {
				bars = append(bars, accounts.UsageBar{
					Label: "Claude Weekly", RemainingPct: q.ClaudeWeeklyPercent, ResetText: q.ClaudeWeeklyReset,
				})
			}
			renderMinimalQuotaGridAt(c, tc, acc.ID, bars, acc.LastUpdated)
		}
		if acc.StatusMessage != "" {
			ui.Text(c, acc.StatusMessage).FontSize(10.5).TextColor(tc.Warning)
		}
	})
}

func (a *AppUI) renderMinimalAccountRow(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, mgr *accounts.Manager, provider string, ac accounts.Account, isDef bool) {
	ui.Column(c.Key("acc-row-"+ac.ID)).Padding(11, 14).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			dotCol := tc.TextMuted.Alpha(0.4)
			if ac.Limited {
				dotCol = tc.Error
			} else if ac.SignedIn {
				dotCol = tc.Success
			}
			ui.Box(c).Size(7, 7).Radius(4).Background(dotCol).Shrink(0)

			ui.Text(c, ac.Name).FontSize(12.5).FontWeight(600).TextColor(tc.Text).SingleLine()

			var meta []string
			if ac.Plan != "" {
				meta = append(meta, ac.Plan)
			}
			if ac.AuthMethod == "api_key" && ac.APIKey != "" {
				meta = append(meta, maskAccountAPIKey(ac.APIKey))
			}
			if !ac.SignedIn {
				meta = append(meta, "Signed out")
			}
			if len(meta) > 0 {
				ui.Text(c, strings.Join(meta, " · ")).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
			}
			if isDef {
				Badge(c, tc, "Default", tc.Accent)
			}
			if ac.Limited {
				Badge(c, tc, "Limited", tc.Error)
			}
			ui.Box(c).Grow(1)

			if (provider == accounts.ProviderAntigravity || provider == accounts.ProviderZAI || provider == accounts.ProviderGrok) && ac.SignedIn {
				checking := a.AccountQuotaCheckingID == ac.ID || (sm != nil && sm.GLMQuotaRefreshingID == ac.ID)
				chkBtn := ui.Row(c.Key("acc-chk-"+ac.ID)).Height(24).Padding(0, 8).Radius(5).Gap(4).
					Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				chkBtn.Children(func() {
					ui.Icon(c, icons.TablerRefresh).Width(11).Height(11).TextColor(tc.Accent)
					lbl := "Check"
					if checking {
						lbl = "…"
					}
					ui.Text(c, lbl).FontSize(10.5).FontWeight(500).TextColor(tc.Text)
				})
				if chkBtn.Clicked() && !checking {
					if provider == accounts.ProviderZAI {
						a.refreshZAIQuotaAsync(mgr, ac, true)
					} else if provider == accounts.ProviderGrok {
						a.refreshGrokQuotaAsync(mgr, ac, true)
					} else {
						a.refreshAllAntigravityAccountsAsync()
					}
				}
			}

			moreBtn := ui.Row(c.Key("acc-more-"+ac.ID)).Size(24, 24).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			moreBtn.Children(func() {
				ui.Text(c, "⋯").FontSize(13).FontWeight(700).TextColor(tc.TextMuted)
			})
			if moreBtn.Hovered() {
				moreBtn.Background(tc.ToolbarControlHover)
			}
			moreBtn.Menu(func(m *ui.Menu) {
				if !isDef && ac.SignedIn {
					if m.Item("Make default").Chosen() {
						_ = mgr.SetDefault(provider, ac.ID)
					}
				}
				if ac.AuthMethod == "api_key" {
					if m.Item("Update API Key").Chosen() {
						a.AccountEditCredsID = ac.ID
						a.AccountEditCredsName = ac.Name
						a.AccountEditCredsBaseURL = ac.BaseURL
						a.AccountEditCredsAPIKey = ac.APIKey
						a.AccountEditCredsOpen = true
					}
				} else {
					signLbl := "Sign in"
					if ac.SignedIn {
						signLbl = "Sign in again"
					}
					if m.Item(signLbl).Chosen() {
						a.launchAccountSignIn(mgr, ac)
					}
				}
				if m.Item("Rename").Chosen() {
					a.AccountRenameID = ac.ID
					a.AccountRenameName = ac.Name
					a.AccountRenameOpen = true
				}
				if !ac.IsDefault {
					m.Separator()
					if m.Item("Remove").Danger().Chosen() {
						_ = mgr.Remove(ac.ID)
					}
				}
			})
		})

		if len(ac.UsageBars) > 0 {
			renderMinimalQuotaGrid(c, tc, ac.ID, ac.UsageBars)
		} else if ac.UsageMessage != "" {
			ui.Text(c, ac.UsageMessage).FontSize(10.5).TextColor(tc.TextMuted)
		}
	})
}

func (a *AppUI) renderMinimalGLMProfileRow(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, prof llm.ProviderProfile) {
	var data *quota.GLMQuotaResult
	if sm.GLMQuotas != nil {
		data = sm.GLMQuotas[prof.ID]
	}
	loading := sm.GLMQuotaRefreshingID == prof.ID

	ui.Column(c.Key("min-glm-"+prof.ID)).Padding(11, 14).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			dotCol := tc.TextMuted.Alpha(0.4)
			if loading {
				dotCol = tc.Warning
			} else if data != nil && data.UpstreamOK {
				dotCol = tc.Success
			} else if data != nil {
				dotCol = tc.Error
			}
			ui.Box(c).Size(7, 7).Radius(4).Background(dotCol).Shrink(0)
			ui.Text(c, prof.Name).FontSize(12.5).FontWeight(600).TextColor(tc.Text).SingleLine()
			ui.Text(c, "Providers & Models · "+maskAccountAPIKey(prof.APIKey)).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
			ui.Box(c).Grow(1)

			refBtn := ui.Row(c.Key("min-glm-ref-"+prof.ID)).Height(24).Padding(0, 8).Radius(5).Gap(4).
				Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			refBtn.Children(func() {
				ui.Icon(c, icons.TablerRefresh).Width(11).Height(11).TextColor(tc.Accent)
				lbl := "Check"
				if loading {
					lbl = "…"
				}
				ui.Text(c, lbl).FontSize(10.5).FontWeight(500).TextColor(tc.Text)
			})
			if refBtn.Clicked() && !loading {
				a.refreshGLMQuotaAsync(prof)
			}
		})

		if data != nil && data.UpstreamOK && len(data.Limits) > 0 {
			now := time.Now()
			var bars []accounts.UsageBar
			for idx, item := range data.Limits {
				bars = append(bars, accounts.UsageBar{
					Label:     quota.FormatGLMLimitLabel(item, idx),
					UsedPct:   item.Percentage,
					ResetText: quota.FormatGLMResetCountdown(item.NextResetTime, now),
				})
			}
			renderMinimalQuotaGrid(c, tc, "glm-"+prof.ID, bars)
		} else if data != nil && data.UpstreamError != "" {
			ui.Text(c, data.UpstreamError).FontSize(10.5).TextColor(tc.Warning)
		}
	})
}

func renderMinimalQuotaGrid(c *ui.Context, tc theme.ThemeColors, prefix string, bars []accounts.UsageBar) {
	renderMinimalQuotaGridAt(c, tc, prefix, bars, 0)
}

func renderMinimalQuotaGridAt(c *ui.Context, tc theme.ThemeColors, prefix string, bars []accounts.UsageBar, lastUpdatedUnix int64) {
	if len(bars) == 0 {
		return
	}
	now := time.Now()
	ui.Row(c.Key("qgrid-" + prefix)).FillWidth().Gap(10).Children(func() {
		for idx, b := range bars {
			renderMinimalMeterCellAt(c, tc, fmt.Sprintf("%s-%d", prefix, idx), b, lastUpdatedUnix, now)
		}
	})
}

// parseQuotaResetDuration extracts a duration from strings like
// "Refreshes in 2h 3m", "Refreshes in 5d 11h", "resets in 6d 19h", or "45m".
func parseQuotaResetDuration(raw string) (time.Duration, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || strings.Contains(s, "available") || strings.Contains(s, "ready") || strings.Contains(s, "refreshed") {
		return 0, false
	}
	var total time.Duration
	found := false
	for i := 0; i < len(s); {
		if s[i] < '0' || s[i] > '9' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		val, err := strconv.Atoi(s[i:j])
		if err != nil {
			i = j
			continue
		}
		k := j
		for k < len(s) && s[k] == ' ' {
			k++
		}
		if k < len(s) {
			switch s[k] {
			case 'd':
				total += time.Duration(val) * 24 * time.Hour
				found = true
			case 'h':
				total += time.Duration(val) * time.Hour
				found = true
			case 'm':
				total += time.Duration(val) * time.Minute
				found = true
			case 's':
				total += time.Duration(val) * time.Second
				found = true
			}
		}
		i = j
	}
	return total, found
}

// formatLiveQuotaCountdown renders days+hours for weekly windows and hours+minutes for shorter windows.
func formatLiveQuotaCountdown(d time.Duration) string {
	if d <= 0 {
		return "0m"
	}
	totalMin := int(d.Minutes())
	days := totalMin / (24 * 60)
	remMin := totalMin % (24 * 60)
	hours := remMin / 60
	mins := remMin % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	if mins < 1 {
		return "<1m"
	}
	return fmt.Sprintf("%dm", mins)
}

// liveQuotaResetText keeps reset countdowns ticking relative to when the quota
// snapshot was last fetched, so inactive switched-away accounts show accurate
// remaining time and highlight windows that have already reset.
func liveQuotaResetText(rawReset string, lastUpdatedUnix int64, now time.Time) (display string, elapsed bool) {
	rst := strings.TrimSpace(rawReset)
	if rst == "" {
		return "", false
	}
	if lastUpdatedUnix <= 0 {
		return rst, false
	}
	dur, ok := parseQuotaResetDuration(rst)
	if !ok {
		return rst, false
	}
	remaining := time.Unix(lastUpdatedUnix, 0).Add(dur).Sub(now)
	if remaining <= 0 {
		return "Window reset · Ready to check", true
	}
	return "Refreshes in " + formatLiveQuotaCountdown(remaining), false
}

func renderMinimalMeterCell(c *ui.Context, tc theme.ThemeColors, key string, b accounts.UsageBar) {
	renderMinimalMeterCellAt(c, tc, key, b, 0, time.Now())
}

func renderMinimalMeterCellAt(c *ui.Context, tc theme.ThemeColors, key string, b accounts.UsageBar, lastUpdatedUnix int64, now time.Time) {
	rstDisplay, rstElapsed := liveQuotaResetText(b.ResetText, lastUpdatedUnix, now)
	fillPct := b.UsedPct
	col := tc.Accent
	pctLabel := ""
	if rstElapsed {
		fillPct = 100
		col = tc.Success
		pctLabel = "Ready"
	} else if b.RemainingPct > 0 || (b.UsedPct == 0 && strings.Contains(strings.ToLower(b.Label), "remaining")) {
		fillPct = b.RemainingPct
		if fillPct <= 10 {
			col = tc.Error
		} else if fillPct <= 25 {
			col = tc.Warning
		} else {
			col = tc.Success
		}
		pctLabel = fmt.Sprintf("%.0f%% left", fillPct)
	} else {
		if fillPct >= 100 {
			col = tc.Error
		} else if fillPct >= 80 {
			col = tc.Warning
		} else {
			col = tc.Accent
		}
		pctLabel = fmt.Sprintf("%.0f%% used", fillPct)
	}
	if fillPct < 0 {
		fillPct = 0
	}
	if fillPct > 100 {
		fillPct = 100
	}

	ui.Column(c.Key("qcell-"+key)).Grow(1).MinWidth(0).Padding(8, 10).Radius(7).Gap(4).
		Background(tc.Canvas.Alpha(0.5)).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, b.Label).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).Grow(1).SingleLine()
			ui.Text(c, pctLabel).FontSize(10.5).FontWeight(700).Font(theme.FontMono).TextColor(col).Shrink(0)
		})
		ui.Box(c).FillWidth().Height(4).Radius(2).Background(tc.SurfaceRaised).Children(func() {
			if fillPct > 0 {
				ui.Box(c).FillHeight().WidthPercent(float32(fillPct)).Radius(2).Background(col)
			}
		})
		if rstDisplay != "" {
			rst := rstDisplay
			low := strings.ToLower(rst)
			if !rstElapsed && !strings.HasPrefix(low, "refresh") && !strings.HasPrefix(low, "reset") {
				rst = "Resets " + rst
			}
			txtCol := tc.TextMuted
			if rstElapsed {
				txtCol = tc.Success
			}
			ui.Text(c, rst).FontSize(9.5).TextColor(txtCol).SingleLine()
		}
	})
}

func maskAccountAPIKey(key string) string {
	k := strings.TrimSpace(key)
	if len(k) <= 8 {
		return "••••"
	}
	return k[:4] + "••••" + k[len(k)-4:]
}

func (a *AppUI) refreshZAIQuotaAsync(mgr *accounts.Manager, acc accounts.Account, showToast bool) {
	sm := a.Settings
	if sm != nil {
		sm.GLMQuotaRefreshingID = acc.ID
	}
	a.AccountQuotaCheckingID = acc.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		res := quota.FetchGLMQuota(ctx, acc.ID, acc.Name, acc.BaseURL, acc.APIKey)
		now := time.Now()
		var bars []accounts.UsageBar
		msg := ""
		if res.UpstreamOK {
			for idx, lim := range res.Limits {
				bars = append(bars, accounts.UsageBar{
					Label:     quota.FormatGLMLimitLabel(lim, idx),
					UsedPct:   lim.Percentage,
					ResetText: quota.FormatGLMResetCountdown(lim.NextResetTime, now),
					CheckedAt: now,
				})
			}
			msg = fmt.Sprintf("Synced at %s", now.Format("15:04"))
		} else {
			msg = "Quota check failed: " + res.UpstreamError
		}
		mgr.SetUsage(acc.ID, acc.Plan, msg, bars)
		a.runOnUI(func() {
			if sm != nil {
				if sm.GLMQuotas == nil {
					sm.GLMQuotas = make(map[string]*quota.GLMQuotaResult)
				}
				sm.GLMQuotas[acc.ID] = res
				if sm.GLMQuotaRefreshingID == acc.ID {
					sm.GLMQuotaRefreshingID = ""
				}
			}
			if a.AccountQuotaCheckingID == acc.ID {
				a.AccountQuotaCheckingID = ""
			}
			if showToast {
				if res.UpstreamOK {
					a.queueToast(ui.Toast{Title: "Z.AI Quota Updated", Description: acc.Name, Type: "success"})
				} else {
					a.queueToast(ui.Toast{Title: "Z.AI Quota Error", Description: res.UpstreamError, Type: "error"})
				}
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) checkAccountUsage(mgr *accounts.Manager, acc accounts.Account) {
	if acc.Provider == accounts.ProviderAntigravity {
		a.refreshAllAntigravityAccountsAsync()
		return
	}
	if acc.Provider == accounts.ProviderGrok {
		a.refreshGrokQuotaAsync(mgr, acc, true)
		return
	}
	a.AccountQuotaCheckingID = acc.ID
	go func() {
		mgr.SetUsage(acc.ID, acc.Plan, fmt.Sprintf("Checked at %s — live quota unavailable", time.Now().Format("15:04")), nil)
		a.runOnUI(func() {
			if a.AccountQuotaCheckingID == acc.ID {
				a.AccountQuotaCheckingID = ""
			}
			a.queueToast(ui.Toast{Title: "Usage Checked", Description: acc.Name, Type: "info"})
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) refreshGrokQuotaAsync(mgr *accounts.Manager, acc accounts.Account, showToast bool) {
	a.AccountQuotaCheckingID = acc.ID
	a.goSafe("grok-quota-check", func() {
		ctx, cancel := context.WithTimeout(a.lifecycleContext(), 15*time.Second)
		defer cancel()
		env := mgr.EnvForAccount(acc.Provider, acc.ID)
		acct, acctErr := quota.FetchGrokAccount(ctx, env)
		res := quota.FetchGrokQuota(ctx, env)
		now := time.Now()
		signedIn := acc.SignedIn
		plan := acc.Plan
		if acctErr == nil {
			signedIn = acct.IsAuthenticated
		}
		if res.Plan != "" {
			plan = res.Plan
		}
		var bars []accounts.UsageBar
		msg := ""
		if res.UpstreamOK {
			label := "Weekly Limit"
			if strings.EqualFold(res.Period, "monthly") {
				label = "Monthly Limit"
			} else if strings.EqualFold(res.Period, "daily") {
				label = "Daily Limit"
			}
			bars = append(bars, accounts.UsageBar{
				Label:        label,
				UsedPct:      res.UsedPercent,
				RemainingPct: res.RemainingPercent,
				ResetText:    quota.FormatGrokResetCountdown(res.ResetsAt, now),
				CheckedAt:    now,
			})
			msg = fmt.Sprintf("Synced at %s", now.Format("15:04"))
			if res.PayAsYouGoMode != "" && res.PayAsYouGoMode != "disabled" {
				msg += fmt.Sprintf(" · PAYG %s ($%.2f)", res.PayAsYouGoMode, float64(res.PayAsYouGoUsedCents)/100.0)
			}
		} else {
			msg = "Quota check failed: " + res.UpstreamError
		}
		_ = mgr.SetSignedIn(acc.ID, signedIn, plan)
		mgr.SetUsage(acc.ID, plan, msg, bars)
		a.runOnUI(func() {
			if a.AccountQuotaCheckingID == acc.ID {
				a.AccountQuotaCheckingID = ""
			}
			if showToast {
				if res.UpstreamOK {
					a.queueToast(ui.Toast{Title: "Grok Quota Updated", Description: fmt.Sprintf("%s · %.0f%% used", plan, res.UsedPercent), Type: "success"})
				} else {
					a.queueToast(ui.Toast{Title: "Grok Quota Error", Description: res.UpstreamError, Type: "error"})
				}
			}
			a.invalidateUI()
		})
	})
}

func (a *AppUI) launchAccountSignIn(mgr *accounts.Manager, acc accounts.Account) {
	go func() {
		var cmd *exec.Cmd
		switch acc.Provider {
		case accounts.ProviderClaude:
			cmd = exec.Command("claude", "auth", "login")
		case accounts.ProviderCodex:
			if acc.AuthMethod == "device_code" {
				cmd = exec.Command("codex", "login", "--device-auth")
			} else {
				cmd = exec.Command("codex", "login")
			}
		case accounts.ProviderGrok:
			cmd = exec.Command("grok", "login")
		case accounts.ProviderAntigravity:
			cmd = exec.Command("agy", "auth", "login")
		}
		var runErr error
		if cmd != nil {
			envMap := mgr.EnvForAccount(acc.Provider, acc.ID)
			if len(envMap) > 0 {
				cmd.Env = append(cmd.Environ(), func() []string {
					var extra []string
					for k, v := range envMap {
						extra = append(extra, k+"="+v)
					}
					return extra
				}()...)
			}
			runErr = cmd.Run()
		}
		if runErr != nil {
			a.runOnUI(func() {
				a.queueToast(ui.Toast{Title: "Sign-in Failed", Description: fmt.Sprintf("%s: %v", acc.Name, runErr), Type: "error"})
				a.invalidateUI()
			})
			return
		}
		_ = mgr.SetSignedIn(acc.ID, true, acc.Plan)
		if acc.Provider == accounts.ProviderAntigravity && a.Settings != nil {
			if agyMgr := a.Settings.AntigravityAccountMgr(); agyMgr != nil {
				_, _ = agyMgr.ImportLocalAccount()
			}
		}
		a.runOnUI(func() {
			if acc.Provider == accounts.ProviderAntigravity {
				a.agyModelsFetched = false
				a.lastAgyModelsFetchAttempt = time.Time{}
				a.syncAntigravityModelsToACP()
				a.ensureAgyModelsFetchedAsync()
				a.refreshQuotaForceAsync()
			}
			a.queueToast(ui.Toast{Title: "Account Signed In", Description: acc.Name, Type: "success"})
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) renderAccountModals(c *ui.Context, tc theme.ThemeColors, mgr *accounts.Manager) {
	if a.AccountAddOpen {
		a.modal(c, &a.AccountAddOpen, func() {
			modalTitle := "Add " + strings.Title(a.AccountAddProvider) + " Account"
			if a.AccountAddProvider == accounts.ProviderZAI {
				modalTitle = "Add Zhipu / Z.AI Coding Plan Account"
			}
			ui.Column(c.Key("acc-add-modal")).Width(440).Radius(12).Background(modalOpaqueSurface(tc)).
				BorderWidth(1).BorderColor(tc.Border).Padding(16).Gap(10).Children(func() {
				ui.Text(c, modalTitle).FontSize(13.5).FontWeight(600).TextColor(tc.Text)
				if a.AccountAddProvider == accounts.ProviderZAI {
					ui.Text(c, "Connect your Z.AI or BigModel Coding Plan using an API key for live 5h & weekly quota monitoring.").
						FontSize(11).TextColor(tc.TextMuted)
				} else {
					ui.Text(c, "Short name (never shows email address)").FontSize(11).TextColor(tc.TextMuted)
				}
				ui.TextInput(c, &a.AccountAddName).Placeholder("e.g. Work, Personal").FillWidth().AutoFocus()

				if a.AccountAddProvider == accounts.ProviderZAI {
					ui.Text(c, "Endpoint Region").FontSize(11).FontWeight(600).TextColor(tc.Text)
					ui.Row(c).Gap(6).Children(func() {
						for _, opt := range []struct{ id, lbl, url string }{
							{"zai_global", "Z.AI Global", zaiGlobalURL},
							{"zai_cn", "BigModel (CN)", zaiChinaURL},
							{"zai_custom", "Custom URL", a.AccountAddBaseURL},
						} {
							o := opt
							if renderOrchOptionPill(c, tc, "auth-"+o.id, o.lbl, a.AccountAddMethod == o.id).Clicked() {
								a.AccountAddMethod = o.id
								if o.id != "zai_custom" {
									a.AccountAddBaseURL = o.url
								}
							}
						}
					})
					if a.AccountAddMethod == "zai_custom" {
						ui.TextInput(c, &a.AccountAddBaseURL).Placeholder("https://api.z.ai/api/coding/paas/v4").FillWidth()
					}
					ui.Text(c, "API Key").FontSize(11).FontWeight(600).TextColor(tc.Text)
					ui.TextInput(c, &a.AccountAddAPIKey).Placeholder("Paste your Z.AI / Zhipu API key…").Password().FillWidth()
				} else if a.AccountAddProvider == accounts.ProviderAntigravity {
					ui.Row(c).Gap(6).Children(func() {
						for _, opt := range []struct{ id, lbl string }{
							{"google", "Log in with Google"},
							{"gemini_enterprise", "Log in with Gemini Enterprise"},
						} {
							o := opt
							if renderOrchOptionPill(c, tc, "auth-"+o.id, o.lbl, a.AccountAddMethod == o.id).Clicked() {
								a.AccountAddMethod = o.id
							}
						}
					})
				} else if a.AccountAddProvider == accounts.ProviderCodex {
					ui.Row(c).Gap(6).Children(func() {
						for _, opt := range []struct{ id, lbl string }{
							{"chatgpt", "Sign in with ChatGPT"},
							{"device_code", "Use a device code"},
						} {
							o := opt
							if renderOrchOptionPill(c, tc, "auth-"+o.id, o.lbl, a.AccountAddMethod == o.id).Clicked() {
								a.AccountAddMethod = o.id
							}
						}
					})
				}

				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "Cancel").Clicked() {
						a.AccountAddOpen = false
					}
					if a.AccountAddProvider == accounts.ProviderZAI {
						if ui.PrimaryButton(c, "Save & Check Quota").Clicked() {
							baseURL := strings.TrimSpace(a.AccountAddBaseURL)
							if baseURL == "" {
								baseURL = zaiGlobalURL
							}
							planLbl := "Z.AI Global"
							if strings.Contains(strings.ToLower(baseURL), "bigmodel.cn") {
								planLbl = "BigModel CN"
							} else if a.AccountAddMethod == "zai_custom" {
								planLbl = "Custom Coding Plan"
							}
							acc, err := mgr.AddAPIKey(accounts.ProviderZAI, a.AccountAddName, baseURL, a.AccountAddAPIKey, planLbl)
							if err != nil {
								a.queueToast(ui.Toast{Title: "Add Z.AI account failed", Description: err.Error(), Type: "error"})
							} else {
								a.AccountAddOpen = false
								a.AccountAddAPIKey = ""
								a.refreshZAIQuotaAsync(mgr, acc, true)
							}
						}
					} else {
						if ui.PrimaryButton(c, "Continue").Clicked() && strings.TrimSpace(a.AccountAddName) != "" {
							acc, err := mgr.Add(a.AccountAddProvider, a.AccountAddName, a.AccountAddMethod)
							if err != nil {
								a.queueToast(ui.Toast{Title: "Add account failed", Description: err.Error(), Type: "error"})
							} else {
								a.AccountAddOpen = false
								a.launchAccountSignIn(mgr, acc)
							}
						}
					}
				})
			})
		})
	}

	if a.AccountEditCredsOpen {
		a.modal(c, &a.AccountEditCredsOpen, func() {
			ui.Column(c.Key("acc-edit-creds-modal")).Width(420).Radius(12).Background(modalOpaqueSurface(tc)).
				BorderWidth(1).BorderColor(tc.Border).Padding(16).Gap(10).Children(func() {
				ui.Text(c, "Update API Key — "+a.AccountEditCredsName).FontSize(13).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, "Base URL").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
				ui.TextInput(c, &a.AccountEditCredsBaseURL).Placeholder(zaiGlobalURL).FillWidth()
				ui.Text(c, "API Key").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
				ui.TextInput(c, &a.AccountEditCredsAPIKey).Placeholder("Paste new API key…").Password().FillWidth().AutoFocus()
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "Cancel").Clicked() {
						a.AccountEditCredsOpen = false
						a.AccountEditCredsAPIKey = ""
					}
					if ui.PrimaryButton(c, "Save & Refresh").Clicked() {
						planLbl := "Z.AI Global"
						if strings.Contains(strings.ToLower(a.AccountEditCredsBaseURL), "bigmodel.cn") {
							planLbl = "BigModel CN"
						}
						if err := mgr.UpdateCredentials(a.AccountEditCredsID, a.AccountEditCredsBaseURL, a.AccountEditCredsAPIKey, planLbl); err != nil {
							a.queueToast(ui.Toast{Title: "Update failed", Description: err.Error(), Type: "error"})
						} else {
							if updated, ok := mgr.Get(a.AccountEditCredsID); ok {
								a.refreshZAIQuotaAsync(mgr, updated, true)
							}
							a.AccountEditCredsOpen = false
							a.AccountEditCredsAPIKey = ""
						}
					}
				})
			})
		})
	}

	if a.AccountRenameOpen {
		a.modal(c, &a.AccountRenameOpen, func() {
			ui.Column(c.Key("acc-ren-modal")).Width(380).Radius(12).Background(modalOpaqueSurface(tc)).
				BorderWidth(1).BorderColor(tc.Border).Padding(16).Gap(10).Children(func() {
				ui.Text(c, "Rename Account").FontSize(13).FontWeight(600).TextColor(tc.Text)
				ui.TextInput(c, &a.AccountRenameName).FillWidth().AutoFocus()
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "Cancel").Clicked() {
						a.AccountRenameOpen = false
					}
					if ui.PrimaryButton(c, "Save").Clicked() && strings.TrimSpace(a.AccountRenameName) != "" {
						_ = mgr.Rename(a.AccountRenameID, a.AccountRenameName)
						a.AccountRenameOpen = false
					}
				})
			})
		})
	}

	if a.AccountAutoSwitchWarnProvider != "" {
		open := true
		prov := a.AccountAutoSwitchWarnProvider
		a.modal(c, &open, func() {
			ui.Column(c.Key("acc-autosw-warn")).Width(440).Radius(12).Background(modalOpaqueSurface(tc)).
				BorderWidth(1).BorderColor(tc.Border).Padding(16).Gap(10).Children(func() {
				ui.Text(c, "Risks of switching accounts automatically").FontSize(13).FontWeight(600).TextColor(tc.Warning)
				ui.Text(c, "Provider terms (Google Antigravity, Anthropic Consumer Terms, OpenAI Terms of Use) may prohibit automated account rotation to bypass usage limits, and accounts could be suspended.").
					FontSize(11.5).TextColor(tc.TextMuted)
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "Cancel").Clicked() {
						a.AccountAutoSwitchWarnProvider = ""
					}
					if ui.PrimaryButton(c, "Turn on anyway").Clicked() {
						mgr.SetAutoSwitch(prov, true)
						a.AccountAutoSwitchWarnProvider = ""
					}
				})
			})
		})
		if !open {
			a.AccountAutoSwitchWarnProvider = ""
		}
	}
}
