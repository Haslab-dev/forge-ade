package ui

import (
	"fmt"
	"strings"

	"github.com/Haslab-dev/RakitKode/llm"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/core/quota"
)

// renderUsageQuotaModal renders the ForgeADE Usage & Quota Modal.
// Provides real-time limits, token credits, and session context usage breakdown.
func (a *AppUI) renderUsageQuotaModal(c *ui.Context) {
	if !a.ShowUsageModal {
		return
	}

	tc := a.ThemeMgr.Colors()
	as := a.Agent

	// Real quota data (account, weekly/five-hour windows) from forge-ade's
	// quota engine, fetched once when the modal opens and refreshed async —
	// a network call here would block the render frame.
	quotaData := a.QuotaData
	if quotaData == nil {
		a.refreshQuotaAsync()
		quotaData = map[string]interface{}{}
	}
	account := ""
	if v, ok := quotaData["account"].(string); ok {
		account = v
	}
	// quotaKnown is the quota engine's honesty flag: false means no usable
	// Antigravity login was found, so every window renders Unavailable
	// instead of a fabricated 100%.
	quotaKnown := true
	if v, ok := quotaData["quotaKnown"].(bool); ok {
		quotaKnown = v
	}

	pctColor := func(p float64) ui.Color {
		if p > 30 {
			return tc.Success
		}
		if p > 15 {
			return tc.Warning
		}
		return tc.Error
	}
	str_ := func(v interface{}) string {
		s, _ := v.(string)
		return s
	}
	mapOf := func(v interface{}) map[string]interface{} {
		m, _ := v.(map[string]interface{})
		return m
	}
	pctKnown := func(m map[string]interface{}) bool {
		if m == nil {
			return false
		}
		_, ok := m["remainingPercent"]
		return ok
	}
	pctOf := func(m map[string]interface{}, def float64) float64 {
		if m == nil {
			return def
		}
		v, _ := m["remainingPercent"].(float64)
		if v < 0 {
			return def
		}
		return v
	}
	strOf := func(m map[string]interface{}, key string) string {
		if m == nil {
			return ""
		}
		s, _ := m[key].(string)
		return s
	}
	quotaBar := func(label string, pct float64, resetsIn string, known bool) {
		if !known {
			// No data from the quota engine: say so instead of inventing 100%.
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
					ui.Box(c).Grow(1)
					ui.Text(c, "Unavailable").FontSize(11).FontWeight(700).TextColor(tc.TextMuted)
				})
				ui.Box(c).FillWidth().Height(6).Radius(3).Background(tc.Border.Alpha(0.6))
				ui.Text(c, "No quota data for this agent — connect an Antigravity account to see live limits").FontSize(10).TextColor(tc.TextMuted)
			})
			return
		}
		color := pctColor(pct)
		resetText := "Quota available"
		if pct <= 0 {
			// remainingPercent == 0 is real data: the window is exhausted.
			color = tc.Error
			resetText = "Quota exhausted"
		} else if resetsIn != "" && !strings.HasPrefix(resetsIn, "Quota") {
			resetText = "Quota available · Resets in " + resetsIn
		}
		ui.Column(c).Gap(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(color)
				ui.Box(c).Grow(1)
				ui.Text(c, fmt.Sprintf("%.2f%%", pct)).FontSize(11).FontWeight(700).TextColor(color)
			})
			ui.Box(c).FillWidth().Height(6).Radius(3).Background(tc.Border.Alpha(0.6)).Children(func() {
				ui.Box(c).WidthPercent(float32(pct)).Height(6).Radius(3).Background(color)
			})
			ui.Text(c, resetText).FontSize(10).TextColor(color)
		})
	}

	a.modal(c, &a.ShowUsageModal, func() {
		modal := ui.Column(c).Width(520).Radius(18).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
			Shadow(0, 24, 72, -20, ui.RGBA(0, 0, 0, 0.55)).Clip()

		modal.Children(func() {
			// Header
			ui.Row(c).Padding(16, 20).Gap(12).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
				// Provider / Agent Icon
				ui.Box(c).Size(36, 36).Radius(10).AlignItems(ui.Center).Justify(ui.Center).
					Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.25)).Children(func() {
					agentName := "Google Antigravity"
					if as != nil && as.ActiveModel != "" {
						agentName = as.ActiveModel
					}
					icons.RenderProviderIcon(c, agentName, 18)
				})

				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Agent Usage & Quota").FontSize(14).FontWeight(600).TextColor(tc.Text)
						// Badge
						ui.Row(c).Radius(4).Padding(1, 6).Background(tc.Accent.Alpha(0.15)).
							BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3)).Children(func() {
							ui.Text(c, "QUOTA").FontSize(9).FontWeight(700).TextColor(tc.Accent)
						})
					})
					// Honesty: this panel fetches the Antigravity (agent-agy)
					// quota only — say which quota it is.
					ui.Text(c, "Antigravity quota, token credits, and session context usage").FontSize(11).TextColor(tc.TextMuted)
				})

				// Refresh button
				refreshBtn := ui.Row(c.Key("usage-modal-refresh")).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
				refreshBtn.Children(func() {
					ui.Icon(c, icons.TablerRefresh).Width(13).Height(13).TextColor(tc.IconMuted)
				})
				if refreshBtn.Hovered() {
					refreshBtn.Background(tc.Text.Alpha(0.06))
				}
				if refreshBtn.Clicked() {
					a.refreshQuotaForceAsync()
					c.AddToast(ui.Toast{Title: "Refreshing Quotas", Description: "Quota counters synchronized", Type: "info"})
				}

				// Close button
				closeBtn := ui.Row(c.Key("usage-modal-close")).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(14).Height(14).TextColor(tc.IconMuted)
				})
				if closeBtn.Hovered() {
					closeBtn.Background(tc.Text.Alpha(0.06))
				}
				if closeBtn.Clicked() {
					a.ShowUsageModal = false
				}
			})

			// Body
			ui.Column(c).Padding(16, 20).Gap(14).Children(func() {
				// Model groups from forge-ade's quota engine (Gemini,
				// Claude & GPT, ...), each with weekly + five-hour windows.
				type quotaGroup struct {
					Label  string
					Models string
					Weekly map[string]interface{}
					Five   map[string]interface{}
				}
				// Without a usable login the engine sends no window data at
				// all: nil maps make every bar render its Unavailable state
				// (never a fabricated 100%).
				if !quotaKnown {
					quotaData = map[string]interface{}{"account": account}
				}
				groups := []quotaGroup{{
					Label:  str_(quotaData["modelGroup"]),
					Models: str_(quotaData["models"]),
					Weekly: mapOf(quotaData["weekly"]),
					Five:   mapOf(quotaData["fiveHour"]),
				}}
				switch extras := quotaData["extraGroups"].(type) {
				case []interface{}:
					for _, eg := range extras {
						em, _ := eg.(map[string]interface{})
						if em == nil {
							continue
						}
						groups = append(groups, quotaGroup{
							Label:  str_(em["modelGroup"]),
							Models: str_(em["models"]),
							Weekly: mapOf(em["weekly"]),
							Five:   mapOf(em["fiveHour"]),
						})
					}
				case []map[string]interface{}:
					for _, em := range extras {
						if em == nil {
							continue
						}
						groups = append(groups, quotaGroup{
							Label:  str_(em["modelGroup"]),
							Models: str_(em["models"]),
							Weekly: mapOf(em["weekly"]),
							Five:   mapOf(em["fiveHour"]),
						})
					}
				}

				renderQuotaCard := func(g quotaGroup) {
					ui.Column(c).Padding(14).Radius(12).Background(tc.SurfaceRaised.Alpha(0.5)).
						BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Gap(10).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Gap(2).Children(func() {
								ui.Text(c, "MODELS & QUOTA").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted)
								// Account honesty: three states — real email,
								// signed-in-but-email-unavailable (quota data
								// arrived, so credentials exist), and not
								// signed in. Never invent an email.
								accountLabel := "Account: not signed in"
								accountColor := tc.TextMuted
								quotaKnown := false
								if qk, ok := quotaData["quotaKnown"].(bool); ok {
									quotaKnown = qk
								}
								switch {
								case account != "":
									accountLabel = "Account: " + account
									accountColor = tc.Success
								case quotaKnown:
									accountLabel = "Account: signed in (email unavailable)"
									accountColor = tc.Text
								}
								type quotaAccountEntry struct {
									id       string
									email    string
									label    string
									tier     string
									isActive bool
								}
								var acctList []quotaAccountEntry
								if a.Settings != nil {
									if mgr := a.Settings.AntigravityAccountMgr(); mgr != nil {
										for _, acc := range mgr.Accounts() {
											if acc != nil {
												acctList = append(acctList, quotaAccountEntry{
													id:       acc.ID,
													email:    acc.Email,
													label:    acc.Label,
													tier:     strings.ToUpper(strings.TrimSpace(acc.Tier)),
													isActive: acc.IsActive,
												})
											}
										}
									}
								}
								if len(acctList) > 0 {
									swBtn := ui.Row(c.Key("usage-account-switcher")).Height(24).Radius(6).Padding(0, 8).Gap(6).
										AlignItems(ui.Center).Cursor(ui.CursorPointer).
										Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8))
									swBtn.Tooltip("Switch Antigravity account")
									swBtn.Children(func() {
										ui.Icon(c, icons.TablerUser).Width(12).Height(12).TextColor(accountColor)
										ui.Text(c, accountLabel).FontSize(11).FontWeight(600).TextColor(accountColor).SingleLine()
										ui.Icon(c, icons.TablerChevronDown).Width(11).Height(11).TextColor(tc.IconMuted)
									})
									if swBtn.Hovered() {
										swBtn.Background(tc.SurfaceRaised)
									}
									swBtn.Menu(func(m *ui.Menu) {
										switching := a.Settings != nil && a.Settings.IsRefreshingQuota
										for _, acc := range acctList {
											target := acc
											itemLabel := target.email
											if target.label != "" && !strings.EqualFold(target.label, target.email) {
												itemLabel = fmt.Sprintf("%s (%s)", target.email, target.label)
											}
											if target.tier != "" {
												itemLabel = fmt.Sprintf("%s · %s", itemLabel, target.tier)
											}
											if m.Item(menuChecked(target.isActive, itemLabel)).Disabled(switching).Chosen() {
												if !target.isActive && !switching {
													a.switchAntigravityAccountAsync(target.id)
													c.AddToast(ui.Toast{
														Title:       "Switching Account",
														Description: fmt.Sprintf("Switching to %s…", target.email),
														Type:        "info",
													})
												}
											}
										}
										m.Separator()
										if m.Item("Manage Accounts...").Chosen() {
											a.ShowUsageModal = false
											if a.Settings != nil {
												a.Settings.ActiveTab = settings.SettingsTabAccounts
											}
											a.setMode(ModeSettings)
										}
									})
								} else {
									ui.Text(c, accountLabel).FontSize(11).FontWeight(600).TextColor(accountColor)
								}
							})
							ui.Box(c).Grow(1)
							if g.Label != "" {
								badge := ui.Row(c).Radius(4).Padding(2, 8).Background(tc.Accent.Alpha(0.15)).
									BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
								badge.Children(func() {
									ui.Text(c, g.Label).FontSize(10).FontWeight(700).TextColor(tc.Accent)
								})
							}
						})
						if g.Models != "" {
							ui.Text(c, "Models within group: "+g.Models).FontSize(11).TextColor(tc.TextMuted)
						}
						if !quotaKnown || g.Weekly != nil {
							quotaBar("Weekly Limit Remaining", pctOf(g.Weekly, 100), strOf(g.Weekly, "refreshesIn"), pctKnown(g.Weekly))
						}
						if !quotaKnown || g.Five != nil {
							quotaBar("Five Hour Limit Remaining", pctOf(g.Five, 100), strOf(g.Five, "refreshesIn"), pctKnown(g.Five))
						}
					})
				}
				for _, g := range groups {
					renderQuotaCard(g)
				}

				// Zhipu / Z.AI Coding Plan Quotas (from AccountsMgr & Provider Profiles)
				if a.Settings != nil {
					if a.Engine != nil && a.Engine.AccountsMgr != nil {
						for _, zaiAcc := range a.Engine.AccountsMgr.List("zai") {
							if !zaiAcc.SignedIn || strings.TrimSpace(zaiAcc.APIKey) == "" {
								continue
							}
							a.renderGLMQuotaCard(c, tc, a.Settings, llm.ProviderProfile{
								ID:      zaiAcc.ID,
								Name:    zaiAcc.Name,
								BaseURL: zaiAcc.BaseURL,
								APIKey:  zaiAcc.APIKey,
							})
						}
					}
					for _, prof := range settings.CopyProfiles(a.Settings.GetProfiles()) {
						if quota.IsGLMProvider(prof.ID, prof.Name, prof.BaseURL) {
							a.renderGLMQuotaCard(c, tc, a.Settings, prof)
						}
					}
				}

				// Card 2: Session Context Window Gauge
				usedTokens := 0
				pctUsed := 0
				if as != nil {
					usedTokens, pctUsed = as.ContextUsage()
				}
				// The gauge labels the SAME window ContextUsage computed its
				// percentage against — per-harness (Antigravity 1M, default
				// 200k), not a hardcoded figure.
				maxTokens := 200000
				if as != nil {
					maxTokens = as.ContextWindowTokens()
				}

				ui.Column(c).Padding(14).Radius(12).Background(tc.SurfaceRaised.Alpha(0.5)).
					BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Gap(10).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, icons.TablerDatabase).Width(15).Height(15).TextColor(tc.Accent)
							ui.Text(c, "Session Context Window").FontSize(12).FontWeight(600).TextColor(tc.Text)
						})
						ui.Box(c).Grow(1)
						ui.Text(c, fmt.Sprintf("%d%%", pctUsed)).FontSize(12).FontWeight(700).TextColor(tc.Success)
					})

					ui.Row(c).AlignItems(ui.Baseline).Children(func() {
						ui.Text(c, fmt.Sprintf("%s of %s tokens", formatTokens(usedTokens), formatTokens(maxTokens))).
							FontSize(11).TextColor(tc.TextMuted)
						ui.Box(c).Grow(1)
						ui.Text(c, fmt.Sprintf("%s budget", formatTokens(maxTokens))).FontSize(10).TextColor(tc.TextMuted)
					})

					// Context Window Budget Selector (Auto / 200k / 500k / 1M)
					if as != nil {
						override := as.ContextBudgetOverride()
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "Context Window:").FontSize(10.5).TextColor(tc.TextMuted)
							for _, opt := range []struct {
								val   int
								label string
							}{
								{0, "Auto"},
								{200_000, "200k"},
								{500_000, "500k"},
								{1_000_000, "1M"},
							} {
								active := override == opt.val
								pill := ui.Row(c.Key(fmt.Sprintf("ctx-budget-%d", opt.val))).Height(20).Padding(0, 8).Radius(5).
									AlignItems(ui.Center).Cursor(ui.CursorPointer)
								if active {
									pill.Background(tc.Accent.Alpha(0.16)).BorderWidth(1).BorderColor(tc.Accent)
								} else {
									pill.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
								}
								pill.Children(func() {
									col := tc.TextMuted
									if active {
										col = tc.Accent
									}
									ui.Text(c, opt.label).FontSize(10).FontWeight(600).TextColor(col)
								})
								if pill.Clicked() {
									as.SetContextBudgetTokens(opt.val)
									a.invalidateUI()
								}
							}
						})
					}

					// Progress bar
					fillWidthPct := float32(pctUsed)
					if fillWidthPct < 2 && usedTokens > 0 {
						fillWidthPct = 2
					}
					if fillWidthPct > 100 {
						fillWidthPct = 100
					}
					ui.Box(c).FillWidth().Height(6).Radius(3).Background(tc.Border.Alpha(0.6)).Children(func() {
						ui.Box(c).WidthPercent(fillWidthPct).Height(6).Radius(3).Background(tc.Success)
					})

					// Force Compact Conversation Context Button — destructive
					// (it deletes history), so confirm first and persist after.
					compactBtn := ui.Row(c).Height(32).Radius(8).Padding(0, 12).Gap(6).
						AlignItems(ui.Center).Justify(ui.Center).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
					compactBtn.Children(func() {
						ui.Icon(c, icons.TablerArrowsMinimize).Width(13).Height(13).TextColor(tc.Accent)
						ui.Text(c, "Force Compact Conversation Context").FontSize(11).FontWeight(500).TextColor(tc.Text)
					})
					if compactBtn.Hovered() {
						compactBtn.Background(tc.Text.Alpha(0.06))
					}
					if compactBtn.Clicked() {
						activeSess := as.ActiveSession()
						if as != nil && activeSess != nil && (len(activeSess.Messages) > 4 || activeSess.LastUsage != nil || activeSess.RemoteSessionID != "") {
							msgCount := len(activeSess.Messages)
							desc := "This resets the active agent context and clears the current token window so the next message starts compact."
							if msgCount > 4 {
								kept := 4 // first + last 3 survive
								deleted := msgCount - kept
								desc = fmt.Sprintf("This permanently deletes %d of %d message(s) and resets the backing agent session context. The compacted thread is saved to disk and cannot be restored.", deleted, msgCount)
							}
							a.confirmDialogLabeled(
								"Compact Conversation Context?",
								desc,
								"Compact & Delete", func() {
									removed, err := as.CompactActiveSession()
									if err != nil {
										a.queueToast(ui.Toast{Title: "Compact Failed", Description: err.Error(), Type: "error"})
										return
									}
									a.queueToast(ui.Toast{Title: "Context Compacted", Description: fmt.Sprintf("Removed %d message(s); compacted thread saved", removed), Type: "success"})
									a.invalidateUI()
								}, nil)
						} else {
							c.AddToast(ui.Toast{Title: "Already Optimal", Description: "Context is within compact bounds", Type: "info"})
						}
					}
				})
			})

			// Footer
			ui.Row(c).Padding(12, 20).AlignItems(ui.Center).
				BorderWidth(1, 0, 0, 0).BorderColor(tc.Border.Alpha(0.6)).
				Background(tc.SurfaceRaised.Alpha(0.3)).Children(func() {
				ui.Text(c, "Press Esc to close").FontSize(11).TextColor(tc.TextMuted)
				ui.Box(c).Grow(1)
				doneBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 14).
					AlignItems(ui.Center).Justify(ui.Center).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
				doneBtn.Children(func() {
					ui.Text(c, "Done").FontSize(12).FontWeight(500).TextColor(tc.Text)
				})
				if doneBtn.Hovered() {
					doneBtn.Background(tc.Text.Alpha(0.06))
				}
				if doneBtn.Clicked() {
					a.ShowUsageModal = false
				}
			})
		})
	})
}

func formatTokens(n int) string {
	if n >= 1000000 {
		return fmt.Sprintf("%.1fM", float32(n)/1000000.0)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float32(n)/1000.0)
	}
	return fmt.Sprintf("%d", n)
}
