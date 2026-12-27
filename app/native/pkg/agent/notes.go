package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hasdev/forge-ade/core/fsutil"
)

// ThreadNote stores a user-authored global note accessible across all sessions.
type ThreadNote struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Body          string    `json:"body"`
	Role          string    `json:"role,omitempty"` // "", "brief", "setup", "memory"
	WorkspacePath string    `json:"workspacePath,omitempty"`
	Pinned        bool      `json:"pinned,omitempty"`
	Color         string    `json:"color,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func (a *AgentState) globalNotesPath() string {
	if a.engine != nil && strings.TrimSpace(a.engine.DataDir) != "" {
		return filepath.Join(a.engine.DataDir, "notes.json")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".forge-ade", "notes.json")
	}
	return ""
}

func (a *AgentState) loadGlobalNotesLocked() {
	if a.globalNotesLoaded {
		return
	}
	a.globalNotesLoaded = true
	path := a.globalNotesPath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var notes []ThreadNote
	if json.Unmarshal(data, &notes) == nil {
		a.globalNotes = notes
		a.sortGlobalNotesLocked()
	}
}

func (a *AgentState) sortGlobalNotesLocked() {
	sort.SliceStable(a.globalNotes, func(i, j int) bool {
		if a.globalNotes[i].Pinned != a.globalNotes[j].Pinned {
			return a.globalNotes[i].Pinned
		}
		ti := a.globalNotes[i].UpdatedAt
		if ti.IsZero() {
			ti = a.globalNotes[i].CreatedAt
		}
		tj := a.globalNotes[j].UpdatedAt
		if tj.IsZero() {
			tj = a.globalNotes[j].CreatedAt
		}
		return ti.After(tj)
	})
}

func (a *AgentState) saveGlobalNotesLocked() {
	path := a.globalNotesPath()
	if path == "" {
		return
	}
	if data, err := json.MarshalIndent(a.globalNotes, "", "  "); err == nil {
		_ = fsutil.WriteFileAtomic(path, data, 0o644)
	}
}

// SessionNotes returns a copy of all global notes.
func (a *AgentState) SessionNotes() []ThreadNote {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadGlobalNotesLocked()
	if len(a.globalNotes) == 0 {
		return nil
	}
	out := make([]ThreadNote, len(a.globalNotes))
	copy(out, a.globalNotes)
	return out
}

// AddSessionNote appends a new global note and persists it.
func (a *AgentState) AddSessionNote(title, body string) (ThreadNote, bool) {
	return a.AddSessionNoteWithOptions(title, body, "", false)
}

// AddSessionNoteWithOptions appends a new global note with color tag and pin state.
func (a *AgentState) AddSessionNoteWithOptions(title, body, color string, pinned bool) (ThreadNote, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadGlobalNotesLocked()
	now := time.Now()
	t := strings.TrimSpace(title)
	if t == "" {
		t = fmt.Sprintf("Note %d", len(a.globalNotes)+1)
	}
	note := ThreadNote{
		ID:        fmt.Sprintf("note-%d", now.UnixNano()),
		Title:     t,
		Body:      strings.TrimSpace(body),
		Pinned:    pinned,
		Color:     normalizeNoteColor(color),
		CreatedAt: now,
		UpdatedAt: now,
	}
	a.globalNotes = append([]ThreadNote{note}, a.globalNotes...)
	a.sortGlobalNotesLocked()
	a.saveGlobalNotesLocked()
	return note, true
}

// UpdateSessionNote updates an existing global note's title, body, color, and pin state.
func (a *AgentState) UpdateSessionNote(noteID, title, body, color string, pinned bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadGlobalNotesLocked()
	for i := range a.globalNotes {
		if a.globalNotes[i].ID == noteID {
			t := strings.TrimSpace(title)
			if t == "" {
				t = a.globalNotes[i].Title
			}
			a.globalNotes[i].Title = t
			a.globalNotes[i].Body = strings.TrimSpace(body)
			a.globalNotes[i].Color = normalizeNoteColor(color)
			a.globalNotes[i].Pinned = pinned
			a.globalNotes[i].UpdatedAt = time.Now()
			a.sortGlobalNotesLocked()
			a.saveGlobalNotesLocked()
			return true
		}
	}
	return false
}

// TogglePinSessionNote toggles the pinned state of a global note.
func (a *AgentState) TogglePinSessionNote(noteID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadGlobalNotesLocked()
	for i := range a.globalNotes {
		if a.globalNotes[i].ID == noteID {
			a.globalNotes[i].Pinned = !a.globalNotes[i].Pinned
			a.globalNotes[i].UpdatedAt = time.Now()
			a.sortGlobalNotesLocked()
			a.saveGlobalNotesLocked()
			return true
		}
	}
	return false
}

// SetSessionNoteColor sets the highlight color tag on a global note.
func (a *AgentState) SetSessionNoteColor(noteID, color string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadGlobalNotesLocked()
	for i := range a.globalNotes {
		if a.globalNotes[i].ID == noteID {
			a.globalNotes[i].Color = normalizeNoteColor(color)
			a.globalNotes[i].UpdatedAt = time.Now()
			a.saveGlobalNotesLocked()
			return true
		}
	}
	return false
}

func normalizeNoteColor(color string) string {
	switch strings.ToLower(strings.TrimSpace(color)) {
	case "accent", "info", "success", "warning", "error":
		return strings.ToLower(strings.TrimSpace(color))
	default:
		return ""
	}
}

// DeleteSessionNote removes a global note by ID.
func (a *AgentState) DeleteSessionNote(noteID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadGlobalNotesLocked()
	filtered := a.globalNotes[:0]
	for _, n := range a.globalNotes {
		if n.ID != noteID {
			filtered = append(filtered, n)
		}
	}
	a.globalNotes = filtered
	a.saveGlobalNotesLocked()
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
