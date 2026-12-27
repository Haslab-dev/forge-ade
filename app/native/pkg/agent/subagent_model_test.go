package agent

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSubagentRecordSnapshotAndWakeMailbox(t *testing.T) {
	dir := t.TempDir()
	var dispatched []string

	as := &AgentState{
		workspacePath:   dir,
		ActiveAgentID:   "agent-internal",
		ActiveAgentType: "internal",
		ActiveModel:     "gemini-2.5-pro",
		Sessions: []*AgentSession{
			{
				ID:            "coord-1",
				Title:         "Coordinator",
				Status:        "idle",
				CreatedAt:     time.Now(),
				UpdatedAt:     time.Now(),
				AgentID:       "agent-internal",
				AgentType:     "internal",
				WorkspacePath: dir,
				Tasks:         NewTaskManager(),
			},
		},
		ActiveSessionID: "coord-1",
		WakeDispatchFn: func(parentSessionID, prompt string) {
			dispatched = append(dispatched, parentSessionID+":"+prompt)
		},
	}

	w, err := as.SpawnWorker(WorkerSpec{
		ParentSessionID: "coord-1",
		Name:            "db-audit",
		AgentID:         "agent-internal",
		AgentType:       "internal",
		Model:           "gemini-2.5-flash",
		Task:            "Inspect database migrations",
		WorkspaceMode:   "shared",
		AutoStart:       false,
	})
	if err != nil {
		t.Fatalf("SpawnWorker failed: %v", err)
	}

	recs := as.SnapshotSubagentRecords("coord-1")
	if len(recs) != 1 {
		t.Fatalf("expected 1 SubagentRecord, got %d", len(recs))
	}
	if recs[0].SessionID != w.SessionID || recs[0].Name != "db-audit" || recs[0].Source != "internal" {
		t.Fatalf("unexpected SubagentRecord: %+v", recs[0])
	}

	// Simulate worker producing an assistant response and finishing via HandleTurnDone.
	ws := as.FindSession(w.SessionID)
	as.mu.Lock()
	ws.Status = "running"
	ws.Messages = append(ws.Messages, &ChatMessage{
		ID:        2,
		Role:      "assistant",
		Text:      "Found 2 missing indexes on users table.",
		Done:      false,
		Timestamp: time.Now(),
	})
	as.mu.Unlock()

	as.HandleTurnDone(w.SessionID, TurnEndInfo{Status: "completed"})

	if len(dispatched) != 1 {
		t.Fatalf("expected 1 wake dispatch to idle parent, got %d", len(dispatched))
	}
	if !strings.Contains(dispatched[0], "db-audit") || !strings.Contains(dispatched[0], "Found 2 missing indexes") {
		t.Fatalf("unexpected wake dispatch payload: %s", dispatched[0])
	}
	if got := as.WakeMailbox().Streak("coord-1"); got != 1 {
		t.Fatalf("expected streak=1, got %d", got)
	}

	// If parent is running when worker finishes a turn, notice stays queued until parent's HandleTurnDone.
	coord := as.FindSession("coord-1")
	as.mu.Lock()
	coord.Status = "running"
	coord.Messages = append(coord.Messages, &ChatMessage{
		ID:        99,
		Role:      "assistant",
		Text:      "Waiting for worker",
		Done:      false,
		Timestamp: time.Now(),
	})
	ws.Status = "running"
	ws.Messages = append(ws.Messages, &ChatMessage{
		ID:        3,
		Role:      "assistant",
		Text:      "Second audit pass complete.",
		Done:      false,
		Timestamp: time.Now(),
	})
	as.mu.Unlock()

	as.HandleTurnDone(w.SessionID, TurnEndInfo{Status: "completed"})
	if len(dispatched) != 1 {
		t.Fatalf("expected no immediate dispatch while parent is running, got %d", len(dispatched))
	}
	if got := as.WakeMailbox().PendingCount("coord-1"); got != 1 {
		t.Fatalf("expected 1 pending notice while parent is running, got %d", got)
	}

	next := as.HandleTurnDone("coord-1", TurnEndInfo{Status: "completed"})
	if !strings.Contains(next, "db-audit") {
		t.Fatalf("expected HandleTurnDone to drain wake notice as nextSteer, got %q", next)
	}
	if got := as.WakeMailbox().PendingCount("coord-1"); got != 0 {
		t.Fatalf("expected pending mailbox drained, got %d", got)
	}
}

func TestWakeMailboxMaxStreakCap(t *testing.T) {
	mb := NewWakeMailbox()
	for i := 0; i < MaxWakeStreak; i++ {
		ok := mb.Enqueue(WakeNotice{
			WorkerSessionID: fmt.Sprintf("w-%d", i),
			ParentSessionID: "p-1",
			Status:          "completed",
		})
		if !ok {
			t.Fatalf("enqueue %d should succeed", i)
		}
		if !mb.RecordWakeDispatch("p-1") {
			t.Fatalf("RecordWakeDispatch %d should succeed", i)
		}
	}

	// 11th enqueue and dispatch must be capped.
	if mb.Enqueue(WakeNotice{WorkerSessionID: "w-over", ParentSessionID: "p-1"}) {
		t.Fatalf("expected Enqueue to be rejected at MaxWakeStreak=%d", MaxWakeStreak)
	}
	if mb.RecordWakeDispatch("p-1") {
		t.Fatalf("expected RecordWakeDispatch to be rejected at MaxWakeStreak=%d", MaxWakeStreak)
	}

	// ResetStreak restores eligibility.
	mb.ResetStreak("p-1")
	if !mb.Enqueue(WakeNotice{WorkerSessionID: "w-after-reset", ParentSessionID: "p-1"}) {
		t.Fatalf("expected Enqueue to succeed after ResetStreak")
	}
}

func TestForkSessionDoesNotNotifyParent(t *testing.T) {
	as := NewAgentState(nil, t.TempDir(), func() {})
	parent := as.NewSession("halo")
	parent.Messages = []*ChatMessage{
		{ID: 1, Role: "user", Text: "hello"},
		{ID: 2, Role: "assistant", Text: "hi there", Done: true},
	}

	forked := as.ForkSessionFromMessage(parent.ID, 2)
	if forked == nil {
		t.Fatalf("expected forked session")
	}
	if forked.ParentSessionID != parent.ID {
		t.Fatalf("expected ParentSessionID=%s for sidebar nesting, got %s", parent.ID, forked.ParentSessionID)
	}

	as.notifyParentWorkerSettled(forked.ID)
	if cnt := as.WakeMailbox().PendingCount(parent.ID); cnt != 0 {
		t.Fatalf("expected 0 wake notices on parent from user fork, got %d", cnt)
	}
}
