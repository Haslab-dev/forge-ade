package agent

import (
	"fmt"
	"strings"
	"time"
)

// ForkSessionFromMessage branches a new session from an existing session up to
// (and including) the message with targetMsgID.
func (as *AgentState) ForkSessionFromMessage(sessionID string, targetMsgID int) *AgentSession {
	as.mu.Lock()
	var orig *AgentSession
	for _, s := range as.Sessions {
		if s != nil && s.ID == sessionID {
			orig = s
			break
		}
	}
	if orig == nil {
		as.mu.Unlock()
		return nil
	}

	now := time.Now()
	var copiedMsgs []*ChatMessage
	for _, m := range orig.Messages {
		if m == nil {
			continue
		}
		cp := *m
		cp.Tools = append([]*ToolExecution(nil), m.Tools...)
		cp.Changes = append([]*FileChange(nil), m.Changes...)
		cp.Blocks = append([]*MessageBlock(nil), m.Blocks...)
		copiedMsgs = append(copiedMsgs, &cp)
		if m.ID == targetMsgID {
			break
		}
	}

	baseTitle := strings.TrimSpace(orig.Title)
	if baseTitle == "" {
		baseTitle = "Session"
	}
	forked := &AgentSession{
		ID:              fmt.Sprintf("fork-%d", now.UnixNano()),
		Title:           "Fork · " + baseTitle,
		Status:          "idle",
		CreatedAt:       now,
		UpdatedAt:       now,
		Messages:        copiedMsgs,
		Tasks:           NewTaskManager(),
		Model:           orig.Model,
		Provider:        orig.Provider,
		AgentID:         orig.AgentID,
		AgentType:       orig.AgentType,
		WorkspacePath:   orig.WorkspacePath,
		WorktreeBranch:  orig.WorktreeBranch,
		ParentSessionID: orig.ID,
		Notes:           append([]ThreadNote(nil), orig.Notes...),
	}
	as.Sessions = append([]*AgentSession{forked}, as.Sessions...)
	as.ActiveSessionID = forked.ID
	as.Messages = forked.Messages
	as.ActiveModel = forked.Model
	as.ActiveProvider = forked.Provider
	as.ActiveAgentID = forked.AgentID
	as.ActiveAgentType = forked.AgentType
	as.mu.Unlock()

	as.SaveSessionToDisk(forked)
	return forked
}
