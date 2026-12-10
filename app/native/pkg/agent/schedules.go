package agent

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// ScheduleUpdateEvent represents a parsed events.AgentScheduleUpdate payload
// emitted by RakitKode's schedule / job-timer manager.
type ScheduleUpdateEvent struct {
	ID              string
	SessionID       string
	Status          string // "", "fired", "rearmed", "cancelled", "error"
	Prompt          string
	TaskID          string
	CronExpr        string
	DurationSeconds int
	NextRun         time.Time
	Early           bool
	Active          bool
	Error           string
}

// SessionSchedule tracks an active or recently completed agent timer/cron job
// for display in the floating status bar, background shell popover, and drawer.
type SessionSchedule struct {
	ID              string
	SessionID       string
	Prompt          string
	TaskID          string
	CronExpr        string
	DurationSeconds int
	NextRun         time.Time
	Status          string // "active", "fired", "rearmed", "cancelled", "error"
	Early           bool
	Active          bool
	Error           string
	UpdatedAt       time.Time
}

// HandleScheduleUpdate records an AgentScheduleUpdate event for the owning
// session and appends a compact timeline notice when a timer fires.
func (as *AgentState) HandleScheduleUpdate(ev ScheduleUpdateEvent) {
	if as == nil || ev.ID == "" {
		return
	}
	now := time.Now()

	as.mu.Lock()
	sessionID := ev.SessionID
	if sessionID == "" {
		sessionID = as.ActiveSessionID
	}
	if sessionID == "" {
		as.mu.Unlock()
		return
	}
	if as.schedules == nil {
		as.schedules = make(map[string]map[string]*SessionSchedule)
	}
	byID := as.schedules[sessionID]
	if byID == nil {
		byID = make(map[string]*SessionSchedule)
		as.schedules[sessionID] = byID
	}

	item, exists := byID[ev.ID]
	if !exists {
		item = &SessionSchedule{
			ID:        ev.ID,
			SessionID: sessionID,
		}
		byID[ev.ID] = item
	}

	prevStatus := item.Status
	status := strings.TrimSpace(ev.Status)
	if status == "" {
		if ev.Active {
			status = "active"
		} else {
			status = "inactive"
		}
	}
	item.Status = status
	item.Active = ev.Active
	item.Early = ev.Early
	item.UpdatedAt = now
	if ev.Prompt != "" {
		item.Prompt = ev.Prompt
	}
	if ev.TaskID != "" {
		item.TaskID = ev.TaskID
	}
	if ev.CronExpr != "" {
		item.CronExpr = ev.CronExpr
	}
	if ev.DurationSeconds > 0 {
		item.DurationSeconds = ev.DurationSeconds
	}
	if !ev.NextRun.IsZero() {
		item.NextRun = ev.NextRun
	}
	if ev.Error != "" {
		item.Error = ev.Error
	}

	// Prune stale inactive entries (> 5 minutes) to bound map size across long
	// sessions. Active timers are never pruned.
	as.pruneStaleSchedulesLocked(sessionID, schedulePruneMaxAge, now)

	// Append a lightweight timeline notice when a one-shot timer fires
	// (either early because the background task finished, or on timeout).
	var invalidate func()
	if status == "fired" && prevStatus != "fired" {
		var sess *AgentSession
		for _, s := range as.Sessions {
			if s.ID == sessionID {
				sess = s
				break
			}
		}
		if sess != nil {
			title := "timer fired"
			if item.Early {
				title = "early done"
			}
			var detail strings.Builder
			if item.TaskID != "" {
				detail.WriteString("task ")
				detail.WriteString(item.TaskID)
			}
			if item.Prompt != "" {
				if detail.Len() > 0 {
					detail.WriteString(" · ")
				}
				detail.WriteString(item.Prompt)
			}
			as.NextID++
			sess.Messages = append(sess.Messages, &ChatMessage{
				ID:        as.NextID,
				Role:      "schedule",
				Title:     title,
				Text:      detail.String(),
				Timestamp: now,
				Done:      true,
			})
			if sess.ID == as.ActiveSessionID {
				as.Messages = sess.Messages
			}
		}
	}
	as.uiVersion++
	invalidate = as.Invalidate
	as.mu.Unlock()

	if invalidate != nil {
		invalidate()
	}
}

// SchedulesForSession returns a snapshot of all tracked schedules for a session,
// ordered with active schedules first, then most recently updated.
func (as *AgentState) SchedulesForSession(sessionID string) []SessionSchedule {
	if as == nil {
		return nil
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	if sessionID == "" {
		sessionID = as.ActiveSessionID
	}
	byID := as.schedules[sessionID]
	if len(byID) == 0 {
		return nil
	}
	out := make([]SessionSchedule, 0, len(byID))
	for _, s := range byID {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

// VisibleSchedules returns active schedules plus recently completed/fired
// schedules (within 45s) so status badges like "early done" remain visible
// briefly after a background task wakes the agent.
func (as *AgentState) VisibleSchedules(sessionID string, now time.Time) []SessionSchedule {
	all := as.SchedulesForSession(sessionID)
	if len(all) == 0 {
		return nil
	}
	out := make([]SessionSchedule, 0, len(all))
	for _, s := range all {
		if s.Active || now.Sub(s.UpdatedAt) <= 45*time.Second {
			out = append(out, s)
		}
	}
	return out
}

// HasActiveSchedule reports whether any session has an active schedule timer
// that needs periodic 1-second UI countdown redraws.
func (as *AgentState) HasActiveSchedule() bool {
	if as == nil {
		return false
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	for _, byID := range as.schedules {
		for _, s := range byID {
			if s.Active {
				return true
			}
		}
	}
	return false
}

// schedulePruneMaxAge bounds how long a completed/fired timer's history entry is
// kept before it is pruned from session state.
const schedulePruneMaxAge = 5 * time.Minute

// pruneStaleSchedulesLocked removes inactive schedule entries older than maxAge
// for a single session and returns how many were removed. Entries that are still
// Active are always preserved. Callers must hold as.mu.
func (as *AgentState) pruneStaleSchedulesLocked(sessionID string, maxAge time.Duration, now time.Time) int {
	byID := as.schedules[sessionID]
	if len(byID) == 0 {
		return 0
	}
	removed := 0
	for id, s := range byID {
		if s == nil || s.Active {
			continue
		}
		if now.Sub(s.UpdatedAt) > maxAge {
			delete(byID, id)
			removed++
		}
	}
	return removed
}

// PruneStaleSchedules removes inactive (fired/cancelled/error) schedule entries
// for a session that are older than maxAge, returning how many were removed.
// Timer entries that are still Active are never removed. A zero now defaults to
// time.Now(), and an empty sessionID falls back to the active session.
func (as *AgentState) PruneStaleSchedules(sessionID string, maxAge time.Duration, now time.Time) int {
	if as == nil {
		return 0
	}
	if now.IsZero() {
		now = time.Now()
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	if sessionID == "" {
		sessionID = as.ActiveSessionID
	}
	removed := as.pruneStaleSchedulesLocked(sessionID, maxAge, now)
	if removed > 0 {
		as.uiVersion++
	}
	return removed
}

// ClearCompletedSchedules removes all inactive (fired/cancelled/error) schedule
// entries for a session and returns how many were removed.
func (as *AgentState) ClearCompletedSchedules(sessionID string) int {
	if as == nil {
		return 0
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	if sessionID == "" {
		sessionID = as.ActiveSessionID
	}
	byID := as.schedules[sessionID]
	removed := 0
	for id, s := range byID {
		if !s.Active {
			delete(byID, id)
			removed++
		}
	}
	if removed > 0 {
		as.uiVersion++
	}
	return removed
}

// ScheduleSummaryCounts counts schedules for a session by outcome:
// active timers, early-done fires, regular fired timers, and errors.
func (as *AgentState) ScheduleSummaryCounts(sessionID string) (active int, earlyDone int, fired int, errCount int) {
	if as == nil {
		return
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	if sessionID == "" {
		sessionID = as.ActiveSessionID
	}
	for _, s := range as.schedules[sessionID] {
		if s.Active {
			active++
			continue
		}
		switch s.Status {
		case "fired":
			if s.Early {
				earlyDone++
			} else {
				fired++
			}
		case "error":
			errCount++
		}
	}
	return
}

// FormatScheduleRemaining formats a remaining timer duration compactly.
func FormatScheduleRemaining(d time.Duration) string {
	if d <= 0 {
		return "0s"
	}
	d = d.Truncate(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		m := int(d.Minutes())
		s := int(d.Seconds()) % 60
		if s == 0 {
			return fmt.Sprintf("%dm", m)
		}
		return fmt.Sprintf("%dm %ds", m, s)
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if m == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}
