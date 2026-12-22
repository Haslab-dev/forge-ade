package ui

// editor_search.go upgrades the editor Search activity to the webview's
// ProjectSearchModal parity: filename and content modes with regex /
// case-sensitivity / whole-word toggles, include-glob filter, and a
// replace-all row — powered by the shared RakitKode search manager.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/Haslab-dev/RakitKode/gitignore"
	rkignore "github.com/Haslab-dev/RakitKode/ignore"
	"github.com/Haslab-dev/RakitKode/search"
	"github.com/egoist/mygo/ui"
	mygoeditor "github.com/egoist/mygo/ui/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/fuzzy"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/palette"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/app/native/pkg/workspace"
)

func workspaceSearchOpts(query, include, exclude string, useDefExcl, matchCase, useRegex, wholeWord bool) workspace.FileSearchOptions {
	return workspace.FileSearchOptions{
		Query:              query,
		Include:            include,
		Exclude:            exclude,
		UseDefaultExcludes: useDefExcl,
		MatchCase:          matchCase,
		UseRegex:           useRegex,
		MatchWholeWord:     wholeWord,
	}
}

// truncRunes cuts s to at most max runes so multi-byte UTF-8 is never split
// mid-rune (thread_find.go's preview pattern).
func truncRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// editorSearchResultCount returns the active search mode's result count.
func (a *AppUI) editorSearchResultCount() int {
	switch a.FileSearchMode {
	case "symbols":
		return len(a.SymbolSearchHits)
	case "content":
		return len(a.ContentHits)
	default:
		return len(a.FileSearchHits)
	}
}

// validateEditorSearchRegex checks regex syntax when regex mode is enabled.
func (a *AppUI) validateEditorSearchRegex() string {
	if !a.FileSearchRegex {
		return ""
	}
	q := strings.TrimSpace(a.FileSearchQuery)
	if q == "" {
		return ""
	}
	pattern := q
	if !a.FileSearchCase {
		pattern = "(?i)" + pattern
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return err.Error()
	}
	return ""
}

// renderFileSearch draws the Search side pane of the editor activity bar.
func (a *AppUI) renderFileSearch(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	ui.Row(c).Height(36).Padding(0, 12).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Text(c, "SEARCH").FontSize(11).FontWeight(600).LetterSpacing(0.6).TextColor(tc.TextMuted)
		ui.Box(c).Grow(1)
		if count := a.editorSearchResultCount(); count > 0 {
			ui.Text(c, fmt.Sprintf("%d results", count)).FontSize(10).TextColor(tc.TextMuted)
		}
		if a.FileSearchBusy {
			ui.Spinner(c).Size(12, 12).Label("Searching")
		}
	})

	// Mode segmented control: Files | Symbols | Content.
	if a.FileSearchMode == "" {
		a.FileSearchMode = "files"
	}
	ui.Row(c).Padding(6, 10, 4, 10).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).Height(28).Radius(8).Padding(2).Gap(2).Background(tc.ToolbarControl).Children(func() {
			for _, m := range []struct{ id, label, tip string }{
				{"files", "Files", "Fuzzy search file & folder paths"},
				{"symbols", "Symbols", "Search functions, structs, types & headings (⇧⌘O)"},
				{"content", "Content", "Full-text / regex search across files (⇧⌘F)"},
			} {
				m := m
				active := a.FileSearchMode == m.id
				b := ui.Row(c.Key("fsmode-"+m.id)).Grow(1).Height(24).Radius(6).Padding(0, 6).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(m.tip)
				b.Children(func() {
					col := tc.TextMuted
					w := 500
					if active {
						col = tc.Text
						w = 600
					}
					ui.Text(c, m.label).FontSize(11).FontWeight(w).TextColor(col).SingleLine()
				})
				if active {
					b.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.8))
				} else if b.Hovered() {
					b.Background(tc.Text.Alpha(0.05))
				}
				if b.Clicked() {
					a.FileSearchMode = m.id
					a.ContentHitsAt = "" // re-run under the new mode
					a.SymbolSearchAt = ""
					a.FileSearchError = ""
					a.runEditorSearch()
				}
			}
		})
	})

	// Query row + clear button + VS Code "..." details toggle.
	ph := "Search files... (⏎)"
	switch a.FileSearchMode {
	case "symbols":
		ph = "Search symbols (func, type)... (⏎)"
	case "content":
		if a.FileSearchRegex {
			ph = "Regex pattern... (e.g. func\\s+\\w+)"
		} else {
			ph = "Search in files... (⏎)"
		}
	}
	ui.Row(c).Padding(4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).Height(28).Radius(7).Padding(0, 8).Gap(6).AlignItems(ui.Center).
			Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
			ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.IconMuted).Shrink(0)
			in := ui.TextInputBase(c.Key("fs-query-input"), &a.FileSearchQuery).Placeholder(ph).Grow(1).FontSize(11.5)
			if in.Changed() {
				a.scheduleEditorSearch()
			}
			if in.Submitted() {
				a.runEditorSearch()
			}
			if a.FileSearchQuery != "" {
				clr := ui.Row(c.Key("fs-query-clear")).Size(16, 16).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
					Cursor(ui.CursorPointer).Tooltip("Clear search")
				clr.Children(func() {
					ui.Icon(c, icons.TablerX).Width(10).Height(10).TextColor(tc.IconMuted)
				})
				if clr.Clicked() {
					a.FileSearchQuery = ""
					a.FileSearchError = ""
					a.runEditorSearch()
				}
			}
		})
		detBtn := ui.Row(c.Key("fs-details-tog")).Size(24, 24).Radius(6).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
		if a.FileSearchDetailsOpen || a.FileSearchGlob != "" || a.FileSearchExclude != "" {
			detBtn.Background(tc.Accent.Alpha(0.16)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
		} else {
			detBtn.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
		}
		detBtn.Tooltip("Toggle Search Details (files to include / exclude)")
		detBtn.Children(func() {
			ui.Text(c, "…").FontSize(11).FontWeight(600)
		})
		if detBtn.Clicked() {
			a.FileSearchDetailsOpen = !a.FileSearchDetailsOpen
		}
	})

	if a.FileSearchMode == "content" && a.FileSearchError != "" {
		ui.Row(c.Key("fs-regex-error")).Margin(2, 10, 2, 10).Padding(5, 8).Radius(6).Gap(5).AlignItems(ui.Center).
			Background(tc.Error.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.35)).Children(func() {
			ui.Icon(c, icons.TablerAlertTriangle).Width(12).Height(12).TextColor(tc.Error).Shrink(0)
			ui.Text(c, "Invalid regex: "+a.FileSearchError).FontSize(10.5).TextColor(tc.Error).Grow(1)
		})
	}

	// Options row (content mode): Aa | .* | ab toggles.
	if a.FileSearchMode == "content" {
		ui.Row(c).Padding(2, 10).Gap(4).AlignItems(ui.Center).Children(func() {
			a.renderSearchToggle(c, tc, "Aa", "Match case", &a.FileSearchCase)
			a.renderSearchToggle(c, tc, ".*", "Regular expression", &a.FileSearchRegex)
			a.renderSearchToggle(c, tc, "ab", "Match whole word", &a.FileSearchWholeWord)
			ui.Box(c).Grow(1)
			useDef := !a.FileSearchNoDefaultExcludes
			defBtn := ui.Row(c.Key("fs-def-excl")).Height(22).Radius(5).Padding(0, 7).Gap(4).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
			if useDef {
				defBtn.Background(tc.Accent.Alpha(0.14)).BorderColor(tc.Accent.Alpha(0.35))
			} else {
				defBtn.Background(tc.Surface).BorderColor(tc.Border)
			}
			defBtn.Tooltip("Exclude default dependency & build folders (node_modules, Pods, .gradle, vendor, target, dist, etc.)")
			defBtn.Children(func() {
				ui.Text(c, "Ignore deps").FontSize(10).FontWeight(500).TextColor(tc.Text)
			})
			if defBtn.Clicked() {
				a.FileSearchNoDefaultExcludes = !a.FileSearchNoDefaultExcludes
				a.runEditorSearch()
			}
		})
	}

	// VS Code-style Include & Exclude rows (both Files and Content modes).
	if a.FileSearchDetailsOpen {
		ui.Column(c).Padding(2, 10, 4, 10).Gap(4).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "files to include").FontSize(10).TextColor(tc.TextMuted)
				incIn := ui.TextInput(c, &a.FileSearchGlob).Placeholder("e.g. *.go, src/**").FillWidth().FontSize(11).Height(22)
				if incIn.Changed() {
					a.scheduleEditorSearch()
				}
				if incIn.Submitted() {
					a.runEditorSearch()
				}
			})
			ui.Column(c).Gap(2).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "files to exclude").FontSize(10).TextColor(tc.TextMuted).Grow(1)
					if a.FileSearchMode != "content" {
						useDef := !a.FileSearchNoDefaultExcludes
						defBtn := ui.Row(c.Key("fs-def-excl-f")).Height(18).Radius(4).Padding(0, 6).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
						if useDef {
							defBtn.Background(tc.Accent.Alpha(0.14)).BorderColor(tc.Accent.Alpha(0.35))
						} else {
							defBtn.Background(tc.Surface).BorderColor(tc.Border)
						}
						defBtn.Tooltip("Exclude default dependency & build folders")
						defBtn.Children(func() {
							ui.Text(c, "Ignore deps").FontSize(9.5).TextColor(tc.Text)
						})
						if defBtn.Clicked() {
							a.FileSearchNoDefaultExcludes = !a.FileSearchNoDefaultExcludes
							a.runEditorSearch()
						}
					}
				})
				excIn := ui.TextInput(c, &a.FileSearchExclude).Placeholder("e.g. *.min.js, **/generated/**").FillWidth().FontSize(11).Height(22)
				if excIn.Changed() {
					a.scheduleEditorSearch()
				}
				if excIn.Submitted() {
					a.runEditorSearch()
				}
			})
		})
	}

	if a.FileSearchMode == "content" {
		// Replace row.
		chev := icons.TablerChevronRight
		if a.FileSearchReplaceOpen {
			chev = icons.TablerChevronDown
		}
		ui.Row(c).Padding(2, 10).Gap(4).AlignItems(ui.Center).Children(func() {
			chevBtn := IconButton(c, tc, chev, 12)
			if chevBtn.Clicked() {
				a.FileSearchReplaceOpen = !a.FileSearchReplaceOpen
			}
			if a.FileSearchReplaceOpen {
				repIn := ui.TextInput(c, &a.FileSearchReplace).Placeholder("Replace").Grow(1).FontSize(11).Height(22)
				repBtn := ui.Row(c.Key("replace-all")).Height(22).Radius(6).Padding(0, 8).AlignItems(ui.Center).
					Background(tc.Warning.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.4)).Cursor(ui.CursorPointer)
				repBtn.Children(func() {
					ui.Text(c, "Replace All").FontSize(10).FontWeight(600).TextColor(tc.Warning)
				})
				if (repBtn.Clicked() || repIn.Submitted()) && !a.FileSearchBusy && strings.TrimSpace(a.FileSearchQuery) != "" {
					a.runEditorReplaceAll()
				}
			}
		})
	}

	// Content mode results: grouped by file (RankedResult has Line+Content).
	if a.FileSearchMode == "content" {
		a.renderContentSearchResults(c, tc)
		return
	}
	if a.FileSearchMode == "symbols" {
		a.renderSymbolSearchResults(c, tc)
		return
	}

	if len(a.FileSearchHits) == 0 {
		ui.Column(c).Grow(1).Center().Gap(6).Padding(20).Children(func() {
			ui.Icon(c, icons.TablerSearch).Width(28).Height(28).TextColor(tc.IconMuted)
			q := strings.TrimSpace(a.FileSearchQuery)
			if q != "" {
				ui.Text(c, "No results for \""+q+"\"").FontSize(12).TextColor(tc.TextMuted).MaxWidth(200)
			} else {
				ui.Text(c, "Type at least 1 character").FontSize(12).TextColor(tc.TextMuted)
				ui.Text(c, "Searches across all workspace files").FontSize(11).TextColor(tc.TextMuted)
			}
		})
		return
	}

	// Filename results: single clickable row per file.
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(2, 6).Gap(2).Children(func() {
			seen := make(map[string]bool)
			for i, hit := range a.FileSearchHits {
				i, hit := i, hit
				if seen[hit.Path] {
					continue
				}
				seen[hit.Path] = true
				row := ui.Row(c.Key(fmt.Sprintf("fsh-%d", i))).Height(24).Radius(4).
					Padding(0, 8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				row.Children(func() {
					icons.RenderFileIcon(c, hit.Path, 13, tc.IconMuted)
					ui.Text(c, filepath.Base(hit.Path)).FontSize(11).FontWeight(600).SingleLine()
					dir := filepath.Dir(hit.Path)
					if dir != "." {
						ui.Text(c, dir).FontSize(10).TextColor(tc.TextMuted).Grow(1).SingleLine()
					} else {
						ui.Box(c).Grow(1)
					}
				})
				if a.SelectedFile == hit.Path {
					row.Background(tc.Accent.Alpha(0.08))
				} else if row.Hovered() {
					row.Background(tc.Text.Alpha(0.04))
				}
				if row.Clicked() {
					a.openSearchResultChecked(hit.Path, hit.Line, a.FileSearchQuery)
				}
			}
		})
	})
}

// renderSearchToggle draws one Aa / .* / ab option toggle.
func (a *AppUI) renderSearchToggle(c *ui.Context, tc theme.ThemeColors, label, tip string, flag *bool) {
	b := ui.Row(c.Key("stog-"+label+tip)).Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center)
	b.Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(600)
	})
	if *flag {
		b.Background(tc.Accent.Alpha(0.16)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
	} else {
		b.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
	}
	b.Tooltip(tip)
	if b.Clicked() {
		*flag = !*flag
		a.runEditorSearch()
	}
}

// scheduleEditorSearch debounces typing (80ms) and cancels any in-flight scan
// immediately so rapid keystrokes never stall waiting for UI-thread timer dispatch.
func (a *AppUI) scheduleEditorSearch() {
	a.runEditorSearchWithDelay(80 * time.Millisecond)
}

// runEditorSearch executes the active mode's search immediately off the render path.
func (a *AppUI) runEditorSearch() {
	a.runEditorSearchWithDelay(0)
}

func (a *AppUI) runEditorSearchWithDelay(delay time.Duration) {
	if a.searchDebounce != nil {
		a.searchDebounce.Stop()
		a.searchDebounce = nil
	}
	if a.searchCancel != nil {
		a.searchCancel()
		a.searchCancel = nil
	}
	a.searchSeq++
	seq := a.searchSeq

	query := strings.TrimSpace(a.FileSearchQuery)
	useDefExcl := !a.FileSearchNoDefaultExcludes
	includeGlob := strings.TrimSpace(a.FileSearchGlob)
	excludeGlob := strings.TrimSpace(a.FileSearchExclude)

	if len(query) < 1 {
		a.FileSearchHits = nil
		a.ContentHits = nil
		a.SymbolSearchHits = nil
		a.ContentHitsAt = ""
		a.SymbolSearchAt = ""
		a.FileSearchError = ""
		a.FileSearchBusy = false
		return
	}

	ws := a.activeExplorerWorkspace()
	if ws == nil {
		a.FileSearchHits = nil
		a.ContentHits = nil
		a.SymbolSearchHits = nil
		a.ContentHitsAt = ""
		a.SymbolSearchAt = ""
		a.FileSearchError = ""
		a.FileSearchBusy = false
		return
	}

	if a.FileSearchMode == "symbols" {
		a.FileSearchError = ""
		signature := fmt.Sprintf("symbols|%s|%s", ws.RootDir, query)
		if signature == a.SymbolSearchAt {
			a.FileSearchBusy = false
			return
		}
		a.SymbolSearchAt = signature
		a.FileSearchBusy = true
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		a.searchCancel = cancel
		var symFn func(string, int) ([]palette.SymbolHit, error)
		if a.Palette != nil {
			symFn = a.Palette.SearchSymbols
		}
		go func() {
			defer cancel()
			if delay > 0 {
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return
				}
			}
			var hits []palette.SymbolHit
			if symFn != nil {
				hits, _ = symFn(query, 40)
			}
			wasCancelled := ctx.Err() != nil
			a.runOnUI(func() {
				if a.searchSeq == seq && !wasCancelled {
					a.SymbolSearchHits = hits
					a.FileSearchBusy = false
				}
				if a.Window != nil {
					a.Window.Invalidate()
				}
			})
		}()
		return
	}

	if a.FileSearchMode == "files" {
		signature := fmt.Sprintf("files|%s|%d|%s|%s|%s", ws.RootDir, ws.SnapshotVersion(), query, includeGlob, excludeGlob)
		if signature == a.ContentHitsAt {
			a.FileSearchBusy = false
			return
		}
		a.ContentHitsAt = signature
		files := ws.SnapshotFiles()
		type scoredFile struct {
			hit   workspace.FileSearchHit
			score float64
		}
		var scored []scoredFile
		seenDirs := make(map[string]bool)
		for _, f := range files {
			rel := filepath.ToSlash(f.RelativePath)
			// Also include matching parent folders so folders are searchable.
			dir := filepath.ToSlash(filepath.Dir(rel))
			for dir != "" && dir != "." {
				if !seenDirs[dir] {
					seenDirs[dir] = true
					if m := fuzzy.ScoreFilePath(query, dir); m != nil {
						scored = append(scored, scoredFile{
							hit: workspace.FileSearchHit{
								Path: dir + "/",
								Text: dir + "/",
							},
							score: m.Score + 0.5,
						})
					}
				}
				parent := filepath.ToSlash(filepath.Dir(dir))
				if parent == dir {
					break
				}
				dir = parent
			}
			if f.IsDir {
				continue
			}
			if m := fuzzy.ScoreFilePath(query, rel); m != nil {
				scored = append(scored, scoredFile{
					hit: workspace.FileSearchHit{
						Path: f.RelativePath,
						Text: f.RelativePath,
					},
					score: m.Score,
				})
			}
		}
		sort.Slice(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
		if len(scored) > 100 {
			scored = scored[:100]
		}
		hits := make([]workspace.FileSearchHit, len(scored))
		for i, s := range scored {
			hits[i] = s.hit
		}
		a.FileSearchHits = hits
		a.FileSearchBusy = false
		return
	}

	if errMsg := a.validateEditorSearchRegex(); errMsg != "" {
		a.FileSearchError = errMsg
		a.ContentHits = nil
		a.ContentHitsAt = ""
		a.FileSearchBusy = false
		if a.Window != nil {
			a.Window.Invalidate()
		}
		return
	}
	a.FileSearchError = ""

	signature := fmt.Sprintf("content|%s|%s|%v|%v|%v|%s|%s|%v", ws.RootDir, query, a.FileSearchCase, a.FileSearchRegex, a.FileSearchWholeWord, includeGlob, excludeGlob, useDefExcl)
	if signature == a.ContentHitsAt {
		a.FileSearchBusy = false
		return
	}
	a.ContentHitsAt = signature
	a.FileSearchBusy = true
	if a.Window != nil {
		a.Window.Invalidate()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.searchCancel = cancel
	opts := workspaceSearchOpts(query, includeGlob, excludeGlob, useDefExcl, a.FileSearchCase, a.FileSearchRegex, a.FileSearchWholeWord)
	go func() {
		defer cancel()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return
			}
		}
		rawHits := ws.SearchFilesWithOptions(ctx, opts)
		ranked := make([]search.RankedResult, 0, len(rawHits))
		for _, h := range rawHits {
			ranked = append(ranked, search.RankedResult{
				Path:    h.Path,
				Line:    h.Line,
				Content: h.Text,
			})
		}
		wasCancelled := ctx.Err() != nil
		a.runOnUI(func() {
			if a.searchSeq == seq && !wasCancelled {
				a.ContentHits = ranked
				a.FileSearchBusy = false
			}
			if a.Window != nil {
				a.Window.Invalidate()
			}
		})
	}()
}

// runEditorReplaceAll applies replace-all across the workspace, routing
// through the OnConfirmReplace contract (EditorManager field the UI layer
// wires; nil → proceed as before) and keeping open editor buffers as the
// source of truth for their files so a later save cannot revert the replace.
func (a *AppUI) runEditorReplaceAll() {
	if a.Engine == nil || a.Engine.SearchMgr == nil || a.Workspace == nil {
		return
	}
	root := a.Workspace.RootDir
	if root == "" {
		return
	}
	confirm := a.Editor.OnConfirmReplace
	a.FileSearchBusy = true
	if a.Window != nil {
		a.Window.Invalidate()
	}
	go func() {
		opts := search.ReplaceOptions{
			SearchOptions: search.SearchOptions{
				Query:          a.FileSearchQuery,
				MatchCase:      a.FileSearchCase,
				UseRegex:       a.FileSearchRegex,
				MatchWholeWord: a.FileSearchWholeWord,
				Glob:           strings.TrimSpace(a.FileSearchGlob),
			},
			Replacement: a.FileSearchReplace,
		}

		ws := a.activeExplorerWorkspace()
		if ws == nil || ws.RootDir == "" {
			a.runOnUI(func() {
				a.FileSearchBusy = false
				a.SearchStatusMsg = "No workspace"
				if a.Window != nil {
					a.Window.Invalidate()
				}
			})
			return
		}
		useDefExcl := !a.FileSearchNoDefaultExcludes
		wsOpts := workspaceSearchOpts(
			a.FileSearchQuery,
			strings.TrimSpace(a.FileSearchGlob),
			strings.TrimSpace(a.FileSearchExclude),
			useDefExcl,
			a.FileSearchCase,
			a.FileSearchRegex,
			a.FileSearchWholeWord,
		)
		hits := ws.SearchFilesWithOptions(context.Background(), wsOpts)
		if len(hits) == 0 {
			a.runOnUI(func() {
				a.FileSearchBusy = false
				a.SearchStatusMsg = "No matches"
				if a.Window != nil {
					a.Window.Invalidate()
				}
			})
			return
		}
		allowedFiles := make(map[string]bool, len(hits))
		for _, h := range hits {
			full := h.Path
			if !filepath.IsAbs(full) {
				full = filepath.Join(root, h.Path)
			}
			allowedFiles[filepath.Clean(full)] = true
		}

		if confirm != nil {
			decided := make(chan bool, 1)
			a.runOnUI(func() {
				confirm(len(hits), func(proceed bool) {
					decided <- proceed
				})
			})
			if <-decided == false {
				a.runOnUI(func() {
					a.FileSearchBusy = false
					if a.Window != nil {
						a.Window.Invalidate()
					}
				})
				return
			}
		}

		res, err := a.replaceAcrossWorkspace(root, opts, allowedFiles)
		a.runOnUI(func() {
			a.FileSearchBusy = false
			a.ContentHitsAt = "" // force a fresh search next time
			if err != nil {
				a.SearchStatusMsg = err.Error()
				a.queueToast(ui.Toast{Title: "Replace failed", Description: err.Error(), Type: "error"})
			} else {
				a.SearchStatusMsg = fmt.Sprintf("Replaced %d occurrences in %d files", res.TotalReplacements, res.FilesChanged)
			}
			if a.Window != nil {
				a.Window.Invalidate()
			}
		})
	}()
}

// replaceAcrossWorkspace applies the replacement on disk with the same
// matching semantics as SearchManager.ReplaceAll (ripgrep-equivalent regex,
// gitignore-aware walk, binary/oversize skip), except for files open in the
// editor: for those the replacement applies to the in-memory buffer and is
// persisted through the editor manager (atomic write, mode/CRLF/BOM
// preservation, saved-mark), so editor state and disk agree and a later save
// cannot silently revert the replace.
func (a *AppUI) replaceAcrossWorkspace(root string, opts search.ReplaceOptions, allowedFiles map[string]bool) (search.ReplaceResult, error) {
	var result search.ReplaceResult
	if strings.HasPrefix(root, "ssh://") {
		return result, fmt.Errorf("replace across remote workspaces is not supported yet")
	}
	re, err := buildReplaceRegex(opts.SearchOptions)
	if err != nil {
		return result, err
	}
	gi := gitignore.Load(root)

	// Collect the open documents first: their paths are excluded from the
	// disk rewrite below.
	openPaths := make(map[string]bool)
	for _, p := range a.Editor.OpenTabs() {
		if a.Editor.GetDoc(p) != nil && !strings.HasPrefix(p, "terminal://") {
			openPaths[p] = true
		}
	}

	// matchedOpen records which open paths matched on disk so their buffers
	// get the replacement applied too (a buffer with unsaved edits may no
	// longer match the on-disk text the walk saw).
	matchedOpen := make(map[string]bool)

	err = filepath.Walk(root, func(p string, info os.FileInfo, werr error) error {
		if werr != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			if rkignore.Name(info.Name()) || (gi != nil && gi.MatchDir(info.Name())) {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Size() > 5*1024*1024 {
			return nil
		}
		if len(allowedFiles) > 0 && !allowedFiles[filepath.Clean(p)] {
			return nil
		}
		content, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		if bytes.IndexByte(content, 0) != -1 || !re.Match(content) {
			return nil
		}
		if openPaths[p] {
			matchedOpen[p] = true
			return nil
		}
		s := string(content)
		out := replaceAllPreservingCase(re, s, opts)
		if out == s {
			return nil
		}
		if werr := writeFilePreservingMode(p, []byte(out), info.Mode()); werr != nil {
			return nil
		}
		result.FilesChanged++
		result.TotalReplacements += len(re.FindAllString(s, -1))
		result.Files = append(result.Files, p)
		return nil
	})
	if err != nil {
		return result, err
	}

	// Open buffers are the source of truth: apply the replacement to their
	// current text (preserving unsaved edits) and persist through the editor
	// manager so disk and buffer agree.
	for p := range matchedOpen {
		doc := a.Editor.GetDoc(p)
		if doc == nil || doc.Editor == nil || doc.Editor.Buffer == nil {
			continue
		}
		bufText := doc.Editor.Buffer.String()
		out := replaceAllPreservingCase(re, bufText, opts)
		if out == bufText {
			continue
		}
		result.TotalReplacements += len(re.FindAllString(bufText, -1))
		if serr := a.Editor.SetDocTextAndSave(p, out); serr != nil {
			if result.Files == nil {
				result.Files = []string{p}
			} else {
				result.Files = append(result.Files, p)
			}
			result.FilesChanged++
			return result, fmt.Errorf("replacing in %s: %w", filepath.Base(p), serr)
		}
		result.FilesChanged++
		result.Files = append(result.Files, p)
	}
	return result, nil
}

// buildReplaceRegex mirrors RakitKode's SearchManager regex construction so
// the replace applies exactly the matches the user previewed.
func buildReplaceRegex(opts search.SearchOptions) (*regexp.Regexp, error) {
	pattern := opts.Query
	if !opts.UseRegex {
		pattern = regexp.QuoteMeta(pattern)
	}
	if opts.MatchWholeWord {
		pattern = `\b(?:` + pattern + `)\b`
	}
	if !opts.MatchCase {
		pattern = `(?i)` + pattern
	}
	return regexp.Compile(pattern)
}

// replaceAllPreservingCase applies the replacement, honoring PreserveCase
// the way the RakitKode manager does.
func replaceAllPreservingCase(re *regexp.Regexp, s string, opts search.ReplaceOptions) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		if opts.PreserveCase {
			return preserveCaseReplacement(m, opts.Replacement)
		}
		return opts.Replacement
	})
}

func preserveCaseReplacement(match, replacement string) string {
	if match == strings.ToUpper(match) && strings.ToLower(match) != match {
		return strings.ToUpper(replacement)
	}
	r := []rune(match)
	if len(r) > 0 && unicode.IsUpper(r[0]) {
		rr := []rune(replacement)
		if len(rr) > 0 {
			rr[0] = unicode.ToUpper(rr[0])
		}
		return string(rr)
	}
	return replacement
}

// writeFilePreservingMode writes data to p with the file's existing mode.
func writeFilePreservingMode(p string, data []byte, mode os.FileMode) error {
	if err := os.WriteFile(p, data, mode.Perm()); err != nil {
		return err
	}
	return nil
}

// openSearchResultChecked wraps openSearchResult (app.go) so open failures
// surface as a toast instead of a silent no-op.
func (a *AppUI) openSearchResultChecked(relPath string, line int, query string) {
	if relPath == "" || a.Workspace == nil {
		return
	}
	full := a.Workspace.ResolveFullPath(relPath)
	if _, err := a.Editor.OpenFile(full, relPath); err != nil {
		a.queueToast(ui.Toast{Title: "Open failed", Description: err.Error(), Type: "error"})
		return
	}
	a.openSearchResult(relPath, line, query)
}

// renderContentSearchResults draws content-mode hits grouped by file.
func (a *AppUI) renderContentSearchResults(c *ui.Context, tc theme.ThemeColors) {
	if len(a.ContentHits) == 0 {
		ui.Column(c).Grow(1).Center().Gap(6).Padding(20).Children(func() {
			ui.Icon(c, icons.TablerSearch).Width(28).Height(28).TextColor(tc.IconMuted)
			q := strings.TrimSpace(a.FileSearchQuery)
			if q != "" {
				ui.Text(c, "No results for \""+q+"\"").FontSize(12).TextColor(tc.TextMuted).MaxWidth(200)
			} else {
				ui.Text(c, "Search file contents").FontSize(12).TextColor(tc.TextMuted)
				ui.Text(c, "ripgrep-backed, regex and glob aware").FontSize(11).TextColor(tc.TextMuted)
			}
		})
		return
	}

	// Group by path, keeping score order.
	grouped := map[string][]search.RankedResult{}
	var paths []string
	for _, h := range a.ContentHits {
		if _, ok := grouped[h.Path]; !ok {
			paths = append(paths, h.Path)
		}
		grouped[h.Path] = append(grouped[h.Path], h)
	}
	_ = sort.StringsAreSorted

	if a.SearchStatusMsg != "" {
		ui.Row(c).Padding(4, 10).Children(func() {
			ui.Text(c, a.SearchStatusMsg).FontSize(10).TextColor(tc.Success)
		})
	}

	ui.Scroll(c).Grow(1).Children(func() {
		col := ui.Column(c).Padding(2, 6).Gap(2)
		col.Children(func() {
			for _, p := range paths {
				p := p
				hits := grouped[p]
				ui.Row(c.Key("cs-h-"+p)).Height(24).Radius(4).Padding(0, 6).Gap(6).
					AlignItems(ui.Center).Children(func() {
					icons.RenderFileIcon(c, p, 13, tc.IconMuted)
					ui.Text(c, filepath.Base(p)).FontSize(11).FontWeight(600).Grow(1).SingleLine()
					ui.Text(c, fmt.Sprintf("%d", len(hits))).FontSize(10).TextColor(tc.TextMuted)
				})
				for j, h := range hits {
					j, h := j, h
					row := ui.Row(c.Key(fmt.Sprintf("cs-%s-%d", p, j))).Height(24).Radius(4).
						Padding(0, 6, 0, 20).Gap(6).AlignItems(ui.Center)
					row.Children(func() {
						ui.Text(c, fmt.Sprintf("%d", h.Line)).FontSize(10).TextColor(tc.TextMuted)
						ui.Text(c, truncRunes(h.Content, 60)).FontSize(11).Grow(1).SingleLine()
					})
					if row.Hovered() {
						row.Background(tc.Text.Alpha(0.04))
					}
					if row.Clicked() {
						a.openSearchHitAtLine(p, h.Line, a.FileSearchQuery)
					}
				}
			}
		})
	}).Grow(1)
}

// renderSymbolSearchResults lists workspace symbol matches (functions, structs, types, headings).
func (a *AppUI) renderSymbolSearchResults(c *ui.Context, tc theme.ThemeColors) {
	if len(a.SymbolSearchHits) == 0 {
		ui.Column(c).Grow(1).Center().Gap(6).Padding(20).Children(func() {
			ui.Icon(c, icons.TablerSymbol).Width(28).Height(28).TextColor(tc.IconMuted)
			q := strings.TrimSpace(a.FileSearchQuery)
			if q != "" && !a.FileSearchBusy {
				ui.Text(c, "No symbols for \""+q+"\"").FontSize(12).TextColor(tc.TextMuted).MaxWidth(220)
			} else if q == "" {
				ui.Text(c, "Search workspace symbols").FontSize(12).TextColor(tc.TextMuted)
				ui.Text(c, "Functions, structs, classes & headings").FontSize(11).TextColor(tc.TextMuted)
			}
		})
		return
	}

	ui.Scroll(c.Key("fs-symbols-scroll")).Grow(1).Children(func() {
		ui.Column(c).Padding(2, 6).Gap(2).Children(func() {
			for i, sym := range a.SymbolSearchHits {
				s := sym
				row := ui.Row(c.Key(fmt.Sprintf("fs-sym-%d-%s-%d", i, s.Path, s.Line))).Height(26).Radius(5).
					Padding(0, 8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				row.Children(func() {
					ui.Icon(c, icons.TablerSymbol).Width(12).Height(12).TextColor(tc.Accent).Shrink(0)
					ui.Text(c, truncRunes(strings.TrimSpace(s.Content), 36)).FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
					ui.Text(c, fmt.Sprintf("%s:%d", filepath.Base(s.Path), s.Line)).FontSize(10).TextColor(tc.TextMuted).SingleLine()
				})
				if row.Hovered() {
					row.Background(tc.Text.Alpha(0.05))
				}
				if row.Clicked() {
					a.openSearchHitAtLine(s.Path, s.Line, a.FileSearchQuery)
				}
			}
		})
	})
}

// openSearchHitAtLine opens a file and jumps to the given line (1-based),
// selecting the matched query's column range when found on that line.
func (a *AppUI) openSearchHitAtLine(relPath string, line int, query string) {
	ws := a.activeExplorerWorkspace()
	if ws == nil {
		ws = a.Workspace
	}
	if ws == nil || a.Editor == nil {
		return
	}
	full := ws.ResolveFullPath(relPath)
	doc, err := a.Editor.OpenFile(full, relPath)
	if err != nil || doc == nil {
		desc := "file could not be opened"
		if err != nil {
			desc = err.Error()
		}
		a.queueToast(ui.Toast{Title: "Open failed", Description: desc, Type: "error"})
		return
	}
	buf := doc.Editor.Buffer
	lineCount := buf.LineCount()
	lineIdx := line - 1
	if lineIdx < 0 {
		lineIdx = 0
	}
	if lineCount > 0 && lineIdx >= lineCount {
		lineIdx = lineCount - 1
	}

	colStart, colEnd := 0, 0
	if q := strings.TrimSpace(query); q != "" && lineIdx < lineCount {
		lineText := buf.Line(lineIdx)
		if a.FileSearchRegex {
			pattern := q
			if !a.FileSearchCase {
				pattern = "(?i)" + pattern
			}
			if re, rerr := regexp.Compile(pattern); rerr == nil {
				if loc := re.FindStringIndex(lineText); len(loc) == 2 {
					colStart, colEnd = loc[0], loc[1]
				}
			}
		} else if a.FileSearchCase {
			if idx := strings.Index(lineText, q); idx >= 0 {
				colStart, colEnd = idx, idx+len(q)
			}
		} else {
			if idx := strings.Index(strings.ToLower(lineText), strings.ToLower(q)); idx >= 0 {
				colStart, colEnd = idx, idx+len(q)
			}
		}
	}

	lineOffset := buf.Offset(mygoeditor.Pos{Line: lineIdx, Col: 0})
	if colEnd > colStart && lineOffset+colEnd <= buf.Len() {
		doc.Editor.Select(lineOffset+colStart, lineOffset+colEnd)
	} else {
		doc.Editor.GoTo(mygoeditor.Pos{Line: lineIdx, Col: colStart})
	}
	a.SelectedFile = relPath
	if a.Mode == ModeAgent {
		a.EditorPaneOpen = true
	}
}
