package ui

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func containsFold(list []string, target string) bool {
	for _, s := range list {
		if strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func removeFold(list []string, target string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if !strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(target)) {
			out = append(out, s)
		}
	}
	return out
}

// isProjectInRailShortcuts reports whether projectName is currently visible on the left rail.
func (a *AppUI) isProjectInRailShortcuts(projectName string) bool {
	if projectName == "" {
		return false
	}
	if containsFold(a.RailHiddenProjects, projectName) {
		return false
	}
	if strings.EqualFold(projectName, "General") {
		return true
	}
	if containsFold(a.RailPinnedProjects, projectName) {
		return true
	}
	return true
}

// addProjectToRailShortcut pins projectName to the left rail shortcuts and un-hides it.
func (a *AppUI) addProjectToRailShortcut(projectName string) {
	if strings.TrimSpace(projectName) == "" {
		return
	}
	a.RailHiddenProjects = removeFold(a.RailHiddenProjects, projectName)
	if !containsFold(a.RailPinnedProjects, projectName) {
		a.RailPinnedProjects = append(a.RailPinnedProjects, projectName)
	}
	a.prefsDirty.Store(true)
	a.invalidateUI()
}

// removeProjectFromRailShortcut hides projectName from the left rail shortcuts (persisted).
func (a *AppUI) removeProjectFromRailShortcut(projectName string) {
	if strings.TrimSpace(projectName) == "" {
		return
	}
	a.RailPinnedProjects = removeFold(a.RailPinnedProjects, projectName)
	if !containsFold(a.RailHiddenProjects, projectName) {
		a.RailHiddenProjects = append(a.RailHiddenProjects, projectName)
	}
	if strings.EqualFold(a.RailHoverProject, projectName) {
		a.RailHoverProject = ""
	}
	a.prefsDirty.Store(true)
	a.invalidateUI()
}

// railProjectLatestTime returns the most recent UpdatedAt among a project's sessions.
func railProjectLatestTime(g *sidebarProjectGroup) time.Time {
	var latest time.Time
	if g == nil {
		return latest
	}
	for _, s := range g.Sessions {
		if s != nil && !s.Archived && s.UpdatedAt.After(latest) {
			latest = s.UpdatedAt
		}
	}
	return latest
}

// collectRailProjectShortcuts returns ALL rail project shortcuts with NO maximum limit:
// explicitly pinned projects first (in user order), followed by most-opened / recently-opened
// projects sorted by session count descending then latest UpdatedAt descending.
func (a *AppUI) collectRailProjectShortcuts() []*sidebarProjectGroup {
	groups := a.sidebarProjectGroups()
	byName := make(map[string]*sidebarProjectGroup, len(groups))
	for _, g := range groups {
		if g != nil && g.ProjectName != "" {
			byName[strings.ToLower(g.ProjectName)] = g
		}
	}

	var result []*sidebarProjectGroup
	added := map[string]bool{}

	// Always show "General" at the very top of shortcuts unless explicitly hidden.
	if !containsFold(a.RailHiddenProjects, "General") {
		genGroup := byName["general"]
		if genGroup == nil {
			genGroup = &sidebarProjectGroup{ProjectName: "General", FolderPath: ""}
		}
		result = append(result, genGroup)
		added["general"] = true
	}

	for _, name := range a.RailPinnedProjects {
		k := strings.ToLower(strings.TrimSpace(name))
		if g, ok := byName[k]; ok && !containsFold(a.RailHiddenProjects, g.ProjectName) && !added[k] {
			result = append(result, g)
			added[k] = true
		}
	}

	var auto []*sidebarProjectGroup
	for _, g := range groups {
		if g == nil || g.ProjectName == "" {
			continue
		}
		k := strings.ToLower(g.ProjectName)
		if added[k] || containsFold(a.RailHiddenProjects, g.ProjectName) {
			continue
		}
		if len(g.Sessions) == 0 && !g.IsCustom {
			continue
		}
		auto = append(auto, g)
	}
	sort.SliceStable(auto, func(i, j int) bool {
		ci, cj := len(auto[i].Sessions), len(auto[j].Sessions)
		if ci != cj {
			return ci > cj
		}
		return railProjectLatestTime(auto[i]).After(railProjectLatestTime(auto[j]))
	})

	return append(result, auto...)
}

// openRailProject switches to the most recent non-archived session in g, or creates a new task.
func (a *AppUI) openRailProject(g *sidebarProjectGroup) {
	if g == nil {
		return
	}
	a.RailHoverProject = ""
	a.setMode(ModeAgent)
	a.IsGitClientOpen = false
	a.EditorPaneOpen = false
	a.AgentViewMode = AgentViewChat
	var best *agent.AgentSession
	for _, s := range g.Sessions {
		if s == nil || s.Archived || s.BotID != "" || s.ParentSessionID != "" {
			continue
		}
		if best == nil || s.UpdatedAt.After(best.UpdatedAt) {
			best = s
		}
	}
	if best != nil {
		a.selectAgentSession(best)
	} else {
		a.NewAgentTaskInProject(g.ProjectName, g.FolderPath)
	}
}

// renderRailProjectLogo renders the project's custom image/icon at size px inside the
// 56px rail shortcut squircle, falling back to a crisp 2-letter monogram (e.g. "MA", "FA").
func (a *AppUI) renderRailProjectLogo(c *ui.Context, tc theme.ThemeColors, g *sidebarProjectGroup) {
	if g != nil && a.ProjectIcons != nil {
		if cfg, ok := a.ProjectIcons[g.ProjectName]; ok {
			if cfg.Kind == "image" && cfg.ImagePath != "" {
				if ci := a.getImageScaled(cfg.ImagePath, 128); ci != nil && ci.src != nil {
					ui.Image(c, ci.src).Size(24, 24).Radius(6).Fit(ui.Cover)
					return
				}
			}
			if cfg.Kind == "icon" && cfg.IconID != "" {
				if svg := lookupProjectIconChoice(cfg.IconID); svg != nil {
					col := resolveProjectIconColor(tc, cfg.ColorKey)
					ui.Icon(c, svg).Width(18).Height(18).TextColor(col)
					return
				}
			}
		}
	}
	mono := sessionMonogram(g.ProjectName)
	ui.Text(c, mono).FontSize(10.5).FontWeight(700).Font(theme.FontMono).TextColor(tc.Text)
}

// renderRailProjectHoverPopover renders the floating recent-session history popover
// when hovering over a project shortcut icon on the 56px left rail.
func (a *AppUI) renderRailProjectHoverPopover(c *ui.Context, tc theme.ThemeColors) {
	if a.RailHoverProject == "" {
		return
	}
	var target *sidebarProjectGroup
	for _, g := range a.sidebarProjectGroups() {
		if g != nil && strings.EqualFold(g.ProjectName, a.RailHoverProject) {
			target = g
			break
		}
	}
	if target == nil {
		a.RailHoverProject = ""
		return
	}

	// Collect non-archived recent sessions (newest first).
	var recent []*agent.AgentSession
	for _, s := range target.Sessions {
		if s == nil || s.Archived || s.BotID != "" || s.ParentSessionID != "" {
			continue
		}
		recent = append(recent, s)
	}
	sort.SliceStable(recent, func(i, j int) bool {
		return recent[i].UpdatedAt.After(recent[j].UpdatedAt)
	})
	if len(recent) > 10 {
		recent = recent[:10]
	}

	topY := a.RailHoverY
	if topY < 48 {
		topY = 48
	}
	if _, winH := c.Size(); winH > 0 && topY > winH-280 {
		topY = winH - 280
		if topY < 48 {
			topY = 48
		}
	}

	if c.Shortcut(0, ui.KeyEscape) {
		a.RailHoverProject = ""
		return
	}

	pop := ui.Column(c.Key("v2-rail-proj-pop")).Absolute().Left(theme.RailWidth+4).Top(topY).
		Width(268).MaxHeight(360).Radius(theme.RadiusPopover).
		Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderStrong).
		Shadow(0, 12, 32, 0, tc.ShadowMd).Clip()
	if pop.Hovered() {
		a.RailHoverAt = time.Now()
	}
	pop.Children(func() {
		ui.Row(c).Height(36).Padding(0, 10).Gap(7).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
			a.renderProjectGroupIcon(c, tc, target, false)
			ui.Text(c, target.ProjectName).FontSize(12.5).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
			newBtn := ui.Row(c.Key("rpop-new")).Size(22, 22).Radius(6).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Tooltip("New task in " + target.ProjectName)
			if newBtn.Hovered() {
				newBtn.Background(tc.Hover)
			}
			newBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(13).Height(13).TextColor(tc.TextMuted)
			})
			if newBtn.Clicked() {
				a.RailHoverProject = ""
				a.NewAgentTaskInProject(target.ProjectName, target.FolderPath)
			}
		})

		ui.Scroll(c.Key("rpop-scroll")).MaxHeight(280).Padding(4).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				if len(recent) == 0 {
					ui.Text(c, "No recent sessions").FontSize(11.5).TextColor(tc.TextMuted).Padding(12, 10)
					return
				}
				for _, s := range recent {
					sess := s
					isAct := a.Agent != nil && a.Agent.ActiveSessionID == sess.ID
					row := ui.Row(c.Key("rpop-s-"+sess.ID)).Padding(7, 9).Gap(7).Radius(theme.RadiusPill).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					row.Drag(paneSessionDrag{SessionID: sess.ID, SourcePane: "rail"})
					if isAct {
						row.Background(tc.Active)
					} else if row.Hovered() {
						row.Background(tc.Hover)
					}
					row.Children(func() {
						dot := tc.TextMuted.Alpha(0.55)
						if a.sessionNeedsApproval(sess) {
							dot = tc.Warn
						} else if sess.Status == "running" || sess.Status == "working" || sess.Status == "streaming" {
							dot = tc.Running
						}
						ui.Box(c).Size(6, 6).Radius(3).Background(dot).Shrink(0)
						renderSessionAgentIcon(c, sess, 13)
						ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
							ui.Text(c, sess.Title).FontSize(12).FontWeight(500).TextColor(tc.Text).SingleLine()
							meta := sessionAgentBadgeLabel(sess)
							if !sess.UpdatedAt.IsZero() {
								ts := sess.UpdatedAt.Format("02 Jan 15:04")
								if meta != "" {
									meta = meta + " · " + ts
								} else {
									meta = ts
								}
							}
							if meta != "" {
								ui.Text(c, meta).FontSize(9.5).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine()
							}
						})
					})
					if row.Clicked() {
						a.RailHoverProject = ""
						a.setMode(ModeAgent)
						a.IsGitClientOpen = false
						a.EditorPaneOpen = false
						a.AgentViewMode = AgentViewChat
						a.selectAgentSession(sess)
					}
					row.ContextMenu(func(m *ui.Menu) {
						if m.Item("Open in Split Pane").Chosen() {
							a.RailHoverProject = ""
							a.setMode(ModeAgent)
							a.AgentViewMode = AgentViewChat
							a.addSessionToSplit(sess.ID, "")
						}
					})
				}
			})
		})
	})

	// Dismiss automatically shortly after pointer leaves both icon and popover.
	if !pop.Hovered() && time.Since(a.RailHoverAt) > 220*time.Millisecond {
		a.RailHoverProject = ""
	}
}
