package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

var noteColorOrder = []string{"", "accent", "info", "success", "warning", "error"}

// OpenThreadNotesModal opens the global notes manager.
func (a *AppUI) OpenThreadNotesModal() {
	a.NoteDraftTitle = ""
	a.NoteDraftBody = ""
	a.NoteDraftColor = ""
	a.NoteDraftPinned = false
	a.NoteSearchQuery = ""
	a.NoteComposerOpen = false
	a.NoteExpandedID = ""
	a.NoteCopiedID = ""
	a.ShowThreadNotesModal = true
}

func (a *AppUI) openExpandedNote(note agent.ThreadNote) {
	a.NoteExpandedID = note.ID
	a.NoteEditTitle = note.Title
	a.NoteEditBody = note.Body
	a.NoteEditColor = note.Color
	a.NoteEditPinned = note.Pinned
	a.NoteCopiedID = ""
	if strings.TrimSpace(note.Body) != "" {
		a.NoteDetailMode = "preview"
	} else {
		a.NoteDetailMode = "edit"
	}
}

// noteMarkdownOptions returns cached Markdown options with zero-animation
// reveal and semantic theme tokens for selectable note previews.
func (a *AppUI) noteMarkdownOptions() *markdown.Options {
	if a.ThemeMgr != nil {
		a.NoteMdOpts.Theme = a.ThemeMgr.MarkdownTheme()
	}
	if a.NoteMdOpts.Reveal == nil {
		a.NoteMdOpts.Reveal = &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1}
	}
	return &a.NoteMdOpts
}

// renderSelectableNotePreview renders note content as selectable, copyable Markdown.
func (a *AppUI) renderSelectableNotePreview(c *ui.Context, tc theme.ThemeColors, key string, text string) {
	box := ui.Box(c.Key(key)).FillWidth().Selectable().ContextMenu(func(m *ui.Menu) {
		m.EditItems()
	})
	box.Children(func() {
		markdown.View(c, text, a.noteMarkdownOptions())
	})
	_ = tc
}

func noteColorTokens(tc theme.ThemeColors, color string) (bg, border, dot ui.Color) {
	switch color {
	case "accent":
		return tc.Accent.Alpha(0.10), tc.Accent.Alpha(0.45), tc.Accent
	case "info":
		return tc.Info.Alpha(0.10), tc.Info.Alpha(0.45), tc.Info
	case "success":
		return tc.Success.Alpha(0.10), tc.Success.Alpha(0.45), tc.Success
	case "warning":
		return tc.Warning.Alpha(0.11), tc.Warning.Alpha(0.50), tc.Warning
	case "error":
		return tc.Error.Alpha(0.10), tc.Error.Alpha(0.45), tc.Error
	default:
		return tc.Surface, tc.Border.Alpha(0.75), tc.TextMuted.Alpha(0.5)
	}
}

func nextNoteColor(current string) string {
	for i, c := range noteColorOrder {
		if c == current {
			return noteColorOrder[(i+1)%len(noteColorOrder)]
		}
	}
	return "accent"
}

func noteCopyText(note agent.ThreadNote) string {
	if strings.TrimSpace(note.Body) == "" {
		return note.Title
	}
	if strings.TrimSpace(note.Title) == "" {
		return note.Body
	}
	return note.Title + "\n\n" + note.Body
}

func (a *AppUI) renderThreadNotesModal(c *ui.Context) {
	if !a.ShowThreadNotesModal {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		if a.NoteExpandedID != "" {
			a.NoteExpandedID = ""
			return
		}
		if a.NoteComposerOpen {
			a.NoteComposerOpen = false
			return
		}
		a.ShowThreadNotesModal = false
		return
	}
	as := a.Agent
	if as == nil {
		return
	}
	notes := as.SessionNotes()

	a.modal(c, &a.ShowThreadNotesModal, func() {
		card := ui.Column(c.Key("notes-modal-card")).Width(680).MaxHeight(580).
			Radius(14).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Clip()
		card.Children(func() {
			// Header
			ui.Row(c).Padding(12, 18).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				ui.Icon(c, icons.TablerBookmark).Width(15).Height(15).TextColor(tc.Accent)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "Notes").FontSize(14).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, "Global Keep-style notes across all projects — pin, highlight, copy/paste, or @note").FontSize(11.5).TextColor(tc.TextMuted)
				})
				closeBtn := ui.Row(c.Key("notes-close")).Size(28, 28).Radius(7).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(14).Height(14).TextColor(tc.TextMuted)
				})
				if closeBtn.Clicked() {
					a.NoteExpandedID = ""
					a.ShowThreadNotesModal = false
				}
			})

			// Expanded detail view if a note is selected
			if a.NoteExpandedID != "" {
				var target *agent.ThreadNote
				for i := range notes {
					if notes[i].ID == a.NoteExpandedID {
						target = &notes[i]
						break
					}
				}
				if target == nil {
					a.NoteExpandedID = ""
				} else {
					a.renderExpandedNoteView(c, tc, as, *target)
					return
				}
			}

			// Search & Paste bar
			ui.Row(c).Padding(10, 18).Gap(8).AlignItems(ui.Center).Background(tc.Canvas.Alpha(0.28)).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.45)).Children(func() {
				ui.Row(c).Grow(1).Height(30).Padding(0, 10).Gap(7).AlignItems(ui.Center).
					Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8)).Children(func() {
					ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.TextMuted)
					ui.TextInputBase(c.Key("notes-search-input"), &a.NoteSearchQuery).
						Placeholder("Search notes by title or content...").Grow(1).FontSize(12)
				})
				pasteNewBtn := ui.Row(c.Key("notes-paste-new")).Height(30).Padding(0, 10).Gap(5).
					Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.85))
				pasteNewBtn.Children(func() {
					ui.Icon(c, icons.TablerCopy).Width(12).Height(12).TextColor(tc.TextMuted)
					ui.Text(c, "Paste Note").FontSize(11.5).FontWeight(500).TextColor(tc.Text)
				})
				if pasteNewBtn.Clicked() {
					if clip := strings.TrimSpace(mygo.Clipboard.ReadText()); clip != "" {
						a.NoteDraftBody = clip
						a.NoteComposerOpen = true
					}
				}
			})

			// Keep-style collapsible "Take a note..." composer
			a.renderKeepNoteComposer(c, tc, as)

			// Filtered Notes list (Pinned + Others)
			query := strings.ToLower(strings.TrimSpace(a.NoteSearchQuery))
			var pinned, others []agent.ThreadNote
			for _, n := range notes {
				if query != "" &&
					!strings.Contains(strings.ToLower(n.Title), query) &&
					!strings.Contains(strings.ToLower(n.Body), query) {
					continue
				}
				if n.Pinned {
					pinned = append(pinned, n)
				} else {
					others = append(others, n)
				}
			}

			ui.Scroll(c.Key("notes-scroll")).Grow(1).Padding(12, 18).Children(func() {
				if len(pinned) == 0 && len(others) == 0 {
					ui.Column(c).Padding(28, 0).Gap(4).AlignItems(ui.Center).Children(func() {
						if query != "" {
							ui.Text(c, "No matching notes").FontSize(12.5).FontWeight(500).TextColor(tc.Text)
							ui.Text(c, "Try another search keyword.").FontSize(11.5).TextColor(tc.TextMuted)
						} else {
							ui.Text(c, "No notes yet").FontSize(12.5).FontWeight(500).TextColor(tc.Text)
							ui.Text(c, "Click \"Take a note...\" above or paste from clipboard.").FontSize(11.5).TextColor(tc.TextMuted)
						}
					})
					return
				}
				ui.Column(c).Gap(10).Children(func() {
					if len(pinned) > 0 {
						ui.Text(c, "PINNED").FontSize(10).FontWeight(700).TextColor(tc.TextMuted)
						for _, note := range pinned {
							a.renderThreadNoteCard(c, tc, as, note)
						}
					}
					if len(others) > 0 {
						if len(pinned) > 0 {
							ui.Text(c, "OTHERS").FontSize(10).FontWeight(700).TextColor(tc.TextMuted)
						}
						for _, note := range others {
							a.renderThreadNoteCard(c, tc, as, note)
						}
					}
				})
			})
		})
	})
}

func (a *AppUI) renderKeepNoteComposer(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState) {
	if !a.NoteComposerOpen {
		ui.Column(c).Padding(10, 18).Gap(8).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.45)).Children(func() {
			pill := ui.Row(c.Key("notes-take-pill")).Height(36).Padding(0, 12).Gap(8).AlignItems(ui.Center).
				Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.85)).
				Cursor(ui.CursorPointer)
			pill.Children(func() {
				ui.Text(c, "Take a note...").FontSize(12).TextColor(tc.TextMuted).Grow(1)
				ui.Icon(c, icons.TablerPlus).Width(13).Height(13).TextColor(tc.Accent)
			})
			if pill.Clicked() {
				a.NoteComposerOpen = true
			}
			// Shared project note presets (Brief / Setup / Memory)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Project presets:").FontSize(10.5).TextColor(tc.TextMuted)
				presets := []struct {
					label string
					title string
					body  string
					color string
				}{
					{"Brief", "Project Brief", "Goals, constraints, and scope for all agents in this project.", "accent"},
					{"Setup", "Project Setup", "Build, run, and test commands verified for this workspace.", "info"},
					{"Memory", "Shared Memory", "Key architectural decisions and discoveries.", "success"},
				}
				for _, p := range presets {
					pr := p
					btn := ui.Row(c.Key("note-preset-"+pr.label)).Height(22).Padding(0, 8).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
					if btn.Hovered() {
						btn.Background(tc.Text.Alpha(0.06))
					}
					btn.Children(func() {
						ui.Text(c, "+ "+pr.label).FontSize(10.5).FontWeight(500).TextColor(tc.Text)
					})
					if btn.Clicked() {
						a.NoteDraftTitle = pr.title
						a.NoteDraftBody = pr.body
						a.NoteDraftColor = pr.color
						a.NoteDraftPinned = true
						a.NoteComposerOpen = true
					}
				}
			})
		})
		return
	}

	bg, border, _ := noteColorTokens(tc, a.NoteDraftColor)
	ui.Column(c).Padding(12, 18).Background(tc.Canvas.Alpha(0.25)).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
		box := ui.Column(c).Padding(10, 12).Gap(8).Radius(10).Background(bg).
			BorderWidth(1).BorderColor(border)
		box.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).Height(28).Radius(7).Padding(0, 8).AlignItems(ui.Center).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.TextInputBase(c.Key("note-title-input"), &a.NoteDraftTitle).
						Placeholder("Title").Grow(1).FontSize(12.5)
				})
				pinBtn := ui.Row(c.Key("note-draft-pin")).Size(26, 26).Radius(6).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				if a.NoteDraftPinned {
					pinBtn.Background(tc.Accent.Alpha(0.15))
				}
				pinBtn.Children(func() {
					if a.NoteDraftPinned {
						ui.Icon(c, icons.TablerPinFilled).Width(13).Height(13).TextColor(tc.Accent)
					} else {
						ui.Icon(c, icons.TablerPin).Width(13).Height(13).TextColor(tc.TextMuted)
					}
				})
				if pinBtn.Clicked() {
					a.NoteDraftPinned = !a.NoteDraftPinned
				}
			})
			ui.TextAreaBase(c.Key("note-body-input"), &a.NoteDraftBody).Lines(2, 5).
				Placeholder("Take a note...").Padding(8, 10).
				Radius(6).Background(tc.Surface.Alpha(0.7)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).FontSize(12)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				a.renderNoteColorDots(c, tc, "draft", &a.NoteDraftColor)
				ui.Spacer(c).Grow(1)
				pasteBtn := ui.Row(c.Key("note-draft-paste")).Height(26).Padding(0, 8).Gap(4).
					Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
				pasteBtn.Children(func() {
					ui.Text(c, "Paste").FontSize(11).TextColor(tc.Text)
				})
				if pasteBtn.Clicked() {
					if clip := mygo.Clipboard.ReadText(); clip != "" {
						if a.NoteDraftBody != "" && !strings.HasSuffix(a.NoteDraftBody, "\n") {
							a.NoteDraftBody += "\n"
						}
						a.NoteDraftBody += clip
					}
				}
				cancelBtn := ui.Row(c.Key("note-draft-cancel")).Height(26).Padding(0, 10).
					Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				cancelBtn.Children(func() {
					ui.Text(c, "Close").FontSize(11.5).TextColor(tc.TextMuted)
				})
				if cancelBtn.Clicked() {
					a.NoteComposerOpen = false
				}
				addBtn := ui.Row(c.Key("note-add-btn")).Height(26).Padding(0, 12).Gap(5).
					Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
				addBtn.Children(func() {
					ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.Surface)
					ui.Text(c, "Save").FontSize(11.5).FontWeight(600).TextColor(tc.Surface)
				})
				if addBtn.Clicked() {
					if strings.TrimSpace(a.NoteDraftBody) != "" || strings.TrimSpace(a.NoteDraftTitle) != "" {
						if _, ok := as.AddSessionNoteWithOptions(a.NoteDraftTitle, a.NoteDraftBody, a.NoteDraftColor, a.NoteDraftPinned); ok {
							a.NoteDraftTitle = ""
							a.NoteDraftBody = ""
							a.NoteDraftColor = ""
							a.NoteDraftPinned = false
							a.NoteComposerOpen = false
						}
					}
				}
			})
		})
	})
}

func (a *AppUI) renderNoteColorDots(c *ui.Context, tc theme.ThemeColors, keyPrefix string, selected *string) {
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		for _, col := range noteColorOrder {
			_, _, dotColor := noteColorTokens(tc, col)
			name := col
			if name == "" {
				name = "default"
			}
			isSel := *selected == col
			dot := ui.Row(c.Key("note-col-"+keyPrefix+"-"+name)).Size(16, 16).Radius(8).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Background(dotColor.Alpha(0.85))
			if isSel {
				dot.BorderWidth(2).BorderColor(tc.Text)
			} else {
				dot.BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
			}
			if dot.Clicked() {
				*selected = col
			}
		}
	})
}

func (a *AppUI) renderExpandedNoteView(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState, note agent.ThreadNote) {
	bg, border, _ := noteColorTokens(tc, a.NoteEditColor)
	slug := agent.NoteSlug(a.NoteEditTitle)
	mention := "@note"
	if slug != "" {
		mention = "@note:" + slug
	}
	detailMode := a.NoteDetailMode
	if detailMode == "" {
		detailMode = "edit"
	}

	ui.Column(c).Grow(1).Padding(14, 18).Gap(10).Children(func() {
		// Top action toolbar
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			backBtn := ui.Row(c.Key("note-detail-back")).Height(28).Padding(0, 10).Gap(5).
				Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8))
			backBtn.Children(func() {
				ui.Icon(c, icons.TablerArrowLeft).Width(13).Height(13).TextColor(tc.Text)
				ui.Text(c, "Back").FontSize(11.5).FontWeight(500).TextColor(tc.Text)
			})
			if backBtn.Clicked() {
				a.NoteExpandedID = ""
			}

			// Edit | Preview | Split mode switcher
			ui.Row(c.Key("note-detail-modes")).Height(28).Radius(7).Padding(2).Gap(2).
				Background(tc.ToolbarControl).Children(func() {
				for _, m := range []struct{ id, label string }{
					{"edit", "Edit"},
					{"preview", "Preview"},
					{"split", "Split"},
				} {
					m := m
					active := detailMode == m.id
					btn := ui.Row(c.Key("note-dmode-"+m.id)).Height(24).Padding(0, 8).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if active {
						btn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8))
					}
					btn.Children(func() {
						col := tc.TextMuted
						w := 500
						if active {
							col = tc.Text
							w = 600
						}
						ui.Text(c, m.label).FontSize(11).FontWeight(w).TextColor(col)
					})
					if btn.Clicked() {
						a.NoteDetailMode = m.id
					}
				}
			})

			ui.Spacer(c).Grow(1)

			pinBtn := ui.Row(c.Key("note-detail-pin")).Size(28, 28).Radius(7).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Pin Note")
			if a.NoteEditPinned {
				pinBtn.Background(tc.Accent.Alpha(0.15))
			}
			pinBtn.Children(func() {
				if a.NoteEditPinned {
					ui.Icon(c, icons.TablerPinFilled).Width(13).Height(13).TextColor(tc.Accent)
				} else {
					ui.Icon(c, icons.TablerPin).Width(13).Height(13).TextColor(tc.TextMuted)
				}
			})
			if pinBtn.Clicked() {
				a.NoteEditPinned = !a.NoteEditPinned
			}

			copyBtn := ui.Row(c.Key("note-detail-copy")).Height(28).Padding(0, 9).Gap(4).
				Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8))
			copied := a.NoteCopiedID == note.ID
			copyBtn.Children(func() {
				if copied {
					ui.Icon(c, icons.TablerCopyCheck).Width(12).Height(12).TextColor(tc.Success)
					ui.Text(c, "Copied").FontSize(11).FontWeight(600).TextColor(tc.Success)
				} else {
					ui.Icon(c, icons.TablerCopy).Width(12).Height(12).TextColor(tc.TextMuted)
					ui.Text(c, "Copy").FontSize(11).TextColor(tc.Text)
				}
			})
			if copyBtn.Clicked() {
				mygo.Clipboard.WriteText(noteCopyText(agent.ThreadNote{Title: a.NoteEditTitle, Body: a.NoteEditBody}))
				a.NoteCopiedID = note.ID
			}

			pasteBtn := ui.Row(c.Key("note-detail-paste")).Height(28).Padding(0, 9).
				Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8))
			pasteBtn.Children(func() {
				ui.Text(c, "Paste").FontSize(11).TextColor(tc.Text)
			})
			if pasteBtn.Clicked() {
				if clip := mygo.Clipboard.ReadText(); clip != "" {
					if a.NoteEditBody != "" && !strings.HasSuffix(a.NoteEditBody, "\n") {
						a.NoteEditBody += "\n"
					}
					a.NoteEditBody += clip
				}
			}

			insertBtn := ui.Row(c.Key("note-detail-insert")).Height(28).Padding(0, 9).Radius(7).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent.Alpha(0.14))
			insertBtn.Children(func() {
				ui.Text(c, fmt.Sprintf("Insert %s", mention)).FontSize(11).FontWeight(600).TextColor(tc.Accent)
			})
			if insertBtn.Clicked() {
				if as.InputText != "" && !strings.HasSuffix(as.InputText, " ") {
					as.InputText += " "
				}
				as.InputText += mention + " "
				a.setComposerExpanded(true)
				a.NoteExpandedID = ""
				a.ShowThreadNotesModal = false
			}

			delBtn := ui.Row(c.Key("note-detail-del")).Size(28, 28).Radius(7).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Delete Note")
			delBtn.Children(func() {
				ui.Icon(c, icons.TablerTrash).Width(13).Height(13).TextColor(tc.Error)
			})
			if delBtn.Clicked() {
				as.DeleteSessionNote(note.ID)
				a.NoteExpandedID = ""
			}
		})

		// Detail editor / selectable markdown preview card
		ui.Column(c).Grow(1).Padding(12, 14).Gap(10).Radius(10).Background(bg).
			BorderWidth(1).BorderColor(border).Children(func() {
			if detailMode == "preview" {
				if strings.TrimSpace(a.NoteEditTitle) != "" {
					ui.Text(c, a.NoteEditTitle).FontSize(15).FontWeight(600).TextColor(tc.Text).Selectable()
				}
				ui.Scroll(c.Key("note-detail-preview-scroll")).Grow(1).Padding(6, 8).Radius(7).
					Background(tc.Surface.Alpha(0.75)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.55)).Children(func() {
					if strings.TrimSpace(a.NoteEditBody) == "" {
						ui.Text(c, "Empty note. Switch to Edit to write content.").FontSize(12).TextColor(tc.TextMuted)
					} else {
						a.renderSelectableNotePreview(c, tc, "note-detail-md-"+note.ID, a.NoteEditBody)
					}
				})
			} else if detailMode == "split" {
				ui.Row(c).Height(34).Radius(7).Padding(0, 10).AlignItems(ui.Center).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.TextInputBase(c.Key("note-edit-title"), &a.NoteEditTitle).
						Placeholder("Note title").Grow(1).FontSize(13.5)
				})
				ui.Row(c).Grow(1).Gap(10).Children(func() {
					ui.TextAreaBase(c.Key("note-edit-body"), &a.NoteEditBody).Lines(9, 15).
						Placeholder("Write your note (Markdown supported)...").Padding(10, 12).Grow(1).FillHeight().
						Radius(7).Background(tc.Surface.Alpha(0.75)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).FontSize(12.5)
					ui.Scroll(c.Key("note-detail-split-preview")).Grow(1).FillHeight().Padding(10, 12).Radius(7).
						Background(tc.Surface.Alpha(0.75)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.55)).Children(func() {
						if strings.TrimSpace(a.NoteEditBody) == "" {
							ui.Text(c, "Preview").FontSize(11.5).TextColor(tc.TextMuted)
						} else {
							a.renderSelectableNotePreview(c, tc, "note-split-md-"+note.ID, a.NoteEditBody)
						}
					})
				})
			} else {
				ui.Row(c).Height(34).Radius(7).Padding(0, 10).AlignItems(ui.Center).
					Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.TextInputBase(c.Key("note-edit-title"), &a.NoteEditTitle).
						Placeholder("Note title").Grow(1).FontSize(13.5)
				})
				ui.TextAreaBase(c.Key("note-edit-body"), &a.NoteEditBody).Lines(9, 15).
					Placeholder("Write your note (Markdown supported)...").Padding(10, 12).Grow(1).
					Radius(7).Background(tc.Surface.Alpha(0.75)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).FontSize(12.5)
			}
		})

		// Bottom color picker & Save
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Highlight:").FontSize(11).TextColor(tc.TextMuted)
			a.renderNoteColorDots(c, tc, "edit", &a.NoteEditColor)
			ui.Spacer(c).Grow(1)
			saveBtn := ui.Row(c.Key("note-detail-save")).Height(30).Padding(0, 14).Gap(5).
				Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
			saveBtn.Children(func() {
				ui.Icon(c, icons.TablerCheck).Width(12).Height(12).TextColor(tc.Surface)
				ui.Text(c, "Save Changes").FontSize(11.5).FontWeight(600).TextColor(tc.Surface)
			})
			if saveBtn.Clicked() {
				as.UpdateSessionNote(note.ID, a.NoteEditTitle, a.NoteEditBody, a.NoteEditColor, a.NoteEditPinned)
				a.NoteExpandedID = ""
			}
		})
	})
}

func (a *AppUI) renderThreadNoteCard(c *ui.Context, tc theme.ThemeColors, as *agent.AgentState, note agent.ThreadNote) {
	slug := agent.NoteSlug(note.Title)
	mention := "@note"
	if slug != "" {
		mention = "@note:" + slug
	}
	bg, border, dotColor := noteColorTokens(tc, note.Color)
	card := ui.Column(c.Key("note-card-"+note.ID)).Padding(10, 12).Gap(6).
		Radius(10).Background(bg).BorderWidth(1).BorderColor(border)
	card.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if note.Color != "" {
				ui.Row(c).Size(8, 8).Radius(4).Background(dotColor)
			}
			titleBtn := ui.Row(c.Key("note-open-" + note.ID)).Grow(1).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			titleBtn.Children(func() {
				ui.Text(c, note.Title).FontSize(12.5).FontWeight(600).TextColor(tc.Text).Grow(1).Selectable()
			})
			if titleBtn.Clicked() {
				a.openExpandedNote(note)
			}

			pinBtn := ui.Row(c.Key("note-pin-"+note.ID)).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			pinBtn.Children(func() {
				if note.Pinned {
					ui.Icon(c, icons.TablerPinFilled).Width(12).Height(12).TextColor(tc.Accent)
				} else {
					ui.Icon(c, icons.TablerPin).Width(12).Height(12).TextColor(tc.TextMuted)
				}
			})
			if pinBtn.Clicked() {
				as.TogglePinSessionNote(note.ID)
			}

			colorBtn := ui.Row(c.Key("note-color-"+note.ID)).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			colorBtn.Children(func() {
				ui.Icon(c, icons.TablerPalette).Width(12).Height(12).TextColor(tc.TextMuted)
			})
			if colorBtn.Clicked() {
				as.SetSessionNoteColor(note.ID, nextNoteColor(note.Color))
			}

			copyBtn := ui.Row(c.Key("note-copy-"+note.ID)).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			copyBtn.Children(func() {
				if a.NoteCopiedID == note.ID {
					ui.Icon(c, icons.TablerCopyCheck).Width(12).Height(12).TextColor(tc.Success)
				} else {
					ui.Icon(c, icons.TablerCopy).Width(12).Height(12).TextColor(tc.TextMuted)
				}
			})
			if copyBtn.Clicked() {
				mygo.Clipboard.WriteText(noteCopyText(note))
				a.NoteCopiedID = note.ID
			}

			expandBtn := ui.Row(c.Key("note-expand-"+note.ID)).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			expandBtn.Children(func() {
				ui.Icon(c, icons.TablerMaximize2).Width(12).Height(12).TextColor(tc.TextMuted)
			})
			if expandBtn.Clicked() {
				a.openExpandedNote(note)
			}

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
			preview := truncRunes(note.Body, 220)
			a.renderSelectableNotePreview(c, tc, "note-card-md-"+note.ID, preview)
		}
	})
}
