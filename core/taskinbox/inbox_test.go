package taskinbox

import (
	"errors"
	"testing"
	"time"
)

func TestGroupTasksPriorityAndCounts(t *testing.T) {
	base := time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)
	items := []TaskItem{
		{ID: "t1", Status: "completed", CreatedAt: base},
		{ID: "t2", Status: "failed", CreatedAt: base.Add(time.Minute)},
		{ID: "t3", Status: "working", HasLiveQuestion: true, HasLivePerm: true, CreatedAt: base.Add(2 * time.Minute)},
		{ID: "t4", Status: "queued", QueuedFor: "start", CreatedAt: base.Add(3 * time.Minute)},
		{ID: "t5", Status: "queued", CreatedAt: base.Add(4 * time.Minute)},
		{ID: "t6", Status: "working", CreatedAt: base.Add(5 * time.Minute)},
	}

	buckets, counts := GroupTasks(items)
	if len(buckets) != 5 {
		t.Fatalf("expected 5 non-empty buckets (no stopped), got %d", len(buckets))
	}
	if buckets[0].Group != GroupNeedsYou || counts[GroupNeedsYou] != 2 {
		t.Fatalf("expected 2 NeedsYou tasks first, got %v count=%d", buckets[0].Group, counts[GroupNeedsYou])
	}
	// Newest first inside NeedsYou: t4 before t3.
	if buckets[0].Tasks[0].ID != "t4" || buckets[0].Tasks[1].ID != "t3" {
		t.Fatalf("unexpected NeedsYou ordering: %+v", buckets[0].Tasks)
	}
	if buckets[1].Group != GroupWorking || buckets[2].Group != GroupTodo ||
		buckets[3].Group != GroupDone || buckets[4].Group != GroupFailed {
		t.Fatalf("unexpected bucket order: %+v", buckets)
	}
}

func TestCommentStoreIdempotencyAndConflict(t *testing.T) {
	s := NewCommentStore()
	c1, err := s.AddComment(Comment{TaskID: "task-1", ID: "c1", AuthorKind: "owner", AuthorID: "u1", Body: "Looks good"})
	if err != nil {
		t.Fatalf("AddComment failed: %v", err)
	}
	// Identical retry returns same canonical comment without duplicating.
	retry, err := s.AddComment(Comment{TaskID: "task-1", ID: "c1", AuthorKind: "owner", AuthorID: "u1", Body: "Looks good"})
	if err != nil || retry.ID != c1.ID || len(s.ListComments("task-1")) != 1 {
		t.Fatalf("expected idempotent retry, got err=%v count=%d", err, len(s.ListComments("task-1")))
	}
	// Conflicting reuse of same ID returns ErrCommentConflict.
	if _, err := s.AddComment(Comment{TaskID: "task-1", ID: "c1", AuthorKind: "owner", AuthorID: "u1", Body: "Changed"}); !errors.Is(err, ErrCommentConflict) {
		t.Fatalf("expected ErrCommentConflict, got %v", err)
	}
	// Delete cleans up all comments for task.
	s.DeleteTaskComments("task-1")
	if got := s.ListComments("task-1"); len(got) != 0 {
		t.Fatalf("expected empty after delete, got %+v", got)
	}
}
