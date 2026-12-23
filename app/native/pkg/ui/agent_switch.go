package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

type armedSwitchState struct {
	AgentID   string
	AgentName string
	AgentType string
	Model     string
}

func (a *AppUI) activeSessionKey() string {
	if a.Agent != nil {
		if id := strings.TrimSpace(a.Agent.SnapshotActiveSessionID()); id != "" {
			return id
		}
	}
	return "__home__"
}

func (a *AppUI) isComposerExpanded() bool {
	if a.SessionComposerExpanded == nil {
		return false
	}
	return a.SessionComposerExpanded[a.activeSessionKey()]
}

func (a *AppUI) setComposerExpanded(v bool) {
	if a.SessionComposerExpanded == nil {
		a.SessionComposerExpanded = make(map[string]bool)
	}
	a.SessionComposerExpanded[a.activeSessionKey()] = v
}

func (a *AppUI) isSteerQueueCollapsed() bool {
	if a.SessionQueueCollapsed == nil {
		return false
	}
	return a.SessionQueueCollapsed[a.activeSessionKey()]
}

func (a *AppUI) setSteerQueueCollapsed(v bool) {
	if a.SessionQueueCollapsed == nil {
		a.SessionQueueCollapsed = make(map[string]bool)
	}
	a.SessionQueueCollapsed[a.activeSessionKey()] = v
}

func (a *AppUI) currentArmedSwitch() *armedSwitchState {
	if a.SessionArmedSwitch == nil {
		return nil
	}
	return a.SessionArmedSwitch[a.activeSessionKey()]
}

func (a *AppUI) currentBusySwitch() *armedSwitchState {
	if a.SessionBusySwitch == nil {
		return nil
	}
	return a.SessionBusySwitch[a.activeSessionKey()]
}

// armAgentSwitch stages a soft in-chat hand-off to targetAgentID for the active session's next send.
func (a *AppUI) armAgentSwitch(agentID, agentName, agentType, defaultModel string) {
	key := a.activeSessionKey()
	if a.SessionArmedSwitch == nil {
		a.SessionArmedSwitch = make(map[string]*armedSwitchState)
	}
	a.SessionArmedSwitch[key] = &armedSwitchState{
		AgentID:   agentID,
		AgentName: agentName,
		AgentType: agentType,
		Model:     defaultModel,
	}
	if a.SessionBusySwitch != nil {
		delete(a.SessionBusySwitch, key)
	}
}

// clearArmedAgentSwitch cancels any pending in-chat agent switch for the active session.
func (a *AppUI) clearArmedAgentSwitch() {
	key := a.activeSessionKey()
	if a.SessionArmedSwitch != nil {
		delete(a.SessionArmedSwitch, key)
	}
	if a.SessionBusySwitch != nil {
		delete(a.SessionBusySwitch, key)
	}
}

// applyArmedAgentSwitchIfAny commits a staged in-chat agent switch right before sending,
// and records an in-transcript switch divider marker in the active session.
func (a *AppUI) applyArmedAgentSwitchIfAny() {
	armed := a.currentArmedSwitch()
	if armed == nil || strings.TrimSpace(armed.AgentID) == "" || a.Agent == nil {
		return
	}
	targetID := armed.AgentID
	targetName := armed.AgentName
	targetType := armed.AgentType
	targetModel := strings.TrimSpace(armed.Model)
	if sess := a.Agent.ActiveSession(); sess != nil {
		a.Agent.SwitchSessionAgent(sess.ID, targetID, targetName, targetType, targetModel)
		a.SelectedHarnessID = sess.AgentID
		a.SelectedAgentID = sess.AgentID
		if sess.Model != "" {
			a.SelectedAgentModel = sess.Model
		}
	} else {
		a.Agent.SelectACPAgent(targetID)
		if targetModel != "" {
			a.Agent.ActiveModel = targetModel
			a.SelectedAgentModel = targetModel
		}
		a.SelectedHarnessID = targetID
		a.SelectedAgentID = targetID
	}
	a.clearArmedAgentSwitch()
}

func (a *AppUI) activeAgentLabelAndIcon() (id, name, iconType string) {
	if armed := a.currentArmedSwitch(); armed != nil && armed.AgentID != "" {
		return armed.AgentID, "→ " + shortHarnessLabel(armed.AgentName), armed.AgentType
	}
	id = "agent-internal"
	name = "ForgeADE"
	iconType = "forge-ade"
	if a.Agent != nil {
		if sess := a.Agent.ActiveSession(); sess != nil {
			if sess.AgentID != "" {
				id = sess.AgentID
			}
		} else if a.Agent.ActiveAgentID != "" {
			id = a.Agent.ActiveAgentID
		}
	}
	if id == "agent-internal" {
		return id, name, iconType
	}
	if a.ACPMgr != nil {
		for _, ag := range a.ACPMgr.Agents {
			if ag.ID == id {
				return ag.ID, shortHarnessLabel(ag.Name), ag.Type
			}
		}
	}
	return id, id, "acp"
}

// renderComposerAgentChip renders the compact agent/harness chip in the composer bar
// supporting per-session armed soft hand-off and a busy-turn gate (Wait vs Stop & Switch).
func (a *AppUI) renderComposerAgentChip(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState, isSlim bool) {
	curID, curName, _ := a.activeAgentLabelAndIcon()
	armed := a.currentArmedSwitch() != nil

	chipBg := tc.Surface
	chipBorder := tc.Border.Alpha(0.6)
	textColor := tc.TextMuted
	if armed {
		chipBg = tc.Accent.Alpha(0.12)
		chipBorder = tc.Accent.Alpha(0.55)
		textColor = tc.Accent
	}

	ui.Row(c.Key("composer-agent-wrap")).Gap(3).AlignItems(ui.Center).Children(func() {
		chip := ui.Row(c.Key("composer-agent-chip")).Height(26).MaxWidth(132).Radius(6).Padding(0, 7).Gap(5).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Shrink(1).
			Background(chipBg).BorderWidth(1).BorderColor(chipBorder)
		chip.Tooltip("Switch agent or hand off in-chat")
		chip.Children(func() {
			// No leading bot/agent glyph in the composer bar: the label and
			// chevron carry the chip on their own.
			if !isSlim || armed {
				ui.Text(c, curName).FontSize(11.5).FontWeight(500).TextColor(textColor).SingleLine().MinWidth(0)
			}
			if !armed {
				ui.Icon(c, icons.TablerChevronDown).Width(9).Height(9).TextColor(tc.IconMuted).Shrink(0)
			}
		})
		if chip.Hovered() {
			chip.Background(tc.Text.Alpha(0.06))
		}
		chip.Menu(func(m *ui.Menu) {
			if m.Item(menuChecked(curID == "agent-internal" && !armed, "ForgeADE Internal")).Chosen() {
				a.handleAgentSwitchPick("agent-internal", "ForgeADE", "forge-ade", "", as)
			}
			if a.ACPMgr != nil {
				for _, ag := range a.ACPMgr.Agents {
					if ag.ID == "agent-internal" {
						continue
					}
					agCopy := ag
					if m.Item(menuChecked(agCopy.ID == curID && !armed, agCopy.Name)).Chosen() {
						a.handleAgentSwitchPick(agCopy.ID, agCopy.Name, agCopy.Type, agCopy.Model, as)
					}
				}
			}
			m.Separator()
			if m.Item("Full Persona Handoff...").Chosen() {
				a.OpenHandoffModal()
			}
		})

		if armed {
			cancelBtn := ui.Row(c.Key("composer-agent-cancel")).Size(22, 22).Radius(6).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
			cancelBtn.Tooltip("Cancel armed agent switch")
			cancelBtn.Children(func() {
				ui.Icon(c, icons.TablerX).Width(11).Height(11).TextColor(tc.TextMuted)
			})
			if cancelBtn.Clicked() {
				a.clearArmedAgentSwitch()
			}
		}
	})
}

func (a *AppUI) handleAgentSwitchPick(id, name, agType, model string, as *agent.AgentState) {
	if as == nil {
		return
	}
	sess := as.ActiveSession()
	// On Home / New Task (no active session yet), switch the launcher agent directly.
	if sess == nil {
		as.SelectACPAgent(id)
		if strings.TrimSpace(model) != "" {
			as.ActiveModel = strings.TrimSpace(model)
		}
		a.clearArmedAgentSwitch()
		return
	}

	curID := sess.AgentID
	if curID == "" {
		curID = "agent-internal"
	}
	if id == curID {
		a.clearArmedAgentSwitch()
		return
	}
	if as.StreamingSnapshot() {
		if a.SessionBusySwitch == nil {
			a.SessionBusySwitch = make(map[string]*armedSwitchState)
		}
		a.SessionBusySwitch[a.activeSessionKey()] = &armedSwitchState{
			AgentID:   id,
			AgentName: name,
			AgentType: agType,
			Model:     model,
		}
		return
	}
	a.armAgentSwitch(id, name, agType, model)
}

// renderBusySwitchGate renders an inline decision bar when the user picks another
// agent while a turn is actively streaming: Wait vs Stop & Switch.
func (a *AppUI) renderBusySwitchGate(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState) {
	busy := a.currentBusySwitch()
	if busy == nil || as == nil {
		return
	}
	ui.Row(c.Key("busy-switch-gate")).Padding(8, 12).Gap(8).AlignItems(ui.Center).
		Radius(9).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.5)).Children(func() {
		ui.Icon(c, icons.TablerArrowsExchange).Width(14).Height(14).TextColor(tc.Accent)
		ui.Text(c, fmt.Sprintf("Turn is running. Switch to %s?", busy.AgentName)).
			FontSize(12).FontWeight(500).TextColor(tc.Text).Grow(1)

		waitBtn := ui.Row(c.Key("busy-switch-wait")).Height(24).Padding(0, 9).Radius(6).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
		waitBtn.Children(func() {
			ui.Text(c, "Wait").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
		})
		if waitBtn.Clicked() {
			a.armAgentSwitch(busy.AgentID, busy.AgentName, busy.AgentType, busy.Model)
		}

		stopBtn := ui.Row(c.Key("busy-switch-stop")).Height(24).Padding(0, 10).Radius(6).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
		stopBtn.Children(func() {
			ui.Text(c, "Stop & Switch").FontSize(11).FontWeight(600).TextColor(tc.Surface)
		})
		if stopBtn.Clicked() {
			as.CancelStreaming()
			a.armAgentSwitch(busy.AgentID, busy.AgentName, busy.AgentType, busy.Model)
		}
	})
}

// submitComposerWithHooks applies any armed in-chat agent switch, resolves
// the launcher worktree selection, and triggers 2-model compare mode if enabled.
func (a *AppUI) submitComposerWithHooks(c *ui.Context, as *agent.AgentState) {
	if as == nil {
		return
	}
	rawPrompt := strings.TrimSpace(as.InputText)
	primaryModel := as.ActiveModel
	a.applyArmedAgentSwitchIfAny()
	if as.SnapshotActiveSessionID() == "" {
		if wsPath, branch, err := a.prepareLauncherWorkspace(); err != nil {
			if c != nil {
				c.AddToast(ui.Toast{Title: "Worktree Setup Failed", Description: err.Error(), Type: "error"})
			}
		} else if wsPath != "" && wsPath != a.activeWorkspaceRoot() {
			if a.Workspace != nil {
				a.Workspace.RootDir = wsPath
				a.Workspace.Refresh()
			}
			if a.Engine != nil {
				a.Engine.WorkspaceRoot = wsPath
			}
			as.SubmitMessage()
			a.PendingAgentScrollToEnd = true
			as.ListState.FollowEnd = true
			as.ListState.ScrollToEnd()
			if sess := as.ActiveSession(); sess != nil {
				sess.WorkspacePath = wsPath
				if branch != "" {
					sess.WorktreeBranch = branch
				}
			}
			a.launchCompareTurnIfEnabled(rawPrompt, primaryModel)
			return
		}
	}
	as.SubmitMessage()
	a.PendingAgentScrollToEnd = true
	as.ListState.FollowEnd = true
	as.ListState.ScrollToEnd()
	a.launchCompareTurnIfEnabled(rawPrompt, primaryModel)
}
