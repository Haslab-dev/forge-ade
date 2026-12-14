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
		ui.Column(c).Fill().Children(func() {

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

			// 1. Header Bar: Back Button, Breadcrumb, Search Bar, Close Button
			ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, rightPad, 0, leftPad).Gap(12).AlignItems(ui.Center).
				Background(tc.Chrome).BorderWidth(0, 0, 1, 0).BorderColor(tc.ToolbarBorder).DragWindow().Children(func() {

				backBtn := ui.Row(c.Key("settings-back-btn")).Height(28).Radius(7).Padding(0, 9).Gap(6).AlignItems(ui.Center).
					Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.ToolbarBorder).Cursor(ui.CursorPointer)
				if backBtn.Hovered() {
					backBtn.Background(tc.ToolbarControlHover)
				}
				backBtn.Children(func() {
					ui.Icon(c, icons.TablerArrowLeft).Width(13).Height(13).TextColor(tc.IconMuted)
					ui.Text(c, "Back to workspace").FontSize(12).FontWeight(500).TextColor(tc.Text)
				})
				if backBtn.Clicked() {
					a.closeSettings()
				}

				// Breadcrumb
				sectionName := settingsSectionTitle(sm.ActiveTab)
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Settings").FontSize(12.5).TextColor(tc.TextMuted)
					ui.Icon(c, icons.TablerChevronRight).Width(11).Height(11).TextColor(tc.IconMuted)
					ui.Text(c, sectionName).FontSize(12.5).FontWeight(600).TextColor(tc.Text)
				})

				ui.Box(c).Grow(1)

				closeBtn := ui.Row(c.Key("settings-close-btn")).Size(26, 26).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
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

			// 2. Main Body: Split Scrollable Sidebar & Centered Content Area
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				// Left Navigation Sidebar (228px, scrollable so all 19 sections fit any viewport)
				navOuter := ui.Box(c).Width(228).FillHeight()
				if a.glassBlurActive() {
					navOuter.Material(glass.Blur{Radius: 18})
				}
				navOuter.Children(func() {
					ui.Column(c).Fill().Background(tc.Sidebar).
						BorderWidth(0, 1, 0, 0).BorderColor(tc.SidebarBorder).Children(func() {
						ui.Scroll(c.Key("settings-nav-scroll")).Grow(1).Children(func() {
							ui.Column(c).Padding(12, 10, 20, 10).Gap(12).Children(func() {
								// Single unified Search-to-Jump bar in Settings rail (CR-UI-02)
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

								a.SettingsSearchQuery = sm.SearchQuery
								sq := strings.ToLower(strings.TrimSpace(sm.SearchQuery))
								if sq != "" {
									type navMatch struct {
										tab   int
										label string
										icon  *ui.SVG
									}
									allNav := []navMatch{
										{settings.SettingsTabModels, "Providers & Models", icons.TablerPackage},
										{settings.SettingsTabAgents, "ACP & Agent CLIs", icons.TablerBot},
										{settings.SettingsTabAccounts, "Accounts & Quota", icons.TablerUser},
										{settings.SettingsTabStudio, "Studio & Generative APIs", icons.TablerSparkles},
										{settings.SettingsTabSubagents, "Agent Personas", icons.TablerUser},
										{settings.SettingsTabUsage, "Usage Stats", icons.TablerChartBar},
										{settings.SettingsTabMCP, "MCP Servers", icons.TablerPlug},
										{settings.SettingsTabSkills, "Skills", icons.TablerWand},
										{settings.SettingsTabPlugins, "Plugins", icons.TablerPuzzle},
										{settings.SettingsTabCommands, "Slash Commands", icons.TablerCode},
										{settings.SettingsTabGeneral, "General", icons.TablerSettings},
										{settings.SettingsTabAppearance, "Appearance", icons.TablerPalette},
										{settings.SettingsTabPets, "Coding Pet", icons.TablerRobot},
										{settings.SettingsTabShortcuts, "Shortcuts & Keys", icons.TablerKeyboard},
										{settings.SettingsTabMemory, "Memory", icons.TablerBrain},
										{settings.SettingsTabSearch, "Web Search", icons.TablerSearch},
										{settings.SettingsTabBrowser, "Browser Use", icons.TablerWorld},
										{settings.SettingsTabComputer, "Computer Use", icons.TablerCpu},
										{settings.SettingsTabIndexing, "Codebase Indexing", icons.TablerDatabase},
										{settings.SettingsTabAutos, "Automations", icons.TablerClock},
										{settings.SettingsTabHooks, "Lifecycle Hooks", icons.TablerGitFork},
									}
									ui.Column(c).Gap(2).Children(func() {
										for _, nm := range allNav {
											if strings.Contains(strings.ToLower(nm.label), sq) {
												a.renderSettingsNavItem(c, tc, sm, nm.tab, nm.label, nm.icon, "")
											}
										}
									})
									return
								}

								navGroup := func(title string, items func()) {
									ui.Column(c).Gap(2).Children(func() {
										ui.Row(c).Padding(2, 8, 4, 8).Children(func() {
											ui.Text(c, title).FontSize(10).FontWeight(700).LetterSpacing(0.6).
												TextColor(tc.SidebarMutedForeground)
										})
										items()
									})
								}

								navGroup("MODELS & AGENTS", func() {
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabModels, "Providers & Models", icons.TablerPackage, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabAgents, "ACP & Agent CLIs", icons.TablerBot, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabAccounts, "Accounts & Quota", icons.TablerUser, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabStudio, "Studio & Generative APIs", icons.TablerSparkles, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabSubagents, "Agent Personas", icons.TablerUser, "")
								})

								navGroup("ANALYTICS", func() {
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabUsage, "Usage Stats", icons.TablerChartBar, "")
								})

								navGroup("EXTENSIONS & TOOLS", func() {
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabMCP, "MCP Servers", icons.TablerPlug, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabSkills, "Skills", icons.TablerWand, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabPlugins, "Plugins", icons.TablerPuzzle, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabCommands, "Slash Commands", icons.TablerCode, "")
								})

								navGroup("WORKSPACE & AUTOMATION", func() {
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabGeneral, "General", icons.TablerSettings, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabAppearance, "Appearance", icons.TablerPalette, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabPets, "Coding Pet", icons.TablerRobot, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabShortcuts, "Shortcuts & Keys", icons.TablerKeyboard, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabMemory, "Memory", icons.TablerBrain, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabSearch, "Web Search", icons.TablerSearch, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabBrowser, "Browser Use", icons.TablerWorld, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabComputer, "Computer Use", icons.TablerCpu, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabIndexing, "Codebase Indexing", icons.TablerDatabase, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabAutos, "Automations", icons.TablerClock, "")
									a.renderSettingsNavItem(c, tc, sm, settings.SettingsTabHooks, "Lifecycle Hooks", icons.TablerGitFork, "")
								})
							})
						})
					})
				})

				// Right Content Pane (canvas background + max-width editorial lane)
				ui.Column(c).Grow(1).FillHeight().Background(tc.Canvas).Children(func() {
					ui.Scroll(c.Key("settings-content-scroll")).Grow(1).Children(func() {
						ui.Column(c).FillWidth().Padding(22, 32, 36, 32).AlignItems(ui.Center).Children(func() {
							// Forms read best in a narrow editorial lane; dashboards
							// with metric tables need the wider one.
							laneWidth := float32(720)
							if sm.ActiveTab == settings.SettingsTabUsage {
								laneWidth = 1040
							}
							ui.Column(c).FillWidth().MaxWidth(laneWidth).Gap(18).Children(func() {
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
								case settings.SettingsTabSubagents:
									a.renderSettingsTabSubagents(c, tc, sm)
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
	case settings.SettingsTabSubagents:
		return "Agent Personas"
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

func (a *AppUI) renderSettingsNavItem(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager, tab int, label string, icon *ui.SVG, badge string) {
	// Search filter hides non-matching sections (SettingsScreen parity).
	if q := strings.ToLower(strings.TrimSpace(sm.SearchQuery)); q != "" && !strings.Contains(strings.ToLower(label), q) {
		return
	}

	isActive := (sm.ActiveTab == tab)
	btn := ui.Row(c.Key("nav-tab-"+label)).Height(30).Radius(8).Padding(0, 8).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	btn.Children(func() {
		if isActive {
			ui.Box(c).Size(3, 14).Radius(2).Background(tc.Accent).Shrink(0)
		} else {
			ui.Box(c).Size(3, 14).Shrink(0)
		}
		ic := ui.Icon(c, icon).Width(14).Height(14)
		if isActive {
			ic.TextColor(tc.Accent)
		} else {
			ic.TextColor(tc.IconMuted)
		}

		txt := ui.Text(c, label).FontSize(12).Grow(1).SingleLine()
		if isActive {
			txt.FontWeight(600).TextColor(tc.Text)
		} else {
			txt.TextColor(tc.SidebarForeground)
		}

		if badge != "" {
			b := ui.Row(c).Radius(4).Padding(1, 5).Background(tc.Accent.Alpha(0.15))
			b.Children(func() {
				ui.Text(c, badge).FontSize(9).FontWeight(700).TextColor(tc.Accent)
			})
		}
	})

	if isActive {
		btn.Background(tc.SidebarRowSelected)
	} else if btn.Hovered() {
		btn.Background(tc.SidebarRowHover)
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

	settingsCard(c, tc, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "Auto Save Files").FontSize(13).FontWeight(600)
				ui.Text(c, "Automatically persist modified buffers to disk every 30 seconds.").FontSize(11.5).TextColor(tc.TextMuted)
			})
			ui.Switch(c, &sm.AutoSave)
		})
	})

	settingsCard(c, tc, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "Workspace Snapshots").FontSize(13).FontWeight(600)
				ui.Text(c, "Create automatic pre-turn checkpoints under .forge/snapshots/ (off by default to save disk space).").FontSize(11.5).TextColor(tc.TextMuted)
			})
			prevSnaps := sm.EnableSnapshots
			ui.Switch(c, &sm.EnableSnapshots)
			if sm.EnableSnapshots != prevSnaps && a.Agent != nil {
				a.Agent.SetSnapshotsEnabled(sm.EnableSnapshots)
			}
		})
	})

	// CR-SEC-01: Per-project Full-Access Safety Whitelist
	wsDir := ""
	if a.Workspace != nil {
		wsDir = a.Workspace.RootDir
	}
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "Full-Access Safety Whitelist").FontSize(13).FontWeight(600)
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
				{"⌘2", "Switch to Code Editor Mode"},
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
	ui.Column(c).Gap(4).Padding(0, 0, 10, 0).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
		ui.Text(c, title).FontSize(18).FontWeight(700).TextColor(tc.Text)
		ui.Text(c, desc).FontSize(12).TextColor(tc.TextMuted)
	})
}

func settingsCard(c *ui.Context, tc theme.ThemeColors, children func()) {
	ui.Column(c).Padding(16, 18).Radius(12).Background(tc.Surface).
		BorderWidth(1).BorderColor(tc.Border).Children(children)
}

func settingsDivider(c *ui.Context, tc theme.ThemeColors) {
	ui.Box(c).Height(1).FillWidth().Background(tc.Border.Alpha(0.5))
}

func settingsActionPill(c *ui.Context, tc theme.ThemeColors, key, label string, icon *ui.SVG, accent bool) ui.Element {
	bg := tc.Surface
	bdr := tc.Border
	fg := tc.Text
	icColor := tc.IconMuted
	if accent {
		bg = tc.Accent.Alpha(0.14)
		bdr = tc.Accent.Alpha(0.35)
		fg = tc.Accent
		icColor = tc.Accent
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
			btn.Background(tc.Accent.Alpha(0.22))
		} else {
			btn.Background(tc.SurfaceRaised)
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
