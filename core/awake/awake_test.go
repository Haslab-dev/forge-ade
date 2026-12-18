package awake

import "testing"

type fakeHolder struct {
	starts int
	stops  int
}

func (f *fakeHolder) Start() error {
	f.starts++
	return nil
}

func (f *fakeHolder) Stop() {
	f.stops++
}

func TestGuardRefCounting(t *testing.T) {
	fh := &fakeHolder{}
	g := NewGuardWith(func() Holder { return fh })

	if g.Active() {
		t.Fatal("expected inactive guard initially")
	}

	rel1 := g.Acquire()
	rel2 := g.Acquire()
	if !g.Active() || fh.starts != 1 || fh.stops != 0 {
		t.Fatalf("expected 1 start and 0 stops, got starts=%d stops=%d", fh.starts, fh.stops)
	}

	// Releasing twice must be idempotent.
	rel1()
	rel1()
	if !g.Active() || fh.stops != 0 {
		t.Fatalf("expected still active after first lease released, stops=%d", fh.stops)
	}

	rel2()
	if g.Active() || fh.stops != 1 {
		t.Fatalf("expected stopped after last lease released, active=%v stops=%d", g.Active(), fh.stops)
	}

	// Re-acquire starts a fresh assertion.
	rel3 := g.Acquire()
	if fh.starts != 2 {
		t.Fatalf("expected second start, got %d", fh.starts)
	}
	g.StopAll()
	rel3()
	if g.Active() || fh.stops != 2 {
		t.Fatalf("expected clean StopAll, active=%v stops=%d", g.Active(), fh.stops)
	}
}
