package ui

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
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
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowWorktreeManagerModal = false
		return
	}
	root := a.activeWorkspaceRoot()

	a.modal(c, &a.ShowWorktreeManagerModal, func() {
		card := ui.Column(c.Key("wt-mgr-card")).Width(600).MaxHeight(500).
			Radius(14).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Clip()
		card.Children(func() {
			ui.Row(c).Padding(14, 18).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				ui.Icon(c, icons.TablerGitBranch).Width(16).Height(16).TextColor(tc.Accent)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "Git Worktrees").FontSize(14).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, "Switch workspace to a linked worktree or prune finished ones").FontSize(11.5).TextColor(tc.TextMuted)
				})
				pruneBtn := ui.Row(c.Key("wt-prune-btn")).Height(26).Padding(0, 10).Radius(6).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
				pruneBtn.Children(func() {
					ui.Text(c, "Prune Stale").FontSize(11).FontWeight(500).TextColor(tc.Text)
				})
				if pruneBtn.Clicked() {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					err := git.PruneWorktrees(ctx, root)
					cancel()
					if err != nil {
						a.WorktreeManagerError = err.Error()
					} else {
						a.LauncherWorktreeFetchedAt = time.Time{}
						a.refreshLauncherWorktrees(root)
						c.AddToast(ui.Toast{Title: "Worktrees Pruned", Type: "success"})
					}
				}
				closeBtn := ui.Row(c.Key("wt-mgr-close")).Size(26, 26).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(13).Height(13).TextColor(tc.TextMuted)
				})
				if closeBtn.Clicked() {
					a.ShowWorktreeManagerModal = false
				}
			})

			if a.WorktreeManagerError != "" {
				ui.Row(c).Padding(8, 18).Background(tc.Error.Alpha(0.1)).Children(func() {
					ui.Text(c, a.WorktreeManagerError).FontSize(11.5).TextColor(tc.Error)
				})
			}

			ui.Scroll(c.Key("wt-mgr-scroll")).Grow(1).Padding(12, 18).Children(func() {
				if len(a.LauncherWorktrees) == 0 {
					ui.Row(c).Padding(24, 0).Justify(ui.Center).Children(func() {
						ui.Text(c, "No git worktrees found").FontSize(12).TextColor(tc.TextMuted)
					})
					return
				}
				ui.Column(c).Gap(8).Children(func() {
					for _, wt := range a.LauncherWorktrees {
						item := wt
						isCurrent := strings.EqualFold(filepath.Clean(item.Path), filepath.Clean(root))
						row := ui.Row(c.Key("wt-row-"+item.Path)).Padding(10, 12).Gap(10).AlignItems(ui.Center).
							Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75))
						row.Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									lbl := item.Branch
									if lbl == "" {
										lbl = filepath.Base(item.Path)
									}
									ui.Text(c, lbl).FontSize(12.5).FontWeight(600).TextColor(tc.Text)
									if isCurrent {
										ui.Row(c).Padding(2, 6).Radius(4).Background(tc.Accent.Alpha(0.14)).Children(func() {
											ui.Text(c, "Active").FontSize(10).FontWeight(600).TextColor(tc.Accent)
										})
									}
								})
								ui.Text(c, item.Path).FontSize(10.5).Font("monospace").TextColor(tc.TextMuted).SingleLine()
							})
							if !isCurrent {
								switchBtn := ui.Row(c.Key("wt-sw-"+item.Path)).Height(26).Padding(0, 10).Radius(6).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
								switchBtn.Children(func() {
									ui.Text(c, "Switch").FontSize(11).FontWeight(600).TextColor(tc.Surface)
								})
								if switchBtn.Clicked() {
									if a.Engine != nil {
										a.Engine.WorkspaceRoot = item.Path
									}
									if a.Workspace != nil {
										a.Workspace.RootDir = item.Path
										a.Workspace.Refresh()
									}
									a.ShowWorktreeManagerModal = false
									c.AddToast(ui.Toast{Title: "Switched Worktree", Description: filepath.Base(item.Path), Type: "success"})
								}

								delBtn := ui.Row(c.Key("wt-rm-"+item.Path)).Size(26, 26).Radius(6).
									AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
								delBtn.Children(func() {
									ui.Icon(c, icons.TablerTrash).Width(13).Height(13).TextColor(tc.TextMuted)
								})
								if delBtn.Clicked() {
									ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
									err := git.RemoveWorktree(ctx, root, item.Path, false)
									cancel()
									if err != nil {
										a.WorktreeManagerError = err.Error()
									} else {
										a.LauncherWorktreeFetchedAt = time.Time{}
										a.refreshLauncherWorktrees(root)
									}
								}
							}
						})
					}
				})
			})
		})
	})
}
