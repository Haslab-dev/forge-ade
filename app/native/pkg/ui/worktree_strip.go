package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/git"
)

// LauncherWorktreeMode controls where a new task launched from Home executes.
type LauncherWorktreeMode int

const (
	WorktreeModeCurrent LauncherWorktreeMode = iota
	WorktreeModeExisting
	WorktreeModeNew
)

func (m LauncherWorktreeMode) label() string {
	switch m {
	case WorktreeModeExisting:
		return "Existing worktree"
	case WorktreeModeNew:
		return "New worktree"
	default:
		return "Current checkout"
	}
}

func (a *AppUI) refreshLauncherWorktrees(root string) {
	if strings.TrimSpace(root) == "" {
		a.LauncherWorktrees = nil
		a.LauncherBranches = nil
		return
	}
	if a.LauncherWorktreeRoot == root && time.Since(a.LauncherWorktreeFetchedAt) < 5*time.Second {
		return
	}
	a.LauncherWorktreeRoot = root
	a.LauncherWorktreeFetchedAt = time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if wts, err := git.ListWorktrees(ctx, root); err == nil {
		a.LauncherWorktrees = wts
	}
	if branches, err := git.NewEngine().GetBranches(ctx, root); err == nil {
		a.LauncherBranches = branches
		if a.LauncherBaseBranch == "" && len(branches) > 0 {
			a.LauncherBaseBranch = branches[0]
		}
	}
}

// prepareLauncherWorkspace resolves or creates the target workspace directory
// selected in the Worktree-First Launcher Strip before submitting a new task.
func (a *AppUI) prepareLauncherWorkspace() (workspacePath, branchName string, err error) {
	root := a.activeWorkspaceRoot()
	if root == "" {
		return "", "", nil
	}
	switch a.LauncherWorktreeMode {
	case WorktreeModeExisting:
		if strings.TrimSpace(a.LauncherSelectedWorktree) != "" {
			for _, wt := range a.LauncherWorktrees {
				if wt.Path == a.LauncherSelectedWorktree {
					return wt.Path, wt.Branch, nil
				}
			}
			return a.LauncherSelectedWorktree, "", nil
		}
		return root, "", nil
	case WorktreeModeNew:
		branch := fmt.Sprintf("task/%d", time.Now().Unix()%100000)
		target := filepath.Join(root, ".forge", "worktrees", strings.ReplaceAll(branch, "/", "-"))
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := git.CreateWorktreeFrom(ctx, root, target, branch, a.LauncherBaseBranch, true); err != nil {
			return "", "", err
		}
		a.LauncherWorktreeFetchedAt = time.Time{}
		return target, branch, nil
	default:
		return root, "", nil
	}
}

// renderComposerFootStrip renders the thin context strip below the composer card:
// syncKeepAwake acquires a sleep-prevention lease from Engine.Awake while an
// agent turn is streaming, and releases it immediately once idle.
func (a *AppUI) syncKeepAwake(streaming bool) {
	if a.Engine == nil || a.Engine.Awake == nil {
		return
	}
	if streaming {
		if a.awakeRelease == nil {
			a.awakeRelease = a.Engine.Awake.Acquire()
		}
		return
	}
	if a.awakeRelease != nil {
		rel := a.awakeRelease
		a.awakeRelease = nil
		rel()
	}
}

// interactive worktree picker on Home/Launcher, or read-only checkout info in active chat.
func (a *AppUI) renderComposerFootStrip(c *ui.Context, tc theme.ThemeColors, isHome bool) {
	if a.Mode == ModeStudio {
		return
	}
	root := a.activeWorkspaceRoot()
	if root == "" {
		return
	}
	if !isHome {
		branch := ""
		wtBranch := ""
		if a.Agent != nil {
			if sess := a.Agent.ActiveSession(); sess != nil {
				wtBranch = sess.WorktreeBranch
			}
		}
		if wtBranch == "" && a.Git != nil {
			snap := a.Git.Snapshot()
			if snap.RootDir == "" || normalizeWorkspaceKey(snap.RootDir) == normalizeWorkspaceKey(root) {
				branch = snap.Branch
			}
		}
		label := "Current checkout"
		if wtBranch != "" {
			label = wtBranch
		} else if branch != "" {
			label = branch
		}
		hostLabel := "Local"
		hostIcon := icons.TablerCpu
		if strings.HasPrefix(root, "ssh://") {
			connID, _, displayHost, _ := parseSSHWorkspaceURI(root)
			if resolved := a.resolveSSHDisplayHost(connID); resolved != "" {
				hostLabel = resolved
			} else if displayHost != "" {
				hostLabel = displayHost
			} else {
				hostLabel = "SSH"
			}
			hostIcon = icons.TablerServer
		}
		streaming := a.Agent != nil && a.Agent.StreamingSnapshot()
		a.syncKeepAwake(streaming)
		if !streaming && a.NextPromptSuggestion != "" && a.Agent != nil && strings.TrimSpace(a.Agent.InputText) == "" {
			sug := a.NextPromptSuggestion
			sugBtn := ui.Row(c.Key("composer-next-prompt")).Padding(3, 8).Gap(5).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Surface.Alpha(0.75)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.65))
			sugBtn.Tooltip("Click to use suggested follow-up")
			sugBtn.Children(func() {
				ui.Icon(c, icons.TablerSparkles).Width(10).Height(10).TextColor(tc.Accent)
				ui.Text(c, sug).FontSize(10.5).TextColor(tc.TextMuted).MaxWidth(420).SingleLine()
			})
			if sugBtn.Hovered() {
				sugBtn.Background(tc.SurfaceRaised).BorderColor(tc.Accent.Alpha(0.45))
			}
			if sugBtn.Clicked() {
				a.Agent.InputText = sug
				a.NextPromptSuggestion = ""
			}
		}
		dirtyFiles, adds, dels := a.gitDirtySummary()
		ui.Row(c.Key("composer-foot-chat")).Padding(5, 8, 2, 8).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("composer-foot-host")).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, hostIcon).Width(11).Height(11).TextColor(tc.IconMuted)
				ui.Text(c, hostLabel).FontSize(11).TextColor(tc.TextMuted).MaxWidth(110).SingleLine()
			})
			brBtn := ui.Row(c.Key("composer-foot-branch")).Height(20).Padding(0, 6).Radius(5).Gap(4).
				AlignItems(ui.Center).Shrink(1).Cursor(ui.CursorPointer)
			brBtn.Tooltip("Open Git Client")
			brBtn.Children(func() {
				ui.Icon(c, icons.TablerGitBranch).Width(11).Height(11).TextColor(tc.IconMuted)
				ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(tc.TextMuted).MaxWidth(180).SingleLine()
			})
			if brBtn.Hovered() {
				brBtn.Background(tc.Text.Alpha(0.06))
			}
			if brBtn.Clicked() {
				a.IsGitClientOpen = false
				a.ActiveTaskKind = "agent"
				a.openGitClientSurface()
			}
			// Keep total changed file count + +/- delta cleanly to the RIGHT of the branch name.
			if dirtyFiles > 0 {
				diffBtn := ui.Row(c.Key("composer-foot-diff")).Height(20).Padding(0, 6).Radius(5).Gap(5).
					AlignItems(ui.Center).Shrink(0).Cursor(ui.CursorPointer).Tooltip("Review working tree changes")
				if diffBtn.Hovered() {
					diffBtn.Background(tc.Hover)
				}
				diffBtn.Children(func() {
					fileLbl := fmt.Sprintf("%d files", dirtyFiles)
					if dirtyFiles == 1 {
						fileLbl = "1 file"
					}
					ui.Text(c, fileLbl).FontSize(10.5).FontWeight(500).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine()
					ui.Text(c, fmt.Sprintf("+%d", adds)).FontSize(10.5).FontWeight(600).Font(theme.FontMono).TextColor(tc.Ok).SingleLine()
					ui.Text(c, fmt.Sprintf("-%d", dels)).FontSize(10.5).FontWeight(600).Font(theme.FontMono).TextColor(tc.Danger).SingleLine()
				})
				if diffBtn.Clicked() {
					a.ShowRightDrawer = true
					a.RightDrawerTab = RightTabChanges
				}
			}
			ui.Box(c).Grow(1)
			if streaming {
				ui.Text(c, "Working · esc to stop").FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).SingleLine().Shrink(0)
			}
		})
		return
	}

	a.refreshLauncherWorktrees(root)
	ui.Row(c.Key("composer-foot-launcher")).Padding(6, 4, 0, 4).Gap(8).AlignItems(ui.Center).Children(func() {
		// Mode selector chip
		modeBtn := ui.Row(c.Key("wt-mode-btn")).Height(24).Padding(0, 8).Gap(5).Radius(6).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Background(tc.Surface.Alpha(0.75)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
		modeBtn.Children(func() {
			ui.Icon(c, icons.TablerGitBranch).Width(11).Height(11).TextColor(tc.Accent)
			ui.Text(c, a.LauncherWorktreeMode.label()).FontSize(11).FontWeight(500).TextColor(tc.Text)
			ui.Icon(c, icons.TablerChevronDown).Width(9).Height(9).TextColor(tc.TextMuted)
		})
		modeBtn.Menu(func(m *ui.Menu) {
			if m.Item("Current checkout").Chosen() {
				a.LauncherWorktreeMode = WorktreeModeCurrent
			}
			if m.Item("Existing worktree").Chosen() {
				a.LauncherWorktreeMode = WorktreeModeExisting
				if a.LauncherSelectedWorktree == "" && len(a.LauncherWorktrees) > 0 {
					a.LauncherSelectedWorktree = a.LauncherWorktrees[0].Path
				}
			}
			if m.Item("New worktree").Chosen() {
				a.LauncherWorktreeMode = WorktreeModeNew
			}
		})

		// Contextual secondary selector
		switch a.LauncherWorktreeMode {
		case WorktreeModeExisting:
			selLabel := "Select worktree"
			for _, wt := range a.LauncherWorktrees {
				if wt.Path == a.LauncherSelectedWorktree {
					if wt.Branch != "" {
						selLabel = wt.Branch
					} else {
						selLabel = filepath.Base(wt.Path)
					}
					break
				}
			}
			wtBtn := ui.Row(c.Key("wt-existing-btn")).Height(24).Padding(0, 8).Gap(5).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Surface.Alpha(0.6)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.5))
			wtBtn.Children(func() {
				ui.Text(c, selLabel).FontSize(11).TextColor(tc.TextMuted)
				ui.Icon(c, icons.TablerChevronDown).Width(9).Height(9).TextColor(tc.TextMuted)
			})
			wtBtn.Menu(func(m *ui.Menu) {
				if len(a.LauncherWorktrees) == 0 {
					m.Item("No worktrees found").Disabled(true)
					return
				}
				for _, wt := range a.LauncherWorktrees {
					lbl := wt.Branch
					if lbl == "" {
						lbl = filepath.Base(wt.Path)
					}
					if m.Item(lbl).Subtitle(wt.Path).Chosen() {
						a.LauncherSelectedWorktree = wt.Path
					}
				}
			})
		case WorktreeModeNew:
			baseLabel := a.LauncherBaseBranch
			if baseLabel == "" {
				baseLabel = "HEAD"
			}
			baseBtn := ui.Row(c.Key("wt-base-btn")).Height(24).Padding(0, 8).Gap(5).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Surface.Alpha(0.6)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.5))
			baseBtn.Children(func() {
				ui.Text(c, "Base: "+baseLabel).FontSize(11).TextColor(tc.TextMuted)
				ui.Icon(c, icons.TablerChevronDown).Width(9).Height(9).TextColor(tc.TextMuted)
			})
			baseBtn.Menu(func(m *ui.Menu) {
				for _, br := range a.LauncherBranches {
					if m.Item(br).Chosen() {
						a.LauncherBaseBranch = br
					}
				}
			})
		default:
			if a.Git != nil && a.Git.Branch != "" {
				ui.Text(c, "Branch: "+a.Git.Branch).FontSize(11).TextColor(tc.TextMuted)
			}
		}
	})
}

// renderComposerConnectorsPill renders a quiet MCP connectors indicator
// in the composer foot row; clicking opens Settings → MCP Servers.
func (a *AppUI) renderComposerConnectorsPill(c *ui.Context, tc theme.ThemeColors) {
	mgr := a.MCPMgr()
	if mgr == nil {
		return
	}
	servers := mgr.ListServers()
	if len(servers) == 0 {
		return
	}
	enabled := 0
	for _, s := range servers {
		if s.Enabled {
			enabled++
		}
	}
	pill := ui.Row(c.Key("composer-mcp-pill")).Height(20).Padding(0, 7).Gap(4).Radius(5).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Configure MCP connectors")
	if pill.Hovered() {
		pill.Background(tc.Text.Alpha(0.06))
	}
	pill.Children(func() {
		dotColor := tc.TextMuted
		if enabled > 0 {
			dotColor = tc.Success
		}
		ui.Box(c).Size(6, 6).Radius(3).Background(dotColor)
		ui.Text(c, fmt.Sprintf("%d MCP", enabled)).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
	})
	if pill.Clicked() {
		a.openSettings(settings.SettingsTabMCP)
	}
}
