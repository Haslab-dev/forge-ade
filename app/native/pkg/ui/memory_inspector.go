package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// ProjectMemoryItem represents a pinned or learned architectural note for a workspace.
type ProjectMemoryItem struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	Pinned    bool      `json:"pinned"`
	CreatedAt time.Time `json:"createdAt"`
}

func projectMemoryFile(root string) string {
	return filepath.Join(root, ".forge", "memory.json")
}

func loadProjectMemories(root string) []ProjectMemoryItem {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	data, err := os.ReadFile(projectMemoryFile(root))
	if err != nil {
		return nil
	}
	var items []ProjectMemoryItem
	if json.Unmarshal(data, &items) != nil {
		return nil
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Pinned != items[j].Pinned {
			return items[i].Pinned
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items
}

func saveProjectMemories(root string, items []ProjectMemoryItem) error {
	if strings.TrimSpace(root) == "" {
		return fmt.Errorf("workspace root is empty")
	}
	if err := os.MkdirAll(filepath.Dir(projectMemoryFile(root)), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(projectMemoryFile(root), data, 0o644)
}

// renderProjectMemoryInspector renders the interactive project memory list & pinning UI.
func (a *AppUI) renderProjectMemoryInspector(c *ui.Context, tc theme.ThemeColors) {
	root := a.activeWorkspaceRoot()
	if !a.ProjectMemoryLoaded || a.ProjectMemoryRoot != root {
		a.ProjectMemoryRoot = root
		a.ProjectMemories = loadProjectMemories(root)
		a.ProjectMemoryLoaded = true
	}

	ui.Column(c.Key("project-memory-inspector")).Gap(10).Children(func() {
		ui.Text(c, "Project Memory & Pinned Rules").FontSize(13).FontWeight(600).TextColor(tc.Text)
		ui.Text(c, "Pin architectural facts and conventions in .forge/memory.json so sessions stay consistent.").
			FontSize(11.5).TextColor(tc.TextMuted)

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("mem-draft-in"), &a.ProjectMemoryDraft).
				Placeholder("Add project memory (e.g. Always use semantic tc.* tokens)").Grow(1).Height(32).
				Padding(0, 10).Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)
			addBtn := ui.Row(c.Key("mem-add-btn")).Height(32).Padding(0, 12).Radius(8).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
			addBtn.Children(func() {
				ui.Text(c, "Add Memory").FontSize(11.5).FontWeight(600).TextColor(tc.Surface)
			})
			if addBtn.Clicked() && strings.TrimSpace(a.ProjectMemoryDraft) != "" {
				item := ProjectMemoryItem{
					ID:        fmt.Sprintf("mem-%d", time.Now().UnixNano()),
					Text:      strings.TrimSpace(a.ProjectMemoryDraft),
					Pinned:    true,
					CreatedAt: time.Now(),
				}
				a.ProjectMemories = append([]ProjectMemoryItem{item}, a.ProjectMemories...)
				_ = saveProjectMemories(root, a.ProjectMemories)
				a.ProjectMemoryDraft = ""
			}
		})

		if len(a.ProjectMemories) == 0 {
			ui.Text(c, "No project memories saved yet.").FontSize(11.5).TextColor(tc.TextMuted)
			return
		}

		ui.Column(c).Gap(6).Children(func() {
			for i, item := range a.ProjectMemories {
				idx := i
				it := item
				row := ui.Row(c.Key("mem-row-"+it.ID)).Padding(8, 12).Gap(8).AlignItems(ui.Center).
					Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
				row.Children(func() {
					pinColor := tc.IconMuted
					if it.Pinned {
						pinColor = tc.Accent
					}
					pinBtn := ui.Row(c.Key("mem-pin-"+it.ID)).Size(24, 24).Radius(6).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					pinBtn.Children(func() {
						ui.Icon(c, icons.TablerPin).Width(13).Height(13).TextColor(pinColor)
					})
					if pinBtn.Clicked() {
						a.ProjectMemories[idx].Pinned = !a.ProjectMemories[idx].Pinned
						_ = saveProjectMemories(root, a.ProjectMemories)
					}

					ui.Text(c, it.Text).FontSize(12).TextColor(tc.Text).Grow(1)

					delBtn := ui.Row(c.Key("mem-del-"+it.ID)).Size(24, 24).Radius(6).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					delBtn.Children(func() {
						ui.Icon(c, icons.TablerTrash).Width(13).Height(13).TextColor(tc.TextMuted)
					})
					if delBtn.Clicked() {
						a.ProjectMemories = append(a.ProjectMemories[:idx], a.ProjectMemories[idx+1:]...)
						_ = saveProjectMemories(root, a.ProjectMemories)
					}
				})
			}
		})
	})
}
