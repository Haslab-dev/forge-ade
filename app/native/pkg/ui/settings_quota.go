package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/quota"
)

// renderSettingsTabAntigravityQuota renders local Antigravity profile switching
// and active-account quota checking via the official `agy` CLI.
func (a *AppUI) renderSettingsTabAntigravityQuota(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	// Zhipu / Z.AI GLM Coding Plan Quota Monitor section (shown for any configured GLM/Z.AI provider)
	allProfs := settings.CopyProfiles(sm.GetProfiles())
	var glmProfs []int
	for i, p := range allProfs {
		if quota.IsGLMProvider(p.ID, p.Name, p.BaseURL) {
			glmProfs = append(glmProfs, i)
		}
	}
	if len(glmProfs) > 0 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			settingsSectionHeader(c, tc, "Zhipu / Z.AI Coding Plan Quota",
				"Live 5-hour rolling window, weekly token pool, and MCP/tool quota monitoring.")
			refAllBtn := ui.Row(c.Key("glm-refresh-all")).Height(30).Radius(6).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
			refAllBtn.Children(func() {
				ui.Icon(c, icons.TablerRefresh).Width(13).Height(13).TextColor(tc.Accent)
				ui.Text(c, "Refresh GLM Quota").FontSize(12).FontWeight(500).TextColor(tc.Text).NoWrap()
			})
			if refAllBtn.Clicked() {
				for _, idx := range glmProfs {
					a.refreshGLMQuotaAsync(allProfs[idx])
				}
			}
		})
		for _, idx := range glmProfs {
			a.renderGLMQuotaCard(c, tc, sm, allProfs[idx])
		}
	}

	mgr := sm.AntigravityAccountMgr()
	accounts := mgr.Accounts()

	// 1. Top Section Header with Title & Action Buttons
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		settingsSectionHeader(c, tc, "Antigravity Profiles & Quota",
			"Switch between saved local `agy` profiles manually and check the active account's quota directly via the official `agy` CLI.")

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			// Check Active Quota button (queries ONLY the active account via `agy`)
			refreshBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
			refreshBtn.Children(func() {
				ui.Icon(c, icons.TablerRefresh).Width(13).Height(13).TextColor(tc.IconMuted)
				if sm.IsRefreshingQuota {
					ui.Text(c, "Checking...").FontSize(12).FontWeight(500).TextColor(tc.TextMuted).NoWrap()
				} else {
					ui.Text(c, "Check Quota").FontSize(12).FontWeight(500).TextColor(tc.Text).NoWrap()
				}
			})
			if refreshBtn.Hovered() {
				refreshBtn.Background(tc.SurfaceRaised)
			}
			if refreshBtn.Clicked() && !sm.IsRefreshingQuota {
				a.refreshAllAntigravityAccountsAsync()
				c.AddToast(ui.Toast{Title: "Checking Quota", Description: "Querying active account via official `agy` CLI...", Type: "info"})
			}

			// Login OAuth button (browser-based Google OAuth)
			oauthBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Accent).BorderWidth(1).BorderColor(tc.Accent).Cursor(ui.CursorPointer)
			oauthBtn.Children(func() {
				ui.Icon(c, icons.TablerKey).Width(13).Height(13).TextColor(tc.AccentForeground)
				ui.Text(c, "Login OAuth").FontSize(12).FontWeight(600).TextColor(tc.AccentForeground).NoWrap()
			})
			if oauthBtn.Hovered() {
				oauthBtn.Background(tc.Accent.Alpha(0.85))
			}
			if oauthBtn.Clicked() {
				sm.IsAddingAccount = true
				sm.AddAccountMode = settings.AddAccountModeOAuth
				a.startAntigravityOAuthAsync(sm.NewAccountLabel)
			}

			// Save Current `agy` Login button
			importBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
			importBtn.Children(func() {
				ui.Icon(c, icons.TablerUser).Width(13).Height(13).TextColor(tc.IconMuted)
				ui.Text(c, "Save Login").FontSize(12).FontWeight(500).TextColor(tc.Text).NoWrap()
			})
			if importBtn.Hovered() {
				importBtn.Background(tc.SurfaceRaised)
			}
			if importBtn.Clicked() {
				a.importLocalAntigravityAccountAsync()
			}

			// Manual Paste Profile button
			addBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
			addBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(13).Height(13).TextColor(tc.IconMuted)
				ui.Text(c, "Add").FontSize(12).FontWeight(500).TextColor(tc.Text).NoWrap()
			})
			if addBtn.Hovered() {
				addBtn.Background(tc.SurfaceRaised)
			}
			if addBtn.Clicked() {
				sm.IsAddingAccount = !sm.IsAddingAccount
				sm.AccountStatusMessage = ""
			}
		})
	})

	// 2. Expandable Add Account Form (Google OAuth + Manual JSON)
	if sm.IsAddingAccount {
		settingsCard(c, tc, func() {
			ui.Column(c).Gap(12).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerKey).Width(15).Height(15).TextColor(tc.Accent)
						ui.Text(c, "Add Antigravity Profile").FontSize(14).FontWeight(600).TextColor(tc.Text)
					})
					closeFormBtn := ui.Row(c).Size(22, 22).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					closeFormBtn.Children(func() {
						ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.IconMuted)
					})
					if closeFormBtn.Clicked() {
						a.cancelAntigravityOAuth()
						sm.IsAddingAccount = false
						sm.AccountStatusMessage = ""
					}
				})

				// Mode Switcher Tabs (OAuth vs Manual)
				ui.Row(c).Gap(8).Children(func() {
					isOAuth := sm.AddAccountMode == settings.AddAccountModeOAuth
					tabOAuth := ui.Row(c).Height(30).Radius(6).Padding(0, 12).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if isOAuth {
						tabOAuth.Background(tc.Accent.Alpha(0.15)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
					} else {
						tabOAuth.Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border)
					}
					tabOAuth.Children(func() {
						icons.RenderProviderIcon(c, "antigravity", 14)
						txt := ui.Text(c, "Google OAuth").FontSize(12).FontWeight(500)
						if isOAuth {
							txt.TextColor(tc.Accent).FontWeight(600)
						} else {
							txt.TextColor(tc.TextMuted)
						}
					})
					if tabOAuth.Clicked() {
						sm.AddAccountMode = settings.AddAccountModeOAuth
						sm.AccountStatusMessage = ""
					}

					isManual := sm.AddAccountMode == settings.AddAccountModeManual
					tabManual := ui.Row(c).Height(30).Radius(6).Padding(0, 12).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if isManual {
						tabManual.Background(tc.Accent.Alpha(0.15)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
					} else {
						tabManual.Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border)
					}
					tabManual.Children(func() {
						ui.Icon(c, icons.TablerKey).Width(13).Height(13).TextColor(tc.IconMuted)
						txt := ui.Text(c, "Manual (Token / JSON)").FontSize(12).FontWeight(500)
						if isManual {
							txt.TextColor(tc.Accent).FontWeight(600)
						} else {
							txt.TextColor(tc.TextMuted)
						}
					})
					if tabManual.Clicked() {
						sm.AddAccountMode = settings.AddAccountModeManual
						sm.AccountStatusMessage = ""
					}
				})

				if sm.AddAccountMode == settings.AddAccountModeOAuth {
					ui.Column(c).Gap(10).Children(func() {
						ui.Text(c, "Sign in with Google in your web browser. ForgeADE automatically receives the credentials and adds the profile.").
							FontSize(11).TextColor(tc.TextMuted)

						ui.Column(c).Gap(4).Children(func() {
							ui.Text(c, "Profile Label (Optional)").FontSize(11).FontWeight(500).TextColor(tc.Text)
							ui.Row(c).Height(32).Radius(6).Padding(0, 8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
								ui.TextInputBase(c, &sm.NewAccountLabel).Placeholder("e.g. Work, Personal Pro").Grow(1)
							})
						})

						if !sm.IsOAuthFlowActive {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								loginBtn := ui.Row(c).Height(32).Radius(6).Padding(0, 14).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
									Background(tc.Accent).Cursor(ui.CursorPointer)
								loginBtn.Children(func() {
									icons.RenderProviderIcon(c, "antigravity", 14)
									ui.Text(c, "Login with Google (OAuth)").FontSize(12).FontWeight(600).TextColor(tc.AccentForeground)
								})
								if loginBtn.Hovered() {
									loginBtn.Background(tc.Accent.Alpha(0.85))
								}
								if loginBtn.Clicked() {
									a.startAntigravityOAuthAsync(sm.NewAccountLabel)
								}

								cancelBtn := ui.Button(c, "Cancel")
								if cancelBtn.Clicked() {
									sm.IsAddingAccount = false
									sm.AccountStatusMessage = ""
								}
							})
						} else {
							ui.Column(c).Padding(12, 14).Radius(8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4)).Gap(8).Children(func() {
								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Spinner(c).Size(13, 13).Label("")
									ui.Text(c, "Waiting for Google authorization in browser...").FontSize(12).FontWeight(600).TextColor(tc.Accent)
								})
								ui.Text(c, "Complete sign-in in your browser tab. Once authorized, your account will be added automatically.").
									FontSize(11).TextColor(tc.TextMuted)

								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									if sm.OAuthFlowURL != "" {
										reopenBtn := ui.Row(c).Height(26).Radius(6).Padding(0, 10).Gap(5).AlignItems(ui.Center).
											Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
										reopenBtn.Children(func() {
											ui.Icon(c, icons.TablerExternalLink).Width(12).Height(12).TextColor(tc.IconMuted)
											ui.Text(c, "Reopen Browser").FontSize(11).FontWeight(500).TextColor(tc.Text)
										})
										if reopenBtn.Hovered() {
											reopenBtn.Background(tc.SurfaceRaised)
										}
										if reopenBtn.Clicked() {
											_ = quota.OpenSystemBrowser(sm.OAuthFlowURL)
										}

										copyBtn := ui.Row(c).Height(26).Radius(6).Padding(0, 10).Gap(5).AlignItems(ui.Center).
											Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
										copyBtn.Children(func() {
											ui.Icon(c, icons.TablerCopy).Width(12).Height(12).TextColor(tc.IconMuted)
											ui.Text(c, "Copy URL").FontSize(11).FontWeight(500).TextColor(tc.Text)
										})
										if copyBtn.Hovered() {
											copyBtn.Background(tc.SurfaceRaised)
										}
										if copyBtn.Clicked() {
											mygo.Clipboard.WriteText(sm.OAuthFlowURL)
											c.AddToast(ui.Toast{Title: "Copied", Description: "OAuth URL copied to clipboard", Type: "success"})
										}
									}

									abortBtn := ui.Button(c, "Cancel")
									if abortBtn.Clicked() {
										a.cancelAntigravityOAuth()
									}
								})
							})
						}
					})
				} else {
					ui.Text(c, "Paste local credentials JSON from ~/.gemini/oauth_creds.json below, or use \"Save Login\" above to snapshot the active `agy` CLI login.").
						FontSize(11).TextColor(tc.TextMuted)

					ui.Column(c).Gap(4).Children(func() {
						ui.Text(c, "Credentials JSON or Token").FontSize(11).FontWeight(500).TextColor(tc.Text)
						ui.Row(c).Height(32).Radius(6).Padding(0, 8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
							ui.TextInputBase(c, &sm.NewAccountInput).Placeholder("Paste JSON from ~/.gemini/oauth_creds.json").Grow(1)
						})
					})

					ui.Column(c).Gap(4).Children(func() {
						ui.Text(c, "Profile Label (Optional)").FontSize(11).FontWeight(500).TextColor(tc.Text)
						ui.Row(c).Height(32).Radius(6).Padding(0, 8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
							ui.TextInputBase(c, &sm.NewAccountLabel).Placeholder("e.g. Work, Personal Pro").Grow(1)
						})
					})

					ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
						cancelBtn := ui.Button(c, "Cancel")
						if cancelBtn.Clicked() {
							sm.IsAddingAccount = false
							sm.AccountStatusMessage = ""
						}

						saveBtn := ui.Row(c).Height(28).Radius(6).Padding(0, 14).AlignItems(ui.Center).Justify(ui.Center).
							Background(tc.Accent).Cursor(ui.CursorPointer)
						saveBtn.Children(func() {
							ui.Text(c, "Save Profile").FontSize(12).FontWeight(600).TextColor(tc.AccentForeground)
						})
						if saveBtn.Hovered() {
							saveBtn.Background(tc.Accent.Alpha(0.85))
						}
						if saveBtn.Clicked() {
							input := strings.TrimSpace(sm.NewAccountInput)
							if input == "" {
								sm.AccountStatusMessage = "Please enter a credentials JSON or token"
							} else {
								label := strings.TrimSpace(sm.NewAccountLabel)
								a.addAntigravityAccountAsync(input, label)
							}
						}
					})
				}

				if sm.AccountStatusMessage != "" {
					ui.Row(c).Padding(6, 10).Radius(6).Background(tc.Error.Alpha(0.1)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.25)).Children(func() {
						ui.Text(c, sm.AccountStatusMessage).FontSize(11).TextColor(tc.Error)
					})
				}
			})
		})
	}

	// 3. Accounts List or Empty State
	if len(accounts) == 0 {
		settingsCard(c, tc, func() {
			ui.Column(c).Padding(24, 16).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(48, 48).Radius(12).AlignItems(ui.Center).Justify(ui.Center).
					Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.25)).Children(func() {
					icons.RenderProviderIcon(c, "antigravity", 24)
				})
				ui.Text(c, "No Antigravity Profiles Saved Yet").FontSize(14).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, "Log in with the official `agy` CLI first, then save your local profile here to switch manually and check quota via `agy`.").
					FontSize(12).TextColor(tc.TextMuted)

				ui.Row(c).Padding(8, 0, 0, 0).Gap(10).Children(func() {
					oauthEmptyBtn := ui.Row(c).Height(32).Radius(6).Padding(0, 14).Gap(6).AlignItems(ui.Center).
						Background(tc.Accent).Cursor(ui.CursorPointer)
					oauthEmptyBtn.Children(func() {
						ui.Icon(c, icons.TablerKey).Width(13).Height(13).TextColor(tc.AccentForeground)
						ui.Text(c, "Login with OAuth").FontSize(12).FontWeight(600).TextColor(tc.AccentForeground)
					})
					if oauthEmptyBtn.Hovered() {
						oauthEmptyBtn.Background(tc.Accent.Alpha(0.85))
					}
					if oauthEmptyBtn.Clicked() {
						sm.IsAddingAccount = true
						sm.AddAccountMode = settings.AddAccountModeOAuth
						a.startAntigravityOAuthAsync(sm.NewAccountLabel)
					}

					importNowBtn := ui.Row(c).Height(32).Radius(6).Padding(0, 14).Gap(6).AlignItems(ui.Center).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
					importNowBtn.Children(func() {
						ui.Icon(c, icons.TablerUser).Width(13).Height(13).TextColor(tc.IconMuted)
						ui.Text(c, "Save Current `agy` Login").FontSize(12).FontWeight(500).TextColor(tc.Text)
					})
					if importNowBtn.Hovered() {
						importNowBtn.Background(tc.SurfaceRaised)
					}
					if importNowBtn.Clicked() {
						a.importLocalAntigravityAccountAsync()
					}
				})
			})
		})
		return
	}

	// 4. Render Account Cards
	ui.Column(c).Gap(14).Children(func() {
		for _, acc := range accounts {
			thisAcc := acc
			a.renderAccountQuotaCard(c, tc, sm, thisAcc)
		}
	})
}

// renderAccountQuotaCard renders an individual account's credentials, tier, and live quota gauges.
func (a *AppUI) renderAccountQuotaCard(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, acc *quota.AntigravityAccount) {
	cardBorder := tc.Border
	if acc.IsActive {
		cardBorder = tc.Accent.Alpha(0.6)
	}

	ui.Column(c.Key("quota-card-"+acc.ID)).Padding(16, 18).Radius(12).Background(tc.Surface.Alpha(0.6)).
		BorderWidth(1).BorderColor(cardBorder).Gap(14).Children(func() {

		// Header Row: Avatar, Email, Tier, Status, and Action Buttons (Refresh Icon, Switch, Delete)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			// Left side: Icon + Identity info
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				// Antigravity Avatar Icon
				ui.Box(c).Size(36, 36).Radius(10).AlignItems(ui.Center).Justify(ui.Center).
					Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.25)).Children(func() {
					icons.RenderProviderIcon(c, "antigravity", 20)
				})

				ui.Column(c).Gap(2).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, acc.Email).FontSize(13).FontWeight(600).TextColor(tc.Text)

						// Active / Cached Badge
						if acc.IsActive {
							Badge(c, tc, "ACTIVE", tc.Accent)
						} else if acc.Quota != nil && acc.Quota.QuotaKnown {
							Badge(c, tc, "CACHED", tc.TextMuted)
						}

						// Tier Badge (FREE, PRO, ULTRA, ENTERPRISE)
						tier := strings.ToUpper(strings.TrimSpace(acc.Tier))
						switch tier {
						case "ULTRA":
							Badge(c, tc, "ULTRA", tc.Warning)
						case "PRO":
							Badge(c, tc, "PRO", tc.Accent)
						case "ENTERPRISE":
							Badge(c, tc, "ENTERPRISE", tc.Success)
						default:
							Badge(c, tc, "FREE", tc.TextMuted)
						}

						// Argon Capability Badge
						if acc.Quota != nil && (acc.Quota.ArgonWeeklyPercent > 0 || acc.Quota.ArgonWeeklyReset != "") {
							Badge(c, tc, "ARGON", tc.Success)
						}

						// Status Badge if not OK
						if acc.Status == "expired" {
							Badge(c, tc, "EXPIRED", tc.Error)
						} else if acc.Status == "forbidden" {
							Badge(c, tc, "FORBIDDEN", tc.Error)
						} else if sm.RefreshingAccountID == acc.ID {
							Badge(c, tc, "SYNCING...", tc.Warning)
						}
					})

					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						if acc.Label != "" {
							ui.Text(c, acc.Label).FontSize(11).FontWeight(500).TextColor(tc.Text)
							ui.Text(c, "·").FontSize(11).TextColor(tc.TextMuted)
						}
						ui.Text(c, formatLastUpdated(acc.LastUpdated)).FontSize(11).TextColor(tc.TextMuted)
					})
				})
			})

			// Right side action buttons: Refresh (active only), Set Active, Delete
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				// Refresh Icon Button (only for the currently active account via `agy` CLI)
				if acc.IsActive {
					refBtn := ui.Row(c.Key("quota-ref-"+acc.ID)).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
						Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
					refBtn.Children(func() {
						ui.Icon(c, icons.TablerRefresh).Width(13).Height(13).TextColor(tc.IconMuted)
					})
					if refBtn.Hovered() {
						refBtn.Background(tc.Text.Alpha(0.08))
					}
					if refBtn.Clicked() {
						a.refreshSingleAntigravityAccountAsync(acc.ID)
						c.AddToast(ui.Toast{Title: "Checking Quota", Description: fmt.Sprintf("Querying %s via `agy` CLI...", acc.Email), Type: "info"})
					}
				}

				// Switch / Set Active Button
				if !acc.IsActive {
					switchBtn := ui.Row(c.Key("quota-switch-"+acc.ID)).Height(28).Radius(6).Padding(0, 10).Gap(4).AlignItems(ui.Center).
						Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
					switchBtn.Children(func() {
						ui.Icon(c, icons.TablerCheck).Width(12).Height(12).TextColor(tc.IconMuted)
						ui.Text(c, "Set Active").FontSize(11).FontWeight(500).TextColor(tc.Text)
					})
					if !sm.IsRefreshingQuota && switchBtn.Hovered() {
						switchBtn.Background(tc.Text.Alpha(0.08))
					}
					if !sm.IsRefreshingQuota && switchBtn.Clicked() {
						a.switchAntigravityAccountAsync(acc.ID)
					}
				}

				// Delete Account Button
				delBtn := ui.Row(c.Key("quota-del-"+acc.ID)).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
				delBtn.Children(func() {
					ui.Icon(c, icons.TablerTrash).Width(13).Height(13).TextColor(tc.IconMuted)
				})
				if delBtn.Hovered() {
					delBtn.Background(tc.Error.Alpha(0.12))
				}
				if delBtn.Clicked() {
					a.removeAntigravityAccount(acc.ID)
					c.AddToast(ui.Toast{Title: "Account Removed", Description: fmt.Sprintf("Removed %s from tracker", acc.Email), Type: "info"})
				}
			})
		})

		// Quotas Body: Gemini & Claude/GPT Window Gauges (live for active
		// account via `agy` CLI, last cached snapshot for inactive profiles).
		q := acc.Quota
		hasQuota := (q != nil && q.QuotaKnown)

		ui.Row(c).FillWidth().Gap(14).Children(func() {
			// Box 1: Gemini Models
			ui.Column(c).Grow(1).Padding(12, 14).Radius(8).Background(tc.Canvas).
				BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, "GEMINI MODELS").FontSize(10).FontWeight(700).LetterSpacing(0.5).
						TextColor(tc.SidebarMutedForeground)
					ui.Text(c, "Gemini Flash & Pro").FontSize(10).TextColor(tc.TextMuted)
				})

				gemini5h := 100.0
				gemini5hReset := "Quota available"
				geminiWeekly := 100.0
				geminiWeeklyReset := "Quota available"
				if hasQuota {
					gemini5h = q.Gemini5hPercent
					gemini5hReset = q.Gemini5hReset
					geminiWeekly = q.GeminiWeeklyPercent
					geminiWeeklyReset = q.GeminiWeeklyReset
				}

				if !hasQuota || q.Gemini5hReset != "" {
					if hasQuota {
						gemini5hReset, _ = liveQuotaResetText(gemini5hReset, acc.LastUpdated, time.Now())
					}
					renderQuotaProgressBar(c, tc, "5-Hour Window", gemini5h, gemini5hReset, hasQuota)
				}
				if hasQuota {
					geminiWeeklyReset, _ = liveQuotaResetText(geminiWeeklyReset, acc.LastUpdated, time.Now())
				}
				renderQuotaProgressBar(c, tc, "Weekly Limit", geminiWeekly, geminiWeeklyReset, hasQuota)
			})

			// Box 2: Claude and GPT Models (only shown when the account's tier includes it or quota is not yet fetched)
			if !hasQuota || q.Claude5hReset != "" || q.ClaudeWeeklyReset != "" {
				ui.Column(c).Grow(1).Padding(12, 14).Radius(8).Background(tc.Canvas).
					BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Gap(10).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
						ui.Text(c, "CLAUDE AND GPT MODELS").FontSize(10).FontWeight(700).LetterSpacing(0.5).
							TextColor(tc.SidebarMutedForeground)
						ui.Text(c, "Claude Sonnet, Opus & GPT").FontSize(10).TextColor(tc.TextMuted)
					})

					claude5h := 100.0
					claude5hReset := "Quota available"
					claudeWeekly := 100.0
					claudeWeeklyReset := "Quota available"
					if hasQuota {
						claude5h = q.Claude5hPercent
						claude5hReset = q.Claude5hReset
						claudeWeekly = q.ClaudeWeeklyPercent
						claudeWeeklyReset = q.ClaudeWeeklyReset
					}

					if !hasQuota || q.Claude5hReset != "" {
						if hasQuota {
							claude5hReset, _ = liveQuotaResetText(claude5hReset, acc.LastUpdated, time.Now())
						}
						renderQuotaProgressBar(c, tc, "5-Hour Window", claude5h, claude5hReset, hasQuota)
					}
					if !hasQuota || q.ClaudeWeeklyReset != "" {
						if hasQuota {
							claudeWeeklyReset, _ = liveQuotaResetText(claudeWeeklyReset, acc.LastUpdated, time.Now())
						}
						renderQuotaProgressBar(c, tc, "Weekly Limit", claudeWeekly, claudeWeeklyReset, hasQuota)
					}
				})
			}

			// Box 3: Gemini 4 Argon Models (if authorized for account)
			if hasQuota && (q.ArgonWeeklyPercent > 0 || q.ArgonWeeklyReset != "") {
				ui.Column(c).Grow(1).Padding(12, 14).Radius(8).Background(tc.Canvas).
					BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Gap(10).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, "GEMINI 4 ARGON").FontSize(10).FontWeight(700).LetterSpacing(0.5).
								TextColor(tc.SidebarMutedForeground)
							ui.Box(c).Padding(2, 6).Radius(4).Background(tc.Accent.Alpha(0.15)).Children(func() {
								ui.Text(c, "ARGON TIER").FontSize(9).FontWeight(700).TextColor(tc.Accent)
							})
						})
						ui.Text(c, "Reasoning & Coding").FontSize(10).TextColor(tc.TextMuted)
					})

					argonReset, _ := liveQuotaResetText(q.ArgonWeeklyReset, acc.LastUpdated, time.Now())
					renderQuotaProgressBar(c, tc, "Weekly Quota", q.ArgonWeeklyPercent, argonReset, true)

					if acc.IsActive {
						modelPaletteBtn := ui.Row(c).Height(24).Radius(5).Padding(0, 8).Gap(4).AlignItems(ui.Center).
							Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
						if modelPaletteBtn.Hovered() {
							modelPaletteBtn.Background(tc.ToolbarControlHover)
						}
						modelPaletteBtn.Children(func() {
							ui.Icon(c, icons.TablerSparkles).Width(12).Height(12).TextColor(tc.Accent)
							ui.Text(c, "Available in Model Palette (Cmd+P)").FontSize(10).FontWeight(500).TextColor(tc.Text)
						})
						if modelPaletteBtn.Clicked() {
							a.ShowModelPalette = true
							a.SelectedHarnessID = "agent-agy"
							a.syncAntigravityModelsToACP()
							a.invalidateUI()
						}
					}
				})
			}
		})

		// Error Message Banner (if any)
		if acc.StatusMessage != "" && acc.Status != "ok" {
			ui.Row(c).Padding(8, 12).Radius(6).Background(tc.Error.Alpha(0.1)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.25)).Children(func() {
				ui.Icon(c, icons.TablerAlertTriangle).Width(13).Height(13).TextColor(tc.Error)
				ui.Text(c, acc.StatusMessage).FontSize(11).TextColor(tc.Error)
			})
		}
	})
}

// renderQuotaProgressBar renders an individual quota gauge with percent fill and countdown text.
func renderQuotaProgressBar(c *ui.Context, tc theme.ThemeColors, label string, pct float64, resetsIn string, known bool) {
	if !known {
		ui.Column(c).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
				ui.Text(c, "Unavailable").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
			})
			ui.Box(c).FillWidth().Height(5).Radius(3).Background(tc.Border.Alpha(0.4))
			ui.Text(c, "Refresh to synchronize quota limits").FontSize(10).TextColor(tc.TextMuted)
		})
		return
	}

	color := tc.Success
	if pct <= 15 {
		color = tc.Error
	} else if pct <= 30 {
		color = tc.Warning
	}

	subtext := "Quota available"
	if pct <= 0 {
		color = tc.Error
		subtext = "Quota exhausted"
	} else if resetsIn != "" && !strings.HasPrefix(resetsIn, "Quota") {
		subtext = resetsIn
	}

	ui.Column(c).Gap(3).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(tc.Text)
			ui.Text(c, fmt.Sprintf("%.1f%%", pct)).FontSize(11).FontWeight(700).TextColor(color)
		})
		ui.Box(c).FillWidth().Height(5).Radius(3).Background(tc.Border.Alpha(0.6)).Children(func() {
			ui.Box(c).WidthPercent(float32(pct)).Height(5).Radius(3).Background(color)
		})
		ui.Text(c, subtext).FontSize(10).TextColor(color)
	})
}

// formatLastUpdated prints a human-readable duration since last update.
func formatLastUpdated(ts int64) string {
	if ts <= 0 {
		return "Never updated"
	}
	diff := time.Since(time.Unix(ts, 0))
	if diff < time.Minute {
		return "Updated just now"
	}
	if diff < time.Hour {
		return fmt.Sprintf("Updated %dm ago", int(diff.Minutes()))
	}
	if diff < 24*time.Hour {
		return fmt.Sprintf("Updated %dh ago", int(diff.Hours()))
	}
	return fmt.Sprintf("Updated %dd ago", int(diff.Hours()/24))
}

// ---------------------------------------------------------------------------
// Async Controller Actions
// ---------------------------------------------------------------------------

func (a *AppUI) refreshAllAntigravityAccountsAsync() {
	if a.Settings == nil {
		return
	}
	sm := a.Settings
	if sm.IsRefreshingQuota {
		return
	}
	sm.IsRefreshingQuota = true
	sm.AccountStatusMessage = ""
	a.invalidateUI()

	go func() {
		mgr := sm.AntigravityAccountMgr()
		_, err := mgr.RefreshAll()
		a.runOnUI(func() {
			sm.IsRefreshingQuota = false
			if err != nil {
				sm.AccountStatusMessage = fmt.Sprintf("Quota check failed: %v", err)
				a.queueToast(ui.Toast{Title: "Quota Check Failed", Description: err.Error(), Type: "warning"})
			} else {
				sm.AccountStatusMessage = ""
			}
			a.refreshQuotaForceAsync()
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) refreshSingleAntigravityAccountAsync(accountID string) {
	if a.Settings == nil {
		return
	}
	sm := a.Settings
	if sm.RefreshingAccountID != "" {
		return
	}
	sm.RefreshingAccountID = accountID
	sm.AccountStatusMessage = ""
	a.invalidateUI()

	go func() {
		mgr := sm.AntigravityAccountMgr()
		acc, err := mgr.RefreshAccount(accountID)
		a.runOnUI(func() {
			if sm.RefreshingAccountID == accountID {
				sm.RefreshingAccountID = ""
			}
			if err != nil {
				sm.AccountStatusMessage = fmt.Sprintf("Quota check failed: %v", err)
				a.queueToast(ui.Toast{Title: "Quota Check Failed", Description: err.Error(), Type: "warning"})
			} else {
				sm.AccountStatusMessage = ""
				if acc != nil && acc.IsActive {
					a.refreshQuotaForceAsync()
				}
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) importLocalAntigravityAccountAsync() {
	if a.Settings == nil {
		return
	}
	sm := a.Settings
	if sm.IsRefreshingQuota {
		return
	}
	sm.IsRefreshingQuota = true
	a.invalidateUI()

	go func() {
		mgr := sm.AntigravityAccountMgr()
		acc, err := mgr.ImportLocalAccount()
		a.runOnUI(func() {
			sm.IsRefreshingQuota = false
			if err != nil {
				sm.AccountStatusMessage = fmt.Sprintf("Import failed: %v", err)
				a.queueToast(ui.Toast{Title: "Import Failed", Description: err.Error(), Type: "error"})
			} else if acc != nil {
				sm.AccountStatusMessage = ""
				a.agyModelsFetched = false
				a.lastAgyModelsFetchAttempt = time.Time{}
				a.syncAntigravityModelsToACP()
				a.ensureAgyModelsFetchedAsync()
				a.refreshQuotaForceAsync()
				a.queueToast(ui.Toast{Title: "Account Imported", Description: acc.Email, Type: "success"})
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) switchAntigravityAccountAsync(accountID string) {
	a.performAntigravitySwitchAsync(accountID, "")
}

// safeSwitchAntigravityAccountFromChat stops the active session/process first,
// switches the local `agy` profile manually, and restarts the ACP session cleanly.
func (a *AppUI) safeSwitchAntigravityAccountFromChat(accountID, sessionID string) {
	a.performAntigravitySwitchAsync(accountID, sessionID)
}

func (a *AppUI) performAntigravitySwitchAsync(accountID, prioritySessionID string) {
	if a.Settings == nil {
		return
	}
	sm := a.Settings
	if sm.IsRefreshingQuota {
		return
	}
	mgr := sm.AntigravityAccountMgr()
	if mgr == nil {
		return
	}
	sm.IsRefreshingQuota = true
	sm.AccountStatusMessage = ""
	// Clear stale quota immediately so modal and footer never show the previous account's limits.
	a.quotaFetchGen++
	a.QuotaFetching = false
	a.QuotaData = nil
	a.invalidateUI()

	if a.Agent != nil {
		a.Agent.CancelStreaming()
	}

	go func() {
		if err := mgr.SetActive(accountID); err != nil {
			a.runOnUI(func() {
				sm.IsRefreshingQuota = false
				sm.AccountStatusMessage = fmt.Sprintf("Switch failed: %v", err)
				a.queueToast(ui.Toast{Title: "Account Switch Failed", Description: err.Error(), Type: "error"})
				a.refreshQuotaForceAsync()
				a.invalidateUI()
			})
			return
		}
		a.restartAllAntigravitySessionsSync(prioritySessionID)
		acc, refreshErr := mgr.RefreshAccount(accountID)
		a.runOnUI(func() {
			a.agyModelsFetched = false
			a.lastAgyModelsFetchAttempt = time.Time{}
			a.syncAntigravityModelsToACP()
			a.ensureAgyModelsFetchedAsync()
			a.refreshQuotaForceAsync()
			sm.IsRefreshingQuota = false
			email := accountID
			if acc != nil && acc.Email != "" {
				email = acc.Email
			}
			if refreshErr != nil {
				sm.AccountStatusMessage = fmt.Sprintf("Switched to %s (quota unavailable: %v)", email, refreshErr)
				a.queueToast(ui.Toast{Title: "Account Switched", Description: fmt.Sprintf("Now using %s (quota refresh pending)", email), Type: "warning"})
			} else {
				sm.AccountStatusMessage = ""
				a.queueToast(ui.Toast{Title: "Account Switched", Description: fmt.Sprintf("Now using %s", email), Type: "success"})
			}
			a.invalidateUI()
		})
	}()
}

// syncAntigravityModelsToACP synchronizes the available models from the active Antigravity
// account to the ACP agent definition, so the model picker palette immediately displays
// all supported models (including Gemini 4 Argon, Neon, etc.) without requiring a restart.
func (a *AppUI) syncAntigravityModelsToACP() {
	if a.Settings == nil || a.ACPMgr == nil || a.agyModelsFetched {
		return
	}
	mgr := a.Settings.AntigravityAccountMgr()
	if mgr == nil {
		return
	}
	activeAcc := mgr.ActiveAccount()
	if activeAcc == nil {
		return
	}
	models := activeAcc.AvailableModels
	if len(models) == 0 {
		if activeAcc.SupportsArgon() {
			models = quota.DefaultArgonModels()
		} else {
			models = quota.DefaultAntigravityModels()
		}
	}
	if len(models) > 0 {
		a.ACPMgr.UpdateAgentSupportedModels("agent-agy", models)
	}
}

func isAntigravityAgentID(agentID string) bool {
	id := strings.ToLower(strings.TrimSpace(agentID))
	return id == "agent-agy" || id == "agy" || strings.Contains(id, "agy") || strings.Contains(id, "antigravity")
}

// restartAllAntigravitySessionsSync restarts every running Antigravity (agy) ACP
// and CLI session so no background process retains the previous account's OAuth
// credentials in memory or writes them back to Keychain / ~/.gemini on refresh.
func (a *AppUI) restartAllAntigravitySessionsSync(prioritySessionID string) {
	if a.CLIMgr != nil {
		for _, sess := range a.CLIMgr.SortedSessions() {
			if sess == nil || sess.Status != "running" || sess.Terminal == nil || sess.Terminal.IsExited() {
				continue
			}
			cmd := strings.ToLower(sess.Command)
			if isAntigravityAgentID(sess.AgentID) || strings.Contains(cmd, "agy") {
				a.CLIMgr.RestartSession(sess.ID)
			}
		}
	}

	if a.Agent != nil {
		restarted := make(map[string]bool)
		if prioritySessionID != "" {
			_ = a.Agent.RestartACPSession(prioritySessionID)
			restarted[prioritySessionID] = true
		}
		for _, sess := range a.Agent.AllSessions() {
			if sess == nil || restarted[sess.ID] {
				continue
			}
			if isAntigravityAgentID(sess.AgentID) {
				_ = a.Agent.RestartACPSession(sess.ID)
				restarted[sess.ID] = true
			}
		}
	}
}

func (a *AppUI) removeAntigravityAccount(accountID string) {
	if a.Settings == nil {
		return
	}
	sm := a.Settings
	mgr := sm.AntigravityAccountMgr()
	wasActive := false
	if acc, ok := mgr.GetAccount(accountID); ok && acc != nil && acc.IsActive {
		wasActive = true
	}
	_ = mgr.RemoveAccount(accountID)
	if wasActive {
		a.quotaFetchGen++
		a.QuotaFetching = false
		a.QuotaData = nil
		a.refreshQuotaForceAsync()
	}
	a.invalidateUI()
}

func (a *AppUI) addAntigravityAccountAsync(input, label string) {
	if a.Settings == nil {
		return
	}
	sm := a.Settings
	sm.IsRefreshingQuota = true
	a.invalidateUI()

	go func() {
		mgr := sm.AntigravityAccountMgr()
		acc, err := mgr.AddAccount(input, label)
		a.runOnUI(func() {
			sm.IsRefreshingQuota = false
			if err != nil {
				sm.AccountStatusMessage = fmt.Sprintf("Failed to add profile: %v", err)
			} else {
				sm.NewAccountInput = ""
				sm.NewAccountLabel = ""
				sm.IsAddingAccount = false
				sm.AccountStatusMessage = ""
				if acc != nil && acc.IsActive {
					a.refreshQuotaForceAsync()
				}
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) startAntigravityOAuthAsync(label string) {
	if a.Settings == nil {
		return
	}
	sm := a.Settings
	mgr := sm.AntigravityAccountMgr()
	if mgr == nil {
		return
	}

	sm.IsOAuthFlowActive = true
	sm.OAuthFlowURL = ""
	sm.OAuthFlowStatus = "Starting browser sign-in..."
	sm.AccountStatusMessage = ""
	a.invalidateUI()

	go func() {
		acc, err := mgr.StartOAuthLogin(context.Background(), label, func(authURL string) {
			a.runOnUI(func() {
				sm.OAuthFlowURL = authURL
				sm.OAuthFlowStatus = "Waiting for authorization in browser..."
				a.invalidateUI()
			})
		})

		a.runOnUI(func() {
			sm.IsOAuthFlowActive = false
			sm.OAuthFlowURL = ""
			sm.OAuthFlowStatus = ""
			if err != nil {
				if err != context.Canceled {
					sm.AccountStatusMessage = fmt.Sprintf("OAuth error: %v", err)
				}
			} else if acc != nil {
				sm.IsAddingAccount = false
				sm.NewAccountLabel = ""
				sm.AccountStatusMessage = ""
				if acc.IsActive {
					a.refreshQuotaAsync()
				}
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) cancelAntigravityOAuth() {
	if a.Settings == nil {
		return
	}
	sm := a.Settings
	if mgr := sm.AntigravityAccountMgr(); mgr != nil {
		mgr.CancelOAuth()
	}
	sm.IsOAuthFlowActive = false
	sm.OAuthFlowURL = ""
	sm.OAuthFlowStatus = ""
	a.invalidateUI()
}
