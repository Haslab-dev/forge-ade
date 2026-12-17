package ui

import "strings"

// BSPSplitAxis identifies how an internal BSP node divides its rectangle.
type BSPSplitAxis int

const (
	BSPSplitNone       BSPSplitAxis = iota
	BSPSplitVertical                // Left / Right split
	BSPSplitHorizontal              // Top / Bottom split
)

// BSPNode represents either a leaf pane (holding one or more tabbed worker
// session IDs) or an internal split node with two children.
type BSPNode struct {
	Axis          BSPSplitAxis
	Ratio         float32
	Left          *BSPNode
	Right         *BSPNode
	TabSessionIDs []string
	ActiveTabID   string
}

func (n *BSPNode) isLeaf() bool {
	return n != nil && n.Axis == BSPSplitNone
}

// BSPTree manages auto-placement of parallel worker panes in Orchestrator mode.
type BSPTree struct {
	Root     *BSPNode
	MaxPanes int
}

// NewBSPTree creates a BSP layout tree capped at maxPanes visible leaf panes.
func NewBSPTree(maxPanes int) *BSPTree {
	if maxPanes <= 0 {
		maxPanes = 4
	}
	return &BSPTree{MaxPanes: maxPanes}
}

func (t *BSPTree) maxPanesLimit() int {
	if t == nil || t.MaxPanes <= 0 {
		return 4
	}
	return t.MaxPanes
}

// Contains reports whether sessionID is currently mounted in any leaf.
func (t *BSPTree) Contains(sessionID string) bool {
	if t == nil || t.Root == nil || sessionID == "" {
		return false
	}
	return bspContains(t.Root, sessionID)
}

func bspContains(n *BSPNode, sessionID string) bool {
	if n == nil {
		return false
	}
	if n.isLeaf() {
		for _, id := range n.TabSessionIDs {
			if id == sessionID {
				return true
			}
		}
		return false
	}
	return bspContains(n.Left, sessionID) || bspContains(n.Right, sessionID)
}

// LeafCount returns the number of visible leaf panes in the tree.
func (t *BSPTree) LeafCount() int {
	if t == nil || t.Root == nil {
		return 0
	}
	return bspLeafCount(t.Root)
}

func bspLeafCount(n *BSPNode) int {
	if n == nil {
		return 0
	}
	if n.isLeaf() {
		return 1
	}
	return bspLeafCount(n.Left) + bspLeafCount(n.Right)
}

// AllSessionIDs returns all worker session IDs mounted in the tree in pre-order.
func (t *BSPTree) AllSessionIDs() []string {
	if t == nil || t.Root == nil {
		return nil
	}
	var out []string
	var walk func(n *BSPNode)
	walk = func(n *BSPNode) {
		if n == nil {
			return
		}
		if n.isLeaf() {
			out = append(out, n.TabSessionIDs...)
			return
		}
		walk(n.Left)
		walk(n.Right)
	}
	walk(t.Root)
	return out
}

// InsertWorker places sessionID into the BSP tree. If fewer than MaxPanes
// leaves exist, it splits the largest leaf (using layoutHint or aspect ratio).
// Otherwise it attaches sessionID as a tab on the least-loaded leaf.
func (t *BSPTree) InsertWorker(sessionID, layoutHint string, areaW, areaH float32) {
	if t == nil || sessionID == "" || t.Contains(sessionID) {
		return
	}
	if areaW <= 0 {
		areaW = 960
	}
	if areaH <= 0 {
		areaH = 640
	}
	if t.Root == nil {
		t.Root = &BSPNode{
			Axis:          BSPSplitNone,
			TabSessionIDs: []string{sessionID},
			ActiveTabID:   sessionID,
		}
		return
	}
	if t.LeafCount() >= t.maxPanesLimit() {
		target := bspLeastLoadedLeaf(t.Root)
		if target != nil {
			target.TabSessionIDs = append(target.TabSessionIDs, sessionID)
			target.ActiveTabID = sessionID
		}
		return
	}

	target, w, h := bspLargestLeaf(t.Root, areaW, areaH)
	if target == nil {
		return
	}

	axis := BSPSplitHorizontal
	switch strings.ToLower(strings.TrimSpace(layoutHint)) {
	case "vertical":
		axis = BSPSplitVertical
	case "horizontal":
		axis = BSPSplitHorizontal
	default:
		if w > h {
			axis = BSPSplitVertical
		}
	}

	oldTabs := append([]string(nil), target.TabSessionIDs...)
	oldActive := target.ActiveTabID
	target.Axis = axis
	target.Ratio = 0.5
	target.TabSessionIDs = nil
	target.ActiveTabID = ""
	target.Left = &BSPNode{
		Axis:          BSPSplitNone,
		TabSessionIDs: oldTabs,
		ActiveTabID:   oldActive,
	}
	target.Right = &BSPNode{
		Axis:          BSPSplitNone,
		TabSessionIDs: []string{sessionID},
		ActiveTabID:   sessionID,
	}
}

func bspLargestLeaf(n *BSPNode, w, h float32) (*BSPNode, float32, float32) {
	if n == nil {
		return nil, 0, 0
	}
	if n.isLeaf() {
		return n, w, h
	}
	ratio := n.Ratio
	if ratio <= 0.1 || ratio >= 0.9 {
		ratio = 0.5
	}
	var lw, lh, rw, rh float32
	if n.Axis == BSPSplitVertical {
		lw, lh = w*ratio, h
		rw, rh = w*(1-ratio), h
	} else {
		lw, lh = w, h*ratio
		rw, rh = w, h*(1-ratio)
	}
	lNode, lBestW, lBestH := bspLargestLeaf(n.Left, lw, lh)
	rNode, rBestW, rBestH := bspLargestLeaf(n.Right, rw, rh)
	if lNode == nil {
		return rNode, rBestW, rBestH
	}
	if rNode == nil {
		return lNode, lBestW, lBestH
	}
	if rBestW*rBestH > lBestW*lBestH {
		return rNode, rBestW, rBestH
	}
	return lNode, lBestW, lBestH
}

func bspLeastLoadedLeaf(n *BSPNode) *BSPNode {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		return n
	}
	l := bspLeastLoadedLeaf(n.Left)
	r := bspLeastLoadedLeaf(n.Right)
	if l == nil {
		return r
	}
	if r == nil {
		return l
	}
	if len(r.TabSessionIDs) < len(l.TabSessionIDs) {
		return r
	}
	return l
}

// RemoveWorker removes sessionID from the tree and collapses any empty leaf
// by promoting its sibling so remaining panes expand seamlessly.
func (t *BSPTree) RemoveWorker(sessionID string) bool {
	if t == nil || t.Root == nil || sessionID == "" {
		return false
	}
	newRoot, removed := bspRemove(t.Root, sessionID)
	t.Root = newRoot
	return removed
}

func bspRemove(n *BSPNode, sessionID string) (*BSPNode, bool) {
	if n == nil {
		return nil, false
	}
	if n.isLeaf() {
		idx := -1
		for i, id := range n.TabSessionIDs {
			if id == sessionID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return n, false
		}
		n.TabSessionIDs = append(n.TabSessionIDs[:idx], n.TabSessionIDs[idx+1:]...)
		if len(n.TabSessionIDs) == 0 {
			return nil, true
		}
		if n.ActiveTabID == sessionID {
			n.ActiveTabID = n.TabSessionIDs[0]
		}
		return n, true
	}

	left, lRemoved := bspRemove(n.Left, sessionID)
	right, rRemoved := bspRemove(n.Right, sessionID)
	if !lRemoved && !rRemoved {
		return n, false
	}
	if left == nil && right == nil {
		return nil, true
	}
	if left == nil {
		return right, true
	}
	if right == nil {
		return left, true
	}
	n.Left = left
	n.Right = right
	return n, true
}

// SyncWorkers ensures every ID in sessionIDs is mounted in the BSP tree
// without disturbing the layout of already-mounted panes.
func (t *BSPTree) SyncWorkers(sessionIDs []string, hints map[string]string, areaW, areaH float32) {
	if t == nil {
		return
	}
	for _, id := range sessionIDs {
		if !t.Contains(id) {
			t.InsertWorker(id, hints[id], areaW, areaH)
		}
	}
}
