package ui

// project_search.go renders the ⇧⌘F Search in Project modal: a clean macOS
// Spotlight-inspired floating surface with VSCode search options (Aa, .*, ab,
// Ignore deps, collapsible Include/Exclude & Replace All) and Content / Files
// & Folders / Symbols mode tabs.

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Haslab-dev/RakitKode/search"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// openProjectSearch opens the modal, prefilling the query from the active
// editor selection (≤100 chars) as forge-ade's Mod-Shift-f does.
func (a *AppUI) openProjectSearch() {
	a.ShowProjectSearch = true
	if a.FileSearchMode == "" {
		a.FileSearchMode = "content"
	}
	if a.FileSearchQuery == "" && a.Editor != nil {
		if doc := a.Editor.ActiveDoc(); doc != nil {
			sel := doc.Editor.Selection()
			start, end := sel.Anchor, sel.Head
			if start > end {
				start, end = end, start
			}
			if end > start && end-start <= 100 {
				text := doc.Editor.Buffer.String()
				if end <= len(text) {
					a.FileSearchQuery = strings.TrimSpace(text[start:end])
				}
			}
		}
	}
	if strings.TrimSpace(a.FileSearchQuery) != "" {
		a.ContentHitsAt = ""
		a.SymbolSearchAt = ""
		a.runEditorSearch()
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// renderProjectSearchModal draws the Spotlight-style centered search modal with
// VSCode search toggles and collapsible filters/replace.
func (a *AppUI) renderProjectSearchModal(c *ui.Context) {
	if !a.ShowProjectSearch {
		return
	}
	tc := a.ThemeMgr.Colors()

	a.modal(c, &a.ShowProjectSearch, func() {
		panel := ui.Column(c.Key("ps-modal-panel")).Width(680).MaxHeight(560).Radius(18).
			Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).Clip().
			Shadow(0, 28, 80, -20, tc.ShadowLg)
		panel.Children(func() {
			// 1. Spotlight Search Bar: large borderless input + inline VSCode option toggles
			ui.Row(c.Key("ps-spotlight-bar")).Height(52).Padding(0, 16).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				if a.FileSearchBusy {
					ui.Spinner(c).Size(16, 16).Label("")
				} else {
					ui.Icon(c, icons.TablerSearch).Width(17).Height(17).TextColor(tc.TextMuted)
				}
				ph := "Search in project..."
				switch a.FileSearchMode {
				case "files":
					ph = "Search files & folders..."
				case "symbols":
					ph = "Search symbols (func, struct, type)..."
				}
				in := ui.TextInputBase(c.Key("ps-query"), &a.FileSearchQuery).
					Placeholder(ph).FontSize(15).TextColor(tc.Text).Grow(1).AutoFocus()
				if in.Changed() {
					a.scheduleEditorSearch()
				}
				if in.Submitted() {
					a.runEditorSearch()
				}

				if strings.TrimSpace(a.FileSearchQuery) != "" {
					clr := ui.Row(c.Key("ps-clear")).Size(20, 20).Radius(10).AlignItems(ui.Center).Justify(ui.Center).
						Background(tc.Text.Alpha(0.08)).Cursor(ui.CursorPointer).Tooltip("Clear query")
					clr.Children(func() {
						ui.Icon(c, icons.TablerX).Width(11).Height(11).TextColor(tc.TextMuted)
					})
					if clr.Clicked() {
						a.FileSearchQuery = ""
						a.ContentHits = nil
						a.FileSearchHits = nil
						a.SymbolSearchHits = nil
						a.ContentHitsAt = ""
						a.SymbolSearchAt = ""
						a.FileSearchBusy = false
					}
				}

				// VSCode inline search toggles (only relevant for Content mode)
				if a.FileSearchMode == "" || a.FileSearchMode == "content" {
					ui.Box(c).Size(1, 18).Background(tc.BorderSubtle)
					a.renderSearchToggle(c, tc, "Aa", "Match Case", &a.FileSearchCase)
					a.renderSearchToggle(c, tc, ".*", "Regular Expression", &a.FileSearchRegex)
					a.renderSearchToggle(c, tc, "ab", "Match Whole Word", &a.FileSearchWholeWord)

					filterBtn := ui.Row(c.Key("ps-toggle-details")).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
						Cursor(ui.CursorPointer).Tooltip("Toggle Filters & Replace")
					if a.FileSearchDetailsOpen || a.FileSearchReplaceOpen {
						filterBtn.Background(tc.Accent.Alpha(0.16))
					} else if filterBtn.Hovered() {
						filterBtn.Background(tc.Text.Alpha(0.06))
					}
					filterBtn.Children(func() {
						col := tc.IconMuted
						if a.FileSearchDetailsOpen || a.FileSearchReplaceOpen {
							col = tc.Accent
						}
						ui.Icon(c, icons.TablerDots).Width(14).Height(14).TextColor(col)
					})
					if filterBtn.Clicked() {
						next := !(a.FileSearchDetailsOpen || a.FileSearchReplaceOpen)
						a.FileSearchDetailsOpen = next
						a.FileSearchReplaceOpen = next
					}
				}
			})

			// 2. Mode Pills Row (Spotlight location/scope style)
			ui.Row(c.Key("ps-mode-strip")).Height(38).Padding(0, 16).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface.Alpha(0.5)).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
				psModePill := func(id, lbl string, ic *ui.SVG) {
					active := (id == "content" && (a.FileSearchMode == "" || a.FileSearchMode == "content")) || a.FileSearchMode == id
					p := ui.Row(c.Key("ps-mode-"+id)).Height(24).Radius(999).Padding(0, 10).Gap(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
					if active {
						p.Background(tc.Accent.Alpha(0.16)).BorderColor(tc.Accent.Alpha(0.45))
					} else {
						p.Background(tc.Surface).BorderColor(tc.Border)
					}
					p.Children(func() {
						col := tc.TextMuted
						if active {
							col = tc.Accent
						}
						ui.Icon(c, ic).Width(12).Height(12).TextColor(col)
						ui.Text(c, lbl).FontSize(11.5).FontWeight(500).TextColor(col)
					})
					if p.Hovered() && !active {
						p.Background(tc.SurfaceRaised)
					}
					if p.Clicked() {
						a.FileSearchMode = id
						a.ContentHitsAt = ""
						a.SymbolSearchAt = ""
						a.runEditorSearch()
					}
				}
				psModePill("content", "Content", icons.TablerFileText)
				psModePill("files", "Files & Folders", icons.TablerFolder)
				psModePill("symbols", "Symbols", icons.TablerSymbol)

				ui.Box(c).Grow(1)

				// Status count on the right
				switch a.FileSearchMode {
				case "files":
					if len(a.FileSearchHits) > 0 {
						ui.Text(c, fmt.Sprintf("%d items", len(a.FileSearchHits))).FontSize(11).TextColor(tc.TextMuted)
					}
				case "symbols":
					if len(a.SymbolSearchHits) > 0 {
						ui.Text(c, fmt.Sprintf("%d symbols", len(a.SymbolSearchHits))).FontSize(11).TextColor(tc.TextMuted)
					}
				default:
					if len(a.ContentHits) > 0 {
						ui.Text(c, fmt.Sprintf("%d matches", len(a.ContentHits))).FontSize(11).TextColor(tc.TextMuted)
					}
				}
			})

			// 3. Collapsible VSCode Filters & Replace Bar
			if (a.FileSearchMode == "" || a.FileSearchMode == "content") && (a.FileSearchDetailsOpen || a.FileSearchReplaceOpen) {
				ui.Column(c.Key("ps-vscode-details")).Padding(10, 16).Gap(8).
					Background(tc.Surface.Alpha(0.7)).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Include").FontSize(11).TextColor(tc.TextMuted).Width(48)
						ui.Row(c).Height(26).Radius(6).Padding(0, 8).AlignItems(ui.Center).
							Background(tc.Input).BorderWidth(1).BorderColor(tc.Border).Grow(1).Children(func() {
							globIn := ui.TextInputBase(c.Key("ps-include"), &a.FileSearchGlob).
								Placeholder("e.g. *.go, src/**").FontSize(11.5).TextColor(tc.Text).Grow(1)
							if globIn.Changed() {
								a.scheduleEditorSearch()
							}
							if globIn.Submitted() {
								a.runEditorSearch()
							}
						})
						ui.Text(c, "Exclude").FontSize(11).TextColor(tc.TextMuted).Padding(0, 0, 0, 6)
						ui.Row(c).Height(26).Radius(6).Padding(0, 8).AlignItems(ui.Center).
							Background(tc.Input).BorderWidth(1).BorderColor(tc.Border).Grow(1).Children(func() {
							excIn := ui.TextInputBase(c.Key("ps-exclude"), &a.FileSearchExclude).
								Placeholder("e.g. *.min.js, gen/**").FontSize(11.5).TextColor(tc.Text).Grow(1)
							if excIn.Changed() {
								a.scheduleEditorSearch()
							}
							if excIn.Submitted() {
								a.runEditorSearch()
							}
						})
						useDef := !a.FileSearchNoDefaultExcludes
						defBtn := ui.Row(c.Key("ps-def-excl")).Height(26).Radius(6).Padding(0, 8).AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
						if useDef {
							defBtn.Background(tc.Accent.Alpha(0.14)).BorderColor(tc.Accent.Alpha(0.35))
						} else {
							defBtn.Background(tc.Surface).BorderColor(tc.Border)
						}
						defBtn.Tooltip("Exclude default dependency & build folders")
						defBtn.Children(func() {
							ui.Text(c, "Ignore deps").FontSize(10.5).FontWeight(500).TextColor(tc.Text)
						})
						if defBtn.Clicked() {
							a.FileSearchNoDefaultExcludes = !a.FileSearchNoDefaultExcludes
							a.runEditorSearch()
						}
					})

					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Replace").FontSize(11).TextColor(tc.TextMuted).Width(48)
						ui.Row(c).Height(26).Radius(6).Padding(0, 8).AlignItems(ui.Center).
							Background(tc.Input).BorderWidth(1).BorderColor(tc.Border).Grow(1).Children(func() {
							ui.TextInputBase(c.Key("ps-replace"), &a.FileSearchReplace).
								Placeholder("Replace with...").FontSize(11.5).TextColor(tc.Text).Grow(1)
						})
						repBtn := ui.Row(c.Key("ps-replace-all")).Height(26).Radius(6).Padding(0, 10).AlignItems(ui.Center).
							Background(tc.Warning.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.4)).Cursor(ui.CursorPointer)
						repBtn.Children(func() {
							ui.Text(c, "Replace All").FontSize(11).FontWeight(600).TextColor(tc.Warning)
						})
						if repBtn.Clicked() && !a.FileSearchBusy && strings.TrimSpace(a.FileSearchQuery) != "" {
							a.runEditorReplaceAll()
						}
					})
				})
			}

			// 4. Clean Spotlight Result List or Empty/Hint State
			qTrim := strings.TrimSpace(a.FileSearchQuery)
			if qTrim == "" {
				ui.Column(c.Key("ps-empty-hints")).Padding(22, 24).Gap(10).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerSearch).Width(16).Height(16).TextColor(tc.Accent)
						ui.Text(c, "Search across your workspace").FontSize(13).FontWeight(600).TextColor(tc.Text)
					})
					ui.Text(c, "Switch between Content grep, Files & Folders, or workspace Symbols. Use Aa, .*, and ab for VSCode-style matching.").
						FontSize(12).TextColor(tc.TextMuted)
				})
			} else {
				results := ui.Scroll(c.Key("ps-results-scroll")).Grow(1).MaxHeight(380)
				results.Children(func() {
					col := ui.Column(c).Padding(8, 10).Gap(2)
					col.Children(func() {
						switch a.FileSearchMode {
						case "files":
							if len(a.FileSearchHits) == 0 && !a.FileSearchBusy {
								ui.Text(c, "No matching files or folders").FontSize(12).TextColor(tc.TextMuted).Padding(12, 8)
								return
							}
							for i, h := range a.FileSearchHits {
								hit := h
								isDir := strings.HasSuffix(hit.Path, "/")
								row := ui.Row(c.Key(fmt.Sprintf("ps-file-%d-%s", i, hit.Path))).Height(30).Radius(8).
									Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								row.Children(func() {
									if isDir {
										ui.Icon(c, icons.TablerFolder).Width(14).Height(14).TextColor(tc.Accent)
									} else {
										icons.RenderFileIcon(c, hit.Path, 14, tc.IconMuted)
									}
									ui.Text(c, filepath.Base(strings.TrimSuffix(hit.Path, "/"))).FontSize(12.5).FontWeight(500).TextColor(tc.Text).SingleLine()
									if dir := filepath.Dir(strings.TrimSuffix(hit.Path, "/")); dir != "." && dir != "" {
										ui.Text(c, dir).FontSize(11).TextColor(tc.TextMuted).Grow(1).SingleLine()
									}
								})
								if row.Hovered() {
									row.Background(tc.Text.Alpha(0.06))
								}
								if row.Clicked() {
									if isDir {
										dirRel := strings.TrimSuffix(hit.Path, "/")
										a.ExpandedFileTreeFolders[dirRel] = true
										a.ShowProjectSearch = false
										a.ShowRightDrawer = true
										a.RightDrawerTab = RightTabFiles
									} else {
										a.ShowProjectSearch = false
										a.openSearchResultChecked(hit.Path, 0, "")
									}
								}
							}
						case "symbols":
							if len(a.SymbolSearchHits) == 0 && !a.FileSearchBusy {
								ui.Text(c, "No matching symbols").FontSize(12).TextColor(tc.TextMuted).Padding(12, 8)
								return
							}
							for i, sym := range a.SymbolSearchHits {
								s := sym
								row := ui.Row(c.Key(fmt.Sprintf("ps-sym-%d-%s-%d", i, s.Path, s.Line))).Height(30).Radius(8).
									Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								row.Children(func() {
									ui.Icon(c, icons.TablerSymbol).Width(14).Height(14).TextColor(tc.Accent)
									ui.Text(c, truncRunes(s.Content, 68)).FontSize(12.5).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
									ui.Text(c, fmt.Sprintf("%s:%d", filepath.Base(s.Path), s.Line)).FontSize(11).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine()
								})
								if row.Hovered() {
									row.Background(tc.Text.Alpha(0.06))
								}
								if row.Clicked() {
									a.ShowProjectSearch = false
									a.openSearchResultChecked(s.Path, s.Line, a.FileSearchQuery)
								}
							}
						default:
							if len(a.ContentHits) == 0 && !a.FileSearchBusy {
								ui.Text(c, "No matches").FontSize(12).TextColor(tc.TextMuted).Padding(12, 8)
								return
							}
							grouped := map[string][]search.RankedResult{}
							var paths []string
							for _, h := range a.ContentHits {
								if _, ok := grouped[h.Path]; !ok {
									paths = append(paths, h.Path)
								}
								grouped[h.Path] = append(grouped[h.Path], h)
							}
							sort.Strings(paths)
							for _, p := range paths {
								p := p
								hits := grouped[p]
								ui.Row(c.Key("ps-h-"+p)).Height(28).Radius(6).Padding(0, 8).Gap(6).
									AlignItems(ui.Center).Children(func() {
									icons.RenderFileIcon(c, p, 13, tc.IconMuted)
									ui.Text(c, filepath.Base(p)).FontSize(12).FontWeight(600).TextColor(tc.Text).SingleLine()
									if d := filepath.Dir(p); d != "." && d != "" {
										ui.Text(c, d).FontSize(10.5).TextColor(tc.TextMuted).Grow(1).SingleLine()
									} else {
										ui.Box(c).Grow(1)
									}
									ui.Text(c, fmt.Sprintf("%d", len(hits))).FontSize(10.5).TextColor(tc.TextMuted)
								})
								for j, h := range hits {
									j, h := j, h
									row := ui.Row(c.Key(fmt.Sprintf("ps-%s-%d", p, j))).Height(26).Radius(6).
										Padding(0, 8, 0, 26).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
									row.Children(func() {
										ui.Text(c, fmt.Sprintf("%d", h.Line)).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted).Width(36)
										ui.Text(c, truncRunes(h.Content, 80)).FontSize(11.5).Font(theme.FontMono).TextColor(tc.Text).Grow(1).SingleLine()
									})
									if row.Hovered() {
										row.Background(tc.Text.Alpha(0.05))
									}
									if row.Clicked() {
										a.ShowProjectSearch = false
										a.openSearchResultChecked(p, h.Line, a.FileSearchQuery)
									}
								}
							}
						}
					})
				})
			}

			// 5. Minimal Spotlight Footer
			ui.Row(c.Key("ps-footer")).Height(30).Padding(0, 16).Gap(12).AlignItems(ui.Center).
				Background(tc.Surface.Alpha(0.45)).BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
				if a.SearchStatusMsg != "" {
					ui.Text(c, a.SearchStatusMsg).FontSize(11).TextColor(tc.Success)
				}
				ui.Box(c).Grow(1)
				ui.Text(c, "⏎ search").FontSize(10.5).TextColor(tc.TextMuted)
				ui.Text(c, "esc close").FontSize(10.5).TextColor(tc.TextMuted)
			})
		})
	})
}
