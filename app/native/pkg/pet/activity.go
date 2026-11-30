package pet

import (
	"fmt"
	"sync"
	"time"
)

// ActivityTracker records real-time coding, user interaction, and multi-session
// agent workload in ForgeADE and translates it into pet Context + status.
type ActivityTracker struct {
	mu sync.Mutex

	lastEditAt     time.Time
	lastKeyAt      time.Time
	lastActivityAt time.Time
	sessionStartAt time.Time
	restedUntil    time.Time // set when user gives snack/coffee/headpat

	inEditor        bool
	terminalOpen    bool
	agentBusy       bool
	agentCoding     bool
	runningSessions int
	activeSubagents int
	openTabs        int

	editCount     int
	promptCount   int
	codingSeconds int
	fatiguePoints int // increases with continuous work & high session load; resets on rest/snack
	lastTickAt    time.Time
}

// ActivitySnapshot is a point-in-time view of coding activity & pet mood.
type ActivitySnapshot struct {
	Coding          bool
	Working         bool
	Dizzy           bool
	Exhausted       bool
	AgentBusy       bool
	InEditor        bool
	RunningSessions int
	ActiveSubagents int
	TotalLoad       int
	EditCount       int
	PromptCount     int
	CodingSeconds   int
	EnergyPct       int
	StatusLabel     string
	BubbleText      string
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

// RecordKeystroke records user typing in the editor, composer, or terminal.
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

// RecordPrompt records a user prompt sent to an agent session.
func (t *ActivityTracker) RecordPrompt() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	t.lastActivityAt = now
	t.promptCount++
}

// RecordInteraction records general user UI activity (switching tabs/modes).
func (t *ActivityTracker) RecordInteraction() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lastActivityAt = time.Now()
}

// GiveRest restores pet energy (e.g. from snack, coffee, or headpat).
func (t *ActivityTracker) GiveRest(boost time.Duration) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fatiguePoints = 0
	t.restedUntil = time.Now().Add(boost)
}

// SetEnvironment updates the active UI mode, agent state, and multi-session load.
func (t *ActivityTracker) SetEnvironment(inEditor, terminalOpen, agentBusy, agentCoding bool) {
	t.SetWorkload(inEditor, terminalOpen, agentBusy, agentCoding, 0, 0, 0)
}

// SetWorkload updates UI mode and multi-session agent/subagent load counts.
func (t *ActivityTracker) SetWorkload(inEditor, terminalOpen, agentBusy, agentCoding bool, runningSessions, activeSubagents, openTabs int) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.inEditor = inEditor
	t.terminalOpen = terminalOpen
	t.agentBusy = agentBusy
	t.agentCoding = agentCoding
	t.runningSessions = runningSessions
	t.activeSubagents = activeSubagents
	t.openTabs = openTabs
	if agentBusy || runningSessions > 0 {
		t.lastActivityAt = time.Now()
	}
}

// Tick advances the coding duration and fatigue counters.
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
	secs := int(dt.Round(time.Second).Seconds())
	if secs <= 0 {
		secs = 1
	}
	if t.isCodingLocked(now) {
		t.codingSeconds += secs
	}
	load := t.runningSessions + t.activeSubagents
	if now.After(t.restedUntil) {
		switch {
		case load >= 3:
			t.fatiguePoints += secs * 4
		case load >= 2 || t.isCodingLocked(now):
			t.fatiguePoints += secs
		case t.fatiguePoints > 0:
			// Slowly recover when idle
			t.fatiguePoints -= secs * 2
			if t.fatiguePoints < 0 {
				t.fatiguePoints = 0
			}
		}
	}
}

func (t *ActivityTracker) isCodingLocked(now time.Time) bool {
	recentEdit := !t.lastEditAt.IsZero() && now.Sub(t.lastEditAt) < 45*time.Second
	recentKey := !t.lastKeyAt.IsZero() && now.Sub(t.lastKeyAt) < 30*time.Second
	return recentEdit || (t.inEditor && recentKey) || t.agentCoding
}

func (t *ActivityTracker) isWorkingLocked(now time.Time) bool {
	recentAct := !t.lastActivityAt.IsZero() && now.Sub(t.lastActivityAt) < 2*time.Minute
	return t.agentBusy || t.runningSessions > 0 || t.terminalOpen || t.inEditor || recentAct
}

func (t *ActivityTracker) isDizzyLocked() bool {
	return t.runningSessions >= 2 || (t.runningSessions+t.activeSubagents) >= 3
}

func (t *ActivityTracker) isExhaustedLocked(now time.Time) bool {
	if !t.restedUntil.IsZero() && now.Before(t.restedUntil) {
		return false
	}
	// ~30 minutes of continuous coding/load (1800 fatigue points) or heavy 4+ concurrent load
	return t.fatiguePoints >= 1800 || (t.runningSessions+t.activeSubagents) >= 4
}

// Context returns the policy Context for the current moment.
func (t *ActivityTracker) Context(now time.Time) Context {
	if t == nil {
		return Context{Now: now}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return Context{
		Now:       now,
		Coding:    t.isCodingLocked(now),
		Working:   t.isWorkingLocked(now),
		Dizzy:     t.isDizzyLocked(),
		Exhausted: t.isExhaustedLocked(now),
	}
}

// Snapshot returns a full status snapshot for UI display.
func (t *ActivityTracker) Snapshot(now time.Time) ActivitySnapshot {
	if t == nil {
		return ActivitySnapshot{StatusLabel: "Chilling", EnergyPct: 100}
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	coding := t.isCodingLocked(now)
	working := t.isWorkingLocked(now)
	dizzy := t.isDizzyLocked()
	exhausted := t.isExhaustedLocked(now)
	totalLoad := t.runningSessions + t.activeSubagents

	energy := 100 - (t.fatiguePoints * 100 / 1800)
	if energy < 0 {
		energy = 0
	}
	if energy > 100 {
		energy = 100
	}

	label := "Chilling"
	switch {
	case dizzy && exhausted:
		label = fmt.Sprintf("Overloaded (%d)", totalLoad)
	case dizzy:
		label = fmt.Sprintf("Dizzy (%d)", totalLoad)
	case exhausted:
		label = "Exhausted"
	case coding && t.agentCoding:
		label = "Co-Coding"
	case coding:
		label = "Coding"
	case t.agentBusy || t.runningSessions > 0:
		if totalLoad > 1 {
			label = fmt.Sprintf("AI Busy (%d)", totalLoad)
		} else {
			label = "AI Working"
		}
	case working:
		label = "Active"
	case now.Hour() >= 23 || now.Hour() < 6:
		label = "Night Owl"
	}

	dur := formatCodingDuration(t.codingSeconds)
	var bubble string
	switch {
	case dizzy:
		bubble = fmt.Sprintf("Whoa! %d active tasks — so dizzy! 😵", totalLoad)
	case exhausted:
		bubble = fmt.Sprintf("Need a break (%s coding, %d%% energy) 😮‍💨", dur, energy)
	case t.editCount > 0:
		bubble = fmt.Sprintf("%s • %s • %d edits", label, dur, t.editCount)
	default:
		bubble = fmt.Sprintf("%s • %s • %d%% energy", label, dur, energy)
	}

	return ActivitySnapshot{
		Coding:          coding,
		Working:         working,
		Dizzy:           dizzy,
		Exhausted:       exhausted,
		AgentBusy:       t.agentBusy || t.runningSessions > 0,
		InEditor:        t.inEditor,
		RunningSessions: t.runningSessions,
		ActiveSubagents: t.activeSubagents,
		TotalLoad:       totalLoad,
		EditCount:       t.editCount,
		PromptCount:     t.promptCount,
		CodingSeconds:   t.codingSeconds,
		EnergyPct:       energy,
		StatusLabel:     label,
		BubbleText:      bubble,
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
