package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
)

// OpenQuickFixModal opens the LSP diagnostic & quick-fix action menu (⌘.) in Editor mode.
func (a *AppUI) OpenQuickFixModal() {
	a.ShowQuickFixModal = true
}

func (a *AppUI) renderQuickFixModal(c *ui.Context) {
	if !a.ShowQuickFixModal {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowQuickFixModal = false
		return
	}

	var fileRel string
	var cursorLine int
	var diagsText []string
	if a.Editor != nil {
		if doc := a.Editor.ActiveDoc(); doc != nil && doc.Editor != nil {
			fileRel = doc.RelativePath
			if fileRel == "" {
				fileRel = filepath.Base(doc.FullPath)
			}
			cursorLine = doc.Editor.CursorPos().Line + 1
			var near, rest []string
			for _, d := range doc.Editor.Diagnostics() {
				sev := "Info"
				switch d.Severity {
				case 1:
					sev = "Error"
				case 2:
					sev = "Warn"
				case 3:
					sev = "Info"
				case 4:
					sev = "Hint"
				}
				dPos := doc.Editor.Buffer.Pos(d.Start)
				dLine := dPos.Line + 1
				entry := fmt.Sprintf("[%s] Ln %d:%d — %s", sev, dLine, dPos.Col+1, d.Message)
				if dLine == cursorLine {
					near = append(near, entry)
				} else {
					rest = append(rest, entry)
				}
			}
			diagsText = append(near, rest...)
		}
	}

	a.modal(c, &a.ShowQuickFixModal, func() {
		card := ui.Column(c.Key("quickfix-card")).Width(480).MaxHeight(400).
			Radius(12).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Clip()
		card.Children(func() {
			ui.Row(c).Padding(12, 16).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				ui.Icon(c, icons.TablerWand).Width(14).Height(14).TextColor(tc.Accent)
				ui.Text(c, fmt.Sprintf("Quick Actions · %s:%d", filepath.Base(fileRel), cursorLine)).
					FontSize(13).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
				closeBtn := ui.Row(c.Key("qf-close")).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(12).Height(12).TextColor(tc.TextMuted)
				})
				if closeBtn.Clicked() {
					a.ShowQuickFixModal = false
				}
			})

			ui.Column(c).Padding(12, 16).Gap(8).Children(func() {
				askBtn := ui.Row(c.Key("qf-ask-ai")).Height(34).Padding(0, 12).Gap(8).Radius(8).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
				askBtn.Children(func() {
					ui.Icon(c, icons.TablerSparkles).Width(13).Height(13).TextColor(tc.Surface)
					ui.Text(c, "Ask Agent to Fix at Cursor").FontSize(12).FontWeight(600).TextColor(tc.Surface)
				})
				if askBtn.Clicked() {
					prompt := fmt.Sprintf("Please inspect and fix issues in @%s around line %d.", fileRel, cursorLine)
					if len(diagsText) > 0 {
						prompt += "\n\nDiagnostics:\n" + strings.Join(diagsText, "\n")
					}
					a.ShowQuickFixModal = false
					a.setMode(ModeAgent)
					if a.Agent != nil {
						a.Agent.InputText = prompt
						a.setComposerExpanded(true)
					}
				}

				if len(diagsText) == 0 {
					ui.Text(c, "No active LSP diagnostics in this file.").FontSize(11.5).TextColor(tc.TextMuted).Padding(4, 2)
				} else {
					ui.Scroll(c.Key("qf-diag-scroll")).MaxHeight(220).Children(func() {
						ui.Column(c).Gap(6).Children(func() {
							for i, dt := range diagsText {
								lineText := dt
								row := ui.Row(c.Key(fmt.Sprintf("qf-d-%d", i))).Padding(8, 10).Gap(8).Radius(7).
									AlignItems(ui.Center).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Cursor(ui.CursorPointer)
								row.Children(func() {
									ui.Text(c, lineText).FontSize(11.5).TextColor(tc.Text).Grow(1)
									ui.Text(c, "Copy").FontSize(10.5).TextColor(tc.Accent)
								})
								if row.Clicked() {
									mygo.Clipboard.WriteText(lineText)
									c.AddToast(ui.Toast{Title: "Copied Diagnostic", Type: "info"})
								}
							}
						})
					})
				}
			})
		})
	})
}
