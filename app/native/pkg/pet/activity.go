package pet

import (
	"fmt"
	"sync"
	"time"
)

// ActivityTracker records real-time coding and agent activity in ForgeADE
// and translates it into pet Context + human-readable status summaries.
type ActivityTracker struct {
	mu sync.Mutex

	lastEditAt     time.Time
	lastKeyAt      time.Time
	lastActivityAt time.Time
	sessionStartAt time.Time

	inEditor     bool
	terminalOpen bool
	agentBusy    bool
	agentCoding  bool

	editCount     int
	codingSeconds int
	lastTickAt    time.Time
}

// ActivitySnapshot is a point-in-time view of coding activity.
type ActivitySnapshot struct {
	Coding        bool
	Working       bool
	AgentBusy     bool
	InEditor      bool
	EditCount     int
	CodingSeconds int
	StatusLabel   string
	BubbleText    string
}

// NewActivityTracker creates a new tracker initialized to now.
func NewActivityTracker() *ActivityTracker {
	now := time.Now()
	return &ActivityTracker{
		sessionStartAt: now,
		lastTickAt:     now,
	}
}

// RecordEdit records an editor modification or file save.
func (t *ActivityTracker) RecordEdit() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	t.lastEditAt = now
	t.lastActivityAt = now
	t.editCount++
}

// RecordKeystroke records user typing in the editor or terminal.
func (t *ActivityTracker) RecordKeystroke() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	t.lastKeyAt = now
	t.lastActivityAt = now
}

// SetEnvironment updates the active UI mode and agent state.
func (t *ActivityTracker) SetEnvironment(inEditor, terminalOpen, agentBusy, agentCoding bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.inEditor = inEditor
	t.terminalOpen = terminalOpen
	t.agentBusy = agentBusy
	t.agentCoding = agentCoding
	if agentBusy {
		t.lastActivityAt = time.Now()
	}
}

// Tick advances the coding duration counter when the user is actively coding.
func (t *ActivityTracker) Tick(now time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lastTickAt.IsZero() {
		t.lastTickAt = now
		return
	}
	dt := now.Sub(t.lastTickAt)
	t.lastTickAt = now
	if dt <= 0 || dt > 10*time.Second {
		return
	}
	if t.isCodingLocked(now) {
		t.codingSeconds += int(dt.Round(time.Second).Seconds())
	}
}

func (t *ActivityTracker) isCodingLocked(now time.Time) bool {
	recentEdit := !t.lastEditAt.IsZero() && now.Sub(t.lastEditAt) < 45*time.Second
	recentKey := !t.lastKeyAt.IsZero() && now.Sub(t.lastKeyAt) < 30*time.Second
	return recentEdit || (t.inEditor && recentKey) || t.agentCoding
}

func (t *ActivityTracker) isWorkingLocked(now time.Time) bool {
	recentAct := !t.lastActivityAt.IsZero() && now.Sub(t.lastActivityAt) < 2*time.Minute
	return t.agentBusy || t.terminalOpen || t.inEditor || recentAct
}

// Context returns the nsgo-pet policy Context for the current moment.
func (t *ActivityTracker) Context(now time.Time) Context {
	if t == nil {
		return Context{Now: now}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return Context{
		Now:     now,
		Coding:  t.isCodingLocked(now),
		Working: t.isWorkingLocked(now),
	}
}

// Snapshot returns a full status snapshot for UI display.
func (t *ActivityTracker) Snapshot(now time.Time) ActivitySnapshot {
	if t == nil {
		return ActivitySnapshot{StatusLabel: "Chilling"}
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	coding := t.isCodingLocked(now)
	working := t.isWorkingLocked(now)

	label := "Chilling"
	switch {
	case coding && t.agentCoding:
		label = "Co-Coding"
	case coding:
		label = "Coding"
	case t.agentBusy:
		label = "AI Working"
	case working:
		label = "Active"
	case now.Hour() >= 23 || now.Hour() < 6:
		label = "Night Owl"
	}

	dur := formatCodingDuration(t.codingSeconds)
	bubble := fmt.Sprintf("%s • %s", label, dur)
	if t.editCount > 0 {
		bubble = fmt.Sprintf("%s • %s • %d edits", label, dur, t.editCount)
	}

	return ActivitySnapshot{
		Coding:        coding,
		Working:       working,
		AgentBusy:     t.agentBusy,
		InEditor:      t.inEditor,
		EditCount:     t.editCount,
		CodingSeconds: t.codingSeconds,
		StatusLabel:   label,
		BubbleText:    bubble,
	}
}

func formatCodingDuration(secs int) string {
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	mins := secs / 60
	if mins < 60 {
		return fmt.Sprintf("%dm", mins)
	}
	hrs := mins / 60
	rem := mins % 60
	return fmt.Sprintf("%dh%02dm", hrs, rem)
}
