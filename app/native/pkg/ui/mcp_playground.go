package ui

import (
	"encoding/json"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// OpenMCPPlaygroundModal opens the interactive MCP tool testing dialog.
func (a *AppUI) OpenMCPPlaygroundModal() {
	if a.MCPPlaygroundArgs == "" {
		a.MCPPlaygroundArgs = "{}"
	}
	a.MCPPlaygroundOutput = ""
	a.ShowMCPPlaygroundModal = true
}

func (a *AppUI) renderMCPPlaygroundModal(c *ui.Context) {
	if !a.ShowMCPPlaygroundModal {
		return
	}
	tc := a.ThemeMgr.Colors()
	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowMCPPlaygroundModal = false
		return
	}

	a.modal(c, &a.ShowMCPPlaygroundModal, func() {
		card := ui.Column(c.Key("mcp-play-card")).Width(580).MaxHeight(520).
			Radius(14).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Clip()
		card.Children(func() {
			ui.Row(c).Padding(14, 18).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Icon(c, icons.TablerPlug).Width(15).Height(15).TextColor(tc.Accent)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "MCP Tool Playground").FontSize(14).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, "Validate tool names and JSON arguments before running in an agent turn").FontSize(11.5).TextColor(tc.TextMuted)
				})
				closeBtn := ui.Row(c.Key("mcp-play-close")).Size(26, 26).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(13).Height(13).TextColor(tc.TextMuted)
				})
				if closeBtn.Clicked() {
					a.ShowMCPPlaygroundModal = false
				}
			})

			ui.Column(c).Padding(14, 18).Gap(10).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					ui.TextInput(c.Key("mcp-play-server"), &a.MCPPlaygroundServer).
						Placeholder("Server name (e.g. filesystem)").Grow(1).Height(32).Padding(0, 10).
						Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)
					ui.TextInput(c.Key("mcp-play-tool"), &a.MCPPlaygroundTool).
						Placeholder("Tool name (e.g. read_file)").Grow(1).Height(32).Padding(0, 10).
						Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)
				})

				ui.TextAreaBase(c.Key("mcp-play-args"), &a.MCPPlaygroundArgs).Lines(3, 5).
					Placeholder(`{"path": "README.md"}`).Padding(8, 10).
					Radius(8).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).FontSize(12)

				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					runBtn := ui.Row(c.Key("mcp-play-run")).Height(30).Padding(0, 14).Gap(6).Radius(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
					runBtn.Children(func() {
						ui.Icon(c, icons.TablerPlayerPlay).Width(12).Height(12).TextColor(tc.Surface)
						ui.Text(c, "Test Payload").FontSize(12).FontWeight(600).TextColor(tc.Surface)
					})
					if runBtn.Clicked() {
						var parsed any
						if err := json.Unmarshal([]byte(a.MCPPlaygroundArgs), &parsed); err != nil {
							a.MCPPlaygroundOutput = "Invalid JSON arguments: " + err.Error()
							return
						}
						pretty, _ := json.MarshalIndent(map[string]any{
							"server": strings.TrimSpace(a.MCPPlaygroundServer),
							"tool":   strings.TrimSpace(a.MCPPlaygroundTool),
							"args":   parsed,
							"status": "validated",
						}, "", "  ")
						a.MCPPlaygroundOutput = string(pretty)
					}
				})

				if a.MCPPlaygroundOutput != "" {
					ui.Column(c.Key("mcp-play-out")).Padding(10).Radius(8).
						Background(tc.Canvas.Alpha(0.55)).BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.Text(c, a.MCPPlaygroundOutput).FontSize(11.5).Font(theme.FontMono).TextColor(tc.Text)
					})
				}
			})
		})
	})
}
