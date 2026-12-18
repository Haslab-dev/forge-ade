package ports

import "testing"

func TestParseLsofListen(t *testing.T) {
	raw := "p1234\ncnode\nn127.0.0.1:3000\nn*:5173\np5678\ncControlCe\nn[::1]:5000\n"
	got := ParseLsofListen(raw)
	if len(got) != 3 {
		t.Fatalf("expected 3 ports, got %d: %+v", len(got), got)
	}
	if got[0].PID != 1234 || got[0].Port != 3000 || got[0].Command != "node" {
		t.Fatalf("unexpected port[0]: %+v", got[0])
	}
	if got[1].Address != "127.0.0.1" || got[1].Port != 5173 {
		t.Fatalf("expected wildcard mapped to 127.0.0.1:5173, got %+v", got[1])
	}
	if got[2].Address != "::1" || got[2].Port != 5000 {
		t.Fatalf("unexpected IPv6 port[2]: %+v", got[2])
	}
}

func TestDialablePrefersTerminalListeners(t *testing.T) {
	m := &Monitor{
		roots: func() map[int]string { return map[int]string{100: "term-1"} },
		scan: func(_ map[int]string) ([]Port, error) {
			return []Port{{PID: 100, Port: 5000, Address: "127.0.0.1", TerminalID: "term-1"}}, nil
		},
		scanAll: func() ([]Port, error) {
			return []Port{{PID: 999, Port: 5000, Address: "127.0.0.1", Command: "AirPlayXPCHelper"}}, nil
		},
	}

	got, err := m.Dialable(5000)
	if err != nil {
		t.Fatalf("Dialable failed: %v", err)
	}
	if len(got) != 1 || got[0].TerminalID != "term-1" {
		t.Fatalf("expected terminal listener preferred, got %+v", got)
	}

	// Port not held by a terminal falls back to user listeners.
	m.scan = func(_ map[int]string) ([]Port, error) { return nil, nil }
	got, err = m.Dialable(5000)
	if err != nil || len(got) != 1 || got[0].PID != 999 {
		t.Fatalf("expected fallback to user listener, got %+v err=%v", got, err)
	}
}

func TestMonitorSubscribeNotifiesOnChange(t *testing.T) {
	cur := []Port{{PID: 10, Port: 8080, Address: "127.0.0.1", TerminalID: "t1"}}
	m := &Monitor{
		roots: func() map[int]string { return map[int]string{10: "t1"} },
		scan:  func(_ map[int]string) ([]Port, error) { return cur, nil },
	}
	ch, unsub := m.Subscribe()
	defer unsub()

	m.List()
	select {
	case ev := <-ch:
		if len(ev) != 1 || ev[0].Port != 8080 {
			t.Fatalf("unexpected event: %+v", ev)
		}
	default:
		t.Fatal("expected change notification")
	}

	// Unchanged poll should not emit a duplicate event.
	m.List()
	select {
	case ev := <-ch:
		t.Fatalf("unexpected duplicate event: %+v", ev)
	default:
	}
}
