package ui

import (
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Haslab-dev/RakitKode/llm"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

type settingsSubTab struct {
	tab      int
	label    string
	keywords string
}

type settingsSection struct {
	group    string
	label    string
	icon     *ui.SVG
	defaultT int
	keywords string
	subTabs  []settingsSubTab
}

func (s settingsSection) contains(tab int) bool {
	if s.defaultT == tab {
		return true
	}
	for _, st := range s.subTabs {
		if st.tab == tab {
			return true
		}
	}
	if s.defaultT == settings.SettingsTabAccounts && tab == settings.SettingsTabAntigravityQuota {
		return true
	}
	return false
}

// settingsCatalog is the single source of truth for both the left Settings
// rail (9 core items across 3 groups, down from 20) and live search jumps.
func settingsCatalog() []settingsSection {
	return []settingsSection{
		{
			group: "App", label: "General", icon: icons.TablerSettings,
			defaultT: settings.SettingsTabGeneral,
			keywords: "general startup workspace language update telemetry",
		},
		{
			group: "App", label: "Appearance", icon: icons.TablerPalette,
			defaultT: settings.SettingsTabAppearance,
			keywords: "theme dark light glass opacity font zoom layout pet mascot",
			subTabs: []settingsSubTab{
				{tab: settings.SettingsTabAppearance, label: "Theme & Layout", keywords: "appearance theme dark light opacity blur glass font"},
				{tab: settings.SettingsTabPets, label: "Coding Pet", keywords: "coding pet mascot loader animation sprite"},
			},
		},
		{
			group: "App", label: "Shortcuts", icon: icons.TablerKeyboard,
			defaultT: settings.SettingsTabShortcuts,
			keywords: "shortcuts keys keybindings hotkeys terminal",
		},
		{
			group: "Agents", label: "Providers & Agents", icon: icons.TablerPackage,
			defaultT: settings.SettingsTabModels,
			keywords: "providers models llm openai anthropic gemini glm acp cli agy claude codex",
			subTabs: []settingsSubTab{
				{tab: settings.SettingsTabModels, label: "Providers & Models", keywords: "models api key base url preset openai anthropic glm"},
				{tab: settings.SettingsTabAgents, label: "ACP & CLIs", keywords: "acp agent cli agy claude codex opencode harness"},
			},
		},
		{
			group: "Agents", label: "Accounts & Usage", icon: icons.TablerUser,
			defaultT: settings.SettingsTabAccounts,
			keywords: "accounts quota usage tokens cost analytics billing",
			subTabs: []settingsSubTab{
				{tab: settings.SettingsTabAccounts, label: "Accounts & Quota", keywords: "account login oauth antigravity quota limit"},
				{tab: settings.SettingsTabUsage, label: "Usage Stats", keywords: "usage stats tokens cost chart analytics"},
			},
		},
		{
			group: "Agents", label: "Automations", icon: icons.TablerClock,
			defaultT: settings.SettingsTabAutos,
			keywords: "automations schedule cron bots policy",
		},
		{
			group: "Workspace", label: "Extensions", icon: icons.TablerPlug,
			defaultT: settings.SettingsTabMCP,
			keywords: "extensions mcp servers skills plugins slash commands lifecycle hooks",
			subTabs: []settingsSubTab{
				{tab: settings.SettingsTabMCP, label: "MCP", keywords: "mcp servers tools stdio sse"},
				{tab: settings.SettingsTabSkills, label: "Skills", keywords: "skills prompts workflow"},
				{tab: settings.SettingsTabPlugins, label: "Plugins", keywords: "plugins addons"},
				{tab: settings.SettingsTabCommands, label: "Commands", keywords: "slash commands custom"},
				{tab: settings.SettingsTabHooks, label: "Hooks", keywords: "lifecycle hooks pre post"},
			},
		},
		{
			group: "Workspace", label: "Tools & Context", icon: icons.TablerBrain,
			defaultT: settings.SettingsTabMemory,
			keywords: "memory codebase indexing web search browser use computer use",
			subTabs: []settingsSubTab{
				{tab: settings.SettingsTabMemory, label: "Memory", keywords: "memory facts recall"},
				{tab: settings.SettingsTabIndexing, label: "Indexing", keywords: "codebase indexing embeddings rag"},
				{tab: settings.SettingsTabSearch, label: "Web Search", keywords: "web search tavily exa brave"},
				{tab: settings.SettingsTabBrowser, label: "Browser Use", keywords: "browser use cdp playwright"},
				{tab: settings.SettingsTabComputer, label: "Computer Use", keywords: "computer use gui screen"},
			},
		},
		{
			group: "Workspace", label: "Studio", icon: icons.TablerSparkles,
			defaultT: settings.SettingsTabStudio,
			keywords: "studio generative media image video api",
		},
	}
}

func findSettingsSection(tab int) (settingsSection, bool) {
	for _, s := range settingsCatalog() {
		if s.contains(tab) {
			return s, true
		}
	}
	return settingsSection{}, false
}

// renderSettingsScreen renders ForgeADE's full Settings Screen experience.
func (a *AppUI) renderSettingsScreen(c *ui.Context) {
	sm := a.Settings
	if sm == nil || !sm.IsOpen {
		return
	}
	tc := a.ThemeMgr.Colors()

	if c.Shortcut(0, ui.KeyEscape) {
		a.closeSettings()
		return
	}
	if c.Shortcut(0, ui.KeySlash) {
		a.settingsSearchFocusRequested = true
	}

	// ForgeADE's settings is a full-screen surface with its own nav.
	// Leave the outer container transparent so Sidebar + Canvas do not double-tint
	// in semi-transparent glass mode.
	{
		ui.Column(c).Fill().Background(tc.Chrome).Children(func() {

			bar := c.TitleBar()
			leftPad := float32(16)
			if bar.Left > 0 {
				leftPad = max(bar.Left+10, 78)
			} else if runtime.GOOS == "darwin" {
				leftPad = 78
			}
			rightPad := float32(16)
			if bar.Right > 0 {
				rightPad = max(bar.Right+12, 135)
			} else if bar.Left == 0 && (runtime.GOOS == "linux" || runtime.GOOS == "windows") {
				rightPad = 135
			}

			// 1. Header Bar: Back Pill, Breadcrumb, Advanced Pill, Circular Close (seamless style)
			ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, rightPad, 0, leftPad).Gap(10).AlignItems(ui.Center).
				Background(tc.Canvas).DragWindow().Children(func() {

				backBtn := ui.Row(c.Key("settings-back-btn")).Height(28).Radius(999).Padding(0, 11).Gap(6).AlignItems(ui.Center).
					Shrink(0).Background(tc.ToolbarControl).Cursor(ui.CursorPointer)
				if backBtn.Hovered() {
					backBtn.Background(tc.ToolbarControlHover)
				}
				backBtn.Children(func() {
					ui.Icon(c, icons.TablerArrowLeft).Width(13).Height(13).TextColor(tc.IconMuted).Shrink(0)
					ui.Text(c, "Back").FontSize(12).FontWeight(500).TextColor(tc.Text).SingleLine()
				})
				if backBtn.Clicked() {
					a.closeSettings()
				}

				// Breadcrumb (clickable parent section when inside a multi-tab group)
				sectionName := settingsSectionTitle(sm.ActiveTab)
				activeSec, hasSec := findSettingsSection(sm.ActiveTab)
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Preferences").FontSize(12).TextColor(tc.TextMuted)
					ui.Icon(c, icons.TablerChevronRight).Width(11).Height(11).TextColor(tc.IconMuted)
					if hasSec && len(activeSec.subTabs) > 0 && sectionName != activeSec.label {
						parentBtn := ui.Row(c.Key("settings-bc-parent")).Padding(2, 5).Radius(5).Cursor(ui.CursorPointer)
						if parentBtn.Hovered() {
							parentBtn.Background(tc.Text.Alpha(0.06))
						}
						parentBtn.Children(func() {
							ui.Text(c, activeSec.label).FontSize(12).TextColor(tc.TextMuted)
						})
						if parentBtn.Clicked() {
							sm.ActiveTab = activeSec.defaultT
						}
						ui.Icon(c, icons.TablerChevronRight).Width(11).Height(11).TextColor(tc.IconMuted)
					}
					ui.Text(c, sectionName).FontSize(12).FontWeight(600).TextColor(tc.Text)
				})

				ui.Box(c).Grow(1)

				// Global "Show advanced" toggle in Settings toolbar (pill style)
				advBtn := ui.Row(c.Key("settings-adv-toggle")).Height(28).Radius(999).Padding(0, 11).Gap(6).
					Shrink(0).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if a.SettingsShowAdvanced {
					advBtn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Input)
				} else {
					advBtn.Background(tc.ToolbarControl)
				}
				if advBtn.Hovered() && !a.SettingsShowAdvanced {
					advBtn.Background(tc.ToolbarControlHover)
				}
				advBtn.Tooltip("Toggle advanced settings rows across Preferences")
				advBtn.Children(func() {
					dotCol := tc.TextMuted
					txtCol := tc.TextMuted
					if a.SettingsShowAdvanced {
						dotCol = tc.Text
						txtCol = tc.Text
					}
					ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
					ui.Text(c, "Advanced").FontSize(11).FontWeight(500).TextColor(txtCol).SingleLine()
				})
				if advBtn.Clicked() {
					a.SettingsShowAdvanced = !a.SettingsShowAdvanced
				}

				closeBtn := ui.Row(c.Key("settings-close-btn")).Size(28, 28).Radius(999).Shrink(0).
					Background(tc.ToolbarControl).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				if closeBtn.Hovered() {
					closeBtn.Background(tc.ToolbarControlHover)
				}
				closeBtn.Tooltip("Close Settings (Esc)")
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(13).Height(13).TextColor(tc.IconMuted)
				})
				if closeBtn.Clicked() {
					a.closeSettings()
				}
			})

			// 2. Main Body: Quiet Left Nav on Chrome + 12px-radius Inset Card Content
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				// Left Navigation Sidebar (224px, pinned search + scrollable 9-item nav)
				navOuter := ui.Box(c).Width(224).FillHeight()
				if a.glassBlurActive() {
					navOuter.Material(glass.Blur{Radius: 18})
				}
				catalog := settingsCatalog()
				navOuter.Children(func() {
					ui.Column(c).Fill().Background(tc.Chrome).Children(func() {
						// Pinned Search-to-Jump bar (stays visible at short window heights)
						ui.Box(c).Padding(8, 10, 6, 12).Shrink(0).Children(func() {
							ui.Row(c.Key("settings-rail-search")).Height(30).Padding(0, 8).Gap(6).AlignItems(ui.Center).
								Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
								ui.Icon(c, icons.TablerSearch).Width(12).Height(12).TextColor(tc.TextMuted)
								railIn := ui.TextInputBase(c.Key("settings-rail-search-in"), &sm.SearchQuery).
									Placeholder("Filter settings… (/)").TextColor(tc.Text).Grow(1).FontSize(12)
								if a.settingsSearchFocusRequested {
									railIn.AutoFocus()
									a.settingsSearchFocusRequested = false
								}
								if sm.SearchQuery != "" {
									clr := ui.Row(c.Key("settings-search-clear")).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
									clr.Children(func() {
										ui.Icon(c, icons.TablerX).Width(10).Height(10).TextColor(tc.IconMuted)
									})
									if clr.Clicked() {
										sm.SearchQuery = ""
									}
								}
							})
						})

						a.SettingsSearchQuery = sm.SearchQuery
						sq := strings.ToLower(strings.TrimSpace(sm.SearchQuery))

						ui.Scroll(c.Key("settings-nav-scroll")).Grow(1).Children(func() {
							ui.Column(c).Padding(4, 10, 20, 12).Gap(10).Children(func() {
								if sq != "" {
									type searchHit struct {
										tab    int
										label  string
										parent string
										icon   *ui.SVG
									}
									var hits []searchHit
									for _, sec := range catalog {
										if len(sec.subTabs) == 0 {
											hay := strings.ToLower(sec.label + " " + sec.group + " " + sec.keywords)
											if strings.Contains(hay, sq) {
												hits = append(hits, searchHit{tab: sec.defaultT, label: sec.label, parent: sec.group, icon: sec.icon})
											}
											continue
										}
										for _, st := range sec.subTabs {
											hay := strings.ToLower(st.label + " " + sec.label + " " + sec.group + " " + st.keywords)
											if strings.Contains(hay, sq) {
												hits = append(hits, searchHit{tab: st.tab, label: st.label, parent: sec.label, icon: sec.icon})
											}
										}
									}
									if len(hits) == 0 {
										ui.Text(c, "No matching settings").FontSize(12).TextColor(tc.TextMuted).Padding(8, 10)
										return
									}
									ui.Column(c).Gap(2).Children(func() {
										for _, h := range hits {
											a.renderSettingsSearchNavItem(c, tc, sm, h.tab, h.label, h.parent, h.icon)
										}
									})
									return
								}

								groups := []string{"App", "Agents", "Workspace"}
								for _, g := range groups {
									groupTitle := g
									ui.Column(c).Gap(2).Children(func() {
										ui.Row(c).Padding(6, 10, 3, 10).Children(func() {
											ui.Text(c, groupTitle).FontSize(10.5).FontWeight(600).
												TextColor(tc.TextMuted)
										})
										for _, sec := range catalog {
											if sec.group != groupTitle {
												continue
											}
											a.renderSettingsSectionItem(c, tc, sm, sec)
										}
									})
								}
							})
						})
					})
				})

				// Right Content Pane (12px-radius Inset Card on Chrome frame)
				ui.Column(c).Grow(1).FillHeight().Padding(0, 8, 8, 4).Children(func() {
					ui.Column(c).Grow(1).Fill().Radius(12).Background(tc.Canvas).
						BorderWidth(1).BorderColor(tc.Border.Alpha(0.55)).Clip().Children(func() {
						ui.Scroll(c.Key("settings-content-scroll")).Grow(1).Children(func() {
							ui.Column(c).FillWidth().Padding(24, 32, 36, 32).AlignItems(ui.Center).Children(func() {
								// Forms read best in a narrow editorial lane; dashboards
								// with metric tables need the wider one.
								laneWidth := float32(720)
								if sm.ActiveTab == settings.SettingsTabUsage {
									laneWidth = 1040
								}
								ui.Column(c).FillWidth().MaxWidth(laneWidth).Gap(18).Children(func() {
									if sec, ok := findSettingsSection(sm.ActiveTab); ok && len(sec.subTabs) > 1 {
										a.renderSettingsSubTabStrip(c, tc, sm, sec)
									}
									switch sm.ActiveTab {
									case settings.SettingsTabModels:
										a.renderSettingsTabModels(c, tc, sm)
									case settings.SettingsTabAgents:
										a.renderSettingsTabAgents(c, tc, sm)
									case settings.SettingsTabAccounts, settings.SettingsTabAntigravityQuota:
										a.renderSettingsTabAccounts(c, tc, sm)
									case settings.SettingsTabMCP:
										a.renderSettingsTabMCPReal(c, tc, sm)
									case settings.SettingsTabSkills:
										a.renderSettingsTabSkillsReal(c, tc, sm)
									case settings.SettingsTabPlugins:
										a.renderSettingsTabPlugins(c, tc, sm)
									case settings.SettingsTabMemory:
										a.renderSettingsTabMemory(c, tc, sm)
									case settings.SettingsTabAutos:
										a.renderSettingsTabAutomations(c, tc, sm)
									case settings.SettingsTabCommands:
										a.renderSettingsTabCommands(c, tc, sm)
									case settings.SettingsTabGeneral:
										a.renderSettingsTabGeneral(c, tc, sm)
									case settings.SettingsTabAppearance:
										a.renderSettingsTabAppearance(c, tc, sm)
									case settings.SettingsTabPets:
										a.renderSettingsTabPets(c, tc, sm)
									case settings.SettingsTabShortcuts:
										a.renderSettingsTabShortcuts(c, tc, sm)
									case settings.SettingsTabSearch:
										a.renderSettingsTabSearch(c, tc, sm)
									case settings.SettingsTabBrowser:
										a.renderSettingsTabBrowser(c, tc, sm)
									case settings.SettingsTabComputer:
										a.renderSettingsTabComputer(c, tc, sm)
									case settings.SettingsTabIndexing:
										a.renderSettingsTabIndexing(c, tc, sm)
									case settings.SettingsTabHooks:
										a.renderSettingsTabHooks(c, tc, sm)
									case settings.SettingsTabStudio:
										a.renderSettingsTabStudio(c, tc, sm)
									case settings.SettingsTabUsage:
										a.renderSettingsTabUsage(c, tc, sm)
									}
								})
							})
						})
					})
				})
			})
		})
	}
}

func settingsSectionTitle(tab int) string {
	switch tab {
	case settings.SettingsTabModels:
		return "Providers & Models"
	case settings.SettingsTabAgents:
		return "ACP & Agent CLIs"
	case settings.SettingsTabAccounts, settings.SettingsTabAntigravityQuota:
		return "Accounts & Quota"
	case settings.SettingsTabUsage:
		return "Usage Stats & Token Analytics"
	case settings.SettingsTabMCP:
		return "MCP Servers"
	case settings.SettingsTabSkills:
		return "Skills"
	case settings.SettingsTabPlugins:
		return "Plugins"
	case settings.SettingsTabMemory:
		return "Memory"
	case settings.SettingsTabAutos:
		return "Automations"
	case settings.SettingsTabCommands:
		return "Slash Commands"
	case settings.SettingsTabGeneral:
		return "General"
	case settings.SettingsTabAppearance:
		return "Appearance"
	case settings.SettingsTabPets:
		return "Coding Pet"
	case settings.SettingsTabShortcuts:
		return "Shortcuts & Keys"
	case settings.SettingsTabSearch:
		return "Web Search Providers"
	case settings.SettingsTabBrowser:
		return "Browser Use"
	case settings.SettingsTabComputer:
		return "Computer Use"
	case settings.SettingsTabIndexing:
		return "Codebase Indexing"
	case settings.SettingsTabHooks:
		return "Lifecycle Hooks"
	case settings.SettingsTabStudio:
		return "Studio & Generative APIs"
	default:
		return "Settings"
	}
}

func (a *AppUI) renderSettingsSectionItem(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, sec settingsSection) {
	isActive := sec.contains(sm.ActiveTab)
	btn := ui.Row(c.Key("nav-sec-"+sec.label)).Height(29).Radius(7).Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	btn.Children(func() {
		ic := ui.Icon(c, sec.icon).Width(14).Height(14)
		if isActive {
			ic.TextColor(tc.Text)
		} else {
			ic.TextColor(tc.IconMuted)
		}
		txt := ui.Text(c, sec.label).FontSize(12).Grow(1).SingleLine()
		if isActive {
			txt.FontWeight(500).TextColor(tc.Text)
		} else {
			txt.TextColor(tc.TextMuted)
		}
	})
	if isActive {
		btn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
	} else if btn.Hovered() {
		btn.Background(tc.Text.Alpha(0.05))
	}
	if btn.Clicked() {
		if !sec.contains(sm.ActiveTab) {
			sm.ActiveTab = sec.defaultT
		}
	}
}

func (a *AppUI) renderSettingsSearchNavItem(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, tab int, label, parent string, icon *ui.SVG) {
	isActive := sm.ActiveTab == tab || (tab == settings.SettingsTabAccounts && sm.ActiveTab == settings.SettingsTabAntigravityQuota)
	btn := ui.Row(c.Key(fmt.Sprintf("nav-hit-%d-%s", tab, label))).Height(34).Radius(7).Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	btn.Children(func() {
		ic := ui.Icon(c, icon).Width(13).Height(13)
		if isActive {
			ic.TextColor(tc.Text)
		} else {
			ic.TextColor(tc.IconMuted)
		}
		ui.Column(c).Gap(0).Grow(1).MinWidth(0).Children(func() {
			txt := ui.Text(c, label).FontSize(12).SingleLine()
			if isActive {
				txt.FontWeight(500).TextColor(tc.Text)
			} else {
				txt.TextColor(tc.Text)
			}
			if parent != "" {
				ui.Text(c, parent).FontSize(10).TextColor(tc.TextMuted).SingleLine()
			}
		})
	})
	if isActive {
		btn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
	} else if btn.Hovered() {
		btn.Background(tc.Text.Alpha(0.05))
	}
	if btn.Clicked() {
		sm.ActiveTab = tab
	}
}

func (a *AppUI) renderSettingsSubTabStrip(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, sec settingsSection) {
	ui.Row(c.Key("settings-subtabs-" + sec.label)).Gap(4).Padding(3).Radius(9).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.65)).
		AlignItems(ui.Center).Children(func() {
		for _, st := range sec.subTabs {
			active := sm.ActiveTab == st.tab || (st.tab == settings.SettingsTabAccounts && sm.ActiveTab == settings.SettingsTabAntigravityQuota)
			btn := ui.Row(c.Key(fmt.Sprintf("subtab-%d", st.tab))).Height(26).Padding(0, 11).Radius(6).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			if active {
				btn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8))
			} else if btn.Hovered() {
				btn.Background(tc.Text.Alpha(0.04))
			}
			btn.Children(func() {
				t := ui.Text(c, st.label).FontSize(11.5).SingleLine()
				if active {
					t.FontWeight(600).TextColor(tc.Text)
				} else {
					t.FontWeight(500).TextColor(tc.TextMuted)
				}
			})
			if btn.Clicked() {
				sm.ActiveTab = st.tab
			}
		}
	})
}

func (a *AppUI) renderSettingsNavItem(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, tab int, label string, icon *ui.SVG, badge string) {
	// Search filter hides non-matching sections (SettingsScreen parity).
	if q := strings.ToLower(strings.TrimSpace(sm.SearchQuery)); q != "" && !strings.Contains(strings.ToLower(label), q) {
		return
	}

	isActive := (sm.ActiveTab == tab)
	btn := ui.Row(c.Key("nav-tab-"+label)).Height(28).Radius(7).Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	btn.Children(func() {
		ic := ui.Icon(c, icon).Width(14).Height(14)
		if isActive {
			ic.TextColor(tc.Text)
		} else {
			ic.TextColor(tc.IconMuted)
		}

		txt := ui.Text(c, label).FontSize(12).Grow(1).SingleLine()
		if isActive {
			txt.FontWeight(500).TextColor(tc.Text)
		} else {
			txt.TextColor(tc.SecondaryForeground)
		}

		if badge != "" {
			b := ui.Row(c).Radius(4).Padding(1, 5).Background(tc.Accent)
			b.Children(func() {
				ui.Text(c, badge).FontSize(9).FontWeight(700).TextColor(tc.AccentForeground)
			})
		}
	})

	if isActive {
		ApplyKeycapSurface(btn, tc)
	} else if btn.Hovered() {
		btn.Background(tc.Text.Alpha(0.04))
	}
	if btn.Clicked() {
		sm.ActiveTab = tab
	}
}

// ---------------------------------------------------------------------------
// Settings Sections
// ---------------------------------------------------------------------------

func providerProtocol(p llm.ProviderProfile) string {
	idLower := strings.ToLower(p.ID)
	urlLower := strings.ToLower(p.BaseURL)
	if strings.Contains(idLower, "anthropic") || strings.Contains(urlLower, "anthropic") {
		return "anthropic"
	}
	return "openai"
}

func (a *AppUI) renderSettingsTabAgents(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	settingsSectionHeader(c, tc, "ACP & Agent CLIs", "External autonomous agents conforming to the Agent Client Protocol (ACP).")

	if a.ACPMgr == nil {
		settingsEmptyState(c, tc, icons.TablerBot, "ACP manager unavailable", "Restart ForgeADE to reinitialize external agent discovery.")
		return
	}

	availCount := 0
	for _, ag := range a.ACPMgr.Agents {
		if ag.Available {
			availCount++
		}
	}

	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		scanBtn := settingsActionPill(c, tc, "acp-scan-path", "Scan System PATH", icons.TablerRefresh, true)
		if scanBtn.Clicked() {
			go func() {
				// Probe off-thread, then apply by index on the UI thread —
				// range copies would drop the writes, and publishing via
				// runOnUI avoids racing concurrent render reads.
				type probe struct {
					idx int
					ok  bool
				}
				agents := a.ACPMgr.Agents
				results := make([]probe, 0, len(agents))
				for i, ag := range agents {
					if ag.ID == "agent-internal" || ag.Type == "internal" || strings.TrimSpace(ag.Command) == "" {
						continue // built-in engine: availability is not PATH-derived
					}
					_, err := exec.LookPath(ag.Command)
					results = append(results, probe{idx: i, ok: err == nil})
				}
				a.runOnUI(func() {
					for _, r := range results {
						if r.idx >= 0 && r.idx < len(a.ACPMgr.Agents) {
							a.ACPMgr.Agents[r.idx].Available = r.ok
						}
					}
					a.invalidateUI()
				})
			}()
			c.AddToast(ui.Toast{Title: "Scanning", Description: "Probed PATH for installed ACP binaries", Type: "info"})
		}
		ui.Box(c).Grow(1)
		ui.Text(c, fmt.Sprintf("%d available · %d configured", availCount, len(a.ACPMgr.Agents))).FontSize(11).TextColor(tc.TextMuted)
	})

	ui.Column(c).Gap(8).Children(func() {
		for _, ag := range a.ACPMgr.Agents {
			thisAg := ag
			settingsCard(c, tc, func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(34, 34).Radius(8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).
						AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
						icons.RenderProviderIcon(c, thisAg.Type, 18)
					})
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, thisAg.Name).FontSize(13).FontWeight(600).TextColor(tc.Text)
							if thisAg.Model != "" {
								Badge(c, tc, thisAg.Model, tc.Info)
							}
						})
						ui.Text(c, thisAg.Description).FontSize(11.5).TextColor(tc.TextMuted)
						if thisAg.Command != "" {
							ui.Text(c, "Command: "+thisAg.Command).FontSize(10.5).Font("monospace").TextColor(tc.IconMuted)
						}
					})

					if thisAg.Available {
						Badge(c, tc, "AVAILABLE", tc.Success)
					} else {
						Badge(c, tc, "NOT FOUND", tc.TextMuted)
					}
				})
			})
		}
	})
}

func (a *AppUI) renderSettingsTabGeneral(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	settingsSectionHeader(c, tc, "General Workspace", "Workspace directory, external tool launchers, and editor persistence.")

	settingsCard(c, tc, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.TablerFolder).Width(14).Height(14).TextColor(tc.Accent)
				ui.Text(c, "Workspace Root Directory").FontSize(12.5).FontWeight(600)
			})
			ui.Row(c).Padding(7, 10).Radius(7).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Text(c, a.Workspace.RootDir).FontSize(11.5).TextColor(tc.TextMuted).SingleLine()
			})

			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, "Choose Folder...").Clicked() {
					a.openWorkspaceFolder()
				}
				if ui.Button(c, "Reveal in Finder").Clicked() {
					a.openInFinder("")
				}
				if ui.Button(c, "Open External Terminal").Clicked() {
					a.openExternalTerminal("")
				}
			})
		})
	})

	// Auto Save & Snapshots with changed-from-default dot + per-row Reset
	generalChanged := 0
	if !sm.AutoSave {
		generalChanged++
	}
	if sm.EnableSnapshots {
		generalChanged++
	}

	settingsCard(c, tc, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Auto Save Files").FontSize(13).FontWeight(600)
					if !sm.AutoSave {
						ui.Box(c.Key("dot-autosave")).Size(6, 6).Radius(3).Background(tc.Accent)
					}
				})
				ui.Text(c, "Automatically persist modified buffers to disk every 30 seconds.").FontSize(11.5).TextColor(tc.TextMuted)
			})
			if !sm.AutoSave {
				rBtn := ui.Row(c.Key("rst-autosave")).Height(22).Padding(0, 7).Radius(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).
					BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
				rBtn.Children(func() { ui.Text(c, "Reset").FontSize(10.5).TextColor(tc.TextMuted) })
				if rBtn.Clicked() {
					sm.AutoSave = true
				}
			}
			ui.Switch(c, &sm.AutoSave)
		})
	})

	settingsCard(c, tc, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Workspace Snapshots").FontSize(13).FontWeight(600)
					if sm.EnableSnapshots {
						ui.Box(c.Key("dot-snapshots")).Size(6, 6).Radius(3).Background(tc.Accent)
					}
				})
				ui.Text(c, "Create automatic pre-turn checkpoints under .forge/snapshots/ (off by default to save disk space).").FontSize(11.5).TextColor(tc.TextMuted)
			})
			if sm.EnableSnapshots {
				rBtn := ui.Row(c.Key("rst-snapshots")).Height(22).Padding(0, 7).Radius(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).
					BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
				rBtn.Children(func() { ui.Text(c, "Reset").FontSize(10.5).TextColor(tc.TextMuted) })
				if rBtn.Clicked() {
					sm.EnableSnapshots = false
					if a.Agent != nil {
						a.Agent.SetSnapshotsEnabled(false)
					}
				}
			}
			prevSnaps := sm.EnableSnapshots
			ui.Switch(c, &sm.EnableSnapshots)
			if sm.EnableSnapshots != prevSnaps && a.Agent != nil {
				a.Agent.SetSnapshotsEnabled(sm.EnableSnapshots)
			}
		})
	})

	// CR-SEC-01: Per-project Full-Access Safety Whitelist (grouped under Advanced toggle)
	wsDir := ""
	if a.Workspace != nil {
		wsDir = a.Workspace.RootDir
	}
	if a.SettingsShowAdvanced {
		settingsCard(c, tc, func() {
			ui.Column(c).Gap(10).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Full-Access Safety Whitelist").FontSize(13).FontWeight(600)
						Badge(c, tc, "Advanced", tc.Accent)
					})
					ui.Text(c, "High-risk commands (rm -rf, git push --force, DROP TABLE) and out-of-workspace writes require approval even in Full access mode unless whitelisted for the active project.").FontSize(11.5).TextColor(tc.TextMuted)
				})
				if wsDir == "" {
					ui.Text(c, "Open a project workspace to configure per-project safety whitelist patterns.").FontSize(11.5).TextColor(tc.TextMuted)
				} else {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c.Key("safety-wl-input"), &sm.SafetyWhitelistDraft).
							Placeholder("e.g. rm -rf ./dist or /tmp/shared/").Grow(1)
						addBtn := ui.Button(c.Key("safety-wl-add"), "Add")
						if addBtn.Clicked() && strings.TrimSpace(sm.SafetyWhitelistDraft) != "" {
							sm.AddSafetyWhitelist(wsDir, sm.SafetyWhitelistDraft)
							sm.SafetyWhitelistDraft = ""
						}
					})
					entries := sm.GetSafetyWhitelist(wsDir)
					if len(entries) > 0 {
						ui.Row(c).Gap(6).Wrap().Children(func() {
							for i, pat := range entries {
								p := pat
								chip := ui.Row(c.Key(fmt.Sprintf("safety-wl-%d", i))).Height(24).Padding(0, 8).Gap(6).
									Radius(6).AlignItems(ui.Center).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
								chip.Children(func() {
									ui.Text(c, p).FontSize(11).TextColor(tc.Text)
									rm := ui.Row(c.Key(fmt.Sprintf("safety-wl-rm-%d", i))).Size(14, 14).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
									rm.Children(func() {
										ui.Icon(c, icons.TablerX).Width(10).Height(10).TextColor(tc.IconMuted)
									})
									if rm.Clicked() {
										sm.RemoveSafetyWhitelist(wsDir, p)
									}
								})
							}
						})
					}
				}
			})
		})
	} else {
		ui.Row(c.Key("general-adv-hint")).Padding(2, 4).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Children(func() {
			ui.Text(c, "1 more setting in Advanced (Full-Access Safety Whitelist)").FontSize(11).TextColor(tc.TextMuted)
			showBtn := ui.Row(c.Key("general-show-adv")).Padding(2, 7).Radius(5).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
			showBtn.Children(func() {
				ui.Text(c, "Show").FontSize(10.5).FontWeight(500).TextColor(tc.Accent)
			})
			if showBtn.Clicked() {
				a.SettingsShowAdvanced = true
			}
		})
	}

	if generalChanged > 0 {
		ui.Row(c.Key("general-changed-footer")).Padding(6, 10).Radius(8).AlignItems(ui.Center).Gap(8).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(tc.Accent)
			ui.Text(c, fmt.Sprintf("%d changed in General", generalChanged)).FontSize(11).TextColor(tc.TextMuted).Grow(1)
			rstAll := ui.Row(c.Key("general-rst-all")).Height(24).Padding(0, 9).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				BorderWidth(1).BorderColor(tc.Border)
			rstAll.Children(func() { ui.Text(c, "Reset General").FontSize(11).FontWeight(500).TextColor(tc.Text) })
			if rstAll.Clicked() {
				sm.AutoSave = true
				sm.EnableSnapshots = false
				if a.Agent != nil {
					a.Agent.SetSnapshotsEnabled(false)
				}
			}
		})
	}
}

func (a *AppUI) renderSettingsTabAppearance(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	settingsSectionHeader(c, tc, "Appearance & Themes", "Customize UI color palettes, semi-transparent glass, custom backgrounds, dark/light mode, and layout options.")
	tm := a.ThemeMgr

	// 1. Dark / Light Toggle
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Text(c, "APPEARANCE MODE").FontSize(10).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted)
			ui.Row(c).Gap(8).Children(func() {
				darkBtn := func() ui.Element {
					if tm.Appearance == "dark" {
						return ui.PrimaryButton(c, "")
					}
					return ui.Button(c, "")
				}()
				darkBtn.Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerMoon).Width(13).Height(13)
						ui.Text(c, "Dark Mode").FontSize(12).FontWeight(600)
					})
				})
				if darkBtn.Clicked() {
					tm.Appearance = "dark"
					a.SaveUIPrefs()
				}

				lightBtn := func() ui.Element {
					if tm.Appearance == "light" {
						return ui.PrimaryButton(c, "")
					}
					return ui.Button(c, "")
				}()
				lightBtn.Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerSun).Width(13).Height(13)
						ui.Text(c, "Light Mode").FontSize(12).FontWeight(600)
					})
				})
				if lightBtn.Clicked() {
					tm.Appearance = "light"
					a.SaveUIPrefs()
				}
			})
		})
	})

	// 2. Palette Swatches
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Text(c, fmt.Sprintf("COLOR PALETTE (%d BUILT-IN PACKS)", len(tm.AvailablePalettes()))).FontSize(10).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted)
			ui.Row(c).Gap(8).Wrap().Children(func() {
				for _, p := range tm.AvailablePalettes() {
					thisP := p
					isSel := (tm.PaletteID == thisP.ID)
					card := ui.Row(c.Key("pal-card-"+thisP.ID)).Radius(8).Padding(8, 12).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					card.Children(func() {
						ui.Box(c).Size(12, 12).Radius(6).Background(theme.SwatchColor(thisP.SwatchHex))
						ui.Text(c, thisP.Name).FontSize(12).FontWeight(func() int {
							if isSel {
								return 600
							}
							return 400
						}())
						if isSel {
							ui.Icon(c, icons.TablerCheck).Width(13).Height(13).TextColor(tc.Accent)
						}
					})
					if isSel {
						card.Background(tc.Accent.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.45))
					} else {
						card.Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border)
						if card.Hovered() {
							card.Background(tc.ToolbarControlHover)
						}
					}
					if card.Clicked() {
						tm.PaletteID = thisP.ID
						a.SaveUIPrefs()
					}
				}
			})
		})
	})

	// 3. Semi-Transparent Glass Controls (works with ANY palette)
	settingsCard(c, tc, func() {
		glassActive := tm.IsGlassActive()
		ui.Column(c).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(30, 30).Radius(8).Background(tc.Accent.Alpha(0.12)).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerSparkles).Width(15).Height(15).TextColor(tc.Accent)
				})
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "Semi-Transparent Glass").FontSize(13).FontWeight(600)
					ui.Text(c, "Make chrome, sidebars, editor, and terminal translucent over OS vibrancy or your custom background.").FontSize(11).TextColor(tc.TextMuted)
				})
				toggleLbl := "Off"
				if glassActive {
					toggleLbl = "Enabled"
				}
				toggleBtn := func() ui.Element {
					if glassActive {
						return ui.PrimaryButton(c.Key("glass-toggle-btn"), toggleLbl).FontSize(11.5)
					}
					return ui.Button(c.Key("glass-toggle-btn"), toggleLbl).FontSize(11.5)
				}()
				if toggleBtn.Clicked() {
					if glassActive {
						tm.GlassEnabled = false
						if tm.PaletteID == theme.ThemePaletteGlass {
							tm.PaletteID = theme.ThemePaletteDefault
						}
					} else {
						tm.GlassEnabled = true
					}
					a.SaveUIPrefs()
				}
			})

			if glassActive && !tm.SupportsVibrancy && !tm.HasBackground() {
				settingsNoticeBanner(c, tc, icons.TablerSparkles,
					"Select a window background below",
					"OS window vibrancy is unavailable on this platform — add a gradient preset or custom image to show through the glass.",
					tc.Info)
			}

			if glassActive {
				ui.Column(c).Gap(8).Padding(10, 12).Radius(9).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					opVal := float64(tm.EffectiveGlassOpacity())
					prevOp := opVal
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, "Glass Opacity").FontSize(12).FontWeight(500).Width(110)
						ui.Slider(c.Key("glass-opacity-slider"), &opVal, float64(theme.MinGlassOpacity), float64(theme.MaxGlassOpacity)).Grow(1)
						ui.Text(c, fmt.Sprintf("%d%%", int(opVal*100+0.5))).FontSize(11.5).FontWeight(600).TextColor(tc.TextMuted).Width(38)
					})
					if opVal != prevOp {
						tm.GlassOpacity = float32(opVal)
						tm.GlassOpacitySet = true
					}
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Presets:").FontSize(11).TextColor(tc.TextMuted)
						for _, gp := range []struct {
							Label string
							Val   float32
						}{
							{"Clear (0%)", 0.00},
							{"Light (22%)", 0.22},
							{"Balanced (42%)", theme.DefaultGlassOpacity},
							{"Frosted (75%)", 0.75},
						} {
							thisGP := gp
							isCur := tm.EffectiveGlassOpacity() >= thisGP.Val-0.02 && tm.EffectiveGlassOpacity() <= thisGP.Val+0.02
							chip := ui.Row(c.Key("glass-pre-"+thisGP.Label)).Height(24).Radius(6).Padding(0, 9).
								AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
							if isCur {
								chip.Background(tc.Accent.Alpha(0.15)).BorderColor(tc.Accent.Alpha(0.5))
							} else {
								chip.Background(tc.Surface).BorderColor(tc.Border)
								if chip.Hovered() {
									chip.Background(tc.ToolbarControlHover)
								}
							}
							chip.Children(func() {
								ui.Text(c, thisGP.Label).FontSize(11).FontWeight(500)
							})
							if chip.Clicked() {
								tm.GlassOpacity = thisGP.Val
								tm.GlassOpacitySet = true
								a.SaveUIPrefs()
							}
						}
					})
				})
			}
		})
	})

	// 4. Window Background (None / Ambient Gradient Preset / Custom Image)
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(30, 30).Radius(8).Background(tc.Accent.Alpha(0.12)).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerPhoto).Width(15).Height(15).TextColor(tc.Accent)
				})
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "Window Background").FontSize(13).FontWeight(600)
					ui.Text(c, "Layer an ambient gradient or custom wallpaper image behind semi-transparent glass panels.").FontSize(11).TextColor(tc.TextMuted)
				})
			})

			// Source mode pills
			ui.Row(c).Gap(6).Children(func() {
				for _, srcOpt := range []struct{ ID, Label string }{
					{theme.BackgroundKindNone, "None"},
					{theme.BackgroundKindPreset, "Gradient Preset"},
					{theme.BackgroundKindImage, "Custom Image"},
				} {
					thisOpt := srcOpt
					active := tm.BackgroundKind == thisOpt.ID
					btn := func() ui.Element {
						if active {
							return ui.PrimaryButton(c.Key("bg-kind-"+thisOpt.ID), thisOpt.Label).FontSize(11.5)
						}
						return ui.Button(c.Key("bg-kind-"+thisOpt.ID), thisOpt.Label).FontSize(11.5)
					}()
					if btn.Clicked() {
						tm.BackgroundKind = thisOpt.ID
						if thisOpt.ID == theme.BackgroundKindPreset {
							if tm.BackgroundPreset == "" {
								tm.BackgroundPreset = theme.BackgroundPresetAurora
							}
							if !tm.IsGlassActive() {
								tm.GlassEnabled = true
							}
						} else if thisOpt.ID == theme.BackgroundKindImage {
							if !tm.IsGlassActive() {
								tm.GlassEnabled = true
							}
							if strings.TrimSpace(tm.BackgroundImage) == "" {
								a.pickBackgroundImageFile()
							}
						}
						a.SaveUIPrefs()
					}
				}
			})

			// Preset grid
			if tm.BackgroundKind == theme.BackgroundKindPreset {
				ui.Row(c).Gap(8).Wrap().Children(func() {
					for _, pr := range theme.AvailableBackgroundPresets() {
						thisPr := pr
						isSel := tm.BackgroundPreset == thisPr.ID
						stops := thisPr.DarkStops
						if !tm.IsDark() {
							stops = thisPr.LightStops
						}
						card := ui.Row(c.Key("bg-preset-"+thisPr.ID)).Radius(8).Padding(7, 11).Gap(8).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
						card.Children(func() {
							ui.Box(c).Size(22, 16).Radius(4).BorderWidth(1).BorderColor(tc.Border).
								LinearGradient(ui.LinearGradient{Angle: thisPr.Angle, Stops: stops, Oklab: true})
							ui.Text(c, thisPr.Name).FontSize(12).FontWeight(func() int {
								if isSel {
									return 600
								}
								return 400
							}())
							if isSel {
								ui.Icon(c, icons.TablerCheck).Width(13).Height(13).TextColor(tc.Accent)
							}
						})
						if isSel {
							card.Background(tc.Accent.Alpha(0.14)).BorderColor(tc.Accent.Alpha(0.45))
						} else {
							card.Background(tc.Canvas).BorderColor(tc.Border)
							if card.Hovered() {
								card.Background(tc.ToolbarControlHover)
							}
						}
						if card.Clicked() {
							tm.BackgroundKind = theme.BackgroundKindPreset
							tm.BackgroundPreset = thisPr.ID
							if !tm.IsGlassActive() {
								tm.GlassEnabled = true
							}
							a.SaveUIPrefs()
						}
					}
				})
			}

			// Custom image picker
			if tm.BackgroundKind == theme.BackgroundKindImage {
				ui.Column(c).Gap(8).Padding(10, 12).Radius(9).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if ci := a.resolveBackgroundImage(tm.BackgroundImage); ci != nil && ci.src != nil {
							ui.Box(c).Size(44, 30).Radius(6).BorderWidth(1).BorderColor(tc.Border).Clip().Children(func() {
								ui.Image(c, ci.src).Fill().Fit(ui.Cover)
							})
						}
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							label := "No image selected"
							if strings.TrimSpace(tm.BackgroundImage) != "" {
								label = filepath.Base(tm.BackgroundImage)
							}
							ui.Text(c, label).FontSize(12).FontWeight(600).SingleLine()
							if strings.TrimSpace(tm.BackgroundImage) != "" {
								ui.Text(c, tm.BackgroundImage).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
							}
						})
						if settingsActionPill(c, tc, "bg-choose-img", "Choose Image...", icons.TablerFolderOpen, true).Clicked() {
							a.pickBackgroundImageFile()
						}
						if strings.TrimSpace(tm.BackgroundImage) != "" {
							if settingsActionPill(c, tc, "bg-clear-img", "Clear", icons.TablerTrash, false).Clicked() {
								tm.BackgroundImage = ""
								tm.BackgroundKind = theme.BackgroundKindNone
								a.bgImagePath = ""
								a.bgImageCached = nil
								a.SaveUIPrefs()
							}
						}
					})
				})
			}

			// Background opacity & blur sliders
			if tm.HasBackground() {
				ui.Column(c).Gap(8).Padding(10, 12).Radius(9).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					bgOp := float64(tm.EffectiveBackgroundOpacity())
					prevBgOp := bgOp
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, "Background Opacity").FontSize(12).FontWeight(500).Width(130)
						ui.Slider(c.Key("bg-opacity-slider"), &bgOp, float64(theme.MinBackgroundOpacity), float64(theme.MaxBackgroundOpacity)).Grow(1)
						ui.Text(c, fmt.Sprintf("%d%%", int(bgOp*100+0.5))).FontSize(11.5).FontWeight(600).TextColor(tc.TextMuted).Width(38)
					})
					if bgOp != prevBgOp {
						tm.BackgroundOpacity = float32(bgOp)
						tm.BackgroundOpacitySet = true
					}

					bgBlur := float64(tm.EffectiveBackgroundBlur())
					prevBgBlur := bgBlur
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, "Background Blur").FontSize(12).FontWeight(500).Width(130)
						ui.Slider(c.Key("bg-blur-slider"), &bgBlur, 0, float64(theme.MaxBackgroundBlur)).Grow(1)
						ui.Text(c, fmt.Sprintf("%d px", int(bgBlur+0.5))).FontSize(11.5).FontWeight(600).TextColor(tc.TextMuted).Width(38)
					})
					if bgBlur != prevBgBlur {
						tm.BackgroundBlur = float32(bgBlur)
					}
				})
			}
		})
	})

	// 5. Chat Lane Width & Diff Color Scheme
	settingsCard(c, tc, func() {
		ui.Row(c).Gap(24).Children(func() {
			ui.Column(c).Grow(1).Gap(8).Children(func() {
				ui.Text(c, "Chat Lane Width").FontSize(12).FontWeight(600)
				ui.Row(c).Gap(6).Wrap().Children(func() {
					for _, opt := range []struct{ ID, Label string }{
						{"comfortable", "Comfortable (736px)"},
						{"wide", "Wide (928px)"},
						{"full", "Full"},
					} {
						thisOpt := opt
						btn := func() ui.Element {
							if tm.ChatWidth == thisOpt.ID {
								return ui.PrimaryButton(c, thisOpt.Label).FontSize(11)
							}
							return ui.Button(c, thisOpt.Label).FontSize(11)
						}()
						if btn.Clicked() {
							tm.ChatWidth = thisOpt.ID
							a.SaveUIPrefs()
						}
					}
				})
			})

			ui.Column(c).Grow(1).Gap(8).Children(func() {
				ui.Text(c, "Diff Scheme").FontSize(12).FontWeight(600)
				ui.Row(c).Gap(6).Wrap().Children(func() {
					for _, opt := range []struct{ ID, Label string }{
						{"classic", "Classic (Green/Red)"},
						{"modern", "Modern (Blue/Orange)"},
					} {
						thisOpt := opt
						btn := func() ui.Element {
							if tm.DiffScheme == thisOpt.ID {
								return ui.PrimaryButton(c, thisOpt.Label).FontSize(11)
							}
							return ui.Button(c, thisOpt.Label).FontSize(11)
						}()
						if btn.Clicked() {
							tm.DiffScheme = thisOpt.ID
							a.SaveUIPrefs()
						}
					}
				})
			})
		})
	})
}

func (a *AppUI) renderSettingsTabShortcuts(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	settingsSectionHeader(c, tc, "Terminal & Shortcuts", "Default shell configuration and categorized keyboard shortcuts reference.")

	settingsCard(c, tc, func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.TablerTerminal).Width(14).Height(14).TextColor(tc.Accent)
				ui.Text(c, "Default Shell").FontSize(12.5).FontWeight(600)
			})
			ui.Select(c, &sm.DefaultShell, []string{"/bin/zsh", "/bin/bash", "/bin/sh"})
		})
	})

	settingsCard(c, tc, func() {
		a.renderKeybindingRemapper(c, tc)
	})

	type scItem struct{ Key, Desc string }
	groups := []struct {
		Title string
		Items []scItem
	}{
		{
			Title: "MODES & NAVIGATION",
			Items: []scItem{
				{"⌘1", "Switch to Agent Chat Mode"},
				{"⌘2", "Switch to Studio Mode"},
				{"⌘P / ⌘K", "Quick open file / command palette"},
				{"⇧⌘P", "Open command palette directly"},
				{"⌘M", "Select AI Model & Harness"},
				{"⌥⌘O", "Switch workspace / project"},
			},
		},
		{
			Title: "FILES & EXTERNAL TOOLS",
			Items: []scItem{
				{"⌘S", "Save active editor file"},
				{"⌥⌘R", "Reveal workspace or active file in Finder"},
				{"⌥⌘T", "Open workspace in External Terminal (alias ⇧⌘C)"},
				{"⇧⌘F", "Search across project files"},
				{"⇧⌘G", "Open Git Client"},
				{"⇧⌘E", "Send Studio artifact to Editor"},
			},
		},
		{
			Title: "WORKSPACE & PANELS",
			Items: []scItem{
				{"⌘N", "Start a new agent task"},
				{"⌘B", "Toggle left sidebar"},
				{"⌘J", "Toggle right drawer"},
				{"⌘`", "Toggle bottom terminal drawer"},
				{"⌘,", "Open Settings"},
				{"⌘/", "Toggle Dark / Light appearance"},
				{"⌘W", "Close active editor tab"},
				{"Ctrl+Tab / ⇧Ctrl+Tab", "Cycle editor tabs"},
			},
		},
	}

	for _, g := range groups {
		grp := g
		settingsCard(c, tc, func() {
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, grp.Title).FontSize(10).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted)
				for idx, sc := range grp.Items {
					s := sc
					row := ui.Row(c.Key("sc-"+grp.Title+"-"+s.Key)).Height(30).Padding(0, 6).AlignItems(ui.Center)
					if idx > 0 {
						row.BorderWidth(1, 0, 0, 0).BorderColor(tc.Border.Alpha(0.4))
					}
					row.Children(func() {
						ui.Text(c, s.Desc).FontSize(12).TextColor(tc.Text).Grow(1)
						kbd := ui.Row(c).Radius(5).Padding(2, 8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border)
						kbd.Children(func() {
							ui.Text(c, s.Key).FontSize(11).FontWeight(600).TextColor(tc.Accent)
						})
					})
				}
			})
		})
	}
}

// localLLMOnline reports whether a local LLM server (Ollama or LM Studio)
// answers on its well-known port. Probed off the render path with a 30s
// cache; until the first probe returns it shows the previous result.
func (a *AppUI) localLLMOnline() bool {
	if time.Since(a.localLLMCheckedAt) < 30*time.Second {
		return a.localLLMOnlineFlag
	}
	a.localLLMCheckedAt = time.Now()
	go func() {
		online := probeLocalEndpoint("http://localhost:11434/api/tags") ||
			probeLocalEndpoint("http://localhost:1234/v1/models")
		a.runOnUI(func() {
			a.localLLMOnlineFlag = online
			a.invalidateUI()
		})
	}()
	return a.localLLMOnlineFlag
}

// probeLocalEndpoint performs a short HEAD/GET reachability check.
func probeLocalEndpoint(url string) bool {
	client := &http.Client{Timeout: 1200 * time.Millisecond}
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode < 500
}

func settingsSectionHeader(c *ui.Context, tc theme.ThemeColors, title, desc string) {
	ui.Column(c).Gap(4).Padding(0, 0, 6, 0).Children(func() {
		ui.Text(c, title).FontSize(18).FontWeight(600).TextColor(tc.Text)
		ui.Text(c, desc).FontSize(12.5).TextColor(tc.TextMuted)
	})
}

func settingsCard(c *ui.Context, tc theme.ThemeColors, children func()) {
	ui.Column(c).Padding(16, 18).Radius(12).Background(tc.Surface).
		BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Children(children)
}

func settingsDivider(c *ui.Context, tc theme.ThemeColors) {
	ui.Box(c).Height(1).FillWidth().Background(tc.Border.Alpha(0.5))
}

func settingsActionPill(c *ui.Context, tc theme.ThemeColors, key, label string, icon *ui.SVG, accent bool) ui.Element {
	bg := tc.SurfaceRaised
	bdr := tc.Border.Alpha(0.7)
	fg := tc.Text
	icColor := tc.IconMuted
	if accent {
		bg = tc.Accent
		bdr = tc.Accent
		fg = tc.AccentForeground
		icColor = tc.AccentForeground
	}
	btn := ui.Row(c.Key(key)).Height(30).Radius(8).Padding(0, 12).Gap(6).AlignItems(ui.Center).
		Background(bg).BorderWidth(1).BorderColor(bdr).Cursor(ui.CursorPointer)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Width(13).Height(13).TextColor(icColor)
		}
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(fg)
	})
	if btn.Hovered() {
		if accent {
			btn.Opacity(0.9)
		} else {
			btn.Background(tc.Text.Alpha(0.06))
		}
	}
	return btn
}

func settingsNoticeBanner(c *ui.Context, tc theme.ThemeColors, icon *ui.SVG, title, desc string, tone ui.Color) {
	ui.Row(c).FillWidth().Padding(10, 14).Radius(10).Gap(10).AlignItems(ui.Center).
		Background(tone.Alpha(0.08)).BorderWidth(1).BorderColor(tone.Alpha(0.3)).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Width(16).Height(16).TextColor(tone).Shrink(0)
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(tone)
			if desc != "" {
				ui.Text(c, desc).FontSize(11).TextColor(tc.TextMuted)
			}
		})
	})
}

func settingsEmptyState(c *ui.Context, tc theme.ThemeColors, icon *ui.SVG, title, desc string) {
	settingsCard(c, tc, func() {
		ui.Column(c).FillWidth().Center().Padding(20, 16).Gap(6).Children(func() {
			if icon != nil {
				ui.Box(c).Size(36, 36).Radius(10).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icon).Width(18).Height(18).TextColor(tc.IconMuted)
				})
			}
			ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(tc.Text)
			if desc != "" {
				ui.Text(c, desc).FontSize(11.5).TextColor(tc.TextMuted)
			}
		})
	})
}
