package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Haslab-dev/RakitKode/agent"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/hasdev/forge-ade/app/native/pkg/pet"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/board"
	"github.com/hasdev/forge-ade/core/explorer"
	"github.com/hasdev/forge-ade/core/remote"
)

const (
	DefaultRemotePWAOrigin  = "https://forge-ade-remote.pages.dev"
	DefaultRemoteListenAddr = "127.0.0.1:42115"
)

// RemoteStatus describes the current state of the remote access server and paired devices.
type RemoteStatus struct {
	Running    bool
	HostURL    string
	ListenAddr string
	Warning    string
	Devices    []remote.DeviceView
}

// StartRemoteAuto starts the remote server with default PWA origin, attempts to
// configure Tailscale Serve automatically (falling back to http://<listenAddr>
// with a warning if Tailscale is unavailable), and returns the resulting status.
func (e *Engine) StartRemoteAuto(ctx context.Context) (RemoteStatus, error) {
	if e == nil {
		return RemoteStatus{}, fmt.Errorf("engine is nil")
	}
	if e.Remote() != nil {
		return e.RemoteStatus(), nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	cfg := remote.Config{
		ListenAddr:     DefaultRemoteListenAddr,
		AllowedOrigins: []string{DefaultRemotePWAOrigin},
	}
	if err := e.StartRemote(cfg); err != nil {
		return RemoteStatus{}, err
	}

	srv := e.Remote()
	if srv == nil {
		return RemoteStatus{}, fmt.Errorf("remote server failed to initialize")
	}

	listenAddr := srv.Addr()
	tsCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	hostURL, tsErr := remote.SetupTailscaleServe(tsCtx, listenAddr)
	var warning string
	if tsErr != nil {
		hostURL = "http://" + listenAddr
		warning = fmt.Sprintf("Tailscale unavailable (%v); using local address %s", tsErr, hostURL)
	}

	e.remoteMu.Lock()
	e.remoteHostURL = hostURL
	e.remoteWarning = warning
	e.remoteMu.Unlock()

	return e.RemoteStatus(), nil
}

// RemoteStatus returns the current remote server status, host URL, warning, and paired devices.
func (e *Engine) RemoteStatus() RemoteStatus {
	if e == nil {
		return RemoteStatus{}
	}

	e.remoteMu.Lock()
	srv := e.RemoteServer
	hostURL := e.remoteHostURL
	warning := e.remoteWarning
	e.remoteMu.Unlock()

	if srv != nil {
		listenAddr := srv.Addr()
		if hostURL == "" && listenAddr != "" {
			hostURL = "http://" + listenAddr
		}
		var devices []remote.DeviceView
		if store := srv.Devices(); store != nil {
			devices = store.ListDevices()
		}
		return RemoteStatus{
			Running:    true,
			HostURL:    hostURL,
			ListenAddr: listenAddr,
			Warning:    warning,
			Devices:    devices,
		}
	}

	var devices []remote.DeviceView
	if e.DataDir != "" {
		if store, err := remote.NewDeviceStore(filepath.Join(e.DataDir, "remote_devices.json")); err == nil {
			devices = store.ListDevices()
		}
	}
	return RemoteStatus{
		Running: false,
		Devices: devices,
	}
}

// CreateRemotePairing generates a new pairing token and PWA URL for the running remote server.
func (e *Engine) CreateRemotePairing(role remote.Role, deviceName string) (remote.PairingResult, error) {
	if e == nil {
		return remote.PairingResult{}, fmt.Errorf("engine is nil")
	}

	e.remoteMu.Lock()
	srv := e.RemoteServer
	hostURL := e.remoteHostURL
	e.remoteMu.Unlock()

	if srv == nil || srv.Devices() == nil {
		return remote.PairingResult{}, fmt.Errorf("remote server is not running")
	}
	if hostURL == "" && srv.Addr() != "" {
		hostURL = "http://" + srv.Addr()
	}
	if role == "" {
		role = remote.RoleFullControl
	}
	return srv.Devices().CreatePairing(DefaultRemotePWAOrigin, hostURL, role, deviceName)
}

func (e *Engine) remoteDeviceStore() (*remote.DeviceStore, error) {
	if e == nil {
		return nil, fmt.Errorf("engine is nil")
	}
	if srv := e.Remote(); srv != nil && srv.Devices() != nil {
		return srv.Devices(), nil
	}
	if e.DataDir != "" {
		return remote.NewDeviceStore(filepath.Join(e.DataDir, "remote_devices.json"))
	}
	return nil, fmt.Errorf("remote device store unavailable")
}

// RevokeRemoteDevice marks a paired remote device as revoked.
func (e *Engine) RevokeRemoteDevice(id string) error {
	store, err := e.remoteDeviceStore()
	if err != nil {
		return err
	}
	return store.RevokeDevice(id)
}

// DeleteRemoteDevice permanently removes a paired remote device record.
func (e *Engine) DeleteRemoteDevice(id string) error {
	store, err := e.remoteDeviceStore()
	if err != nil {
		return err
	}
	return store.DeleteDevice(id)
}

// ClearRevokedRemoteDevices removes all revoked device records.
func (e *Engine) ClearRevokedRemoteDevices() (int, error) {
	store, err := e.remoteDeviceStore()
	if err != nil {
		return 0, err
	}
	return store.ClearRevokedDevices()
}

// StartRemote initializes and starts the remote HTTP/WebSocket server on the engine.
func (e *Engine) StartRemote(cfg remote.Config) error {
	if e == nil {
		return fmt.Errorf("engine is nil")
	}

	e.remoteMu.Lock()
	defer e.remoteMu.Unlock()

	if e.RemoteServer != nil {
		return fmt.Errorf("remote server already running")
	}

	if cfg.DeviceStorePath == "" && e.DataDir != "" {
		cfg.DeviceStorePath = filepath.Join(e.DataDir, "remote_devices.json")
	}

	srv, err := remote.NewServer(cfg, e.remoteDeps())
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := srv.Start(ctx); err != nil {
		cancel()
		return err
	}

	e.RemoteServer = srv
	e.remoteCancel = cancel
	return nil
}

// StopRemote shuts down the active remote server, if any.
func (e *Engine) StopRemote() error {
	if e == nil {
		return nil
	}

	e.remoteMu.Lock()
	srv := e.RemoteServer
	cancel := e.remoteCancel
	e.RemoteServer = nil
	e.remoteCancel = nil
	e.remoteHostURL = ""
	e.remoteWarning = ""
	e.remoteMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if srv != nil {
		return srv.Close()
	}
	return nil
}

// Remote returns the active remote server instance, or nil if not started.
func (e *Engine) Remote() *remote.Server {
	if e == nil {
		return nil
	}
	e.remoteMu.Lock()
	defer e.remoteMu.Unlock()
	return e.RemoteServer
}

func (e *Engine) resolveWorkspaceRoot() string {
	if e.WorkspaceRoot != "" {
		return e.WorkspaceRoot
	}
	e.watcherMu.Lock()
	root := e.watcherRoot
	e.watcherMu.Unlock()
	return root
}

func (e *Engine) remoteDeps() remote.Deps {
	root := e.resolveWorkspaceRoot()

	var boardMgr *board.Manager
	var exp *explorer.Explorer
	if root != "" {
		boardMgr = board.NewManager(root)
		exp = explorer.New(e.Bus)
		exp.SetRoots([]string{root})
	}

	return remote.Deps{
		Bus:             e.Bus,
		ACPMgr:          e.ACPMgr,
		ShellMgr:        e.ShellMgr,
		BoardMgr:        boardMgr,
		GitEngine:       e.GitEngine,
		Explorer:        exp,
		WorkspaceRoot:   root,
		ListSessions:    e.remoteListSessions,
		ListProjects:    e.remoteListProjects,
		SendPrompt:      e.remoteSendPrompt,
		RespondApproval: e.remoteRespondApproval,
		RespondQuestion: e.remoteRespondQuestion,
		StopTurn:        e.remoteStopTurn,

		CreateSession:         e.remoteCreateSession,
		CreateSessionWithOpts: e.remoteCreateSessionOpts,
		DeleteSession:         e.remoteDeleteSession,
		GetSessionHistory:     e.remoteGetSessionHistory,
		ListModels:            e.remoteListModels,
		ListModelsForAgent:    e.remoteListModelsForAgent,
		SetSessionModel:       e.remoteSetSessionModel,
		ListAgents:            e.remoteListAgents,
		SetSessionAgent:       e.remoteSetSessionAgent,
		GetTheme:              e.remoteGetTheme,
		GetBackgroundImage:    e.remoteGetBackgroundImage,
		ListBots:              e.remoteListBots,
		CreateBot:             e.remoteCreateBot,
		UpdateBot:             e.remoteUpdateBot,
		DeleteBot:             e.remoteDeleteBot,
		ListBotTasks:          e.remoteListBotTasks,
		ListBotAvatars:        e.remoteListBotAvatars,
		GetBotAvatar:          e.remoteGetBotAvatar,
		GetPet:                e.remoteGetPet,
		UpdatePet:             e.remoteUpdatePet,
		GetPetSprite:          e.remoteGetPetSprite,
	}
}

func summarizeSession(s *agent.Session) remote.AgentSessionSummary {
	title := strings.TrimSpace(s.Name)
	if title == "" {
		for _, m := range s.Messages {
			if m.Role == "user" {
				for _, b := range m.Content {
					if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
						title = strings.Join(strings.Fields(b.Text), " ")
						if len(title) > 48 {
							title = title[:45] + "..."
						}
						break
					}
				}
			}
			if title != "" {
				break
			}
		}
	}
	if title == "" {
		if len(s.ID) >= 8 {
			title = "Chat " + s.ID[:8]
		} else {
			title = "Remote Chat"
		}
	}
	proj := "General"
	if f := strings.TrimSpace(s.Folder); f != "" {
		clean := filepath.Clean(f)
		home, _ := os.UserHomeDir()
		if home != "" && clean == filepath.Clean(home) {
			proj = "General"
		} else if base := filepath.Base(clean); base != "" && base != "." && base != string(filepath.Separator) {
			if strings.EqualFold(base, "General") {
				proj = "General"
			} else {
				proj = base
			}
		}
	}
	return remote.AgentSessionSummary{
		ID:          s.ID,
		Title:       title,
		AgentID:     string(s.RoleFilter),
		Status:      string(s.State),
		Cwd:         s.Folder,
		Model:       s.Model,
		Source:      "internal",
		UpdatedAt:   s.UpdatedAt.UnixMilli(),
		ProjectName: proj,
	}
}

func (e *Engine) remoteListSessions(ctx context.Context) ([]remote.AgentSessionSummary, error) {
	if h := e.remoteSessionHooks(); h.ListSessions != nil {
		return h.ListSessions(ctx)
	}
	if e.AgentMgr == nil {
		return nil, nil
	}
	sessions := e.AgentMgr.ListSessions()
	out := make([]remote.AgentSessionSummary, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, summarizeSession(s))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })

	for _, b := range e.loadHeadlessBots() {
		homeID := strings.TrimSpace(b.HomeSessionID)
		if homeID != "" {
			matched := false
			for i := range out {
				if out[i].ID == homeID {
					out[i].ProjectName = "Bots"
					out[i].BotID = b.ID
					out[i].BotName = b.Name
					matched = true
					break
				}
			}
			if matched {
				continue
			}
		}
		status := "idle"
		if b.Paused {
			status = "paused"
		}
		out = append(out, remote.AgentSessionSummary{
			ID:          "bot:" + b.ID,
			Title:       b.Name,
			AgentID:     b.AgentID,
			Status:      status,
			Cwd:         b.WorkspacePath,
			Model:       b.Model,
			Source:      "internal",
			ProjectName: "Bots",
			BotID:       b.ID,
			BotName:     b.Name,
		})
	}
	return out, nil
}

type headlessBot struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Role          string `json:"role"`
	AgentID       string `json:"agentId"`
	Model         string `json:"model"`
	WorkspacePath string `json:"workspacePath"`
	HomeSessionID string `json:"homeSessionId"`
	Paused        bool   `json:"paused"`
}

func (e *Engine) loadHeadlessBots() []headlessBot {
	botsPath := ""
	if e.DataDir != "" {
		botsPath = filepath.Join(e.DataDir, "bots.json")
	} else if home, err := os.UserHomeDir(); err == nil {
		botsPath = filepath.Join(home, ".forge-ade", "bots.json")
	}
	if botsPath == "" {
		return nil
	}
	raw, err := os.ReadFile(botsPath)
	if err != nil {
		return nil
	}
	var bots []headlessBot
	if json.Unmarshal(raw, &bots) == nil {
		return bots
	}
	var wrapped struct {
		Bots []headlessBot `json:"bots"`
	}
	if json.Unmarshal(raw, &wrapped) == nil {
		return wrapped.Bots
	}
	return nil
}

func (e *Engine) remoteCreateSession(ctx context.Context, title, model string) (remote.AgentSessionSummary, error) {
	return e.remoteCreateSessionOpts(ctx, remote.CreateSessionOpts{Title: title, Model: model})
}

func (e *Engine) remoteCreateSessionOpts(ctx context.Context, opts remote.CreateSessionOpts) (remote.AgentSessionSummary, error) {
	if h := e.remoteSessionHooks(); h.CreateSession != nil {
		return h.CreateSession(ctx, opts)
	}
	title, model := opts.Title, opts.Model
	if e.AgentMgr == nil {
		return remote.AgentSessionSummary{}, fmt.Errorf("agent manager unavailable")
	}
	if strings.TrimSpace(title) == "" {
		title = "Remote Chat"
	}
	folder := e.resolveWorkspaceRoot()
	if cwd := strings.TrimSpace(opts.Cwd); cwd != "" {
		folder = cwd
	} else if pn := strings.TrimSpace(opts.ProjectName); pn != "" {
		if strings.EqualFold(pn, "General") {
			if e.DataDir != "" {
				folder = filepath.Join(e.DataDir, "general")
			} else if home, err := os.UserHomeDir(); err == nil {
				folder = filepath.Join(home, ".forge-ade", "general")
			} else {
				folder = ""
			}
			if folder != "" {
				_ = os.MkdirAll(folder, 0o755)
			}
		} else if !strings.EqualFold(pn, filepath.Base(filepath.Clean(folder))) {
			for _, existing := range e.AgentMgr.ListSessions() {
				if f := strings.TrimSpace(existing.Folder); f != "" && strings.EqualFold(filepath.Base(filepath.Clean(f)), pn) {
					folder = f
					break
				}
			}
		}
	}
	sess, err := e.AgentMgr.CreateSession(title, "", folder)
	if err != nil {
		return remote.AgentSessionSummary{}, err
	}
	if model = strings.TrimSpace(model); model != "" {
		if err := e.AgentMgr.SetSessionModel(sess.ID, model); err != nil {
			return remote.AgentSessionSummary{}, err
		}
	}
	if cur, ok := e.AgentMgr.GetSession(sess.ID); ok {
		return summarizeSession(cur), nil
	}
	return summarizeSession(sess), nil
}

func (e *Engine) remoteDeleteSession(ctx context.Context, sessionID string) error {
	if h := e.remoteSessionHooks(); h.DeleteSession != nil {
		if err := h.DeleteSession(ctx, sessionID); !errors.Is(err, ErrRemoteSessionNotFound) {
			return err
		}
	}
	if e.AgentMgr != nil {
		if _, ok := e.AgentMgr.GetSession(sessionID); ok {
			e.AgentMgr.StopTurn(sessionID)
			e.AgentMgr.DeleteSession(sessionID)
			return nil
		}
	}
	if e.ACPMgr != nil {
		if _, ok := e.ACPMgr.GetSession(sessionID); ok {
			return e.ACPMgr.CloseSession(sessionID)
		}
	}
	return fmt.Errorf("session %q not found", sessionID)
}

func (e *Engine) remoteGetSessionHistory(ctx context.Context, sessionID string) ([]remote.AgentMessageSummary, error) {
	if h := e.remoteSessionHooks(); h.GetSessionHistory != nil {
		msgs, err := h.GetSessionHistory(ctx, sessionID)
		if !errors.Is(err, ErrRemoteSessionNotFound) {
			return msgs, err
		}
	}
	if e.AgentMgr != nil {
		sessionID = e.resolveHeadlessBotSession(sessionID)
		if sess, ok := e.AgentMgr.GetSession(sessionID); ok {
			return convertAgentMessages(sess.Messages), nil
		}
	}
	if e.ACPMgr != nil {
		if _, ok := e.ACPMgr.GetSession(sessionID); ok {
			return []remote.AgentMessageSummary{}, nil
		}
	}
	return nil, fmt.Errorf("session %q not found", sessionID)
}

func convertAgentMessages(msgs []agent.AgentMessage) []remote.AgentMessageSummary {
	// Collect tool results by call id for status.
	results := map[string]bool{} // id -> isError
	for _, m := range msgs {
		for _, b := range m.Content {
			if b.Type == "tool_result" && b.ToolCallID != "" {
				results[b.ToolCallID] = b.IsError
			}
		}
	}
	out := make([]remote.AgentMessageSummary, 0, len(msgs))
	for _, m := range msgs {
		var text, thinking strings.Builder
		var calls []remote.ToolCallSummary
		for _, b := range m.Content {
			switch b.Type {
			case "text":
				text.WriteString(b.Text)
			case "thinking":
				thinking.WriteString(b.Text)
			case "tool_call":
				status := "running"
				if isErr, done := results[b.ToolCallID]; done {
					status = "completed"
					if isErr {
						status = "error"
					}
				}
				calls = append(calls, remote.ToolCallSummary{
					ID:      b.ToolCallID,
					Name:    b.Name,
					Status:  status,
					Summary: summarizeToolArgs(b.Arguments),
				})
			}
		}
		if text.Len() == 0 && thinking.Len() == 0 && len(calls) == 0 {
			continue
		}
		out = append(out, remote.AgentMessageSummary{
			ID:        m.ID,
			Role:      m.Role,
			Content:   text.String(),
			Thinking:  thinking.String(),
			ToolCalls: calls,
			Timestamp: m.Timestamp.UnixMilli(),
		})
	}
	return out
}

func summarizeToolArgs(args map[string]any) string {
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if str, ok := args[k].(string); ok && strings.TrimSpace(str) != "" {
			str = strings.Join(strings.Fields(str), " ")
			if len(str) > 120 {
				str = str[:117] + "..."
			}
			return str
		}
	}
	return ""
}

func (e *Engine) remoteListModelsForAgent(ctx context.Context, sessionID, agentID string) ([]remote.ModelSummary, error) {
	if h := e.remoteSessionHooks(); h.ListModels != nil {
		return h.ListModels(ctx, sessionID, agentID)
	}
	target := strings.TrimSpace(agentID)
	if target != "" && target != "agent-internal" && !strings.EqualFold(target, "internal") {
		if e.HeadlessDiscoverModels != nil {
			return e.HeadlessDiscoverModels(target), nil
		}
	}
	return e.remoteListModels(ctx)
}

func (e *Engine) remoteListModels(_ context.Context) ([]remote.ModelSummary, error) {
	if e.LLMClient == nil {
		return nil, nil
	}
	cfg := e.LLMClient.GetConfig()
	activeID := ""
	if cfg.Model != "" {
		activeID = cfg.ProviderID + "/" + cfg.Model
	}
	seen := map[string]bool{}
	var out []remote.ModelSummary
	add := func(providerID, providerName, model string) {
		if model == "" {
			return
		}
		id := providerID + "/" + model
		if seen[id] {
			return
		}
		seen[id] = true
		out = append(out, remote.ModelSummary{ID: id, Name: model, Provider: providerName, AgentID: "agent-internal", Active: id == activeID})
	}
	for _, p := range e.LLMClient.GetProviderProfiles() {
		if !p.Enabled {
			continue
		}
		name := p.Name
		if name == "" {
			name = p.ID
		}
		models := p.SelectedModels
		if len(models) == 0 {
			models = p.AvailableModels
		}
		for _, m := range models {
			add(p.ID, name, m)
		}
	}
	if activeID != "" && !seen[activeID] {
		add(cfg.ProviderID, cfg.ProviderID, cfg.Model)
	}
	return out, nil
}

func (e *Engine) remoteSetSessionModel(ctx context.Context, sessionID, model string) error {
	if h := e.remoteSessionHooks(); h.SetSessionModel != nil {
		if err := h.SetSessionModel(ctx, sessionID, model); !errors.Is(err, ErrRemoteSessionNotFound) {
			return err
		}
	}
	if e.AgentMgr == nil {
		return fmt.Errorf("agent manager unavailable")
	}
	sessionID = e.resolveHeadlessBotSession(sessionID)
	if _, ok := e.AgentMgr.GetSession(sessionID); !ok {
		return fmt.Errorf("session %q not found", sessionID)
	}
	return e.AgentMgr.SetSessionModel(sessionID, model)
}

func (e *Engine) remoteListAgents(ctx context.Context) ([]remote.AgentSummary, string, error) {
	if h := e.remoteSessionHooks(); h.ListAgents != nil {
		return h.ListAgents(ctx)
	}
	if e.HeadlessDiscoverAgents != nil {
		if agents := e.HeadlessDiscoverAgents(); len(agents) > 0 {
			return agents, "agent-internal", nil
		}
	}
	return []remote.AgentSummary{
		{
			ID:        "agent-internal",
			Name:      "ForgeADE Internal",
			Kind:      "internal",
			Available: true,
		},
	}, "agent-internal", nil
}

func (e *Engine) remoteSetSessionAgent(ctx context.Context, sessionID, agentID string) error {
	if h := e.remoteSessionHooks(); h.SetSessionAgent != nil {
		if err := h.SetSessionAgent(ctx, sessionID, agentID); !errors.Is(err, ErrRemoteSessionNotFound) {
			return err
		}
	}
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	sessionID = e.resolveHeadlessBotSession(sessionID)
	e.remoteMu.Lock()
	if e.headlessAgents == nil {
		e.headlessAgents = make(map[string]string)
	}
	e.headlessAgents[sessionID] = agentID
	e.remoteMu.Unlock()
	if e.AgentMgr != nil {
		if _, ok := e.AgentMgr.GetSession(sessionID); ok {
			return nil
		}
	}
	if e.ACPMgr != nil {
		if _, ok := e.ACPMgr.GetSession(sessionID); ok {
			return nil
		}
	}
	return fmt.Errorf("session %q not found", sessionID)
}

func (e *Engine) remoteSendPrompt(ctx context.Context, sessionID, prompt string) error {
	if h := e.remoteSessionHooks(); h.SendPrompt != nil {
		if err := h.SendPrompt(ctx, sessionID, prompt); !errors.Is(err, ErrRemoteSessionNotFound) {
			return err
		}
	}
	if e.AgentMgr == nil {
		return fmt.Errorf("agent manager unavailable")
	}
	sessionID = e.resolveHeadlessBotSession(sessionID)
	sess, ok := e.AgentMgr.GetSession(sessionID)
	if !ok {
		return fmt.Errorf("session %q not found", sessionID)
	}
	e.remoteMu.Lock()
	agentID := ""
	if e.headlessAgents != nil {
		agentID = e.headlessAgents[sessionID]
	}
	e.remoteMu.Unlock()
	if agentID == "" && e.HeadlessDiscoverAgents != nil && e.HeadlessDiscoverModels != nil && strings.TrimSpace(sess.Model) != "" {
		// Auto-detect ACP harness when default/session model belongs to an ACP agent (e.g. gemini-4-hydrogen-medium -> agent-agy).
		for _, ag := range e.HeadlessDiscoverAgents() {
			if ag.Kind == "internal" || ag.ID == "agent-internal" {
				continue
			}
			for _, m := range e.HeadlessDiscoverModels(ag.ID) {
				if m.ID == sess.Model || m.Name == sess.Model {
					agentID = ag.ID
					break
				}
			}
			if agentID != "" {
				break
			}
		}
	}
	if agentID != "" && agentID != "agent-internal" && !strings.EqualFold(agentID, "internal") && e.HeadlessSendACP != nil {
		return e.HeadlessSendACP(sessionID, agentID, sess.Model, sess.Folder, prompt)
	}
	// AgentMgr owns turn lifetime (interrupted via StopTurn).
	return e.AgentMgr.SendMessage(context.Background(), sessionID, prompt, nil)
}

func (e *Engine) remoteRespondApproval(ctx context.Context, sessionID, requestID string, allow bool, optionID string) error {
	if h := e.remoteSessionHooks(); h.RespondApproval != nil {
		if err := h.RespondApproval(ctx, sessionID, requestID, allow, optionID); !errors.Is(err, ErrRemoteSessionNotFound) {
			return err
		}
	}
	if e.AgentMgr == nil {
		return fmt.Errorf("agent manager unavailable")
	}
	if _, ok := e.AgentMgr.GetSession(sessionID); !ok {
		return fmt.Errorf("session %q not found", sessionID)
	}
	autoApproveAll := allow && (optionID == "allow_always" || optionID == "always")
	return e.AgentMgr.RespondApproval(context.Background(), sessionID, allow, autoApproveAll)
}

func (e *Engine) remoteRespondQuestion(ctx context.Context, sessionID string, answers map[string]any) error {
	if h := e.remoteSessionHooks(); h.RespondQuestion != nil {
		if err := h.RespondQuestion(ctx, sessionID, answers); !errors.Is(err, ErrRemoteSessionNotFound) {
			return err
		}
	}
	if e.AgentMgr == nil {
		return fmt.Errorf("agent manager unavailable")
	}
	if _, ok := e.AgentMgr.GetSession(sessionID); !ok {
		return fmt.Errorf("session %q not found", sessionID)
	}
	return e.AgentMgr.RespondAsk(sessionID, answers)
}

func (e *Engine) remoteStopTurn(ctx context.Context, sessionID string) error {
	if h := e.remoteSessionHooks(); h.StopTurn != nil {
		if err := h.StopTurn(ctx, sessionID); !errors.Is(err, ErrRemoteSessionNotFound) {
			return err
		}
	}
	if e.AgentMgr == nil {
		return fmt.Errorf("agent manager unavailable")
	}
	if _, ok := e.AgentMgr.GetSession(sessionID); !ok {
		return fmt.Errorf("session %q not found", sessionID)
	}
	e.AgentMgr.StopTurn(sessionID)
	return nil
}

func (e *Engine) resolveHeadlessBotSession(sessionID string) string {
	if !strings.HasPrefix(sessionID, "bot:") || e.AgentMgr == nil {
		return sessionID
	}
	botID := strings.TrimPrefix(sessionID, "bot:")
	e.remoteMu.Lock()
	if e.headlessBotSessions != nil {
		if realID, ok := e.headlessBotSessions[botID]; ok {
			if _, exists := e.AgentMgr.GetSession(realID); exists {
				e.remoteMu.Unlock()
				return realID
			}
		}
	}
	e.remoteMu.Unlock()

	var found *headlessBot
	for _, b := range e.loadHeadlessBots() {
		if b.ID == botID {
			cp := b
			found = &cp
			break
		}
	}
	if found == nil {
		return sessionID
	}
	folder := strings.TrimSpace(found.WorkspacePath)
	if folder == "" {
		if e.DataDir != "" {
			folder = filepath.Join(e.DataDir, "general")
		} else if home, err := os.UserHomeDir(); err == nil {
			folder = filepath.Join(home, ".forge-ade", "general")
		}
		if folder != "" {
			_ = os.MkdirAll(folder, 0o755)
		}
	}
	sess, err := e.AgentMgr.CreateSession(found.Name, "", folder)
	if err != nil {
		return sessionID
	}
	if strings.TrimSpace(found.Model) != "" {
		_ = e.AgentMgr.SetSessionModel(sess.ID, found.Model)
	}
	e.remoteMu.Lock()
	if e.headlessBotSessions == nil {
		e.headlessBotSessions = make(map[string]string)
	}
	e.headlessBotSessions[botID] = sess.ID
	if found.AgentID != "" {
		if e.headlessAgents == nil {
			e.headlessAgents = make(map[string]string)
		}
		e.headlessAgents[sess.ID] = found.AgentID
	}
	e.remoteMu.Unlock()
	return sess.ID
}

// ErrRemoteSessionNotFound is returned by RemoteSessionHooks when the session
// is not one the hook owns; the engine then falls back to AgentMgr/ACPMgr.
var ErrRemoteSessionNotFound = errors.New("remote session not found")

// RemoteSessionHooks lets the GUI plug the desktop sidebar's session state into
// the remote server. Any nil hook falls back to the AgentMgr implementation
// (headless mode).
type RemoteSessionHooks struct {
	ListSessions       func(ctx context.Context) ([]remote.AgentSessionSummary, error)
	ListProjects       func(ctx context.Context) []string
	GetSessionHistory  func(ctx context.Context, sessionID string) ([]remote.AgentMessageSummary, error)
	CreateSession      func(ctx context.Context, opts remote.CreateSessionOpts) (remote.AgentSessionSummary, error)
	DeleteSession      func(ctx context.Context, sessionID string) error
	SendPrompt         func(ctx context.Context, sessionID, prompt string) error
	StopTurn           func(ctx context.Context, sessionID string) error
	RespondApproval    func(ctx context.Context, sessionID, requestID string, allow bool, optionID string) error
	RespondQuestion    func(ctx context.Context, sessionID string, answers map[string]any) error
	ListModels         func(ctx context.Context, sessionID, agentID string) ([]remote.ModelSummary, error)
	SetSessionModel    func(ctx context.Context, sessionID, model string) error
	ListAgents         func(ctx context.Context) ([]remote.AgentSummary, string, error)
	SetSessionAgent    func(ctx context.Context, sessionID, agentID string) error
	GetTheme           func(ctx context.Context) (remote.ThemeSummary, error)
	GetBackgroundImage func(ctx context.Context) ([]byte, string, error)
	ListBots           func(ctx context.Context) ([]remote.BotSummary, error)
	CreateBot          func(ctx context.Context, req remote.BotCreateReq) (remote.BotSummary, error)
	UpdateBot          func(ctx context.Context, req remote.BotUpdateReq) (remote.BotSummary, error)
	DeleteBot          func(ctx context.Context, id string) error
	ListBotTasks       func(ctx context.Context, botID string) ([]remote.BotTaskView, error)
	ListBotAvatars     func(ctx context.Context) []string
	GetBotAvatar       func(ctx context.Context, name string) ([]byte, string, error)
}

func (e *Engine) remoteListBots(ctx context.Context) ([]remote.BotSummary, error) {
	if h := e.remoteSessionHooks(); h.ListBots != nil {
		return h.ListBots(ctx)
	}
	return nil, nil
}

func (e *Engine) remoteCreateBot(ctx context.Context, req remote.BotCreateReq) (remote.BotSummary, error) {
	if h := e.remoteSessionHooks(); h.CreateBot != nil {
		return h.CreateBot(ctx, req)
	}
	return remote.BotSummary{}, fmt.Errorf("bot creation unavailable")
}

func (e *Engine) remoteUpdateBot(ctx context.Context, req remote.BotUpdateReq) (remote.BotSummary, error) {
	if h := e.remoteSessionHooks(); h.UpdateBot != nil {
		return h.UpdateBot(ctx, req)
	}
	return remote.BotSummary{}, fmt.Errorf("bot update unavailable")
}

func (e *Engine) remoteDeleteBot(ctx context.Context, id string) error {
	if h := e.remoteSessionHooks(); h.DeleteBot != nil {
		return h.DeleteBot(ctx, id)
	}
	return fmt.Errorf("bot deletion unavailable")
}

func (e *Engine) remoteListBotTasks(ctx context.Context, botID string) ([]remote.BotTaskView, error) {
	if h := e.remoteSessionHooks(); h.ListBotTasks != nil {
		return h.ListBotTasks(ctx, botID)
	}
	return nil, nil
}

func (e *Engine) remoteListBotAvatars(ctx context.Context) []string {
	if h := e.remoteSessionHooks(); h.ListBotAvatars != nil {
		return h.ListBotAvatars(ctx)
	}
	return nil
}

func (e *Engine) remoteGetBotAvatar(ctx context.Context, name string) ([]byte, string, error) {
	if h := e.remoteSessionHooks(); h.GetBotAvatar != nil {
		return h.GetBotAvatar(ctx, name)
	}
	return nil, "", nil
}

func (e *Engine) uiPrefsPath() string {
	if e.DataDir != "" {
		return filepath.Join(e.DataDir, "ui-prefs.json")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".forge-ade", "ui-prefs.json")
	}
	return ""
}

func (e *Engine) readPetPrefs() (show bool, petID string, size, offRight, offBottom float32) {
	size = 104
	offRight = 24
	offBottom = 88
	path := e.uiPrefsPath()
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var p struct {
		ShowPet         bool    `json:"show_pet"`
		PetID           string  `json:"pet_id"`
		PetSize         float32 `json:"pet_size"`
		PetOffsetRight  float32 `json:"pet_offset_right"`
		PetOffsetBottom float32 `json:"pet_offset_bottom"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	show = p.ShowPet
	petID = strings.TrimSpace(p.PetID)
	if p.PetSize > 0 {
		size = p.PetSize
	}
	if p.PetOffsetRight > 0 {
		offRight = p.PetOffsetRight
	}
	if p.PetOffsetBottom > 0 {
		offBottom = p.PetOffsetBottom
	}
	return
}

func (e *Engine) remoteGetPet(_ context.Context) (remote.PetConfigResponse, error) {
	show, petID, size, offRight, offBottom := e.readPetPrefs()
	if petID == "" {
		petID = "nsgo-chan"
	}
	resp := remote.PetConfigResponse{
		ShowPet:      show,
		PetID:        petID,
		DisplayName:  petID,
		Size:         size,
		OffsetRight:  offRight,
		OffsetBottom: offBottom,
		FPS:          10,
	}
	petsDir := pet.PetsDir()
	if petsDir != "" {
		if entries, err := os.ReadDir(petsDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() {
					continue
				}
				dir := filepath.Join(petsDir, ent.Name())
				if pk, err := pet.LoadPackDir(dir, ent.Name()); err == nil && pk != nil {
					dn := pk.DisplayName
					if dn == "" {
						dn = ent.Name()
					}
					resp.AvailablePets = append(resp.AvailablePets, remote.PetOption{
						ID:          ent.Name(),
						DisplayName: dn,
					})
					if ent.Name() == petID {
						resp.DisplayName = dn
						if pk.SpriteSheet != nil {
							resp.HasSprite = true
							if pk.SpriteSheet.FPS > 0 {
								resp.FPS = pk.SpriteSheet.FPS
							}
							for rIdx, row := range pk.SpriteSheet.Rows {
								for _, rect := range row {
									resp.Frames = append(resp.Frames, remote.PetFrameRect{
										X:   rect.Min.X,
										Y:   rect.Min.Y,
										W:   rect.Dx(),
										H:   rect.Dy(),
										Row: rIdx,
									})
								}
							}
						}
					}
				}
			}
		}
	}
	return resp, nil
}

func (e *Engine) remoteUpdatePet(ctx context.Context, req remote.PetUpdateReq) (remote.PetConfigResponse, error) {
	path := e.uiPrefsPath()
	if path != "" {
		raw, err := os.ReadFile(path)
		m := map[string]any{}
		if err == nil {
			_ = json.Unmarshal(raw, &m)
		}
		if req.ShowPet != nil {
			m["show_pet"] = *req.ShowPet
		}
		if req.PetID != nil {
			m["pet_id"] = strings.TrimSpace(*req.PetID)
		}
		if req.Size != nil {
			m["pet_size"] = *req.Size
		}
		if req.OffsetRight != nil {
			m["pet_offset_right"] = *req.OffsetRight
		}
		if req.OffsetBottom != nil {
			m["pet_offset_bottom"] = *req.OffsetBottom
		}
		if out, err := json.MarshalIndent(m, "", "  "); err == nil {
			_ = os.WriteFile(path, out, 0o600)
		}
	}
	return e.remoteGetPet(ctx)
}

func (e *Engine) remoteGetPetSprite(_ context.Context, petID string) ([]byte, string, error) {
	if petID == "" {
		_, petID, _, _, _ = e.readPetPrefs()
	}
	petsDir := pet.PetsDir()
	if petsDir == "" || petID == "" {
		return nil, "", os.ErrNotExist
	}
	dir := filepath.Join(petsDir, filepath.Base(petID))
	rawMeta, err := os.ReadFile(filepath.Join(dir, "pet.json"))
	if err != nil {
		return nil, "", err
	}
	var meta struct {
		SpritesheetPath string `json:"spritesheetPath"`
	}
	if err := json.Unmarshal(rawMeta, &meta); err != nil || strings.TrimSpace(meta.SpritesheetPath) == "" {
		return nil, "", os.ErrNotExist
	}
	imgPath := filepath.Join(dir, filepath.Clean(meta.SpritesheetPath))
	data, err := os.ReadFile(imgPath)
	if err != nil {
		return nil, "", err
	}
	ct := "image/webp"
	if strings.HasSuffix(strings.ToLower(imgPath), ".png") {
		ct = "image/png"
	} else if strings.HasSuffix(strings.ToLower(imgPath), ".gif") {
		ct = "image/gif"
	}
	return data, ct, nil
}

// SetRemoteSessionHooks installs (or replaces) the GUI session hooks.
func (e *Engine) SetRemoteSessionHooks(hooks RemoteSessionHooks) {
	if e == nil {
		return
	}
	e.remoteMu.Lock()
	e.remoteHooks = hooks
	e.remoteMu.Unlock()
}

func (e *Engine) remoteSessionHooks() RemoteSessionHooks {
	e.remoteMu.Lock()
	defer e.remoteMu.Unlock()
	return e.remoteHooks
}

// remoteListProjects returns sidebar project groups, or nil in headless mode.
func (e *Engine) remoteListProjects(ctx context.Context) []string {
	if h := e.remoteSessionHooks(); h.ListProjects != nil {
		return h.ListProjects(ctx)
	}
	seen := make(map[string]struct{})
	var out []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			out = append(out, name)
		}
	}
	if ws := strings.TrimSpace(e.resolveWorkspaceRoot()); ws != "" {
		add(filepath.Base(filepath.Clean(ws)))
	}
	if e.AgentMgr != nil {
		for _, s := range e.AgentMgr.ListSessions() {
			if f := strings.TrimSpace(s.Folder); f != "" {
				add(filepath.Base(filepath.Clean(f)))
			}
		}
	}
	add("General")
	return out
}

func (e *Engine) loadHeadlessThemeManager() *theme.ThemeManager {
	tm := theme.NewThemeManager()
	prefsPath := ""
	if e.DataDir != "" {
		prefsPath = filepath.Join(e.DataDir, "ui-prefs.json")
	} else if home, err := os.UserHomeDir(); err == nil {
		prefsPath = filepath.Join(home, ".forge-ade", "ui-prefs.json")
	}
	if prefsPath == "" {
		return tm
	}
	raw, err := os.ReadFile(prefsPath)
	if err != nil {
		return tm
	}
	var p struct {
		Appearance        string   `json:"appearance"`
		PaletteID         string   `json:"palette_id"`
		GlassEnabled      bool     `json:"glass_enabled"`
		GlassOpacity      *float32 `json:"glass_opacity"`
		BackgroundKind    string   `json:"background_kind"`
		BackgroundPreset  string   `json:"background_preset"`
		BackgroundImage   string   `json:"background_image"`
		BackgroundOpacity *float32 `json:"background_opacity"`
		BackgroundBlur    float32  `json:"background_blur"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return tm
	}
	if p.Appearance == "light" || p.Appearance == "dark" {
		tm.Appearance = p.Appearance
	}
	if theme.IsKnownPalette(p.PaletteID) {
		tm.PaletteID = p.PaletteID
	}
	tm.GlassEnabled = p.GlassEnabled
	if p.GlassOpacity != nil {
		tm.GlassOpacity = *p.GlassOpacity
	}
	if p.BackgroundKind != "" {
		tm.BackgroundKind = p.BackgroundKind
	}
	if p.BackgroundPreset != "" {
		tm.BackgroundPreset = p.BackgroundPreset
	}
	if p.BackgroundImage != "" {
		tm.BackgroundImage = p.BackgroundImage
	}
	if p.BackgroundOpacity != nil {
		tm.BackgroundOpacity = *p.BackgroundOpacity
	}
	if p.BackgroundBlur > 0 {
		tm.BackgroundBlur = p.BackgroundBlur
	}
	return tm
}

func (e *Engine) remoteGetTheme(ctx context.Context) (remote.ThemeSummary, error) {
	if h := e.remoteSessionHooks(); h.GetTheme != nil {
		return h.GetTheme(ctx)
	}
	tm := e.loadHeadlessThemeManager()
	tc := tm.Colors()
	appearance := tm.Appearance
	if appearance == "" {
		if tm.IsDark() {
			appearance = "dark"
		} else {
			appearance = "light"
		}
	}
	toHex := func(col mygoui.Color) string {
		if col.A == 255 {
			return fmt.Sprintf("#%02x%02x%02x", col.R, col.G, col.B)
		}
		return fmt.Sprintf("rgba(%d, %d, %d, %.3f)", col.R, col.G, col.B, float32(col.A)/255.0)
	}
	colors := map[string]string{
		"bg":             toHex(tc.Canvas),
		"surface":        toHex(tc.Surface),
		"surfaceRaised":  toHex(tc.SurfaceRaised),
		"surfaceOverlay": toHex(tc.SurfaceOverlay),
		"border":         toHex(tc.Border),
		"text":           toHex(tc.Text),
		"textMuted":      toHex(tc.TextMuted),
		"accent":         toHex(tc.Accent),
		"success":        toHex(tc.Success),
		"warning":        toHex(tc.Warning),
		"error":          toHex(tc.Error),
	}
	if tm.BackgroundKind == theme.BackgroundKindPreset {
		if preset, ok := theme.LookupBackgroundPreset(tm.BackgroundPreset); ok {
			if tm.IsDark() {
				colors["glowA"] = toHex(preset.DarkGlowA)
				colors["glowB"] = toHex(preset.DarkGlowB)
			} else {
				colors["glowA"] = toHex(preset.LightGlowA)
				colors["glowB"] = toHex(preset.LightGlowB)
			}
		}
	}
	return remote.ThemeSummary{
		Appearance:         appearance,
		PaletteID:          tm.PaletteID,
		GlassEnabled:       tm.IsGlassActive(),
		GlassOpacity:       tm.EffectiveGlassOpacity(),
		BackgroundKind:     tm.BackgroundKind,
		BackgroundPreset:   tm.BackgroundPreset,
		BackgroundOpacity:  tm.EffectiveBackgroundOpacity(),
		BackgroundBlur:     tm.EffectiveBackgroundBlur(),
		HasBackgroundImage: tm.BackgroundKind == theme.BackgroundKindImage && strings.TrimSpace(tm.BackgroundImage) != "",
		Colors:             colors,
	}, nil
}

func (e *Engine) remoteGetBackgroundImage(ctx context.Context) ([]byte, string, error) {
	if h := e.remoteSessionHooks(); h.GetBackgroundImage != nil {
		return h.GetBackgroundImage(ctx)
	}
	tm := e.loadHeadlessThemeManager()
	if tm.BackgroundKind != theme.BackgroundKindImage || strings.TrimSpace(tm.BackgroundImage) == "" {
		return nil, "", nil
	}
	data, err := os.ReadFile(strings.TrimSpace(tm.BackgroundImage))
	if err != nil {
		return nil, "", err
	}
	ct := http.DetectContentType(data)
	return data, ct, nil
}

func (e *Engine) ensureRemoteEnvStore() *remote.EnvironmentStore {
	e.remoteMu.Lock()
	defer e.remoteMu.Unlock()
	if e.remoteEnvStore == nil {
		p := ""
		if e.DataDir != "" {
			p = filepath.Join(e.DataDir, "remote_environments.json")
		}
		store, _ := remote.NewEnvironmentStore(p)
		e.remoteEnvStore = store
	}
	if e.remoteTunnels == nil {
		e.remoteTunnels = remote.NewTunnelManager()
	}
	return e.remoteEnvStore
}

// RemoteEnvironments returns all saved remote VPS environments.
func (e *Engine) RemoteEnvironments() []remote.RemoteEnvironment {
	if e == nil {
		return nil
	}
	return e.ensureRemoteEnvStore().List()
}

// ActiveRemoteEnvID returns the currently selected remote environment ID ("" = Local).
func (e *Engine) ActiveRemoteEnvID() string {
	if e == nil {
		return ""
	}
	e.remoteMu.Lock()
	defer e.remoteMu.Unlock()
	return e.activeRemoteEnvID
}

// SetActiveRemoteEnvID switches the active environment ("" = Local).
func (e *Engine) SetActiveRemoteEnvID(id string) {
	if e == nil {
		return
	}
	e.remoteMu.Lock()
	e.activeRemoteEnvID = id
	e.remoteMu.Unlock()
}

// AddRemoteEnvironment saves a new remote VPS environment.
func (e *Engine) AddRemoteEnvironment(env remote.RemoteEnvironment) (remote.RemoteEnvironment, error) {
	if e == nil {
		return remote.RemoteEnvironment{}, fmt.Errorf("engine is nil")
	}
	return e.ensureRemoteEnvStore().Add(env)
}

// RemoveRemoteEnvironment disconnects any active tunnel and deletes the environment.
func (e *Engine) RemoveRemoteEnvironment(id string) error {
	if e == nil {
		return fmt.Errorf("engine is nil")
	}
	store := e.ensureRemoteEnvStore()
	e.remoteMu.Lock()
	tm := e.remoteTunnels
	if e.activeRemoteEnvID == id {
		e.activeRemoteEnvID = ""
	}
	e.remoteMu.Unlock()
	if tm != nil {
		tm.StopTunnel(id)
	}
	return store.Remove(id)
}

// ConnectRemoteEnvironment establishes an SSH tunnel (if Kind == "ssh"), probes
// the remote daemon health endpoint, and marks the environment online.
func (e *Engine) ConnectRemoteEnvironment(ctx context.Context, id string) (remote.RemoteEnvironment, error) {
	if e == nil {
		return remote.RemoteEnvironment{}, fmt.Errorf("engine is nil")
	}
	store := e.ensureRemoteEnvStore()
	env, ok := store.Get(id)
	if !ok {
		return remote.RemoteEnvironment{}, fmt.Errorf("environment %q not found", id)
	}
	store.SetStatus(id, "connecting", "", 0, "")

	targetURL := env.URL
	localPort := 0
	if env.Kind == remote.EnvKindSSH {
		e.remoteMu.Lock()
		tm := e.remoteTunnels
		e.remoteMu.Unlock()
		p, u, err := tm.StartTunnel(env)
		if err != nil {
			store.SetStatus(id, "offline", "", 0, err.Error())
			return env, err
		}
		localPort = p
		targetURL = u
	}

	if err := remote.ProbeEnvironment(ctx, targetURL); err != nil {
		// Keep SSH tunnel open even if health endpoint differs, or report offline with reason.
		store.SetStatus(id, "offline", targetURL, localPort, err.Error())
		out, _ := store.Get(id)
		return out, err
	}

	store.SetStatus(id, "online", targetURL, localPort, "")
	store.SetAutoReconnect(id, true)
	e.SetActiveRemoteEnvID(id)
	go func(envID, u string) {
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if chats, err := remote.FetchRemoteChatSummaries(cctx, u); err == nil && len(chats) > 0 {
			store.CacheChats(envID, chats)
		}
	}(id, targetURL)
	out, _ := store.Get(id)
	return out, nil
}

// ToggleRemoteAutoReconnect toggles auto-reconnect on wake/disconnect for envID.
func (e *Engine) ToggleRemoteAutoReconnect(id string, enabled bool) {
	if e == nil {
		return
	}
	e.ensureRemoteEnvStore().SetAutoReconnect(id, enabled)
}

// StartRemoteAutoReconnect starts the background wake/reconnect monitor for saved VPS environments.
func (e *Engine) StartRemoteAutoReconnect(ctx context.Context) {
	if e == nil {
		return
	}
	store := e.ensureRemoteEnvStore()
	remote.StartReconnectLoop(ctx, store, func(rctx context.Context, env remote.RemoteEnvironment) {
		_, _ = e.ConnectRemoteEnvironment(rctx, env.ID)
	})
}

// DisconnectRemoteEnvironment closes an environment's SSH tunnel and marks it offline.
func (e *Engine) DisconnectRemoteEnvironment(id string) {
	if e == nil {
		return
	}
	store := e.ensureRemoteEnvStore()
	e.remoteMu.Lock()
	tm := e.remoteTunnels
	if e.activeRemoteEnvID == id {
		e.activeRemoteEnvID = ""
	}
	e.remoteMu.Unlock()
	if tm != nil {
		tm.StopTunnel(id)
	}
	store.SetStatus(id, "offline", "", 0, "")
}

// BootstrapRemoteVPS installs and enables the systemd --user forge-ade-daemon
// service on a Linux VPS over SSH.
func (e *Engine) BootstrapRemoteVPS(ctx context.Context, id string) (string, error) {
	if e == nil {
		return "", fmt.Errorf("engine is nil")
	}
	env, ok := e.ensureRemoteEnvStore().Get(id)
	if !ok {
		return "", fmt.Errorf("environment %q not found", id)
	}
	return remote.BootstrapVPSDaemon(ctx, env.Host, env.SSHPort, env.RemotePort)
}

// StartCloudflaredQuickTunnel starts a cloudflared quick tunnel
// pointing at the local remote server so mobile devices can connect without Tailscale.
func (e *Engine) StartCloudflaredQuickTunnel(ctx context.Context) (string, error) {
	if e == nil {
		return "", fmt.Errorf("engine is nil")
	}
	st := e.RemoteStatus()
	if !st.Running || st.ListenAddr == "" {
		var err error
		st, err = e.StartRemoteAuto(ctx)
		if err != nil {
			return "", err
		}
	}
	e.StopCloudflaredQuickTunnel()
	pubURL, cmd, err := remote.StartCloudflaredTunnel(ctx, st.ListenAddr)
	if err != nil {
		return "", err
	}
	e.remoteMu.Lock()
	e.cloudflaredCmd = cmd
	e.cloudflaredURL = pubURL
	e.remoteHostURL = pubURL
	e.remoteWarning = ""
	e.remoteMu.Unlock()
	return pubURL, nil
}

// StopCloudflaredQuickTunnel terminates any running cloudflared quick tunnel.
func (e *Engine) StopCloudflaredQuickTunnel() {
	if e == nil {
		return
	}
	e.remoteMu.Lock()
	cmd := e.cloudflaredCmd
	e.cloudflaredCmd = nil
	e.cloudflaredURL = ""
	e.remoteMu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
}
