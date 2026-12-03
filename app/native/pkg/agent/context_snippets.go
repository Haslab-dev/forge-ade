package agent

import (
	"fmt"
	"strings"
	"time"
)

// ContextSnippet represents a quoted text snippet attached to the composer as
// a compact [Context N] chip instead of pasting long blocks into the input.
type ContextSnippet struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Source    string    `json:"source,omitempty"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

// AddContextSnippet appends a quoted context snippet to the composer.
func (as *AgentState) AddContextSnippet(source, text string) (ContextSnippet, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ContextSnippet{}, false
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	idx := len(as.ContextSnippets) + 1
	label := fmt.Sprintf("Context %d", idx)
	if strings.TrimSpace(source) != "" {
		label = fmt.Sprintf("Context %d · %s", idx, strings.TrimSpace(source))
	}
	snip := ContextSnippet{
		ID:        fmt.Sprintf("ctx-%d", time.Now().UnixNano()),
		Label:     label,
		Source:    strings.TrimSpace(source),
		Text:      trimmed,
		CreatedAt: time.Now(),
	}
	as.ContextSnippets = append(as.ContextSnippets, snip)
	return snip, true
}

// RemoveContextSnippet removes a context chip by index.
func (as *AgentState) RemoveContextSnippet(idx int) {
	as.mu.Lock()
	defer as.mu.Unlock()
	if idx < 0 || idx >= len(as.ContextSnippets) {
		return
	}
	as.ContextSnippets = append(as.ContextSnippets[:idx], as.ContextSnippets[idx+1:]...)
}

// ContextSnippetsSnapshot returns a copy of staged context chips.
func (as *AgentState) ContextSnippetsSnapshot() []ContextSnippet {
	as.mu.Lock()
	defer as.mu.Unlock()
	if len(as.ContextSnippets) == 0 {
		return nil
	}
	out := make([]ContextSnippet, len(as.ContextSnippets))
	copy(out, as.ContextSnippets)
	return out
}

// ExpandContextSnippets prepends labeled quote blocks for staged ContextSnippets.
func ExpandContextSnippets(prompt string, snippets []ContextSnippet) string {
	if len(snippets) == 0 {
		return prompt
	}
	var b strings.Builder
	b.WriteString("<quoted_context>\n")
	for i, s := range snippets {
		b.WriteString(fmt.Sprintf("[Context %d]", i+1))
		if s.Source != "" {
			b.WriteString(" (" + s.Source + ")")
		}
		b.WriteString(":\n")
		b.WriteString(s.Text)
		b.WriteString("\n\n")
	}
	b.WriteString("</quoted_context>\n\n")
	b.WriteString(prompt)
	return b.String()
}
