package ui

import "testing"

func TestBSPTreeAutoSplitAndMaxPanesTabOverflow(t *testing.T) {
	tree := NewBSPTree(4)

	// 1st worker: single leaf
	tree.InsertWorker("w1", "", 1000, 600)
	if tree.LeafCount() != 1 {
		t.Fatalf("expected 1 leaf, got %d", tree.LeafCount())
	}

	// 2nd worker: 1000 > 600 -> vertical split
	tree.InsertWorker("w2", "", 1000, 600)
	if tree.LeafCount() != 2 {
		t.Fatalf("expected 2 leaves, got %d", tree.LeafCount())
	}
	if tree.Root.Axis != BSPSplitVertical {
		t.Fatalf("expected vertical split on wide area, got %v", tree.Root.Axis)
	}

	// 3rd and 4th workers: split up to MaxPanes=4
	tree.InsertWorker("w3", "horizontal", 1000, 600)
	tree.InsertWorker("w4", "", 1000, 600)
	if tree.LeafCount() != 4 {
		t.Fatalf("expected 4 leaves, got %d", tree.LeafCount())
	}

	// 5th worker: overflows into a tab instead of creating a 5th leaf
	tree.InsertWorker("w5", "", 1000, 600)
	if tree.LeafCount() != 4 {
		t.Fatalf("expected leaf count capped at 4, got %d", tree.LeafCount())
	}
	if !tree.Contains("w5") {
		t.Fatalf("expected w5 mounted as tab in tree")
	}

	// Removing a tabbed worker keeps 4 leaves; removing a solo leaf collapses to 3
	if !tree.RemoveWorker("w5") {
		t.Fatalf("expected RemoveWorker(w5) to return true")
	}
	if tree.LeafCount() != 4 {
		t.Fatalf("expected 4 leaves after removing overflow tab, got %d", tree.LeafCount())
	}
	if !tree.RemoveWorker("w4") {
		t.Fatalf("expected RemoveWorker(w4) to return true")
	}
	if tree.LeafCount() != 3 {
		t.Fatalf("expected 3 leaves after collapsing w4, got %d", tree.LeafCount())
	}
}
