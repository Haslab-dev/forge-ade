// Package taskinbox provides unified grouping and idempotent per-task comment
// storage for delegated bot/worker tasks.
package taskinbox

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

// Group identifies an inbox bucket in display priority order.
type Group string

const (
	GroupNeedsYou Group = "needs_you"
	GroupWorking  Group = "working"
	GroupTodo     Group = "todo"
	GroupDone     Group = "done"
	GroupFailed   Group = "failed"
	GroupStopped  Group = "stopped"
)

// GroupOrder defines the canonical display order for non-empty inbox groups.
var GroupOrder = []Group{
	GroupNeedsYou,
	GroupWorking,
	GroupTodo,
	GroupDone,
	GroupFailed,
	GroupStopped,
}

// TaskItem summarizes one delegated worker task for inbox grouping.
type TaskItem struct {
	ID              string    `json:"id"`
	BotID           string    `json:"botId"`
	Title           string    `json:"title"`
	Status          string    `json:"status"` // queued, starting, working, completed, failed, cancelled
	QueuedFor       string    `json:"queuedFor,omitempty"`
	HasLiveQuestion bool      `json:"hasLiveQuestion,omitempty"`
	HasLivePerm     bool      `json:"hasLivePerm,omitempty"`
	Summary         string    `json:"summary,omitempty"`
	FailureReason   string    `json:"failureReason,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
}

// GroupBucket holds the sorted tasks belonging to one inbox group.
type GroupBucket struct {
	Group Group      `json:"group"`
	Tasks []TaskItem `json:"tasks"`
}

// ClassifyTask assigns a single task to exactly one inbox group following the
// canonical rule priority order.
func ClassifyTask(t TaskItem) Group {
	switch strings.ToLower(strings.TrimSpace(t.Status)) {
	case "completed", "done":
		return GroupDone
	case "failed", "error":
		return GroupFailed
	case "cancelled", "canceled", "stopped":
		return GroupStopped
	}
	if t.HasLiveQuestion || t.HasLivePerm || strings.EqualFold(t.QueuedFor, "start") {
		return GroupNeedsYou
	}
	switch strings.ToLower(strings.TrimSpace(t.Status)) {
	case "queued", "todo", "pending":
		return GroupTodo
	default:
		return GroupWorking
	}
}

// GroupTasks partitions tasks into ordered non-empty buckets (newest CreatedAt,
// then ID descending) and returns per-group counts. Each task is counted once.
func GroupTasks(tasks []TaskItem) ([]GroupBucket, map[Group]int) {
	byGroup := make(map[Group][]TaskItem, len(GroupOrder))
	counts := make(map[Group]int, len(GroupOrder))

	for _, t := range tasks {
		g := ClassifyTask(t)
		byGroup[g] = append(byGroup[g], t)
		counts[g]++
	}

	buckets := make([]GroupBucket, 0, len(GroupOrder))
	for _, g := range GroupOrder {
		list := byGroup[g]
		if len(list) == 0 {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool {
			if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
				return list[i].CreatedAt.After(list[j].CreatedAt)
			}
			return list[i].ID > list[j].ID
		})
		buckets = append(buckets, GroupBucket{Group: g, Tasks: list})
	}
	return buckets, counts
}

// Comment is one owner or bot message attached to a specific delegated task.
type Comment struct {
	TaskID     string    `json:"taskId"`
	ID         string    `json:"id"`
	AuthorKind string    `json:"authorKind"` // "owner" or "bot"
	AuthorID   string    `json:"authorId"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

var (
	// ErrInvalidComment indicates missing ID, invalid author kind, or blank body.
	ErrInvalidComment = errors.New("invalid task comment")
	// ErrCommentConflict indicates a reused comment ID with different content.
	ErrCommentConflict = errors.New("comment id already exists with different content")
)

// CommentStore holds per-task comment threads with idempotent client retries.
type CommentStore struct {
	mu       sync.Mutex
	comments map[string][]Comment // taskID -> comments ordered newest first
}

// NewCommentStore returns an empty in-memory CommentStore.
func NewCommentStore() *CommentStore {
	return &CommentStore{comments: make(map[string][]Comment)}
}

// AddComment stores a comment idempotently keyed by (taskID, id).
// Retrying with the exact same content returns the existing canonical row.
func (s *CommentStore) AddComment(c Comment) (Comment, error) {
	c.TaskID = strings.TrimSpace(c.TaskID)
	c.ID = strings.TrimSpace(c.ID)
	c.Body = strings.TrimSpace(c.Body)
	if c.TaskID == "" || c.ID == "" || c.Body == "" {
		return Comment{}, ErrInvalidComment
	}
	if c.AuthorKind != "owner" && c.AuthorKind != "bot" {
		return Comment{}, ErrInvalidComment
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.comments[c.TaskID]
	for _, existing := range list {
		if existing.ID == c.ID {
			if existing.Body == c.Body && existing.AuthorKind == c.AuthorKind && existing.AuthorID == c.AuthorID {
				return existing, nil
			}
			return Comment{}, ErrCommentConflict
		}
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	s.comments[c.TaskID] = append([]Comment{c}, list...)
	return c, nil
}

// ListComments returns a copy of comments for taskID, newest first.
func (s *CommentStore) ListComments(taskID string) []Comment {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.comments[taskID]
	if len(list) == 0 {
		return nil
	}
	out := make([]Comment, len(list))
	copy(out, list)
	return out
}

// DeleteTaskComments removes all comments belonging to taskID.
func (s *CommentStore) DeleteTaskComments(taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.comments, taskID)
}
