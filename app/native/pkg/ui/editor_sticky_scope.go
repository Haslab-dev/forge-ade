package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

type cachedOutline struct {
	rel     string
	bufVer  uint64
	hasBuf  bool
	diskLen int
	items   []OutlineItem
}

var (
	stickyOutlineMu    sync.Mutex
	stickyOutlineCache = make(map[string]cachedOutline, 16)
)

// cachedOutlineItemsForDoc returns cached OutlineItems keyed by document path
// and buffer version so idle/scroll/cursor-move frames avoid copying
// Buffer.String() and closed documents are never pinned in memory.
func cachedOutlineItemsForDoc(doc *editor.OpenDocument, rel string) []OutlineItem {
	if doc == nil {
		return nil
	}
	key := doc.FullPath
	if key == "" {
		key = rel
	}
	var ver uint64
	hasBuf := doc.Editor != nil && doc.Editor.Buffer != nil
	if hasBuf {
		ver = doc.Editor.Buffer.Version()
	}
	diskLen := len(doc.DiskContent)

	stickyOutlineMu.Lock()
	if entry, ok := stickyOutlineCache[key]; ok && entry.rel == rel && entry.hasBuf == hasBuf && entry.bufVer == ver && entry.diskLen == diskLen {
		stickyOutlineMu.Unlock()
		return entry.items
	}
	stickyOutlineMu.Unlock()

	content := doc.DiskContent
	if hasBuf {
		content = doc.Editor.Buffer.String()
	}
	items := extractOutlineItems(rel, content)

	stickyOutlineMu.Lock()
	if len(stickyOutlineCache) > 64 {
		clear(stickyOutlineCache)
	}
	stickyOutlineCache[key] = cachedOutline{
		rel:     rel,
		bufVer:  ver,
		hasBuf:  hasBuf,
		diskLen: diskLen,
		items:   items,
	}
	stickyOutlineMu.Unlock()
	return items
}

// enclosingScopeFromItems binary-searches sorted OutlineItems for the nearest item at or above line1Based.
func enclosingScopeFromItems(items []OutlineItem, line1Based int) *OutlineItem {
	if len(items) == 0 {
		return nil
	}
	idx := sort.Search(len(items), func(i int) bool {
		return items[i].Line > line1Based
	})
	if idx == 0 {
		return nil
	}
	cp := items[idx-1]
	return &cp
}

// enclosingScopeForLine returns the nearest OutlineItem at or above the 1-based cursor line.
func enclosingScopeForLine(filename, content string, line1Based int) *OutlineItem {
	return enclosingScopeFromItems(extractOutlineItems(filename, content), line1Based)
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
	cursorLine := doc.Editor.CursorPos().Line + 1
	items := cachedOutlineItemsForDoc(doc, rel)
	scope := enclosingScopeFromItems(items, cursorLine)

	ui.Row(c.Key("ed-sticky-scope")).Height(24).Padding(0, 12).Gap(6).AlignItems(ui.Center).
		Background(tc.Surface.Alpha(0.7)).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
		ui.Text(c, filepath.ToSlash(rel)).FontSize(11).TextColor(tc.TextMuted).SingleLine()
		if scope != nil {
			ui.Icon(c, icons.TablerChevronRight).Width(10).Height(10).TextColor(tc.TextMuted)
			ui.Text(c, scope.Kind+" "+scope.Name).FontSize(11).Font(theme.FontMono).FontWeight(600).TextColor(tc.Accent).SingleLine()
		}
		ui.Box(c).Grow(1)
		ui.Text(c, fmt.Sprintf("Ln %d", cursorLine)).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted)
	})
}
