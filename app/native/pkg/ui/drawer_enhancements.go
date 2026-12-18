package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	mygoeditor "github.com/egoist/mygo/ui/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// OutlineItem represents a symbol or heading extracted from the active buffer.
type OutlineItem struct {
	Kind string // "func", "type", "class", "heading"
	Name string
	Line int // 1-based line number
}

func extractOutlineItems(filename, content string) []OutlineItem {
	if strings.TrimSpace(content) == "" {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(filename))
	lines := strings.Split(content, "\n")
	var out []OutlineItem
	for idx, raw := range lines {
		lineNum := idx + 1
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if ext == ".md" || ext == ".mdx" {
			if strings.HasPrefix(trimmed, "#") {
				title := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
				if title != "" {
					out = append(out, OutlineItem{Kind: "heading", Name: title, Line: lineNum})
				}
			}
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "func "):
			sig := strings.TrimPrefix(trimmed, "func ")
			if i := strings.Index(sig, "{"); i >= 0 {
				sig = sig[:i]
			}
			out = append(out, OutlineItem{Kind: "func", Name: strings.TrimSpace(sig), Line: lineNum})
		case strings.HasPrefix(trimmed, "type ") && (strings.Contains(trimmed, " struct") || strings.Contains(trimmed, " interface")):
			fields := strings.Fields(trimmed)
			if len(fields) >= 2 {
				out = append(out, OutlineItem{Kind: "type", Name: fields[1], Line: lineNum})
			}
		case strings.HasPrefix(trimmed, "export function ") || strings.HasPrefix(trimmed, "function ") || strings.HasPrefix(trimmed, "async function "):
			out = append(out, OutlineItem{Kind: "func", Name: strings.Split(trimmed, "{")[0], Line: lineNum})
		case strings.HasPrefix(trimmed, "export class ") || strings.HasPrefix(trimmed, "class ") || strings.HasPrefix(trimmed, "def "):
			out = append(out, OutlineItem{Kind: "class", Name: strings.TrimSuffix(strings.Split(trimmed, "{")[0], ":"), Line: lineNum})
		}
	}
	return out
}

func (a *AppUI) renderOutlinePane(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	var fileName, content string
	var jumpFn func(line int)

	if a.Editor != nil {
		if doc := a.Editor.ActiveDoc(); doc != nil {
			fileName = doc.RelativePath
			if fileName == "" {
				fileName = filepath.Base(doc.FullPath)
			}
			content = doc.DiskContent
			if doc.Editor != nil && doc.Editor.Buffer != nil {
				content = doc.Editor.Buffer.String()
			}
			docRef := doc
			jumpFn = func(line int) {
				if docRef.Editor != nil {
					docRef.Editor.GoTo(mygoeditor.Pos{Line: max(0, line-1), Col: 0})
				}
			}
		}
	}

	ui.Column(c.Key("drawer-outline-pane")).Grow(1).FillWidth().Padding(10, 12).Gap(8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerList).Width(13).Height(13).TextColor(tc.Accent)
			title := "Code Outline"
			if fileName != "" {
				title = filepath.Base(fileName)
			}
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
		})

		if content == "" {
			ui.Column(c).Padding(24, 8).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "No active file").FontSize(12).FontWeight(500).TextColor(tc.Text)
				ui.Text(c, "Open a file in Editor Mode to browse symbols and headings.").FontSize(11).TextColor(tc.TextMuted)
			})
			return
		}

		var items []OutlineItem
		if a.Editor != nil {
			if doc := a.Editor.ActiveDoc(); doc != nil {
				items = cachedOutlineItemsForDoc(doc, fileName)
			}
		}
		if items == nil {
			items = extractOutlineItems(fileName, content)
		}
		if len(items) == 0 {
			ui.Text(c, "No symbols or headings found").FontSize(11.5).TextColor(tc.TextMuted)
			return
		}

		ui.Scroll(c.Key("outline-scroll")).Grow(1).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for _, it := range items {
					item := it
					row := ui.Row(c.Key(fmt.Sprintf("ol-%d-%s", item.Line, item.Name))).Height(26).Padding(0, 8).Gap(6).
						Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					row.Children(func() {
						badgeColor := tc.Accent
						if item.Kind == "type" || item.Kind == "class" {
							badgeColor = tc.Info
						} else if item.Kind == "heading" {
							badgeColor = tc.Success
						}
						ui.Text(c, item.Kind).FontSize(9.5).FontWeight(600).TextColor(badgeColor)
						ui.Text(c, item.Name).FontSize(11.5).TextColor(tc.Text).Grow(1).SingleLine()
						ui.Text(c, fmt.Sprintf(":%d", item.Line)).FontSize(10).Font("monospace").TextColor(tc.TextMuted)
					})
					if row.Hovered() {
						row.Background(tc.Text.Alpha(0.05))
					}
					if row.Clicked() && jumpFn != nil {
						jumpFn(item.Line)
					}
				}
			})
		})
	})
}

func (a *AppUI) renderTimelinePane(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	if a.TimelineFilter == "" {
		a.TimelineFilter = "all"
	}

	ui.Column(c.Key("drawer-timeline-pane")).Grow(1).FillWidth().Padding(10, 12).Gap(8).Children(func() {
		// Filter pills
		ui.Row(c).Gap(4).Children(func() {
			filters := []struct {
				id, label string
			}{
				{"all", "All"},
				{"files", "Files"},
				{"commands", "Commands"},
				{"errors", "Errors"},
			}
			for _, f := range filters {
				active := a.TimelineFilter == f.id
				bg := tc.Surface
				fg := tc.TextMuted
				if active {
					bg = tc.Accent.Alpha(0.15)
					fg = tc.Accent
				}
				pill := ui.Row(c.Key("tl-f-"+f.id)).Height(22).Padding(0, 8).Radius(6).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(bg).
					BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
				pill.Children(func() {
					ui.Text(c, f.label).FontSize(10.5).FontWeight(600).TextColor(fg)
				})
				if pill.Clicked() {
					a.TimelineFilter = f.id
				}
			}
		})

		var sess *agent.AgentSession
		if a.Agent != nil {
			sess = a.Agent.ActiveSession()
		}
		if sess == nil {
			ui.Text(c, "No active session").FontSize(11.5).TextColor(tc.TextMuted)
			return
		}

		var entries []*agent.ToolExecution
		for _, m := range sess.Messages {
			if m == nil {
				continue
			}
			for _, t := range m.Tools {
				if t == nil {
					continue
				}
				switch a.TimelineFilter {
				case "files":
					if !strings.Contains(strings.ToLower(t.ToolName), "file") && !strings.Contains(strings.ToLower(t.ToolName), "edit") && !strings.Contains(strings.ToLower(t.ToolName), "read") && !strings.Contains(strings.ToLower(t.ToolName), "write") {
						continue
					}
				case "commands":
					if t.Command == "" && !strings.Contains(strings.ToLower(t.ToolName), "command") && !strings.Contains(strings.ToLower(t.ToolName), "bash") {
						continue
					}
				case "errors":
					if t.Status != "error" && t.Status != "failed" {
						continue
					}
				}
				entries = append(entries, t)
			}
		}

		if len(entries) == 0 {
			ui.Text(c, "No matching tool calls in this thread").FontSize(11.5).TextColor(tc.TextMuted)
			return
		}

		ui.Scroll(c.Key("timeline-scroll")).Grow(1).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				for i := len(entries) - 1; i >= 0; i-- {
					t := entries[i]
					dotColor := tc.Success
					if t.Status == "running" {
						dotColor = tc.Accent
					} else if t.Status == "error" || t.Status == "failed" {
						dotColor = tc.Error
					}
					row := ui.Column(c.Key("tl-item-"+t.ID)).Padding(8, 10).Gap(3).Radius(8).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.65))
					row.Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(7, 7).Radius(4).Background(dotColor)
							ui.Text(c, t.ToolName).FontSize(11.5).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
							ui.Text(c, t.Status).FontSize(10).TextColor(tc.TextMuted)
						})
						detail := t.Command
						if detail != "" {
							ui.Text(c, detail).FontSize(10.5).Font("monospace").TextColor(tc.TextMuted).SingleLine()
						}
					})
				}
			})
		})
	})
}

// renderDetectedPortsBar scans the active terminal for localhost/127.0.0.1 URLs
// and renders 1-click pills to open them in the Right Drawer Browser tab.
func (a *AppUI) renderDetectedPortsBar(c *ui.Context, tc theme.ThemeColors) {
	ts := a.displayedTerminal()
	if ts == nil {
		return
	}
	urls := ts.VisibleURLs()
	seen := make(map[string]bool)
	var localURLs []string
	addURL := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			localURLs = append(localURLs, u)
		}
	}
	// Prioritize listeners owned by terminal process trees via core/ports.
	if a.Engine != nil && a.Engine.Ports != nil {
		for _, p := range a.Engine.Ports.Last() {
			addURL(fmt.Sprintf("http://127.0.0.1:%d", p.Port))
		}
	}
	for _, u := range urls {
		lu := strings.ToLower(u)
		if strings.Contains(lu, "localhost:") || strings.Contains(lu, "127.0.0.1:") {
			addURL(u)
		}
	}
	if len(localURLs) == 0 {
		return
	}
	ui.Row(c.Key("detected-ports-bar")).Padding(4, 10).Gap(6).AlignItems(ui.Center).
		Background(tc.Canvas.Alpha(0.35)).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
		ui.Text(c, "Ports:").FontSize(10.5).FontWeight(600).TextColor(tc.TextMuted)
		for _, u := range localURLs {
			target := u
			pill := ui.Row(c.Key("port-"+target)).Height(20).Padding(0, 7).Gap(4).Radius(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
			pill.Children(func() {
				ui.Icon(c, icons.TablerExternalLink).Width(10).Height(10).TextColor(tc.Accent)
				ui.Text(c, target).FontSize(10.5).Font("monospace").TextColor(tc.Accent).SingleLine()
			})
			if pill.Clicked() {
				a.BrowserURLCurrent = target
				a.BrowserURLInput = target
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabBrowser
			}
		}
	})
}

func (a *AppUI) isDrawerTabPinned(kind int) bool {
	if a.PinnedDrawerTabs == nil {
		return false
	}
	return a.PinnedDrawerTabs[kind]
}

func (a *AppUI) toggleDrawerTabPin(kind int) {
	if a.PinnedDrawerTabs == nil {
		a.PinnedDrawerTabs = make(map[int]bool)
	}
	a.PinnedDrawerTabs[kind] = !a.PinnedDrawerTabs[kind]
}
