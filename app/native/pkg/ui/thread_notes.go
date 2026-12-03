package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// OpenThreadNotesModal opens the per-session thread notes manager.
func (a *AppUI) OpenThreadNotesModal() {
	a.NoteDraftTitle = ""
	a.NoteDraftBody = ""
	a.ShowThreadNotesModal = true
}

func (a *AppUI) renderThreadNotesModal(c *ui.Context) {
	if !a.ShowThreadNotesModal {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowThreadNotesModal = false
		return
	}
	as := a.Agent
	if as == nil {
		return
	}
	notes := as.SessionNotes()

	a.modal(c, &a.ShowThreadNotesModal, func() {
		card := ui.Column(c.Key("notes-modal-card")).Width(560).MaxHeight(520).
			Radius(14).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Clip()
		card.Children(func() {
			// Header
			ui.Row(c).Padding(14, 18).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				ui.Icon(c, icons.TablerBookmark).Width(15).Height(15).TextColor(tc.Accent)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "Thread Notes").FontSize(14).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, "Save context for this thread and reference it with @note in the composer").FontSize(11.5).TextColor(tc.TextMuted)
				})
				closeBtn := ui.Row(c.Key("notes-close")).Size(28, 28).Radius(7).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(14).Height(14).TextColor(tc.TextMuted)
				})
				if closeBtn.Clicked() {
					a.ShowThreadNotesModal = false
				}
			})

			// Add note form
			ui.Column(c).Padding(12, 18).Gap(8).Background(tc.Canvas.Alpha(0.35)).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
				ui.TextInput(c.Key("note-title-input"), &a.NoteDraftTitle).
					Placeholder("Note title (e.g. API contract, Rollback plan)").Height(30).Padding(0, 10).
					Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)
				ui.TextAreaBase(c.Key("note-body-input"), &a.NoteDraftBody).Lines(2, 4).
					Placeholder("Write persistent notes for this thread...").Padding(8, 10).
					Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)
				ui.Row(c).Justify(ui.End).Children(func() {
					addBtn := ui.Row(c.Key("note-add-btn")).Height(28).Padding(0, 12).Gap(5).
						Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
					addBtn.Children(func() {
						ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.Surface)
						ui.Text(c, "Save Note").FontSize(11.5).FontWeight(600).TextColor(tc.Surface)
					})
					if addBtn.Clicked() {
						if strings.TrimSpace(a.NoteDraftBody) != "" || strings.TrimSpace(a.NoteDraftTitle) != "" {
							if _, ok := as.AddSessionNote(a.NoteDraftTitle, a.NoteDraftBody); ok {
								a.NoteDraftTitle = ""
								a.NoteDraftBody = ""
							}
						}
					}
				})
			})

			// Notes list
			ui.Scroll(c.Key("notes-scroll")).Grow(1).Padding(12, 18).Children(func() {
				if len(notes) == 0 {
					ui.Column(c).Padding(24, 0).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "No thread notes yet").FontSize(12.5).FontWeight(500).TextColor(tc.Text)
						ui.Text(c, "Add a note above, then mention @note in any prompt.").FontSize(11.5).TextColor(tc.TextMuted)
					})
					return
				}
				ui.Column(c).Gap(8).Children(func() {
					for _, note := range notes {
						a.renderThreadNoteCard(c, tc, as, note)
					}
				})
			})
		})
	})
}

func (a *AppUI) renderThreadNoteCard(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState, note agent.ThreadNote) {
	slug := agent.NoteSlug(note.Title)
	mention := "@note"
	if slug != "" {
		mention = "@note:" + slug
	}
	card := ui.Column(c.Key("note-card-"+note.ID)).Padding(10, 12).Gap(6).
		Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75))
	card.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, note.Title).FontSize(12.5).FontWeight(600).TextColor(tc.Text).Grow(1)
			insertBtn := ui.Row(c.Key("note-insert-"+note.ID)).Height(22).Padding(0, 8).Radius(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent.Alpha(0.12))
			insertBtn.Children(func() {
				ui.Text(c, fmt.Sprintf("Insert %s", mention)).FontSize(10.5).FontWeight(600).TextColor(tc.Accent)
			})
			if insertBtn.Clicked() {
				if as.InputText != "" && !strings.HasSuffix(as.InputText, " ") {
					as.InputText += " "
				}
				as.InputText += mention + " "
				a.setComposerExpanded(true)
				a.ShowThreadNotesModal = false
			}
			delBtn := ui.Row(c.Key("note-del-"+note.ID)).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			delBtn.Children(func() {
				ui.Icon(c, icons.TablerTrash).Width(12).Height(12).TextColor(tc.TextMuted)
			})
			if delBtn.Clicked() {
				as.DeleteSessionNote(note.ID)
			}
		})
		if note.Body != "" {
			ui.Text(c, note.Body).FontSize(11.5).TextColor(tc.TextMuted)
		}
	})
}
