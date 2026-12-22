package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/snapshots"
)

// OpenSnapshotsModal loads workspace snapshots and opens the snapshot manager dialog.
func (a *AppUI) OpenSnapshotsModal() {
	a.SnapshotDraftName = ""
	a.SnapshotDraftDesc = ""
	a.SnapshotConfirmDeleteID = ""
	a.SnapshotConfirmRestoreID = ""
	a.SnapshotError = ""
	a.refreshSnapshotsList()
	a.ShowSnapshotsModal = true
}

func (a *AppUI) refreshSnapshotsList() {
	root := a.activeWorkspaceRoot()
	if root == "" {
		a.WorkspaceSnapshots = nil
		return
	}
	list, err := snapshots.NewManager(root).List()
	if err != nil {
		a.SnapshotError = err.Error()
		return
	}
	a.WorkspaceSnapshots = list
}

func (a *AppUI) activeWorkspaceRoot() string {
	if a.Agent != nil {
		if sess := a.Agent.ActiveSession(); sess != nil && strings.TrimSpace(sess.WorkspacePath) != "" {
			return sess.WorkspacePath
		}
	}
	if a.Engine != nil && strings.TrimSpace(a.Engine.WorkspaceRoot) != "" {
		return a.Engine.WorkspaceRoot
	}
	if a.Workspace != nil {
		return a.Workspace.RootDir
	}
	return ""
}

func (a *AppUI) renderSnapshotsModal(c *ui.Context) {
	if !a.ShowSnapshotsModal {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowSnapshotsModal = false
		return
	}

	a.modal(c, &a.ShowSnapshotsModal, func() {
		card := ui.Column(c.Key("snapshots-modal-card")).Width(640).MaxHeight(560).
			Radius(14).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Clip()
		card.Children(func() {
			// Header
			ui.Row(c).Padding(14, 18).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				ui.Icon(c, icons.TablerHistory).Width(16).Height(16).TextColor(tc.Accent)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "Workspace Snapshots").FontSize(14).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, "Save and restore point-in-time checkpoints of your workspace").FontSize(11.5).TextColor(tc.TextMuted)
				})
				closeBtn := ui.Row(c.Key("snap-close")).Size(28, 28).Radius(7).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(14).Height(14).TextColor(tc.TextMuted)
				})
				if closeBtn.Hovered() {
					closeBtn.Background(tc.Text.Alpha(0.06))
				}
				if closeBtn.Clicked() {
					a.ShowSnapshotsModal = false
				}
			})

			// Create snapshot bar
			ui.Row(c).Padding(12, 18).Gap(8).AlignItems(ui.Center).
				Background(tc.Canvas.Alpha(0.35)).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
				ui.TextInputBase(c.Key("snap-name-input"), &a.SnapshotDraftName).
					Placeholder("Snapshot label (optional)").Grow(1).Height(32).Padding(0, 10).
					Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12.5)

				createBtn := ui.Row(c.Key("snap-create-btn")).Height(32).Padding(0, 12).Gap(6).
					Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.Accent)
				createBtn.Children(func() {
					ui.Icon(c, icons.TablerPlus).Width(13).Height(13).TextColor(tc.Surface)
					ui.Text(c, "Create Snapshot").FontSize(12).FontWeight(600).TextColor(tc.Surface)
				})
				if createBtn.Hovered() {
					createBtn.Background(tc.Accent.Alpha(0.9))
				}
				if createBtn.Clicked() {
					root := a.activeWorkspaceRoot()
					snap, err := snapshots.NewManager(root).Create(a.SnapshotDraftName, a.SnapshotDraftDesc)
					if err != nil {
						a.SnapshotError = err.Error()
						c.AddToast(ui.Toast{Title: "Snapshot Failed", Description: err.Error(), Type: "error"})
					} else {
						a.SnapshotDraftName = ""
						a.SnapshotDraftDesc = ""
						a.SnapshotError = ""
						a.refreshSnapshotsList()
						c.AddToast(ui.Toast{Title: "Snapshot Created", Description: fmt.Sprintf("%s (%d files)", snap.Name, snap.FileCount), Type: "success"})
					}
				}
			})

			if a.SnapshotError != "" {
				ui.Row(c).Padding(8, 18).Background(tc.Error.Alpha(0.1)).Children(func() {
					ui.Text(c, a.SnapshotError).FontSize(11.5).TextColor(tc.Error)
				})
			}

			// Snapshot list
			ui.Scroll(c.Key("snap-list-scroll")).Grow(1).Padding(12, 18).Children(func() {
				if len(a.WorkspaceSnapshots) == 0 {
					ui.Column(c).Padding(28, 0).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerHistory).Width(24).Height(24).TextColor(tc.TextMuted.Alpha(0.5))
						ui.Text(c, "No snapshots yet").FontSize(13).FontWeight(500).TextColor(tc.Text)
						ui.Text(c, "Create a snapshot before risky refactors or multi-file agent runs.").FontSize(11.5).TextColor(tc.TextMuted)
					})
					return
				}
				ui.Column(c).Gap(8).Children(func() {
					for _, snap := range a.WorkspaceSnapshots {
						a.renderSnapshotRow(c, tc, snap)
					}
				})
			})
		})
	})
}

func (a *AppUI) renderSnapshotRow(c *ui.Context, tc theme.ThemeColors, snap snapshots.Snapshot) {
	row := ui.Row(c.Key("snap-row-"+snap.ID)).Padding(10, 12).Gap(10).AlignItems(ui.Center).
		Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75))
	row.Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, snap.Name).FontSize(13).FontWeight(600).TextColor(tc.Text)
				if snap.Branch != "" {
					ui.Row(c).Padding(2, 6).Radius(5).Background(tc.Accent.Alpha(0.12)).Children(func() {
						ui.Text(c, snap.Branch).FontSize(10.5).FontWeight(500).TextColor(tc.Accent)
					})
				}
			})
			meta := fmt.Sprintf("%s · %d files · %s", snap.CreatedAt.Format("Jan 02 15:04"), snap.FileCount, formatBytesCompact(snap.SizeBytes))
			ui.Text(c, meta).FontSize(11).TextColor(tc.TextMuted)
		})

		// Restore action
		if a.SnapshotConfirmRestoreID == snap.ID {
			confirmBtn := ui.Row(c.Key("snap-restore-ok-"+snap.ID)).Height(26).Padding(0, 9).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
			confirmBtn.Children(func() {
				ui.Text(c, "Confirm Restore").FontSize(11).FontWeight(600).TextColor(tc.Surface)
			})
			if confirmBtn.Clicked() {
				if err := snapshots.NewManager(a.activeWorkspaceRoot()).Restore(snap.ID); err != nil {
					a.SnapshotError = err.Error()
					c.AddToast(ui.Toast{Title: "Restore Failed", Description: err.Error(), Type: "error"})
				} else {
					a.SnapshotConfirmRestoreID = ""
					a.ShowSnapshotsModal = false
					c.AddToast(ui.Toast{Title: "Workspace Restored", Description: snap.Name, Type: "success"})
				}
			}
			cancelBtn := ui.Row(c.Key("snap-restore-cancel-"+snap.ID)).Height(26).Padding(0, 8).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
			cancelBtn.Children(func() {
				ui.Text(c, "Cancel").FontSize(11).TextColor(tc.TextMuted)
			})
			if cancelBtn.Clicked() {
				a.SnapshotConfirmRestoreID = ""
			}
		} else {
			restoreBtn := ui.Row(c.Key("snap-restore-"+snap.ID)).Height(26).Padding(0, 10).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
			restoreBtn.Children(func() {
				ui.Text(c, "Restore").FontSize(11.5).FontWeight(500).TextColor(tc.Text)
			})
			if restoreBtn.Hovered() {
				restoreBtn.Background(tc.Text.Alpha(0.05))
			}
			if restoreBtn.Clicked() {
				a.SnapshotConfirmRestoreID = snap.ID
				a.SnapshotConfirmDeleteID = ""
			}
		}

		// Delete action
		if a.SnapshotConfirmDeleteID == snap.ID {
			delOk := ui.Row(c.Key("snap-del-ok-"+snap.ID)).Height(26).Padding(0, 9).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Error)
			delOk.Children(func() {
				ui.Text(c, "Delete").FontSize(11).FontWeight(600).TextColor(tc.Surface)
			})
			if delOk.Clicked() {
				_ = snapshots.NewManager(a.activeWorkspaceRoot()).Delete(snap.ID)
				a.SnapshotConfirmDeleteID = ""
				a.refreshSnapshotsList()
			}
		} else {
			delBtn := ui.Row(c.Key("snap-del-"+snap.ID)).Size(26, 26).Radius(6).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			delBtn.Children(func() {
				ui.Icon(c, icons.TablerTrash).Width(13).Height(13).TextColor(tc.TextMuted)
			})
			if delBtn.Hovered() {
				delBtn.Background(tc.Error.Alpha(0.12))
			}
			if delBtn.Clicked() {
				a.SnapshotConfirmDeleteID = snap.ID
				a.SnapshotConfirmRestoreID = ""
			}
		}
	})
}

func formatBytesCompact(n int64) string {
	switch {
	case n >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	case n >= 1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}
