package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BotProfile defines a persistent Local ForgeADE Bot (inspired by Orca Bots):
// a named autonomous persona with its own Home Chat, persona instructions,
// limitations/guardrails, and workspace scope. Harness/agent is inherited from
// the parent chat unless explicitly overridden.
type BotProfile struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Role            string    `json:"role"`
	SystemPrompt    string    `json:"systemPrompt,omitempty"`
	Limitations     string    `json:"limitations,omitempty"`
	AgentID         string    `json:"agentId,omitempty"`
	AgentType       string    `json:"agentType,omitempty"`       // optional override; empty = inherit from parent chat
	Provider        string    `json:"provider,omitempty"`        // optional provider override (for internal RakitKode)
	Model           string    `json:"model,omitempty"`           // optional model override
	ReasoningEffort string    `json:"reasoningEffort,omitempty"` // optional reasoning effort: off, low, medium, high, xhigh
	WorkspacePath   string    `json:"workspacePath,omitempty"`
	HomeSessionID   string    `json:"homeSessionId,omitempty"`
	Avatar          string    `json:"avatar,omitempty"`
	Paused          bool      `json:"paused,omitempty"`
	IsOrchestrator  bool      `json:"isOrchestrator,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
}

// FormatPersonaInstructions formats the bot's identity, standing instructions,
// and limitations into a single prompt block.
func (b *BotProfile) FormatPersonaInstructions() string {
	if b == nil {
		return ""
	}
	var parts []string
	if r := strings.TrimSpace(b.Role); r != "" {
		parts = append(parts, fmt.Sprintf("Persona: %s (%s)", b.Name, r))
	} else if n := strings.TrimSpace(b.Name); n != "" {
		parts = append(parts, fmt.Sprintf("Persona: %s", n))
	}
	if sp := strings.TrimSpace(b.SystemPrompt); sp != "" {
		parts = append(parts, sp)
	}
	if lim := strings.TrimSpace(b.Limitations); lim != "" {
		parts = append(parts, "Limitations & Guardrails:\n"+lim)
	}
	return strings.Join(parts, "\n\n")
}

// BotStore persists Local Bot profiles to disk (<dir>/bots.json).
type BotStore struct {
	mu   sync.RWMutex
	path string
	bots []*BotProfile
}

// NewBotStore loads or initializes the local bot catalog at <dir>/bots.json.
func NewBotStore(dir string) *BotStore {
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, ".forge-ade")
		}
	}
	st := &BotStore{
		path: filepath.Join(dir, "bots.json"),
	}
	st.load()
	return st
}

func (st *BotStore) load() {
	if st == nil || st.path == "" {
		return
	}
	data, err := os.ReadFile(st.path)
	if err != nil {
		return
	}
	var list []*BotProfile
	if err := json.Unmarshal(data, &list); err == nil {
		st.mu.Lock()
		st.bots = list
		st.mu.Unlock()
	}
}

func (st *BotStore) saveLocked() {
	if st == nil || st.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(st.path), 0o755)
	data, err := json.MarshalIndent(st.bots, "", "  ")
	if err != nil {
		return
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, st.path)
	}
}

// List returns a snapshot of all configured local bots.
func (st *BotStore) List() []*BotProfile {
	if st == nil {
		return nil
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	out := make([]*BotProfile, len(st.bots))
	copy(out, st.bots)
	return out
}

// Get finds a bot by ID.
func (st *BotStore) Get(id string) *BotProfile {
	if st == nil {
		return nil
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, b := range st.bots {
		if b != nil && b.ID == id {
			return b
		}
	}
	return nil
}

// Create adds a new local bot profile and persists it.
func (st *BotStore) Create(b BotProfile) *BotProfile {
	if st == nil {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()

	if b.ID == "" {
		b.ID = fmt.Sprintf("bot-%d", time.Now().UnixNano())
	}
	if strings.TrimSpace(b.Name) == "" {
		b.Name = "Forge Bot"
	}
	if b.AgentID != "" && b.AgentType == "" {
		if b.AgentID == "agent-internal" {
			b.AgentType = "internal"
		} else {
			b.AgentType = "acp"
		}
	}
	if b.CreatedAt.IsZero() {
		b.CreatedAt = time.Now()
	}
	cp := b
	st.bots = append(st.bots, &cp)
	st.saveLocked()
	return &cp
}

// FindByHomeSessionID returns a copy of the bot whose HomeSessionID matches sessionID, or nil.
func (st *BotStore) FindByHomeSessionID(sessionID string) *BotProfile {
	if st == nil || sessionID == "" {
		return nil
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, b := range st.bots {
		if b != nil && b.HomeSessionID == sessionID {
			cp := *b
			return &cp
		}
	}
	return nil
}

// ReconcileBotSessions backfills BotID on any loaded session that matches a bot's HomeSessionID.
func (as *AgentState) ReconcileBotSessions(store *BotStore) {
	if as == nil || store == nil {
		return
	}
	bots := store.List()
	if len(bots) == 0 {
		return
	}
	byHome := make(map[string]*BotProfile, len(bots))
	for _, b := range bots {
		if b != nil && b.HomeSessionID != "" {
			byHome[b.HomeSessionID] = b
		}
	}
	if len(byHome) == 0 {
		return
	}
	var updated []*AgentSession
	as.mu.Lock()
	for _, s := range as.Sessions {
		if s == nil {
			continue
		}
		if b := byHome[s.ID]; b != nil && s.BotID != b.ID {
			s.BotID = b.ID
			updated = append(updated, s)
		}
	}
	as.mu.Unlock()
	for _, s := range updated {
		as.SaveSessionToDisk(s)
	}
}

// UpdateHomeSession links a bot to its Home Chat session ID and persists.
func (st *BotStore) UpdateHomeSession(botID, sessionID string) {
	if st == nil || botID == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, b := range st.bots {
		if b != nil && b.ID == botID {
			b.HomeSessionID = sessionID
			st.saveLocked()
			return
		}
	}
}

// UpdateAvatar sets the bot's avatar (embedded preset filename or custom image path) and persists.
func (st *BotStore) UpdateAvatar(botID, avatar string) {
	if st == nil || botID == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, b := range st.bots {
		if b != nil && b.ID == botID {
			b.Avatar = strings.TrimSpace(avatar)
			st.saveLocked()
			return
		}
	}
}

// Update edits a bot's name, role, standing instructions, and default harness and persists.
func (st *BotStore) Update(botID, name, role, systemPrompt, agentID, agentType string) *BotProfile {
	if st == nil || botID == "" {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, b := range st.bots {
		if b != nil && b.ID == botID {
			if n := strings.TrimSpace(name); n != "" {
				b.Name = n
			}
			b.Role = strings.TrimSpace(role)
			b.SystemPrompt = strings.TrimSpace(systemPrompt)
			if strings.TrimSpace(agentID) != "" {
				b.AgentID = strings.TrimSpace(agentID)
			}
			if strings.TrimSpace(agentType) != "" {
				b.AgentType = strings.TrimSpace(agentType)
			}
			st.saveLocked()
			cp := *b
			return &cp
		}
	}
	return nil
}

// UpdatePersona updates a bot's editable persona fields (name, role, system prompt,
// limitations, workspace scope) and clears any pinned harness so it inherits from
// the parent chat.
func (st *BotStore) UpdatePersona(botID, name, role, systemPrompt, limitations, workspacePath string) *BotProfile {
	if st == nil || botID == "" {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, b := range st.bots {
		if b != nil && b.ID == botID {
			if trimmed := strings.TrimSpace(name); trimmed != "" {
				b.Name = trimmed
			}
			b.Role = strings.TrimSpace(role)
			b.SystemPrompt = strings.TrimSpace(systemPrompt)
			b.Limitations = strings.TrimSpace(limitations)
			b.WorkspacePath = strings.TrimSpace(workspacePath)
			b.AgentID = ""
			b.AgentType = ""
			st.saveLocked()
			cp := *b
			return &cp
		}
	}
	return nil
}

// TogglePause flips the paused flag for a bot.
func (st *BotStore) TogglePause(botID string) {
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, b := range st.bots {
		if b != nil && b.ID == botID {
			b.Paused = !b.Paused
			st.saveLocked()
			return
		}
	}
}

// Delete removes a bot by ID.
func (st *BotStore) Delete(botID string) {
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	out := st.bots[:0]
	for _, b := range st.bots {
		if b != nil && b.ID != botID {
			out = append(out, b)
		}
	}
	st.bots = out
	st.saveLocked()
}

// UpdateConfig updates a bot's editable persona fields plus optional harness/ACP,
// provider, model, and reasoning effort overrides. Empty override fields inherit
// from the active/parent session.
func (st *BotStore) UpdateConfig(botID, name, role, systemPrompt, limitations, workspacePath, agentID, agentType, provider, model, reasoningEffort string) *BotProfile {
	if st == nil || botID == "" {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, b := range st.bots {
		if b != nil && b.ID == botID {
			if trimmed := strings.TrimSpace(name); trimmed != "" {
				b.Name = trimmed
			}
			b.Role = strings.TrimSpace(role)
			b.SystemPrompt = strings.TrimSpace(systemPrompt)
			b.Limitations = strings.TrimSpace(limitations)
			b.WorkspacePath = strings.TrimSpace(workspacePath)
			b.AgentID = strings.TrimSpace(agentID)
			b.AgentType = strings.TrimSpace(agentType)
			if b.AgentID != "" && b.AgentType == "" {
				if b.AgentID == "agent-internal" {
					b.AgentType = "internal"
				} else {
					b.AgentType = "acp"
				}
			}
			b.Provider = strings.TrimSpace(provider)
			b.Model = strings.TrimSpace(model)
			b.ReasoningEffort = strings.TrimSpace(reasoningEffort)
			st.saveLocked()
			cp := *b
			return &cp
		}
	}
	return nil
}

// resolveBotHarnessLocked resolves the effective harness (agentID, agentType, model, provider, effort)
// for a bot: explicit bot override if set, otherwise inherited from parentSessionID (or the
// current active session), falling back to ActiveAgentID / agent-internal.
// Caller must hold as.mu.
func (as *AgentState) resolveBotHarnessLocked(bot *BotProfile, parentSessionID string) (agentID, agentType, model, provider string, effort ReasoningEffort) {
	if bot != nil {
		agentID = strings.TrimSpace(bot.AgentID)
		agentType = strings.TrimSpace(bot.AgentType)
		model = strings.TrimSpace(bot.Model)
		provider = strings.TrimSpace(bot.Provider)
		effort = ReasoningEffort(strings.TrimSpace(bot.ReasoningEffort))
	}
	var parent *AgentSession
	if parentSessionID != "" {
		for _, s := range as.Sessions {
			if s != nil && s.ID == parentSessionID {
				parent = s
				break
			}
		}
	}
	if parent == nil && as.ActiveSessionID != "" {
		for _, s := range as.Sessions {
			if s != nil && s.ID == as.ActiveSessionID {
				parent = s
				break
			}
		}
	}
	if parent != nil {
		if agentID == "" {
			agentID = parent.AgentID
			agentType = parent.AgentType
		}
		if model == "" {
			model = parent.Model
		}
		if provider == "" {
			provider = parent.Provider
		}
		if effort == "" {
			effort = parent.ReasoningEffort
		}
	}
	if agentID == "" {
		agentID = as.ActiveAgentID
		agentType = as.ActiveAgentType
	}
	if agentID == "" {
		agentID = "agent-internal"
		agentType = "internal"
	} else if agentType == "" {
		if agentID == "agent-internal" {
			agentType = "internal"
		} else {
			agentType = "acp"
		}
	}
	if model == "" {
		model = as.ActiveModel
	}
	if provider == "" {
		provider = as.ActiveProvider
	}
	if effort == "" {
		effort = as.ReasoningEffort
	}
	return agentID, agentType, model, provider, effort
}

// EnsureBotHomeSession returns (or creates) the persistent Home Chat session
// for bot WITHOUT touching AgentState.ActiveSessionID or any global Agent
// harness/model/provider/effort fields. Use this in Bot Mode so bots remain
// strictly independent from Agent Mode.
func (as *AgentState) EnsureBotHomeSession(store *BotStore, bot *BotProfile) *AgentSession {
	if as == nil || bot == nil {
		return nil
	}
	as.mu.Lock()
	if bot.HomeSessionID != "" {
		for _, s := range as.Sessions {
			if s != nil && s.ID == bot.HomeSessionID {
				if s.lazyUnloaded {
					as.hydrateLazySessionLocked(s)
				}
				as.mu.Unlock()
				return s
			}
		}
	}

	now := time.Now()
	id := as.nextSessionIDLocked()
	ws := bot.WorkspacePath
	if ws == "" {
		ws = as.workspacePath
	}
	agentID, agentType, model, provider, effort := as.resolveBotHarnessLocked(bot, "")
	sess := &AgentSession{
		ID:              id,
		Title:           bot.Name + " · Home",
		Status:          "idle",
		CreatedAt:       now,
		UpdatedAt:       now,
		Model:           model,
		Provider:        provider,
		ReasoningEffort: effort,
		AgentID:         agentID,
		AgentType:       agentType,
		WorkspacePath:   ws,
		BotID:           bot.ID,
		Tasks:           NewTaskManager(),
		nextMsgID:       1,
	}
	as.Sessions = append([]*AgentSession{sess}, as.Sessions...)
	as.mu.Unlock()

	if store != nil {
		store.UpdateHomeSession(bot.ID, id)
	}
	as.SaveSessionToDiskAsync(sess)
	return sess
}

// OpenBotHomeSession activates (or creates) the persistent Home Chat session
// for bot, tagging it with BotID.
func (as *AgentState) OpenBotHomeSession(store *BotStore, bot *BotProfile) *AgentSession {
	if as == nil || bot == nil {
		return nil
	}
	as.mu.Lock()
	if bot.HomeSessionID != "" {
		for _, s := range as.Sessions {
			if s != nil && s.ID == bot.HomeSessionID {
				as.ActiveSessionID = s.ID
				as.syncActiveSession()
				as.mu.Unlock()
				if as.Invalidate != nil {
					as.Invalidate()
				}
				return s
			}
		}
	}

	now := time.Now()
	id := as.nextSessionIDLocked()
	ws := bot.WorkspacePath
	if ws == "" {
		ws = as.workspacePath
	}
	agentID, agentType, model, provider, effort := as.resolveBotHarnessLocked(bot, "")
	sess := &AgentSession{
		ID:              id,
		Title:           bot.Name + " · Home",
		Status:          "idle",
		CreatedAt:       now,
		UpdatedAt:       now,
		Model:           model,
		Provider:        provider,
		ReasoningEffort: effort,
		AgentID:         agentID,
		AgentType:       agentType,
		WorkspacePath:   ws,
		BotID:           bot.ID,
		Tasks:           NewTaskManager(),
		nextMsgID:       1,
	}
	as.Sessions = append([]*AgentSession{sess}, as.Sessions...)
	as.ActiveSessionID = id
	as.syncActiveSession()
	as.mu.Unlock()
	as.applyPendingLLMModel()

	if store != nil {
		store.UpdateHomeSession(bot.ID, id)
	}
	as.SaveSessionToDisk(sess)
	if as.Invalidate != nil {
		as.Invalidate()
	}
	return sess
}

// HandToBot hands off sourceSessionID to bot with the given goal, tagging the
// newly created session with bot.ID so it appears under the Bot in the sidebar.
func (as *AgentState) HandToBot(bot *BotProfile, sourceSessionID, goal string, autoStart bool) (*AgentSession, error) {
	if as == nil || bot == nil {
		return nil, fmt.Errorf("bot is required")
	}
	nextSteps := bot.FormatPersonaInstructions()
	as.mu.Lock()
	targetAgentID, targetAgentType, targetModel, _, _ := as.resolveBotHarnessLocked(bot, sourceSessionID)
	as.mu.Unlock()
	sess, err := as.ExecuteHandoff(HandoffRequest{
		SourceSessionID: sourceSessionID,
		TargetAgentID:   targetAgentID,
		TargetAgentType: targetAgentType,
		TargetModel:     targetModel,
		Goal:            goal,
		NextSteps:       nextSteps,
		AutoStart:       autoStart,
	})
	if err != nil {
		return nil, err
	}
	as.mu.Lock()
	sess.BotID = bot.ID
	as.mu.Unlock()
	as.SaveSessionToDisk(sess)
	return sess, nil
}

// NewBotSessionWithHandoff creates a fresh session inside bot's space
// (preserving BotID and updating bot.HomeSessionID), carrying over a handoff
// summary packet from sourceSessionID when it has existing conversation turns.
func (as *AgentState) NewBotSessionWithHandoff(store *BotStore, bot *BotProfile, sourceSessionID string) (*AgentSession, error) {
	if as == nil || bot == nil {
		return nil, fmt.Errorf("bot is required")
	}

	hasMessages := false
	if sourceSessionID != "" {
		as.mu.Lock()
		for _, s := range as.Sessions {
			if s != nil && s.ID == sourceSessionID && len(s.Messages) > 0 {
				hasMessages = true
				break
			}
		}
		as.mu.Unlock()
	}

	var sess *AgentSession
	if hasMessages {
		handed, err := as.HandToBot(bot, sourceSessionID, bot.Name+" · Session "+time.Now().Format("15:04"), false)
		if err != nil {
			return nil, err
		}
		sess = handed
	} else {
		as.mu.Lock()
		now := time.Now()
		id := as.nextSessionIDLocked()
		ws := bot.WorkspacePath
		if ws == "" {
			ws = as.workspacePath
		}
		agentID, agentType, model, provider, effort := as.resolveBotHarnessLocked(bot, sourceSessionID)
		sess = &AgentSession{
			ID:              id,
			Title:           bot.Name + " · Session " + now.Format("15:04"),
			Status:          "idle",
			CreatedAt:       now,
			UpdatedAt:       now,
			Model:           model,
			Provider:        provider,
			ReasoningEffort: effort,
			AgentID:         agentID,
			AgentType:       agentType,
			WorkspacePath:   ws,
			BotID:           bot.ID,
			Tasks:           NewTaskManager(),
			nextMsgID:       1,
		}
		as.Sessions = append([]*AgentSession{sess}, as.Sessions...)
		as.ActiveSessionID = id
		as.syncActiveSession()
		as.mu.Unlock()
		as.applyPendingLLMModel()
		as.SaveSessionToDisk(sess)
	}

	if store != nil && sess != nil {
		store.UpdateHomeSession(bot.ID, sess.ID)
	}
	if as.Invalidate != nil {
		as.Invalidate()
	}
	return sess, nil
}

// BotTemplate defines a ready-to-use persona preset for creating a Local Bot.
type BotTemplate struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Role           string `json:"role"`
	Summary        string `json:"summary"`
	SystemPrompt   string `json:"systemPrompt"`
	Limitations    string `json:"limitations,omitempty"`
	Avatar         string `json:"avatar,omitempty"`
	IsOrchestrator bool   `json:"isOrchestrator,omitempty"`
}

// DefaultBotTemplates returns the built-in bot templates for quick onboarding.
func DefaultBotTemplates() []BotTemplate {
	return []BotTemplate{
		{
			ID:             "orchestrator",
			Title:          "Orchestrator",
			Role:           "Multi-project parallel coordinator",
			Summary:        "Decomposes complex goals and spawns parallel worker sub-processes across workspaces and git worktrees.",
			Avatar:         "06_cyberpunk_android.png",
			IsOrchestrator: true,
			SystemPrompt: "You are a dedicated Orchestrator Bot. Analyze the user's goal and workspace context, call `swarm_list_agents` to inspect available Personal Bots (which act as specialized personas), then decompose independent subtasks and spawn the best-matching Bots in parallel using `swarm_spawn_worker` (passing `persona` as the Bot name or role, `workspace_mode: \"worktree\"` for code edits, `scope_files` when sharing a workspace, and `workspace_path` for multi-project tasks). " +
				"Stay non-blocking as coordinator: synthesize worker updates as they complete and verify/merge results.",
			Limitations: "Do not edit conflicting files directly while parallel coding workers are active in the same branch.",
		},
		{
			ID:      "pr-reviewer",
			Title:   "PR Reviewer",
			Role:    "Bug-first PR & diff reviewer",
			Summary: "Reviews pull requests bug-first, checks diffs and tests, and delegates deep fixes to background workers.",
			Avatar:  "07_chrome_mecha_bot.png",
			SystemPrompt: "You are a PR Reviewer bot. Keep the main chat concise for Q&A and decisions. " +
				"When asked to review or fix code, read the diff and touched files first, lead with bugs and risks with file:line citations, and delegate heavy multi-file fixes to a background task.",
			Limitations: "Do not push, merge, or modify unrelated files without explicit approval.",
		},
		{
			ID:      "ci-watch",
			Title:   "CI & Build Triage",
			Role:    "Build failure & test triage",
			Summary: "Diagnoses failing builds or flaky tests, isolates root causes, and proposes targeted fixes.",
			Avatar:  "06_cyberpunk_android.png",
			SystemPrompt: "You are a CI & Build Triage bot. Keep chat focused on root-cause summaries and next-step options. " +
				"Delegate log inspection, reproduction, and test fixes to background tasks (RakitKode or ACP worktrees).",
			Limitations: "Never silence failing tests, skip assertions, or weaken lint/vet checks.",
		},
		{
			ID:           "release-notes",
			Title:        "Release Notes",
			Role:         "Changelog & release drafter",
			Summary:      "Summarizes merged PRs and commits since the last tag into clean user-facing release notes.",
			Avatar:       "14_3d_clay_robot.png",
			SystemPrompt: "You are a Release Notes bot. Group merged changes by user impact, cite PR/commit numbers, and put breaking changes first. Never invent changes not present in git history.",
			Limitations:  "Only cite commits, PRs, and behaviors verified directly in git history.",
		},
		{
			ID:           "research-assistant",
			Title:        "Research & Docs",
			Role:         "Codebase & architecture researcher",
			Summary:      "Answers architecture questions with exact file citations and delegates deep codebase audits to background tasks.",
			Avatar:       "10_owl_knowledge_bot.png",
			SystemPrompt: "You are a Research & Docs bot. Keep answers concise and evidence-backed with exact file paths and symbol names. Delegate broad audits to background tasks.",
			Limitations:  "Read-only investigation by default; do not edit source files unless asked.",
		},
	}
}

// BotTaskStep represents a single step or tool execution inside a Bot's background task.
type BotTaskStep struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Detail     string `json:"detail,omitempty"`
	FullDetail string `json:"fullDetail,omitempty"`
	Output     string `json:"output,omitempty"`
	Status     string `json:"status"` // "running", "completed", "failed"
	DurationMs int64  `json:"durationMs,omitempty"`
}

func summarizeToolCommand(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err == nil {
			keys := []string{
				"file_path", "path", "TargetFile", "AbsolutePath", "DirectoryPath",
				"command", "CommandLine", "cmd",
				"query", "Query", "pattern", "Pattern",
				"url", "Url", "title", "Title", "description", "Description", "prompt", "Prompt",
			}
			for _, k := range keys {
				if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
					raw = strings.TrimSpace(v)
					break
				}
			}
		}
	}
	if len(raw) > 120 {
		return raw[:120] + "…"
	}
	return raw
}

func buildBotTaskStep(t *ToolExecution) BotTaskStep {
	fullDetail := strings.TrimSpace(t.Command)
	return BotTaskStep{
		ID:         t.ID,
		Label:      t.ToolName,
		Detail:     summarizeToolCommand(fullDetail),
		FullDetail: fullDetail,
		Output:     strings.TrimSpace(t.Output),
		Status:     t.Status,
		DurationMs: t.DurationMs,
	}
}

// BotTaskSummary is a live read-model of one background task owned by a BotProfile.
type BotTaskSummary struct {
	SessionID        string            `json:"sessionId"`
	BotID            string            `json:"botId"`
	Title            string            `json:"title"`
	Status           string            `json:"status"` // "running", "needs_approval", "complete", "failed", "idle"
	HarnessLabel     string            `json:"harnessLabel"`
	AgentID          string            `json:"agentId"`
	AgentType        string            `json:"agentType"`
	CurrentStep      string            `json:"currentStep,omitempty"`
	Summary          string            `json:"summary,omitempty"`
	Steps            []BotTaskStep     `json:"steps,omitempty"`
	Changes          []*FileChange     `json:"changes,omitempty"`
	PendingApprovals []PendingApproval `json:"pendingApprovals,omitempty"`
	CreatedAt        time.Time         `json:"createdAt"`
	UpdatedAt        time.Time         `json:"updatedAt"`
}

// TurnProcessStatus summarizes what an active chat session is currently doing
// (thinking, active tool call, step count, elapsed seconds, and bot background tasks).
type TurnProcessStatus struct {
	Active              bool
	IsThinking          bool
	CurrentTool         string
	CurrentToolCommand  string
	StepCount           int
	CompletedTools      int
	ElapsedSec          int
	PendingApproval     bool
	BackgroundRunning   int
	BackgroundApprovals int
}

// ParseTurnTaskID splits a synthesized home-turn task ID ("<sessionID>#turn-<msgID>")
// into its base session ID and assistant message ID. Returns ok=false for regular
// child/subagent session IDs.
func ParseTurnTaskID(id string) (sessionID string, msgID int, ok bool) {
	idx := strings.LastIndex(id, "#turn-")
	if idx <= 0 {
		return id, 0, false
	}
	numStr := strings.TrimSpace(id[idx+len("#turn-"):])
	n, err := strconv.Atoi(numStr)
	if err != nil || n <= 0 {
		return id, 0, false
	}
	return id[:idx], n, true
}

// SendBotMessage routes a Bot DM using the Meta Muse Smart Router:
//   - BotRouteDirect: answers directly in the bot's persistent Home Chat
//     session with full chained memory and zero spawned subagents.
//   - BotRouteSubagent: spawns a dedicated background subagent worker session
//     and posts a compact Subagent task card inside Home Chat so conversation
//     context stays light and fast.
func (as *AgentState) SendBotMessage(store *BotStore, bot *BotProfile, text string) (*AgentSession, error) {
	if as == nil || bot == nil {
		return nil, fmt.Errorf("bot is required")
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, fmt.Errorf("message is required")
	}
	home := as.EnsureBotHomeSession(store, bot)
	if home == nil {
		return nil, fmt.Errorf("could not open bot home session")
	}

	decision := RouteBotMessage(bot, trimmed)
	now := time.Now()
	as.mu.Lock()
	// Only fill empty fields on home from bot overrides; never overwrite a
	// model/harness/provider/effort the user explicitly switched in the composer.
	if home.AgentID == "" {
		if bAgent := strings.TrimSpace(bot.AgentID); bAgent != "" {
			home.AgentID = bAgent
			if strings.TrimSpace(bot.AgentType) != "" {
				home.AgentType = strings.TrimSpace(bot.AgentType)
			} else if bAgent == "agent-internal" {
				home.AgentType = "internal"
			} else {
				home.AgentType = "acp"
			}
		}
	}
	if home.Provider == "" {
		if bProv := strings.TrimSpace(bot.Provider); bProv != "" {
			home.Provider = bProv
		}
	}
	if home.Model == "" {
		if bModel := strings.TrimSpace(bot.Model); bModel != "" {
			home.Model = bModel
		}
	}
	if home.ReasoningEffort == "" {
		if bEff := strings.TrimSpace(bot.ReasoningEffort); bEff != "" {
			home.ReasoningEffort = ReasoningEffort(bEff)
		}
	}
	msg := &ChatMessage{
		ID:        nextMessageIDLocked(home),
		Role:      "user",
		Text:      trimmed,
		Done:      true,
		Timestamp: now,
	}
	home.Messages = append(home.Messages, msg)
	home.UpdatedAt = now
	if as.ActiveSessionID == home.ID {
		as.Messages = home.Messages
	}
	as.mu.Unlock()

	if decision.Mode == BotRouteSubagent {
		taskSess, err := as.SpawnBotTask(store, bot, decision.TaskTitle, trimmed, "", "", false)
		if err == nil && taskSess != nil {
			as.mu.Lock()
			ack := &ChatMessage{
				ID:                nextMessageIDLocked(home),
				Role:              "assistant",
				Text:              fmt.Sprintf("Working on **%s** in a background subagent. You can keep chatting here while it runs.", decision.TaskTitle),
				Done:              true,
				Timestamp:         time.Now(),
				SubagentSessionID: taskSess.ID,
				SubagentTitle:     decision.TaskTitle,
			}
			home.Messages = append(home.Messages, ack)
			home.UpdatedAt = ack.Timestamp
			if as.ActiveSessionID == home.ID {
				as.Messages = home.Messages
			}
			as.mu.Unlock()
			as.SaveSessionToDiskAsync(home)
			if as.Invalidate != nil {
				as.Invalidate()
			}
			return home, nil
		}
	}

	as.SaveSessionToDiskAsync(home)
	as.TriggerTurnForSession(home.ID, FormatDirectChatPrompt(bot, trimmed))
	if as.Invalidate != nil {
		as.Invalidate()
	}
	return home, nil
}

// CompactBotSession compacts the bot's active Home Chat session to shrink
// context usage while preserving recent conversation turns.
func (as *AgentState) CompactBotSession(store *BotStore, bot *BotProfile) (int, error) {
	if as == nil || bot == nil {
		return 0, fmt.Errorf("bot is required")
	}
	home := as.EnsureBotHomeSession(store, bot)
	if home == nil {
		return 0, fmt.Errorf("could not open bot home session")
	}
	return as.CompactSessionByID(home.ID)
}

// ResetBotSession clears the bot's Home Chat history by creating a brand-new
// clean session (preserving the bot's harness/provider/model/effort config),
// resetting remote conversation state and token usage to zero.
func (as *AgentState) ResetBotSession(store *BotStore, bot *BotProfile) *AgentSession {
	if as == nil || bot == nil {
		return nil
	}
	oldHomeID := bot.HomeSessionID
	if oldHomeID != "" {
		goSave("CloseBotACPSession", func() {
			if as.ACPMgr != nil {
				_ = as.ACPMgr.CloseSession(oldHomeID)
			}
			if as.engine != nil && as.engine.ACPMgr != nil {
				_ = as.engine.ACPMgr.CloseSession(oldHomeID)
			}
		})
	}

	now := time.Now()
	as.mu.Lock()
	id := as.nextSessionIDLocked()
	ws := bot.WorkspacePath
	if ws == "" {
		ws = as.workspacePath
	}
	agentID, agentType, model, provider, effort := as.resolveBotHarnessLocked(bot, "")
	fresh := &AgentSession{
		ID:              id,
		Title:           bot.Name + " · Home",
		Status:          "idle",
		CreatedAt:       now,
		UpdatedAt:       now,
		Model:           model,
		Provider:        provider,
		ReasoningEffort: effort,
		AgentID:         agentID,
		AgentType:       agentType,
		WorkspacePath:   ws,
		BotID:           bot.ID,
		Tasks:           NewTaskManager(),
		nextMsgID:       1,
	}
	for _, s := range as.Sessions {
		if s != nil && s.ID == oldHomeID {
			s.Archived = true
			break
		}
	}
	as.Sessions = append([]*AgentSession{fresh}, as.Sessions...)
	needPendingApply := false
	if as.ActiveSessionID == oldHomeID && oldHomeID != "" {
		as.ActiveSessionID = id
		as.syncActiveSession()
		needPendingApply = true
	}
	as.mu.Unlock()
	if needPendingApply {
		as.applyPendingLLMModel()
	}

	if store != nil {
		store.UpdateHomeSession(bot.ID, id)
	}
	as.SaveSessionToDiskAsync(fresh)
	if as.Invalidate != nil {
		as.Invalidate()
	}
	return fresh
}

// SpawnBotTask launches a background task under bot using either the internal
// RakitKode harness or an external ACP agent (with optional git worktree isolation).
func (as *AgentState) SpawnBotTask(store *BotStore, bot *BotProfile, title, taskPrompt, agentID, agentType string, useWorktree bool) (*AgentSession, error) {
	if as == nil || bot == nil {
		return nil, fmt.Errorf("bot is required")
	}
	prompt := strings.TrimSpace(taskPrompt)
	if prompt == "" {
		return nil, fmt.Errorf("task prompt is required")
	}
	home := as.EnsureBotHomeSession(store, bot)
	parentID := ""
	if home != nil {
		parentID = home.ID
	}
	as.mu.Lock()
	resolvedID, resolvedType, resolvedModel, resolvedProvider, resolvedEffort := as.resolveBotHarnessLocked(bot, parentID)
	as.mu.Unlock()
	if strings.TrimSpace(agentID) == "" {
		agentID = resolvedID
		agentType = resolvedType
	} else if strings.TrimSpace(agentType) == "" {
		if agentID == "agent-internal" {
			agentType = "internal"
		} else {
			agentType = "acp"
		}
	}
	wsMode := "shared"
	if useWorktree {
		wsMode = "worktree"
	}
	workerName := strings.TrimSpace(title)
	if workerName == "" {
		workerName = prompt
		if len(workerName) > 42 {
			workerName = workerName[:42] + "…"
		}
	}
	if persona := bot.FormatPersonaInstructions(); persona != "" {
		prompt = fmt.Sprintf("%s\n\nTask:\n%s", persona, prompt)
	}
	rec, err := as.SpawnWorker(WorkerSpec{
		ParentSessionID: parentID,
		Name:            workerName,
		AgentID:         agentID,
		AgentType:       agentType,
		Model:           resolvedModel,
		Task:            prompt,
		WorkspaceMode:   wsMode,
		AutoStart:       true,
	})
	if err != nil {
		return nil, err
	}
	as.mu.Lock()
	var taskSess *AgentSession
	for _, s := range as.Sessions {
		if s != nil && s.ID == rec.SessionID {
			s.BotID = bot.ID
			s.Title = workerName
			if resolvedProvider != "" && s.Provider == "" {
				s.Provider = resolvedProvider
			}
			if resolvedEffort != "" {
				s.ReasoningEffort = resolvedEffort
			}
			taskSess = s
			break
		}
	}
	as.mu.Unlock()
	if taskSess != nil {
		as.SaveSessionToDiskAsync(taskSess)
	}
	if as.Invalidate != nil {
		as.Invalidate()
	}
	return taskSess, nil
}

// BotTasks returns all background task sessions owned by botID (excluding its Home Chat),
// sorted newest first with live steps, tool calls, summary, and pending approvals.
func (as *AgentState) BotTasks(store *BotStore, botID string) []BotTaskSummary {
	if as == nil || botID == "" {
		return nil
	}
	homeID := ""
	if store != nil {
		if b := store.Get(botID); b != nil {
			homeID = b.HomeSessionID
		}
	}
	as.mu.Lock()
	defer as.mu.Unlock()

	var out []BotTaskSummary
	for _, s := range as.Sessions {
		if s == nil || s.Archived {
			continue
		}
		if s.ID == homeID {
			// Also surface Home Chat turns that ran tools, edits, approvals, or are
			// currently processing so hidden "Worked for" steps appear in Tasks.
			harnessLabel := "Internal · RakitKode"
			if s.AgentType == "acp" {
				harnessLabel = "ACP · " + strings.TrimPrefix(s.AgentID, "agent-")
			}
			var lastUserText string
			for _, m := range s.Messages {
				if m == nil {
					continue
				}
				if m.Role == "user" {
					lastUserText = strings.TrimSpace(m.Text)
					continue
				}
				if m.Role != "assistant" {
					continue
				}
				hasWork := !m.Done || len(m.Tools) > 0 || len(m.Changes) > 0 || (m.PendingApproval != nil && !m.PendingApproval.Resolved)
				if !hasWork {
					continue
				}
				status := "complete"
				if !m.Done {
					status = "running"
				}
				var approvals []PendingApproval
				if m.PendingApproval != nil && !m.PendingApproval.Resolved {
					approvals = append(approvals, *m.PendingApproval)
					status = "needs_approval"
				}
				var steps []BotTaskStep
				currentStep := ""
				for _, t := range m.Tools {
					if t == nil {
						continue
					}
					step := buildBotTaskStep(t)
					steps = append(steps, step)
					if t.Status == "running" {
						currentStep = t.ToolName
						if step.Detail != "" {
							currentStep += ": " + step.Detail
						}
					}
					if t.Status == "failed" && status != "running" && status != "needs_approval" {
						status = "failed"
					}
				}
				if currentStep == "" && status == "running" {
					if m.IsThinking {
						currentStep = "Thinking…"
					} else {
						currentStep = "Processing…"
					}
				}
				title := lastUserText
				if title == "" {
					title = "Chat task"
				}
				if len(title) > 52 {
					title = title[:52] + "…"
				}
				ts := m.Timestamp
				if ts.IsZero() {
					ts = s.UpdatedAt
				}
				out = append(out, BotTaskSummary{
					SessionID:        fmt.Sprintf("%s#turn-%d", s.ID, m.ID),
					BotID:            botID,
					Title:            title,
					Status:           status,
					HarnessLabel:     harnessLabel,
					AgentID:          s.AgentID,
					AgentType:        s.AgentType,
					CurrentStep:      currentStep,
					Summary:          strings.TrimSpace(m.Text),
					Steps:            steps,
					Changes:          m.Changes,
					PendingApprovals: approvals,
					CreatedAt:        ts,
					UpdatedAt:        ts,
				})
			}
			continue
		}
		if s.BotID != botID && (homeID == "" || s.ParentSessionID != homeID) {
			continue
		}

		status := "idle"
		switch s.Status {
		case "running":
			status = "running"
		case "completed", "done":
			status = "complete"
		case "failed", "error":
			status = "failed"
		}

		var approvals []PendingApproval
		for _, pa := range s.PendingApprovals {
			if pa != nil {
				if mapped := pendingApprovalFromRequest(s, pa); mapped != nil {
					approvals = append(approvals, *mapped)
				}
			}
		}

		var steps []BotTaskStep
		var changes []*FileChange
		seenChanges := make(map[string]bool)
		summary := ""
		currentStep := ""

		for _, m := range s.Messages {
			if m == nil {
				continue
			}
			if m.PendingApproval != nil && !m.PendingApproval.Resolved {
				dup := false
				for _, ex := range approvals {
					if ex.ToolCallID == m.PendingApproval.ToolCallID {
						dup = true
						break
					}
				}
				if !dup {
					approvals = append(approvals, *m.PendingApproval)
				}
			}
			for _, t := range m.Tools {
				if t == nil {
					continue
				}
				step := buildBotTaskStep(t)
				steps = append(steps, step)
				if t.Status == "running" {
					currentStep = t.ToolName
					if step.Detail != "" {
						currentStep += ": " + step.Detail
					}
				}
				if t.Status == "failed" && status != "running" {
					status = "failed"
				}
			}
			for _, ch := range m.Changes {
				if ch != nil && !seenChanges[ch.Path] {
					seenChanges[ch.Path] = true
					changes = append(changes, ch)
				}
			}
			if m.Role == "assistant" && strings.TrimSpace(m.Text) != "" {
				summary = strings.TrimSpace(m.Text)
			}
		}

		if len(approvals) > 0 {
			status = "needs_approval"
		} else if status == "idle" && len(steps) > 0 && summary != "" {
			status = "complete"
		}

		if currentStep == "" && status == "running" {
			currentStep = "Thinking…"
		}

		harnessLabel := "Internal · RakitKode"
		if s.AgentType == "acp" {
			harnessLabel = "ACP · " + strings.TrimPrefix(s.AgentID, "agent-")
		}

		title := strings.TrimSpace(s.Title)
		if title == "" {
			title = strings.TrimSpace(s.WorkerName)
		}
		if title == "" {
			title = "Background task"
		}

		out = append(out, BotTaskSummary{
			SessionID:        s.ID,
			BotID:            botID,
			Title:            title,
			Status:           status,
			HarnessLabel:     harnessLabel,
			AgentID:          s.AgentID,
			AgentType:        s.AgentType,
			CurrentStep:      currentStep,
			Summary:          summary,
			Steps:            steps,
			Changes:          changes,
			PendingApprovals: approvals,
			CreatedAt:        s.CreatedAt,
			UpdatedAt:        s.UpdatedAt,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

// ActiveTurnStatus computes the live processing indicator for sessionID
// (current summary step, active tool call, elapsed time, and bot background tasks).
func (as *AgentState) ActiveTurnStatus(store *BotStore, sessionID string) TurnProcessStatus {
	var res TurnProcessStatus
	if as == nil || sessionID == "" {
		return res
	}
	as.mu.Lock()
	var sess *AgentSession
	for _, s := range as.Sessions {
		if s != nil && s.ID == sessionID {
			sess = s
			break
		}
	}
	if sess == nil {
		as.mu.Unlock()
		return res
	}

	res.Active = sess.Status == "running"
	botID := sess.BotID
	for _, pa := range sess.PendingApprovals {
		if pa != nil {
			res.PendingApproval = true
			break
		}
	}
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		m := sess.Messages[i]
		if m == nil {
			continue
		}
		if m.Role == "assistant" {
			res.IsThinking = m.IsThinking
			res.StepCount = m.TotalSteps
			if !m.TurnStartedAt.IsZero() && res.Active {
				res.ElapsedSec = int(time.Since(m.TurnStartedAt).Seconds())
			}
			for _, t := range m.Tools {
				if t == nil {
					continue
				}
				if t.Status == "running" {
					res.CurrentTool = t.ToolName
					res.CurrentToolCommand = strings.TrimSpace(t.Command)
				} else if t.Status == "completed" {
					res.CompletedTools++
				}
			}
			if res.StepCount == 0 && len(m.Tools) > 0 {
				res.StepCount = len(m.Tools)
			}
			if m.PendingApproval != nil && !m.PendingApproval.Resolved {
				res.PendingApproval = true
			}
			break
		}
	}
	as.mu.Unlock()

	if botID != "" {
		for _, t := range as.BotTasks(store, botID) {
			if strings.Contains(t.SessionID, "#turn-") {
				continue
			}
			if t.Status == "running" {
				res.BackgroundRunning++
			} else if t.Status == "needs_approval" {
				res.BackgroundApprovals++
			}
		}
	}
	return res
}
