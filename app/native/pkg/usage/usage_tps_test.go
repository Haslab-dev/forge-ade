package usage

import "testing"

// TestQueryDeterministicOrderAndTPS covers two stats-page bugs: rows with
// equal token totals used to shuffle between frames (map-order ties sorted
// only by tokens), and tokens-per-second could not exist because turn
// duration was never recorded.
func TestQueryDeterministicOrderAndTPS(t *testing.T) {
	um := NewUsageManager(t.TempDir(), nil)
	// Equal totals, names deliberately out of alphabetical order, real
	// turn durations.
	um.RecordTurn("s-b", "Task B", "zeta-model", "P1", 700, 500, 0, 1200, 0, 10000)
	um.RecordTurn("s-a", "Task A", "alpha-model", "P1", 700, 500, 0, 1200, 0, 20000)

	s := um.Query(QueryOptions{TimeRange: TimeRange7D})
	if len(s.ByModel) != 2 {
		t.Fatalf("want 2 models, got %d", len(s.ByModel))
	}
	// Tie on totals must be broken deterministically by model name.
	if s.ByModel[0].Model != "alpha-model" {
		t.Fatalf("tie not broken by name: first=%s", s.ByModel[0].Model)
	}
	// alpha: 500 output tokens over 20s -> 25 tok/s
	if s.ByModel[0].TPS != 25.0 {
		t.Fatalf("alpha TPS = %v, want 25", s.ByModel[0].TPS)
	}
	// zeta: 500 output tokens over 10s -> 50 tok/s
	if s.ByModel[1].TPS != 50.0 {
		t.Fatalf("zeta TPS = %v, want 50", s.ByModel[1].TPS)
	}
	// Overall: 1000 output tokens over 30s of turn time.
	if want := 1000.0 / 30.0; s.AvgTPS != want {
		t.Fatalf("AvgTPS = %v, want %v", s.AvgTPS, want)
	}

	// Provider breakdown inherits the same deterministic ordering.
	if len(s.ByProvider) != 1 || s.ByProvider[0].Provider != "P1" {
		t.Fatalf("provider rows: %+v", s.ByProvider)
	}
	if s.ByProvider[0].TPS != 1000.0/30.0 {
		t.Fatalf("provider TPS = %v, want %v", s.ByProvider[0].TPS, 1000.0/30.0)
	}
}

// TestQueryLegacyEntriesWithoutDuration ensures entries recorded before
// duration tracking existed do not produce bogus TPS values.
func TestQueryLegacyEntriesWithoutDuration(t *testing.T) {
	um := NewUsageManager(t.TempDir(), nil)
	um.RecordTurn("s-old", "Legacy", "old-model", "P", 400, 100, 0, 500, 0, 0)

	s := um.Query(QueryOptions{TimeRange: TimeRange7D})
	if s.AvgTPS != 0 || s.ByModel[0].TPS != 0 {
		t.Fatalf("legacy entries must yield TPS=0: avg=%v model=%v", s.AvgTPS, s.ByModel[0].TPS)
	}
}
