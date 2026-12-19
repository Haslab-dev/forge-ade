package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// BotGroup represents a named group chat containing multiple bots where
// members can talk, comment, @mention each other, and delegate work into
// full ACP or internal agent Task Sessions.
type BotGroup struct {
	ID                  string            `json:"id"`
	Name                string            `json:"name"`
	Avatar              string            `json:"avatar,omitempty"`
	LeadBotID           string            `json:"leadBotId,omitempty"`
	MemberBotIDs        []string          `json:"memberBotIds,omitempty"`
	WhoAnswers          string            `json:"whoAnswers"`  // "lead" | "all" | "mention_only"
	BeforeAct           string            `json:"beforeAct"`   // "ask" | "auto"
	MaxHandoffs         int               `json:"maxHandoffs"` // 1, 3, 5, or 0 for unlimited
	LinkedAutomationIDs []string          `json:"linkedAutomationIds,omitempty"`
	Messages            []BotGroupMessage `json:"messages,omitempty"`
	CreatedAt           time.Time         `json:"createdAt"`
	UpdatedAt           time.Time         `json:"updatedAt"`
}

// BotGroupTaskRef links a compact status row in a Bot/Group chat to a full
// ACP or internal AgentSession record where all tool calls and logs live.
type BotGroupTaskRef struct {
	SessionID string `json:"sessionId"`
	BotID     string `json:"botId"`
	Title     string `json:"title"`
	Status    string `json:"status"` // "running" | "needs_approval" | "done" | "failed"
}

// BotGroupApproval represents an inline confirmation card inside a group
// or DM thread when BeforeAct == "ask".
type BotGroupApproval struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	TaskPrompt string `json:"taskPrompt,omitempty"`
	BotID      string `json:"botId,omitempty"`
	Resolved   bool   `json:"resolved,omitempty"`
	Decision   string `json:"decision,omitempty"` // "approved" | "skipped"
}

// BotGroupMessage is a single summary-only message in a BotGroup thread.
// Tool calls, command outputs, and thinking traces are intentionally excluded;
// they live strictly inside spawned AgentSession task records.
type BotGroupMessage struct {
	ID         string            `json:"id"`
	SenderKind string            `json:"senderKind"` // "user" | "bot"
	BotID      string            `json:"botId,omitempty"`
	ForBotID   string            `json:"forBotId,omitempty"` // e.g. "Bima · for Nina"
	Text       string            `json:"text"`
	Mentions   []string          `json:"mentions,omitempty"`
	Tasks      []BotGroupTaskRef `json:"tasks,omitempty"`
	Approval   *BotGroupApproval `json:"approval,omitempty"`
	Timestamp  time.Time         `json:"timestamp"`
}

// BotGroupStore persists BotGroups to <dir>/bot_groups.json.
type BotGroupStore struct {
	mu     sync.RWMutex
	path   string
	groups []*BotGroup
}

// NewBotGroupStore loads or initializes the group store at <dir>/bot_groups.json.
func NewBotGroupStore(dir string) *BotGroupStore {
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, ".forge-ade")
		}
	}
	st := &BotGroupStore{
		path: filepath.Join(dir, "bot_groups.json"),
	}
	st.load()
	return st
}

func (st *BotGroupStore) load() {
	if st == nil || st.path == "" {
		return
	}
	data, err := os.ReadFile(st.path)
	if err != nil {
		return
	}
	var list []*BotGroup
	if err := json.Unmarshal(data, &list); err == nil {
		st.mu.Lock()
		st.groups = list
		st.mu.Unlock()
	}
}

func (st *BotGroupStore) saveLocked() {
	if st == nil || st.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(st.path), 0o755)
	data, err := json.MarshalIndent(st.groups, "", "  ")
	if err != nil {
		return
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, st.path)
	}
}

// EnsureDefaultGroup seeds one starter group from existing bots if the store
// is empty and at least two bots are configured.
func (st *BotGroupStore) EnsureDefaultGroup(bots []*BotProfile) *BotGroup {
	if st == nil || len(bots) < 2 {
		return nil
	}
	st.mu.Lock()
	if len(st.groups) > 0 {
		first := st.groups[0]
		st.mu.Unlock()
		return first
	}
	leadID := bots[0].ID
	memberIDs := make([]string, 0, len(bots))
	for _, b := range bots {
		if b == nil {
			continue
		}
		memberIDs = append(memberIDs, b.ID)
		if b.IsOrchestrator {
			leadID = b.ID
		}
	}
	now := time.Now()
	g := &BotGroup{
		ID:           fmt.Sprintf("group-%d", now.UnixNano()),
		Name:         "Core team",
		LeadBotID:    leadID,
		MemberBotIDs: memberIDs,
		WhoAnswers:   "lead",
		BeforeAct:    "ask",
		MaxHandoffs:  3,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	st.groups = append(st.groups, g)
	st.saveLocked()
	st.mu.Unlock()
	return g
}

// List returns a snapshot of all configured bot groups.
func (st *BotGroupStore) List() []*BotGroup {
	if st == nil {
		return nil
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	out := make([]*BotGroup, len(st.groups))
	copy(out, st.groups)
	return out
}

// Get returns the group with the given ID, or nil if not found.
func (st *BotGroupStore) Get(id string) *BotGroup {
	if st == nil || id == "" {
		return nil
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, g := range st.groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// Create adds a new BotGroup and persists it to disk.
func (st *BotGroupStore) Create(g BotGroup) *BotGroup {
	if st == nil {
		return nil
	}
	now := time.Now()
	if g.ID == "" {
		g.ID = fmt.Sprintf("group-%d", now.UnixNano())
	}
	if strings.TrimSpace(g.Name) == "" {
		g.Name = "New group"
	}
	if g.WhoAnswers == "" {
		g.WhoAnswers = "lead"
	}
	if g.BeforeAct == "" {
		g.BeforeAct = "ask"
	}
	if g.MaxHandoffs == 0 {
		g.MaxHandoffs = 3
	}
	if g.CreatedAt.IsZero() {
		g.CreatedAt = now
	}
	g.UpdatedAt = now
	cp := g
	st.mu.Lock()
	st.groups = append(st.groups, &cp)
	st.saveLocked()
	st.mu.Unlock()
	return &cp
}

// UpdatePolicy updates routing and guardrail settings for a group.
func (st *BotGroupStore) UpdatePolicy(groupID, whoAnswers, beforeAct string, maxHandoffs int) *BotGroup {
	if st == nil || groupID == "" {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, g := range st.groups {
		if g.ID == groupID {
			if whoAnswers != "" {
				g.WhoAnswers = whoAnswers
			}
			if beforeAct != "" {
				g.BeforeAct = beforeAct
			}
			g.MaxHandoffs = maxHandoffs
			g.UpdatedAt = time.Now()
			st.saveLocked()
			return g
		}
	}
	return nil
}

// AddMember adds botID to groupID if not already present.
func (st *BotGroupStore) AddMember(groupID, botID string) {
	if st == nil || groupID == "" || botID == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, g := range st.groups {
		if g.ID != groupID {
			continue
		}
		for _, id := range g.MemberBotIDs {
			if id == botID {
				return
			}
		}
		g.MemberBotIDs = append(g.MemberBotIDs, botID)
		if g.LeadBotID == "" {
			g.LeadBotID = botID
		}
		g.UpdatedAt = time.Now()
		st.saveLocked()
		return
	}
}

// RemoveMember removes botID from groupID.
func (st *BotGroupStore) RemoveMember(groupID, botID string) {
	if st == nil || groupID == "" || botID == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, g := range st.groups {
		if g.ID != groupID {
			continue
		}
		next := make([]string, 0, len(g.MemberBotIDs))
		for _, id := range g.MemberBotIDs {
			if id != botID {
				next = append(next, id)
			}
		}
		g.MemberBotIDs = next
		if g.LeadBotID == botID {
			if len(next) > 0 {
				g.LeadBotID = next[0]
			} else {
				g.LeadBotID = ""
			}
		}
		g.UpdatedAt = time.Now()
		st.saveLocked()
		return
	}
}

// AppendMessage adds a summary-only message to a group's history and persists.
func (st *BotGroupStore) AppendMessage(groupID string, msg BotGroupMessage) *BotGroupMessage {
	if st == nil || groupID == "" {
		return nil
	}
	if msg.ID == "" {
		msg.ID = fmt.Sprintf("gmsg-%d", time.Now().UnixNano())
	}
	if msg.Timestamp.IsZero() {
		msg.Timestamp = time.Now()
	}
	msg.Text = StripBotToolNoise(msg.Text)
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, g := range st.groups {
		if g.ID == groupID {
			g.Messages = append(g.Messages, msg)
			g.UpdatedAt = msg.Timestamp
			st.saveLocked()
			cp := msg
			return &cp
		}
	}
	return nil
}

// ResolveApproval marks a group approval card as approved or skipped.
func (st *BotGroupStore) ResolveApproval(groupID, msgID, decision string) *BotGroupApproval {
	if st == nil || groupID == "" || msgID == "" {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, g := range st.groups {
		if g.ID != groupID {
			continue
		}
		for i := range g.Messages {
			if g.Messages[i].ID == msgID && g.Messages[i].Approval != nil {
				g.Messages[i].Approval.Resolved = true
				g.Messages[i].Approval.Decision = decision
				g.UpdatedAt = time.Now()
				st.saveLocked()
				cp := *g.Messages[i].Approval
				return &cp
			}
		}
	}
	return nil
}

// Delete removes a group by ID.
func (st *BotGroupStore) Delete(groupID string) {
	if st == nil || groupID == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	next := make([]*BotGroup, 0, len(st.groups))
	for _, g := range st.groups {
		if g.ID != groupID {
			next = append(next, g)
		}
	}
	st.groups = next
	st.saveLocked()
}

var (
	mentionRe      = regexp.MustCompile(`@([A-Za-z0-9_-]+)`)
	thinkBlockRe   = regexp.MustCompile(`(?s)<think>.*?</think>`)
	toolBlockRe    = regexp.MustCompile(`(?s)<tool_call>.*?</tool_call>`)
	toolResultRe   = regexp.MustCompile(`(?s)<tool_result>.*?</tool_result>`)
	toolCallLineRe = regexp.MustCompile(`(?m)^\s*\[(?:tool|thinking|progress)\].*$`)
)

// ParseBotMentions resolves @BotName tokens inside text against the given bot list.
func ParseBotMentions(text string, bots []*BotProfile) []string {
	matches := mentionRe.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 || len(bots) == 0 {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	for _, m := range matches {
		token := strings.ToLower(m[1])
		for _, b := range bots {
			if b == nil {
				continue
			}
			bName := strings.ToLower(strings.ReplaceAll(b.Name, " ", ""))
			bID := strings.ToLower(b.ID)
			if token == bName || token == strings.ToLower(b.Name) || token == bID {
				if _, ok := seen[b.ID]; !ok {
					seen[b.ID] = struct{}{}
					out = append(out, b.ID)
				}
			}
		}
	}
	return out
}

// StripBotToolNoise removes tool-call, thinking, and raw progress blocks so
// Bot DM and Group chats remain strictly summary-only.
func StripBotToolNoise(text string) string {
	s := thinkBlockRe.ReplaceAllString(text, "")
	s = toolBlockRe.ReplaceAllString(s, "")
	s = toolResultRe.ReplaceAllString(s, "")
	s = toolCallLineRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

// RouteGroupTargets determines which bots should respond to a message based
// on explicit @mentions, the group's WhoAnswers policy, and hand-off depth.
func RouteGroupTargets(g *BotGroup, msg BotGroupMessage, bots []*BotProfile, handoffDepth int) []string {
	if g == nil {
		return nil
	}
	if g.MaxHandoffs > 0 && handoffDepth >= g.MaxHandoffs {
		return nil
	}
	isMember := func(id string) bool {
		for _, mid := range g.MemberBotIDs {
			if mid == id {
				return true
			}
		}
		return false
	}
	isPaused := func(id string) bool {
		for _, b := range bots {
			if b != nil && b.ID == id {
				return b.Paused
			}
		}
		return true
	}

	// Explicit @mentions always win (excluding the sender bot itself).
	if len(msg.Mentions) > 0 {
		var targets []string
		for _, id := range msg.Mentions {
			if id != msg.BotID && isMember(id) && !isPaused(id) {
				targets = append(targets, id)
			}
		}
		if len(targets) > 0 {
			return targets
		}
	}

	// Bots do not broadcast automatically without @mentions to prevent loops.
	if msg.SenderKind == "bot" {
		return nil
	}

	switch g.WhoAnswers {
	case "mention_only":
		return nil
	case "all":
		var targets []string
		for _, mid := range g.MemberBotIDs {
			if !isPaused(mid) {
				targets = append(targets, mid)
			}
		}
		return targets
	default: // "lead"
		if g.LeadBotID != "" && isMember(g.LeadBotID) && !isPaused(g.LeadBotID) {
			return []string{g.LeadBotID}
		}
		for _, mid := range g.MemberBotIDs {
			if !isPaused(mid) {
				return []string{mid}
			}
		}
		return nil
	}
}
