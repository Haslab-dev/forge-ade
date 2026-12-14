package music

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlaylistManagerLifecycle(t *testing.T) {
	dir := t.TempDir()
	songDir := filepath.Join(dir, "songs")
	_ = os.MkdirAll(songDir, 0o755)
	s1 := filepath.Join(songDir, "01-lofi.mp3")
	s2 := filepath.Join(songDir, "02-rain.wav")
	bad := filepath.Join(songDir, "notes.txt")
	_ = os.WriteFile(s1, []byte("mp3"), 0o644)
	_ = os.WriteFile(s2, []byte("wav"), 0o644)
	_ = os.WriteFile(bad, []byte("txt"), 0o644)

	m := NewManager(dir)
	m.skipExec = true

	// AddFolder filters out non-audio files and sorts naturally.
	added := m.AddFolder(songDir)
	if added != 2 {
		t.Fatalf("expected 2 tracks added, got %d", added)
	}
	// Duplicate add should be ignored.
	if dup := m.AddFiles([]string{s1, s2}); dup != 0 {
		t.Fatalf("expected 0 duplicate tracks added, got %d", dup)
	}

	if err := m.TogglePlayPause(); err != nil {
		t.Fatalf("TogglePlayPause: %v", err)
	}
	snap := m.Snapshot()
	if !snap.Playing || snap.Paused || snap.CurrentIdx != 0 {
		t.Fatalf("unexpected playing state: %+v", snap)
	}

	if err := m.TogglePlayPause(); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	if snap = m.Snapshot(); !snap.Playing || !snap.Paused {
		t.Fatalf("expected paused state, got %+v", snap)
	}

	if err := m.Next(); err != nil {
		t.Fatalf("Next: %v", err)
	}
	if snap = m.Snapshot(); snap.CurrentIdx != 1 || !snap.Playing || snap.Paused {
		t.Fatalf("expected track 1 playing, got %+v", snap)
	}

	// Persistence reload check.
	m2 := NewManager(dir)
	snap2 := m2.Snapshot()
	if len(snap2.Tracks) != 2 || snap2.CurrentIdx != 1 {
		t.Fatalf("expected persisted 2 tracks at idx 1, got %+v", snap2)
	}

	m2.RemoveTrack(snap2.Tracks[0].ID)
	if len(m2.Snapshot().Tracks) != 1 {
		t.Fatalf("expected 1 track after RemoveTrack")
	}
	m2.Clear()
	if len(m2.Snapshot().Tracks) != 0 {
		t.Fatalf("expected 0 tracks after Clear")
	}
}
