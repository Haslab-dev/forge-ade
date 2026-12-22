package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/app/native/pkg/usage"
)

// Fixed widths (DIPs) of the right-aligned metric columns shared by the
// usage breakdown tables. Header and body cells both use them so the
// columns never drift apart, and none of them shrinks when the row gets
// tight: only the leading name column gives way.
const (
	usageColInput  = 80.0
	usageColOutput = 80.0
	usageColTPS    = 56.0
	usageColCache  = 104.0
	usageColTotal  = 84.0
	usageColShare  = 118.0
	usageColGap    = 12.0
	usagePadX      = 12.0
	usageHeadH     = 32.0
	usageRowH      = 50.0
	// usageTableMinW is the width at which the table starts scrolling
	// sideways instead of squeezing its columns: row padding, the six
	// metric columns, their gaps, and the shortest readable name column.
	usageTableMinW = 810.0
)

// renderSettingsTabUsage renders the comprehensive Usage Stats dashboard in Settings.
func (a *AppUI) renderSettingsTabUsage(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	if a.UsageMgr == nil {
		homeDir := a.Workspace.RootDir
		a.UsageMgr = usage.NewUsageManager(homeDir, nil)
	}

	// Initialize default filters if empty
	if sm.UsageTimeRange == "" {
		sm.UsageTimeRange = usage.TimeRange7D
	}
	if sm.UsageGroupBy == "" {
		sm.UsageGroupBy = "model"
	}
	if sm.UsageCustomStart == "" {
		sm.UsageCustomStart = time.Now().Add(-7 * 24 * time.Hour).Format("2006-01-02")
	}
	if sm.UsageCustomEnd == "" {
		sm.UsageCustomEnd = time.Now().Format("2006-01-02")
	}

	// Parse custom dates if manual date range selected
	var customStart, customEnd time.Time
	if sm.UsageTimeRange == usage.TimeRangeCustom {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(sm.UsageCustomStart)); err == nil {
			customStart = t
		}
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(sm.UsageCustomEnd)); err == nil {
			// Include full end day
			customEnd = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
		}
	}

	// Query aggregated usage
	qOpts := usage.QueryOptions{
		TimeRange:      sm.UsageTimeRange,
		CustomStart:    customStart,
		CustomEnd:      customEnd,
		FilterProvider: sm.UsageFilterProv,
		FilterModel:    sm.UsageFilterModel,
	}
	summary := a.UsageMgr.Query(qOpts)

	// 1. Top Section Header with Title, Description, and Refresh Action
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		settingsSectionHeader(c, tc, "Usage & Token Stats",
			"Monitor token consumption, prompt inputs, completions, cache reads, and cache hit efficiency across models and providers.")

		refreshBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 12).Gap(6).AlignItems(ui.Center).Shrink(0).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
		refreshBtn.Children(func() {
			ui.Icon(c, icons.TablerRefresh).Width(13).Height(13).TextColor(tc.IconMuted)
			ui.Text(c, "Refresh Stats").FontSize(12).FontWeight(500).TextColor(tc.Text).SingleLine()
		})
		if refreshBtn.Hovered() {
			refreshBtn.Background(tc.SurfaceRaised)
		}
		if refreshBtn.Clicked() {
			go a.UsageMgr.BackfillHistoricalSessions()
			c.AddToast(ui.Toast{Title: "Usage Stats Refreshed", Description: "Synchronized historical session tokens.", Type: "info"})
		}
	})

	// 2. Filter Controls Card (Time Range Presets, Custom Date Range, Model & Provider Selectors)
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(14).Children(func() {
			// Row 1: Time Range Presets
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Wrap().Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, icons.TablerClock).Width(14).Height(14).TextColor(tc.IconMuted)
					ui.Text(c, "Time Range:").FontSize(12).FontWeight(600).TextColor(tc.Text)
				})

				presets := []struct {
					ID    string
					Label string
				}{
					{usage.TimeRange1H, "Last 1h"},
					{usage.TimeRange1D, "Last 24h"},
					{usage.TimeRange7D, "Last 7d"},
					{usage.TimeRange1Month, "Last 1 Month"},
					{usage.TimeRangeCustom, "Custom Date Range"},
				}

				for _, p := range presets {
					thisP := p
					isSelected := (sm.UsageTimeRange == thisP.ID)
					btn := ui.Row(c.Key("range-btn-"+thisP.ID)).Height(28).Radius(6).Padding(0, 12).Shrink(0).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					if isSelected {
						btn.Background(tc.Accent).BorderWidth(1).BorderColor(tc.Accent)
					} else {
						btn.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
					}
					btn.Children(func() {
						txt := ui.Text(c, thisP.Label).FontSize(12).FontWeight(500).SingleLine()
						if isSelected {
							txt.TextColor(tc.AccentForeground).FontWeight(600)
						} else {
							txt.TextColor(tc.Text)
						}
					})
					if !isSelected && btn.Hovered() {
						btn.Background(tc.SurfaceRaised)
					}
					if btn.Clicked() {
						sm.UsageTimeRange = thisP.ID
					}
				}
			})

			// Row 2: Custom Date Range Inputs (Only shown when "custom" is selected)
			if sm.UsageTimeRange == usage.TimeRangeCustom {
				ui.Row(c).Padding(8, 12).Radius(6).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).
					Gap(16).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "From:").FontSize(12).FontWeight(600).TextColor(tc.TextMuted)
						ui.Row(c).Width(130).Height(28).Radius(4).Padding(0, 8).Background(tc.Surface).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Children(func() {
							ui.TextInputBase(c, &sm.UsageCustomStart).Placeholder("YYYY-MM-DD").Grow(1)
						})
					})

					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "To:").FontSize(12).FontWeight(600).TextColor(tc.TextMuted)
						ui.Row(c).Width(130).Height(28).Radius(4).Padding(0, 8).Background(tc.Surface).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Children(func() {
							ui.TextInputBase(c, &sm.UsageCustomEnd).Placeholder("YYYY-MM-DD").Grow(1)
						})
					})

					ui.Text(c, "Format: YYYY-MM-DD (e.g. 2026-11-01)").FontSize(11).TextColor(tc.TextMuted)
				})
			}

			// Row 3: Provider & Model Filters + Grouping Mode
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Wrap().Gap(12).Children(func() {
				// Provider & Model dropdown filter controls
				ui.Row(c).Gap(16).AlignItems(ui.Center).Wrap().Children(func() {
					// Provider filter
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Provider:").FontSize(12).FontWeight(600).TextColor(tc.TextMuted)
						provOptions := append([]string{"All Providers"}, summary.AvailableProviders...)
						activeProv := sm.UsageFilterProv
						if activeProv == "" {
							activeProv = "All Providers"
						}
						ui.Select(c, &activeProv, provOptions)
						if activeProv == "All Providers" {
							sm.UsageFilterProv = ""
						} else {
							sm.UsageFilterProv = activeProv
						}
					})

					// Model filter
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Model:").FontSize(12).FontWeight(600).TextColor(tc.TextMuted)
						modelOptions := append([]string{"All Models"}, summary.AvailableModels...)
						activeModel := sm.UsageFilterModel
						if activeModel == "" {
							activeModel = "All Models"
						}
						ui.Select(c, &activeModel, modelOptions)
						if activeModel == "All Models" {
							sm.UsageFilterModel = ""
						} else {
							sm.UsageFilterModel = activeModel
						}
					})

					// Reset filters button if any filter is active
					if sm.UsageFilterProv != "" || sm.UsageFilterModel != "" {
						clearBtn := ui.Row(c).Height(26).Radius(4).Padding(0, 8).Gap(4).AlignItems(ui.Center).Shrink(0).
							Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
						clearBtn.Children(func() {
							ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.IconMuted)
							ui.Text(c, "Clear Filters").FontSize(11).TextColor(tc.TextMuted).SingleLine()
						})
						if clearBtn.Clicked() {
							sm.UsageFilterProv = ""
							sm.UsageFilterModel = ""
						}
					}
				})

				// Grouping Mode Switcher
				ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Text(c, "Group By:").FontSize(12).FontWeight(600).TextColor(tc.TextMuted)

					for _, grp := range []struct {
						Key, Label string
					}{
						{"model", "Model"},
						{"provider", "Provider"},
					} {
						thisGrp := grp
						isSelected := sm.UsageGroupBy == thisGrp.Key
						btn := ui.Row(c.Key("usage-grp-"+thisGrp.Key)).Height(26).Radius(6).Padding(0, 10).Shrink(0).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
						if isSelected {
							btn.Background(tc.Accent).BorderColor(tc.Accent)
						} else {
							btn.Background(tc.Surface).BorderColor(tc.Border)
						}
						btn.Children(func() {
							txt := ui.Text(c, thisGrp.Label).FontSize(11).FontWeight(600).SingleLine()
							if isSelected {
								txt.TextColor(tc.AccentForeground)
							} else {
								txt.TextColor(tc.Text)
							}
						})
						if !isSelected && btn.Hovered() {
							btn.Background(tc.SurfaceRaised)
						}
						if btn.Clicked() {
							sm.UsageGroupBy = thisGrp.Key
						}
					}
				})
			})
		})
	})

	// 3. KPI Metric Cards. The row wraps, so the cards form a balanced grid
	// (3 × 2 at the default lane width) instead of being squeezed into a
	// single line on narrower windows.
	ui.Row(c).FillWidth().Gap(12).Wrap().Children(func() {
		// Card 1: Input Tokens
		renderUsageKpiCard(c, tc, "Input Tokens", formatTokensCompact(summary.TotalInputTokens),
			formatExactTokens(summary.TotalInputTokens)+" prompt tokens", icons.TablerArrowDownLeft, tc.Text)

		// Card 2: Output Tokens
		renderUsageKpiCard(c, tc, "Output Tokens", formatTokensCompact(summary.TotalOutputTokens),
			formatExactTokens(summary.TotalOutputTokens)+" generated tokens", icons.TablerSparkles, tc.Accent)

		// Card 3: Cache Tokens
		renderUsageKpiCard(c, tc, "Cached Tokens", formatTokensCompact(summary.TotalCachedTokens),
			formatExactTokens(summary.TotalCachedTokens)+" cache read tokens", icons.TablerDatabase, tc.Text)

		// Card 4: Percentage Cache Hit
		hitRateStr := fmt.Sprintf("%.1f%%", summary.CacheHitRate)
		hitColor := tc.Text
		if summary.CacheHitRate >= 50.0 {
			hitColor = tc.Success
		} else if summary.CacheHitRate > 0.0 {
			hitColor = tc.Accent
		}
		renderUsageKpiCard(c, tc, "Cache Hit Rate", hitRateStr,
			"Context cache efficiency", icons.TablerActivity, hitColor)

		// Card 5: Total Tokens
		totalSub := fmt.Sprintf("%d turns · %d sessions", summary.TotalTurns, summary.TotalSessions)
		renderUsageKpiCard(c, tc, "Total Usage", formatTokensCompact(summary.TotalTokens),
			totalSub, icons.TablerChartBar, tc.Text)

		// Card 6: Average output TPS (tokens per second) across timed turns
		tpsVal, tpsSub := "—", "no timed turns in window"
		if summary.AvgTPS > 0 {
			tpsVal = fmt.Sprintf("%.1f tok/s", summary.AvgTPS)
			tpsSub = "avg output speed in window"
		}
		renderUsageKpiCard(c, tc, "Output TPS", tpsVal, tpsSub, icons.TablerBolt, tc.Accent)
	})

	// 4. Grouping Table (Group by Model OR Group by Provider)
	if sm.UsageGroupBy == "provider" {
		renderUsageByProviderTable(c, tc, summary)
	} else {
		renderUsageByModelTable(c, tc, summary)
	}
}

// renderUsageKpiCard renders a single metric summary card. Cards start from
// a fixed basis and share the leftover space of their line, so every line
// of the wrapping row is an even grid.
func renderUsageKpiCard(c *ui.Context, tc theme.ThemeColors, title, value, subtitle string, icon *ui.SVG, valColor ui.Color) {
	ui.Column(c).Basis(290).Grow(1).Shrink(1).MinWidth(0).Padding(16, 18).Radius(12).Background(tc.Surface).
		BorderWidth(1).BorderColor(tc.Border).Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, strings.ToUpper(title)).FontSize(11).FontWeight(700).LetterSpacing(0.4).
				TextColor(tc.TextMuted).Grow(1).MinWidth(0).SingleLine()
			if icon != nil {
				ui.Icon(c, icon).Width(16).Height(16).TextColor(tc.IconMuted).Shrink(0)
			}
		})
		ui.Text(c, value).FontSize(26).FontWeight(700).TextColor(valColor).MinWidth(0).SingleLine()
		ui.Text(c, subtitle).FontSize(12).TextColor(tc.TextMuted)
	})
}

// usageTableTitle renders the icon + title row above a breakdown table.
func usageTableTitle(c *ui.Context, tc theme.ThemeColors, icon *ui.SVG, title, meta string) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Width(15).Height(15).TextColor(tc.Accent)
			ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(tc.Text)
		})
		ui.Text(c, meta).FontSize(11).TextColor(tc.TextMuted).SingleLine()
	})
}

// usageTableHead renders one right-aligned column header of a fixed width.
func usageTableHead(c *ui.Context, tc theme.ThemeColors, label string, w float32) {
	ui.Text(c, label).FontSize(10.5).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted).
		Width(w).Shrink(0).TextAlign(ui.End).SingleLine()
}

// usageTableNum renders one right-aligned numeric cell of the same fixed
// width as its header, so values line up under their labels.
func usageTableNum(c *ui.Context, text string, w float32, size, weight float32, color ui.Color) {
	ui.Text(c, text).FontSize(size).FontWeight(int(weight)).TextColor(color).
		Width(w).Shrink(0).TextAlign(ui.End).SingleLine()
}

// usageCacheCell renders the cache column: tokens read followed by the hit
// rate ("52.0k · 38%").
func usageCacheCell(c *ui.Context, tc theme.ThemeColors, tokens int, hitRate float64) {
	ui.Row(c).Width(usageColCache).Shrink(0).Gap(4).AlignItems(ui.Center).Justify(ui.End).Children(func() {
		ui.Text(c, formatTokensCompact(tokens)).FontSize(12).TextColor(tc.TextMuted).SingleLine()
		if hitRate > 0 {
			rateColor := tc.TextMuted
			if hitRate >= 50.0 {
				rateColor = tc.Success
			}
			ui.Text(c, fmt.Sprintf("· %.0f%%", hitRate)).FontSize(12).FontWeight(600).TextColor(rateColor).SingleLine()
		}
	})
}

// usageShareCell renders the share column: a proportional bar followed by
// the percentage.
func usageShareCell(c *ui.Context, tc theme.ThemeColors, share float64) {
	const trackW, labelW = 64.0, 46.0
	fillW := float32(trackW * share / 100.0)
	if share > 0 && fillW < 2 {
		fillW = 2
	}
	ui.Row(c).Width(usageColShare).Shrink(0).Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
		ui.Row(c).Width(trackW).Height(4).Radius(2).Background(tc.Border).Clip().Children(func() {
			ui.Box(c).Width(fillW).Height(4).Radius(2).Background(tc.Accent)
		})
		ui.Text(c, fmt.Sprintf("%.1f%%", share)).FontSize(12).FontWeight(600).TextColor(tc.Text).
			Width(labelW).Shrink(0).TextAlign(ui.End).SingleLine()
	})
}

// usageNameCell renders the leading, flexible column of a table row: an
// icon, a single-line name that truncates instead of wrapping, and a muted
// sub-label underneath (provider, or model count).
func usageNameCell(c *ui.Context, tc theme.ThemeColors, name, sub string, icon func()) {
	ui.Row(c).Grow(1).MinWidth(190).Gap(10).AlignItems(ui.Center).Children(func() {
		icon()
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(tc.Text).FillWidth().SingleLine().Tooltip(name)
			ui.Text(c, sub).FontSize(11).TextColor(tc.TextMuted).FillWidth().SingleLine()
		})
	})
}

// usageTableEmpty renders the empty state of a breakdown table.
func usageTableEmpty(c *ui.Context, tc theme.ThemeColors) {
	ui.Row(c).Padding(28, 0).Justify(ui.Center).Children(func() {
		ui.Text(c, "No token usage recorded for the selected time range and filters.").FontSize(12).TextColor(tc.TextMuted)
	})
}

// usageRowBackground returns the zebra stripe background for row idx.
func usageRowBackground(tc theme.ThemeColors, idx int) ui.Color {
	if idx%2 == 1 {
		return tc.SurfaceRaised.Alpha(0.4)
	}
	return tc.Surface
}

// renderUsageByModelTable renders the table breakdown grouped per Model.
func renderUsageByModelTable(c *ui.Context, tc theme.ThemeColors, summary usage.UsageSummary) {
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(12).Children(func() {
			usageTableTitle(c, tc, icons.TablerCpu, "Token Breakdown by Model",
				fmt.Sprintf("%d models active in window", len(summary.ByModel)))

			if len(summary.ByModel) == 0 {
				usageTableEmpty(c, tc)
				return
			}

			ui.ScrollHorizontal(c).FillWidth().Children(func() {
				ui.Column(c).FillWidth().MinWidth(usageTableMinW).Gap(4).Children(func() {
					// Table Header
					ui.Row(c).Height(usageHeadH).Padding(0, usagePadX).Gap(usageColGap).AlignItems(ui.Center).
						Background(tc.Canvas).Radius(6).Children(func() {
						ui.Text(c, "MODEL").FontSize(10.5).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted).
							Grow(1).MinWidth(0).SingleLine()
						usageTableHead(c, tc, "INPUT", usageColInput)
						usageTableHead(c, tc, "OUTPUT", usageColOutput)
						usageTableHead(c, tc, "TPS", usageColTPS)
						usageTableHead(c, tc, "CACHE", usageColCache)
						usageTableHead(c, tc, "TOTAL", usageColTotal)
						usageTableHead(c, tc, "SHARE", usageColShare)
					})

					// Table Rows
					for idx, mu := range summary.ByModel {
						thisMu := mu
						row := ui.Row(c.Key("model-row-"+thisMu.Model)).Height(usageRowH).Padding(0, usagePadX).Gap(usageColGap).
							AlignItems(ui.Center).Background(usageRowBackground(tc, idx)).Radius(6)
						row.Children(func() {
							usageNameCell(c, tc, thisMu.Model, thisMu.Provider, func() {
								ui.Icon(c, icons.TablerBot).Width(15).Height(15).TextColor(tc.Accent).Shrink(0)
							})

							usageTableNum(c, formatExactTokens(thisMu.InputTokens), usageColInput, 13, 400, tc.Text)
							usageTableNum(c, formatExactTokens(thisMu.OutputTokens), usageColOutput, 13, 600, tc.Accent)

							tpsColor := tc.Text
							if thisMu.TPS <= 0 {
								tpsColor = tc.TextMuted
							}
							usageTableNum(c, formatTPS(thisMu.TPS), usageColTPS, 13, 600, tpsColor)

							usageCacheCell(c, tc, thisMu.CachedTokens, thisMu.CacheHitRate)
							usageTableNum(c, formatExactTokens(thisMu.TotalTokens), usageColTotal, 13, 700, tc.Text)
							usageShareCell(c, tc, thisMu.PercentShare)
						})
					}
				})
			})
		})
	})
}

// renderUsageByProviderTable renders the table breakdown grouped per Provider.
func renderUsageByProviderTable(c *ui.Context, tc theme.ThemeColors, summary usage.UsageSummary) {
	settingsCard(c, tc, func() {
		ui.Column(c).Gap(12).Children(func() {
			usageTableTitle(c, tc, icons.TablerPackage, "Token Breakdown by Provider",
				fmt.Sprintf("%d providers active in window", len(summary.ByProvider)))

			if len(summary.ByProvider) == 0 {
				usageTableEmpty(c, tc)
				return
			}

			ui.ScrollHorizontal(c).FillWidth().Children(func() {
				ui.Column(c).FillWidth().MinWidth(usageTableMinW).Gap(4).Children(func() {
					// Table Header
					ui.Row(c).Height(usageHeadH).Padding(0, usagePadX).Gap(usageColGap).AlignItems(ui.Center).
						Background(tc.Canvas).Radius(6).Children(func() {
						ui.Text(c, "PROVIDER").FontSize(10.5).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted).
							Grow(1).MinWidth(0).SingleLine()
						usageTableHead(c, tc, "INPUT", usageColInput)
						usageTableHead(c, tc, "OUTPUT", usageColOutput)
						usageTableHead(c, tc, "TPS", usageColTPS)
						usageTableHead(c, tc, "CACHE", usageColCache)
						usageTableHead(c, tc, "TOTAL", usageColTotal)
						usageTableHead(c, tc, "SHARE", usageColShare)
					})

					// Table Rows
					for idx, pu := range summary.ByProvider {
						thisPu := pu
						modelsLabel := fmt.Sprintf("%d model", thisPu.ModelCount)
						if thisPu.ModelCount != 1 {
							modelsLabel += "s"
						}
						row := ui.Row(c.Key("prov-row-"+thisPu.Provider)).Height(usageRowH).Padding(0, usagePadX).Gap(usageColGap).
							AlignItems(ui.Center).Background(usageRowBackground(tc, idx)).Radius(6)
						row.Children(func() {
							provider := thisPu.Provider
							usageNameCell(c, tc, provider, modelsLabel, func() {
								icons.RenderProviderIcon(c, provider, 16)
							})

							usageTableNum(c, formatExactTokens(thisPu.InputTokens), usageColInput, 13, 400, tc.Text)
							usageTableNum(c, formatExactTokens(thisPu.OutputTokens), usageColOutput, 13, 600, tc.Accent)
							usageTableNum(c, formatTPS(thisPu.TPS), usageColTPS, 13, 600, tc.Text)
							usageCacheCell(c, tc, thisPu.CachedTokens, thisPu.CacheHitRate)
							usageTableNum(c, formatExactTokens(thisPu.TotalTokens), usageColTotal, 13, 700, tc.Text)
							usageShareCell(c, tc, thisPu.PercentShare)
						})
					}
				})
			})
		})
	})
}

// formatTPS renders output tokens-per-second for stats tables; entries
// recorded before turn-duration tracking show an em dash.
func formatTPS(tps float64) string {
	if tps <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f", tps)
}

// formatExactTokens formats integer numbers with thousands comma separators (e.g. 1,234,567).
func formatExactTokens(n int) string {
	if n < 0 {
		return "-" + formatExactTokens(-n)
	}
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var res []byte
	rem := len(s) % 3
	if rem > 0 {
		res = append(res, s[:rem]...)
		if len(s) > rem {
			res = append(res, ',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		res = append(res, s[i:i+3]...)
		if i+3 < len(s) {
			res = append(res, ',')
		}
	}
	return string(res)
}

// formatTokensCompact formats integer numbers with k / M compact units for cards.
func formatTokensCompact(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000.0)
	}
	if n >= 10_000 {
		return fmt.Sprintf("%.1fk", float64(n)/1_000.0)
	}
	return formatTokens(n)
}
