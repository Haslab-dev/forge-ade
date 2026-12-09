package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func sessionNeedsAttention(s *agent.AgentSession) bool {
	if s == nil || s.Archived {
		return false
	}
	if len(s.PendingApprovals) > 0 {
		return true
	}
	for i := len(s.Messages) - 1; i >= 0; i-- {
		m := s.Messages[i]
		if m == nil {
			continue
		}
		if (m.PendingApproval != nil && !m.PendingApproval.Resolved) || len(m.PendingQuestions) > 0 {
			return true
		}
		break
	}
	return strings.EqualFold(s.Status, "error")
}

func attentionSessionCount(as *agent.AgentState) int {
	if as == nil {
		return 0
	}
	cnt := 0
	for _, s := range as.AllSessions() {
		if sessionNeedsAttention(s) {
			cnt++
		}
	}
	return cnt
}

func projectColorToken(tc theme.ThemeColors, key string) ui.Color {
	switch key {
	case "accent":
		return tc.Accent
	case "info":
		return tc.Info
	case "success":
		return tc.Success
	case "warning":
		return tc.Warning
	case "error":
		return tc.Error
	default:
		return tc.TextMuted.Alpha(0.5)
	}
}

// renderCollapsedRailQuickNav renders compact quick-action buttons at the top of
// the collapsed left rail (New Task, Quick Open, Snapshots, Thread Notes).
func (a *AppUI) renderCollapsedRailQuickNav(c *ui.Context, tc theme.ThemeColors) {
	navBtn := func(key string, ic *ui.SVG, tip string, onClick func()) {
		btn := ui.Row(c.Key("rail-q-"+key)).Size(32, 32).Radius(8).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
		btn.Children(func() {
			ui.Icon(c, ic).Width(15).Height(15).TextColor(tc.SidebarMutedForeground)
		})
		if btn.Hovered() {
			btn.Background(tc.SidebarRowHover)
		}
		if btn.Clicked() {
			onClick()
		}
	}

	ui.Column(c.Key("rail-quick-nav")).Gap(4).Padding(0, 0, 6, 0).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.SidebarBorder).AlignItems(ui.Center).Children(func() {
		navBtn("new", icons.TablerPlus, "New Task (⌘N)", func() {
			a.IsGitClientOpen = false
			a.AgentViewMode = AgentViewChat
			if a.Agent != nil {
				a.Agent.SelectSession("")
			}
			a.setMode(ModeAgent)
		})
		navBtn("search", icons.TablerSearch, "Quick Open & Commands (⌘K)", func() {
			if a.Palette != nil {
				a.Palette.Toggle()
			}
		})
		if a.Settings != nil && a.Settings.EnableSnapshots {
			navBtn("snaps", icons.TablerHistory, "Workspace Snapshots", func() {
				a.OpenSnapshotsModal()
			})
		}
		navBtn("notes", icons.TablerBookmark, "Thread Notes", func() {
			a.OpenThreadNotesModal()
		})
	})
}

// renderAttentionBannerPill renders a compact "Needs You" shortcut pill in the
// sidebar when any session has pending approvals, questions, or errors.
func (a *AppUI) renderAttentionBannerPill(c *ui.Context, tc theme.ThemeColors) {
	if a.Agent == nil {
		return
	}
	cnt := attentionSessionCount(a.Agent)
	active := a.Agent.ActiveFilterTab == "attention"
	if cnt == 0 && !active {
		return
	}
	bg := tc.Warning.Alpha(0.12)
	bc := tc.Warning.Alpha(0.4)
	if active {
		bg = tc.Warning.Alpha(0.22)
		bc = tc.Warning
	}
	pill := ui.Row(c.Key("sb-attention-pill")).Height(26).Padding(0, 10).Gap(6).Radius(7).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Background(bg).BorderWidth(1).BorderColor(bc)
	pill.Children(func() {
		ui.Box(c).Size(7, 7).Radius(4).Background(tc.Warning)
		ui.Text(c, fmt.Sprintf("Needs Attention (%d)", cnt)).FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1)
		if active {
			ui.Text(c, "Clear").FontSize(10).TextColor(tc.TextMuted)
		}
	})
	if pill.Clicked() {
		if active {
			a.Agent.ActiveFilterTab = "active"
		} else {
			a.Agent.ActiveFilterTab = "attention"
		}
	}
}

// appendProjectCustomizationMenu adds color dot, profile binding, and archive
// toggles to a project group's context menu.
func (a *AppUI) appendProjectCustomizationMenu(m *ui.Menu, projectName string) {
	if m == nil || strings.TrimSpace(projectName) == "" {
		return
	}
	m.Separator()
	colors := []struct {
		key, label string
	}{
		{"accent", "Color: Accent"},
		{"info", "Color: Blue"},
		{"success", "Color: Green"},
		{"warning", "Color: Amber"},
		{"error", "Color: Red"},
	}
	for _, cl := range colors {
		cKey := cl.key
		if m.Item(menuChecked(a.ProjectColors[projectName] == cKey, cl.label)).Chosen() {
			if a.ProjectColors == nil {
				a.ProjectColors = make(map[string]string)
			}
			a.ProjectColors[projectName] = cKey
		}
	}
	if a.Settings != nil {
		profiles := a.Settings.GetProfiles()
		if len(profiles) > 0 {
			m.Separator()
			for _, prof := range profiles {
				p := prof
				if m.Item(menuChecked(a.ProjectProfiles[projectName] == p.ID, "Profile: "+p.Name)).Chosen() {
					if a.ProjectProfiles == nil {
						a.ProjectProfiles = make(map[string]string)
					}
					a.ProjectProfiles[projectName] = p.ID
				}
			}
		}
	}
	m.Separator()
	archived := a.ArchivedProjects[projectName]
	archLbl := "Archive Project"
	if archived {
		archLbl = "Unarchive Project"
	}
	if m.Item(archLbl).Chosen() {
		if a.ArchivedProjects == nil {
			a.ArchivedProjects = make(map[string]bool)
		}
		a.ArchivedProjects[projectName] = !archived
	}
}
