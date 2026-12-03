package ui

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

type chatDiffStatCache struct {
	root        string
	additions   int
	deletions   int
	files       int
	lastRefresh time.Time
	wasStream   bool
}

func (a *AppUI) refreshChatDiffStatDebounced(root string, streaming bool) (add, del, files int) {
	if strings.TrimSpace(root) == "" {
		return 0, 0, 0
	}
	c := &a.ChatDiffCache
	// Never re-run git diff while actively streaming; refresh on turn end or every 4s when idle.
	turnJustEnded := c.wasStream && !streaming
	c.wasStream = streaming
	if c.root == root && !turnJustEnded && (streaming || time.Since(c.lastRefresh) < 4*time.Second) {
		return c.additions, c.deletions, c.files
	}
	c.root = root
	c.lastRefresh = time.Now()

	out, err := exec.Command("git", "-C", root, "diff", "--numstat", "HEAD").Output()
	if err != nil {
		return c.additions, c.deletions, c.files
	}
	var aSum, dSum, fCount int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		fCount++
		if n, err := strconv.Atoi(parts[0]); err == nil {
			aSum += n
		}
		if n, err := strconv.Atoi(parts[1]); err == nil {
			dSum += n
		}
	}
	c.additions = aSum
	c.deletions = dSum
	c.files = fCount
	return aSum, dSum, fCount
}

// renderChatChangesChip renders a debounced "+N -M · K files" pill that opens
// the Right Drawer's Git Changes tab on click.
func (a *AppUI) renderChatChangesChip(c *ui.Context, tc theme.ThemeColors, streaming bool) {
	root := a.activeWorkspaceRoot()
	add, del, files := a.refreshChatDiffStatDebounced(root, streaming)
	if files == 0 && add == 0 && del == 0 {
		return
	}
	chip := ui.Row(c.Key("chat-changes-chip")).Height(24).Padding(0, 8).Gap(5).Radius(6).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.65))
	chip.Tooltip("View workspace changes in Right Drawer")
	chip.Children(func() {
		ui.Icon(c, icons.TablerGitBranch).Width(11).Height(11).TextColor(tc.TextMuted)
		if add > 0 {
			ui.Text(c, fmt.Sprintf("+%d", add)).FontSize(11).FontWeight(600).TextColor(tc.Success)
		}
		if del > 0 {
			ui.Text(c, fmt.Sprintf("-%d", del)).FontSize(11).FontWeight(600).TextColor(tc.Error)
		}
		ui.Text(c, fmt.Sprintf("· %d", files)).FontSize(11).TextColor(tc.TextMuted)
	})
	if chip.Hovered() {
		chip.Background(tc.Text.Alpha(0.05))
	}
	if chip.Clicked() {
		a.ShowRightDrawer = true
		a.RightDrawerTab = RightTabChanges
	}
}
