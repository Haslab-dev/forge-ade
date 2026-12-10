package agent

import (
	"testing"
	"time"

	"github.com/Haslab-dev/RakitKode/events"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestScheduleUpdateLifecycleAndEarlyDone(t *testing.T) {
	as := NewAgentState(nil, t.TempDir(), nil)
	sess := as.NewSession("Test Session")
	if sess == nil {
		t.Fatal("expected active session")
	}

	nextRun := time.Now().Add(45 * time.Second).UTC().Truncate(time.Second)
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID:              "sched-1",
		SessionID:       sess.ID,
		Prompt:          "Check sleep 10 output",
		TaskID:          "task-99",
		DurationSeconds: 60,
		NextRun:         nextRun,
		Active:          true,
	})

	if !as.HasActiveSchedule() {
		t.Fatal("expected HasActiveSchedule() to be true while active")
	}
	list := as.VisibleSchedules(sess.ID, time.Now())
	if len(list) != 1 || list[0].Status != "active" || list[0].TaskID != "task-99" {
		t.Fatalf("unexpected visible schedules: %+v", list)
	}

	// Simulate early wake-up when background task finishes before timer expires.
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID:        "sched-1",
		SessionID: sess.ID,
		Status:    "fired",
		Prompt:    "Check sleep 10 output",
		TaskID:    "task-99",
		Early:     true,
		Active:    false,
	})

	if as.HasActiveSchedule() {
		t.Fatal("expected HasActiveSchedule() to be false after fired")
	}
	list = as.VisibleSchedules(sess.ID, time.Now())
	if len(list) != 1 || list[0].Status != "fired" || !list[0].Early {
		t.Fatalf("expected fired early schedule, got %+v", list)
	}

	// Verify timeline message was appended.
	if len(sess.Messages) == 0 {
		t.Fatal("expected schedule timeline message to be appended")
	}
	last := sess.Messages[len(sess.Messages)-1]
	if last.Role != "schedule" || last.Title != "early done" {
		t.Fatalf("unexpected schedule timeline message: %+v", last)
	}
}

func TestClearCompletedSchedulesAndSummaryCounts(t *testing.T) {
	as := NewAgentState(nil, t.TempDir(), nil)
	sess := as.NewSession("Sched Cleanup")

	// Active timer + early-done + fired + error.
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID: "s-active", SessionID: sess.ID, DurationSeconds: 60, Active: true,
	})
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID: "s-early", SessionID: sess.ID, Status: "fired", Early: true, Active: false,
	})
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID: "s-fired", SessionID: sess.ID, Status: "fired", Active: false,
	})
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID: "s-err", SessionID: sess.ID, Status: "error", Error: "boom", Active: false,
	})

	active, earlyDone, fired, errCount := as.ScheduleSummaryCounts(sess.ID)
	if active != 1 || earlyDone != 1 || fired != 1 || errCount != 1 {
		t.Fatalf("summary = (active=%d, early=%d, fired=%d, err=%d), want (1,1,1,1)",
			active, earlyDone, fired, errCount)
	}

	// Clear only removes non-active entries.
	if removed := as.ClearCompletedSchedules(sess.ID); removed != 3 {
		t.Fatalf("ClearCompletedSchedules removed %d, want 3", removed)
	}
	list := as.SchedulesForSession(sess.ID)
	if len(list) != 1 || !list[0].Active || list[0].ID != "s-active" {
		t.Fatalf("expected active timer preserved, got %+v", list)
	}
	if as.HasActiveSchedule() != true {
		t.Fatal("expected HasActiveSchedule() to remain true")
	}
	if removed := as.ClearCompletedSchedules(sess.ID); removed != 0 {
		t.Fatalf("second clear removed %d, want 0", removed)
	}
}

func TestPruneStaleSchedules(t *testing.T) {
	as := NewAgentState(nil, t.TempDir(), nil)
	sess := as.NewSession("Prune Session")
	if sess == nil {
		t.Fatal("expected active session")
	}

	// Stale inactive timer (> 5m), fresh inactive timer (< 5m), active timer.
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID: "s-stale", SessionID: sess.ID, Status: "fired", Active: false,
	})
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID: "s-fresh", SessionID: sess.ID, Status: "fired", Active: false,
	})
	as.HandleScheduleUpdate(ScheduleUpdateEvent{
		ID: "s-active", SessionID: sess.ID, DurationSeconds: 60, Active: true,
	})

	now := time.Now()
	// Age the stale entry past the 5m cutoff; keep s-fresh recent.
	as.mu.Lock()
	as.schedules[sess.ID]["s-stale"].UpdatedAt = now.Add(-6 * time.Minute)
	as.schedules[sess.ID]["s-fresh"].UpdatedAt = now.Add(-2 * time.Minute)
	// Active timers keep a stale UpdatedAt on purpose to prove they survive.
	as.schedules[sess.ID]["s-active"].UpdatedAt = now.Add(-6 * time.Minute)
	as.mu.Unlock()

	// Empty sessionID must fall back to the active session.
	if removed := as.PruneStaleSchedules("", 5*time.Minute, now); removed != 1 {
		t.Fatalf("PruneStaleSchedules removed %d, want 1", removed)
	}

	list := as.SchedulesForSession(sess.ID)
	got := make(map[string]SessionSchedule, len(list))
	for _, s := range list {
		got[s.ID] = s
	}
	if _, ok := got["s-stale"]; ok {
		t.Fatalf("expected stale inactive schedule to be pruned, got %+v", list)
	}
	if _, ok := got["s-fresh"]; !ok {
		t.Fatalf("expected freshly completed schedule to be retained, got %+v", list)
	}
	if s, ok := got["s-active"]; !ok || !s.Active {
		t.Fatalf("expected active schedule to be retained, got %+v", list)
	}

	// Nothing left to prune on a second pass.
	if removed := as.PruneStaleSchedules(sess.ID, 5*time.Minute, now); removed != 0 {
		t.Fatalf("second PruneStaleSchedules removed %d, want 0", removed)
	}
}

func TestACPManagerRoutesAgentScheduleUpdate(t *testing.T) {
	bus := events.NewBus()
	eng := &engine.Engine{Bus: bus}
	mgr := newACPManagerBase(eng, nil)
	defer mgr.Close()

	gotCh := make(chan ScheduleUpdateEvent, 1)
	mgr.OnScheduleUpdate = func(ev ScheduleUpdateEvent) {
		gotCh <- ev
	}

	nextRun := time.Now().Add(30 * time.Second).UTC().Truncate(time.Second)
	bus.Publish(events.Event{
		Type: events.AgentScheduleUpdate,
		Data: map[string]any{
			"id":         "sched-bus-1",
			"session_id": "sess-xyz",
			"status":     "fired",
			"prompt":     "Check build",
			"task_id":    "bg-1",
			"next_run":   nextRun.Format(time.RFC3339),
			"early":      true,
			"active":     false,
		},
	})

	select {
	case ev := <-gotCh:
		if ev.ID != "sched-bus-1" || ev.SessionID != "sess-xyz" || ev.Status != "fired" || !ev.Early || ev.TaskID != "bg-1" {
			t.Fatalf("unexpected ScheduleUpdateEvent: %+v", ev)
		}
		if !ev.NextRun.Equal(nextRun) {
			t.Fatalf("expected NextRun %v, got %v", nextRun, ev.NextRun)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for OnScheduleUpdate")
	}
}

func TestFormatScheduleRemaining(t *testing.T) {
	if got := FormatScheduleRemaining(0); got != "0s" {
		t.Fatalf("got %q, want 0s", got)
	}
	if got := FormatScheduleRemaining(42 * time.Second); got != "42s" {
		t.Fatalf("got %q, want 42s", got)
	}
	if got := FormatScheduleRemaining(95 * time.Second); got != "1m 35s" {
		t.Fatalf("got %q, want 1m 35s", got)
	}
}
