package ui

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/git"
)

// OpenWorktreeManagerModal refreshes git worktrees and opens the switcher/cleanup dialog.
func (a *AppUI) OpenWorktreeManagerModal() {
	a.WorktreeManagerError = ""
	a.LauncherWorktreeFetchedAt = time.Time{}
	a.refreshLauncherWorktrees(a.activeWorkspaceRoot())
	a.ShowWorktreeManagerModal = true
}

func (a *AppUI) renderWorktreeManagerModal(c *ui.Context) {
	if !a.ShowWorktreeManagerModal {
		return
	}
	tc := a.ThemeMgr.Colors()
	root := a.activeWorkspaceRoot()

	a.renderKitModal(c, &a.ShowWorktreeManagerModal, KitModalOpts{
		Key:       "wt-mgr-card",
		Title:     "Git Worktrees",
		Subtitle:  "Switch workspace to a linked worktree or prune finished ones",
		Icon:      icons.TablerGitBranch,
		Width:     600,
		MaxHeight: 500,
		HeaderActions: func() {
			if KitButton(c, tc, KitButtonOpts{Key: "wt-prune-btn", Label: "Prune Stale", Style: KitBtnSecondary, Compact: true}).Clicked() {
				r := root
				a.goSafe("git-prune-worktrees", func() {
					ctx, cancel := context.WithTimeout(a.lifecycleContext(), 4*time.Second)
					err := git.PruneWorktrees(ctx, r)
					cancel()
					a.runOnUI(func() {
						if err != nil {
							a.WorktreeManagerError = err.Error()
						} else {
							a.WorktreeManagerError = ""
							a.LauncherWorktreeFetchedAt = time.Time{}
							a.refreshLauncherWorktrees(r)
							a.queueToast(ui.Toast{Title: "Worktrees Pruned", Type: "success"})
						}
						a.invalidateUI()
					})
				})
			}
		},
	}, func() {
		ui.Column(c).Padding(12, 18).Gap(10).Children(func() {
			if a.WorktreeManagerError != "" {
				ui.Row(c).Padding(8, 12).Radius(6).Background(tc.ErrorSurface).
					BorderWidth(1).BorderColor(tc.Error.Alpha(0.35)).Children(func() {
					ui.Text(c, a.WorktreeManagerError).FontSize(11.5).TextColor(tc.Error)
				})
			}

			if len(a.LauncherWorktrees) == 0 {
				KitEmptyState(c, tc, icons.TablerGitBranch, "No git worktrees found", "Linked git worktrees for this repository will appear here.")
				return
			}
			ui.Column(c).Gap(8).Children(func() {
				for _, wt := range a.LauncherWorktrees {
					item := wt
					isCurrent := strings.EqualFold(filepath.Clean(item.Path), filepath.Clean(root))
					row := ui.Row(c.Key("wt-row-"+item.Path)).Padding(10, 12).Gap(10).AlignItems(ui.Center).
						Radius(theme.RadiusMd).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
					row.Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								lbl := item.Branch
								if lbl == "" {
									lbl = filepath.Base(item.Path)
								}
								ui.Text(c, lbl).FontSize(12.5).FontWeight(600).TextColor(tc.Text).SingleLine()
								if isCurrent {
									ui.Row(c).Padding(2, 6).Radius(4).Background(tc.Accent.Alpha(0.14)).Children(func() {
										ui.Text(c, "Active").FontSize(10).FontWeight(600).TextColor(tc.Accent)
									})
								}
							})
							ui.Text(c, item.Path).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine()
						})
						if !isCurrent {
							if KitButton(c, tc, KitButtonOpts{Key: "wt-sw-" + item.Path, Label: "Switch", Style: KitBtnPrimary, Compact: true}).Clicked() {
								a.ShowWorktreeManagerModal = false
								a.switchWorkspace(item.Path)
								c.AddToast(ui.Toast{Title: "Switched Worktree", Description: filepath.Base(item.Path), Type: "success"})
							}

							delBtn := KitIconButton(c, tc, "wt-rm-"+item.Path, icons.TablerTrash, "Remove worktree", false)
							if delBtn.Clicked() {
								r, wtPath := root, item.Path
								a.goSafe("git-remove-worktree", func() {
									ctx, cancel := context.WithTimeout(a.lifecycleContext(), 5*time.Second)
									err := git.RemoveWorktree(ctx, r, wtPath, false)
									cancel()
									a.runOnUI(func() {
										if err != nil {
											a.WorktreeManagerError = err.Error()
										} else {
											a.WorktreeManagerError = ""
											a.LauncherWorktreeFetchedAt = time.Time{}
											a.refreshLauncherWorktrees(r)
											a.queueToast(ui.Toast{Title: "Worktree Removed", Description: filepath.Base(wtPath), Type: "success"})
										}
										a.invalidateUI()
									})
								})
							}
						}
					})
				}
			})
		})
	})
}
