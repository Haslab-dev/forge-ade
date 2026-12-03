package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// toggleCompareMode enables or disables parallel 2-model prompt comparison.
func (a *AppUI) toggleCompareMode() {
	a.CompareModeEnabled = !a.CompareModeEnabled
	if a.CompareModeEnabled && a.CompareModelB == "" && a.Agent != nil {
		for _, m := range a.collectPopoverModels() {
			if m != a.Agent.ActiveModel {
				a.CompareModelB = m
				break
			}
		}
	}
}

// launchCompareTurnIfEnabled spawns a parallel comparison session on CompareModelB
// and opens it in the side-by-side split pane when CompareModeEnabled is active.
func (a *AppUI) launchCompareTurnIfEnabled(promptText string, primaryModel string) {
	if !a.CompareModeEnabled || a.Agent == nil || strings.TrimSpace(promptText) == "" {
		return
	}
	modelB := strings.TrimSpace(a.CompareModelB)
	if modelB == "" || modelB == primaryModel {
		return
	}
	prevSessID := a.Agent.SnapshotActiveSessionID()
	prevModel := a.Agent.ActiveModel

	a.Agent.ActiveModel = modelB
	sessB := a.Agent.CreateSessionWithInitialPrompt(promptText, a.Agent.ActiveAgentID)
	if sessB != nil {
		sessB.Title = fmt.Sprintf("Compare · %s", shortModelLabel(modelB))
		sessB.Model = modelB
		a.openSessionInSplit(sessB.ID)
	}
	if prevSessID != "" {
		a.Agent.SelectSession(prevSessID)
	}
	a.Agent.ActiveModel = prevModel
}

// renderCompareChip renders a compact "2x Compare" toggle + model B selector in
// the composer bar when Compare Mode is enabled or toggled from the palette.
func (a *AppUI) renderCompareChip(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState) {
	if !a.CompareModeEnabled {
		return
	}
	label := "vs Model B"
	if a.CompareModelB != "" {
		label = "vs " + shortModelLabel(a.CompareModelB)
	}
	chip := ui.Row(c.Key("composer-compare-chip")).Height(26).Padding(0, 7).Gap(4).Radius(6).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Background(tc.Accent.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.5))
	chip.Tooltip("Compare Mode: sends prompt to 2 models side-by-side")
	chip.Children(func() {
		ui.Icon(c, icons.TablerArrowsExchange).Width(11).Height(11).TextColor(tc.Accent)
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tc.Accent).SingleLine()
	})
	chip.Menu(func(m *ui.Menu) {
		models := a.collectPopoverModels()
		for _, mod := range models {
			modCopy := mod
			if modCopy == as.ActiveModel {
				continue
			}
			if m.Item(modCopy).Chosen() {
				a.CompareModelB = modCopy
			}
		}
		m.Separator()
		if m.Item("Disable Compare Mode").Danger().Chosen() {
			a.CompareModeEnabled = false
		}
	})
}
