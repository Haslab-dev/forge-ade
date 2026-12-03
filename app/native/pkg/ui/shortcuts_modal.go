package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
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
	{"Navigation", "⌘1 / ⌘2 / ⌘3", "Switch Mode: Agent / Editor / Studio"},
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
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowShortcutsModal = false
		return
	}

	a.modal(c, &a.ShowShortcutsModal, func() {
		card := ui.Column(c.Key("shortcuts-modal-card")).Width(560).MaxHeight(520).
			Radius(14).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Clip()
		card.Children(func() {
			ui.Row(c).Padding(12, 16).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				ui.Icon(c, icons.TablerSearch).Width(14).Height(14).TextColor(tc.TextMuted)
				in := ui.TextInput(c.Key("shortcuts-search"), &a.ShortcutsSearchQuery).
					Placeholder("Filter keyboard shortcuts...").Grow(1).FontSize(13)
				in.AutoFocus()
				closeBtn := ui.Row(c.Key("shortcuts-close")).Size(26, 26).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(13).Height(13).TextColor(tc.TextMuted)
				})
				if closeBtn.Clicked() {
					a.ShowShortcutsModal = false
				}
			})

			q := strings.ToLower(strings.TrimSpace(a.ShortcutsSearchQuery))
			ui.Scroll(c.Key("shortcuts-scroll")).Grow(1).Padding(12, 16).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					lastCat := ""
					for _, sc := range forgeShortcutsCatalog {
						if q != "" && !strings.Contains(strings.ToLower(sc.Action), q) &&
							!strings.Contains(strings.ToLower(sc.Keys), q) &&
							!strings.Contains(strings.ToLower(sc.Category), q) {
							continue
						}
						if sc.Category != lastCat {
							lastCat = sc.Category
							ui.Text(c, strings.ToUpper(sc.Category)).FontSize(10).FontWeight(700).
								LetterSpacing(0.6).TextColor(tc.TextMuted).Padding(6, 2, 2, 2)
						}
						ui.Row(c.Key("sc-"+sc.Action)).Padding(7, 10).Gap(10).Radius(8).AlignItems(ui.Center).
							Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.55)).Children(func() {
							ui.Text(c, sc.Action).FontSize(12).TextColor(tc.Text).Grow(1)
							ui.Row(c).Padding(3, 8).Radius(5).Background(tc.Canvas.Alpha(0.6)).
								BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
								ui.Text(c, sc.Keys).FontSize(11).Font("monospace").FontWeight(600).TextColor(tc.Accent)
							})
						})
					}
				})
			})
		})
	})
}
