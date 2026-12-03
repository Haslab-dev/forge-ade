package agent

import (
	"fmt"
	"strings"
	"time"
)

// ThreadNote stores a user-authored note scoped to a single agent session.
type ThreadNote struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (a *AgentState) findActiveSessionLocked() *AgentSession {
	for _, s := range a.Sessions {
		if s.ID == a.ActiveSessionID {
			return s
		}
	}
	return nil
}

// SessionNotes returns a copy of the active session's thread notes.
func (a *AgentState) SessionNotes() []ThreadNote {
	a.mu.Lock()
	defer a.mu.Unlock()
	sess := a.findActiveSessionLocked()
	if sess == nil || len(sess.Notes) == 0 {
		return nil
	}
	out := make([]ThreadNote, len(sess.Notes))
	copy(out, sess.Notes)
	return out
}

// AddSessionNote appends a new note to the active session and persists it.
func (a *AgentState) AddSessionNote(title, body string) (ThreadNote, bool) {
	a.mu.Lock()
	sess := a.findActiveSessionLocked()
	if sess == nil {
		a.mu.Unlock()
		return ThreadNote{}, false
	}
	now := time.Now()
	t := strings.TrimSpace(title)
	if t == "" {
		t = fmt.Sprintf("Note %d", len(sess.Notes)+1)
	}
	note := ThreadNote{
		ID:        fmt.Sprintf("note-%d", now.UnixNano()),
		Title:     t,
		Body:      strings.TrimSpace(body),
		CreatedAt: now,
		UpdatedAt: now,
	}
	sess.Notes = append(sess.Notes, note)
	a.mu.Unlock()
	a.SaveSessionToDisk(sess)
	return note, true
}

// DeleteSessionNote removes a note by ID from the active session.
func (a *AgentState) DeleteSessionNote(noteID string) {
	a.mu.Lock()
	sess := a.findActiveSessionLocked()
	if sess == nil {
		a.mu.Unlock()
		return
	}
	filtered := sess.Notes[:0]
	for _, n := range sess.Notes {
		if n.ID != noteID {
			filtered = append(filtered, n)
		}
	}
	sess.Notes = filtered
	a.mu.Unlock()
	a.SaveSessionToDisk(sess)
}

// ExpandNoteMentions appends referenced thread note contents when the prompt
// contains @note or @note:<slug> tokens.
func ExpandNoteMentions(prompt string, notes []ThreadNote) string {
	if len(notes) == 0 || !strings.Contains(prompt, "@note") {
		return prompt
	}
	lower := strings.ToLower(prompt)
	var matched []ThreadNote
	if strings.Contains(lower, "@note ") || strings.HasSuffix(lower, "@note") {
		matched = append(matched, notes...)
	} else {
		for _, n := range notes {
			slug := strings.ToLower(NoteSlug(n.Title))
			if slug != "" && strings.Contains(lower, "@note:"+slug) {
				matched = append(matched, n)
			}
		}
	}
	if len(matched) == 0 {
		return prompt
	}
	var b strings.Builder
	b.WriteString(prompt)
	b.WriteString("\n\n<thread_notes>\n")
	for _, n := range matched {
		b.WriteString("## ")
		b.WriteString(n.Title)
		b.WriteString("\n")
		b.WriteString(n.Body)
		b.WriteString("\n\n")
	}
	b.WriteString("</thread_notes>")
	return b.String()
}

// NoteSlug normalizes a note title into an autocomplete-safe mention token.
func NoteSlug(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = strings.ReplaceAll(s, " ", "-")
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
