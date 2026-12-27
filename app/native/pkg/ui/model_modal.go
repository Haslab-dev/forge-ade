package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Haslab-dev/RakitKode/llm"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/core/quota"
)

// ModelMetadata describes a model option for selection.
type ModelMetadata struct {
	ID            string
	DisplayName   string
	Provider      string
	ProviderID    string
	ProviderKey   string
	HarnessID     string
	HarnessName   string
	ContextWindow string
	IsLocal       bool
}

// Built-in Internal Engine Models. Left empty so only configured providers and models are used.
var defaultInternalModels = []ModelMetadata{}

// renderModelProviderPaletteModal renders ForgeADE's full ModelProviderPaletteModal dialog.
func (a *AppUI) renderModelProviderPaletteModal(c *ui.Context) {
	if !a.ShowModelPalette {
		return
	}
	tc := a.ThemeMgr.Colors()

	if a.SelectedHarnessID == "" {
		a.SelectedHarnessID = "agent-internal"
	}
	if a.SelectedProviderTab == "" {
		a.SelectedProviderTab = "all"
	}

	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowModelPalette = false
		a.ModelPaletteTargetBotID = ""
		return
	}

	// Harness definitions
	type harnessDef struct {
		ID        string
		Name      string
		Icon      string
		IsCurrent bool
	}
	harnesses := []harnessDef{
		{ID: "agent-internal", Name: "ForgeADE Internal", Icon: "forge-ade", IsCurrent: a.SelectedHarnessID == "agent-internal"},
	}
	if a.ACPMgr != nil {
		for _, ag := range a.ACPMgr.Agents {
			// Hide unavailable ACP agents entirely — only installed/ready
			// agents are selectable in the palette.
			if ag.ID != "agent-internal" && !ag.Available {
				continue
			}
			if ag.ID != "agent-internal" {
				harnesses = append(harnesses, harnessDef{
					ID:        ag.ID,
					Name:      ag.Name,
					Icon:      ag.Type,
					IsCurrent: a.SelectedHarnessID == ag.ID,
				})
			}
		}
	}

	// If the selected harness is hidden (unavailable agent), fall back to internal.
	foundSelected := false
	for _, h := range harnesses {
		if h.ID == a.SelectedHarnessID {
			foundSelected = true
			break
		}
	}
	if !foundSelected {
		a.SelectedHarnessID = "agent-internal"
		for i := range harnesses {
			harnesses[i].IsCurrent = harnesses[i].ID == "agent-internal"
		}
	}

	// Filter models by search or selected harness & provider
	search := strings.TrimSpace(strings.ToLower(a.ModelSearchQuery))
	var visibleModels []ModelMetadata
	isSearching := search != ""

	// Build configured internal models
	var internalModels []ModelMetadata
	seenInternal := make(map[string]bool)
	addInternalModel := func(m ModelMetadata) {
		key := fmt.Sprintf("%s::%s", m.ProviderID, m.ID)
		if m.ProviderID == "" {
			key = fmt.Sprintf("%s::%s", m.Provider, m.ID)
		}
		if !seenInternal[key] {
			seenInternal[key] = true
			internalModels = append(internalModels, m)
		}
	}

	// 1. Load models from all Custom Provider Profiles configured in Settings (e.g. Kenari, Zhipu, Ollama, OpenAI, Anthropic)
	if a.Settings != nil {
		for _, prof := range a.Settings.GetProfiles() {
			if !prof.Enabled && len(a.Settings.GetProfiles()) > 1 {
				continue
			}
			proto := "openai"
			if strings.Contains(strings.ToLower(prof.BaseURL), "anthropic") || strings.EqualFold(prof.ID, "anthropic") {
				proto = "anthropic"
			}
			provName := prof.Name
			if provName == "" {
				provName = prof.ID
			}
			// Load selected models from this profile (respecting user's selection)
			// Only fall back to AvailableModels if SelectedModels is empty
			modelsToAdd := prof.SelectedModels
			if len(modelsToAdd) == 0 {
				modelsToAdd = prof.AvailableModels
			}
			for _, mName := range modelsToAdd {
				addInternalModel(ModelMetadata{
					ID:            mName,
					DisplayName:   mName,
					Provider:      provName,
					ProviderID:    prof.ID,
					ProviderKey:   proto,
					HarnessID:     "agent-internal",
					HarnessName:   "ForgeADE Internal",
					ContextWindow: provName,
				})
			}
		}
	}

	// 2. Active configured model in Settings
	if a.Settings != nil && a.Settings.Model != "" {
		provName := a.Settings.Provider
		if provName == "" {
			provName = "Configured"
		}
		provID := a.Settings.SelectedProviderID
		if provID == "" {
			provID = a.Settings.Provider
		}
		addInternalModel(ModelMetadata{
			ID:            a.Settings.Model,
			DisplayName:   a.Settings.Model,
			Provider:      provName,
			ProviderID:    provID,
			ProviderKey:   a.Settings.Provider,
			HarnessID:     "agent-internal",
			HarnessName:   "ForgeADE Internal",
			ContextWindow: "Configured",
		})
	}

	// 3. Engine LLMClient active config model
	if a.Engine != nil && a.Engine.LLMClient != nil {
		cfg := a.Engine.LLMClient.GetConfig()
		if cfg.Model != "" {
			addInternalModel(ModelMetadata{
				ID:            cfg.Model,
				DisplayName:   cfg.Model,
				Provider:      cfg.ProviderID,
				ProviderID:    cfg.ProviderID,
				ProviderKey:   cfg.ProviderID,
				HarnessID:     "agent-internal",
				HarnessName:   "ForgeADE Internal",
				ContextWindow: "Active",
			})
		}
	}

	// 4. Agent available models
	if a.Agent != nil {
		for _, m := range a.Agent.AvailableModels {
			addInternalModel(ModelMetadata{
				ID:            m,
				DisplayName:   m,
				Provider:      "custom",
				ProviderID:    "custom",
				ProviderKey:   "custom",
				HarnessID:     "agent-internal",
				HarnessName:   "ForgeADE Internal",
				ContextWindow: "Custom",
			})
		}
	}
	for _, m := range defaultInternalModels {
		addInternalModel(m)
	}

	// If internal models are empty and user hasn't explicitly picked a harness, default to first ACP harness
	if len(internalModels) == 0 && (a.SelectedHarnessID == "" || a.SelectedHarnessID == "agent-internal") && len(harnesses) > 1 {
		a.SelectedHarnessID = harnesses[1].ID
		for i := range harnesses {
			harnesses[i].IsCurrent = (harnesses[i].ID == a.SelectedHarnessID)
		}
	}

	getAgentModels := func(ag agent.ACPAgentDefinition) []string {
		models := ag.SupportedModels
		if ag.ID == "agent-agy" {
			a.ensureAgyModelsFetchedAsync()
			if !a.agyModelsFetched && a.Settings != nil {
				if acctMgr := a.Settings.AntigravityAccountMgr(); acctMgr != nil {
					if activeAcc := acctMgr.ActiveAccount(); activeAcc != nil {
						if len(activeAcc.AvailableModels) > len(models) {
							models = activeAcc.AvailableModels
						} else if activeAcc.SupportsArgon() && len(quota.DefaultArgonModels()) > len(models) {
							models = quota.DefaultArgonModels()
						}
					}
				}
			}
		}
		return models
	}

	if isSearching {
		for _, m := range internalModels {
			if strings.Contains(strings.ToLower(m.DisplayName), search) ||
				strings.Contains(strings.ToLower(m.ID), search) ||
				strings.Contains(strings.ToLower(m.Provider), search) ||
				strings.Contains(strings.ToLower(m.ProviderID), search) {
				visibleModels = append(visibleModels, m)
			}
		}
		if a.ACPMgr != nil {
			for _, ag := range a.ACPMgr.Agents {
				if !ag.Available {
					continue
				}
				for _, sm := range getAgentModels(ag) {
					if strings.Contains(strings.ToLower(sm), search) ||
						strings.Contains(strings.ToLower(ag.Name), search) {
						visibleModels = append(visibleModels, ModelMetadata{
							ID:            sm,
							DisplayName:   sm,
							Provider:      ag.Name,
							ProviderID:    ag.ID,
							ProviderKey:   ag.Type,
							HarnessID:     ag.ID,
							HarnessName:   ag.Name,
							ContextWindow: "ACP",
						})
					}
				}
			}
		}
	} else if a.SelectedHarnessID == "agent-internal" {
		tabLower := strings.ToLower(a.SelectedProviderTab)
		for _, m := range internalModels {
			mProv := strings.ToLower(m.Provider)
			mPID := strings.ToLower(m.ProviderID)
			mKey := strings.ToLower(m.ProviderKey)
			mID := strings.ToLower(m.ID)
			matches := tabLower == "all" ||
				strings.EqualFold(m.Provider, a.SelectedProviderTab) ||
				strings.EqualFold(m.ProviderID, a.SelectedProviderTab) ||
				strings.EqualFold(m.ProviderKey, a.SelectedProviderTab) ||
				(tabLower == "anthropic" && (strings.Contains(mID, "claude") || strings.Contains(mProv, "anthropic") || strings.Contains(mPID, "anthropic"))) ||
				(tabLower == "openai" && (strings.Contains(mID, "gpt") || strings.Contains(mKey, "openai") || strings.Contains(mProv, "openai") || strings.Contains(mPID, "openai"))) ||
				(tabLower == "google" || tabLower == "gemini") && (strings.Contains(mID, "gemini") || strings.Contains(mProv, "gemini") || strings.Contains(mProv, "google") || strings.Contains(mPID, "google")) ||
				(tabLower == "deepseek" && (strings.Contains(mID, "deepseek") || strings.Contains(mProv, "deepseek") || strings.Contains(mPID, "deepseek"))) ||
				(tabLower == "ollama" && (strings.Contains(mProv, "ollama") || strings.Contains(mPID, "ollama") || m.IsLocal))
			if matches {
				visibleModels = append(visibleModels, m)
			}
		}
	} else {
		// Selected an external ACP agent
		if a.ACPMgr != nil {
			for _, ag := range a.ACPMgr.Agents {
				if ag.ID == a.SelectedHarnessID {
					models := getAgentModels(ag)
					for _, sm := range models {
						visibleModels = append(visibleModels, ModelMetadata{
							ID:            sm,
							DisplayName:   sm,
							Provider:      ag.Name,
							ProviderID:    ag.ID,
							ProviderKey:   ag.Type,
							HarnessID:     ag.ID,
							HarnessName:   ag.Name,
							ContextWindow: "ACP",
						})
					}
					if len(models) == 0 && ag.Model != "" {
						visibleModels = append(visibleModels, ModelMetadata{
							ID:            ag.Model,
							DisplayName:   ag.Model,
							Provider:      ag.Name,
							ProviderID:    ag.ID,
							ProviderKey:   ag.Type,
							HarnessID:     ag.ID,
							HarnessName:   ag.Name,
							ContextWindow: "ACP",
						})
					}
					break
				}
			}
		}
	}

	selectModel := func(m ModelMetadata) {
		a.applyModelSelection(m.HarnessID, m.ProviderID, m.Provider, m.DisplayName)
		// Keep the modal open so the user can still adjust reasoning effort
		// in the footer; closing is done via Esc / outside click.
		c.AddToast(ui.Toast{
			Title:       "Model Selected",
			Description: fmt.Sprintf("%s · %s (%s)", m.HarnessName, m.DisplayName, m.Provider),
			Type:        "info",
		})
		if a.Window != nil {
			a.Window.Invalidate()
		}
	}

	a.modal(c, &a.ShowModelPalette, func() {
		// Unified 640×500 Model & Harness Picker (solid Elevated surface, zero dual-modal split).
		ui.Column(c).Width(640).Height(500).Radius(16).
			Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).
			Shadow(0, 24, 64, -20, tc.ShadowLg).Clip().Children(func() {

			// 1. Search Bar Header
			ui.Row(c).Height(44).Padding(0, 12).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Icon(c, icons.TablerSearch).Width(15).Height(15).TextColor(tc.IconMuted)
				in := ui.TextInputBase(c, &a.ModelSearchQuery).Placeholder("Search models, providers, or harnesses...").Grow(1).AutoFocus()
				if in.Submitted() && len(visibleModels) > 0 {
					selectModel(visibleModels[0])
				}

				if a.ModelSearchQuery != "" {
					clearBtn := ui.Row(c).Size(20, 20).Radius(10).AlignItems(ui.Center).Justify(ui.Center)
					clearBtn.Children(func() {
						ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.IconMuted)
					})
					if clearBtn.Clicked() {
						a.ModelSearchQuery = ""
					}
				}

				// Providers button to jump to settings
				provBtn := ui.Row(c).Height(24).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
				provBtn.Children(func() {
					ui.Icon(c, icons.TablerSettings).Width(12).Height(12).TextColor(tc.IconMuted)
					ui.Text(c, "Providers").FontSize(11).FontWeight(500)
				})
				if provBtn.Clicked() {
					a.ShowModelPalette = false
					a.openSettings(settings.SettingsTabModels)
				}
			})

			// 2. Main Two-Column Split Body
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				// Left Rail: Harnesses List (176px)
				ui.Column(c).Width(176).FillHeight().Background(tc.PaneSubtle).
					BorderWidth(0, 1, 0, 0).BorderColor(tc.BorderSubtle).Padding(8, 8).Gap(2).Children(func() {
					ui.Row(c).Padding(2, 6, 6, 6).Children(func() {
						ui.Text(c, "HARNESSES").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.SidebarMutedForeground)
					})

					for _, h := range harnesses {
						thisH := h
						isSel := (a.SelectedHarnessID == thisH.ID)
						btn := ui.Row(c.Key("harness-"+thisH.ID)).Height(28).Radius(8).Padding(0, 8).Gap(6).AlignItems(ui.Center)
						btn.Children(func() {
							icons.RenderProviderIcon(c, thisH.Icon, 13)
							ui.Text(c, thisH.Name).FontSize(12).FontWeight(func() int {
								if isSel {
									return 600
								}
								return 400
							}()).Grow(1).SingleLine()

							if thisH.IsCurrent {
								ui.Box(c).Size(5, 5).Radius(3).Background(tc.Accent)
							}
						})
						if isSel {
							btn.Background(tc.Accent.Alpha(0.12))
						} else if btn.Hovered() {
							btn.Background(tc.Text.Alpha(0.04))
						}
						if btn.Clicked() {
							a.SelectedHarnessID = thisH.ID
							a.SelectedProviderTab = "all"
							a.ModelSearchQuery = ""
						}
					}
				})

				// Right Column: Models for active harness or search results
				ui.Column(c).Grow(1).FillHeight().Padding(8, 10).Children(func() {
					if !isSearching && a.SelectedHarnessID == "agent-internal" && len(internalModels) > 0 {
						// Provider Filter Pills Row
						ui.Row(c).Gap(4).Padding(0, 0, 6, 0).Wrap().Children(func() {
							pills := []struct {
								ID    string
								Label string
								Icon  string
							}{
								{"all", "All", ""},
								{"Anthropic", "Anthropic", "claude"},
								{"OpenAI", "OpenAI", "openai"},
								{"Google", "Gemini", "gemini"},
								{"DeepSeek", "DeepSeek", "deepseek"},
								{"Ollama", "Ollama", "ollama"},
							}
							if a.Settings != nil {
								for _, prof := range a.Settings.GetProfiles() {
									pName := prof.Name
									if pName == "" {
										pName = prof.ID
									}
									dup := false
									for _, p := range pills {
										if strings.EqualFold(p.Label, pName) || strings.EqualFold(p.ID, prof.ID) {
											dup = true
											break
										}
									}
									if !dup && (len(prof.AvailableModels) > 0 || len(prof.SelectedModels) > 0) {
										proto := "openai"
										if strings.Contains(strings.ToLower(prof.BaseURL), "anthropic") || strings.EqualFold(prof.ID, "anthropic") {
											proto = "anthropic"
										}
										pills = append(pills, struct {
											ID    string
											Label string
											Icon  string
										}{prof.ID, pName, proto})
									}
								}
							}
							for _, pill := range pills {
								thisPill := pill
								isPillActive := (a.SelectedProviderTab == thisPill.ID)
								pBtn := ui.Row(c.Key("prov-pill-"+thisPill.ID)).Height(22).Radius(6).Padding(0, 7).Gap(4).AlignItems(ui.Center)
								pBtn.Children(func() {
									if thisPill.Icon != "" {
										icons.RenderProviderIcon(c, thisPill.Icon, 11)
									}
									ui.Text(c, thisPill.Label).FontSize(11).FontWeight(func() int {
										if isPillActive {
											return 600
										}
										return 400
									}())
								})
								if isPillActive {
									pBtn.Background(tc.Text).TextColor(tc.AccentForeground)
								} else {
									pBtn.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
									if pBtn.Hovered() {
										pBtn.Background(tc.Surface.Alpha(0.8))
									}
								}
								if pBtn.Clicked() {
									a.SelectedProviderTab = thisPill.ID
								}
							}
						})
					}

					// Group models by Provider
					type modelGroup struct {
						Key         string
						Title       string
						Icon        string
						HarnessName string
						Models      []ModelMetadata
					}

					var modelGroups []modelGroup
					grpMap := make(map[string]int)

					for _, m := range visibleModels {
						grpKey := m.Provider
						if grpKey == "" {
							grpKey = m.ProviderID
						}
						if grpKey == "" {
							grpKey = "Other"
						}
						if isSearching && m.HarnessID != "agent-internal" {
							grpKey = m.HarnessName
						}

						idx, exists := grpMap[grpKey]
						if !exists {
							idx = len(modelGroups)
							grpMap[grpKey] = idx
							icon := m.ProviderKey
							if icon == "" {
								icon = "openai"
							}
							modelGroups = append(modelGroups, modelGroup{
								Key:         grpKey,
								Title:       grpKey,
								Icon:        icon,
								HarnessName: m.HarnessName,
								Models:      nil,
							})
						}
						modelGroups[idx].Models = append(modelGroups[idx].Models, m)
					}

					// Scrollable Models List Grouped by Provider
					ui.Scroll(c).Grow(1).Children(func() {
						ui.Column(c).Gap(6).Children(func() {
							if len(visibleModels) == 0 {
								ui.Column(c).Grow(1).Padding(48, 16).Center().Gap(10).Children(func() {
									if isSearching {
										ui.Text(c, fmt.Sprintf("No models found matching \"%s\"", a.ModelSearchQuery)).FontSize(12).TextColor(tc.TextMuted)
										customBtn := ui.PrimaryButton(c, fmt.Sprintf("+ Use custom \"%s\"", a.ModelSearchQuery)).FontSize(12)
										if customBtn.Clicked() {
											selectModel(ModelMetadata{
												ID:          a.ModelSearchQuery,
												DisplayName: a.ModelSearchQuery,
												HarnessID:   a.SelectedHarnessID,
												HarnessName: "Custom",
												Provider:    "Custom",
											})
										}
									} else {
										ui.Icon(c, icons.TablerCpu).Width(32).Height(32).TextColor(tc.IconMuted)
										ui.Text(c, "No providers or models configured").FontSize(13).FontWeight(600).TextColor(tc.Text)
										ui.Text(c, "Configure API keys or local LLM endpoints in Settings.").
											FontSize(11).TextColor(tc.TextMuted)
										cfgBtn := ui.PrimaryButton(c, "Configure Providers").FontSize(12)
										if cfgBtn.Clicked() {
											a.ShowModelPalette = false
											a.openSettings(settings.SettingsTabModels)
										}
									}
								})
								return
							}

							for _, grp := range modelGroups {
								thisGrp := grp
								ui.Column(c.Key("grp-col-" + thisGrp.Key)).Gap(2).Children(func() {
									// Section Header for Provider
									grpHeader := ui.Row(c.Key("grp-hdr-"+thisGrp.Key)).Height(24).Padding(6, 6, 2, 6).Gap(6).AlignItems(ui.Center)
									grpHeader.Children(func() {
										icons.RenderProviderIcon(c, thisGrp.Icon, 12)
										ui.Text(c, strings.ToUpper(thisGrp.Title)).FontSize(10).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted)
										ui.Box(c).Grow(1)
										countStr := fmt.Sprintf("%d", len(thisGrp.Models))
										if len(thisGrp.Models) == 1 {
											countStr += " model"
										} else {
											countStr += " models"
										}
										ui.Text(c, countStr).FontSize(9).FontWeight(500).TextColor(tc.TextMuted.Alpha(0.6))
									})

									// Rows for each model in this group.
									// For ACP harnesses (e.g. AGY), collapse -low/-medium/-high/-xhigh
									// variants into one clean row with a tier chip; for Internal, keep
									// models strictly under their Provider header.
									if !isSearching && a.SelectedHarnessID != "agent-internal" {
										rawIDs := make([]string, 0, len(thisGrp.Models))
										for _, mm := range thisGrp.Models {
											rawIDs = append(rawIDs, mm.ID)
										}
										targetSess, _, isBot := a.targetModelPaletteSession()
										curActiveModel := a.Agent.ActiveModel
										curActiveAgentID := a.Agent.ActiveAgentID
										if isBot && targetSess != nil {
											curActiveModel = targetSess.Model
											curActiveAgentID = targetSess.AgentID
										}
										activeBase, activeEff := splitModelEffort(curActiveModel)
										if !isBot && a.SelectedAgentModel != "" && a.SelectedHarnessID == curActiveAgentID {
											activeBase, activeEff = splitModelEffort(a.SelectedAgentModel)
										}
										for _, tg := range groupPopoverModels(rawIDs) {
											g := tg
											isSel := a.SelectedHarnessID == curActiveAgentID && activeBase == g.base
											row := ui.Row(c.Key("mod-grp-"+a.SelectedHarnessID+"-"+g.base)).Height(32).Radius(8).Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
											row.Children(func() {
												icons.RenderProviderIcon(c, g.defaultID, 14)
												ui.Text(c, g.display).FontSize(12).FontWeight(func() int {
													if isSel {
														return 600
													}
													return 500
												}()).TextColor(tc.Text).Grow(1).SingleLine()
												if len(g.efforts) > 1 {
													chip := fmt.Sprintf("%d tiers", len(g.efforts))
													if isSel && activeEff != "" {
														chip = formatEffortLabel(activeEff)
													}
													ui.Row(c).Padding(1, 6).Radius(4).Background(tc.Surface).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
														ui.Text(c, chip).FontSize(9.5).FontWeight(500).TextColor(tc.TextMuted)
													})
												}
												if isSel {
													ui.Icon(c, icons.TablerCheck).Width(13).Height(13).TextColor(tc.Accent)
												}
											})
											if isSel {
												row.Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
											} else if row.Hovered() {
												row.Background(tc.Hover)
											}
											if row.Clicked() {
												targetID := g.defaultID
												if activeEff != "" {
													if match, ok := g.idByEffort[activeEff]; ok {
														targetID = match
													}
												}
												selectModel(ModelMetadata{
													ID:          targetID,
													DisplayName: targetID,
													Provider:    thisGrp.Title,
													ProviderID:  a.SelectedHarnessID,
													ProviderKey: thisGrp.Icon,
													HarnessID:   a.SelectedHarnessID,
													HarnessName: thisGrp.HarnessName,
												})
											}
										}
										return
									}
									targetSess, _, isBot := a.targetModelPaletteSession()
									curProvID := ""
									if a.Settings != nil {
										curProvID = a.Settings.SelectedProviderID
									}
									active := a.Agent.ActiveModel
									if isBot && targetSess != nil {
										active = targetSess.Model
										curProvID = targetSess.Provider
									}
									for _, model := range thisGrp.Models {
										m := model
										isModelSelected := false
										if a.SelectedHarnessID == m.HarnessID {
											if m.HarnessID == "agent-internal" {
												isModelSelected = active != "" &&
													(active == m.DisplayName || active == m.ID || strings.HasPrefix(active, m.DisplayName+" "))
												if curProvID != "" && m.ProviderID != "" {
													if isBot {
														isModelSelected = isModelSelected && (m.ProviderID == curProvID || m.Provider == curProvID)
													} else {
														isModelSelected = isModelSelected && (m.ProviderID == curProvID || (a.Settings != nil && m.Provider == a.Settings.Provider))
													}
												}
											} else {
												isModelSelected = ((!isBot && a.SelectedAgentModel == m.DisplayName) || active == m.DisplayName)
											}
										}

										rowKey := fmt.Sprintf("mod-row-%s-%s-%s", m.HarnessID, m.ProviderID, m.ID)
										row := ui.Row(c.Key(rowKey)).Height(30).Radius(8).Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
										row.Children(func() {
											icons.RenderProviderIcon(c, m.ProviderKey, 14)
											ui.Text(c, m.DisplayName).FontSize(12).FontWeight(func() int {
												if isModelSelected {
													return 600
												}
												return 400
											}()).Grow(1).SingleLine()

											if m.IsLocal {
												badge := ui.Row(c).Radius(4).Padding(1, 5).Background(tc.Success.Alpha(0.15))
												badge.Children(func() {
													ui.Text(c, "Local").FontSize(9).FontWeight(600).TextColor(tc.Success)
												})
											}

											// Only show provider tag when searching across multiple groups.
											if isSearching && m.Provider != "" {
												ui.Text(c, m.Provider).FontSize(10).TextColor(tc.TextMuted)
											}

											if isModelSelected {
												ui.Icon(c, icons.TablerCheck).Width(13).Height(13).TextColor(tc.Accent)
											}
										})

										if isModelSelected {
											row.Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
										} else if row.Hovered() {
											row.Background(tc.Hover)
										}
										if row.Clicked() {
											selectModel(m)
										}
									}
								})
							}
						})
					})
				})
			})

			// 3. Bottom Footer: Local LLM Status + Segmented Reasoning Effort Control
			ui.Row(c).Height(44).Padding(0, 12).AlignItems(ui.Center).
				Background(tc.Surface.Alpha(0.4)).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Children(func() {

				// Local LLM & ACP Status — reflects real agent availability
				// rather than an unconditional green dot.
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					acpReady := false
					if a.ACPMgr != nil {
						for _, ag := range a.ACPMgr.Agents {
							if ag.ID != "agent-internal" && ag.Available {
								acpReady = true
								break
							}
						}
					}
					if acpReady {
						ui.Box(c).Size(6, 6).Radius(3).Background(tc.Success)
						ui.Text(c, "ACP Agents & Local LLMs ready").FontSize(11).TextColor(tc.TextMuted)
					} else {
						ui.Box(c).Size(6, 6).Radius(3).Background(tc.TextMuted.Alpha(0.5))
						ui.Text(c, "No external ACP agents detected — internal engine active").FontSize(11).TextColor(tc.TextMuted)
					}
				})

				ui.Box(c).Grow(1)

				// Segmented Reasoning Effort Control — works seamlessly for both
				// Internal models and suffix-encoded ACP models (e.g. gemini-4-neon-high).
				if modelEncodesEffort(a.SelectedHarnessID, "") {
					targetSess, _, isBot := a.targetModelPaletteSession()
					curModel := a.Agent.ActiveModel
					if isBot && targetSess != nil {
						curModel = targetSess.Model
					} else if a.SelectedAgentModel != "" && a.SelectedHarnessID == a.Agent.ActiveAgentID {
						curModel = a.SelectedAgentModel
					}
					activeBase, activeEff := splitModelEffort(curModel)
					var matchedGroup *modelGroup
					for _, mg := range groupPopoverModels(a.modelsForHarness(a.SelectedHarnessID)) {
						if mg.base == activeBase && len(mg.efforts) > 1 {
							cp := mg
							matchedGroup = &cp
							break
						}
					}
					if matchedGroup != nil {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "Reasoning").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
							seg := ui.Row(c).Height(24).Radius(6).Padding(2).Gap(2).Background(tc.Surface).
								BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center)
							seg.Children(func() {
								for _, eff := range matchedGroup.efforts {
									e := eff
									isAct := activeEff == e
									btn := ui.Row(c.Key("pal-eff-"+e)).Height(20).Radius(4).Padding(0, 7).
										AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
									btn.Children(func() {
										fg := tc.TextMuted
										if isAct {
											fg = tc.Canvas
										}
										ui.Text(c, formatEffortLabel(e)).FontSize(10).FontWeight(600).TextColor(fg)
									})
									if isAct {
										btn.Background(tc.Text)
									} else if btn.Hovered() {
										btn.Background(tc.Hover)
									}
									if btn.Clicked() {
										if targetID, ok := matchedGroup.idByEffort[e]; ok {
											a.applyModelSelection(a.SelectedHarnessID, "", "", targetID)
										}
									}
								}
							})
						})
					} else {
						ui.Text(c, "Effort encoded in model").FontSize(11).TextColor(tc.TextMuted)
					}
				} else {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Reasoning").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
						// Dynamic: only the levels the active model supports.
						// A model that cannot disable thinking shows no "Off"; one
						// with xhigh/max/ultra exposes them.
						supported := a.Agent.SupportedEfforts()
						if len(supported) == 0 {
							supported = []agent.ReasoningEffort{agent.EffortLow, agent.EffortMedium, agent.EffortHigh}
						}
						a.Agent.ClampReasoningEffort()
						efforts := make([]struct {
							ID    agent.ReasoningEffort
							Label string
						}, 0, len(supported))
						for _, ef := range supported {
							efforts = append(efforts, struct {
								ID    agent.ReasoningEffort
								Label string
							}{ef, effortShortLabel(ef)})
						}
						seg := ui.Row(c).Height(24).Radius(6).Padding(2).Gap(2).Background(tc.Surface).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center)
						targetSess, targetBot, isBot := a.targetModelPaletteSession()
						curEff := a.Agent.ReasoningEffort
						if isBot && targetSess != nil && targetSess.ReasoningEffort != "" {
							curEff = targetSess.ReasoningEffort
						}
						seg.Children(func() {
							for _, ef := range efforts {
								thisEf := ef
								isEfActive := (curEff == thisEf.ID)
								btn := ui.Row(c.Key("effort-"+string(thisEf.ID))).Height(20).Radius(4).Padding(0, 6).
									AlignItems(ui.Center).Justify(ui.Center)
								btn.Children(func() {
									ui.Text(c, thisEf.Label).FontSize(10).FontWeight(func() int {
										if isEfActive {
											return 600
										}
										return 400
									}())
								})
								if isEfActive {
									btn.Background(tc.Text).TextColor(tc.AccentForeground)
								} else if btn.Hovered() {
									btn.Background(tc.Text.Alpha(0.04))
								}
								if btn.Clicked() {
									if isBot && targetSess != nil {
										a.Agent.Lock()
										targetSess.ReasoningEffort = thisEf.ID
										a.Agent.Unlock()
										a.Agent.SaveSessionToDiskAsync(targetSess)
										if targetBot != nil && a.Bots != nil {
											a.Bots.UpdateConfig(
												targetBot.ID, targetBot.Name, targetBot.Role, targetBot.SystemPrompt, targetBot.Limitations,
												targetBot.WorkspacePath, targetBot.AgentID, targetBot.AgentType, targetBot.Provider, targetBot.Model, string(thisEf.ID),
											)
											if a.BotPersonaEditID == targetBot.ID {
												a.syncBotPersonaDraft(a.Bots.Get(targetBot.ID))
											}
										}
									} else {
										a.Agent.SetReasoningEffort(thisEf.ID)
									}
									c.AddToast(ui.Toast{
										Title:       "Reasoning Effort",
										Description: fmt.Sprintf("Set reasoning effort to %s", thisEf.Label),
										Type:        "info",
									})
								}
							}
						})
					})
				}
			})
		})
	})
	if !a.ShowModelPalette {
		a.ModelPaletteTargetBotID = ""
	}
}

func (a *AppUI) ensureAgyModelsFetchedAsync() {
	if a.isFetchingAntigravityModels || a.agyModelsFetched || a.ACPMgr == nil {
		return
	}
	if !a.lastAgyModelsFetchAttempt.IsZero() && time.Since(a.lastAgyModelsFetchAttempt) < 15*time.Second {
		return
	}
	a.isFetchingAntigravityModels = true
	a.lastAgyModelsFetchAttempt = time.Now()
	go func() {
		models, err := quota.FetchAgyCLIModels(context.Background())
		a.runOnUI(func() {
			a.isFetchingAntigravityModels = false
			if err == nil && len(models) > 0 {
				a.agyModelsFetched = true
				a.ACPMgr.UpdateAgentSupportedModels("agent-agy", models)
				if a.Settings != nil {
					if acctMgr := a.Settings.AntigravityAccountMgr(); acctMgr != nil {
						acctMgr.SetActiveAccountModels(models)
					}
				}
				a.invalidateUI()
			}
		})
	}()
}

// effortShortLabel is the compact label used inside the segmented control.
func effortShortLabel(e agent.ReasoningEffort) string {
	switch e {
	case agent.EffortOff:
		return "Off"
	case agent.EffortNone:
		return "None"
	case agent.EffortMinimal:
		return "Min"
	case agent.EffortLow:
		return "Low"
	case agent.EffortMedium:
		return "Med"
	case agent.EffortHigh:
		return "High"
	case agent.EffortXHigh:
		return "XHigh"
	case agent.EffortMax:
		return "Max"
	case agent.EffortUltra:
		return "Ultra"
	case agent.EffortOn:
		return "On"
	}
	return string(e)
}

// targetModelPaletteSession resolves whether the model picker is currently
// targeting an independent Bot Home session (in ModeBots) or the active Agent session.
func (a *AppUI) targetModelPaletteSession() (sess *agent.AgentSession, bot *agent.BotProfile, isBot bool) {
	if a.Mode == ModeBots || a.ModelPaletteTargetBotID != "" {
		botID := a.ModelPaletteTargetBotID
		if botID == "" {
			botID = a.ActiveStandaloneBotID
		}
		if a.Bots != nil && botID != "" {
			bot = a.Bots.Get(botID)
			if bot != nil && a.Agent != nil {
				sess = a.Agent.EnsureBotHomeSession(a.Bots, bot)
				return sess, bot, true
			}
		}
	}
	if a.Agent != nil {
		return a.Agent.ActiveSession(), nil, false
	}
	return nil, nil, false
}

// applyModelSelection updates the active harness, model, session, settings, and
// LLMClient consistently for both the Model Palette (⌘M) and the bottom-bar Model Popover.
// When targeting a Bot in ModeBots, ONLY that bot's Home session and BotProfile
// are updated — Agent Mode's Active* fields and global Settings stay untouched.
func (a *AppUI) applyModelSelection(harnessID, providerID, providerName, modelID string) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return
	}

	targetSess, targetBot, isBot := a.targetModelPaletteSession()
	if isBot && targetSess != nil {
		if harnessID != "" {
			a.SelectedHarnessID = harnessID
		}
		resolvedProv := providerID
		if harnessID == "agent-internal" && a.Settings != nil {
			for _, prof := range a.Settings.GetProfiles() {
				if providerID != "" && prof.ID == providerID {
					resolvedProv = prof.ID
					break
				}
				if providerName != "" && (prof.Name == providerName || prof.ID == providerName) {
					resolvedProv = prof.ID
					break
				}
			}
			if resolvedProv == "" {
				for _, prof := range a.Settings.GetProfiles() {
					matched := false
					for _, am := range prof.AvailableModels {
						if am == modelID {
							matched = true
							break
						}
					}
					if !matched {
						for _, sm := range prof.SelectedModels {
							if sm == modelID {
								matched = true
								break
							}
						}
					}
					if matched {
						resolvedProv = prof.ID
						break
					}
				}
			}
		}
		if resolvedProv == "" && harnessID == "agent-internal" {
			resolvedProv = providerName
		}

		if a.Agent != nil {
			a.Agent.Lock()
			oldSessModel := targetSess.Model
			sessID := targetSess.ID
			a.Agent.Unlock()

			if harnessID != "" {
				targetType := "acp"
				targetName := harnessID
				if harnessID == "agent-internal" {
					targetType = "internal"
					targetName = "ForgeADE"
				} else if a.ACPMgr != nil {
					for _, ag := range a.ACPMgr.Agents {
						if ag.ID == harnessID && ag.Name != "" {
							targetName = ag.Name
							break
						}
					}
				}
				a.Agent.SwitchSessionAgent(sessID, harnessID, targetName, targetType, modelID)
			}

			a.Agent.Lock()
			targetSess.Model = modelID
			if harnessID != "" {
				targetSess.AgentID = harnessID
				if harnessID == "agent-internal" {
					targetSess.AgentType = "internal"
				} else {
					targetSess.AgentType = "acp"
				}
			}
			if harnessID == "agent-internal" && resolvedProv != "" {
				targetSess.Provider = resolvedProv
			} else if harnessID != "" && harnessID != "agent-internal" {
				targetSess.Provider = ""
			}
			effStr := string(targetSess.ReasoningEffort)
			sAgentID := targetSess.AgentID
			sAgentType := targetSess.AgentType
			sProv := targetSess.Provider
			a.Agent.Unlock()

			if oldSessModel != "" && oldSessModel != modelID {
				a.Agent.RecordModelChange(sessID, oldSessModel, modelID)
			} else {
				a.Agent.SaveSessionToDiskAsync(targetSess)
			}

			if targetBot != nil && a.Bots != nil {
				if targetBot.ReasoningEffort != "" {
					effStr = targetBot.ReasoningEffort
				}
				a.Bots.UpdateConfig(
					targetBot.ID, targetBot.Name, targetBot.Role, targetBot.SystemPrompt, targetBot.Limitations,
					targetBot.WorkspacePath, sAgentID, sAgentType, sProv, modelID, effStr,
				)
				if a.BotPersonaEditID == targetBot.ID {
					a.syncBotPersonaDraft(a.Bots.Get(targetBot.ID))
				}
			}
		}
		return
	}

	a.SelectedAgentModel = modelID
	if harnessID != "" {
		a.SelectedHarnessID = harnessID
		a.SelectedAgentID = harnessID
	}

	if a.Agent != nil {
		sess := a.Agent.ActiveSession()
		// Capture the session's previous model BEFORE SwitchSessionAgent overwrites it.
		var oldSessModel string
		a.Agent.Lock()
		prevModel := a.Agent.ActiveModel
		if sess != nil {
			oldSessModel = sess.Model
			if oldSessModel == "" {
				oldSessModel = prevModel
			}
		}
		a.Agent.Unlock()

		if sess != nil && harnessID != "" {
			targetType := "acp"
			targetName := harnessID
			if harnessID == "agent-internal" {
				targetType = "internal"
				targetName = "ForgeADE"
			} else if a.ACPMgr != nil {
				for _, ag := range a.ACPMgr.Agents {
					if ag.ID == harnessID && ag.Name != "" {
						targetName = ag.Name
						break
					}
				}
			}
			a.Agent.SwitchSessionAgent(sess.ID, harnessID, targetName, targetType, modelID)
		}
		a.Agent.Lock()
		a.Agent.ActiveModel = modelID
		if harnessID != "" {
			a.Agent.ActiveAgentID = harnessID
			if harnessID == "agent-internal" {
				a.Agent.ActiveAgentType = "internal"
			} else {
				a.Agent.ActiveAgentType = "acp"
			}
		}
		if harnessID == "agent-internal" {
			if providerID != "" {
				a.Agent.ActiveProvider = providerID
			} else if providerName != "" {
				a.Agent.ActiveProvider = providerName
			}
		}
		var sessID string
		if sess != nil {
			sess.Model = modelID
			if harnessID != "" {
				sess.AgentID = harnessID
				if harnessID == "agent-internal" {
					sess.AgentType = "internal"
				} else {
					sess.AgentType = "acp"
				}
			}
			if harnessID == "agent-internal" {
				if providerID != "" {
					sess.Provider = providerID
				} else if providerName != "" {
					sess.Provider = providerName
				}
			}
			sessID = sess.ID
		}
		a.Agent.Unlock()

		if sess != nil {
			if oldSessModel != "" && oldSessModel != modelID {
				a.Agent.RecordModelChange(sessID, oldSessModel, modelID)
			} else {
				a.Agent.SaveSessionToDiskAsync(sess)
			}
		}
	}

	if harnessID == "agent-internal" {
		var targetProf *llm.ProviderProfile
		if a.Settings != nil {
			a.Settings.Model = modelID
			for _, prof := range a.Settings.GetProfiles() {
				if providerID != "" && prof.ID == providerID {
					p := prof
					targetProf = &p
					break
				}
				if providerName != "" && (prof.Name == providerName || prof.ID == providerName) {
					p := prof
					targetProf = &p
					break
				}
			}
			if targetProf == nil {
				for _, prof := range a.Settings.GetProfiles() {
					matched := false
					for _, am := range prof.AvailableModels {
						if am == modelID {
							matched = true
							break
						}
					}
					if !matched {
						for _, sm := range prof.SelectedModels {
							if sm == modelID {
								matched = true
								break
							}
						}
					}
					if matched {
						p := prof
						targetProf = &p
						break
					}
				}
			}
			if targetProf != nil {
				a.Settings.SelectedProviderID = targetProf.ID
				a.Settings.Provider = targetProf.ID
				a.Settings.BaseURL = targetProf.BaseURL
				a.Settings.APIKey = targetProf.APIKey
				if a.Agent != nil {
					sess := a.Agent.ActiveSession()
					a.Agent.Lock()
					a.Agent.ActiveProvider = targetProf.ID
					if sess != nil {
						sess.Provider = targetProf.ID
					}
					a.Agent.Unlock()
				}
			}
			_ = a.Settings.Save()
		}
		if a.Engine != nil && a.Engine.LLMClient != nil {
			if targetProf != nil {
				a.Engine.LLMClient.SetActiveModel(targetProf.ID, modelID)
			} else if providerID != "" {
				a.Engine.LLMClient.SetActiveModel(providerID, modelID)
			} else if prov := a.Engine.LLMClient.FindProviderForModel(modelID); prov != "" {
				a.Engine.LLMClient.SetActiveModel(prov, modelID)
			} else {
				a.Engine.LLMClient.SetActiveModelByID(modelID)
			}
		}
	} else if a.Settings != nil {
		a.Settings.Model = modelID
		_ = a.Settings.Save()
	}
}
