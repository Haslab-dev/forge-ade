package snapshots

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotCreateListRestoreDelete(t *testing.T) {
	root := t.TempDir()
	sample := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(sample, []byte("v1"), 0o644); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	mgr := NewManager(root)
	snap, err := mgr.Create("Initial", "Before refactor")
	if err != nil {
		t.Fatalf("create snapshot: %v", err)
	}
	if snap.FileCount != 1 {
		t.Fatalf("expected 1 file, got %d", snap.FileCount)
	}

	list, err := mgr.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 snapshot in list, got %d (err=%v)", len(list), err)
	}

	if err := os.WriteFile(sample, []byte("v2-broken"), 0o644); err != nil {
		t.Fatalf("overwrite sample: %v", err)
	}
	if err := mgr.Restore(snap.ID); err != nil {
		t.Fatalf("restore snapshot: %v", err)
	}
	got, err := os.ReadFile(sample)
	if err != nil || string(got) != "v1" {
		t.Fatalf("expected restored content v1, got %q (err=%v)", string(got), err)
	}

	if err := mgr.Delete(snap.ID); err != nil {
		t.Fatalf("delete snapshot: %v", err)
	}
	list, err = mgr.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("expected 0 snapshots after delete, got %d (err=%v)", len(list), err)
	}
}
