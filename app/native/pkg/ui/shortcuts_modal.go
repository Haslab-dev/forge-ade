package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

type shortcutEntry struct {
	Category string
	Keys     string
	Action   string
}

var forgeShortcutsCatalog = []shortcutEntry{
	{"General", "⌘K / ⌘P", "Quick Open & Command Palette"},
	{"General", "⇧⌘P", "Open Commands Mode"},
	{"General", "⌘,", "Open Settings"},
	{"General", "⌘/", "Open Keyboard Shortcuts"},
	{"General", "⌘B", "Toggle Left Sidebar"},
	{"General", "⌘J", "Toggle Right Drawer"},
	{"General", "⌘`", "Toggle Bottom Terminal"},
	{"Navigation", "⌘1 / ⌘2", "Switch Mode: Agent / Studio"},
	{"Composer", "⌘N", "New Task Session"},
	{"Composer", "⌘M", "Open Model & Provider Palette"},
	{"Composer", "⌥S", "Stash Prompt / Terminal Snippets"},
	{"Composer", "Enter / ⇧Enter", "Send Message / New Line"},
	{"Agent", "⌘Y", "Approve Pending Tool Permission"},
	{"Editor", "⌘S", "Save Active File"},
	{"Editor", "⇧⌘F", "Project-Wide Search & Replace"},
	{"Editor", "⌘I", "Inline AI Edit"},
	{"View", "⌘+ / ⌘- / ⌘0", "Zoom In / Out / Reset UI Scale"},
}

// OpenShortcutsModal opens the searchable keyboard shortcuts reference overlay.
func (a *AppUI) OpenShortcutsModal() {
	a.ShortcutsSearchQuery = ""
	a.ShowShortcutsModal = true
}

func (a *AppUI) renderShortcutsModal(c *ui.Context) {
	if !a.ShowShortcutsModal {
		return
	}
	tc := a.ThemeMgr.Colors()

	a.renderKitModal(c, &a.ShowShortcutsModal, KitModalOpts{
		Key:       "shortcuts-modal-card",
		Title:     "Keyboard Shortcuts",
		Subtitle:  "Search global navigation, editor, agent, and studio hotkeys",
		Icon:      icons.TablerKeyboard,
		Width:     560,
		MaxHeight: 540,
	}, func() {
		ui.Column(c).Padding(12, 16).Gap(10).Children(func() {
			KitInputBox(c, tc, "shortcuts-search-box", false, func() {
				ui.Icon(c, icons.TablerSearch).Width(14).Height(14).TextColor(tc.IconMuted)
				in := ui.TextInputBase(c.Key("shortcuts-search"), &a.ShortcutsSearchQuery).
					Placeholder("Filter keyboard shortcuts...").Grow(1).FontSize(13)
				in.AutoFocus()
			})

			q := strings.ToLower(strings.TrimSpace(a.ShortcutsSearchQuery))
			matches := 0
			lastCat := ""
			ui.Column(c).Gap(6).Children(func() {
				for _, sc := range forgeShortcutsCatalog {
					if q != "" && !strings.Contains(strings.ToLower(sc.Action), q) &&
						!strings.Contains(strings.ToLower(sc.Keys), q) &&
						!strings.Contains(strings.ToLower(sc.Category), q) {
						continue
					}
					matches++
					if sc.Category != lastCat {
						lastCat = sc.Category
						ui.Text(c, strings.ToUpper(sc.Category)).FontSize(10).FontWeight(700).
							LetterSpacing(0.6).TextColor(tc.TextMuted).Padding(6, 2, 2, 2)
					}
					ui.Row(c.Key("sc-"+sc.Action)).Padding(7, 10).Gap(10).Radius(theme.RadiusMd).AlignItems(ui.Center).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
						ui.Text(c, sc.Action).FontSize(12).TextColor(tc.Text).Grow(1)
						ui.Row(c).Padding(3, 8).Radius(theme.RadiusSm).Background(tc.PaneSubtle).
							BorderWidth(1).BorderColor(tc.Border).Children(func() {
							ui.Text(c, sc.Keys).FontSize(11).Font(theme.FontMono).FontWeight(600).TextColor(tc.Accent)
						})
					})
				}
				if matches == 0 {
					KitEmptyState(c, tc, icons.TablerSearch, "No matching shortcuts", "Try searching by key (e.g. ⌘K) or action name.")
				}
			})
		})
	})
}
