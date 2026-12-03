package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func keybindingsFile(root string) string {
	return filepath.Join(root, ".forge", "keybindings.json")
}

func loadKeybindingOverrides(root string) map[string]string {
	if strings.TrimSpace(root) == "" {
		return map[string]string{}
	}
	data, err := os.ReadFile(keybindingsFile(root))
	if err != nil {
		return map[string]string{}
	}
	var m map[string]string
	if json.Unmarshal(data, &m) != nil || m == nil {
		return map[string]string{}
	}
	return m
}

func saveKeybindingOverrides(root string, m map[string]string) error {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(keybindingsFile(root)), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(keybindingsFile(root), data, 0o644)
}

func detectKeybindingConflict(overrides map[string]string, targetAction, newKeys string) string {
	norm := strings.ToLower(strings.TrimSpace(newKeys))
	if norm == "" {
		return ""
	}
	for _, sc := range forgeShortcutsCatalog {
		if sc.Action == targetAction {
			continue
		}
		effective := sc.Keys
		if ov, ok := overrides[sc.Action]; ok && ov != "" {
			effective = ov
		}
		if strings.ToLower(strings.TrimSpace(effective)) == norm {
			return sc.Action
		}
	}
	return ""
}

// renderKeybindingRemapper renders an interactive shortcut override editor with
// conflict detection inside Settings → Shortcuts.
func (a *AppUI) renderKeybindingRemapper(c *ui.Context, tc theme.ThemeColors) {
	root := a.activeWorkspaceRoot()
	if a.KeybindingOverrides == nil {
		a.KeybindingOverrides = loadKeybindingOverrides(root)
	}

	ui.Column(c.Key("keybinding-remapper")).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Custom Keybinding Overrides").FontSize(13).FontWeight(600).TextColor(tc.Text).Grow(1)
			resetBtn := ui.Row(c.Key("kb-reset-all")).Height(24).Padding(0, 10).Radius(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
			resetBtn.Children(func() {
				ui.Text(c, "Reset All").FontSize(11).TextColor(tc.TextMuted)
			})
			if resetBtn.Clicked() {
				a.KeybindingOverrides = map[string]string{}
				a.KeybindingConflictMsg = ""
				_ = saveKeybindingOverrides(root, a.KeybindingOverrides)
			}
		})

		if a.KeybindingConflictMsg != "" {
			ui.Row(c).Padding(6, 10).Radius(6).Background(tc.Warning.Alpha(0.14)).Children(func() {
				ui.Text(c, a.KeybindingConflictMsg).FontSize(11).TextColor(tc.Warning)
			})
		}

		for _, sc := range forgeShortcutsCatalog {
			entry := sc
			curKeys := entry.Keys
			if ov, ok := a.KeybindingOverrides[entry.Action]; ok && ov != "" {
				curKeys = ov
			}
			ui.Row(c.Key("kb-row-"+entry.Action)).Padding(6, 10).Gap(10).Radius(7).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
				ui.Text(c, entry.Action).FontSize(12).TextColor(tc.Text).Grow(1)
				if a.KeybindingEditingAction == entry.Action {
					ui.TextInput(c.Key("kb-edit-in"), &a.KeybindingDraftKeys).
						Width(120).Height(26).Padding(0, 8).Radius(5).
						Background(tc.Canvas.Alpha(0.4)).BorderWidth(1).BorderColor(tc.Accent).FontSize(11)
					saveBtn := ui.Row(c.Key("kb-save-btn")).Height(24).Padding(0, 8).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
					saveBtn.Children(func() {
						ui.Text(c, "Save").FontSize(10.5).FontWeight(600).TextColor(tc.Surface)
					})
					if saveBtn.Clicked() {
						if conflict := detectKeybindingConflict(a.KeybindingOverrides, entry.Action, a.KeybindingDraftKeys); conflict != "" {
							a.KeybindingConflictMsg = "Conflict with: " + conflict
						} else {
							a.KeybindingConflictMsg = ""
							a.KeybindingOverrides[entry.Action] = strings.TrimSpace(a.KeybindingDraftKeys)
							_ = saveKeybindingOverrides(root, a.KeybindingOverrides)
							a.KeybindingEditingAction = ""
						}
					}
				} else {
					pill := ui.Row(c.Key("kb-pill-"+entry.Action)).Height(24).Padding(0, 8).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Canvas.Alpha(0.5)).
						BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
					pill.Children(func() {
						ui.Text(c, curKeys).FontSize(11).Font("monospace").TextColor(tc.Accent)
					})
					if pill.Clicked() {
						a.KeybindingEditingAction = entry.Action
						a.KeybindingDraftKeys = curKeys
						a.KeybindingConflictMsg = ""
					}
				}
			})
		}
	})
}
