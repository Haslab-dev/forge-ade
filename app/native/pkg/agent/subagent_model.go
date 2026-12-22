package agent

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// MaxWakeStreak caps consecutive automatic wake dispatches to a parent
// coordinator session without an intervening user prompt.
const MaxWakeStreak = 10

// SubagentRecord is the canonical, source-agnostic representation of a
// child agent/worker spawned under a parent session (hybrid worker, internal
// RakitKode subagent, or ACP subagent).
type SubagentRecord struct {
	ID              string    `json:"id"`
	SessionID       string    `json:"sessionId"`
	ParentSessionID string    `json:"parentSessionId"`
	Name            string    `json:"name"`
	Source          string    `json:"source"` // "worker", "internal", "acp"
	AgentID         string    `json:"agentId,omitempty"`
	AgentType       string    `json:"agentType,omitempty"`
	Model           string    `json:"model,omitempty"`
	Activity        string    `json:"activity"` // "running", "idle", "completed", "error", "stopped"
	WorkspacePath   string    `json:"workspacePath,omitempty"`
	Branch          string    `json:"branch,omitempty"`
	StartedAt       time.Time `json:"startedAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// SnapshotSubagentRecords returns canonical SubagentRecord entries for all
// non-archived hybrid workers belonging to parentSessionID, ordered oldest-first.
func (as *AgentState) SnapshotSubagentRecords(parentSessionID string) []SubagentRecord {
	if as == nil || parentSessionID == "" {
		return nil
	}
	workers := as.WorkersForParent(parentSessionID)
	out := make([]SubagentRecord, 0, len(workers))
	for _, w := range workers {
		if w == nil {
			continue
		}
		name := w.WorkerName
		if name == "" {
			name = w.Title
		}
		source := "worker"
		if w.AgentType == "internal" {
			source = "internal"
		} else if w.AgentType == "acp" {
			source = "acp"
		}
		activity := w.Status
		if activity == "" {
			activity = "idle"
		}
		out = append(out, SubagentRecord{
			ID:              w.ID,
			SessionID:       w.ID,
			ParentSessionID: w.ParentSessionID,
			Name:            name,
			Source:          source,
			AgentID:         w.AgentID,
			AgentType:       w.AgentType,
			Model:           w.Model,
			Activity:        activity,
			WorkspacePath:   w.WorkspacePath,
			Branch:          w.WorktreeBranch,
			StartedAt:       w.CreatedAt,
			UpdatedAt:       w.UpdatedAt,
		})
	}
	return out
}

// WakeNotice describes a settled background worker event queued for a parent
// coordinator session so it can react without polling.
type WakeNotice struct {
	WorkerSessionID string    `json:"workerSessionId"`
	WorkerName      string    `json:"workerName"`
	ParentSessionID string    `json:"parentSessionId"`
	Status          string    `json:"status"`
	Summary         string    `json:"summary,omitempty"`
	ChangedFiles    []string  `json:"changedFiles,omitempty"`
	Timestamp       time.Time `json:"timestamp"`
}

// WakeMailbox queues settled worker notices per parent session and enforces
// MaxWakeStreak so autonomous worker/coordinator loops cannot spin forever.
type WakeMailbox struct {
	mu      sync.Mutex
	pending map[string][]WakeNotice
	streak  map[string]int
}

// NewWakeMailbox creates an initialized WakeMailbox.
func NewWakeMailbox() *WakeMailbox {
	return &WakeMailbox{
		pending: make(map[string][]WakeNotice),
		streak:  make(map[string]int),
	}
}

// Enqueue adds a WakeNotice for notice.ParentSessionID unless the parent has
// already reached MaxWakeStreak consecutive wakes.
func (m *WakeMailbox) Enqueue(notice WakeNotice) bool {
	if m == nil || notice.ParentSessionID == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending == nil {
		m.pending = make(map[string][]WakeNotice)
	}
	if m.streak == nil {
		m.streak = make(map[string]int)
	}
	if m.streak[notice.ParentSessionID] >= MaxWakeStreak {
		return false
	}
	m.pending[notice.ParentSessionID] = append(m.pending[notice.ParentSessionID], notice)
	return true
}

// PendingCount returns the number of queued notices for parentSessionID.
func (m *WakeMailbox) PendingCount(parentSessionID string) int {
	if m == nil || parentSessionID == "" {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pending[parentSessionID])
}

// Drain pops and returns all queued WakeNotices for parentSessionID.
func (m *WakeMailbox) Drain(parentSessionID string) []WakeNotice {
	if m == nil || parentSessionID == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	notices := m.pending[parentSessionID]
	if len(notices) == 0 {
		return nil
	}
	out := make([]WakeNotice, len(notices))
	copy(out, notices)
	delete(m.pending, parentSessionID)
	return out
}

// RecordWakeDispatch increments the consecutive wake counter for parentSessionID
// if it is below MaxWakeStreak. Returns false when the cap has been reached.
func (m *WakeMailbox) RecordWakeDispatch(parentSessionID string) bool {
	if m == nil || parentSessionID == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.streak == nil {
		m.streak = make(map[string]int)
	}
	if m.streak[parentSessionID] >= MaxWakeStreak {
		return false
	}
	m.streak[parentSessionID]++
	return true
}

// Streak returns the current consecutive wake count for parentSessionID.
func (m *WakeMailbox) Streak(parentSessionID string) int {
	if m == nil || parentSessionID == "" {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.streak[parentSessionID]
}

// ResetStreak clears the consecutive wake counter for parentSessionID (e.g.
// when the user sends a manual prompt).
func (m *WakeMailbox) ResetStreak(parentSessionID string) {
	if m == nil || parentSessionID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.streak, parentSessionID)
}

// WakeMailbox returns the AgentState's lazy-initialized WakeMailbox.
func (as *AgentState) WakeMailbox() *WakeMailbox {
	if as == nil {
		return nil
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	if as.wakeMailbox == nil {
		as.wakeMailbox = NewWakeMailbox()
	}
	return as.wakeMailbox
}

func formatWakeNoticesPrompt(notices []WakeNotice) string {
	if len(notices) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Background Worker Update\n")
	for _, n := range notices {
		name := n.WorkerName
		if name == "" {
			name = n.WorkerSessionID
		}
		fmt.Fprintf(&b, "- **%s** (`%s`) finished with status `%s`.\n", name, n.WorkerSessionID, n.Status)
		if n.Summary != "" {
			fmt.Fprintf(&b, "  - Summary: %s\n", n.Summary)
		}
		if len(n.ChangedFiles) > 0 {
			limit := len(n.ChangedFiles)
			if limit > 8 {
				limit = 8
			}
			fmt.Fprintf(&b, "  - Files: %s", strings.Join(n.ChangedFiles[:limit], ", "))
			if len(n.ChangedFiles) > limit {
				fmt.Fprintf(&b, " (+%d more)", len(n.ChangedFiles)-limit)
			}
			b.WriteString("\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// drainPendingWakePrompt drains queued wake notices for sessionID and returns
// a formatted prompt if the wake streak allows dispatching another turn.
func (as *AgentState) drainPendingWakePrompt(sessionID string) string {
	if as == nil || sessionID == "" {
		return ""
	}
	mb := as.WakeMailbox()
	if mb.PendingCount(sessionID) == 0 {
		return ""
	}
	if !mb.RecordWakeDispatch(sessionID) {
		mb.Drain(sessionID)
		return ""
	}
	notices := mb.Drain(sessionID)
	return formatWakeNoticesPrompt(notices)
}

// notifyParentWorkerSettled enqueues a concise wake notice when a hybrid worker
// session finishes its turn, and wakes an idle parent coordinator session
// (up to MaxWakeStreak consecutive wakes).
func (as *AgentState) notifyParentWorkerSettled(workerSessionID string) {
	if as == nil || workerSessionID == "" {
		return
	}

	as.mu.Lock()
	var workerSess, parentSess *AgentSession
	for _, s := range as.Sessions {
		if s == nil {
			continue
		}
		if s.ID == workerSessionID {
			workerSess = s
		}
	}
	// Interactive user-created forks (fork-*) and non-worker sessions must
	// never wake or send "## Background Worker Update" to their parent session.
	if workerSess == nil || workerSess.ParentSessionID == "" ||
		strings.HasPrefix(workerSess.ID, "fork-") ||
		(strings.TrimSpace(workerSess.WorkerName) == "" && strings.TrimSpace(workerSess.BotID) == "") {
		as.mu.Unlock()
		return
	}
	parentID := workerSess.ParentSessionID
	for _, s := range as.Sessions {
		if s != nil && s.ID == parentID {
			parentSess = s
			break
		}
	}
	if parentSess == nil {
		as.mu.Unlock()
		return
	}

	workerName := workerSess.WorkerName
	if workerName == "" {
		workerName = workerSess.Title
	}
	workerWs := workerSess.WorkspacePath
	workerBranch := workerSess.WorktreeBranch
	status := workerSess.Status
	if status == "" {
		status = "idle"
	}
	parentStatus := parentSess.Status
	if parentStatus == "" {
		parentStatus = "idle"
	}

	var summary string
	var changedFiles []string
	seenFiles := make(map[string]bool)
	for _, m := range workerSess.Messages {
		if m == nil {
			continue
		}
		for _, fc := range m.Changes {
			if fc != nil && fc.Path != "" && !seenFiles[fc.Path] {
				seenFiles[fc.Path] = true
				changedFiles = append(changedFiles, fc.Path)
			}
		}
		if m.Role == "assistant" && strings.TrimSpace(m.Text) != "" {
			summary = strings.TrimSpace(m.Text)
		}
	}
	if len(summary) > 360 {
		summary = strings.TrimSpace(summary[:360]) + "…"
	}
	summary = strings.ReplaceAll(summary, "\n", " ")

	hasBackend := hasConfiguredInternalLLM(as.engine) ||
		(as.engine != nil && as.engine.AgentMgr != nil) ||
		(as.ACPMgr != nil && as.ACPMgr.manager != nil)
	dispatchFn := as.WakeDispatchFn
	if as.wakeMailbox == nil {
		as.wakeMailbox = NewWakeMailbox()
	}
	mb := as.wakeMailbox
	as.mu.Unlock()

	notice := WakeNotice{
		WorkerSessionID: workerSessionID,
		WorkerName:      workerName,
		ParentSessionID: parentID,
		Status:          status,
		Summary:         summary,
		ChangedFiles:    changedFiles,
		Timestamp:       time.Now(),
	}
	if !mb.Enqueue(notice) {
		return
	}
	if workerBranch != "" && status != "failed" && status != "error" && status != "stopped" {
		syncBoardTaskForWorker(workerWs, workerSessionID, workerName, workerBranch, "in_review", len(changedFiles))
	}

	// Meta Muse pattern: when a subagent belongs to a Bot's Home Chat, post ONE
	// clean assistant summary message linked to the subagent session instead of
	// injecting "## Background Worker Update" and triggering a noisy relay turn.
	if parentSess.BotID != "" && parentSess.ParentSessionID == "" {
		cleanSummary := strings.TrimSpace(summary)
		if cleanSummary == "" {
			if status == "failed" || status == "error" {
				cleanSummary = fmt.Sprintf("Subagent **%s** stopped with status `%s`.", workerName, status)
			} else {
				cleanSummary = fmt.Sprintf("Subagent **%s** finished.", workerName)
			}
		}
		if len(changedFiles) > 0 {
			cleanSummary += fmt.Sprintf("\n\nChanged files: `%s`", strings.Join(changedFiles, "`, `"))
		}
		as.mu.Lock()
		now := time.Now()
		parentSess.Messages = append(parentSess.Messages, &ChatMessage{
			ID:                nextMessageIDLocked(parentSess),
			Role:              "assistant",
			Text:              cleanSummary,
			Done:              true,
			Timestamp:         now,
			SubagentSessionID: workerSessionID,
			SubagentTitle:     workerName,
		})
		parentSess.UpdatedAt = now
		if parentSess.ID == as.ActiveSessionID {
			as.Messages = parentSess.Messages
		}
		as.mu.Unlock()
		as.SaveSessionToDisk(parentSess)
		if as.Invalidate != nil {
			as.Invalidate()
		}
		return
	}

	// If parent is currently busy ("running"), leave the notice in WakeMailbox;
	// HandleTurnDone will drain it when the parent's turn finishes.
	if parentStatus == "running" {
		return
	}
	if !hasBackend && dispatchFn == nil {
		return
	}

	wakePrompt := as.drainPendingWakePrompt(parentID)
	if wakePrompt == "" {
		return
	}

	as.mu.Lock()
	var target *AgentSession
	for _, s := range as.Sessions {
		if s != nil && s.ID == parentID {
			target = s
			break
		}
	}
	if target != nil {
		now := time.Now()
		target.Messages = append(target.Messages, &ChatMessage{
			ID:        nextMessageIDLocked(target),
			Role:      "user",
			Text:      wakePrompt,
			Done:      true,
			Timestamp: now,
		})
		target.UpdatedAt = now
		if target.ID == as.ActiveSessionID {
			as.Messages = target.Messages
		}
	}
	as.mu.Unlock()

	if target != nil {
		as.SaveSessionToDisk(target)
	}
	if dispatchFn != nil {
		dispatchFn(parentID, wakePrompt)
		return
	}
	as.TriggerTurnForSession(parentID, wakePrompt)
}
