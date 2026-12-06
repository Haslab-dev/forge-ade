package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Haslab-dev/RakitKode/llm"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/quota"
)

type providerPreset struct {
	ID       string
	Name     string
	Protocol string
	BaseURL  string
	Desc     string
	DefaultM string
}

var quickProviderPresets = []providerPreset{
	{
		ID:       "zai-coding",
		Name:     "Z.AI GLM Coding Plan",
		Protocol: "openai",
		BaseURL:  "https://api.z.ai/api/coding/paas/v4",
		Desc:     "Global GLM Coding Plan with 5h & weekly quota monitor",
		DefaultM: "glm-4.7, glm-4.5",
	},
	{
		ID:       "bigmodel-coding",
		Name:     "BigModel GLM Coding Plan (CN)",
		Protocol: "openai",
		BaseURL:  "https://open.bigmodel.cn/api/coding/paas/v4",
		Desc:     "China Mainland GLM Coding Plan & quota tracker",
		DefaultM: "glm-4.7, glm-4.5",
	},
	{
		ID:       "zhipu-glm",
		Name:     "Zhipu GLM API",
		Protocol: "openai",
		BaseURL:  "https://open.bigmodel.cn/api/paas/v4",
		Desc:     "Standard pay-as-you-go Zhipu GLM endpoint",
		DefaultM: "glm-4.5",
	},
	{
		ID:       "openai",
		Name:     "OpenAI",
		Protocol: "openai",
		BaseURL:  "https://api.openai.com/v1",
		Desc:     "GPT-4o, o3-mini, and OpenAI-compatible gateways",
		DefaultM: "gpt-4o, gpt-4o-mini",
	},
	{
		ID:       "anthropic",
		Name:     "Anthropic Claude",
		Protocol: "anthropic",
		BaseURL:  "https://api.anthropic.com/v1",
		Desc:     "Claude 3.7 / 3.5 Sonnet & Haiku via /v1/messages",
		DefaultM: "claude-3-7-sonnet, claude-3-5-sonnet-20241022",
	},
	{
		ID:       "deepseek",
		Name:     "DeepSeek",
		Protocol: "openai",
		BaseURL:  "https://api.deepseek.com/v1",
		Desc:     "DeepSeek Chat & DeepSeek Reasoner",
		DefaultM: "deepseek-chat, deepseek-reasoner",
	},
	{
		ID:       "openrouter",
		Name:     "OpenRouter",
		Protocol: "openai",
		BaseURL:  "https://openrouter.ai/api/v1",
		Desc:     "Unified API gateway across 100+ models",
		DefaultM: "",
	},
	{
		ID:       "ollama",
		Name:     "Ollama Local",
		Protocol: "openai",
		BaseURL:  "http://localhost:11434/v1",
		Desc:     "Local open-weights models on port 11434",
		DefaultM: "",
	},
}

func (a *AppUI) renderSettingsTabModels(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	profiles := settings.CopyProfiles(sm.GetProfiles())

	if sm.IsAddingProvider && sm.ProviderViewMode != "add" {
		sm.ProviderViewMode = "add"
	}

	switch sm.ProviderViewMode {
	case "add":
		a.renderProviderAddView(c, tc, sm, profiles)
		return
	case "detail":
		var selectedProfile *llm.ProviderProfile
		selectedIdx := -1
		for i := range profiles {
			if profiles[i].ID == sm.SelectedProviderID {
				selectedProfile = &profiles[i]
				selectedIdx = i
				break
			}
		}
		if selectedProfile != nil {
			a.renderProviderDetailView(c, tc, sm, profiles, selectedProfile, selectedIdx)
			return
		}
		sm.ProviderViewMode = ""
	}

	// Directory / Overview View (inspired by my-ai-router)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		settingsSectionHeader(c, tc, "Providers & Models", "Connect providers with your API key, test connections, sync models, and monitor GLM Coding Plan quota.")
		addBtn := ui.Row(c.Key("add-prov-btn")).Height(32).Radius(8).Padding(0, 12).Gap(6).
			AlignItems(ui.Center).Background(tc.Accent).Cursor(ui.CursorPointer)
		addBtn.Children(func() {
			ui.Icon(c, icons.TablerPlus).Width(13).Height(13).TextColor(tc.AccentForeground)
			ui.Text(c, "Add Custom Provider").FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground).NoWrap()
		})
		if addBtn.Clicked() {
			sm.ProviderViewMode = "add"
			sm.IsAddingProvider = true
			sm.NewProviderProtocol = "openai"
			sm.NewProviderName = ""
			sm.NewProviderBaseURL = ""
			sm.NewProviderAPIKey = ""
			sm.NewProviderInitialModel = ""
		}
	})

	// Search + Filter Bar
	if sm.ProviderFilterMode == "" {
		sm.ProviderFilterMode = "all"
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).Height(32).Radius(8).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
			ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.IconMuted)
			ui.TextInputBase(c.Key("prov-search-input"), &sm.ProviderSearchQuery).
				Placeholder("Search providers, URLs, or presets (e.g. zhipu, z.ai, openai)...").TextColor(tc.Text).Grow(1).FontSize(12)
		})
		for _, f := range []struct {
			id    string
			label string
		}{
			{"all", "All"},
			{"connected", fmt.Sprintf("In Use (%d)", len(profiles))},
			{"presets", "Quick Presets"},
		} {
			active := sm.ProviderFilterMode == f.id
			pill := ui.Row(c.Key("pfilter-"+f.id)).Height(32).Padding(0, 12).Radius(8).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if active {
				pill.Background(tc.Accent.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.6))
			} else {
				pill.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
			}
			pill.Children(func() {
				col := tc.TextMuted
				if active {
					col = tc.Accent
				}
				ui.Text(c, f.label).FontSize(11.5).FontWeight(600).TextColor(col).NoWrap()
			})
			if pill.Clicked() {
				sm.ProviderFilterMode = f.id
			}
		}
	})

	q := strings.ToLower(strings.TrimSpace(sm.ProviderSearchQuery))

	// Connected Providers ("In Use")
	if sm.ProviderFilterMode != "presets" {
		var matched []int
		for i, p := range profiles {
			if q == "" ||
				strings.Contains(strings.ToLower(p.Name), q) ||
				strings.Contains(strings.ToLower(p.BaseURL), q) ||
				strings.Contains(strings.ToLower(p.ID), q) {
				matched = append(matched, i)
			}
		}

		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, fmt.Sprintf("IN USE (%d)", len(matched))).FontSize(10.5).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted)
				ui.Text(c, "Click Configure to edit API key, pick active models, or inspect quota.").FontSize(11).TextColor(tc.TextMuted)
			})

			if len(matched) == 0 {
				settingsCard(c, tc, func() {
					ui.Column(c).Padding(12, 0).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "No connected providers match your filter").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
						ui.Text(c, "Pick a Quick Preset below or click Add Custom Provider.").FontSize(11.5).TextColor(tc.TextMuted)
					})
				})
			} else {
				for _, idx := range matched {
					prof := profiles[idx]
					a.renderProviderDirectoryCard(c, tc, sm, profiles, prof, idx)
				}
			}
		})
	}

	// Quick Setup Presets
	if sm.ProviderFilterMode != "connected" {
		var filteredPresets []providerPreset
		for _, pr := range quickProviderPresets {
			if q == "" ||
				strings.Contains(strings.ToLower(pr.Name), q) ||
				strings.Contains(strings.ToLower(pr.BaseURL), q) ||
				strings.Contains(strings.ToLower(pr.Desc), q) {
				filteredPresets = append(filteredPresets, pr)
			}
		}
		if len(filteredPresets) > 0 {
			ui.Column(c).Gap(8).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, "QUICK SETUP PRESETS").FontSize(10.5).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted)
					ui.Text(c, "1-click prefilled endpoint — just paste your API key.").FontSize(11).TextColor(tc.TextMuted)
				})
				for i := 0; i < len(filteredPresets); i += 2 {
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						a.renderProviderPresetCard(c, tc, sm, filteredPresets[i])
						if i+1 < len(filteredPresets) {
							a.renderProviderPresetCard(c, tc, sm, filteredPresets[i+1])
						} else {
							ui.Box(c).Grow(1)
						}
					})
				}
			})
		}
	}

	// Local LLMs Status Card
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Local LLMs (Ollama / LM Studio)").FontSize(12).FontWeight(600)
				ui.Box(c).Grow(1)
				if a.localLLMOnline() {
					Badge(c, tc, "ONLINE", tc.Success)
				} else {
					Badge(c, tc, "OFFLINE", tc.TextMuted)
				}
			})
			ui.Text(c, "ForgeADE automatically routes local prompts to Ollama (http://localhost:11434) and LM Studio (http://localhost:1234) when active.").
				FontSize(11).TextColor(tc.TextMuted)
		})
	})

	// Jev Tool Router Card (API key + enable/disable)
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, icons.TablerSparkles).Width(14).Height(14).TextColor(tc.Accent)
				ui.Text(c, "Jev Tool Router").FontSize(12).FontWeight(600)
				ui.Box(c).Grow(1)
				if sm.JevEnabled && strings.TrimSpace(sm.JevAPIKey) != "" {
					Badge(c, tc, "ENABLED", tc.Success)
				} else {
					Badge(c, tc, "DISABLED", tc.TextMuted)
				}
			})
			ui.Text(c, "Classifies intent per turn and routes only the relevant tool subset to the model — fewer hallucinated tools, less schema overhead. Falls back to the local neural router when the endpoint is unreachable.").
				FontSize(11).TextColor(tc.TextMuted)

			if !sm.JevDraftInit {
				sm.JevAPIKeyDraft = sm.JevAPIKey
				sm.JevDraftInit = true
			}

			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Text(c, "API Key").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				keyInput := ui.TextInput(c, &sm.JevAPIKeyDraft).Placeholder("Paste Jev API key...").Grow(1)
				_ = keyInput
				saveBtn := ui.PrimaryButton(c, "Save Key")
				if saveBtn.Clicked() {
					sm.SetJevConfig(sm.JevAPIKeyDraft, sm.JevEnabled)
				}
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				toggleBtn := ui.PrimaryButton(c, map[bool]string{true: "Disable", false: "Enable"}[sm.JevEnabled])
				if toggleBtn.Clicked() {
					sm.SetJevConfig(sm.JevAPIKey, !sm.JevEnabled)
				}
				status := "Routing off — full tool list is sent every turn."
				if sm.JevEnabled && strings.TrimSpace(sm.JevAPIKey) != "" {
					status = "Routing active — tool subset selected per turn."
				} else if sm.JevEnabled {
					status = "Enabled, but no API key set — paste a key first."
				}
				ui.Text(c, status).FontSize(11).TextColor(tc.TextMuted)
			})
		})
	})
}

func (a *AppUI) renderProviderDirectoryCard(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, profiles []llm.ProviderProfile, prof llm.ProviderProfile, idx int) {
	proto := providerProtocol(prof)
	hasKey := strings.TrimSpace(prof.APIKey) != ""
	isGLM := quota.IsGLMProvider(prof.ID, prof.Name, prof.BaseURL)
	activeModels := prof.SelectedModels
	allModels := prof.AvailableModels
	if len(allModels) == 0 {
		allModels = activeModels
	}

	card := ui.Column(c.Key("pcard-"+prof.ID)).Padding(14, 16).Gap(10).Radius(12).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
	card.Children(func() {
		// Top Header Row
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(34, 34).Radius(8).Background(tc.SurfaceRaised).
				BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				icons.RenderProviderIcon(c, proto, 18)
			})
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					dispName := prof.Name
					if strings.TrimSpace(dispName) == "" {
						dispName = prof.ID
					}
					ui.Text(c, dispName).FontSize(13.5).FontWeight(600).TextColor(tc.Text)
					Badge(c, tc, strings.ToUpper(proto), tc.Accent)
					if prof.Enabled {
						Badge(c, tc, "Enabled", tc.Success)
					} else {
						Badge(c, tc, "Disabled", tc.TextMuted)
					}
					if hasKey {
						Badge(c, tc, "KEY SET", tc.Success)
					} else {
						Badge(c, tc, "KEY MISSING", tc.Warning)
					}
					if isGLM {
						Badge(c, tc, "GLM QUOTA", tc.Info)
					}
				})
				ui.Text(c, prof.BaseURL).FontSize(11).TextColor(tc.TextMuted).SingleLine()
			})

			// Quick actions
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				openDetail := func() {
					sm.SelectedProviderID = prof.ID
					sm.EditingProfileID = prof.ID
					sm.EditProfileName = prof.Name
					sm.EditBaseURL = prof.BaseURL
					sm.EditAPIKey = prof.APIKey
					sm.ModelSearchQuery = ""
					sm.ProviderTestStatus = ""
					sm.ProviderTestMessage = ""
					sm.ProviderViewMode = "detail"
					if isGLM && (sm.GLMQuotas == nil || sm.GLMQuotas[prof.ID] == nil) {
						a.refreshGLMQuotaAsync(prof)
					}
				}

				cfgBtn := ui.Row(c.Key("pcfg-"+prof.ID)).Height(28).Padding(0, 10).Gap(5).Radius(7).
					AlignItems(ui.Center).Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35)).Cursor(ui.CursorPointer)
				cfgBtn.Children(func() {
					ui.Icon(c, icons.TablerSettings).Width(12).Height(12).TextColor(tc.Accent)
					ui.Text(c, "Configure").FontSize(11).FontWeight(600).TextColor(tc.Accent).NoWrap()
				})
				if cfgBtn.Clicked() {
					openDetail()
				}

				fetchBtn := ui.Row(c.Key("pfetch-"+prof.ID)).Size(28, 28).Radius(7).
					AlignItems(ui.Center).Justify(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
				fetchBtn.Children(func() {
					ui.Icon(c, icons.TablerRefresh).Width(13).Height(13).TextColor(tc.TextMuted)
				})
				if fetchBtn.Clicked() && !sm.IsFetchingModels {
					a.fetchProviderModelsAsync(prof.ID, prof.APIKey, prof.BaseURL, true)
				}

				enBtn := ui.Row(c.Key("pentog-"+prof.ID)).Height(28).Padding(0, 8).Radius(7).
					AlignItems(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
				enBtn.Children(func() {
					lbl := "Pause"
					if !prof.Enabled {
						lbl = "Enable"
					}
					ui.Text(c, lbl).FontSize(11).TextColor(tc.Text)
				})
				if enBtn.Clicked() {
					profiles[idx].Enabled = !profiles[idx].Enabled
					if err := sm.SaveProfiles(profiles); err != nil {
						c.AddToast(ui.Toast{Title: "Save Failed", Description: err.Error(), Type: "error"})
					}
				}

				delBtn := ui.Row(c.Key("pdel-"+prof.ID)).Size(28, 28).Radius(7).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				delBtn.Children(func() {
					ui.Icon(c, icons.TablerTrash).Width(13).Height(13).TextColor(tc.Error)
				})
				if delBtn.Clicked() {
					profID := prof.ID
					profName := prof.Name
					a.confirmDialogLabeled("Delete Provider?", fmt.Sprintf("“%s” and its configured credentials will be removed.", profName), "Delete", func() {
						if err := sm.DeleteProfile(profID); err != nil {
							a.queueToast(ui.Toast{Title: "Delete Failed", Description: err.Error(), Type: "error"})
						} else {
							a.queueToast(ui.Toast{Title: "Provider Deleted", Description: profName, Type: "info"})
						}
					}, nil)
				}
			})
		})

		// Models Strip
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Padding(8, 0, 0, 0).
			BorderWidth(1, 0, 0, 0).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
			ui.Text(c, fmt.Sprintf("Models (%d active / %d):", len(activeModels), len(allModels))).FontSize(11).TextColor(tc.TextMuted)
			if len(allModels) == 0 {
				ui.Text(c, "None yet — click Refresh or Configure to sync").FontSize(11).TextColor(tc.TextMuted)
			} else {
				previewList := activeModels
				if len(previewList) == 0 {
					previewList = allModels
				}
				limit := 5
				if len(previewList) < limit {
					limit = len(previewList)
				}
				for _, m := range previewList[:limit] {
					isAct := a.Agent != nil && a.Agent.ActiveModel == m
					chip := ui.Row(c.Key("pchip-"+prof.ID+"-"+m)).Padding(2, 7).Radius(5).BorderWidth(1)
					if isAct {
						chip.Background(tc.Success.Alpha(0.12)).BorderColor(tc.Success.Alpha(0.4))
					} else {
						chip.Background(tc.SurfaceRaised).BorderColor(tc.Border.Alpha(0.7))
					}
					chip.Children(func() {
						col := tc.Text
						if isAct {
							col = tc.Success
						}
						ui.Text(c, m).FontSize(10.5).TextColor(col).SingleLine()
					})
				}
				if len(previewList) > limit {
					ui.Text(c, fmt.Sprintf("+%d more", len(previewList)-limit)).FontSize(10.5).TextColor(tc.TextMuted)
				}
			}
		})
	})
}

func (a *AppUI) renderProviderPresetCard(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, pr providerPreset) {
	card := ui.Row(c.Key("preset-"+pr.ID)).Grow(1).Padding(12, 14).Gap(10).AlignItems(ui.Center).
		Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
	if card.Hovered() {
		card.BorderColor(tc.Accent.Alpha(0.6))
	}
	card.Children(func() {
		ui.Box(c).Size(30, 30).Radius(7).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			icons.RenderProviderIcon(c, pr.Protocol, 15)
		})
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, pr.Name).FontSize(12.5).FontWeight(600).TextColor(tc.Text).SingleLine()
			ui.Text(c, pr.Desc).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
		})
		connBtn := ui.Row(c.Key("preset-btn-"+pr.ID)).Height(26).Padding(0, 10).Radius(6).
			AlignItems(ui.Center).Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35))
		connBtn.Children(func() {
			ui.Text(c, "Connect").FontSize(11).FontWeight(600).TextColor(tc.Accent)
		})
	})
	if card.Clicked() {
		sm.ProviderViewMode = "add"
		sm.IsAddingProvider = true
		sm.NewProviderProtocol = pr.Protocol
		sm.NewProviderName = pr.Name
		sm.NewProviderBaseURL = pr.BaseURL
		sm.NewProviderAPIKey = ""
		sm.NewProviderInitialModel = pr.DefaultM
	}
}

func (a *AppUI) renderProviderAddView(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, profiles []llm.ProviderProfile) {
	backBtn := ui.Row(c.Key("prov-add-back")).Height(28).Padding(0, 8).Gap(6).Radius(6).
		AlignItems(ui.Center).Cursor(ui.CursorPointer)
	backBtn.Children(func() {
		ui.Icon(c, icons.TablerArrowLeft).Width(14).Height(14).TextColor(tc.TextMuted)
		ui.Text(c, "Back to all providers").FontSize(12).FontWeight(500).TextColor(tc.TextMuted)
	})
	if backBtn.Clicked() {
		sm.IsAddingProvider = false
		sm.ProviderViewMode = ""
		return
	}

	settingsCard(c, tc, func() {
		ui.Column(c).Gap(12).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "Connect Provider / Custom Endpoint").FontSize(16).FontWeight(600)
				ui.Text(c, "Save your API key & base URL, then fetch available models automatically.").
					FontSize(11.5).TextColor(tc.TextMuted)
			})

			// Protocol Selector
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "API Protocol").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				ui.Row(c).Gap(8).Children(func() {
					isOpenAI := sm.NewProviderProtocol != "anthropic"
					pOpenAI := ui.Row(c.Key("proto-openai")).Grow(1).Radius(8).Padding(8, 12).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if isOpenAI {
						pOpenAI.Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent)
					} else {
						pOpenAI.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
					}
					pOpenAI.Children(func() {
						icons.RenderProviderIcon(c, "openai", 16)
						ui.Column(c).Gap(1).Children(func() {
							ui.Text(c, "OpenAI Compatible").FontSize(11.5).FontWeight(600)
							ui.Text(c, "/v1/chat/completions").FontSize(9.5).TextColor(tc.TextMuted)
						})
					})
					if pOpenAI.Clicked() {
						sm.NewProviderProtocol = "openai"
					}

					pAnth := ui.Row(c.Key("proto-anthropic")).Grow(1).Radius(8).Padding(8, 12).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if !isOpenAI {
						pAnth.Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent)
					} else {
						pAnth.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
					}
					pAnth.Children(func() {
						icons.RenderProviderIcon(c, "anthropic", 16)
						ui.Column(c).Gap(1).Children(func() {
							ui.Text(c, "Anthropic Compatible").FontSize(11.5).FontWeight(600)
							ui.Text(c, "/v1/messages").FontSize(9.5).TextColor(tc.TextMuted)
						})
					})
					if pAnth.Clicked() {
						sm.NewProviderProtocol = "anthropic"
					}
				})
			})

			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "Display Name").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				ui.TextInput(c, &sm.NewProviderName).Placeholder("e.g. Z.AI GLM Coding Plan, OpenRouter, Ollama").Grow(1)
			})
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "Base URL").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				defURL := "https://api.openai.com/v1"
				if sm.NewProviderProtocol == "anthropic" {
					defURL = "https://api.anthropic.com/v1"
				}
				ui.TextInput(c, &sm.NewProviderBaseURL).Placeholder(defURL).Grow(1)
			})
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "API Key").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				ui.TextInput(c, &sm.NewProviderAPIKey).Password().Placeholder("sk-... (optional for local Ollama)").Grow(1)
			})
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "Initial Models (optional, comma-separated)").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				ui.TextInput(c, &sm.NewProviderInitialModel).Placeholder("e.g. glm-4.7, glm-4.5, gpt-4o").Grow(1)
			})

			ui.Row(c).Gap(8).Padding(4, 0, 0, 0).Children(func() {
				saveBtn := ui.PrimaryButton(c, "Connect Provider")
				if saveBtn.Clicked() {
					name := strings.TrimSpace(sm.NewProviderName)
					if name == "" {
						name = "Custom Gateway"
					}
					bURL := strings.TrimSpace(sm.NewProviderBaseURL)
					if bURL == "" {
						if sm.NewProviderProtocol == "anthropic" {
							bURL = "https://api.anthropic.com/v1"
						} else {
							bURL = "https://api.openai.com/v1"
						}
					}
					var models []string
					if sm.NewProviderInitialModel != "" {
						for _, m := range strings.Split(sm.NewProviderInitialModel, ",") {
							if tm := strings.TrimSpace(m); tm != "" {
								models = append(models, tm)
							}
						}
					}
					newID := fmt.Sprintf("prov-%d", time.Now().UnixMilli())
					newProf := llm.ProviderProfile{
						ID:              newID,
						Name:            name,
						APIKey:          strings.TrimSpace(sm.NewProviderAPIKey),
						BaseURL:         bURL,
						Enabled:         true,
						AvailableModels: models,
						SelectedModels:  models,
					}
					allProfs := append(profiles, newProf)
					if err := sm.SaveProfiles(allProfs); err != nil {
						c.AddToast(ui.Toast{Title: "Save Failed", Description: err.Error(), Type: "error"})
					} else {
						sm.SelectedProviderID = newID
						sm.EditingProfileID = newID
						sm.EditProfileName = newProf.Name
						sm.EditBaseURL = newProf.BaseURL
						sm.EditAPIKey = newProf.APIKey
						sm.IsAddingProvider = false
						sm.ProviderViewMode = "detail"
						sm.ProviderTestStatus = ""
						sm.ProviderTestMessage = ""
						if len(models) > 0 && a.Agent != nil {
							a.Agent.ActiveModel = models[0]
							if a.Engine != nil && a.Engine.LLMClient != nil {
								a.Engine.LLMClient.SetActiveModel(newID, models[0])
							}
						}
						if newProf.APIKey != "" {
							a.fetchProviderModelsAsync(newID, newProf.APIKey, newProf.BaseURL, false)
						}
						if quota.IsGLMProvider(newProf.ID, newProf.Name, newProf.BaseURL) {
							a.refreshGLMQuotaAsync(newProf)
						}
						c.AddToast(ui.Toast{Title: "Provider Connected", Description: name, Type: "success"})
					}
				}
				cancelBtn := ui.Button(c, "Cancel")
				if cancelBtn.Clicked() {
					sm.IsAddingProvider = false
					sm.ProviderViewMode = ""
				}
			})
		})
	})
}

func (a *AppUI) renderProviderDetailView(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, profiles []llm.ProviderProfile, selectedProfile *llm.ProviderProfile, selectedIdx int) {
	if sm.EditingProfileID != selectedProfile.ID {
		sm.EditingProfileID = selectedProfile.ID
		sm.EditProfileName = selectedProfile.Name
		sm.EditBaseURL = selectedProfile.BaseURL
		sm.EditAPIKey = selectedProfile.APIKey
		sm.ProviderTestStatus = ""
		sm.ProviderTestMessage = ""
	}
	proto := providerProtocol(*selectedProfile)
	hasKey := strings.TrimSpace(selectedProfile.APIKey) != ""
	isGLM := quota.IsGLMProvider(selectedProfile.ID, selectedProfile.Name, selectedProfile.BaseURL)

	backBtn := ui.Row(c.Key("prov-detail-back")).Height(28).Padding(0, 8).Gap(6).Radius(6).
		AlignItems(ui.Center).Cursor(ui.CursorPointer)
	backBtn.Children(func() {
		ui.Icon(c, icons.TablerArrowLeft).Width(14).Height(14).TextColor(tc.TextMuted)
		ui.Text(c, "Back to all providers").FontSize(12).FontWeight(500).TextColor(tc.TextMuted)
	})
	if backBtn.Clicked() {
		sm.ProviderViewMode = ""
		return
	}

	// Header Card
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(36, 36).Radius(8).Background(tc.SurfaceRaised).
					BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					icons.RenderProviderIcon(c, proto, 20)
				})
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, selectedProfile.Name).FontSize(15).FontWeight(600)
						Badge(c, tc, strings.ToUpper(proto), tc.Accent)
						if hasKey {
							Badge(c, tc, "KEY CONFIGURED", tc.Success)
						} else {
							Badge(c, tc, "KEY MISSING", tc.Warning)
						}
					})
					ui.Text(c, selectedProfile.BaseURL).FontSize(11).TextColor(tc.TextMuted)
				})

				// Enabled / Disabled Toggle
				enBtn := ui.Row(c.Key("entog-"+selectedProfile.ID)).Height(28).Radius(7).Padding(0, 10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if selectedProfile.Enabled {
					enBtn.Background(tc.Success.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Success.Alpha(0.35)).Children(func() {
						ui.Text(c, "Enabled").FontSize(11).FontWeight(600).TextColor(tc.Success)
					})
				} else {
					enBtn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.Text(c, "Disabled").FontSize(11).TextColor(tc.TextMuted)
					})
				}
				if enBtn.Clicked() {
					selectedProfile.Enabled = !selectedProfile.Enabled
					if err := sm.SaveProfiles(profiles); err != nil {
						selectedProfile.Enabled = !selectedProfile.Enabled
						c.AddToast(ui.Toast{Title: "Save Failed", Description: err.Error(), Type: "error"})
					}
				}

				// Test Connection Button
				testBtn := ui.Row(c.Key("test-prov-btn")).Height(28).Padding(0, 10).Gap(5).Radius(7).
					AlignItems(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
				testBtn.Children(func() {
					if sm.IsTestingProvider {
						ui.Spinner(c).Size(11, 11).Label("Testing")
					} else {
						ui.Icon(c, icons.TablerCheck).Width(12).Height(12).TextColor(tc.Accent)
					}
					ui.Text(c, "Test Connection").FontSize(11).FontWeight(600).TextColor(tc.Text)
				})
				if testBtn.Clicked() && !sm.IsTestingProvider {
					a.testProviderConnectionAsync(selectedProfile.ID, sm.EditAPIKey, sm.EditBaseURL)
				}

				// Delete Button
				delBtn := ui.Row(c.Key("delprov-"+selectedProfile.ID)).Height(28).Radius(7).Padding(0, 8).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				delBtn.Children(func() {
					ui.Icon(c, icons.TablerTrash).Width(12).Height(12).TextColor(tc.Error)
					ui.Text(c, "Delete").FontSize(11).TextColor(tc.Error)
				})
				if delBtn.Clicked() {
					profID := selectedProfile.ID
					profName := selectedProfile.Name
					a.confirmDialogLabeled("Delete Provider?", fmt.Sprintf("“%s” and its configured credentials will be removed.", profName), "Delete", func() {
						if err := sm.DeleteProfile(profID); err != nil {
							a.queueToast(ui.Toast{Title: "Delete Failed", Description: err.Error(), Type: "error"})
						} else {
							sm.EditingProfileID = ""
							sm.ProviderViewMode = ""
							a.queueToast(ui.Toast{Title: "Provider Deleted", Description: profName, Type: "info"})
						}
					}, nil)
				}
			})

			if sm.ProviderTestMessage != "" {
				bg := tc.Success.Alpha(0.10)
				brd := tc.Success.Alpha(0.35)
				col := tc.Success
				if sm.ProviderTestStatus == "error" {
					bg = tc.Error.Alpha(0.10)
					brd = tc.Error.Alpha(0.35)
					col = tc.Error
				}
				ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(bg).BorderWidth(1).BorderColor(brd).Children(func() {
					ui.Text(c, sm.ProviderTestMessage).FontSize(11.5).FontWeight(500).TextColor(col)
				})
			}
		})
	})

	// Credentials Card
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Text(c, "Credentials & Endpoint").FontSize(13).FontWeight(600)
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "Display Name").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				ui.TextInput(c, &sm.EditProfileName).Placeholder("Provider display name").Grow(1)
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, "Base URL").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
					ui.TextInput(c, &sm.EditBaseURL).Grow(1)
				})
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "API Key").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
						ui.Box(c).Grow(1)
						showKeyBtn := ui.Row(c).Gap(3).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						showKeyBtn.Children(func() {
							ic := icons.TablerEye
							txt := "Show"
							if sm.ShowAPIKey {
								ic = icons.TablerEyeOff
								txt = "Hide"
							}
							ui.Icon(c, ic).Width(11).Height(11).TextColor(tc.IconMuted)
							ui.Text(c, txt).FontSize(10).TextColor(tc.TextMuted)
						})
						if showKeyBtn.Clicked() {
							sm.ShowAPIKey = !sm.ShowAPIKey
						}
					})
					keyInput := ui.TextInput(c, &sm.EditAPIKey).Placeholder("Enter API Key...").Grow(1)
					if !sm.ShowAPIKey {
						keyInput.Password()
					}
				})
			})
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1)
				saveBtn := ui.PrimaryButton(c, "Save API Key & Credentials")
				if saveBtn.Clicked() && selectedIdx >= 0 && selectedIdx < len(profiles) {
					if n := strings.TrimSpace(sm.EditProfileName); n != "" {
						profiles[selectedIdx].Name = n
					}
					profiles[selectedIdx].BaseURL = strings.TrimSpace(sm.EditBaseURL)
					profiles[selectedIdx].APIKey = strings.TrimSpace(sm.EditAPIKey)
					if err := sm.SaveProfiles(profiles); err != nil {
						c.AddToast(ui.Toast{Title: "Save Failed", Description: err.Error(), Type: "error"})
					} else {
						if sm.Provider == profiles[selectedIdx].ID {
							sm.BaseURL = profiles[selectedIdx].BaseURL
							sm.APIKey = profiles[selectedIdx].APIKey
						}
						if quota.IsGLMProvider(profiles[selectedIdx].ID, profiles[selectedIdx].Name, profiles[selectedIdx].BaseURL) {
							a.refreshGLMQuotaAsync(profiles[selectedIdx])
						}
						c.AddToast(ui.Toast{Title: "Credentials Saved", Description: profiles[selectedIdx].Name, Type: "success"})
					}
				}
			})
		})
	})

	// Zhipu / Z.AI Coding Plan Quota Tracker Card (shown right here!)
	if isGLM {
		a.renderGLMQuotaCard(c, tc, sm, *selectedProfile)
	}

	// Available Models Card
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("Available Models (%d active / %d)", len(selectedProfile.SelectedModels), len(selectedProfile.AvailableModels))).
					FontSize(13).FontWeight(600)
				ui.Box(c).Grow(1)

				fetchBtn := ui.Row(c.Key("fetch-models-btn")).Radius(7).Padding(4, 10).Gap(5).
					AlignItems(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
				fetchBtn.Children(func() {
					if sm.IsFetchingModels {
						ui.Spinner(c).Size(11, 11).Label("Fetching")
					} else {
						ui.Icon(c, icons.TablerRefresh).Width(12).Height(12).TextColor(tc.Success)
					}
					ui.Text(c, "Fetch Models").FontSize(11.5).FontWeight(600)
				})
				if fetchBtn.Clicked() && !sm.IsFetchingModels {
					a.fetchProviderModelsAsync(selectedProfile.ID, sm.EditAPIKey, sm.EditBaseURL, true)
				}
			})

			ui.Row(c).Height(32).Radius(8).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Icon(c, icons.TablerSearch).Width(12).Height(12).TextColor(tc.IconMuted)
				ui.TextInput(c, &sm.ModelSearchQuery).Placeholder("Search models (e.g. glm-4.7, glm-5, gpt, claude)...").Grow(1)
			})

			modelsList := selectedProfile.AvailableModels
			if len(modelsList) == 0 {
				modelsList = selectedProfile.SelectedModels
			}
			var filtered []string
			q := strings.TrimSpace(strings.ToLower(sm.ModelSearchQuery))
			for _, m := range modelsList {
				if q == "" || strings.Contains(strings.ToLower(m), q) {
					filtered = append(filtered, m)
				}
			}

			saveProfiles := func() {
				if selectedIdx >= 0 && selectedIdx < len(profiles) {
					profiles[selectedIdx] = *selectedProfile
					if err := sm.SaveProfiles(profiles); err != nil {
						c.AddToast(ui.Toast{Title: "Save Failed", Description: err.Error(), Type: "error"})
					}
				}
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%d models shown", len(filtered))).FontSize(11).TextColor(tc.TextMuted)
				ui.Box(c).Grow(1)
				selAll := ui.Text(c, "Select all").FontSize(11).FontWeight(600).TextColor(tc.Success).Cursor(ui.CursorPointer)
				if selAll.Clicked() {
					selectedProfile.SelectedModels = append([]string(nil), filtered...)
					saveProfiles()
				}
				ui.Text(c, " · ").FontSize(11).TextColor(tc.TextMuted)
				deselAll := ui.Text(c, "Deselect all").FontSize(11).TextColor(tc.TextMuted).Cursor(ui.CursorPointer)
				if deselAll.Clicked() {
					selectedProfile.SelectedModels = nil
					saveProfiles()
				}
			})

			ui.Scroll(c).Height(240).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					if len(filtered) == 0 {
						ui.Text(c, "No models found. Click Fetch Models above or add a model ID below.").
							FontSize(11.5).TextColor(tc.TextMuted).Padding(12, 0)
					} else {
						for _, mName := range filtered {
							m := mName
							isSelected := false
							for _, smm := range selectedProfile.SelectedModels {
								if smm == m {
									isSelected = true
									break
								}
							}
							isCurrentActive := a.Agent != nil && a.Agent.ActiveModel == m

							mRow := ui.Row(c.Key("modrow-"+m)).Height(30).Radius(7).Padding(0, 10).Gap(8).AlignItems(ui.Center)
							if isCurrentActive {
								mRow.Background(tc.Success.Alpha(0.08)).BorderWidth(1).BorderColor(tc.Success.Alpha(0.3))
							} else {
								mRow.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.5))
							}
							mRow.Children(func() {
								chk := ui.Row(c.Key("chk-"+m)).Size(15, 15).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
								if isSelected {
									chk.Background(tc.Success).Children(func() {
										ui.Icon(c, icons.TablerCheck).Width(10).Height(10).TextColor(tc.SuccessForeground)
									})
								} else {
									chk.BorderWidth(1).BorderColor(tc.Border)
								}
								if chk.Clicked() {
									if isSelected {
										var nsm []string
										for _, smm := range selectedProfile.SelectedModels {
											if smm != m {
												nsm = append(nsm, smm)
											}
										}
										selectedProfile.SelectedModels = nsm
									} else {
										selectedProfile.SelectedModels = append(selectedProfile.SelectedModels, m)
									}
									saveProfiles()
								}

								setActiveModel := func(targetModel string) {
									if a.Agent != nil {
										a.Agent.ActiveModel = targetModel
										a.Agent.ActiveProvider = selectedProfile.ID
										a.Agent.ActiveAgentID = "agent-internal"
										a.Agent.ActiveAgentType = "internal"
										if sess := a.Agent.ActiveSession(); sess != nil {
											sess.Model = targetModel
											sess.Provider = selectedProfile.ID
											sess.AgentID = "agent-internal"
											sess.AgentType = "internal"
											a.Agent.SaveSessionToDisk(sess)
										}
									}
									a.SelectedAgentModel = targetModel
									a.SelectedHarnessID = "agent-internal"
									a.SelectedAgentID = "agent-internal"
									if a.Settings != nil {
										a.Settings.Model = targetModel
										a.Settings.Provider = selectedProfile.ID
										a.Settings.BaseURL = selectedProfile.BaseURL
										a.Settings.APIKey = selectedProfile.APIKey
									}
									if a.Engine != nil && a.Engine.LLMClient != nil {
										a.Engine.LLMClient.SetActiveModel(selectedProfile.ID, targetModel)
									}
									c.AddToast(ui.Toast{Title: "Active Model Set", Description: fmt.Sprintf("%s (%s)", targetModel, selectedProfile.Name), Type: "info"})
									a.invalidateUI()
								}

								txt := ui.Text(c, m).FontSize(11.5).FontWeight(500).Grow(1).SingleLine().Cursor(ui.CursorPointer)
								if isCurrentActive {
									txt.TextColor(tc.Success).FontWeight(600)
								}
								if txt.Clicked() {
									setActiveModel(m)
								}

								if isCurrentActive {
									Badge(c, tc, "ACTIVE", tc.Success)
								} else {
									setActBtn := ui.Row(c.Key("setact-"+m)).Radius(5).Padding(2, 8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
									if setActBtn.Hovered() {
										setActBtn.Background(tc.Text.Alpha(0.06))
									}
									setActBtn.Children(func() {
										ui.Text(c, "Set Active").FontSize(10.5).TextColor(tc.TextMuted)
									})
									if setActBtn.Clicked() {
										setActiveModel(m)
									}
								}

								delMBtn := ui.Row(c.Key("delm-"+m)).Size(20, 20).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
								delMBtn.Children(func() {
									ui.Icon(c, icons.TablerX).Width(10).Height(10).TextColor(tc.IconMuted)
								})
								if delMBtn.Clicked() {
									var nam, nsm []string
									for _, am := range selectedProfile.AvailableModels {
										if am != m {
											nam = append(nam, am)
										}
									}
									for _, smm := range selectedProfile.SelectedModels {
										if smm != m {
											nsm = append(nsm, smm)
										}
									}
									selectedProfile.AvailableModels = nam
									selectedProfile.SelectedModels = nsm
									saveProfiles()
								}
							})
						}
					}
				})
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &sm.NewModelName).Placeholder("Add model ID manually (e.g. glm-4.7, qwen-2.5-coder)...").Grow(1)
				addMBtn := ui.Button(c, "Add Model")
				if addMBtn.Clicked() && strings.TrimSpace(sm.NewModelName) != "" {
					mNew := strings.TrimSpace(sm.NewModelName)
					selectedProfile.AvailableModels = append(selectedProfile.AvailableModels, mNew)
					selectedProfile.SelectedModels = append(selectedProfile.SelectedModels, mNew)
					sm.NewModelName = ""
					saveProfiles()
					c.AddToast(ui.Toast{Title: "Model Added", Description: mNew, Type: "success"})
				}
			})
		})
	})
}

func (a *AppUI) fetchProviderModelsAsync(profID, apiKey, baseURL string, notify bool) {
	sm := a.Settings
	if sm == nil {
		return
	}
	sm.IsFetchingModels = true
	go func() {
		var (
			models   []string
			fetchErr error
		)
		if a.Engine != nil && a.Engine.LLMClient != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			models, fetchErr = a.Engine.LLMClient.FetchModels(ctx, apiKey, baseURL)
		}
		a.runOnUI(func() {
			sm.IsFetchingModels = false
			switch {
			case fetchErr != nil:
				if notify {
					a.queueToast(ui.Toast{Title: "Fetch Error", Description: fetchErr.Error(), Type: "error"})
				}
			case len(models) == 0:
				if notify {
					a.queueToast(ui.Toast{Title: "No Models", Description: "The provider returned no models", Type: "error"})
				}
			default:
				allP := settings.CopyProfiles(sm.GetProfiles())
				for idx := range allP {
					if allP[idx].ID == profID {
						allP[idx].AvailableModels = models
						if len(allP[idx].SelectedModels) == 0 {
							allP[idx].SelectedModels = append([]string(nil), models...)
						}
						break
					}
				}
				if err := sm.SaveProfiles(allP); err != nil {
					if notify {
						a.queueToast(ui.Toast{Title: "Save Failed", Description: err.Error(), Type: "error"})
					}
				} else if notify {
					a.queueToast(ui.Toast{Title: "Models Synced", Description: fmt.Sprintf("Discovered %d models", len(models)), Type: "success"})
				}
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) testProviderConnectionAsync(profID, apiKey, baseURL string) {
	sm := a.Settings
	if sm == nil {
		return
	}
	sm.IsTestingProvider = true
	sm.ProviderTestStatus = ""
	sm.ProviderTestMessage = ""
	go func() {
		start := time.Now()
		var (
			models   []string
			fetchErr error
		)
		if a.Engine != nil && a.Engine.LLMClient != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			models, fetchErr = a.Engine.LLMClient.FetchModels(ctx, apiKey, baseURL)
		}
		elapsed := time.Since(start).Round(time.Millisecond)
		a.runOnUI(func() {
			sm.IsTestingProvider = false
			if fetchErr != nil {
				sm.ProviderTestStatus = "error"
				sm.ProviderTestMessage = fmt.Sprintf("Connection failed (%s): %v", elapsed, fetchErr)
			} else {
				sm.ProviderTestStatus = "ok"
				sm.ProviderTestMessage = fmt.Sprintf("Connected in %s — %d models available.", elapsed, len(models))
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) refreshGLMQuotaAsync(prof llm.ProviderProfile) {
	sm := a.Settings
	if sm == nil {
		return
	}
	sm.GLMQuotaRefreshingID = prof.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		res := quota.FetchGLMQuota(ctx, prof.ID, prof.Name, prof.BaseURL, prof.APIKey)
		a.runOnUI(func() {
			if sm.GLMQuotas == nil {
				sm.GLMQuotas = make(map[string]*quota.GLMQuotaResult)
			}
			sm.GLMQuotas[prof.ID] = res
			if sm.GLMQuotaRefreshingID == prof.ID {
				sm.GLMQuotaRefreshingID = ""
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) renderGLMQuotaCard(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, prof llm.ProviderProfile) {
	var data *quota.GLMQuotaResult
	if sm.GLMQuotas != nil {
		data = sm.GLMQuotas[prof.ID]
	}
	loading := sm.GLMQuotaRefreshingID == prof.ID

	settingsCard(c, tc, func() {
		ui.Column(c).Gap(10).Children(func() {
			// Header row
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(30, 30).Radius(8).Background(tc.Accent.Alpha(0.12)).
						BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35)).
						AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerCpu).Width(15).Height(15).TextColor(tc.Accent)
					})
					ui.Column(c).Gap(1).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, fmt.Sprintf("GLM Coding Plan Quota — %s", prof.Name)).FontSize(13).FontWeight(600)
							if loading {
								Badge(c, tc, "Checking...", tc.Info)
							} else if data != nil && data.UpstreamOK {
								Badge(c, tc, "Live", tc.Success)
							} else if data != nil {
								Badge(c, tc, "Unavailable", tc.Warning)
							}
						})
						ui.Text(c, "5-hour rolling window, weekly token pool & MCP/web tool quota.").FontSize(11).TextColor(tc.TextMuted)
					})
				})

				refBtn := ui.Row(c.Key("glm-refresh-"+prof.ID)).Height(28).Padding(0, 10).Gap(5).Radius(7).
					AlignItems(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
				refBtn.Children(func() {
					if loading {
						ui.Spinner(c).Size(11, 11).Label("Refreshing")
					} else {
						ui.Icon(c, icons.TablerRefresh).Width(12).Height(12).TextColor(tc.Accent)
					}
					ui.Text(c, "Refresh Quota").FontSize(11).FontWeight(600)
				})
				if refBtn.Clicked() && !loading {
					a.refreshGLMQuotaAsync(prof)
				}
			})

			if data == nil && !loading {
				ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(tc.Canvas.Alpha(0.5)).
					BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
					ui.Text(c, "Click Refresh Quota to fetch live 5-hour & weekly coding plan limits from "+quota.ResolveGLMQuotaURL(prof.BaseURL)).
						FontSize(11).TextColor(tc.TextMuted)
				})
			} else if data != nil && !data.UpstreamOK && data.UpstreamError != "" {
				ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(tc.Warning.Alpha(0.10)).
					BorderWidth(1).BorderColor(tc.Warning.Alpha(0.35)).Children(func() {
					ui.Text(c, fmt.Sprintf("Quota monitor returned %s (%s)", data.UpstreamError, data.Endpoint)).
						FontSize(11).TextColor(tc.Warning)
				})
			} else if data != nil && len(data.Limits) > 0 {
				now := time.Now()
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					for idx, item := range data.Limits {
						pct := item.Percentage
						if pct < 0 {
							pct = 0
						}
						if pct > 100 {
							pct = 100
						}
						barCol := tc.Accent
						if pct >= 90 {
							barCol = tc.Error
						} else if pct >= 70 {
							barCol = tc.Warning
						}
						label := quota.FormatGLMLimitLabel(item, idx)
						resetStr := quota.FormatGLMResetCountdown(item.NextResetTime, now)

						ui.Column(c.Key(fmt.Sprintf("glm-lim-%s-%d", prof.ID, idx))).Grow(1).Padding(10, 12).Gap(6).
							Radius(8).Background(tc.Canvas.Alpha(0.5)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75)).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
								ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(tc.Text)
								ui.Text(c, fmt.Sprintf("%.1f%%", pct)).FontSize(11.5).FontWeight(700).TextColor(barCol)
							})
							// Progress Bar
							ui.Box(c).FillWidth().Height(6).Radius(3).Background(tc.SurfaceRaised).Clip().Children(func() {
								if pct > 0 {
									ui.Box(c).WidthPercent(float32(pct)).Height(6).Radius(3).Background(barCol)
								}
							})
							ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
								var usageText string
								if item.Usage > 0 {
									usageText = fmt.Sprintf("%.0f / %.0f", item.CurrentValue, item.Usage)
								} else if item.Remaining > 0 {
									usageText = fmt.Sprintf("%.0f remaining", item.Remaining)
								} else {
									usageText = "Active window"
								}
								ui.Text(c, usageText).FontSize(10.5).TextColor(tc.TextMuted)
								if resetStr != "" {
									ui.Text(c, resetStr).FontSize(10.5).TextColor(tc.TextMuted)
								}
							})
						})
					}
				})
			} else if data != nil && data.UpstreamOK {
				ui.Text(c, "Quota monitor connected, no active limit windows returned.").FontSize(11).TextColor(tc.TextMuted)
			}
		})
	})
}
