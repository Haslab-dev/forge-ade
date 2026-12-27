package fsutil

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestWriteFileAtomicConcurrentAndNoLeftoverTemp(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "state.json")

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			payload := []byte(`{"ok":true}`)
			if err := WriteFileAtomic(target, payload, 0o600); err != nil {
				t.Errorf("WriteFileAtomic(%d) failed: %v", idx, err)
			}
		}(i)
	}
	wg.Wait()

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(got) != `{"ok":true}` {
		t.Fatalf("unexpected content %q", string(got))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("expected no leftover temp files, got %v", entries)
	}
}
