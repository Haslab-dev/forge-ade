package ui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// ensureTilingMgr lazily initializes AppUI.TilingMgr with a primary root pane.
func (a *AppUI) ensureTilingMgr() *TilingPaneManager {
	if a.TilingMgr == nil {
		a.TilingMgr = NewTilingPaneManager(PaneTab{
			ID:      "root-agent",
			Title:   "Agent",
			Surface: PaneSurface{Kind: SurfaceAgentThread},
		})
	}
	return a.TilingMgr
}

// renderDropZoneOverlay draws the translucent 5-zone drag-to-split target guide.
func renderDropZoneOverlay(c *ui.Context, tc theme.ThemeColors, zone DropZone) {
	if zone == DropZoneNone {
		return
	}
	box := ui.Box(c.Key("v2-drop-overlay")).Absolute().Background(tc.RunningBg).
		BorderWidth(1.5).BorderColor(tc.Running.Alpha(0.65)).Radius(theme.RadiusPaneV2)
	switch zone {
	case DropZoneTop:
		box.Left(4).Right(4).Top(4).HeightPercent(25)
	case DropZoneBottom:
		box.Left(4).Right(4).Bottom(4).HeightPercent(25)
	case DropZoneLeft:
		box.Top(4).Bottom(4).Left(4).WidthPercent(25)
	case DropZoneRight:
		box.Top(4).Bottom(4).Right(4).WidthPercent(25)
	case DropZoneCenter:
		box.Left(16).Right(16).Top(16).Bottom(16)
	}
}

// PaneSurfaceKind enumerates the polymorphic surface types a tiling pane tab can host.
type PaneSurfaceKind string

const (
	SurfaceAgentThread   PaneSurfaceKind = "agent-thread"
	SurfaceCodeEditor    PaneSurfaceKind = "code-editor"
	SurfaceDiffReview    PaneSurfaceKind = "diff-review"
	SurfaceSubagentTrace PaneSurfaceKind = "subagent-trace"
	SurfaceSSHTerminal   PaneSurfaceKind = "ssh-terminal"
	SurfaceBotChat       PaneSurfaceKind = "bot-chat"
	SurfaceKanbanBoard   PaneSurfaceKind = "kanban-board"
	SurfaceSideTool      PaneSurfaceKind = "side-tool"
)

// PaneSurface identifies what is rendered inside a PaneTab.
type PaneSurface struct {
	Kind        PaneSurfaceKind
	SessionID   string
	WorkspaceID string
	FilePath    string
	TaskID      string
	TerminalID  string
	Host        string
	BotID       string
	BotView     string // "simple" | "detailed"
	ToolID      string // "notes" | "delegated" | "skills" | "ssh" | "git"
}

// PaneTab represents a single tab inside a leaf tiling pane.
type PaneTab struct {
	ID         string
	Title      string
	Surface    PaneSurface
	IsDirty    bool
	BadgeCount int
}

// SplitDirection indicates whether a split node divides children side-by-side or stacked.
type SplitDirection string

const (
	SplitHorizontal SplitDirection = "horizontal" // Left / Right
	SplitVertical   SplitDirection = "vertical"   // Top / Bottom
)

// DropZone represents the 5-zone drag-to-split target overlay when dragging a tab.
type DropZone int

const (
	DropZoneNone DropZone = iota
	DropZoneCenter
	DropZoneTop
	DropZoneBottom
	DropZoneLeft
	DropZoneRight
)

// DetectDropZone classifies a pointer position (px, py) inside a pane rectangle (w, h)
// into one of the 5 ForgeADE v2 drop zones: top/bottom/left/right 25%, center 50%.
func DetectDropZone(px, py, w, h float32) DropZone {
	if w <= 0 || h <= 0 || px < 0 || py < 0 || px > w || py > h {
		return DropZoneNone
	}
	nx := px / w
	ny := py / h
	switch {
	case ny < 0.25:
		return DropZoneTop
	case ny > 0.75:
		return DropZoneBottom
	case nx < 0.25:
		return DropZoneLeft
	case nx > 0.75:
		return DropZoneRight
	default:
		return DropZoneCenter
	}
}

// PaneNode is a recursive layout node: either a split container or a leaf holding tabs.
type PaneNode struct {
	ID          string
	IsSplit     bool
	Direction   SplitDirection
	Ratios      []float32
	Children    []*PaneNode
	Tabs        []PaneTab
	ActiveTabID string
}

// ActiveTab returns the currently selected tab in a leaf node.
func (n *PaneNode) ActiveTab() *PaneTab {
	if n == nil || n.IsSplit || len(n.Tabs) == 0 {
		return nil
	}
	for i := range n.Tabs {
		if n.Tabs[i].ID == n.ActiveTabID {
			return &n.Tabs[i]
		}
	}
	return &n.Tabs[0]
}

// PaneRect stores the computed screen rectangle of a leaf pane.
type PaneRect struct {
	NodeID     string
	X, Y, W, H float32
}

// TilingPaneManager owns the recursive polymorphic pane tree, focus state,
// and tmux-style pane zoom state.
type TilingPaneManager struct {
	Root         *PaneNode
	FocusedID    string
	ZoomedPaneID string
	seq          int
}

// NewTilingPaneManager creates a single-leaf tiling manager hosting initialTab.
func NewTilingPaneManager(initialTab PaneTab) *TilingPaneManager {
	m := &TilingPaneManager{}
	leaf := &PaneNode{
		ID:          m.nextID("pane"),
		Tabs:        []PaneTab{initialTab},
		ActiveTabID: initialTab.ID,
	}
	m.Root = leaf
	m.FocusedID = leaf.ID
	return m
}

func (m *TilingPaneManager) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%d", prefix, m.seq)
}

// FindNode returns the node with the given ID or nil.
func (m *TilingPaneManager) FindNode(id string) *PaneNode {
	if m == nil || m.Root == nil || id == "" {
		return nil
	}
	return findPaneNode(m.Root, id)
}

func findPaneNode(n *PaneNode, id string) *PaneNode {
	if n == nil {
		return nil
	}
	if n.ID == id {
		return n
	}
	for _, ch := range n.Children {
		if found := findPaneNode(ch, id); found != nil {
			return found
		}
	}
	return nil
}

// LeafCount returns the number of leaf panes currently in the tree.
func (m *TilingPaneManager) LeafCount() int {
	if m == nil || m.Root == nil {
		return 0
	}
	return countPaneLeaves(m.Root)
}

func countPaneLeaves(n *PaneNode) int {
	if n == nil {
		return 0
	}
	if !n.IsSplit {
		return 1
	}
	total := 0
	for _, ch := range n.Children {
		total += countPaneLeaves(ch)
	}
	return total
}

// CanSplit checks ForgeADE v2's minimum pane size constraint (320×180px).
func CanSplit(paneW, paneH float32, dir SplitDirection) bool {
	gutter := theme.GutterWidthV2
	if dir == SplitHorizontal {
		return (paneW-gutter)/2 >= theme.MinPaneWidthV2
	}
	return (paneH-gutter)/2 >= theme.MinPaneHeightV2
}

// SplitPane splits targetID into two sibling leaves if constraints allow.
// Returns the newly created leaf ID and true on success.
func (m *TilingPaneManager) SplitPane(targetID string, dir SplitDirection, newTab PaneTab, paneW, paneH float32) (string, bool) {
	if m == nil || m.Root == nil {
		return "", false
	}
	if paneW > 0 && paneH > 0 && !CanSplit(paneW, paneH, dir) {
		return "", false
	}
	if targetID == "" {
		targetID = m.FocusedID
	}
	parent, idx := findPaneParent(nil, m.Root, targetID)
	target := m.FindNode(targetID)
	if target == nil || target.IsSplit {
		return "", false
	}
	newLeaf := &PaneNode{
		ID:          m.nextID("pane"),
		Tabs:        []PaneTab{newTab},
		ActiveTabID: newTab.ID,
	}
	split := &PaneNode{
		ID:        m.nextID("split"),
		IsSplit:   true,
		Direction: dir,
		Ratios:    []float32{0.5, 0.5},
		Children:  []*PaneNode{target, newLeaf},
	}
	if parent == nil {
		m.Root = split
	} else {
		parent.Children[idx] = split
	}
	m.FocusedID = newLeaf.ID
	m.ZoomedPaneID = ""
	return newLeaf.ID, true
}

func findPaneParent(parent, cur *PaneNode, targetID string) (*PaneNode, int) {
	if cur == nil {
		return nil, -1
	}
	for i, ch := range cur.Children {
		if ch != nil && ch.ID == targetID {
			return cur, i
		}
		if p, idx := findPaneParent(cur, ch, targetID); p != nil {
			return p, idx
		}
	}
	return nil, -1
}

// ToggleZoom toggles tmux-style zoom on the focused pane (⌘⇧Z) without destroying the tree.
func (m *TilingPaneManager) ToggleZoom() bool {
	if m == nil || m.FocusedID == "" {
		return false
	}
	if m.ZoomedPaneID == m.FocusedID {
		m.ZoomedPaneID = ""
		return false
	}
	m.ZoomedPaneID = m.FocusedID
	return true
}

// AddTab appends a tab to targetID (or focused pane) and activates it.
func (m *TilingPaneManager) AddTab(targetID string, tab PaneTab) bool {
	if m == nil {
		return false
	}
	if targetID == "" {
		targetID = m.FocusedID
	}
	leaf := m.FindNode(targetID)
	if leaf == nil || leaf.IsSplit {
		return false
	}
	for i := range leaf.Tabs {
		if leaf.Tabs[i].ID == tab.ID {
			leaf.ActiveTabID = tab.ID
			return true
		}
	}
	leaf.Tabs = append(leaf.Tabs, tab)
	leaf.ActiveTabID = tab.ID
	return true
}

// CloseTab removes tabID from targetID; if it was the last tab and another leaf exists,
// collapses the parent split cleanly. Returns true if closed.
func (m *TilingPaneManager) CloseTab(targetID, tabID string) bool {
	if m == nil || m.Root == nil {
		return false
	}
	leaf := m.FindNode(targetID)
	if leaf == nil || leaf.IsSplit {
		return false
	}
	idx := -1
	for i := range leaf.Tabs {
		if leaf.Tabs[i].ID == tabID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	leaf.Tabs = append(leaf.Tabs[:idx], leaf.Tabs[idx+1:]...)
	if len(leaf.Tabs) > 0 {
		if leaf.ActiveTabID == tabID {
			next := idx
			if next >= len(leaf.Tabs) {
				next = len(leaf.Tabs) - 1
			}
			leaf.ActiveTabID = leaf.Tabs[next].ID
		}
		return true
	}
	// Last tab in this leaf: collapse if there is a sibling.
	parent, pIdx := findPaneParent(nil, m.Root, leaf.ID)
	if parent == nil {
		return false // keep root leaf alive
	}
	siblingIdx := 0
	if pIdx == 0 {
		siblingIdx = 1
	}
	sibling := parent.Children[siblingIdx]
	grandParent, gpIdx := findPaneParent(nil, m.Root, parent.ID)
	if grandParent == nil {
		m.Root = sibling
	} else {
		grandParent.Children[gpIdx] = sibling
	}
	if m.ZoomedPaneID == leaf.ID {
		m.ZoomedPaneID = ""
	}
	if m.FocusedID == leaf.ID {
		m.FocusedID = firstLeafID(sibling)
	}
	return true
}

func firstLeafID(n *PaneNode) string {
	if n == nil {
		return ""
	}
	if !n.IsSplit {
		return n.ID
	}
	for _, ch := range n.Children {
		if id := firstLeafID(ch); id != "" {
			return id
		}
	}
	return ""
}

// ComputeRects lays out all leaf panes within (0, 0, totalW, totalH) using 6px matte gutters.
func (m *TilingPaneManager) ComputeRects(totalW, totalH float32) []PaneRect {
	if m == nil || m.Root == nil || totalW <= 0 || totalH <= 0 {
		return nil
	}
	if m.ZoomedPaneID != "" && m.FindNode(m.ZoomedPaneID) != nil {
		return []PaneRect{{NodeID: m.ZoomedPaneID, X: 0, Y: 0, W: totalW, H: totalH}}
	}
	var out []PaneRect
	gutter := theme.GutterWidthV2
	var walk func(n *PaneNode, x, y, w, h float32)
	walk = func(n *PaneNode, x, y, w, h float32) {
		if n == nil {
			return
		}
		if !n.IsSplit || len(n.Children) == 0 {
			out = append(out, PaneRect{NodeID: n.ID, X: x, Y: y, W: w, H: h})
			return
		}
		if len(n.Children) == 1 {
			walk(n.Children[0], x, y, w, h)
			return
		}
		r0 := float32(0.5)
		if len(n.Ratios) > 0 && n.Ratios[0] > 0.1 && n.Ratios[0] < 0.9 {
			r0 = n.Ratios[0]
		}
		if n.Direction == SplitHorizontal {
			avail := w - gutter
			if avail < 0 {
				avail = 0
			}
			w0 := avail * r0
			w1 := avail - w0
			walk(n.Children[0], x, y, w0, h)
			walk(n.Children[1], x+w0+gutter, y, w1, h)
		} else {
			avail := h - gutter
			if avail < 0 {
				avail = 0
			}
			h0 := avail * r0
			h1 := avail - h0
			walk(n.Children[0], x, y, w, h0)
			walk(n.Children[1], x, y+h0+gutter, w, h1)
		}
	}
	walk(m.Root, 0, 0, totalW, totalH)
	return out
}

// MoveFocus moves keyboard focus in the requested direction ("left", "right", "up", "down")
// based on computed pane geometry (⌥⌘ + Arrows).
func (m *TilingPaneManager) MoveFocus(dir string, totalW, totalH float32) bool {
	rects := m.ComputeRects(totalW, totalH)
	if len(rects) <= 1 {
		return false
	}
	var cur *PaneRect
	for i := range rects {
		if rects[i].NodeID == m.FocusedID {
			cur = &rects[i]
			break
		}
	}
	if cur == nil {
		m.FocusedID = rects[0].NodeID
		return true
	}
	cx := cur.X + cur.W/2
	cy := cur.Y + cur.H/2
	bestID := ""
	bestDist := float64(math.MaxFloat64)
	for i := range rects {
		r := &rects[i]
		if r.NodeID == cur.NodeID {
			continue
		}
		rx := r.X + r.W/2
		ry := r.Y + r.H/2
		dx := float64(rx - cx)
		dy := float64(ry - cy)
		ok := false
		switch dir {
		case "left":
			ok = dx < -1
		case "right":
			ok = dx > 1
		case "up":
			ok = dy < -1
		case "down":
			ok = dy > 1
		}
		if !ok {
			continue
		}
		dist := dx*dx + dy*dy
		if dist < bestDist {
			bestDist = dist
			bestID = r.NodeID
		}
	}
	if bestID != "" {
		m.FocusedID = bestID
		return true
	}
	return false
}
