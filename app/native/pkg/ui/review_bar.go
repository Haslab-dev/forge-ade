package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderMultiFileReviewBar renders ForgeADE v2's Proposed Fix Card lip docked
// cleanly above the composer: shows changed file count + diff delta, optional
// expandable file preview (capped at 5 files by default), and Review Diff /
// Revert / ✓ Accept All actions with zero overlap from the scroll-to-bottom button.
func (a *AppUI) renderMultiFileReviewBar(c *ui.Context, tc theme.ThemeColors) {
	if a.Git == nil || a.Workspace == nil || strings.TrimSpace(a.Workspace.RootDir) == "" {
		return
	}
	snap := a.Git.Snapshot()
	var changed []string
	adds, dels := 0, 0
	for _, f := range snap.Unstaged {
		if f.Path != "" {
			changed = append(changed, f.Path)
			if f.Additions > 0 {
				adds += int(f.Additions)
			}
			if f.Deletions > 0 {
				dels += int(f.Deletions)
			}
		}
	}
	for _, f := range snap.Untracked {
		if f.Path != "" {
			changed = append(changed, f.Path)
		}
	}
	if len(changed) == 0 {
		return
	}
	if a.ReviewFileIdx < 0 || a.ReviewFileIdx >= len(changed) {
		a.ReviewFileIdx = 0
	}
	curFile := changed[a.ReviewFileIdx]

	ui.Column(c.Key("multi-review-bar")).Padding(6, 10).Gap(6).
		Radius(theme.RadiusCardV2).Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerGitBranch).Width(12).Height(12).TextColor(tc.Running).Shrink(0)
			summaryLbl := fmt.Sprintf("%d files changed", len(changed))
			if len(changed) == 1 {
				summaryLbl = "1 file changed"
			}
			ui.Text(c, summaryLbl).FontSize(11).FontWeight(600).TextColor(tc.Text).Shrink(0)
			if adds > 0 || dels > 0 {
				ui.Text(c, fmt.Sprintf("+%d", adds)).FontSize(10.5).Font(theme.FontMono).TextColor(tc.Ok).Shrink(0)
				ui.Text(c, fmt.Sprintf("-%d", dels)).FontSize(10.5).Font(theme.FontMono).TextColor(tc.Danger).Shrink(0)
			}
			ui.Text(c, filepath.Base(curFile)).FontSize(11).Font(theme.FontMono).TextColor(tc.TextMuted).Grow(1).MinWidth(0).SingleLine()

			if len(changed) > 1 {
				expLbl := fmt.Sprintf("Show %d", len(changed))
				if a.ProposedFixExpanded {
					expLbl = "Hide"
				}
				expBtn := ui.Row(c.Key("rev-expand")).Height(22).Padding(0, 6).Radius(theme.RadiusPillV2).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Shrink(0)
				expBtn.Children(func() {
					ui.Text(c, expLbl).FontSize(10.5).TextColor(tc.TextMuted)
				})
				if expBtn.Hovered() {
					expBtn.Background(tc.Hover)
				}
				if expBtn.Clicked() {
					a.ProposedFixExpanded = !a.ProposedFixExpanded
				}
			}

			// CR-09: Muted action hierarchy — ghost Show/Review, neutral-to-rose Revert, calm emerald Accept All.
			diffBtn := ui.Row(c.Key("rev-diff")).Height(26).Padding(0, 9).Radius(theme.RadiusPillV2).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Shrink(0)
			if diffBtn.Hovered() {
				diffBtn.Background(tc.Hover)
			}
			diffBtn.Children(func() {
				ui.Text(c, "Review Diff").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
			})
			if diffBtn.Clicked() {
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabChanges
			}

			revBtn := ui.Row(c.Key("rev-revert")).Height(26).Padding(0, 10).Radius(theme.RadiusPillV2).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border).Shrink(0)
			revHovered := revBtn.Hovered()
			if revHovered {
				revBtn.Background(tc.DangerBg).BorderColor(tc.Danger.Alpha(0.45))
			}
			revBtn.Children(func() {
				revFg := tc.TextMuted
				if revHovered {
					revFg = tc.Danger
				}
				ui.Text(c, "Revert").FontSize(11).FontWeight(500).TextColor(revFg)
			})
			if revBtn.Clicked() {
				root := a.activeWorkspaceRoot()
				if strings.TrimSpace(root) != "" {
					_ = exec.Command("git", "-C", root, "checkout", "--", curFile).Run()
					go a.Git.Refresh()
				}
			}

			stageBtn := ui.Row(c.Key("rev-accept-all")).Height(28).Padding(0, 12).Radius(theme.RadiusPillV2).AlignItems(ui.Center).Gap(5).
				Cursor(ui.CursorPointer).Background(tc.Ok).Shrink(0)
			if stageBtn.Hovered() {
				stageBtn.Opacity(0.92)
			}
			stageBtn.Children(func() {
				ui.Icon(c, icons.TablerCheck).Width(12).Height(12).TextColor(tc.TextInverse)
				ui.Text(c, "Accept All").FontSize(11).FontWeight(600).TextColor(tc.TextInverse)
			})
			if stageBtn.Clicked() {
				root := a.activeWorkspaceRoot()
				if strings.TrimSpace(root) != "" {
					_ = exec.Command("git", "-C", root, "add", "-A").Run()
					go a.Git.Refresh()
				}
			}
		})

		if a.ProposedFixExpanded {
			visible, hidden := sliceProposedFixFiles(changed, false)
			ui.Column(c.Key("rev-file-list")).Gap(2).Padding(4, 0, 0, 0).
				BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
				for idx, f := range visible {
					i := idx
					fileRow := ui.Row(c.Key(fmt.Sprintf("rev-f-%d", i))).Padding(3, 6).Radius(4).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if fileRow.Hovered() {
						fileRow.Background(tc.Hover)
					}
					fileRow.Children(func() {
						ui.Text(c, f).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted).Grow(1).SingleLine()
					})
					if fileRow.Clicked() {
						a.ReviewFileIdx = i
						a.ShowRightDrawer = true
						a.RightDrawerTab = RightTabChanges
					}
				}
				if hidden > 0 {
					allBtn := ui.Row(c.Key("rev-show-all")).Padding(3, 6).Radius(4).Cursor(ui.CursorPointer)
					allBtn.Children(func() {
						ui.Text(c, fmt.Sprintf("Open Working Tree Split (+%d more files)…", hidden)).
							FontSize(10.5).FontWeight(500).TextColor(tc.Running)
					})
					if allBtn.Clicked() {
						a.ShowRightDrawer = true
						a.RightDrawerTab = RightTabChanges
					}
				}
			})
		}
	})
}
