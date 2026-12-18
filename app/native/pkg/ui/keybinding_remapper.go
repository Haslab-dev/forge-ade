package ui

import (
	"encoding/json"
	"fmt"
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

func isReservedMacShortcut(keys string) bool {
	norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(keys), " ", ""))
	switch norm {
	case "⌘h", "cmd+h", "⌘m", "cmd+m", "⌘q", "cmd+q", "⌘tab", "cmd+tab", "⌘space", "cmd+space", "⌃⌘q", "ctrl+cmd+q":
		return true
	}
	return false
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
// search/filter chips, changed-dot indicators, reserved-key protection, and
// conflict resolution (Replace / Cancel) inside Settings → Shortcuts.
func (a *AppUI) renderKeybindingRemapper(c *ui.Context, tc theme.ThemeColors) {
	root := a.activeWorkspaceRoot()
	if a.KeybindingOverrides == nil {
		a.KeybindingOverrides = loadKeybindingOverrides(root)
	}

	changedCount := 0
	for _, sc := range forgeShortcutsCatalog {
		if ov, ok := a.KeybindingOverrides[sc.Action]; ok && ov != "" && !strings.EqualFold(strings.TrimSpace(ov), strings.TrimSpace(sc.Keys)) {
			changedCount++
		}
	}

	ui.Column(c.Key("keybinding-remapper")).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Custom Keybinding Overrides").FontSize(13).FontWeight(600).TextColor(tc.Text).Grow(1)
			if changedCount > 0 {
				Badge(c, tc, fmt.Sprintf("%d changed", changedCount), tc.Accent)
				resetBtn := ui.Row(c.Key("kb-reset-all")).Height(24).Padding(0, 10).Radius(6).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
				resetBtn.Children(func() {
					ui.Text(c, "Reset All").FontSize(11).TextColor(tc.TextMuted)
				})
				if resetBtn.Clicked() {
					a.KeybindingOverrides = map[string]string{}
					a.KeybindingConflictMsg = ""
					a.KeybindingConflictAction = ""
					_ = saveKeybindingOverrides(root, a.KeybindingOverrides)
				}
			}
		})

		// Filter bar + All / Changed chips (shown for lists > 6 entries)
		if len(forgeShortcutsCatalog) > 6 || a.KeybindingFilterQuery != "" {
			ui.Row(c.Key("kb-filter-row")).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Row(c.Key("kb-filter-box")).Height(28).Radius(7).Padding(0, 8).Gap(6).Grow(1).
					AlignItems(ui.Center).Background(tc.Canvas.Alpha(0.5)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
					ui.TextInputBase(c.Key("kb-filter-in"), &a.KeybindingFilterQuery).
						Placeholder("Filter shortcuts by action or key…").TextColor(tc.Text).Grow(1).FontSize(11.5)
				})
				chipBtn := func(key, label string, active bool, onClick func()) {
					b := ui.Row(c.Key("kb-chip-"+key)).Height(26).Padding(0, 9).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
					if active {
						b.Background(tc.SurfaceRaised).BorderColor(tc.Border)
					} else {
						b.Background(tc.Surface).BorderColor(tc.Border.Alpha(0.6))
					}
					b.Children(func() {
						col := tc.TextMuted
						if active {
							col = tc.Text
						}
						ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(col)
					})
					if b.Clicked() {
						onClick()
					}
				}
				chipBtn("all", "All", a.KeybindingFilterMode != "changed", func() { a.KeybindingFilterMode = "" })
				chipBtn("changed", "Changed", a.KeybindingFilterMode == "changed", func() { a.KeybindingFilterMode = "changed" })
			})
		}

		if a.KeybindingConflictMsg != "" {
			ui.Row(c.Key("kb-conflict-banner")).Padding(7, 10).Gap(8).Radius(7).AlignItems(ui.Center).
				Background(tc.Warning.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.35)).Children(func() {
				ui.Text(c, a.KeybindingConflictMsg).FontSize(11).TextColor(tc.Warning).Grow(1)
				if a.KeybindingConflictAction != "" && a.KeybindingEditingAction != "" {
					repBtn := ui.Row(c.Key("kb-conflict-replace")).Height(22).Padding(0, 8).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Warning)
					repBtn.Children(func() {
						ui.Text(c, "Replace").FontSize(10.5).FontWeight(600).TextColor(tc.Canvas)
					})
					if repBtn.Clicked() {
						delete(a.KeybindingOverrides, a.KeybindingConflictAction)
						a.KeybindingOverrides[a.KeybindingEditingAction] = strings.TrimSpace(a.KeybindingDraftKeys)
						_ = saveKeybindingOverrides(root, a.KeybindingOverrides)
						a.KeybindingEditingAction = ""
						a.KeybindingConflictMsg = ""
						a.KeybindingConflictAction = ""
					}
				}
				cancelC := ui.Row(c.Key("kb-conflict-cancel")).Height(22).Padding(0, 7).Radius(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
				cancelC.Children(func() { ui.Text(c, "Dismiss").FontSize(10.5).TextColor(tc.TextMuted) })
				if cancelC.Clicked() {
					a.KeybindingConflictMsg = ""
					a.KeybindingConflictAction = ""
				}
			})
		}

		fq := strings.ToLower(strings.TrimSpace(a.KeybindingFilterQuery))
		shown := 0
		for _, sc := range forgeShortcutsCatalog {
			entry := sc
			curKeys := entry.Keys
			isChanged := false
			if ov, ok := a.KeybindingOverrides[entry.Action]; ok && ov != "" {
				curKeys = ov
				isChanged = !strings.EqualFold(strings.TrimSpace(ov), strings.TrimSpace(entry.Keys))
			}
			if a.KeybindingFilterMode == "changed" && !isChanged {
				continue
			}
			if fq != "" {
				hay := strings.ToLower(entry.Action + " " + curKeys + " " + entry.Keys)
				if !strings.Contains(hay, fq) {
					continue
				}
			}
			shown++
			ui.Row(c.Key("kb-row-"+entry.Action)).Padding(6, 10).Gap(8).Radius(7).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, entry.Action).FontSize(12).TextColor(tc.Text).SingleLine()
					if isChanged {
						ui.Box(c).Size(6, 6).Radius(3).Background(tc.Accent)
					}
				})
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
						draft := strings.TrimSpace(a.KeybindingDraftKeys)
						if isReservedMacShortcut(draft) {
							a.KeybindingConflictMsg = draft + " is reserved by macOS"
							a.KeybindingConflictAction = ""
						} else if conflict := detectKeybindingConflict(a.KeybindingOverrides, entry.Action, draft); conflict != "" {
							a.KeybindingConflictMsg = draft + " is already bound to: " + conflict
							a.KeybindingConflictAction = conflict
						} else {
							a.KeybindingConflictMsg = ""
							a.KeybindingConflictAction = ""
							a.KeybindingOverrides[entry.Action] = draft
							_ = saveKeybindingOverrides(root, a.KeybindingOverrides)
							a.KeybindingEditingAction = ""
						}
					}
					cancelBtn := ui.Row(c.Key("kb-cancel-btn")).Height(24).Padding(0, 7).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
					cancelBtn.Children(func() {
						ui.Text(c, "Cancel").FontSize(10.5).TextColor(tc.TextMuted)
					})
					if cancelBtn.Clicked() {
						a.KeybindingEditingAction = ""
						a.KeybindingConflictMsg = ""
						a.KeybindingConflictAction = ""
					}
				} else {
					if isChanged {
						rst := ui.Row(c.Key("kb-rst-"+entry.Action)).Height(22).Padding(0, 6).Radius(5).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Reset to " + entry.Keys)
						if rst.Hovered() {
							rst.Background(tc.Text.Alpha(0.06))
						}
						rst.Children(func() {
							ui.Text(c, "↺").FontSize(11).TextColor(tc.TextMuted)
						})
						if rst.Clicked() {
							delete(a.KeybindingOverrides, entry.Action)
							_ = saveKeybindingOverrides(root, a.KeybindingOverrides)
						}
					}
					pill := ui.Row(c.Key("kb-pill-"+entry.Action)).Height(24).Padding(0, 9).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Canvas.Alpha(0.6)).
						BorderWidth(1).BorderColor(tc.Border.Alpha(0.85)).Tooltip("Click to edit shortcut")
					if pill.Hovered() {
						pill.BorderColor(tc.Accent.Alpha(0.6))
					}
					pill.Children(func() {
						ui.Text(c, curKeys).FontSize(11).Font("monospace").TextColor(tc.Accent)
					})
					if pill.Clicked() {
						a.KeybindingEditingAction = entry.Action
						a.KeybindingDraftKeys = curKeys
						a.KeybindingConflictMsg = ""
						a.KeybindingConflictAction = ""
					}
				}
			})
		}
		if shown == 0 {
			ui.Text(c, "No shortcuts match the current filter.").FontSize(11.5).TextColor(tc.TextMuted).Padding(6, 4)
		}
	})
}
