package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
)

// OpenCustomCommandsModal opens the visual custom slash command editor.
func (a *AppUI) OpenCustomCommandsModal() {
	a.CustomCmdDraftName = ""
	a.CustomCmdDraftDesc = ""
	a.CustomCmdDraftPrompt = ""
	a.CustomCmdEditIdx = -1
	a.ShowCustomCommandsModal = true
}

func (a *AppUI) renderCustomCommandsModal(c *ui.Context) {
	if !a.ShowCustomCommandsModal || a.Settings == nil {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowCustomCommandsModal = false
		return
	}

	a.modal(c, &a.ShowCustomCommandsModal, func() {
		card := ui.Column(c.Key("custom-cmds-card")).Width(600).MaxHeight(540).
			Radius(14).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Clip()
		card.Children(func() {
			ui.Row(c).Padding(14, 18).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				ui.Icon(c, icons.TablerCode).Width(15).Height(15).TextColor(tc.Accent)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "Custom Slash Commands").FontSize(14).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, "Define reusable prompt templates (supports {{branch}}, {{active_file}})").FontSize(11.5).TextColor(tc.TextMuted)
				})
				closeBtn := ui.Row(c.Key("cc-close")).Size(28, 28).Radius(7).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(14).Height(14).TextColor(tc.TextMuted)
				})
				if closeBtn.Clicked() {
					a.ShowCustomCommandsModal = false
				}
			})

			// Form
			ui.Column(c).Padding(12, 18).Gap(8).Background(tc.Canvas.Alpha(0.35)).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					ui.TextInput(c.Key("cc-name"), &a.CustomCmdDraftName).
						Placeholder("/review-pr").Width(160).Height(30).Padding(0, 10).
						Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)
					ui.TextInput(c.Key("cc-desc"), &a.CustomCmdDraftDesc).
						Placeholder("Short description").Grow(1).Height(30).Padding(0, 10).
						Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)
				})
				ui.TextAreaBase(c.Key("cc-prompt"), &a.CustomCmdDraftPrompt).Lines(2, 4).
					Placeholder("Prompt template... e.g. Review changes on {{branch}} focusing on {{active_file}}").
					Padding(8, 10).Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if a.CustomCmdEditIdx >= 0 {
						cancelEdit := ui.Row(c.Key("cc-cancel-edit")).Height(28).Padding(0, 10).Radius(7).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
						cancelEdit.Children(func() {
							ui.Text(c, "Cancel").FontSize(11.5).TextColor(tc.TextMuted)
						})
						if cancelEdit.Clicked() {
							a.CustomCmdEditIdx = -1
							a.CustomCmdDraftName = ""
							a.CustomCmdDraftDesc = ""
							a.CustomCmdDraftPrompt = ""
						}
					}
					saveBtn := ui.Row(c.Key("cc-save")).Height(28).Padding(0, 12).Gap(5).Radius(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
					saveBtn.Children(func() {
						lbl := "Add Command"
						if a.CustomCmdEditIdx >= 0 {
							lbl = "Update Command"
						}
						ui.Text(c, lbl).FontSize(11.5).FontWeight(600).TextColor(tc.Surface)
					})
					if saveBtn.Clicked() {
						name := strings.TrimSpace(a.CustomCmdDraftName)
						if name != "" && strings.TrimSpace(a.CustomCmdDraftPrompt) != "" {
							if !strings.HasPrefix(name, "/") {
								name = "/" + name
							}
							entry := settings.CustomSlashCommand{
								Name:        name,
								Description: strings.TrimSpace(a.CustomCmdDraftDesc),
								Prompt:      strings.TrimSpace(a.CustomCmdDraftPrompt),
							}
							if a.CustomCmdEditIdx >= 0 && a.CustomCmdEditIdx < len(a.Settings.CustomCommands) {
								a.Settings.CustomCommands[a.CustomCmdEditIdx] = entry
							} else {
								a.Settings.CustomCommands = append(a.Settings.CustomCommands, entry)
							}
							_ = a.Settings.Save()
							if a.Palette != nil {
								a.Palette.SetCommands(a.paletteCommands())
							}
							a.CustomCmdEditIdx = -1
							a.CustomCmdDraftName = ""
							a.CustomCmdDraftDesc = ""
							a.CustomCmdDraftPrompt = ""
						}
					}
				})
			})

			// Existing commands list
			ui.Scroll(c.Key("cc-scroll")).Grow(1).Padding(12, 18).Children(func() {
				if len(a.Settings.CustomCommands) == 0 {
					ui.Row(c).Padding(20, 0).Justify(ui.Center).Children(func() {
						ui.Text(c, "No custom slash commands yet").FontSize(12).TextColor(tc.TextMuted)
					})
					return
				}
				ui.Column(c).Gap(6).Children(func() {
					for i, cmd := range a.Settings.CustomCommands {
						idx := i
						cc := cmd
						row := ui.Row(c.Key("cc-row-"+cc.Name)).Padding(8, 12).Gap(8).AlignItems(ui.Center).
							Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
						row.Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, cc.Name).FontSize(12.5).FontWeight(600).TextColor(tc.Accent)
								if cc.Description != "" {
									ui.Text(c, cc.Description).FontSize(11).TextColor(tc.TextMuted)
								}
							})
							editBtn := ui.Row(c.Key("cc-edit-"+cc.Name)).Size(24, 24).Radius(6).
								AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
							editBtn.Children(func() {
								ui.Icon(c, icons.TablerPencil).Width(12).Height(12).TextColor(tc.TextMuted)
							})
							if editBtn.Clicked() {
								a.CustomCmdEditIdx = idx
								a.CustomCmdDraftName = cc.Name
								a.CustomCmdDraftDesc = cc.Description
								a.CustomCmdDraftPrompt = cc.Prompt
							}
							delBtn := ui.Row(c.Key("cc-del-"+cc.Name)).Size(24, 24).Radius(6).
								AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
							delBtn.Children(func() {
								ui.Icon(c, icons.TablerTrash).Width(12).Height(12).TextColor(tc.TextMuted)
							})
							if delBtn.Clicked() {
								a.Settings.CustomCommands = append(a.Settings.CustomCommands[:idx], a.Settings.CustomCommands[idx+1:]...)
								_ = a.Settings.Save()
								if a.Palette != nil {
									a.Palette.SetCommands(a.paletteCommands())
								}
							}
						})
					}
				})
			})
		})
	})
}
