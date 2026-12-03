package remote

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/Haslab-dev/RakitKode/events"
	"github.com/hasdev/forge-ade/core/acp"
	"github.com/hasdev/forge-ade/core/board"
	"github.com/hasdev/forge-ade/core/explorer"
	"github.com/hasdev/forge-ade/core/git"
	"github.com/hasdev/forge-ade/core/terminal"
)

// Config configures the remote HTTP and WebSocket server.
type Config struct {
	ListenAddr      string
	AllowedOrigins  []string
	DeviceStorePath string
	EventBufferSize int
	IdempotencyTTL  time.Duration
	IdempotencyMax  int
	PingInterval    time.Duration
	WebUI           fs.FS
}

// AgentSessionSummary is a UI-agnostic summary of an active agent session.
type AgentSessionSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title,omitempty"`
	AgentID   string `json:"agentId,omitempty"`
	Status    string `json:"status"`
	Cwd       string `json:"cwd,omitempty"`
	Model     string `json:"model,omitempty"`
	Source    string `json:"source,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
	// ProjectName is the desktop-sidebar group ("General" when the session
	// has no workspace).
	ProjectName string `json:"projectName,omitempty"`
	BotID       string `json:"botId,omitempty"`
	BotName     string `json:"botName,omitempty"`
}

// CreateSessionOpts are the create_session parameters.
type CreateSessionOpts struct {
	Title       string
	Model       string
	AgentID     string
	ProjectName string
	Cwd         string
}

// AgentSummary describes a selectable agent harness (internal or ACP).
type AgentSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // "internal" or "acp"
	Available bool   `json:"available"`
}

// ToolCallSummary is a compact description of a tool call within a message.
type ToolCallSummary struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// AgentMessageSummary is a UI-agnostic chat message from session history.
type AgentMessageSummary struct {
	ID        string            `json:"id"`
	Role      string            `json:"role"`
	Content   string            `json:"content"`
	Thinking  string            `json:"thinking,omitempty"`
	ToolCalls []ToolCallSummary `json:"toolCalls,omitempty"`
	Timestamp int64             `json:"timestamp,omitempty"`
}

// ModelSummary describes a selectable LLM model.
type ModelSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider,omitempty"`
	AgentID  string `json:"agentId,omitempty"`
	Active   bool   `json:"active"`
}

// Deps supplies domain managers and engine callbacks to the remote server.
type Deps struct {
	Bus           *events.Bus
	ACPMgr        *acp.Manager
	ShellMgr      *terminal.Manager
	BoardMgr      *board.Manager
	GitEngine     *git.Engine
	Explorer      *explorer.Explorer
	DeviceStore   *DeviceStore
	WorkspaceRoot string

	// Callback hooks for internal agent actions (wired by app/native/pkg/engine).
	SendPrompt      func(ctx context.Context, sessionID, prompt string) error
	RespondApproval func(ctx context.Context, sessionID, requestID string, allow bool, optionID string) error
	RespondQuestion func(ctx context.Context, sessionID string, answers map[string]any) error
	StopTurn        func(ctx context.Context, sessionID string) error
	ListSessions    func(ctx context.Context) ([]AgentSessionSummary, error)

	CreateSession func(ctx context.Context, title, model string) (AgentSessionSummary, error)
	// CreateSessionWithOpts, when set, takes precedence over CreateSession and
	// receives projectName/cwd. ListProjects, when set, switches list_sessions
	// to sidebar mode: it returns "projects" and ACPMgr sessions are not merged
	// (the desktop sidebar is the single source of truth).
	CreateSessionWithOpts func(ctx context.Context, opts CreateSessionOpts) (AgentSessionSummary, error)
	ListProjects          func(ctx context.Context) []string
	DeleteSession         func(ctx context.Context, sessionID string) error
	GetSessionHistory     func(ctx context.Context, sessionID string) ([]AgentMessageSummary, error)
	ListModels            func(ctx context.Context) ([]ModelSummary, error)
	ListModelsForAgent    func(ctx context.Context, sessionID, agentID string) ([]ModelSummary, error)
	SetSessionModel       func(ctx context.Context, sessionID, model string) error
	ListAgents            func(ctx context.Context) ([]AgentSummary, string, error)
	SetSessionAgent       func(ctx context.Context, sessionID, agentID string) error
	GetTheme              func(ctx context.Context) (ThemeSummary, error)
	GetBackgroundImage    func(ctx context.Context) ([]byte, string, error)
	ListBots              func(ctx context.Context) ([]BotSummary, error)
	CreateBot             func(ctx context.Context, req BotCreateReq) (BotSummary, error)
	UpdateBot             func(ctx context.Context, req BotUpdateReq) (BotSummary, error)
	DeleteBot             func(ctx context.Context, id string) error
	ListBotTasks          func(ctx context.Context, botID string) ([]BotTaskView, error)
	ListBotAvatars        func(ctx context.Context) []string
	GetBotAvatar          func(ctx context.Context, name string) ([]byte, string, error)
	GetPet                func(ctx context.Context) (PetConfigResponse, error)
	UpdatePet             func(ctx context.Context, req PetUpdateReq) (PetConfigResponse, error)
	GetPetSprite          func(ctx context.Context, petID string) ([]byte, string, error)
}

// Server exposes forge-ade over HTTP REST and WebSockets (/ws/agent, /ws/terminal).
type Server struct {
	cfg    Config
	deps   Deps
	origin *OriginPolicy
	store  *DeviceStore
	events *EventBuffer
	ledger *IdempotencyLedger

	handler http.Handler

	subMu       sync.RWMutex
	subscribers map[uint64]chan EventFrame
	nextSubID   uint64
	unsubs      []func()

	srvMu   sync.Mutex
	httpSrv *http.Server
	ln      net.Listener
	closed  bool
}

var agentBusEventTypes = []events.EventType{
	events.WorkspaceOpened,
	events.WorkspaceClosed,
	events.WorkspaceSaved,
	events.WorkspaceUpdated,
	events.FileCreated,
	events.FileChanged,
	events.FileDeleted,
	events.FileRenamed,
	events.FolderAdded,
	events.FolderRemoved,
	events.GitCommit,
	events.GitBranchChange,
	events.GitUpdated,
	events.GitFetch,
	events.GitPush,
	events.GitPull,
	events.AgentSessionUpdated,
	events.AgentSessionDeleted,
	events.AgentStarted,
	events.AgentStopped,
	events.AgentOutput,
	events.AgentRefresh,
	events.AgentTurnStart,
	events.AgentTurnEnd,
	events.AgentMessageStart,
	events.AgentMessageDelta,
	events.AgentMessageEnd,
	events.AgentThinkingStart,
	events.AgentThinkingDelta,
	events.AgentThinkingEnd,
	events.AgentToolStart,
	events.AgentToolDelta,
	events.AgentToolEnd,
	events.AgentAsk,
	events.AgentTaskUpdate,
	events.AgentScheduleUpdate,
	events.AgentUpdated,
	events.AgentUsage,
	events.AgentToolProgress,
	events.AgentPermission,
	events.AgentSubagentUpdate,
	events.AgentCompaction,
	events.AgentTurnResumed,
	events.AgentPlanUpdate,
	events.AgentLoopWarning,
}

// NewServer constructs a configured remote Server.
func NewServer(cfg Config, deps Deps) (*Server, error) {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:42120"
	}
	if cfg.EventBufferSize <= 0 {
		cfg.EventBufferSize = 1024
	}
	if cfg.IdempotencyTTL <= 0 {
		cfg.IdempotencyTTL = 10 * time.Minute
	}
	if cfg.IdempotencyMax <= 0 {
		cfg.IdempotencyMax = 1024
	}
	if cfg.PingInterval <= 0 {
		cfg.PingInterval = 25 * time.Second
	}

	store := deps.DeviceStore
	if store == nil {
		var err error
		store, err = NewDeviceStore(cfg.DeviceStorePath)
		if err != nil {
			return nil, err
		}
	}

	if deps.GitEngine == nil && deps.WorkspaceRoot != "" {
		deps.GitEngine = git.NewEngine()
	}
	if deps.Explorer == nil && deps.WorkspaceRoot != "" {
		deps.Explorer = explorer.New(deps.Bus)
		deps.Explorer.SetRoots([]string{deps.WorkspaceRoot})
	}

	originPolicy := NewOriginPolicy(cfg.AllowedOrigins)
	if cfg.WebUI != nil {
		originPolicy.SetAllowSameHost(true)
	}

	s := &Server{
		cfg:         cfg,
		deps:        deps,
		origin:      originPolicy,
		store:       store,
		events:      NewEventBuffer(cfg.EventBufferSize),
		ledger:      NewIdempotencyLedger(cfg.IdempotencyMax, cfg.IdempotencyTTL),
		subscribers: make(map[uint64]chan EventFrame),
	}

	s.subscribeBus()
	s.handler = CORSMiddleware(s.origin, s.buildMux())
	return s, nil
}

func (s *Server) buildMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/api/info", s.withAuth(s.handleInfo))
	mux.HandleFunc("/api/fs/tree", s.withAuth(s.handleFSTree))
	mux.HandleFunc("/api/fs/read", s.withAuth(s.handleFSRead))
	mux.HandleFunc("/api/fs/write", s.withAuth(s.handleFSWrite))
	mux.HandleFunc("/api/git/status", s.withAuth(s.handleGitStatus))
	mux.HandleFunc("/api/git/diff", s.withAuth(s.handleGitDiff))
	mux.HandleFunc("/api/git/stage", s.withAuth(s.handleGitStage))
	mux.HandleFunc("/api/git/unstage", s.withAuth(s.handleGitUnstage))
	mux.HandleFunc("/api/git/commit", s.withAuth(s.handleGitCommit))
	mux.HandleFunc("/api/board/tasks", s.withAuth(s.handleBoardTasks))
	mux.HandleFunc("/api/sessions", s.withAuth(s.handleSessions))
	mux.HandleFunc("/api/models", s.withAuth(s.handleModels))
	mux.HandleFunc("/api/theme", s.withAuth(s.handleTheme))
	mux.HandleFunc("/api/theme/background", s.withAuth(s.handleThemeBackground))
	mux.HandleFunc("/api/bots", s.withAuth(s.handleBotsList))
	mux.HandleFunc("/api/bots/create", s.withAuth(s.handleBotsCreate))
	mux.HandleFunc("/api/bots/update", s.withAuth(s.handleBotsUpdate))
	mux.HandleFunc("/api/bots/delete", s.withAuth(s.handleBotsDelete))
	mux.HandleFunc("/api/bots/tasks", s.withAuth(s.handleBotsTasks))
	mux.HandleFunc("/api/bots/avatars", s.withAuth(s.handleBotsAvatars))
	mux.HandleFunc("/api/bots/avatar", s.withAuth(s.handleBotsAvatarImage))
	mux.HandleFunc("/api/pet", s.withAuth(s.handlePetGet))
	mux.HandleFunc("/api/pet/update", s.withAuth(s.handlePetUpdate))
	mux.HandleFunc("/api/pet/sprite", s.withAuth(s.handlePetSprite))
	mux.HandleFunc("/api/devices", s.withAuth(s.handleDevices))
	mux.HandleFunc("/api/devices/revoke", s.withAuth(s.handleDeviceRevoke))
	mux.HandleFunc("/api/snapshots", s.withAuth(s.handleSnapshots))
	mux.HandleFunc("/api/memory", s.withAuth(s.handleProjectMemory))
	mux.HandleFunc("/ws/agent", s.handleWSAgent)
	mux.HandleFunc("/ws/terminal", s.handleWSTerminal)
	if s.cfg.WebUI != nil {
		mux.Handle("/", s.handleWebUI())
	}
	return mux
}

func (s *Server) handleWebUI() http.Handler {
	fileServer := http.FileServer(http.FS(s.cfg.WebUI))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" || clean == "." {
			clean = "index.html"
		}
		if f, err := s.cfg.WebUI.Open(clean); err == nil {
			info, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !info.IsDir() {
				if clean == "index.html" || clean == "sw.js" || clean == "manifest.json" {
					w.Header().Set("Cache-Control", "no-cache")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		// SPA fallback to index.html
		data, err := fs.ReadFile(s.cfg.WebUI, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})
}

func (s *Server) subscribeBus() {
	if s.deps.Bus == nil {
		return
	}
	for _, evType := range agentBusEventTypes {
		unsub := s.deps.Bus.Subscribe(evType, func(ev events.Event) {
			frame := s.events.Append(string(ev.Type), ev.Data)
			s.broadcastEvent(frame)
		})
		s.unsubs = append(s.unsubs, unsub)
	}
}

func (s *Server) broadcastEvent(frame EventFrame) {
	s.subMu.RLock()
	defer s.subMu.RUnlock()

	for id, ch := range s.subscribers {
		select {
		case ch <- frame:
		default:
			// Slow consumer: drop rather than blocking the event bus.
			// Closing is handled by removing or letting the client hit gap on reconnect.
			_ = id
		}
	}
}

func (s *Server) addSubscriber() (uint64, chan EventFrame) {
	s.subMu.Lock()
	defer s.subMu.Unlock()

	id := s.nextSubID
	s.nextSubID++
	ch := make(chan EventFrame, 256)
	s.subscribers[id] = ch
	return id, ch
}

func (s *Server) removeSubscriber(id uint64) {
	s.subMu.Lock()
	defer s.subMu.Unlock()

	if ch, ok := s.subscribers[id]; ok {
		delete(s.subscribers, id)
		close(ch)
	}
}

// Handler returns the HTTP handler (useful for httptest or custom listeners).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// Devices returns the underlying DeviceStore.
func (s *Server) Devices() *DeviceStore {
	return s.store
}

// Epoch returns the current event buffer epoch.
func (s *Server) Epoch() string {
	return s.events.Epoch()
}

// Start binds ListenAddr and begins serving HTTP/WebSocket traffic in the background.
// If ctx is canceled, the server shuts down gracefully.
func (s *Server) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.ListenAddr)
	if err != nil {
		return err
	}

	httpSrv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	s.srvMu.Lock()
	if s.closed {
		s.srvMu.Unlock()
		_ = ln.Close()
		return errors.New("server already closed")
	}
	s.ln = ln
	s.httpSrv = httpSrv
	s.srvMu.Unlock()

	go func() {
		<-ctx.Done()
		_ = s.Close()
	}()

	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			// Best-effort shutdown on unexpected serve error.
			_ = s.Close()
		}
	}()

	return nil
}

// Addr returns the bound listener address, or "" if not started.
func (s *Server) Addr() string {
	s.srvMu.Lock()
	defer s.srvMu.Unlock()
	if s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// Close stops event subscriptions and gracefully shuts down the HTTP server.
func (s *Server) Close() error {
	s.srvMu.Lock()
	if s.closed {
		s.srvMu.Unlock()
		return nil
	}
	s.closed = true
	httpSrv := s.httpSrv
	s.srvMu.Unlock()

	for _, unsub := range s.unsubs {
		unsub()
	}
	s.unsubs = nil

	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpSrv.Shutdown(ctx)
	}
	return nil
}
