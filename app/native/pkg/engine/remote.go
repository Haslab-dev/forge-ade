package engine

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Haslab-dev/RakitKode/agent"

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
	return remote.AgentSessionSummary{
		ID:        s.ID,
		Title:     title,
		AgentID:   string(s.RoleFilter),
		Status:    string(s.State),
		Cwd:       s.Folder,
		Model:     s.Model,
		Source:    "internal",
		UpdatedAt: s.UpdatedAt.UnixMilli(),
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
	return out, nil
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
	sess, err := e.AgentMgr.CreateSession(title, "", e.resolveWorkspaceRoot())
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
	if _, ok := e.AgentMgr.GetSession(sessionID); !ok {
		return fmt.Errorf("session %q not found", sessionID)
	}
	return e.AgentMgr.SetSessionModel(sessionID, model)
}

func (e *Engine) remoteListAgents(ctx context.Context) ([]remote.AgentSummary, string, error) {
	if h := e.remoteSessionHooks(); h.ListAgents != nil {
		return h.ListAgents(ctx)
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
	if _, ok := e.AgentMgr.GetSession(sessionID); !ok {
		return fmt.Errorf("session %q not found", sessionID)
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
	return nil
}

func (e *Engine) remoteGetTheme(ctx context.Context) (remote.ThemeSummary, error) {
	if h := e.remoteSessionHooks(); h.GetTheme != nil {
		return h.GetTheme(ctx)
	}
	return remote.ThemeSummary{}, fmt.Errorf("theme unavailable in headless mode")
}

func (e *Engine) remoteGetBackgroundImage(ctx context.Context) ([]byte, string, error) {
	if h := e.remoteSessionHooks(); h.GetBackgroundImage != nil {
		return h.GetBackgroundImage(ctx)
	}
	return nil, "", nil
}
