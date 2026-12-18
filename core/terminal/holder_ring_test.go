package terminal

import (
	"bytes"
	"testing"
)

func TestHolderRingWrapAndReplay(t *testing.T) {
	r := NewHolderRing(10)
	if off := r.Write([]byte("012345")); off != 6 {
		t.Fatalf("expected offset 6, got %d", off)
	}
	r.SaveSnapshot(6, []byte("<snap>"))
	if off := r.Write([]byte("6789ab")); off != 12 {
		t.Fatalf("expected offset 12, got %d", off)
	}
	if r.Len() != 10 {
		t.Fatalf("expected capped len 10, got %d", r.Len())
	}

	// Reading from offset 0 is truncated to oldest retained offset (2).
	got, start, trunc := r.ReadFrom(0)
	if !trunc || start != 2 || string(got) != "23456789ab" {
		t.Fatalf("unexpected ReadFrom(0): got=%q start=%d trunc=%v", got, start, trunc)
	}

	// Replay yields snapshot at 6 plus tail bytes written after offset 6.
	snap, snapOff, tail, trunc := r.Replay()
	if trunc || snapOff != 6 || !bytes.Equal(snap, []byte("<snap>")) || string(tail) != "6789ab" {
		t.Fatalf("unexpected Replay: snap=%q off=%d tail=%q trunc=%v", snap, snapOff, tail, trunc)
	}
}
