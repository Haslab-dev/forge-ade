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

// renderMultiFileReviewBar renders a compact Cursor/Zed-style review bar
// when the workspace has modified files, allowing Prev/Next file navigation,
// opening diff, staging all, or reverting the selected file.
func (a *AppUI) renderMultiFileReviewBar(c *ui.Context, tc theme.ThemeColors) {
	if a.Git == nil || a.Workspace == nil || strings.TrimSpace(a.Workspace.RootDir) == "" {
		return
	}
	snap := a.Git.Snapshot()
	var changed []string
	for _, f := range snap.Unstaged {
		if f.Path != "" {
			changed = append(changed, f.Path)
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

	ui.Row(c.Key("multi-review-bar")).Height(32).Padding(0, 10).Gap(6).AlignItems(ui.Center).
		Radius(9).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75)).Children(func() {
		ui.Icon(c, icons.TablerGitBranch).Width(12).Height(12).TextColor(tc.Accent).Shrink(0)
		ui.Text(c, fmt.Sprintf("Review %d/%d:", a.ReviewFileIdx+1, len(changed))).
			FontSize(11).FontWeight(600).TextColor(tc.TextMuted).Shrink(0)
		ui.Text(c, filepath.Base(curFile)).FontSize(11.5).Font("monospace").FontWeight(600).TextColor(tc.Text).Grow(1).MinWidth(0).SingleLine()

		prevBtn := ui.Row(c.Key("rev-prev")).Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Shrink(0)
		prevBtn.Children(func() {
			ui.Icon(c, icons.TablerChevronLeft).Width(12).Height(12).TextColor(tc.TextMuted)
		})
		if prevBtn.Clicked() {
			a.ReviewFileIdx = (a.ReviewFileIdx - 1 + len(changed)) % len(changed)
		}

		nextBtn := ui.Row(c.Key("rev-next")).Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Shrink(0)
		nextBtn.Children(func() {
			ui.Icon(c, icons.TablerChevronRight).Width(12).Height(12).TextColor(tc.TextMuted)
		})
		if nextBtn.Clicked() {
			a.ReviewFileIdx = (a.ReviewFileIdx + 1) % len(changed)
		}

		diffBtn := ui.Row(c.Key("rev-diff")).Height(22).Padding(0, 8).Radius(5).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border).Shrink(0)
		diffBtn.Children(func() {
			ui.Text(c, "Diff").FontSize(10.5).FontWeight(500).TextColor(tc.Text)
		})
		if diffBtn.Clicked() {
			a.ShowRightDrawer = true
			a.RightDrawerTab = RightTabChanges
		}

		revBtn := ui.Row(c.Key("rev-revert")).Height(22).Padding(0, 8).Radius(5).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Background(tc.Error.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.35)).Shrink(0)
		revBtn.Children(func() {
			ui.Text(c, "Revert").FontSize(10.5).FontWeight(600).TextColor(tc.Error)
		})
		if revBtn.Clicked() {
			root := a.activeWorkspaceRoot()
			if strings.TrimSpace(root) != "" {
				_ = exec.Command("git", "-C", root, "checkout", "--", curFile).Run()
				go a.Git.Refresh()
			}
		}

		stageBtn := ui.Row(c.Key("rev-accept-all")).Height(22).Padding(0, 8).Radius(5).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Background(tc.Success.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Success.Alpha(0.4)).Shrink(0)
		stageBtn.Children(func() {
			ui.Text(c, "Accept All").FontSize(10.5).FontWeight(600).TextColor(tc.Success)
		})
		if stageBtn.Clicked() {
			root := a.activeWorkspaceRoot()
			if strings.TrimSpace(root) != "" {
				_ = exec.Command("git", "-C", root, "add", "-A").Run()
				go a.Git.Refresh()
			}
		}
	})
}
