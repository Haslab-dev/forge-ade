package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
)

// OpenSessionFinderModal opens the fast cross-project session history switcher (⌘E).
// If projectScope is non-empty, results are initially filtered to that project.
func (a *AppUI) OpenSessionFinderModal(projectScope string) {
	a.SessionFinderOpen = true
	a.SessionFinderQuery = ""
	a.SessionFinderScope = strings.TrimSpace(projectScope)
	a.SessionFinderSelectedIdx = 0
	a.invalidateUI()
}

type sessionFinderHit struct {
	Session     *agent.AgentSession
	ProjectName string
	FolderPath  string
	IsActive    bool
	IsRunning   bool
}

func (a *AppUI) renderSessionFinderModal(c *ui.Context) {
	if !a.SessionFinderOpen || a.Agent == nil {
		return
	}
	tc := a.ThemeMgr.Colors()

	activeWs := ""
	if a.Workspace != nil {
		activeWs = a.Workspace.RootDir
	}
	activeProj := resolveProjectName(activeWs)

	// Collect all non-archived sessions across projects, sorted newest first.
	var hits []sessionFinderHit
	q := strings.ToLower(strings.TrimSpace(a.SessionFinderQuery))
	scope := strings.TrimSpace(a.SessionFinderScope)

	all := a.Agent.Sessions
	for _, s := range all {
		if s == nil || s.Archived || s.BotID != "" {
			continue
		}
		projName := resolveProjectName(s.WorkspacePath)
		if scope != "" && projName != scope {
			continue
		}
		if q != "" {
			// Support multi-word matching across project name, title, model, agentID.
			hay := strings.ToLower(projName + " " + s.Title + " " + s.Model + " " + s.AgentID)
			matched := true
			for _, tok := range strings.Fields(q) {
				if !strings.Contains(hay, tok) {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
		}
		isRunning := s.Status == "running" || s.Status == "working" || (a.Agent.ActiveSessionID == s.ID && a.Agent.IsStreaming)
		hits = append(hits, sessionFinderHit{
			Session:     s,
			ProjectName: projName,
			FolderPath:  s.WorkspacePath,
			IsActive:    a.Agent.ActiveSessionID == s.ID,
			IsRunning:   isRunning,
		})
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].IsRunning != hits[j].IsRunning {
			return hits[i].IsRunning
		}
		if hits[i].Session.Pinned != hits[j].Session.Pinned {
			return hits[i].Session.Pinned
		}
		return hits[i].Session.UpdatedAt.After(hits[j].Session.UpdatedAt)
	})
	if len(hits) > 50 {
		hits = hits[:50]
	}

	if a.SessionFinderSelectedIdx >= len(hits) {
		a.SessionFinderSelectedIdx = len(hits) - 1
	}
	if a.SessionFinderSelectedIdx < 0 {
		a.SessionFinderSelectedIdx = 0
	}

	if c.Shortcut(0, ui.KeyEscape) {
		a.SessionFinderOpen = false
		return
	}
	if c.Shortcut(0, ui.KeyDown) && len(hits) > 0 {
		a.SessionFinderSelectedIdx = (a.SessionFinderSelectedIdx + 1) % len(hits)
	}
	if c.Shortcut(0, ui.KeyUp) && len(hits) > 0 {
		a.SessionFinderSelectedIdx--
		if a.SessionFinderSelectedIdx < 0 {
			a.SessionFinderSelectedIdx = len(hits) - 1
		}
	}

	openSelected := func(idx int) {
		if idx >= 0 && idx < len(hits) {
			a.SessionFinderOpen = false
			a.selectAgentSession(hits[idx].Session)
		}
	}

	a.modal(c, &a.SessionFinderOpen, func() {
		panel := ui.Column(c.Key("session-finder-modal")).Width(620).MaxHeight(520).Radius(14).
			Background(modalOpaqueSurface(tc)).BorderWidth(1).BorderColor(tc.Border).
			Shadow(0, 24, 72, -16, ui.RGBA(0, 0, 0, 0.55)).Clip()
		panel.Children(func() {
			// Search input row
			ui.Row(c).Padding(12, 14).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Icon(c, icons.TablerSearch).Width(15).Height(15).TextColor(tc.Accent)
				in := ui.TextInput(c, &a.SessionFinderQuery).
					Placeholder("Jump to session by title, project, or model…").
					Grow(1).AutoFocus()
				if in.Submitted() {
					openSelected(a.SessionFinderSelectedIdx)
				}
				if a.SessionFinderQuery != "" {
					clr := ui.Row(c.Key("sf-clear")).Size(20, 20).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					clr.Children(func() {
						ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.TextMuted)
					})
					if clr.Clicked() {
						a.SessionFinderQuery = ""
					}
				}
				Badge(c, tc, "⌘E", tc.TextMuted)
			})

			// Scope filter bar
			ui.Row(c).Padding(8, 14).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface.Alpha(0.5)).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
				scopePill := func(key, label, targetScope string) {
					active := scope == targetScope
					p := ui.Row(c.Key("sf-scope-"+key)).Height(22).Padding(0, 9).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if active {
						p.Background(tc.Accent.Alpha(0.16)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.45))
					} else {
						p.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
					}
					p.Children(func() {
						col := tc.TextMuted
						if active {
							col = tc.Accent
						}
						ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(col).NoWrap()
					})
					if p.Clicked() {
						a.SessionFinderScope = targetScope
						a.SessionFinderSelectedIdx = 0
					}
				}
				scopePill("all", "All Projects", "")
				if activeProj != "" && activeProj != "General" {
					scopePill("cur", "Current: "+activeProj, activeProj)
				}
				if scope != "" && scope != activeProj {
					scopePill("custom", "Project: "+scope, scope)
				}
				ui.Box(c).Grow(1)
				ui.Text(c, fmt.Sprintf("%d sessions", len(hits))).FontSize(10.5).TextColor(tc.TextMuted)
			})

			// Results list
			ui.Scroll(c.Key("sf-results")).Grow(1).MaxHeight(380).Children(func() {
				ui.Column(c).Padding(6).Gap(2).Children(func() {
					if len(hits) == 0 {
						ui.Column(c).Padding(28, 16).Center().Gap(6).Children(func() {
							ui.Text(c, "No matching sessions").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
							ui.Text(c, "Try another keyword or switch scope to All Projects.").FontSize(11).TextColor(tc.TextMuted)
						})
						return
					}
					for idx, h := range hits {
						i := idx
						hit := h
						selected := i == a.SessionFinderSelectedIdx
						row := ui.Row(c.Key("sf-row-"+hit.Session.ID)).Height(40).Padding(0, 10).Radius(8).Gap(10).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if selected {
							row.Background(tc.SidebarRowActive).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
						} else if row.Hovered() {
							row.Background(tc.SidebarRowHover)
						}
						row.Children(func() {
							// Status / active indicator dot
							dotCol := tc.TextMuted.Alpha(0.35)
							if hit.IsRunning {
								dotCol = tc.Accent
							} else if hit.IsActive {
								dotCol = tc.Success
							}
							ui.Box(c).Size(7, 7).Radius(4).Background(dotCol).Shrink(0)

							// Project pill
							ui.Row(c).Height(20).Padding(0, 7).Radius(5).Background(tc.Surface).
								BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).AlignItems(ui.Center).Shrink(0).Children(func() {
								ui.Text(c, hit.ProjectName).FontSize(10).FontWeight(600).TextColor(tc.Accent).MaxWidth(110).SingleLine()
							})

							// Title + model
							ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								title := strings.TrimSpace(hit.Session.Title)
								if title == "" {
									title = "Untitled session"
								}
								ui.Text(c, title).FontSize(12).FontWeight(500).TextColor(tc.Text).SingleLine()
								if hit.Session.Model != "" {
									ui.Text(c, hit.Session.Model).FontSize(10).TextColor(tc.TextMuted).SingleLine()
								}
							})

							// Relative timestamp
							ui.Text(c, formatFinderAge(hit.Session.UpdatedAt)).FontSize(10.5).TextColor(tc.TextMuted).Shrink(0)
						})
						if row.Clicked() {
							openSelected(i)
						}
					}
				})
			})

			// Footer hint
			ui.Row(c).Padding(7, 14).Gap(12).AlignItems(ui.Center).
				Background(tc.Surface.Alpha(0.4)).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
				ui.Text(c, "↑↓ Navigate   ⏎ Open   Esc Close").FontSize(10).TextColor(tc.TextMuted)
			})
		})
	})
}

func formatFinderAge(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}
