package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderSettingsTabSearch renders the Web Search Providers screen: API keys
// and enable toggles for the native (non-MCP) search engine backends.
// Priority order: parallel -> exa -> firecrawl -> duckduckgo (manual).
func (a *AppUI) renderSettingsTabSearch(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	settingsSectionHeader(c, tc, "Web Search Providers",
		"Native search engine backends tried in priority order. When none are enabled the agent falls back to the manual DuckDuckGo web search.")

	if !sm.SearchDraftInit {
		sm.SearchExaKeyDraft = sm.SearchExaAPIKey
		sm.SearchFirecrawlKeyDraft = sm.SearchFirecrawlAPIKey
		sm.SearchDraftInit = true
	}

	ui.Column(c.Key("settings-search-pane")).Gap(20).Children(func() {
		// 1. Parallel — no API key required.
		renderSettingSectionCard(c, tc, "PARALLEL SEARCH", icons.TablerGlobe, func() {
			renderSearchProviderRow(c, tc, sm, "Parallel",
				"Parallel.ai search backend (native MCP endpoint). No API key required.",
				sm.SearchParallelEnabled, nil, nil, "")
		})

		// 2. Exa — API key required.
		renderSettingSectionCard(c, tc, "EXA SEARCH", icons.TablerSearch, func() {
			renderSearchProviderRow(c, tc, sm, "Exa",
				"Exa.ai neural search (native MCP endpoint). Requires an API key.",
				sm.SearchExaEnabled, &sm.SearchExaAPIKey, &sm.SearchExaKeyDraft, "Paste Exa API key...")
		})

		// 3. Firecrawl — API key required.
		renderSettingSectionCard(c, tc, "FIRECRAWL SEARCH", icons.TablerFlame, func() {
			renderSearchProviderRow(c, tc, sm, "Firecrawl",
				"Firecrawl search + scrape (native MCP endpoint). Requires an API key.",
				sm.SearchFirecrawlEnabled, &sm.SearchFirecrawlAPIKey, &sm.SearchFirecrawlKeyDraft, "Paste Firecrawl API key...")
		})

		// 4. Manual DuckDuckGo fallback.
		renderSettingSectionCard(c, tc, "MANUAL FALLBACK (DUCKDUCKGO)", icons.TablerWorld, func() {
			renderSearchProviderRow(c, tc, sm, "DuckDuckGo (Manual)",
				"Keyless HTML scrape fallback. Used automatically when no enabled provider succeeds.",
				sm.SearchDDGEnabled, nil, nil, "")
		})

		// Priority summary.
		ui.Row(c.Key("settings-search-summary")).Padding(8, 12).Radius(7).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Gap(6).AlignItems(ui.Center).
			Children(func() {
				ui.Icon(c, icons.TablerInfoCircle).Width(12).Height(12).TextColor(tc.TextMuted)
				ui.Text(c, searchPrioritySummary(sm)).FontSize(11).TextColor(tc.TextMuted)
			})
	})
}

// renderSearchProviderRow renders one provider card body: name, status
// badge, optional API key input with save button, and an Enable/Disable
// toggle button.
func renderSearchProviderRow(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager,
	name, desc string, enabled bool, key, keyDraft *string, placeholder string) {
	hasKey := key == nil || strings.TrimSpace(*key) != ""
	active := enabled && hasKey

	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, name).FontSize(12).FontWeight(600)
			ui.Box(c).Grow(1)
			if active {
				Badge(c, tc, "ENABLED", tc.Success)
			} else if enabled {
				Badge(c, tc, "NO API KEY", tc.Warning)
			} else {
				Badge(c, tc, "DISABLED", tc.TextMuted)
			}
		})
		ui.Text(c, desc).FontSize(11).TextColor(tc.TextMuted)

		if keyDraft != nil && key != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Text(c, "API Key").FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				input := ui.TextInput(c, keyDraft).Placeholder(placeholder).Grow(1)
				input.Password()
				saveBtn := ui.PrimaryButton(c, "Save Key")
				if saveBtn.Clicked() {
					sm.SetSearchConfig(sm.SearchParallelEnabled, sm.SearchExaEnabled, sm.SearchExaKeyDraft,
						sm.SearchFirecrawlEnabled, sm.SearchFirecrawlKeyDraft, sm.SearchDDGEnabled)
					c.AddToast(ui.Toast{Title: "Saved", Description: name + " API key saved", Type: "success"})
				}
			})
		}

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			toggleBtn := ui.PrimaryButton(c, map[bool]string{true: "Disable", false: "Enable"}[enabled])
			if toggleBtn.Clicked() {
				sm.SetSearchConfig(!sm.SearchParallelEnabled, sm.SearchExaEnabled, sm.SearchExaAPIKey,
					sm.SearchFirecrawlEnabled, sm.SearchFirecrawlAPIKey, sm.SearchDDGEnabled)
			}
			status := "Off — skipped during search."
			if active {
				status = "On — tried before lower-priority providers."
			} else if enabled {
				status = "Enabled, but no API key set — paste a key first."
			}
			ui.Text(c, status).FontSize(11).TextColor(tc.TextMuted)
		})
	})
}

// searchPrioritySummary renders the current active chain, e.g.
// "Search chain: parallel → exa → manual fallback". Each toggle button
// flips exactly one provider, so derive the next state from settings.
func searchPrioritySummary(sm *settings.SettingsManager) string {
	// NOTE: called during render; enabled flags reflect the last-applied
	// state which may lag one click behind. Acceptable — the summary is
	// informational and re-renders every frame.
	var chain []string
	if sm.SearchParallelEnabled {
		chain = append(chain, "parallel")
	}
	if sm.SearchExaEnabled && strings.TrimSpace(sm.SearchExaAPIKey) != "" {
		chain = append(chain, "exa")
	}
	if sm.SearchFirecrawlEnabled && strings.TrimSpace(sm.SearchFirecrawlAPIKey) != "" {
		chain = append(chain, "firecrawl")
	}
	if len(chain) == 0 {
		if sm.SearchDDGEnabled {
			return "Search chain: manual DuckDuckGo only."
		}
		return "All providers disabled — searches will use the built-in default."
	}
	return "Search chain: " + strings.Join(chain, " → ") + " → manual fallback."
}
