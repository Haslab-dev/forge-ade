package ui

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// enclosingScopeForLine returns the nearest OutlineItem at or above the 1-based cursor line.
func enclosingScopeForLine(filename, content string, line1Based int) *OutlineItem {
	items := extractOutlineItems(filename, content)
	var best *OutlineItem
	for i := range items {
		if items[i].Line <= line1Based {
			cp := items[i]
			best = &cp
		} else {
			break
		}
	}
	return best
}

// renderEditorStickyScope renders a compact sticky breadcrumb bar above the editor
// showing the active file path and enclosing symbol/heading at the cursor.
func (a *AppUI) renderEditorStickyScope(c *ui.Context, tc theme.ThemeColors, doc *editor.OpenDocument) {
	if doc == nil || doc.Editor == nil {
		return
	}
	rel := doc.RelativePath
	if rel == "" {
		rel = filepath.Base(doc.FullPath)
	}
	content := doc.DiskContent
	if doc.Editor.Buffer != nil {
		content = doc.Editor.Buffer.String()
	}
	cursorLine := doc.Editor.CursorPos().Line + 1
	scope := enclosingScopeForLine(rel, content, cursorLine)

	ui.Row(c.Key("ed-sticky-scope")).Height(24).Padding(0, 12).Gap(6).AlignItems(ui.Center).
		Background(tc.Surface.Alpha(0.7)).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.55)).Children(func() {
		ui.Text(c, filepath.ToSlash(rel)).FontSize(11).TextColor(tc.TextMuted).SingleLine()
		if scope != nil {
			ui.Icon(c, icons.TablerChevronRight).Width(10).Height(10).TextColor(tc.TextMuted)
			ui.Text(c, scope.Kind+" "+scope.Name).FontSize(11).Font("monospace").FontWeight(600).TextColor(tc.Accent).SingleLine()
		}
		ui.Box(c).Grow(1)
		ui.Text(c, fmt.Sprintf("Ln %d", cursorLine)).FontSize(10.5).Font("monospace").TextColor(tc.TextMuted)
	})
}
