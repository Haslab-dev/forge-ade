package remote

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// BotSummary describes a configured Bot profile and its live activity counts.
type BotSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Role          string `json:"role"`
	SystemPrompt  string `json:"systemPrompt,omitempty"`
	Limitations   string `json:"limitations,omitempty"`
	AgentID       string `json:"agentId,omitempty"`
	AgentType     string `json:"agentType,omitempty"`
	Model         string `json:"model,omitempty"`
	WorkspacePath string `json:"workspacePath,omitempty"`
	HomeSessionID string `json:"homeSessionId,omitempty"`
	Avatar        string `json:"avatar,omitempty"`
	Paused        bool   `json:"paused"`
	CreatedAt     int64  `json:"createdAt,omitempty"`
	RunningTasks  int    `json:"runningTasks"`
	TotalTasks    int    `json:"totalTasks"`
	LastActivity  int64  `json:"lastActivity,omitempty"`
}

// BotCreateReq creates a new bot profile.
type BotCreateReq struct {
	Name          string `json:"name"`
	Role          string `json:"role"`
	SystemPrompt  string `json:"systemPrompt"`
	Limitations   string `json:"limitations"`
	AgentID       string `json:"agentId"`
	Model         string `json:"model"`
	WorkspacePath string `json:"workspacePath"`
	Avatar        string `json:"avatar"`
}

// BotUpdateReq updates an existing bot's persona, avatar, or pause state.
type BotUpdateReq struct {
	ID            string  `json:"id"`
	Name          *string `json:"name,omitempty"`
	Role          *string `json:"role,omitempty"`
	SystemPrompt  *string `json:"systemPrompt,omitempty"`
	Limitations   *string `json:"limitations,omitempty"`
	AgentID       *string `json:"agentId,omitempty"`
	Model         *string `json:"model,omitempty"`
	WorkspacePath *string `json:"workspacePath,omitempty"`
	Avatar        *string `json:"avatar,omitempty"`
	Paused        *bool   `json:"paused,omitempty"`
}

// BotTaskView describes a background or scheduled task owned by a bot.
type BotTaskView struct {
	SessionID   string `json:"sessionId"`
	BotID       string `json:"botId"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Harness     string `json:"harness,omitempty"`
	CurrentStep string `json:"currentStep,omitempty"`
	Summary     string `json:"summary,omitempty"`
	StepCount   int    `json:"stepCount"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

func (s *Server) handleBotsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.ListBots == nil {
		writeJSON(w, http.StatusOK, map[string]any{"bots": []BotSummary{}})
		return
	}
	bots, err := s.deps.ListBots(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bots": bots})
}

func (s *Server) handleBotsCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	if err := RequireMutation(dev.Role); err != nil {
		writeJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	if s.deps.CreateBot == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "bot creation not configured")
		return
	}
	var req BotCreateReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	bot, err := s.deps.CreateBot(r.Context(), req)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": bot})
}

func (s *Server) handleBotsUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	if err := RequireMutation(dev.Role); err != nil {
		writeJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	if s.deps.UpdateBot == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "bot update not configured")
		return
	}
	var req BotUpdateReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.ID) == "" {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "id is required")
		return
	}
	bot, err := s.deps.UpdateBot(r.Context(), req)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": bot})
}

func (s *Server) handleBotsDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	if err := RequireMutation(dev.Role); err != nil {
		writeJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	if s.deps.DeleteBot == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "bot deletion not configured")
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(body.ID) == "" {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "id is required")
		return
	}
	if err := s.deps.DeleteBot(r.Context(), body.ID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleBotsTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	botID := strings.TrimSpace(r.URL.Query().Get("botId"))
	if botID == "" {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "botId is required")
		return
	}
	if s.deps.ListBotTasks == nil {
		writeJSON(w, http.StatusOK, map[string]any{"tasks": []BotTaskView{}})
		return
	}
	tasks, err := s.deps.ListBotTasks(r.Context(), botID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (s *Server) handleBotsAvatars(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	var avatars []string
	if s.deps.ListBotAvatars != nil {
		avatars = s.deps.ListBotAvatars(r.Context())
	}
	writeJSON(w, http.StatusOK, map[string]any{"avatars": avatars})
}

func (s *Server) handleBotsAvatarImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if s.deps.GetBotAvatar == nil {
		writeJSONError(w, http.StatusNotFound, "not_found", "bot avatars not configured")
		return
	}
	data, ct, err := s.deps.GetBotAvatar(r.Context(), name)
	if err != nil || len(data) == 0 {
		writeJSONError(w, http.StatusNotFound, "not_found", "avatar not found")
		return
	}
	if ct == "" {
		ct = "image/png"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
