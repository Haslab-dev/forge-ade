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

func TestQueryModelProviderTPSParityAndUntimedExclusion(t *testing.T) {
	um := NewUsageManager(t.TempDir(), nil)
	// Fast local provider with 1 model + 1 untimed entry (DurationMs=0)
	um.RecordTurn("s-1", "Local 1", "model-lokal", "Model Kantor Local", 1000, 1410, 0, 2410, 0, 10000)
	um.RecordTurn("s-2", "Local Untimed", "model-lokal", "Model Kantor Local", 500, 590, 0, 1090, 0, 0)
	// Slow stale entry for the same model name under a different provider
	um.RecordTurn("s-3", "Stale", "model-lokal", "Z.AI", 1000, 200, 0, 1200, 0, 100000)

	s := um.Query(QueryOptions{TimeRange: TimeRange7D})
	if len(s.ByProvider) != 2 || len(s.ByModel) != 2 {
		t.Fatalf("expected 2 provider rows and 2 (model,provider) rows, got prov=%d model=%d", len(s.ByProvider), len(s.ByModel))
	}

	var localProvTPS, localModelTPS float64
	for _, p := range s.ByProvider {
		if p.Provider == "Model Kantor Local" {
			localProvTPS = p.TPS
		}
	}
	for _, m := range s.ByModel {
		if m.Model == "model-lokal" && m.Provider == "Model Kantor Local" {
			localModelTPS = m.TPS
		}
	}
	// Untimed turn (590 tokens, 0ms) must NOT inflate TPS above 141.0,
	// and stale Z.AI entry must NOT drag down Model Kantor Local's model-lokal TPS.
	if localProvTPS != 141.0 || localModelTPS != 141.0 {
		t.Fatalf("expected exact parity 141.0 tok/s, got prov=%v model=%v", localProvTPS, localModelTPS)
	}
}
