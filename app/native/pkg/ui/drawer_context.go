package ui

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderProjectBriefPane renders the Project tab inside the Right Drawer:
// Project Brief, Setup Note, and 1-click "Send Brief to Active Agent".
func (a *AppUI) renderProjectBriefPane(c *ui.Context, tc theme.ThemeColors) {
	ws := a.activeWorkspaceRoot()
	projName := resolveProjectName(ws)
	if projName == "" {
		projName = "Workspace"
	}

	ui.Scroll(c.Key("project-brief-scroll")).Grow(1).Padding(14, 16).Children(func() {
		ui.Column(c).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, icons.TablerBook).Width(15).Height(15).TextColor(tc.Accent)
				ui.Text(c, projName).FontSize(13.5).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
			})
			if ws != "" {
				ui.Text(c, ws).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
			}

			var notes []agent.ThreadNote
			if a.Agent != nil {
				notes = a.Agent.SessionNotes()
			}

			findRoleNote := func(role, titlePrefix string) *agent.ThreadNote {
				for i := range notes {
					n := &notes[i]
					if (n.Role == role || strings.HasPrefix(strings.ToLower(n.Title), titlePrefix)) &&
						(n.WorkspacePath == "" || ws == "" || sameWorkspacePath(n.WorkspacePath, ws)) {
						return n
					}
				}
				return nil
			}

			renderSection := func(role, title, placeholder, color string) {
				n := findRoleNote(role, strings.ToLower(role))
				ui.Column(c.Key("proj-sec-"+role)).Padding(10, 12).Radius(10).Gap(6).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(tc.Text).Grow(1)
						if n == nil {
							addBtn := ui.Row(c.Key("proj-add-"+role)).Height(22).Padding(0, 8).Radius(6).
								Background(tc.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							addBtn.Children(func() {
								ui.Text(c, "Create").FontSize(10.5).FontWeight(600).TextColor(tc.AccentForeground)
							})
							if addBtn.Clicked() && a.Agent != nil {
								a.Agent.AddSessionNoteWithOptions(title, placeholder, color, true)
							}
						} else {
							editBtn := ui.Row(c.Key("proj-edit-"+role)).Height(22).Padding(0, 8).Radius(6).
								Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).
								AlignItems(ui.Center).Cursor(ui.CursorPointer)
							editBtn.Children(func() {
								ui.Text(c, "Edit").FontSize(10.5).TextColor(tc.Text)
							})
							if editBtn.Clicked() {
								a.OpenThreadNotesModal()
								a.openExpandedNote(*n)
							}
						}
					})
					if n != nil {
						ui.Text(c, n.Body).FontSize(11.5).TextColor(tc.SecondaryForeground)
						if role == "brief" && a.Agent != nil {
							sendBtn := ui.Row(c.Key("proj-send-brief")).Height(24).Padding(0, 10).Radius(6).
								Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).
								AlignItems(ui.Center).Cursor(ui.CursorPointer)
							if sendBtn.Hovered() {
								sendBtn.Background(tc.Text.Alpha(0.06))
							}
							sendBtn.Children(func() {
								ui.Text(c, "Insert Brief into Composer").FontSize(10.5).FontWeight(500).TextColor(tc.Text)
							})
							if sendBtn.Clicked() {
								a.Agent.AddContextSnippet("Project Brief", n.Body)
								a.setComposerExpanded(true)
								c.AddToast(ui.Toast{Title: "Brief Attached", Description: "Project brief attached to composer", Type: "success"})
							}
						}
					} else {
						ui.Text(c, placeholder).FontSize(11).TextColor(tc.TextMuted)
					}
				})
			}

			renderSection("brief", "Project Brief", "Goals, architecture constraints, and scope shared across agents.", "accent")
			renderSection("setup", "Project Setup", "Verified build, run, and test commands for this repository.", "info")

			// Compact Project Map
			if ws != "" {
				branch := ""
				headSHA := ""
				if a.Git != nil && a.Git.RootDir == ws {
					snap := a.Git.Snapshot()
					branch = snap.Branch
					if len(snap.Commits) > 0 {
						headSHA = snap.Commits[0].Hash
						if len(headSHA) > 7 {
							headSHA = headSHA[:7]
						}
					}
				}
				ui.Column(c.Key("proj-map-card")).Padding(10, 12).Radius(10).Gap(6).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Project Map").FontSize(12).FontWeight(600).TextColor(tc.Text).Grow(1)
						if headSHA != "" {
							Badge(c, tc, headSHA, tc.TextMuted)
						}
						if branch != "" {
							ui.Text(c, branch).FontSize(10.5).TextColor(tc.TextMuted)
						}
					})
					if dirs := cachedWorkspaceTopDirs(ws); len(dirs) > 0 {
						ui.Text(c, "Layout: "+strings.Join(dirs, "  ")).FontSize(11).TextColor(tc.SecondaryForeground)
					}
				})
			}
		})
	})
}

// renderInlineNotesPane renders a full-featured Notes pane inside the Right Drawer:
// search filter, collapsible rich capture composer, Pinned/Others grouping,
// selectable & copyable Markdown preview, inline edit/preview, and quick actions.
func (a *AppUI) renderInlineNotesPane(c *ui.Context, tc theme.ThemeColors) {
	if a.Agent == nil {
		return
	}
	as := a.Agent
	notes := as.SessionNotes()

	ui.Column(c.Key("inline-notes-pane")).Grow(1).FillHeight().Children(func() {
		// Compact Search + Paste + New + Expand row (no redundant second "Notes" title bar below drawer tab).
		ui.Row(c).Padding(8, 12, 4, 12).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).Height(28).Radius(7).Padding(0, 8).Gap(6).AlignItems(ui.Center).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Icon(c, icons.TablerSearch).Width(12).Height(12).TextColor(tc.IconMuted).Shrink(0)
				ui.TextInputBase(c.Key("in-notes-search"), &a.RightNoteSearchQuery).
					Placeholder("Search notes...").Grow(1).FontSize(11.5)
				if a.RightNoteSearchQuery != "" {
					clr := ui.Row(c.Key("in-notes-search-clr")).Size(16, 16).Radius(8).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Clear search")
					clr.Children(func() {
						ui.Icon(c, icons.TablerX).Width(10).Height(10).TextColor(tc.IconMuted)
					})
					if clr.Clicked() {
						a.RightNoteSearchQuery = ""
					}
				}
			})
			pasteBtn := ui.Row(c.Key("in-notes-paste-new")).Size(28, 28).Radius(7).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("New note from clipboard")
			pasteBtn.Children(func() {
				ui.Icon(c, icons.TablerCopy).Width(12).Height(12).TextColor(tc.IconMuted)
			})
			if pasteBtn.Clicked() {
				if clip := strings.TrimSpace(mygo.Clipboard.ReadText()); clip != "" {
					a.RightNoteDraftBody = clip
					a.RightNoteComposerOpen = true
				}
			}
			newBtn := ui.Row(c.Key("in-notes-new")).Size(28, 28).Radius(7).
				Background(tc.Accent).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Create new note")
			newBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.AccentForeground)
			})
			if newBtn.Clicked() {
				a.RightNoteComposerOpen = true
			}
			expBtn := ui.Row(c.Key("in-notes-expand")).Size(28, 28).Radius(7).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Open full Notes modal")
			expBtn.Children(func() {
				ui.Icon(c, icons.TablerMaximize2).Width(11).Height(11).TextColor(tc.IconMuted)
			})
			if expBtn.Clicked() {
				a.OpenThreadNotesModal()
			}
		})

		// Collapsible quick capture composer
		if !a.RightNoteComposerOpen {
			ui.Row(c).Padding(4, 12, 8, 12).Gap(6).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
				ui.Row(c).Grow(1).Height(30).Radius(7).Padding(0, 8).AlignItems(ui.Center).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					in := ui.TextInputBase(c.Key("in-note-quick"), &a.RightNoteDraftBody).Placeholder("Quick note (⏎ to save)...").Grow(1).FontSize(11.5)
					if in.Submitted() && strings.TrimSpace(a.RightNoteDraftBody) != "" {
						as.AddSessionNoteWithOptions(a.RightNoteDraftTitle, strings.TrimSpace(a.RightNoteDraftBody), a.RightNoteDraftColor, a.RightNoteDraftPinned)
						a.RightNoteDraftTitle = ""
						a.RightNoteDraftBody = ""
						a.RightNoteDraftColor = ""
						a.RightNoteDraftPinned = false
					}
				})
				addBtn := ui.Row(c.Key("in-note-add")).Height(30).Padding(0, 10).Radius(7).
					Background(tc.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				addBtn.Children(func() {
					ui.Text(c, "Save").FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
				})
				if addBtn.Clicked() && strings.TrimSpace(a.RightNoteDraftBody) != "" {
					as.AddSessionNoteWithOptions(a.RightNoteDraftTitle, strings.TrimSpace(a.RightNoteDraftBody), a.RightNoteDraftColor, a.RightNoteDraftPinned)
					a.RightNoteDraftTitle = ""
					a.RightNoteDraftBody = ""
					a.RightNoteDraftColor = ""
					a.RightNoteDraftPinned = false
				}
			})
		} else {
			bg, bdr, _ := noteColorTokens(tc, a.RightNoteDraftColor)
			ui.Column(c.Key("in-note-composer")).Margin(4, 12, 8, 12).Padding(9, 10).Gap(7).
				Radius(9).Background(bg).BorderWidth(1).BorderColor(bdr).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Grow(1).Height(28).Radius(7).Padding(0, 8).AlignItems(ui.Center).
						Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.TextInputBase(c.Key("in-note-draft-title"), &a.RightNoteDraftTitle).
							Placeholder("Title (optional)").Grow(1).FontSize(11.5)
					})
					pinBtn := ui.Row(c.Key("in-note-draft-pin")).Size(26, 26).Radius(6).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Pin note")
					if a.RightNoteDraftPinned {
						pinBtn.Background(tc.Accent.Alpha(0.15))
					}
					pinBtn.Children(func() {
						if a.RightNoteDraftPinned {
							ui.Icon(c, icons.TablerPinFilled).Width(12).Height(12).TextColor(tc.Accent)
						} else {
							ui.Icon(c, icons.TablerPin).Width(12).Height(12).TextColor(tc.TextMuted)
						}
					})
					if pinBtn.Clicked() {
						a.RightNoteDraftPinned = !a.RightNoteDraftPinned
					}
				})
				ui.TextAreaBase(c.Key("in-note-draft-body"), &a.RightNoteDraftBody).Lines(3, 6).
					Placeholder("Write note (Markdown supported)...").Padding(7, 9).
					Radius(6).Background(tc.Surface.Alpha(0.8)).BorderWidth(1).BorderColor(tc.Border).FontSize(11.5)
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					a.renderNoteColorDots(c, tc, "in-draft", &a.RightNoteDraftColor)
					ui.Spacer(c).Grow(1)
					cancelBtn := ui.Row(c.Key("in-note-draft-cancel")).Height(24).Padding(0, 8).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					cancelBtn.Children(func() {
						ui.Text(c, "Cancel").FontSize(11).TextColor(tc.TextMuted)
					})
					if cancelBtn.Clicked() {
						a.RightNoteComposerOpen = false
					}
					saveBtn := ui.Row(c.Key("in-note-draft-save")).Height(24).Padding(0, 10).Radius(5).
						Background(tc.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					saveBtn.Children(func() {
						ui.Text(c, "Save").FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
					})
					if saveBtn.Clicked() && (strings.TrimSpace(a.RightNoteDraftTitle) != "" || strings.TrimSpace(a.RightNoteDraftBody) != "") {
						as.AddSessionNoteWithOptions(a.RightNoteDraftTitle, a.RightNoteDraftBody, a.RightNoteDraftColor, a.RightNoteDraftPinned)
						a.RightNoteDraftTitle = ""
						a.RightNoteDraftBody = ""
						a.RightNoteDraftColor = ""
						a.RightNoteDraftPinned = false
						a.RightNoteComposerOpen = false
					}
				})
			})
		}

		// Filter & group notes
		query := strings.ToLower(strings.TrimSpace(a.RightNoteSearchQuery))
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

		renderInlineCard := func(n agent.ThreadNote) {
			bg, bdr, dotColor := noteColorTokens(tc, n.Color)
			title := strings.TrimSpace(n.Title)
			if title == "" {
				title = "Note"
			}
			isEditing := a.RightNoteEditingID == n.ID
			if isEditing {
				ebg, ebdr, _ := noteColorTokens(tc, a.RightNoteEditColor)
				editMode := a.RightNoteEditMode
				if editMode == "" {
					editMode = "edit"
				}
				ui.Column(c.Key("in-note-edit-"+n.ID)).Padding(9, 10).Radius(8).Gap(6).
					Background(ebg).BorderWidth(1).BorderColor(ebdr).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Row(c).Grow(1).Height(28).Radius(7).Padding(0, 8).AlignItems(ui.Center).
							Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.Border).Children(func() {
							ui.TextInputBase(c.Key("in-note-etitle-"+n.ID), &a.RightNoteEditTitle).
								Placeholder("Title").Grow(1).FontSize(11.5)
						})
						for _, m := range []struct{ id, lbl string }{{"edit", "Edit"}, {"preview", "Preview"}} {
							m := m
							active := editMode == m.id
							mb := ui.Row(c.Key("in-note-em-"+m.id)).Height(22).Padding(0, 7).Radius(5).
								AlignItems(ui.Center).Cursor(ui.CursorPointer)
							if active {
								mb.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
							}
							mb.Children(func() {
								ui.Text(c, m.lbl).FontSize(10).FontWeight(500).TextColor(tc.Text)
							})
							if mb.Clicked() {
								a.RightNoteEditMode = m.id
							}
						}
					})
					if editMode == "preview" {
						ui.Box(c).Padding(7, 9).Radius(6).Background(tc.Surface.Alpha(0.85)).
							BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
							a.renderSelectableNotePreview(c, tc, "in-note-eprev-"+n.ID, a.RightNoteEditBody)
						})
					} else {
						ui.TextAreaBase(c.Key("in-note-ebody-"+n.ID), &a.RightNoteEditBody).Lines(3, 10).
							Placeholder("Write note (Markdown supported)...").Padding(7, 9).
							Radius(6).Background(tc.Surface.Alpha(0.8)).BorderWidth(1).BorderColor(tc.Border).FontSize(11.5)
					}
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						a.renderNoteColorDots(c, tc, "in-edit-"+n.ID, &a.RightNoteEditColor)
						ui.Spacer(c).Grow(1)
						cancelBtn := ui.Row(c.Key("in-note-ecancel-"+n.ID)).Height(22).Padding(0, 8).Radius(5).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						cancelBtn.Children(func() {
							ui.Text(c, "Cancel").FontSize(10.5).TextColor(tc.TextMuted)
						})
						if cancelBtn.Clicked() {
							a.RightNoteEditingID = ""
						}
						saveBtn := ui.Row(c.Key("in-note-esave-"+n.ID)).Height(22).Padding(0, 9).Radius(5).
							Background(tc.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						saveBtn.Children(func() {
							ui.Text(c, "Save").FontSize(10.5).FontWeight(600).TextColor(tc.AccentForeground)
						})
						if saveBtn.Clicked() {
							as.UpdateSessionNote(n.ID, a.RightNoteEditTitle, a.RightNoteEditBody, a.RightNoteEditColor, a.RightNoteEditPinned)
							a.RightNoteEditingID = ""
						}
					})
				})
				return
			}

			isExpanded := a.RightNoteExpandedIDs != nil && a.RightNoteExpandedIDs[n.ID]
			card := ui.Column(c.Key("in-note-"+n.ID)).Padding(9, 10).Radius(8).Gap(6).
				Background(bg).BorderWidth(1).BorderColor(bdr)
			card.Children(func() {
				// Title row (selectable title + subtle color dot)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if n.Color != "" {
						ui.Box(c).Size(7, 7).Radius(4).Background(dotColor).Shrink(0)
					}
					ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(tc.Text).Grow(1).Selectable()
				})

				// Selectable & copyable Markdown preview body (NEVER wrapped in a click handler!)
				if strings.TrimSpace(n.Body) != "" {
					bodyText := n.Body
					runeLen := len([]rune(bodyText))
					const maxPreviewRunes = 320
					truncated := false
					if !isExpanded && runeLen > maxPreviewRunes {
						bodyText = truncRunes(bodyText, maxPreviewRunes)
						truncated = true
					}
					ui.Box(c).Padding(6, 8).Radius(6).Background(tc.Surface.Alpha(0.55)).
						BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
						a.renderSelectableNotePreview(c, tc, "in-note-md-"+n.ID, bodyText)
					})
					if truncated || isExpanded {
						togLabel := "Show more"
						if isExpanded {
							togLabel = "Show less"
						}
						tog := ui.Row(c.Key("in-note-more-"+n.ID)).Padding(0, 2).Cursor(ui.CursorPointer)
						tog.Children(func() {
							ui.Text(c, togLabel).FontSize(10).FontWeight(500).TextColor(tc.Accent)
						})
						if tog.Clicked() {
							if a.RightNoteExpandedIDs == nil {
								a.RightNoteExpandedIDs = make(map[string]bool)
							}
							a.RightNoteExpandedIDs[n.ID] = !isExpanded
						}
					}
				}

				// Compact action bar
				ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
					actIcon := func(key string, ic *ui.SVG, tip string, col ui.Color, onClick func()) {
						b := ui.Row(c.Key(key)).Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).
							Cursor(ui.CursorPointer).Tooltip(tip)
						if b.Hovered() {
							b.Background(tc.Text.Alpha(0.08))
						}
						b.Children(func() {
							ui.Icon(c, ic).Width(12).Height(12).TextColor(col)
						})
						if b.Clicked() {
							onClick()
						}
					}

					copied := a.NoteCopiedID == n.ID
					copyIc := icons.TablerCopy
					copyCol := tc.IconMuted
					if copied {
						copyIc = icons.TablerCopyCheck
						copyCol = tc.Success
					}
					actIcon("in-note-copy-"+n.ID, copyIc, "Copy note", copyCol, func() {
						mygo.Clipboard.WriteText(noteCopyText(n))
						a.NoteCopiedID = n.ID
						c.AddToast(ui.Toast{Title: "Copied", Description: title, Type: "success"})
					})

					pinIc := icons.TablerPin
					pinCol := tc.IconMuted
					if n.Pinned {
						pinIc = icons.TablerPinFilled
						pinCol = tc.Accent
					}
					actIcon("in-note-pin-"+n.ID, pinIc, "Pin / unpin note", pinCol, func() {
						as.TogglePinSessionNote(n.ID)
					})
					actIcon("in-note-color-"+n.ID, icons.TablerPalette, "Cycle highlight color", tc.IconMuted, func() {
						as.SetSessionNoteColor(n.ID, nextNoteColor(n.Color))
					})
					actIcon("in-note-edit-"+n.ID, icons.TablerPencil, "Edit note inline", tc.IconMuted, func() {
						a.RightNoteEditingID = n.ID
						a.RightNoteEditTitle = n.Title
						a.RightNoteEditBody = n.Body
						a.RightNoteEditColor = n.Color
						a.RightNoteEditPinned = n.Pinned
						a.RightNoteEditMode = "edit"
					})
					actIcon("in-note-del-"+n.ID, icons.TablerTrash, "Delete note", tc.TextMuted, func() {
						as.DeleteSessionNote(n.ID)
					})

					ui.Spacer(c).Grow(1)

					insBtn := ui.Row(c.Key("in-note-ins-"+n.ID)).Height(22).Padding(0, 7).Radius(5).
						Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.25)).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Attach note to composer")
					insBtn.Children(func() {
						ui.Text(c, "Use").FontSize(10).FontWeight(600).TextColor(tc.Accent)
					})
					if insBtn.Clicked() {
						as.AddContextSnippet(title, noteCopyText(n))
						a.setComposerExpanded(true)
						c.AddToast(ui.Toast{Title: "Note Attached", Description: title, Type: "success"})
					}
				})
			})
		}

		ui.Scroll(c.Key("inline-notes-scroll")).Grow(1).Padding(6, 12, 14, 12).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				if len(pinned) == 0 && len(others) == 0 {
					ui.Column(c).Padding(20, 6).Gap(4).AlignItems(ui.Center).Children(func() {
						if query != "" {
							ui.Text(c, "No matching notes").FontSize(12).FontWeight(500).TextColor(tc.Text)
							ui.Text(c, "Try a different search keyword.").FontSize(11).TextColor(tc.TextMuted)
						} else {
							ui.Text(c, "No notes yet").FontSize(12).FontWeight(500).TextColor(tc.Text)
							ui.Text(c, "Capture a note above or paste from clipboard.").FontSize(11).TextColor(tc.TextMuted)
						}
					})
					return
				}
				if len(pinned) > 0 {
					ui.Text(c, "PINNED").FontSize(10).FontWeight(700).LetterSpacing(0.4).TextColor(tc.TextMuted)
					for _, n := range pinned {
						renderInlineCard(n)
					}
				}
				if len(others) > 0 {
					if len(pinned) > 0 {
						ui.Text(c, "OTHERS").FontSize(10).FontWeight(700).LetterSpacing(0.4).TextColor(tc.TextMuted)
					}
					for _, n := range others {
						renderInlineCard(n)
					}
				}
			})
		})
	})
}

// renderActivityPane renders the Activity tab: Active and Recent subagents
// and background shell tasks with duration, status, and 1-click Stop.
func (a *AppUI) renderActivityPane(c *ui.Context, tc theme.ThemeColors) {
	ui.Scroll(c.Key("activity-pane-scroll")).Grow(1).Padding(14, 16).Children(func() {
		ui.Column(c).Gap(12).Children(func() {
			ui.Text(c, "Runtime Activity").FontSize(13).FontWeight(600).TextColor(tc.Text)

			activeSess := (*agent.AgentSession)(nil)
			if a.Agent != nil {
				activeSess = a.Agent.ActiveSession()
			}

			var activeSubs, recentSubs []*agent.AgentSession
			if a.Agent != nil && activeSess != nil {
				for _, s := range a.Agent.AllSessions() {
					if s == nil || s.ParentSessionID != activeSess.ID {
						continue
					}
					if s.Status == "running" || s.Status == "working" || s.Status == "streaming" {
						activeSubs = append(activeSubs, s)
					} else {
						recentSubs = append(recentSubs, s)
					}
				}
			}

			hasBg := a.Engine != nil && a.Engine.ShellMgr != nil && len(a.Engine.ShellMgr.List()) > 0

			if len(activeSubs) == 0 && len(recentSubs) == 0 && !hasBg {
				ui.Column(c).Padding(16).Radius(10).Gap(4).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.Text(c, "No background work").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, "Child agents and background shells started by this thread appear here.").FontSize(11).TextColor(tc.TextMuted)
				})
				return
			}

			renderSubGroup := func(label string, list []*agent.AgentSession, isActive bool) {
				if len(list) == 0 {
					return
				}
				ui.Text(c, fmt.Sprintf("%s · %d", label, len(list))).FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				for _, s := range list {
					s := s
					row := ui.Row(c.Key("act-sub-"+s.ID)).Padding(9, 10).Radius(9).Gap(8).AlignItems(ui.Center).
						Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
					row.Children(func() {
						dot := tc.TextMuted
						if isActive {
							dot = tc.Accent
						} else if s.Status == "error" || s.Status == "failed" {
							dot = tc.Error
						}
						ui.Box(c).Size(7, 7).Radius(4).Background(dot)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							title := strings.TrimSpace(s.Title)
							if title == "" {
								title = "Child agent"
							}
							ui.Text(c, title).FontSize(12).FontWeight(500).TextColor(tc.Text).SingleLine()
							meta := s.Status
							if !s.UpdatedAt.IsZero() {
								meta += " · " + formatFinderAge(s.UpdatedAt)
							}
							ui.Text(c, meta).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
						})
						if isActive && a.Agent != nil {
							stopBtn := ui.Row(c.Key("act-stop-"+s.ID)).Height(22).Padding(0, 8).Radius(5).
								Background(tc.Error.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.35)).
								AlignItems(ui.Center).Cursor(ui.CursorPointer)
							stopBtn.Children(func() {
								ui.Text(c, "Stop").FontSize(10).FontWeight(600).TextColor(tc.Error)
							})
							if stopBtn.Clicked() {
								if a.ACPMgr != nil {
									_ = a.ACPMgr.CloseSession(s.ID)
								}
								s.Status = "stopped"
							}
						}
					})
				}
			}

			renderSubGroup("Active Agents", activeSubs, true)
			renderSubGroup("Recent Agents", recentSubs, false)

			if hasBg {
				bgShells := a.Engine.ShellMgr.List()
				ui.Text(c, fmt.Sprintf("Background Shells · %d", len(bgShells))).FontSize(11).FontWeight(600).TextColor(tc.TextMuted)
				for _, sh := range bgShells {
					sh := sh
					ui.Row(c.Key("act-sh-"+sh.ID)).Padding(9, 10).Radius(9).Gap(8).AlignItems(ui.Center).
						Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.Icon(c, icons.TablerTerminal).Width(13).Height(13).TextColor(tc.Accent)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, sh.Command).FontSize(11.5).Font(theme.FontMono).TextColor(tc.Text).SingleLine()
							ui.Text(c, sh.Status).FontSize(10).TextColor(tc.TextMuted)
						})
					})
				}
			}
		})
	})
}

type cachedWorkspaceDirs struct {
	dirs      []string
	checkedAt time.Time
}

var (
	workspaceTopDirsMu    sync.Mutex
	workspaceTopDirsCache = make(map[string]cachedWorkspaceDirs, 8)
)

// cachedWorkspaceTopDirs caches top-level visible directory names for ws for 10s
// so the Project Map card never calls os.ReadDir on every 60fps UI frame.
func cachedWorkspaceTopDirs(ws string) []string {
	if ws == "" {
		return nil
	}
	now := time.Now()
	workspaceTopDirsMu.Lock()
	if entry, ok := workspaceTopDirsCache[ws]; ok && now.Sub(entry.checkedAt) < 10*time.Second {
		dirs := entry.dirs
		workspaceTopDirsMu.Unlock()
		return dirs
	}
	workspaceTopDirsMu.Unlock()

	entries, err := os.ReadDir(ws)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, ent := range entries {
		if ent.IsDir() && !strings.HasPrefix(ent.Name(), ".") {
			dirs = append(dirs, ent.Name()+"/")
			if len(dirs) >= 8 {
				break
			}
		}
	}
	workspaceTopDirsMu.Lock()
	if len(workspaceTopDirsCache) > 32 {
		clear(workspaceTopDirsCache)
	}
	workspaceTopDirsCache[ws] = cachedWorkspaceDirs{dirs: dirs, checkedAt: now}
	workspaceTopDirsMu.Unlock()
	return dirs
}
