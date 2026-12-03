package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderModelPopover renders a compact, composer-anchored model & effort switcher
// popover (while Cmd+M continues to open the full ModelProviderPaletteModal).
func (a *AppUI) renderModelPopover(c *ui.Context) {
	if !a.ShowModelPopover {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowModelPopover = false
		return
	}

	as := a.Agent
	if as == nil {
		return
	}
	if a.SelectedHarnessID == "" {
		if as.ActiveAgentID != "" {
			a.SelectedHarnessID = as.ActiveAgentID
		} else {
			a.SelectedHarnessID = "agent-internal"
		}
	}

	a.modal(c, &a.ShowModelPopover, func() {
		// Container anchored near bottom-right above the composer bar
		wrap := ui.Column(c.Key("model-popover-wrap")).Padding(0, 28, 72, 0).Children(func() {
			card := ui.Column(c.Key("model-popover-card")).Width(450).MaxHeight(460).
				Radius(12).Background(tc.Surface).
				BorderWidth(1).BorderColor(tc.Border).
				Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.35)).Clip()
			card.Children(func() {
				// 1. Search bar
				ui.Row(c).Padding(10, 12, 8, 12).Gap(8).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
					ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.TextMuted)
					in := ui.TextInput(c.Key("model-pop-search"), &a.ModelSearchQuery).
						Placeholder("Filter models or providers...").Grow(1).FontSize(12.5)
					in.AutoFocus()
					closeBtn := ui.Row(c.Key("model-pop-close")).Size(22, 22).Radius(5).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					closeBtn.Children(func() {
						ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.TextMuted)
					})
					if closeBtn.Clicked() {
						a.ShowModelPopover = false
					}
				})

				// 2. Horizontal harness/agent tab strip (wrapped with Shrink(0) so labels never squish)
				ui.Row(c).Padding(8, 12).Gap(5).Wrap().BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.5)).
					Background(tc.Canvas.Alpha(0.4)).Children(func() {
					a.renderHarnessTabPill(c, tc, "agent-internal", "Internal")
					if a.ACPMgr != nil {
						for _, ag := range a.ACPMgr.Agents {
							if ag.ID == "agent-internal" {
								continue
							}
							a.renderHarnessTabPill(c, tc, ag.ID, shortHarnessLabel(ag.Name))
						}
					}
				})

				// 3. Dense model list
				models := a.collectPopoverModels()
				search := strings.ToLower(strings.TrimSpace(a.ModelSearchQuery))
				var filtered []string
				activeInList := false
				for _, m := range models {
					if search != "" && !strings.Contains(strings.ToLower(m), search) {
						continue
					}
					filtered = append(filtered, m)
					if m == as.ActiveModel {
						activeInList = true
					}
				}

				ui.Scroll(c.Key("model-pop-scroll")).Grow(1).MaxHeight(230).Padding(6, 8).Children(func() {
					if len(filtered) == 0 {
						ui.Row(c).Padding(16, 8).Justify(ui.Center).Children(func() {
							ui.Text(c, "No matching models").FontSize(12).TextColor(tc.TextMuted)
						})
						return
					}
					ui.Column(c).Gap(2).Children(func() {
						for _, m := range filtered {
							a.renderPopoverModelRow(c, tc, as, m, m == as.ActiveModel)
						}
					})
				})

				// 4. Pinned current model when filtered out
				if !activeInList && strings.TrimSpace(as.ActiveModel) != "" {
					ui.Column(c).Padding(4, 8).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
						ui.Text(c, "Current model").FontSize(10).FontWeight(600).TextColor(tc.TextMuted).Padding(0, 6, 2, 6)
						a.renderPopoverModelRow(c, tc, as, as.ActiveModel, true)
					})
				}

				// 5. Footer: Effort selector + Context usage + Full Palette link
				ui.Column(c).Padding(8, 12).Gap(6).Background(tc.Canvas.Alpha(0.35)).
					BorderWidth(1, 0, 0, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
					// Effort row
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Effort").FontSize(11).FontWeight(500).TextColor(tc.TextMuted).Grow(1)
						efforts := []struct {
							lvl   agent.ReasoningEffort
							label string
						}{
							{agent.EffortOff, "Off"},
							{agent.EffortLow, "Low"},
							{agent.EffortMedium, "Med"},
							{agent.EffortHigh, "High"},
						}
						for _, ef := range efforts {
							active := as.ReasoningEffort == ef.lvl
							bg := tc.Surface
							fg := tc.TextMuted
							bc := tc.Border.Alpha(0.5)
							if active {
								bg = tc.Accent.Alpha(0.15)
								fg = tc.Accent
								bc = tc.Accent.Alpha(0.5)
							}
							btn := ui.Row(c.Key("eff-"+ef.label)).Height(22).Padding(0, 7).Radius(5).
								AlignItems(ui.Center).Cursor(ui.CursorPointer).
								Background(bg).BorderWidth(1).BorderColor(bc)
							btn.Children(func() {
								ui.Text(c, ef.label).FontSize(10.5).FontWeight(600).TextColor(fg)
							})
							if btn.Clicked() {
								as.ReasoningEffort = ef.lvl
							}
						}
					})

					// Context summary + Full Palette button
					_, pct := as.ContextUsage()
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, fmt.Sprintf("Context: %d%% used", pct)).FontSize(10.5).TextColor(tc.TextMuted).Grow(1)
						fullBtn := ui.Row(c.Key("model-pop-full")).Height(22).Padding(0, 8).Radius(5).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
						fullBtn.Children(func() {
							ui.Text(c, "All Providers (⌘M)").FontSize(10.5).FontWeight(500).TextColor(tc.Text)
						})
						if fullBtn.Clicked() {
							a.ShowModelPopover = false
							a.ShowModelPalette = true
						}
					})
				})
			})
		})
		_ = wrap
	})
}

func (a *AppUI) renderHarnessTabPill(c *ui.Context, tc theme.ThemeColors, id, label string) {
	active := a.SelectedHarnessID == id
	bg := tc.Surface.Alpha(0.4)
	fg := tc.TextMuted
	if active {
		bg = tc.Accent.Alpha(0.16)
		fg = tc.Accent
	}
	tab := ui.Row(c.Key("pop-tab-"+id)).Height(24).Padding(0, 9).Radius(6).Shrink(0).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(bg)
	tab.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
	})
	if tab.Clicked() {
		a.SelectedHarnessID = id
	}
}

func (a *AppUI) renderPopoverModelRow(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState, modelID string, selected bool) {
	row := ui.Row(c.Key("pop-model-"+modelID)).Height(30).Padding(0, 8).Gap(8).Radius(7).
		AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if selected {
		row.Background(tc.Accent.Alpha(0.12))
	}
	row.Children(func() {
		icons.RenderProviderIcon(c, modelID, 13)
		ui.Text(c, modelID).FontSize(12).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
		if selected {
			ui.Icon(c, icons.TablerCheck).Width(13).Height(13).TextColor(tc.Accent)
		}
	})
	if row.Hovered() && !selected {
		row.Background(tc.Text.Alpha(0.05))
	}
	if row.Clicked() {
		if sess := as.ActiveSession(); sess != nil {
			as.Lock()
			if a.SelectedHarnessID != "" {
				sess.AgentID = a.SelectedHarnessID
			}
			sess.Model = modelID
			as.Unlock()
			as.SaveSessionToDisk(sess)
		}
		if a.SelectedHarnessID != "" && a.SelectedHarnessID != as.ActiveAgentID {
			as.SelectACPAgent(a.SelectedHarnessID)
		}
		as.ActiveModel = modelID
		if a.Settings != nil {
			a.Settings.Model = modelID
			_ = a.Settings.Save()
		}
		a.ShowModelPopover = false
	}
}

func (a *AppUI) collectPopoverModels() []string {
	seen := make(map[string]bool)
	var out []string
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	for _, m := range a.modelsForHarness(a.SelectedHarnessID) {
		add(m)
	}
	return out
}
