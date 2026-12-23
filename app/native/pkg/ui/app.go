package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/Haslab-dev/RakitKode/brain"
	"github.com/Haslab-dev/RakitKode/events"
	"github.com/Haslab-dev/RakitKode/search"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	mygoeditor "github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/board"
	"github.com/hasdev/forge-ade/app/native/pkg/database"
	"github.com/hasdev/forge-ade/app/native/pkg/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/git"
	"github.com/hasdev/forge-ade/app/native/pkg/palette"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/studio"
	"github.com/hasdev/forge-ade/app/native/pkg/terminal"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/app/native/pkg/usage"
	"github.com/hasdev/forge-ade/app/native/pkg/workspace"
	"github.com/hasdev/forge-ade/core/accounts"
	"github.com/hasdev/forge-ade/core/agentsession"
	"github.com/hasdev/forge-ade/core/automations"
	"github.com/hasdev/forge-ade/core/forgemcp"
	internalgit "github.com/hasdev/forge-ade/core/git"
	"github.com/hasdev/forge-ade/core/lsp"
	"github.com/hasdev/forge-ade/core/paint"
	"github.com/hasdev/forge-ade/core/quota"
	"github.com/hasdev/forge-ade/core/remotefs"
	"github.com/hasdev/forge-ade/core/snapshots"
	corestudio "github.com/hasdev/forge-ade/core/studio"
	"github.com/hasdev/forge-ade/core/voice"
)

// Application surface modes
const (
	ModeAgent    = 0
	ModeEditor   = 1
	ModeSettings = 2
	ModeStudio   = 3
	ModeBots     = 4
)

// Editor activity bar tabs
const (
	ActivityExplorer = 0
	ActivityGit      = 1
	ActivityDatabase = 2
	ActivitySearch   = 3
)

// Right drawer tab constants
const (
	RightTabChanges   = 0
	RightTabTerminal  = 1
	RightTabChat      = 2
	RightTabTasks     = 3
	RightTabGit       = 5
	RightTabDatabase  = 6
	RightTabFiles     = 7
	RightTabSideFile  = 8
	RightTabBrowser   = 9
	RightTabSubagent  = 10
	RightTabDeck      = 11
	RightTabLauncher  = 12
	RightTabArtifacts = 13
	RightTabBot       = 14
	RightTabOutline   = 15
	RightTabTimeline  = 16
	RightTabProject   = 17
	RightTabNotes     = 18
	RightTabActivity  = 19
)

// Layout metrics of ForgeADE v2
const (
	WorkspaceTopBarHeight = theme.PaneTabBarHeightV2 // 34px flush-top bar
	RightDrawerDefault    = theme.DrawerWidthV2      // 344px Side Tools Drawer
	LeftSidebarDefault    = theme.SidebarWidthV2     // 248px Unified Project Sidebar
	TerminalHeaderHeight  = float32(34)
	StatusBarHeight       = theme.EditorFooterHeightV2 // 24px Editor-only Footer
	ActivityBarWidth      = float32(48)
	FileTreeDefaultWidth  = float32(230)
	FileTreeRowHeight     = float32(22)
	EditorTabBarHeight    = theme.PaneTabBarHeightV2
)

// SideChatSession stores conversation history and state for a side chat tab.
type SideChatSession struct {
	ID        string
	Title     string
	Messages  []*agent.ChatMessage
	Input     string
	Streaming bool
}

// ModeDrawerState stores mode-isolated right drawer, left sidebar, and git client
// visibility so Agent Mode, Editor Mode, and Studio Mode never share or overwrite
// each other's layout panes.
type ModeDrawerState struct {
	Show        bool
	Tab         int
	Tabs        []DrawerTabInstance
	Active      int
	LeftSidebar bool
	GitClient   bool
}

// RemoteTransferItem tracks a single SFTP upload/download transfer shown in
// the Remote Files Transfers panel.
type RemoteTransferItem struct {
	ID        string
	Name      string
	Direction string // "upload" or "download"
	Status    string // "active", "completed", "error"
	ErrorMsg  string
}

// RemoteMainTab represents an SSH terminal tab in the main-pane
// top tab strip that stays open across workspace and agent-tab switches.
type RemoteMainTab struct {
	ID            string
	Title         string
	URI           string
	SessionID     int
	SessionSuffix string
	Config        *remotefs.SSHConfig
}

// AppUI is the top-level native UI application state coordinating the modular domain engines.
type AppUI struct {
	Engine                         *engine.Engine
	Window                         *mygo.Window
	Workspace                      *workspace.WorkspaceState
	Editor                         *editor.EditorManager
	Terminal                       *terminal.TerminalState
	WorkspaceTerminals             map[string]*terminal.TerminalState
	EditorBottomTerminal           *terminal.TerminalState
	EditorBottomWorkspaceTerminals map[string]*terminal.TerminalState
	AgentTerminal                  *terminal.TerminalState
	AgentWorkspaceTerminals        map[string]*terminal.TerminalState
	RemoteTerminal                 *terminal.TerminalState
	RemoteMainTabs                 []RemoteMainTab
	ActiveRemoteMainTabID          string
	WorkspaceEditorSnapshots       map[string]*editor.WorkspaceEditorSnapshot
	Agent                          *agent.AgentState
	Git                            *git.GitManager
	Database                       *database.DatabaseManager
	Palette                        *palette.PaletteManager
	Settings                       *settings.SettingsManager
	ThemeMgr                       *theme.ThemeManager
	UsageMgr                       *usage.UsageManager
	// turnStarts records per-session turn start times so usage records can
	// carry turn duration (for TPS stats).
	turnStartMu sync.Mutex
	turnStarts  map[string]time.Time
	// lastUsageAt marks the previous usage event per session. The agent emits
	// one usage event per reasoning step, so a step's duration is the delta
	// between consecutive events, not a turn-wide average.
	lastUsageAt               map[string]time.Time
	ACPMgr                    *agent.ACPManager
	CLIMgr                    *agent.AgentCLIManager
	Board                     *board.BoardManager
	Studio                    *studio.StudioManager
	Mode                      int                       // ModeAgent, ModeEditor, ModeSettings, or ModeStudio
	PrevMode                  int                       // Mode to restore when closing Settings
	AgentWorkspacePath        string                    // Independent active workspace for Agent Mode
	EditorWorkspacePath       string                    // Independent active workspace for Editor Mode
	StudioWorkspacePath       string                    // Independent active workspace for Studio Mode (~/.forge-ade)
	AgentActiveSessionID      string                    // Active session ID preserved for Agent Mode
	StudioActiveSessionID     string                    // Active session ID preserved for Studio Mode
	ExplorerWorkspace         *workspace.WorkspaceState // Independent workspace for Right Sidebar Explorer + Editor pane
	ExplorerPinnedWorkspace   bool                      // True when Explorer workspace is detached from active Agent workspace
	EditorPaneOpen            bool                      // Show Editor as a center mix-pane alongside Agent Chat
	AgentChatCollapsed        bool                      // Collapse Agent Chat pane for Editor-only view
	AgentEditorSplitWidth     float32                   // Resizable width of Agent Chat pane when split with Editor
	StudioViewMode            string                    // "canvas" (default), "nodes", "code"
	StudioActiveTab           string                    // "assets" (default), "skills"
	StudioPromptInput         string
	StudioTimelinePlaying     bool
	StudioTimelineTime        float64
	studioTimelineAnchor      time.Time      // wall-clock anchor while the timeline plays
	studioWebviewSynced       bool           // studio WebView state push confirmed by the page
	studioWebviewReload       bool           // force WebView reload when the same artifact path is updated
	studioAssetVer            map[string]int // project ID → last asset-file version written
	studioLastImportAt        time.Time      // debounce for the live write-tool import
	studioArtifactScanAt      time.Time      // artifact explorer scan cache stamp
	studioArtifactCache       []studioArtifactFile
	StudioSplitCompare        bool
	StudioLeftChatWidth       float32 // Resizable left chat pane width in Studio Mode
	StudioChatCollapsed       bool    // Hide the left chat pane so the viewer gets full width
	StudioShowArtifacts       bool    // Show the agent artifact explorer panel
	StudioArtifactFilterQuery string
	StudioPreviewPath         string // Viewer-only external file path (never imported into artifacts)
	StudioSelectedSlideIdx    int
	StudioWebView             *mygo.WebView
	StudioWebViewURL          string
	StudioNodeWebView         *mygo.WebView
	StudioNodeWebViewURL      string
	studioNodeThemeKey        string
	StudioPositivePrompt      string
	StudioNegativePrompt      string
	StudioModel               string
	StudioSampler             string
	StudioSteps               int
	StudioCFGScale            float32

	// Studio Paint state
	paintCachedVersion             uint64
	paintCachedImg                 ui.ImageSource
	paintCachedBg                  bool
	paintBrush                     paint.BrushType
	paintSize                      float64
	paintColorHex                  string
	paintSymmetry                  bool
	paintTransparentBg             bool
	StudioSeed                     int64
	StudioAspectRatio              string
	StudioGeneratedImagePath       string
	StudioGeneratedFormat          string
	StudioGeneratedWidth           int
	StudioGeneratedHeight          int
	StudioIsGenerating             bool
	StudioGenerationProgress       float32
	StudioGenerationStatus         string
	StudioImageWorkflow            *corestudio.WorkflowPipeline
	StudioVideoWorkflow            *corestudio.WorkflowPipeline
	StudioWorkflowJSONDraft        string
	StudioWorkflowShowJSON         bool
	StudioWorkflowLogs             []string
	StudioWorkflowError            string
	StudioWorkflowRightTab         string // "preview", "gallery", "logs"
	StudioWorkflowLeftCollapsed    bool   // Collapse left presets sidebar for more preview space
	StudioWorkflowIsVideoOutput    bool
	StudioWorkflowLastInjectedJSON string
	StudioWorkflowStepDrafts       map[string]string // transient string buffers for step TextInputs
	ActiveTaskKind                 string            // "agent" or "cli"
	ShowLeftSidebar                bool              // Left sidebar visibility
	LeftSidebarView                string            // "tasks" (default) or "files" — forge-ade's leftSidebarView
	SideFileTabs                   []string          // files opened in the right sidebar from the explorer
	ActiveSideFile                 string
	ShowBottomTerminal             bool    // Collapsible bottom terminal drawer (Editor Mode)
	ShowAgentBottomTerminal        bool    // Collapsible bottom terminal drawer (Agent Mode)
	BottomTerminalHeight           float32 // Resizable terminal height
	ShowRightDrawer                bool    // Collapsible right side pane
	RightDrawerMaximized           bool    // True full-width focus mode for active right-drawer pane (Editor, Changes, Preview, etc.)
	HideRightEdgeRail              bool    // True Zen mode: hide the collapsed 40px right edge rail
	HideMaxEditorFiles             bool    // Toggle left file-tree sidebar inside maximized Editor mode
	MaxEditorSplit                 bool    // Side-by-side second file pane inside maximized Editor mode
	MaxEditorSecondFile            string  // Secondary file path displayed in maximized Editor split
	ShowAllDrawerLauncherTools     bool    // Expand secondary tools inside the compact Right Drawer launcher
	RightDrawerWidth               float32 // Resizable right pane width
	VoiceRec                       *voice.Recorder
	NextPromptSuggestion           string  // Optional ghost follow-up draft suggested after a turn completes
	awakeRelease                   func()  // Active keep-awake lease held while agent is streaming
	AutomationDetailOpen           bool    // Show selected automation detail/runs view over the 2-column grid
	SettingsShowAdvanced           bool    // Global "Show advanced" toggle inside Settings toolbar
	KeybindingFilterQuery          string  // Live filter query in Settings → Shortcuts
	KeybindingFilterMode           string  // "" (All) or "changed"
	KeybindingConflictAction       string  // Conflicting action name when offering Replace vs Cancel
	LeftSidebarWidth               float32 // Resizable left sidebar width
	RightDrawerTab                 int     // RightTabChanges, RightTabTerminal, RightTabChat, etc.
	RightTabByProject              map[string]int
	// DrawerTabs holds the OPEN drawer panes as tab instances (launcher
	// tabs, terminal sessions, review, files… — duplicates allowed, ZCode
	// style). RightDrawerTab mirrors the active entry.
	DrawerTabs                  []DrawerTabInstance
	drawerActiveIdx             int
	agentDrawerState            ModeDrawerState
	editorDrawerState           ModeDrawerState
	studioDrawerState           ModeDrawerState
	activeDrawerMode            int
	EditorActivity              int // ActivityExplorer, ActivityGit, ActivityDatabase
	SelectedFile                string
	FileSearchQuery             string
	FileSearchHits              []workspace.FileSearchHit
	FileSearchMode              string // "files" | "symbols" | "content"
	FileSearchError             string
	FileSearchCase              bool
	FileSearchRegex             bool
	FileSearchWholeWord         bool
	FileSearchGlob              string
	FileSearchExclude           string
	FileSearchNoDefaultExcludes bool
	FileSearchDetailsOpen       bool
	FileSearchReplaceOpen       bool
	FileSearchReplace           string
	FileSearchBusy              bool
	SearchStatusMsg             string
	ContentHits                 []search.RankedResult
	ContentHitsAt               string
	ExplorerSearchMode          string // "" | "files" | "content" | "symbols"
	ExplorerOpenFilesCollapsed  bool
	SymbolSearchHits            []palette.SymbolHit
	SymbolSearchAt              string
	toolFilePreviewMu           sync.Mutex
	toolFilePreviewCache        map[string]string
	toolFilePreviewLoading      map[string]bool
	searchCancel                context.CancelFunc
	searchDebounce              *time.Timer
	searchSeq                   uint64
	SelectedDiffPath            string
	StatusRailChangesOpen       bool
	StatusRailDiscardConfirm    bool
	statusRailChangesSeenFP     map[string]string
	TerminalHistoryOpen         bool
	TerminalHistoryQuery        string
	SecretDraftVarName          string
	SecretDraftValue            string
	BrowserAnnotateBusy         bool
	BrowserRulerActive          bool
	OrchestratorSlideOffset     int
	RemoteModalTab              string
	RemoteVPSNewName            string
	RemoteVPSNewHost            string
	RemoteVPSNewURL             string
	RemoteVPSNewKind            string
	RemoteVPSBusy               bool
	RemoteVPSLog                string
	RightNoteDraftBody          string
	RightNoteDraftTitle         string
	RightNoteDraftColor         string
	RightNoteDraftPinned        bool
	RightNoteComposerOpen       bool
	RightNoteSearchQuery        string
	RightNoteEditingID          string
	RightNoteEditTitle          string
	RightNoteEditBody           string
	RightNoteEditColor          string
	RightNoteEditPinned         bool
	RightNoteEditMode           string // "edit" | "preview" | "split"
	RightNoteExpandedIDs        map[string]bool
	NoteMdOpts                  markdown.Options
	devPortsCheckedAt           time.Time
	devPortsCache               []int
	SideChatMessages            []*agent.ChatMessage
	SideChatInput               string
	SideChatModel               string
	SideChatMode                string // "full", "ask", "plan"
	SideChatStreaming           bool
	SideChatMd                  markdown.Options
	SideChatSessions            map[string]*SideChatSession
	ActiveSideChatID            string

	// Composer autocomplete state (slash commands / @-mentions): visibility
	// derives from the composer text each frame; the dismissal latches hold
	// the text at Esc time so editing re-opens the menu.
	SlashSelected           int
	SlashDismissedAt        string
	MentionSelected         int
	MentionDismissedAt      string
	LastFollowSessionID     string
	PendingAgentScrollToEnd bool
	BotDMScrollStates       map[string]*ui.ScrollState
	BotGroupScrollStates    map[string]*ui.ScrollState
	BotPendingScrollEnd     map[string]bool
	BotLastMessageCounts    map[string]int
	ModelPaletteTargetBotID string
	agentSavedAgentID       string
	agentSavedAgentType     string
	agentSavedModel         string
	agentSavedProvider      string
	agentSavedEffort        agent.ReasoningEffort
	hasAgentSavedModel      bool
	mentionQueryCached      string
	mentionMatchVersion     uint64
	mentionMatchRoot        string
	mentionMatchCached      []composerSuggestion

	// Structured agent questions (ask tool): modal flag + custom-answer
	// drafts keyed by questionDraftKey.
	ShowQuestionModal bool
	QuestionDrafts    map[string]*string

	// Backing pointer for the ACP permission prompt: ui.Modal dereferences
	// its open argument every frame, so it must point at stable state —
	// passing nil panics on every permission request.
	PermissionModalOpen bool

	// Backing pointer for the editor discard/overwrite/replace confirm modal.
	EditorConfirmModalOpen bool

	// Floating turn-status card (ZCode-style: Changes / Branch / Commit /
	// Progress / Agents), toggled from the composer status strip and the
	// working pill. subagentFirstSeen timestamps each subagent ID the first
	// time the card sees it, to render "Running for Xm Ys".
	ShowTurnStatusCard   bool
	ActiveStatusPill     string // "", "progress", "agents" — ZCode-style above-input pill popover
	ShowBgShellPopover   bool
	composerFocusPending bool
	subagentFirstSeenMu  sync.Mutex
	subagentFirstSeen    map[string]time.Time

	// ToolGroupExpanded tracks the open/closed state of consecutive tool
	// step groups ("Explored 3 files · Ran 2 commands"), keyed
	// sessionID-msgID-groupStartIdx — the same pattern as
	// ThinkingBlockExpanded for per-thinking-block toggles.
	ToolGroupExpanded map[string]bool

	// StatusSectionOpen tracks the collapsible sections of the floating
	// status panel (changes / progress / agents); absent = open (default).
	StatusSectionOpen map[string]bool

	// Generic confirm dialog (confirmDialog / renderConfirmDialog): one
	// pending destructive action at a time; Escape and outside click cancel.
	ShowConfirmDialog  bool
	ConfirmDialogTitle string
	ConfirmDialogDesc  string
	ConfirmDialogLabel string // confirm button label ("Delete", "Discard", ...)
	confirmOnAccept    func()
	confirmOnCancel    func()

	// Editor data-loss confirmations staged by the EditorManager contract:
	// discard-unsaved (PendingDiscard), overwrite-changed-on-disk, and
	// workspace Replace All confirmations.
	EditorPendingDiscard   []string
	EditorPendingOverwrite string
	EditorPendingReplaceN  int
	editorReplaceDecide    func(proceed bool)

	// Git client PRs / Worktrees pane states (git_pr_worktrees.go).
	PRPane                   *prPaneState
	WTPane                   *worktreePaneState
	HunkRevertPaths          map[string]bool
	gitHistoryExpanded       map[string]bool
	gitHistoryExpandedCommit string

	// Inline AI edit bar (⌘I) + side-file preview modes.
	InlineAI             *editor.InlineAI
	InlineAICancel       chan struct{}
	SideFilePreviewImage string
	SideFilePreviewMd    string
	SideFileDiffMode     map[string]bool
	lastSideFileSync     time.Time
	sidePreviewImgPath   string
	sidePreviewImgMod    int64
	sidePreviewImgSrc    ui.ImageSource
	sidePreviewMdPath    string
	sidePreviewMdMod     int64
	sidePreviewMdText    string

	// Image & SVG Viewer state
	ImageZoom    map[string]float32 // zoom multiplier (0 = fit to window)
	ImageFitMode map[string]bool    // fit to window flag

	// Local Bots, ACP Handoff, Multi-Tab & Hybrid Worker Orchestration state
	AgentOpenTabs          []string
	pendingOpenTabs        []string
	pendingActiveSessionID string
	pendingSplitSessionID  string
	pendingActiveModel     string
	pendingActiveAgentID   string
	AgentSplitSessionID    string
	AgentSplitFilePath     string
	AgentSplitWidth        float32
	AgentSplitInput        string
	SplitSessionIDs        []string          // Up to 3 extra split panes (4 total = 2x2 grid)
	SplitLayout            string            // "side" (1x2) | "three" (3-pane) | "grid" (2x2)
	SplitInputs            map[string]string // Independent composer draft per split pane session
	SplitFocusedSessionID  string            // Tracks focused pane outline
	Bots                   *agent.BotStore
	BotGroups              *agent.BotGroupStore
	BotsSectionCollapsed   bool
	BotsNavSection         string // "today" | "schedule" | "activity" | "group" | "bot"
	ActiveBotGroupID       string
	ActiveStandaloneBotID  string
	BotsDetailMode         string // "simple" | "detailed"
	BotsDraftText          string
	BotsInspectorOpen      bool
	BotsTaskRecordID       string
	ShowNewBotGroupModal   bool
	NewBotGroupName        string
	NewBotGroupLeadID      string
	NewBotGroupMemberIDs   map[string]bool
	ShowBotMemberPicker    bool
	ShowHandoffModal       bool
	HandoffSourceID        string
	HandoffTargetAgentID   string
	HandoffTargetAgentType string
	HandoffTargetModel     string
	HandoffPersonaID       string
	HandoffPersonaName     string
	HandoffPersonaPrompt   string
	HandoffConfigOpen      bool
	HandoffEditAgentID     string
	HandoffEditAgentType   string
	HandoffEditModel       string
	HandoffEditPrompt      string
	HandoffGoal            string
	HandoffNextSteps       string
	HandoffCreateWorktree  bool
	HandoffWorktreeBranch  string
	HandoffAutoStart       bool
	HandoffError           string
	ShowNewBotModal        bool
	NewBotTemplateID       string
	NewBotName             string
	NewBotRole             string
	NewBotPrompt           string
	NewBotLimitations      string
	NewBotIsOrchestrator   bool
	NewBotAgentID          string
	NewBotAgentType        string
	NewBotProvider         string
	NewBotModel            string
	NewBotEffort           string
	NewBotAvatar           string
	ShowBotAvatarModal     bool
	BotAvatarTargetID      string
	BotDrawerSubTab        string // "tasks", "approvals", "persona"
	BotPersonaEditID       string
	BotPersonaName         string
	BotPersonaRole         string
	BotPersonaPrompt       string
	BotPersonaLimitations  string
	BotPersonaWorkspace    string
	BotPersonaAgentID      string
	BotPersonaAgentType    string
	BotPersonaProvider     string
	BotPersonaModel        string
	BotPersonaEffort       string
	ShowBotResetConfirm    bool
	ShowBotTaskModal       bool
	SelectedBotTaskID      string
	SelectedBotTaskStepKey string
	ShowNewBotTaskModal    bool
	NewBotTaskBotID        string
	NewBotTaskTitle        string
	NewBotTaskPrompt       string
	NewBotTaskAgentID      string
	NewBotTaskAgentType    string
	NewBotTaskWorktree     bool
	NewBotTaskError        string
	ShowSpawnWorkerModal   bool
	WorkerNameInput        string
	WorkerTaskInput        string
	WorkerAgentID          string
	WorkerAgentType        string
	WorkerUseWorktree      bool
	WorkerError            string
	ImageBgStyle           map[string]string // "grid" (default), "dark", "light"
	SVGViewMode            map[string]string // "preview" (default) or "code"
	HTMLViewMode           map[string]string // "code" (default in Agent) or "player" (default in Studio)
	imageCache             map[string]*cachedImage

	// Render-path performance caches (avoid per-frame os.Stat / os.ReadDir / allocs)
	dirExistsCache    map[string]dirExistsEntry
	studioMediaScanAt time.Time
	studioMediaCache  []corestudio.MediaAsset
	mdOptsThemeKey    string

	// Right-drawer browser viewer tab (native web view) + pop-out window + subagent pane.
	BrowserWebView        *mygo.WebView
	BrowserPopoutWin      *mygo.Window
	BrowserPopoutWebView  *mygo.WebView
	BrowserURLInput       string
	BrowserURLCurrent     string
	BrowserZoom           float64
	BrowserViewportMode   string // "auto", "desktop", "mobile"
	BrowserAutoFollow     bool
	BrowserAgentActive    bool
	BrowserStatusState    string
	BrowserDiagOpen       bool
	BrowserDiagBusy       bool
	BrowserDiagErrorCount int
	BrowserDiagItems      []browserDiagItem
	BrowserPickBusy       bool

	// Forge-MCP agent sync cache (Settings -> MCP Servers).
	forgeMCPStatuses       []forgemcp.AgentMCPInstallStatus
	forgeMCPStatusesLoaded bool
	forgeMCPSyncBusy       bool
	forgeMCPSyncSummary    string

	// Right-drawer / Editor PDF viewer
	PDFWebView      *mygo.WebView
	PDFCurrentPath  string
	PDFFileSize     int64
	PDFFileSizePath string

	// Thread find bar (⌘F) state — ThreadFindBar parity.
	ShowThreadFind      bool
	ThreadFindQuery     string
	ThreadFindQueryAt   string
	ThreadFindSessionID string
	ThreadFindMsgCount  int
	ThreadFindMatches   []int
	ThreadFindIdx       int

	// Navigation history & ZCode inspector/card UI state.
	SessionHistory        []string
	SessionHistoryIdx     int
	navigatingHistory     bool
	ChangesCardCollapsed  map[int]bool
	ThinkingBlockExpanded map[string]bool
	ThinkingScrollStates  map[string]*ui.ScrollState
	RailProjectsScroll    *ui.ScrollState
	RailScrollToActive    bool
	InspectorCollapsed    bool

	ShowNewFileModal       bool
	NewFileName            string
	ShowNewFolderModal     bool
	NewFolderName          string
	ShowNewTaskModal       bool
	NewTaskTitle           string
	NewTaskWorkspacePath   string // preselected folder for group-level "+ New task"
	NewTaskAgentType       string // "acp" or "cli"
	NewTaskSearchQuery     string
	NewTaskFilterTab       string // "all", "acp", "cli"
	NewTaskSelectedKind    string // "acp", "cli"
	NewTaskSelectedAgentID string
	NewTaskSelectedName    string
	NewTaskSelectedExec    string
	NewTaskSelectedArgs    []string
	NewTaskUninstalledOpen bool
	NewTaskStep            string // "agent" or "workspace"
	SelectedAgentID        string
	SelectedAgentModel     string
	ShowTaskMenuModal      bool
	ShowRenameModal        bool
	RenameSessionTitle     string
	RenameSessionID        string
	RenameSessionIsCLI     bool
	ShowRenameFileModal    bool
	RenameFileOldPath      string
	RenameFilePath         string
	ShowBranchModal        bool
	BranchSearchQuery      string
	ShowModelPalette       bool
	ShowModelPopover       bool
	ModelSearchQuery       string
	SelectedHarnessID      string
	SelectedProviderTab    string

	// Per-session composer & agent switch UX state (isolated by session ID)
	SessionComposerExpanded map[string]bool
	SessionQueueCollapsed   map[string]bool
	SessionArmedSwitch      map[string]*armedSwitchState
	SessionBusySwitch       map[string]*armedSwitchState

	// Worktree-first launcher strip state
	LauncherWorktreeMode      LauncherWorktreeMode
	LauncherWorktrees         []internalgit.GitWorktreeInfo
	LauncherSelectedWorktree  string
	LauncherBranches          []string
	LauncherBaseBranch        string
	LauncherWorktreeRoot      string
	LauncherWorktreeFetchedAt time.Time

	// Workspace snapshots & thread notes modals
	ShowSnapshotsModal       bool
	WorkspaceSnapshots       []snapshots.Snapshot
	SnapshotDraftName        string
	SnapshotDraftDesc        string
	SnapshotConfirmDeleteID  string
	SnapshotConfirmRestoreID string
	SnapshotError            string
	ShowThreadNotesModal     bool
	NoteDraftTitle           string
	NoteDraftBody            string
	NoteDraftColor           string
	NoteDraftPinned          bool
	NoteSearchQuery          string
	NoteComposerOpen         bool
	NoteExpandedID           string
	NoteDetailMode           string // "edit" | "preview" | "split"
	NoteEditTitle            string
	NoteEditBody             string
	NoteEditColor            string
	NoteEditPinned           bool
	NoteCopiedID             string
	ShowCustomCommandsModal  bool
	CustomCmdDraftName       string
	CustomCmdDraftDesc       string
	CustomCmdDraftPrompt     string
	CustomCmdEditIdx         int

	// Composer context, compare mode, diff chip, zoom & background notify
	CompareModeEnabled    bool
	CompareModelB         string
	ExpandedCostMsgID     int
	ChatDiffCache         chatDiffStatCache
	UIScale               float32
	WindowFocused         bool
	LastAttentionNotifyAt time.Time

	// Left sidebar, Right drawer & Workspace enhancements
	ProjectColors            map[string]string
	ArchivedProjects         map[string]bool
	ProjectProfiles          map[string]string
	PinnedDrawerTabs         map[int]bool
	TimelineFilter           string
	ShowShortcutsModal       bool
	ShortcutsSearchQuery     string
	ShowWorktreeManagerModal bool
	WorktreeManagerError     string
	ChangesSeenFileCount     int
	ElicitationAnswers       map[string]string
	SettingsSearchQuery      string
	ReviewFileIdx            int
	ShowQuickFixModal        bool
	ProjectMemories          []ProjectMemoryItem
	ProjectMemoryLoaded      bool
	ProjectMemoryRoot        string
	ProjectMemoryDraft       string
	ShowMCPPlaygroundModal   bool
	MCPPlaygroundServer      string
	MCPPlaygroundTool        string
	MCPPlaygroundArgs        string
	MCPPlaygroundOutput      string
	KeybindingOverrides      map[string]string
	KeybindingEditingAction  string
	KeybindingDraftKeys      string
	KeybindingConflictMsg    string

	// Opt-in live UI automation driver
	Driver                      *UIDriver
	isFetchingAntigravityModels bool
	agyModelsFetched            bool
	lastAgyModelsFetchAttempt   time.Time
	CollapsedProjectGroups      map[string]bool
	ExpandedProjectGroups       map[string]bool
	SidebarGroupVisibleLimit    map[string]int
	ExpandedFileTreeFolders     map[string]bool
	ExplorerLoadingDirs         map[string]bool
	SelectedExplorerNode        *FileTreeNode
	RemoteTransfers             []RemoteTransferItem
	remoteTransfersMu           sync.Mutex

	// Automations tab state
	SelectedAutomationID      string
	AutomationEditing         bool
	AutomationDraft           automations.Automation
	AutomationDraftUndo       []automations.Automation
	AutomationDraftRedo       []automations.Automation
	AutomationSelectedStepIdx int
	AutomationSelectedRunID   string
	AutomationSecrets         *automations.SecretsStore
	AutomationSecretModalOpen bool
	AutomationSecretKey       string
	AutomationSecretVal       string
	AutomationSnoozed         map[string]time.Time
	AutomationDismissed       map[string]bool

	// Multi-Account Settings & Switcher state
	AccountAddOpen                bool
	AccountAddProvider            string
	AccountAddName                string
	AccountAddMethod              string
	AccountAddBaseURL             string
	AccountAddAPIKey              string
	AccountEditCredsOpen          bool
	AccountEditCredsID            string
	AccountEditCredsName          string
	AccountEditCredsBaseURL       string
	AccountEditCredsAPIKey        string
	AccountQuotaCheckingID        string
	AccountRenameOpen             bool
	AccountRenameID               string
	AccountRenameName             string
	AccountAutoSwitchWarnProvider string
	SessionFinderOpen             bool
	SessionFinderQuery            string
	SessionFinderScope            string
	SessionFinderSelectedIdx      int
	RailHoverProject              string
	RailHoverY                    float32
	railTileHovered               bool
	ShowMusicModal                bool
	explorerTreeRoot              string
	explorerTreeVersion           uint64
	explorerTreeQuery             string
	explorerTreeCached            []*FileTreeNode
	ProjectFilter                 string // "all" or a project name (sidebar "All projects" menu)
	TaskSortBy                    string // "updated" (default) or "created" (sidebar sort menu)
	// ProjectOrder holds the sidebar's custom project-group display order
	// (project names, earliest first, most-recently-moved last). Names not
	// listed keep the implicit alphabetical order after the ordered ones;
	// "General" is always pinned first and never stored here. Persisted via
	// ui prefs ("project_order").
	ProjectOrder                  []string
	ProjectIcons                  map[string]ProjectIconConfig
	CustomProjects                []CustomProject
	ShowProjectIconModal          bool
	ProjectIconTarget             string
	ShowCustomProjectModal        bool
	CustomProjectEditOriginalName string
	CustomProjectNameInput        string
	CustomProjectFoldersInput     []string
	CustomProjectError            string
	RecentWorkspaces              []string // most-recent-first history of opened folders
	OpenWorkspaces                []string // active workspaces open in this window ("This Window" group)
	ShowProjectSwitcherModal      bool
	ProjectSwitcherTarget         string // "" = current mode, "editor" = independent Editor/Git workspace, "agent" = Agent workspace
	ProjectSwitcherQuery          string
	projectSwitcherSelected       int
	ShowSSHModal                  bool
	ShowSSHQuickMenu              bool
	SSHLabel                      string
	SSHHost                       string
	SSHPort                       int
	SSHPortText                   string
	SSHUser                       string
	SSHAuthType                   string // "key_file", "password", "agent"
	SSHKeyPath                    string
	SSHUploadStatus               string
	ShowRemoteUploadModal         bool
	RemoteUploadTargetDir         string
	RemoteUploadQueue             []RemoteUploadItem
	RemoteUploadIsUploading       bool
	uploadQueueMu                 sync.Mutex // guards RemoteUploadQueue across dialog/upload goroutines
	sshConnectGen                 int        // SSH connect generation: cancel abandons in-flight results
	sshSFTPBusyID                 string     // saved host currently running the connect-then-SFTP chain

	// External Open Target in header split button ("terminal" | "finder" | "zed")
	ExternalOpenTarget string

	// Editor In-Pane Shell
	EditorShellInPane    bool
	EditorShellPaneWidth float32

	// SSH Host Search in SSH modal
	SSHHostSearch string

	// Follow Agent: auto-jump the editor to files the agent edits.
	FollowAgent       bool
	FollowAgentPaused bool // Auto-paused when user edits/scrolls manually

	// ForgeADE v2 UI state
	ShowSessionHistoryFlyout     bool
	SessionHistoryQuery          string
	ShowQuotaPopover             bool
	ShowSSHPopover               bool
	ShowApprovalQueueModal       bool
	ShowTaskInspectModal         bool
	TaskInspectSessionID         string
	TaskInspectSelectedIdx       int
	SideToolsPinned              bool // false = overlay drawer (0px layout shift), true = pinned split
	ProposedFixExpanded          bool
	diagStderrExpanded           map[string]bool
	TilingMgr                    *TilingPaneManager
	EditorSidebarTab             string // "files" | "git" | "symbols" | "search"
	BotsLeftSidebarHidden        bool   // Auto-collapsed in Detailed Swarm view on <1720px viewports
	RailPinnedProjects           []string
	RailHiddenProjects           []string
	RailHoverAt                  time.Time
	GitHistoryWidth              float32
	SidebarSearchOpen            bool
	ShowProjectSearch            bool
	SSHKeyPassphrase             string
	SSHPassword                  string
	SSHRemotePath                string
	SSHIsConnecting              bool
	SSHErrorMsg                  string
	SSHSavedConfigs              []remotefs.SSHConfig
	SSHSelectedConfigID          string
	SSHIsChangingDir             bool
	SSHNewDirPath                string
	ShowUsageModal               bool
	settingsSearchFocusRequested bool
	QuotaData                    map[string]interface{}
	QuotaFetching                bool
	quotaFetchGen                uint64
	ShowRemoteModal              bool
	RemoteLoading                bool
	RemoteError                  string
	RemotePairingURL             string
	RemotePairingRole            string
	RemotePairingQRURL           string
	RemotePairingQRImg           ui.ImageSource
	RemoteStatusCache            engine.RemoteStatus
	ShowRulesModal               bool
	SelectedRulePath             string
	RuleEditorContent            string
	ruleLoadedContent            string // disk baseline for the selected rule (dirty checks)
	RuleFilesRoot                string
	RuleFilesCache               map[string]StandardRuleFile
	BoardSearchQuery             string
	BoardViewMode                string // "" = board, "list"
	ShowBoardTaskModal           bool
	BoardTaskStatus              string
	BoardTaskTitle               string
	AgentViewMode                string // AgentViewChat / AgentViewBoard / AgentViewGit / AgentViewAutomations / AgentViewOrchestrator
	OrchestratorBSP              *BSPTree
	OrchestratorCoordWidth       float32
	OrchestratorSplitWidth       float32
	OrchestratorCoordInput       string
	OrchestratorWorkerInputs     map[string]string
	OrchestratorDispatchName     string
	OrchestratorDispatchPersona  string
	OrchestratorDispatchWs       string
	OrchestratorDispatchTask     string
	OrchestratorDispatchWorktree bool
	OrchestratorAutoCollapseDone bool
	OrchestratorDismissedIDs     map[string]bool
	OrchestratorMaximizedID      string
	OrchestratorHighlightedID    string
	OrchestratorPromptOpen       map[string]bool
	OrchestratorRawJSONOpen      map[string]bool
	OrchestratorDoneAt           map[string]time.Time
	OrchestratorManualPinned     map[string]bool
	IsGitClientOpen              bool // Full Git Client surface in Editor Mode
	GitRemoteURL                 string
	gitRemoteRoot                string
	gitRemoteLoading             bool
	ShowNewBoardTaskModal        bool
	NewBoardTaskTitle            string
	NewBoardTaskDesc             string
	NewBoardTaskPriority         string
	NewBoardTaskStatus           string

	// Terminal Snippets & Command History
	Snippets                     *terminal.SnippetManager
	ShowTerminalSnippetsModal    bool
	TerminalSnippetTab           string // "snippets" | "history"
	TerminalSnippetSearch        string
	TerminalSnippetCategory      string
	TerminalSnippetDraftTitle    string
	TerminalSnippetDraftCmd      string
	TerminalSnippetDraftCat      string
	TerminalSnippetDraftDesc     string
	TerminalSnippetEditID        string
	TerminalSnippetFormOpen      bool
	TerminalSnippetTargetSession string
	TerminalSnippetTargetState   *terminal.TerminalState

	// Terminal active-focus badge state, visible URL cache & centered URL modal
	termFocusWasFocused  map[*terminal.TerminalState]bool
	termURLCache         map[*terminal.TerminalState]termURLCacheEntry
	ShowTerminalURLModal bool
	TerminalURLModalURLs []string

	// Timeline vs Project view in sidebar
	SidebarListView string // "project" (default) or "timeline"

	// Subagent chat pane & selection in right drawer
	SelectedSubagentID string
	SubagentChatInput  string

	// Peek Definition modal
	ShowPeekModal bool
	PeekSymbol    string
	PeekResults   []editor.PeekMatch

	// Rename Symbol modal
	ShowRenameSymbolModal bool
	RenameSymbolTarget    string
	RenameSymbolNewName   string

	// JSON Payload Inspector modal
	ShowJSONModal    bool
	JSONModalTitle   string
	JSONModalContent string

	// Plans & Progress Modal
	ShowPlanModal bool

	// Coding Pet (nsgo-pet integration)
	ShowPet               bool
	Pet                   *PetController
	PetWindow             *PetWindow
	lastEditorActivitySig string

	// Transcript snapshot cache: re-clone only when TranscriptVersion changes
	// (avoids per-frame deep copies while streaming).
	transcriptSnapVer  int
	transcriptSnapMsgs []*agent.ChatMessage
	transcriptSnapSID  string
	transcriptSnapTurn string

	// Deck & Presentation tab
	DeckActiveSlide  int
	DeckSlideCount   int
	DeckIsPlaying    bool
	DeckWebView      *mygo.WebView
	DeckCurrentPath  string
	DeckMode         string
	DeckFiles        []string
	DeckFilesScanned bool

	closeCh                chan struct{}
	closeOnce              sync.Once
	tickerDone             chan struct{}
	lastGitPollAt          time.Time // ticker goroutine only: streaming git numstat poll
	lastPrefsAt            time.Time
	lastPrefsSnap          string
	prefsDirty             atomic.Bool // render detected a pref change; ticker persists it
	prefsSaving            atomic.Bool // a SaveUIPrefs write is in flight
	lastAutoSaveAt         time.Time
	lastQuotaPollUnix      atomic.Int64 // unix seconds of last quota fetch (startup + 5m gentle poll)
	lastStreamInvalidateNs atomic.Int64 // CR-PERF-01: 60 FPS throttle for streaming invalidations
	streamTrailingQueued   atomic.Bool
	shellWarned            atomic.Bool // DefaultShell LookPath failure toasted once (ticker goroutine writes, View may read)

	localLLMOnlineFlag bool      // last probe result for Ollama / LM Studio
	localLLMCheckedAt  time.Time // when localLLMOnlineFlag was last refreshed

	// Cached window background image state (avoids per-frame os.Stat syscalls).
	bgImagePath           string
	bgImageCheckedAt      time.Time
	bgImageCached         *cachedImage
	bgBlurredFallbackPath string
	bgBlurredFallbackSrc  ui.ImageSource

	sidebarGroupsCache    []*sidebarProjectGroup
	sidebarGroupsCacheSig uint64
	sidebarGroupsCached   bool

	// pendingToasts queues toasts raised from background goroutines; Context.AddToast
	// silently drops calls made outside a frame, so View drains the queue in-frame.
	toastMu       sync.Mutex
	pendingToasts []ui.Toast
}

// queueToast records a toast from any goroutine and requests a frame so View
// can show it. Never call Context.AddToast directly from a goroutine.
func (a *AppUI) queueToast(t ui.Toast) {
	a.toastMu.Lock()
	a.pendingToasts = append(a.pendingToasts, t)
	a.toastMu.Unlock()
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// drainToasts flushes queued goroutine toasts into the frame context.
// Call once at the top of View.
func (a *AppUI) drainToasts(c *ui.Context) {
	a.toastMu.Lock()
	if len(a.pendingToasts) == 0 {
		a.toastMu.Unlock()
		return
	}
	pending := a.pendingToasts
	a.pendingToasts = nil
	a.toastMu.Unlock()
	for _, t := range pending {
		c.AddToast(t)
	}
}

// runOnUI runs fn on the UI/main thread and triggers a frame. Headless runs
// (tests) have no window, so fn executes inline there.
func (a *AppUI) runOnUI(fn func()) {
	if a.Window != nil {
		a.Window.Update(func() {
			defer recoverFrame("runOnUI")
			fn()
		})
	} else {
		defer recoverFrame("runOnUI-headless")
		fn()
	}
}

// recoverFrame converts a panicking frame callback into a logged error
// instead of killing the whole process. A panic mid-frame leaves the tree
// inconsistent, so the next frame rebuilds from scratch — degraded but
// alive beats dead.
func recoverFrame(where string) {
	if r := recover(); r != nil {
		log.Printf("[forge-ade] recovered panic in %s: %v\n%s", where, r, debug.Stack())
	}
}

// invalidateUI requests a redraw; safe from any goroutine and from headless
// runs (no window).
func (a *AppUI) invalidateUI() {
	if a != nil && a.Window != nil {
		a.Window.Invalidate()
	}
}

// invalidateStreamingUI throttles high-frequency streaming repaints to ~60 FPS
// (16ms) with a trailing flush so the final chunk is never delayed (CR-PERF-01).
func (a *AppUI) invalidateStreamingUI() {
	if a == nil || a.Window == nil {
		return
	}
	const minIntervalNs = int64(16 * time.Millisecond)
	now := time.Now().UnixNano()
	prev := a.lastStreamInvalidateNs.Load()
	if now-prev >= minIntervalNs && a.lastStreamInvalidateNs.CompareAndSwap(prev, now) {
		a.Window.Invalidate()
		return
	}
	if a.streamTrailingQueued.CompareAndSwap(false, true) {
		time.AfterFunc(16*time.Millisecond, func() {
			a.streamTrailingQueued.Store(false)
			a.lastStreamInvalidateNs.Store(time.Now().UnixNano())
			if a.Window != nil {
				a.Window.Invalidate()
			}
		})
	}
}

// NewAppUI constructs the complete AppUI state tree.
// trackTurnStart remembers when a session's current turn began so usage
// records can carry turn duration (TPS stats).
func (a *AppUI) trackTurnStart(nativeID string) {
	a.turnStartMu.Lock()
	defer a.turnStartMu.Unlock()
	if a.turnStarts == nil {
		a.turnStarts = make(map[string]time.Time)
	}
	a.turnStarts[nativeID] = time.Now()
	// A new turn starts a new step timeline: drop the previous mark so the
	// first step is measured from this turn start, not from the last step of
	// the previous turn (which could be long ago and would fake a slow TPS).
	delete(a.lastUsageAt, nativeID)
}

// consumeUsageStep returns how long the reasoning step that just finished took,
// and advances the per-session step mark. The agent emits one usage event per
// step, so TPS is output tokens over the interval between two events; the first
// step of a turn measures from the recorded turn start.
func (a *AppUI) consumeUsageStep(nativeID, internalID string) int64 {
	a.turnStartMu.Lock()
	defer a.turnStartMu.Unlock()
	if a.lastUsageAt == nil {
		a.lastUsageAt = make(map[string]time.Time)
	}
	key := nativeID
	if key == "" {
		key = internalID
	}
	if key == "" {
		return 0
	}
	now := time.Now()
	var durMs int64
	if prev, ok := a.lastUsageAt[key]; ok {
		durMs = int64(now.Sub(prev) / time.Millisecond)
	} else if start, ok := a.turnStarts[key]; ok {
		durMs = int64(now.Sub(start) / time.Millisecond)
	}
	a.lastUsageAt[key] = now
	return durMs
}

// turnStartTime returns the tracked start time of a session's current turn.
func (a *AppUI) turnStartTime(nativeID string) (time.Time, bool) {
	a.turnStartMu.Lock()
	defer a.turnStartMu.Unlock()
	t, ok := a.turnStarts[nativeID]
	return t, ok
}

func NewAppUI(engine *engine.Engine, rootDir string) *AppUI {
	// Always launch in Agent Mode on the New Task view; if opened with no
	// workspace folder, the terminal defaults to the user's home directory.
	terminalDir := rootDir
	if rootDir == "" {
		home, _ := os.UserHomeDir()
		terminalDir = home
	}

	studioRoot := studioForgeRoot()
	if studioRoot == "" {
		studioRoot = rootDir
	}
	appUI := &AppUI{
		Engine:                         engine,
		Workspace:                      workspace.NewWorkspaceStateLazy(rootDir),
		Editor:                         editor.NewEditorManager(),
		Terminal:                       terminal.NewTerminalStateDeferred(terminalDir),
		WorkspaceTerminals:             make(map[string]*terminal.TerminalState),
		EditorBottomTerminal:           terminal.NewTerminalStateDeferred(terminalDir),
		EditorBottomWorkspaceTerminals: make(map[string]*terminal.TerminalState),
		AgentTerminal:                  terminal.NewTerminalStateDeferred(terminalDir),
		AgentWorkspaceTerminals:        make(map[string]*terminal.TerminalState),
		RemoteTerminal:                 terminal.NewTerminalStateDeferred(""),
		WorkspaceEditorSnapshots:       make(map[string]*editor.WorkspaceEditorSnapshot),
		ThemeMgr:                       theme.NewThemeManager(),
		Studio:                         studio.NewStudioManager(studioRoot),
		StudioWorkspacePath:            studioRoot,
		StudioViewMode:                 "canvas",
		StudioActiveTab:                "assets",
		StudioLeftChatWidth:            420,
		studioAssetVer:                 make(map[string]int),
		StudioPositivePrompt:           "Cyberpunk neon city street at dusk, cinematic volumetric fog, raytraced reflections, 8k octane render",
		StudioNegativePrompt:           "blurry, low quality, artifacts, watermark",
		StudioModel:                    "flux-1-schnell",
		StudioSampler:                  "Euler a",
		StudioSteps:                    25,
		StudioCFGScale:                 7.5,
		StudioSeed:                     4928172,
		StudioAspectRatio:              "16:9",
		Mode:                           ModeAgent,
		activeDrawerMode:               ModeAgent,
		AgentWorkspacePath:             rootDir,
		EditorWorkspacePath:            rootDir,
		ActiveTaskKind:                 "agent",
		AgentViewMode:                  AgentViewChat,
		OrchestratorAutoCollapseDone:   true,
		RecentWorkspaces:               loadRecentWorkspacesForEngine(engine),
		ShowLeftSidebar:                false,
		BotsSectionCollapsed:           true,
		LeftSidebarWidth:               LeftSidebarDefault,
		RightDrawerWidth:               RightDrawerDefault,
		BottomTerminalHeight:           240,
		ShowBottomTerminal:             false,
		ShowAgentBottomTerminal:        false,
		ShowRightDrawer:                false,
		RightDrawerTab:                 RightTabLauncher,
		BrowserViewportMode:            "auto",
		BrowserAutoFollow:              true,
		BrowserZoom:                    1.0,
		agentDrawerState:               ModeDrawerState{Tab: RightTabLauncher, LeftSidebar: true},
		editorDrawerState:              ModeDrawerState{Tab: RightTabLauncher, LeftSidebar: true},
		studioDrawerState:              ModeDrawerState{Tab: RightTabArtifacts, LeftSidebar: false},
		ExternalOpenTarget:             "terminal",
		EditorShellPaneWidth:           380,
		EditorActivity:                 ActivityExplorer,
		NewTaskAgentType:               "acp",
		NewTaskFilterTab:               "all",
		NewTaskStep:                    "agent",
		SelectedAgentID:                "agent-agy",
		SelectedAgentModel:             "gemini-4-hydrogen-high",
		SelectedHarnessID:              "agent-agy",
		SelectedProviderTab:            "all",
		CollapsedProjectGroups:         make(map[string]bool),
		ExpandedProjectGroups:          make(map[string]bool),
		SidebarGroupVisibleLimit:       make(map[string]int),
		ProjectFilter:                  "all",
		TaskSortBy:                     "updated",
		ExpandedFileTreeFolders:        make(map[string]bool),
		ExplorerLoadingDirs:            make(map[string]bool),
		SSHPort:                        22,
		SSHPortText:                    "22",
		SSHAuthType:                    "key_file",
		SSHKeyPath:                     "~/.ssh/id_ed25519",
		SSHRemotePath:                  "/var/www",
		SSHSavedConfigs:                make([]remotefs.SSHConfig, 0),
		SideChatModel:                  "Claude 3.7 Sonnet",
		SideChatMode:                   "full",
		SideChatMessages:               make([]*agent.ChatMessage, 0),
		SideChatSessions:               make(map[string]*SideChatSession),
		QuestionDrafts:                 make(map[string]*string),
		InlineAI:                       editor.NewInlineAI(),
		FileSearchMode:                 "files",
		SideFileDiffMode:               make(map[string]bool),
		ImageZoom:                      make(map[string]float32),
		Bots:                           agent.NewBotStore(""),
		BotGroups:                      agent.NewBotGroupStore(""),
		BotsNavSection:                 "group",
		BotsDetailMode:                 "simple",
		BotsInspectorOpen:              false,
		ImageFitMode:                   make(map[string]bool),
		ImageBgStyle:                   make(map[string]string),
		SVGViewMode:                    make(map[string]string),
		HTMLViewMode:                   make(map[string]string),
		imageCache:                     make(map[string]*cachedImage),
		SidebarListView:                "project",
		DeckSlideCount:                 1,
		Snippets:                       terminal.NewSnippetManager(engine.DataDir),
		ShowPet:                        true,
		Pet:                            NewPetController("nsgo-chan"),
		closeCh:                        make(chan struct{}),
		tickerDone:                     make(chan struct{}),
	}

	appUI.Editor.WorkspaceDir = rootDir
	if appUI.Studio != nil {
		appUI.Studio.SetOnChanged(func() {
			if appUI.Window != nil {
				appUI.Window.Invalidate()
			}
		})
	}
	normInitial := normalizeWorkspaceKey(rootDir)
	appUI.WorkspaceTerminals[normInitial] = appUI.Terminal
	appUI.EditorBottomWorkspaceTerminals[normInitial] = appUI.EditorBottomTerminal
	appUI.AgentWorkspaceTerminals[normInitial] = appUI.AgentTerminal
	appUI.Editor.OnDefinitionRequested = func(symbol string, matches []editor.PeekMatch) {
		appUI.runOnUI(func() {
			appUI.applyPeekMatches("Go to Definition", "No definition found for ", symbol, matches)
			appUI.invalidateUI()
		})
	}
	appUI.Editor.OnRunUI = appUI.runOnUI
	if appUI.Editor.LSP != nil {
		appUI.Editor.LSP.OnDiagnostics = func(path string, diags []lsp.Diagnostic) {
			appUI.runOnUI(func() {
				doc := appUI.Editor.GetDoc(path)
				if doc == nil || doc.Editor == nil || doc.Editor.Buffer == nil {
					return
				}
				buf := doc.Editor.Buffer
				out := make([]mygoeditor.Diagnostic, 0, len(diags))
				for _, d := range diags {
					start := buf.Offset(mygoeditor.Pos{Line: max(0, d.Range.Start.Line), Col: max(0, d.Range.Start.Character)})
					end := buf.Offset(mygoeditor.Pos{Line: max(0, d.Range.End.Line), Col: max(0, d.Range.End.Character)})
					if end <= start && start < buf.Len() {
						end = start + 1
					}
					sev := mygoeditor.SeverityError
					switch d.Severity {
					case lsp.SeverityWarning:
						sev = mygoeditor.SeverityWarning
					case lsp.SeverityInformation:
						sev = mygoeditor.SeverityInfo
					case lsp.SeverityHint:
						sev = mygoeditor.SeverityHint
					}
					out = append(out, mygoeditor.Diagnostic{
						Start:    start,
						End:      end,
						Severity: sev,
						Message:  d.Message,
						Source:   d.Source,
					})
				}
				doc.Editor.SetDiagnostics(buf.Version(), out)
				appUI.invalidateUI()
			})
		}
	}
	appUI.Editor.OnDiagnosticsReady = func(path string, version uint64, diags []mygoeditor.Diagnostic) {
		appUI.runOnUI(func() {
			if doc := appUI.Editor.GetDoc(path); doc != nil && doc.Editor != nil {
				doc.Editor.SetDiagnostics(version, diags)
				appUI.invalidateUI()
			}
		})
	}

	// Data-loss contracts: never discard a dirty buffer, clobber a file that
	// changed on disk, or run a workspace-wide replace without an explicit
	// confirmation. Callbacks may fire off the UI thread (auto-save ticker,
	// search goroutines), so all state hops through runOnUI.
	appUI.Editor.ConfirmBeforeDiscard = true
	appUI.Editor.OnConfirmDiscard = func(paths []string, decide func(discard bool)) {
		appUI.runOnUI(func() {
			appUI.EditorPendingDiscard = paths
			appUI.invalidateUI()
		})
	}
	appUI.Editor.OnConfirmOverwrite = func(path string, decide func(proceed bool)) {
		appUI.runOnUI(func() {
			appUI.EditorPendingOverwrite = path
			appUI.invalidateUI()
		})
	}
	appUI.Editor.OnConfirmReplace = func(matchCount int, decide func(proceed bool)) {
		appUI.runOnUI(func() {
			appUI.EditorPendingReplaceN = matchCount
			appUI.editorReplaceDecide = decide
			appUI.invalidateUI()
		})
	}
	appUI.Editor.OnSaveError = func(path string, err error) {
		appUI.queueToast(ui.Toast{
			Title:       "Save Failed",
			Description: fmt.Sprintf("%s: %v", filepath.Base(path), err),
			Type:        "error",
		})
	}
	appUI.Editor.OnTabClosed = func(path string) {
		appUI.runOnUI(func() {
			if path != "" && path == appUI.PDFCurrentPath {
				appUI.closePdfViewer()
			}
			if path != "" && path == appUI.DeckCurrentPath {
				appUI.closeDeckViewer()
			}
			appUI.invalidateUI()
		})
	}
	appUI.Editor.OnStateChanged = func() {
		appUI.invalidateUI()
	}

	appUI.loadUIPrefs()

	appUI.Agent = agent.NewAgentStateLazy(engine, rootDir, func() {
		appUI.invalidateStreamingUI()
	})
	appUI.Agent.Theme = appUI.ThemeMgr
	appUI.Agent.Bots = appUI.Bots
	appUI.Agent.SafetyWhitelistForWorkspace = func(ws string) []string {
		if appUI.Settings == nil {
			return nil
		}
		return appUI.Settings.GetSafetyWhitelist(ws)
	}
	appUI.Agent.ReconcileBotSessions(appUI.Bots)
	if appUI.Engine != nil {
		appUI.Engine.RegisterInternalSwarmTools(appUI.Agent.NewSwarmBridge(appUI.Bots))
	}
	if appUI.Engine != nil && appUI.Engine.Bus != nil {
		appUI.Agent.OnRemoteEvent = func(evType events.EventType, data map[string]any) {
			appUI.Engine.Bus.Publish(events.Event{
				Type: evType,
				Data: data,
			})
		}
	}
	appUI.installRemoteSessionHooks()
	appUI.Agent.PromptContextDecorator = func(sessionID, prompt string) string {
		if appUI.Mode == ModeStudio {
			switch detectStudioIntent(prompt) {
			case IntentMotion:
				appUI.studioEnsureProjectForType(corestudio.ArtifactTypeMotion)
			case IntentSlides:
				appUI.studioEnsureProjectForType(corestudio.ArtifactTypeSlides)
			case Intent3D:
				appUI.studioEnsureProjectForType(corestudio.ArtifactTypeCodeJS)
			case IntentImage:
				appUI.studioEnsureProjectForType(corestudio.ArtifactTypeImage)
			case IntentVideo:
				appUI.studioEnsureProjectForType(corestudio.ArtifactTypeVideo)
			}
			return appUI.decorateStudioPrompt(sessionID, prompt)
		}
		if sess := appUI.Agent.FindSession(sessionID); sess != nil && sess.BotID != "" && sess.ParentSessionID == "" && appUI.Agent.Bots != nil {
			if bot := appUI.Agent.Bots.Get(sess.BotID); bot != nil {
				if instr := strings.TrimSpace(bot.FormatPersonaInstructions()); instr != "" && !strings.HasPrefix(prompt, instr) {
					return instr + "\n\n---\n\n" + prompt
				}
			}
		}
		return prompt
	}

	appUI.ACPMgr = agent.NewACPManagerLazy(engine, func() {
		appUI.invalidateStreamingUI()
	})
	appUI.Agent.ACPMgr = appUI.ACPMgr

	// Bus events carry the RakitKode manager UUID for internal sessions; map
	// them to the native session IDs the UI state is keyed on.
	appUI.ACPMgr.OnTokenChunk = func(sessionID, text string) {
		appUI.Agent.HandleTokenChunk(appUI.Agent.MapInternalSession(sessionID), text)
	}
	appUI.ACPMgr.OnThoughtChunk = func(sessionID, text string) {
		appUI.Agent.HandleThoughtChunk(appUI.Agent.MapInternalSession(sessionID), text)
	}
	appUI.ACPMgr.OnToolEvent = func(ev agent.ToolEvent) {
		ev.SessionID = appUI.Agent.MapInternalSession(ev.SessionID)
		appUI.Agent.HandleToolEvent(ev)
		// Studio Mode live import: as soon as the agent finishes writing a
		// file, offer it to the active studio project (debounced) — the
		// viewer updates mid-turn instead of waiting for turn end.
		name := strings.ToLower(ev.Name)
		if appUI.Mode == ModeStudio && ev.Status == "completed" &&
			(strings.Contains(name, "write") || strings.Contains(name, "edit") ||
				strings.Contains(name, "create") || strings.Contains(name, "apply")) {
			appUI.runOnUI(func() {
				if time.Since(appUI.studioLastImportAt) < 800*time.Millisecond {
					return
				}
				appUI.studioLastImportAt = time.Now()
				appUI.studioImportAgentArtifacts(ev.SessionID)
				if appUI.Window != nil {
					appUI.Window.Invalidate()
				}
			})
		}
	}
	appUI.ACPMgr.OnTurnStart = func(sessionID, prompt string) {
		nativeID := appUI.Agent.MapInternalSession(sessionID)
		// Record under both ids: usage payloads are not guaranteed to carry
		// the same identifier that turn_start used.
		appUI.trackTurnStart(sessionID)
		if nativeID != "" {
			appUI.trackTurnStart(nativeID)
		}
		appUI.Agent.HandleTurnStart(nativeID, prompt)
	}
	appUI.ACPMgr.OnAsk = func(req *agent.PermissionRequest) {
		req.SessionID = appUI.Agent.MapInternalSession(req.SessionID)
		appUI.Agent.HandleAsk(req)
	}
	appUI.ACPMgr.OnQuestions = func(sessionID string, questions []agent.AgentQuestion) {
		nativeID := appUI.Agent.MapInternalSession(sessionID)
		if nativeID == "" {
			// The ask may come from a skill sub-agent without a native session
			// mapping — surface the card on the active session so the user
			// still sees the questions and can answer them.
			nativeID = appUI.Agent.ActiveSessionID
		}
		if nativeID != "" {
			appUI.Agent.HandleQuestions(nativeID, questions)
		} else {
			log.Printf("[acp] ask questions dropped: no session for %q", sessionID)
		}
	}
	appUI.ACPMgr.OnUsage = func(sessionID string, u agent.UsageInfo) {
		nativeID := appUI.Agent.MapInternalSession(sessionID)
		appUI.Agent.HandleUsage(nativeID, u)
		if appUI.UsageMgr != nil {
			title := ""
			model := u.Model
			prov := u.Provider
			if sess := appUI.Agent.FindSession(nativeID); sess != nil {
				title = sess.Title
				if strings.TrimSpace(model) == "" && strings.TrimSpace(sess.Model) != "" {
					model = sess.Model
				}
				if strings.TrimSpace(prov) == "" && strings.TrimSpace(sess.Provider) != "" {
					prov = sess.Provider
				}
			}
			inTok, outTok, cacheTok, totTok := u.InputTokens, u.OutputTokens, u.CachedTokens, u.TotalTokens
			if u.StepInputTokens > 0 || u.StepOutputTokens > 0 || u.StepTotalTokens > 0 {
				inTok, outTok, cacheTok, totTok = u.StepInputTokens, u.StepOutputTokens, u.StepCachedTokens, u.StepTotalTokens
			}
			// One usage event is emitted per reasoning step, not per turn, so the
			// duration must be the interval between consecutive step events.
			// Measuring from the turn start made every entry inherit a growing
			// turn-wide average, which is why TPS never read as expected.
			durMs := appUI.consumeUsageStep(nativeID, sessionID)
			appUI.UsageMgr.RecordTurn(nativeID, title, model, prov, inTok, outTok, cacheTok, totTok, u.CostUSD, durMs)
		}
	}
	appUI.ACPMgr.OnCommands = func(sessionID string, commands []string) {
		appUI.Agent.HandleCommands(appUI.Agent.MapInternalSession(sessionID), commands)
	}
	appUI.ACPMgr.OnScheduleUpdate = func(ev agent.ScheduleUpdateEvent) {
		ev.SessionID = appUI.Agent.MapInternalSession(ev.SessionID)
		appUI.Agent.HandleScheduleUpdate(ev)
		appUI.invalidateStreamingUI()
	}

	appUI.ACPMgr.OnTurnDone = func(sessionID string, info agent.TurnEndInfo) {
		// Finalizes the message, maps the status, records turn changes, and
		// returns the next queued steer prompt to run in its originating session.
		// Agent state is lock-guarded, but every UI mutation (Mode, Editor,
		// FollowAgent) below MUST run on the main thread: this handler executes
		// on the ACPManager event-consumer goroutine (P1-2).
		nativeID := appUI.Agent.MapInternalSession(sessionID)

		if next := appUI.Agent.HandleTurnDone(nativeID, info); next != "" {
			go appUI.Agent.TriggerTurnForSession(nativeID, next)
		}
		// Studio Mode: import the files the agent wrote this turn as a new
		// project version so the viewer shows the real artifact instead of
		// the seeded placeholder.
		if appUI.Mode == ModeStudio {
			appUI.runOnUI(func() {
				appUI.studioImportAgentArtifacts(nativeID)
				if appUI.Window != nil {
					appUI.Window.Invalidate()
				}
			})
		}
		// Follow Agent: jump the editor to the file the turn edited
		// (layoutStore.isFollowAgentMode parity).
		appUI.runOnUI(func() {
			if !appUI.FollowAgent || appUI.FollowAgentPaused {
				return
			}
			if changed, ok := appUI.Agent.LastTurnChangedFile(nativeID); ok {
				full := appUI.Workspace.ResolveFullPath(changed)
				if _, err := appUI.Editor.OpenFile(full, changed); err == nil {
					appUI.Mode = ModeEditor
				}
				if appUI.Window != nil {
					appUI.Window.Invalidate()
				}
			}
		})
	}

	appUI.CLIMgr = agent.NewAgentCLIManagerLazy(rootDir, func() {
		if appUI.Window != nil {
			appUI.Window.Invalidate()
		}
	})

	appUI.Editor.Theme = appUI.ThemeMgr

	appUI.Settings = settings.NewSettingsManager(engine, func(provider, model string) {
		if appUI.Settings.APIKey != "" {
			appUI.Agent.ActiveModel = model
		}
	})
	if appUI.Settings.APIKey != "" && appUI.Settings.Model != "" {
		appUI.Agent.ActiveModel = appUI.Settings.Model
	}
	if appUI.pendingActiveAgentID != "" {
		appUI.Agent.ActiveAgentID = appUI.pendingActiveAgentID
		appUI.SelectedHarnessID = appUI.pendingActiveAgentID
		appUI.SelectedAgentID = appUI.pendingActiveAgentID
		if appUI.pendingActiveAgentID == "agent-internal" {
			appUI.Agent.ActiveAgentType = "internal"
		} else {
			appUI.Agent.ActiveAgentType = "acp"
		}
	}
	if appUI.pendingActiveModel != "" {
		appUI.Agent.ActiveModel = appUI.pendingActiveModel
		appUI.SelectedAgentModel = appUI.pendingActiveModel
	}
	appUI.Settings.ThemeMgr = appUI.ThemeMgr

	homeDir, _ := os.UserHomeDir()
	provResolver := func(model, provID string) string {
		if appUI.Settings != nil {
			for _, prof := range appUI.Settings.GetProfiles() {
				if prof.ID == provID {
					return prof.Name
				}
			}
		}
		return usage.DefaultProviderName(model, provID)
	}
	appUI.UsageMgr = usage.NewUsageManager(filepath.Join(homeDir, ".forge-ade"), provResolver)
	go appUI.UsageMgr.BackfillHistoricalSessions()

	appUI.Database = database.NewDatabaseManager(appUI.Workspace)
	appUI.Driver = NewUIDriver(appUI)
	_ = appUI.Driver.StartFromEnv()
	appUI.Database.OnNeedRedraw = func() {
		if appUI.Window != nil {
			appUI.Window.Invalidate()
		}
	}

	gitEng := engine
	if rootDir == "" {
		gitEng = nil
	}
	appUI.Git = git.NewGitManagerLazy(gitEng, rootDir, func(path string, showDiff bool) {
		fullPath := appUI.Workspace.ResolveFullPath(path)
		_, _ = appUI.Editor.OpenFile(fullPath, path)
		appUI.SelectedFile = path
		appUI.Editor.IsDiffView = showDiff
		appUI.Mode = ModeEditor
	})
	appUI.Git.OnNeedRedraw = func() {
		if appUI.Window != nil {
			appUI.Window.Invalidate()
		}
	}
	initGit := appUI.Git

	if engine != nil {
		if engine.MemoryMgr != nil && rootDir != "" {
			engine.MemoryMgr.SetWorkspace(rootDir)
		}
		initWS := appUI.Workspace
		initEd := appUI.Editor
		engine.StartWatcher(rootDir, func() {
			if initWS != nil {
				initWS.Refresh()
			}
			if initEd != nil {
				initEd.ReloadAllCleanTabs()
			}
			if initGit != nil {
				initGit.Refresh()
			}
			if appUI.Window != nil {
				appUI.Window.Invalidate()
			}
		})
	}

	appUI.Palette = palette.NewPaletteManager(appUI.Workspace, func(path string) {
		fullPath := ""
		if appUI.Workspace != nil {
			fullPath = appUI.Workspace.ResolveFullPath(path)
		}
		appUI.setMode(ModeEditor)
		if fullPath != "" && appUI.Editor != nil {
			_, _ = appUI.Editor.OpenFile(fullPath, path)
			appUI.SelectedFile = path
		}
	})
	appUI.Palette.OnLineJump = func(line, col int) {
		if appUI.Editor == nil {
			return
		}
		if doc := appUI.Editor.ActiveDoc(); doc != nil && doc.Editor != nil {
			l := max(0, line-1)
			c := max(0, col-1)
			doc.Editor.GoTo(mygoeditor.Pos{Line: l, Col: c})
		}
	}
	appUI.Palette.SetCommands(appUI.paletteCommands())
	// Workspace symbol backend for the "@" go-to-symbol palette mode.
	appUI.Palette.SetSymbolSearch(func(query string, limit int) ([]palette.SymbolHit, error) {
		if engine.SearchMgr == nil {
			return nil, fmt.Errorf("search manager unavailable")
		}
		if ws := appUI.activeExplorerWorkspace(); ws != nil && ws.RootDir != "" {
			engine.SearchMgr.SetDirectories([]string{ws.RootDir})
		} else if appUI.Workspace != nil && appUI.Workspace.RootDir != "" {
			engine.SearchMgr.SetDirectories([]string{appUI.Workspace.RootDir})
		}
		hits, err := engine.SearchMgr.SearchSymbols(query, limit)
		if err != nil {
			return nil, err
		}
		out := make([]palette.SymbolHit, 0, len(hits))
		for _, h := range hits {
			out = append(out, palette.SymbolHit{Path: h.Path, Line: h.Line, Content: h.Content})
		}
		return out, nil
	})

	if rootDir != "" && !strings.HasPrefix(rootDir, "ssh://") {
		initWS := appUI.Workspace
		go func() {
			initWS.Refresh()
			if first, ok := initWS.FirstFile(); ok {
				appUI.runOnUI(func() {
					if appUI.SelectedFile == "" && appUI.Editor != nil && appUI.Editor.ActiveDoc() == nil {
						appUI.SelectedFile = first.RelativePath
						_, _ = appUI.Editor.OpenFile(first.FullPath, first.RelativePath)
					}
					appUI.invalidateUI()
				})
			} else if appUI.Window != nil {
				appUI.Window.Invalidate()
			}
		}()
	}

	if appUI.Git != nil {
		// Render-adjacent reads go through Snapshot, never the live fields.
		gitSnap := appUI.Git.Snapshot()
		if gitSnap.Branch != "" {
			appUI.Workspace.GitBranch = gitSnap.Branch
			appUI.Workspace.GitDirty = len(gitSnap.Staged)+len(gitSnap.Unstaged)+len(gitSnap.Untracked) > 0
		}
	}

	if appUI.Workspace != nil && engine != nil {
		appUI.Workspace.RemoteFS = engine.RemoteFS
	}
	if appUI.Editor != nil && engine != nil {
		appUI.Editor.RemoteFS = engine.RemoteFS
	}
	if engine != nil && engine.MusicMgr != nil {
		engine.MusicMgr.SetOnChange(func() {
			appUI.invalidateUI()
		})
	}
	appUI.LoadSavedSSHConfigs()
	if appUI.Workspace != nil && appUI.Workspace.RootDir != "" {
		appUI.recordOpenWorkspace(appUI.Workspace.RootDir)
	}

	if rootDir != "" && initGit != nil {
		go initGit.Refresh()
	}

	// Live elapsed indicators ("Working for 12s", spinners): repaint once a
	// second while any session is streaming. The same tick persists pending
	// UI preferences off the render path and runs AutoSave every ~30s.
	// Spawned LAST so the ticker goroutine never observes partially
	// constructed manager fields (Settings/Terminal/Editor are all set above).
	go func() {
		defer close(appUI.tickerDone)
		startedAt := time.Now()
		const quotaStartupDelay = 2 * time.Second
		const quotaPollInterval = 5 * time.Minute
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		// Shimmer ticker: the ZCode-style running labels ("Working for 12s",
		// tool kind labels) pulse between muted and accent on a ~1.1s sine,
		// which only reads as motion if frames land faster than the 1s tick.
		// Invalidate at 250ms while a session streams; zero cost when idle.
		// (250ms ≈ 4 frames per 1.1s sine pulse — still reads as smooth
		// motion but cuts streaming redraws ~40% vs the old 150ms tick.)
		shimmer := time.NewTicker(250 * time.Millisecond)
		defer shimmer.Stop()
		// Idle memory sweeper: Go never returns freed heap to the OS promptly
		// (MADV_FREE keeps pages resident), so after ~45s of idle (no streaming,
		// no render activity) force a GC + FreeOSMemory. This is what keeps the
		// Activity Monitor footprint near the 80-120MB target instead of
		// ratcheting up to the peak allocation watermark.
		const idleSweepDelay = 45 * time.Second
		var lastActivity time.Time
		markActive := func() { lastActivity = time.Now() }
		markActive()
		sweep := func() {
			if appUI.Agent.HasRunningSession() || appUI.ShowBgShellPopover {
				markActive()
				return
			}
			if time.Since(lastActivity) >= idleSweepDelay {
				runtime.GC()
				debug.FreeOSMemory()
				markActive()
			}
		}
		for {
			select {
			case <-appUI.closeCh:
				return
			case <-shimmer.C:
				if appUI.Agent.HasRunningSession() && appUI.Window != nil {
					appUI.Window.Invalidate()
					markActive()
				}
			case <-ticker.C:
				// A panicking tick handler must be logged and the ticker must
				// keep ticking — not take the app down (P1-6).
				func() {
					defer func() {
						if r := recover(); r != nil {
							log.Printf("[forge-ade] ticker tick panicked: %v\n%s", r, debug.Stack())
						}
					}()
					if (appUI.Agent.HasRunningSession() || appUI.ShowBgShellPopover ||
						appUI.Agent.HasActiveSchedule() ||
						(appUI.Mode == ModeStudio && appUI.StudioTimelinePlaying)) && appUI.Window != nil {
						appUI.Window.Invalidate()
						markActive()
					}
					sweep()
					// Live changes pill: poll git numstat every 3s while a turn
					// edits files so the floating "+A -D" count tracks the
					// agent's edits in (near) real time.
					if appUI.Agent.HasRunningSession() && appUI.Git != nil && time.Since(appUI.lastGitPollAt) >= 3*time.Second {
						appUI.lastGitPollAt = time.Now()
						appUI.Git.RefreshAsync()
					}
					if appUI.prefsDirty.CompareAndSwap(true, false) && !appUI.prefsSaving.Swap(true) {
						go func() {
							defer appUI.prefsSaving.Store(false)
							appUI.SaveUIPrefs()
						}()
					}
					appUI.syncTerminalShell()
					if appUI.Settings != nil && appUI.Settings.AutoSave && time.Since(appUI.lastAutoSaveAt) >= 30*time.Second {
						appUI.lastAutoSaveAt = time.Now()
						appUI.Editor.SaveAllDirty()
					}
					if appUI.Window != nil && appUI.Engine != nil {
						lastPoll := appUI.lastQuotaPollUnix.Load()
						shouldPoll := (lastPoll == 0 && time.Since(startedAt) >= quotaStartupDelay) ||
							(lastPoll > 0 && time.Since(time.Unix(lastPoll, 0)) >= quotaPollInterval)
						if shouldPoll {
							appUI.runOnUI(func() {
								appUI.refreshQuotaAsync()
							})
						}
					}
					if appUI.ShowPet && appUI.Pet != nil && appUI.Pet.Tracker != nil {
						runningSessions := 0
						activeSubs := 0
						agentBusy := false
						if appUI.Agent != nil {
							runningSessions = appUI.Agent.RunningSessionCount()
							agentBusy = runningSessions > 0 || appUI.Agent.HasRunningSession()
							activeSubs = len(appUI.activeSubagents(appUI.Agent.SnapshotActiveSessionID()))
						}
						inEditor := appUI.Mode == ModeEditor
						termOpen := appUI.ShowBottomTerminal
						openTabs := len(appUI.AgentOpenTabs)
						appUI.Pet.Tracker.SetWorkload(inEditor, termOpen, agentBusy, agentBusy, runningSessions, activeSubs, openTabs)
						appUI.runOnUI(func() {
							if appUI.Pet != nil && appUI.Pet.Tick(time.Now()) {
								appUI.InvalidatePetWindow()
							}
						})
					}
				}()
			}
		}
	}()

	appUI.syncAntigravityModelsToACP()
	if !testing.Testing() {
		appUI.ensureAgyModelsFetchedAsync()
	}

	return appUI
}

func (a *AppUI) paletteCommands() []palette.PaletteCommand {
	commands := []palette.PaletteCommand{
		{ID: "new-task", Label: "New Task", Detail: "Start a new agent task", Shortcut: "⌘N", Run: func() {
			a.handleNewTask()
		}},
		{ID: "new-task-agent", Label: "New Task with Agent / CLI...", Detail: "Select ACP Agent or CLI harness", Shortcut: "⇧⌘N", Run: func() {
			a.OpenNewTaskModal()
		}},
		{ID: "select-model", Label: "Select Model / Harness", Detail: "Choose AI model or ACP harness", Shortcut: "⌘M", Run: func() {
			a.ShowModelPalette = true
			a.ModelSearchQuery = ""
		}},
		{ID: "agent-mode", Label: "Switch to Agent Mode", Shortcut: "⌘1", Run: func() { a.setMode(ModeAgent) }},
		{ID: "toggle-editor-pane", Label: "Toggle Editor Mix-Pane", Run: func() {
			a.setMode(ModeAgent)
			a.EditorPaneOpen = !a.EditorPaneOpen
			if !a.EditorPaneOpen {
				a.AgentChatCollapsed = false
			}
		}},
		{ID: "editor-only-layout", Label: "Toggle Editor-Only Focus", Shortcut: "⌘\\", Run: func() {
			a.setMode(ModeAgent)
			if !a.EditorPaneOpen {
				a.EditorPaneOpen = true
				a.AgentChatCollapsed = true
			} else {
				a.AgentChatCollapsed = !a.AgentChatCollapsed
			}
		}},
		{ID: "studio-mode", Label: "Switch to Studio Mode", Detail: "Generative media & visual design environment", Shortcut: "⌘2", Run: func() { a.setMode(ModeStudio) }},
		{ID: "studio-export", Label: "Studio: Send to Editor", Detail: "Export active studio asset to editor workspace", Shortcut: "⌘⇧E", Run: func() { a.studioExportActive() }},
		{ID: "studio-pin", Label: "Studio: Toggle Element Pinning", Detail: "Direct manipulation element selection", Shortcut: "V", Run: func() { a.studioTogglePinning() }},
		{ID: "toggle-terminal", Label: "Toggle Terminal", Detail: "Bottom terminal drawer", Shortcut: "⌘`", Run: func() {
			a.toggleBottomTerminal()
		}},
		{ID: "terminal-snippets", Label: "Terminal Snippets & History", Detail: "Saved terminal commands and history", Shortcut: "⌥S", Run: func() {
			sessID := ""
			if ts := a.snippetDefaultTerminal(); ts != nil {
				sessID = ts.ActiveSessionID
			}
			a.OpenTerminalSnippetsModal(sessID, "", "")
		}},
		{ID: "toggle-sidebar", Label: "Toggle Sidebar", Shortcut: "⌘B", Run: func() { a.ShowLeftSidebar = !a.ShowLeftSidebar }},
		{ID: "toggle-drawer", Label: "Toggle Right Drawer", Shortcut: "⌘J", Run: func() {
			a.ShowRightDrawer = !a.ShowRightDrawer
			if !a.ShowRightDrawer {
				a.RightDrawerMaximized = false
			}
		}},
		{ID: "maximize-drawer", Label: "Maximize / Restore Right Pane", Shortcut: "", Run: func() {
			if !a.ShowRightDrawer {
				a.ShowRightDrawer = true
				a.RightDrawerMaximized = true
			} else {
				a.RightDrawerMaximized = !a.RightDrawerMaximized
			}
		}},
		{ID: "toggle-pet", Label: "Toggle Coding Pet", Detail: "Show or hide the interactive coding pet", Run: func() { a.ShowPet = !a.ShowPet; a.EnsurePetWindow(); a.SaveUIPrefs() }},
		{ID: "save", Label: "Save File", Shortcut: "⌘S", Run: func() { a.saveActiveEditorFile(nil) }},
		{ID: "settings", Label: "Open Settings", Shortcut: "⌘,", Run: func() { a.openSettings() }},
		{ID: "appearance", Label: "Toggle Appearance", Detail: "Dark / light", Run: a.toggleAppearance},
		{ID: "theme", Label: "Pick Theme Palette", Run: func() { a.ThemeMgr.Toggle() }},
		{ID: "open-folder", Label: "Open Workspace Folder", Run: a.openWorkspaceFolder},
		{ID: "open-finder", Label: "Open in Finder", Detail: "Reveal workspace folder in Finder", Shortcut: "⌥⌘R", Run: func() {
			path := ""
			if a.Mode == ModeEditor && a.Editor != nil && a.Editor.ActiveDoc() != nil {
				path = a.Editor.ActiveDoc().FullPath
			}
			a.openInFinder(path)
		}},
		{ID: "open-external-terminal", Label: "Open External Terminal", Detail: "Launch workspace in external terminal emulator", Shortcut: "⌥⌘T", Run: func() {
			a.openExternalTerminal("")
		}},
		{ID: "switch-project", Label: "Switch Workspace / Project (Zed style)...", Detail: "Switch active window workspace or open recent project", Shortcut: "⌥⌘O", Run: func() {
			a.OpenProjectSwitcherModal()
		}},
		{ID: "board", Label: "Show Workflow Board", Run: func() {
			a.setMode(ModeAgent)
			a.AgentViewMode = AgentViewBoard
			a.RefreshBoard()
		}},
		{ID: "new-board-task", Label: "Board: Create New Task", Detail: "Add task to workflow kanban board", Run: func() {
			a.NewBoardTaskTitle = ""
			a.NewBoardTaskDesc = ""
			a.NewBoardTaskPriority = "medium"
			a.NewBoardTaskStatus = "todo"
			a.ShowNewBoardTaskModal = true
		}},
		{ID: "usage-quota", Label: "Agent: Usage & Quota Limits", Detail: "Inspect context window tokens, weekly & 5-hour quotas", Run: func() {
			a.openUsageModal()
		}},
		{ID: "unified-rules", Label: "Rules: Unified Project Rules Manager", Detail: "Manage and sync AGENTS.md, .cursorrules, CLAUDE.md", Run: func() {
			a.OpenRulesModal()
		}},
		{ID: "changes", Label: "Show Git Changes", Run: func() {
			a.ShowRightDrawer = true
			a.RightDrawerTab = RightTabChanges
		}},
		{ID: "refresh-files", Label: "Refresh Workspace Files", Run: func() {
			a.Workspace.Refresh()
			if a.Git != nil {
				go a.Git.Refresh()
			}
		}},
		{ID: "ssh-connect", Label: "SSH: Connect to Remote Host...", Detail: "Open SSH & SFTP connection manager", Shortcut: "⇧⌘R", Run: func() {
			a.OpenSSHModal()
		}},
		{ID: "ssh-quick", Label: "SSH: Remote Actions Menu", Detail: "Quick menu for active SSH connection", Run: func() {
			if strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
				a.ShowSSHQuickMenu = true
			} else {
				a.OpenSSHModal()
			}
		}},
		{ID: "ssh-disconnect", Label: "SSH: Disconnect from Remote Host", Detail: "Close remote workspace and return to local files", Run: func() {
			a.DisconnectSSH()
		}},
		{ID: "ssh-upload", Label: "SSH: Upload Files to Remote Host (SFTP)", Detail: "Upload local files or folders to active remote workspace", Run: func() {
			a.OpenRemoteFileUploader("")
		}},
		{ID: "snapshots", Label: "Workspace Snapshots", Detail: "Create, list, or restore workspace checkpoints", Run: func() {
			a.OpenSnapshotsModal()
		}},
		{ID: "thread-notes", Label: "Notes", Detail: "Manage global notes (@note)", Run: func() {
			a.OpenThreadNotesModal()
		}},
		{ID: "custom-commands", Label: "Custom Slash Commands Editor", Detail: "Create or edit reusable prompt templates", Run: func() {
			a.OpenCustomCommandsModal()
		}},
		{ID: "compare-mode", Label: "Toggle 2-Model Compare Mode", Detail: "Send prompt to 2 models side-by-side", Run: func() {
			a.toggleCompareMode()
		}},
		{ID: "zoom-in", Label: "Zoom In UI", Shortcut: "⌘+", Run: func() { a.ZoomIn() }},
		{ID: "zoom-out", Label: "Zoom Out UI", Shortcut: "⌘-", Run: func() { a.ZoomOut() }},
		{ID: "zoom-reset", Label: "Reset UI Zoom", Shortcut: "⌘0", Run: func() { a.ResetZoom() }},
		{ID: "outline-pane", Label: "Right Drawer: Code & Doc Outline", Run: func() {
			a.ShowRightDrawer = true
			a.RightDrawerTab = RightTabOutline
		}},
		{ID: "timeline-pane", Label: "Right Drawer: Tool Timeline", Run: func() {
			a.ShowRightDrawer = true
			a.RightDrawerTab = RightTabTimeline
		}},
		{ID: "worktree-manager", Label: "Git Worktrees: Switch & Cleanup", Run: func() {
			a.OpenWorktreeManagerModal()
		}},
		{ID: "shortcuts-modal", Label: "Keyboard Shortcuts Cheat-Sheet", Shortcut: "⌘/", Run: func() {
			a.OpenShortcutsModal()
		}},
		{ID: "export-session-md", Label: "Export Active Session as Markdown", Run: func() {
			a.exportActiveSessionMarkdown(nil)
		}},
		{ID: "split-session", Label: "Split Active Session Right", Run: func() {
			a.toggleAgentSplit()
		}},
		{ID: "mcp-playground", Label: "MCP Tool Playground", Detail: "Test MCP tool arguments and payloads", Run: func() {
			a.OpenMCPPlaygroundModal()
		}},
		{ID: "quick-fix", Label: "Editor Quick Actions & Diagnostics", Shortcut: "⌘.", Run: func() {
			a.OpenQuickFixModal()
		}},
	}

	// User-defined custom slash commands (Settings → Slash Commands) are
	// runnable from the palette: selecting one seeds the composer with its
	// prompt template.
	if a.Settings != nil {
		for _, cc := range a.Settings.CustomCommands {
			name := cc.Name
			prompt := cc.Prompt
			commands = append(commands, palette.PaletteCommand{
				ID:     "custom-command-" + name,
				Label:  name,
				Detail: cc.Description,
				Run:    func() { a.runCustomCommand(prompt) },
			})
		}
	}
	return commands
}

// openUsageModal shows the usage modal and refreshes quota data
// asynchronously — never on the render path, where a network call would
// freeze the frame.
func (a *AppUI) openUsageModal() {
	a.ShowUsageModal = true
	a.refreshQuotaAsync()
}

// refreshQuotaAsync fetches quota/usage data off the render path. Results
// publish back through runOnUI so the shared map pointer is never written
// concurrently with a render reading it.
func (a *AppUI) refreshQuotaAsync() {
	a.refreshAllGLMQuotasAsync()
	if a.QuotaFetching || a.Engine == nil {
		return
	}
	a.startQuotaFetch()
}

// refreshQuotaForceAsync invalidates any in-flight quota fetch (e.g. after an
// account switch or explicit refresh) so stale responses can never overwrite
// the new account's QuotaData.
func (a *AppUI) refreshQuotaForceAsync() {
	a.refreshAllGLMQuotasAsync()
	if a.Engine == nil {
		return
	}
	a.startQuotaFetch()
}

func (a *AppUI) startQuotaFetch() {
	a.quotaFetchGen++
	gen := a.quotaFetchGen
	a.QuotaFetching = true
	a.lastQuotaPollUnix.Store(time.Now().Unix())
	go func() {
		data := a.Engine.GetAgentQuota("agent-agy")
		a.runOnUI(func() {
			if gen != a.quotaFetchGen {
				return
			}
			a.QuotaFetching = false
			if data != nil {
				a.QuotaData = data
				if a.Settings != nil {
					if mgr := a.Settings.AntigravityAccountMgr(); mgr != nil {
						mgr.SyncQuotaFromMap(data)
					}
				}
			}
			a.syncAntigravityModelsToACP()
			a.invalidateUI()
		})
	}()
}

// refreshAllGLMQuotasAsync refreshes live quota data for all configured Zhipu / Z.AI providers and accounts.
func (a *AppUI) refreshAllGLMQuotasAsync() {
	sm := a.Settings
	if sm == nil {
		return
	}
	for _, prof := range settings.CopyProfiles(sm.GetProfiles()) {
		if quota.IsGLMProvider(prof.ID, prof.Name, prof.BaseURL) && strings.TrimSpace(prof.APIKey) != "" {
			if sm.GLMQuotaRefreshingID != prof.ID {
				a.refreshGLMQuotaAsync(prof)
			}
		}
	}
	if a.Engine != nil && a.Engine.AccountsMgr != nil {
		for _, acc := range a.Engine.AccountsMgr.List(accounts.ProviderZAI) {
			if acc.SignedIn && strings.TrimSpace(acc.APIKey) != "" {
				a.refreshZAIQuotaAsync(a.Engine.AccountsMgr, acc, false)
			}
		}
	}
}

// loadGitRemoteURL reads the origin remote URL for the Git Client badge asynchronously.
func (a *AppUI) loadGitRemoteURL() {
	if a.Engine == nil || a.Workspace == nil {
		return
	}
	dir := a.Workspace.RootDir
	if dir == "" || strings.HasPrefix(dir, "ssh://") {
		return
	}
	if a.gitRemoteLoading || a.gitRemoteRoot == dir {
		return
	}
	a.gitRemoteLoading = true
	a.gitRemoteRoot = dir
	go func(root string) {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "-C", root, "config", "--get", "remote.origin.url").Output()
		a.runOnUI(func() {
			a.gitRemoteLoading = false
			if err == nil && a.Workspace != nil && a.Workspace.RootDir == root {
				a.GitRemoteURL = strings.TrimSpace(string(out))
			}
			a.invalidateUI()
		})
	}(dir)
}

// RefreshBoard reloads the workflow board from .forge/board_tasks.json.
func (a *AppUI) RefreshBoard() {
	if a.Board == nil {
		a.Board = board.NewBoardManager(a.Workspace.RootDir)
	} else {
		a.Board.RootDir = a.Workspace.RootDir
	}
	a.Board.Refresh()
}

// SetWindow attaches the native window reference for redraw invalidations.
func (a *AppUI) SetWindow(w *mygo.Window) {
	a.Window = w

	// Spawn the detached pet window if the pet was visible last session.
	a.EnsurePetWindow()

	// Files dropped anywhere the composer does not take them attach to the
	// draft, as forge-ade accepts drops across the window.
	if w != nil {
		if a.Engine != nil {
			wsDir := ""
			if a.Workspace != nil {
				wsDir = a.Workspace.RootDir
			}
			if a.Engine.BrowserUse != nil {
				a.Engine.BrowserUse.SetNativePageFactory(a.newNativeBrowserPageFactory())
				a.Engine.BrowserUse.SetEmitter(a.handleBrowserEvent)
			}
			a.Engine.StartMCPDaemon(wsDir, func() unsafe.Pointer {
				if a.Window == nil {
					return nil
				}
				h := a.Window.NativeHandle()
				return *(*unsafe.Pointer)(unsafe.Pointer(&h))
			})
			if a.Agent != nil {
				bridge := a.Agent.NewSwarmBridge(a.Bots)
				a.Engine.RegisterInternalSwarmTools(bridge)
				if a.Engine.IPCDaemon != nil && a.Engine.IPCDaemon.Server() != nil {
					a.Engine.IPCDaemon.Server().RegisterSwarmTools(bridge)
				}
			}
		}
		w.OnFileDrop(func(e *mygo.FileDropEvent) {
			if len(e.Paths) == 0 {
				return
			}
			a.attachPathsWithToast(a.Agent, e.Paths)
		})
	}
}

// SetVibrancySupport records whether the window carries an OS translucent
// material (mygo window Vibrancy). Only the Glass palette needs it: without
// the material its translucent chrome falls back to the opaque base palette.
func (a *AppUI) SetVibrancySupport(v bool) {
	a.ThemeMgr.SupportsVibrancy = v
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// View builds the entire native GPU frame matching ForgeADE layout.
func (a *AppUI) View(c *ui.Context) {
	defer recoverFrame("View")
	if (a.Mode == ModeAgent || a.Mode == ModeEditor || a.Mode == ModeStudio) && a.activeDrawerMode != a.Mode {
		a.syncModeDrawerState(a.Mode)
	}
	if a.ThemeMgr != nil {
		c.SetTheme(a.ThemeMgr.ActiveTheme())
	}
	// SetTheme re-paints the root with the theme's background, which would
	// hide the OS material behind the window. When semi-transparent glass is
	// active the root stays transparent so its translucent chrome shows the
	// blurred desktop (mygo vibrancy) and/or custom window background.
	if a.ThemeMgr != nil && a.ThemeMgr.IsGlassActive() && c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	a.renderWindowBackground(c)
	a.drainToasts(c)

	cmdOrCtrl := func(key ui.Key) bool {
		return c.Shortcut(ui.Cmd, key) || c.Shortcut(ui.Ctrl, key)
	}
	// Global Keyboard Shortcuts
	if cmdOrCtrl(ui.KeyS) && a.isEditorActive() {
		a.saveActiveEditorFile(c)
	}
	if cmdOrCtrl(ui.KeyK) || cmdOrCtrl(ui.KeyP) {
		a.Palette.Toggle()
	}
	if cmdOrCtrl(ui.KeyE) {
		a.OpenSessionFinderModal("")
	}
	cmdOrCtrlShift := func(key ui.Key) bool {
		return c.Shortcut(ui.Cmd|ui.Shift, key) || c.Shortcut(ui.Ctrl|ui.Shift, key)
	}
	if cmdOrCtrlShift(ui.KeyR) {
		a.OpenSSHModal()
	}

	if cmdOrCtrlShift(ui.KeyP) {
		a.Palette.OpenCommands()
	}
	if cmdOrCtrlShift(ui.KeyF) {
		if a.Mode == ModeEditor {
			a.ShowLeftSidebar = true
			a.IsGitClientOpen = false
			a.EditorActivity = ActivitySearch
			a.FileSearchMode = "content"
		} else {
			// Project search modal (Zed style), prefilled with the selection.
			a.openProjectSearch()
		}
	}
	if cmdOrCtrl(ui.KeyY) && a.Agent != nil && a.Agent.ActiveSession() != nil {
		// Approve the pending permission (⌘Y, AgentApprovalBar parity).
		if as := a.Agent.ActiveSession(); as != nil && len(as.Messages) > 0 {
			if last := as.Messages[len(as.Messages)-1]; last.PendingApproval != nil && !last.PendingApproval.Resolved {
				a.resolvePendingApproval(last, true, false)
			}
		}
	}
	if cmdOrCtrl(ui.KeyI) && a.isEditorActive() {
		// Edit with AI over the selection (CodeEditorPane's Mod-i).
		a.openInlineAI()
	}
	if cmdOrCtrl(ui.KeyEqual) {
		a.ZoomIn()
	}
	if cmdOrCtrl(ui.KeyMinus) {
		a.ZoomOut()
	}
	if cmdOrCtrl(ui.Key0) {
		a.ResetZoom()
	}
	if cmdOrCtrlShift(ui.KeySlash) || (cmdOrCtrl(ui.KeySlash) && !a.isEditorActive()) {
		a.OpenShortcutsModal()
	}
	if cmdOrCtrl(ui.KeyPeriod) && a.isEditorActive() {
		a.OpenQuickFixModal()
	}
	if c.Shortcut(ui.Shift|ui.Alt, ui.KeyF) && a.isEditorActive() {
		// Format Document (Shift-Alt-F).
		a.formatActiveDocument(c)
	}
	if a.isEditorActive() {
		runSymbolScan := func(action, notFound, lspKind string, scan func(sym, wsDir string) []editor.PeekMatch) {
			doc := a.Editor.ActiveDoc()
			if doc == nil {
				return
			}
			sym := a.symbolUnderCursor(doc)
			expWs := a.activeExplorerWorkspace()
			if sym == "" || expWs == nil {
				return
			}
			wsDir := expWs.RootDir
			fullPath := doc.FullPath
			pos := doc.Editor.CursorPos()
			go func() {
				matches, ok := a.Editor.LSPFindLocations(lspKind, fullPath, pos.Line, pos.Col)
				if !ok || len(matches) == 0 {
					matches = scan(sym, wsDir)
				}
				a.runOnUI(func() {
					a.applyPeekMatches(action, notFound, sym, matches)
					a.invalidateUI()
				})
			}()
		}
		if c.Shortcut(0, ui.KeyF12) {
			runSymbolScan("Go to Definition", "No definition found for ", "definition", a.Editor.FindDefinitions)
		}
		if c.Shortcut(ui.Shift, ui.KeyF12) {
			runSymbolScan("Go to Type Definition", "No type definition found for ", "typeDefinition", a.Editor.FindTypeDefinitions)
		}
		if c.Shortcut(ui.Cmd, ui.KeyF12) {
			runSymbolScan("Go to Implementation", "No implementation found for ", "implementation", a.Editor.FindImplementations)
		}
		if c.Shortcut(ui.Alt|ui.Shift, ui.KeyF12) {
			runSymbolScan("Find All References", "No references found for ", "references", a.Editor.FindReferences)
		}
	}
	if c.Shortcut(0, ui.KeyF2) && a.isEditorActive() {
		doc := a.Editor.ActiveDoc()
		if doc != nil {
			sym := a.symbolUnderCursor(doc)
			if sym != "" {
				a.ShowRenameSymbolModal = true
				a.RenameSymbolTarget = sym
				a.RenameSymbolNewName = sym
			}
		}
	}
	if cmdOrCtrl(ui.KeyF) && a.Mode == ModeAgent && !a.isEditorActive() && a.Agent != nil && a.Agent.ActiveSession() != nil {
		// Find-in-thread, as forge-ade's ⌘F ThreadFindBar in the chat surface.
		a.ShowThreadFind = !a.ShowThreadFind
		if !a.ShowThreadFind {
			a.ThreadFindQuery = ""
			a.ThreadFindMatches = nil
		}
	}
	if cmdOrCtrlShift(ui.KeyE) {
		if a.Mode == ModeStudio {
			a.studioExportActive()
		} else {
			a.setMode(ModeAgent)
			a.ShowRightDrawer = true
			a.pickDrawerPaneSingleton(RightTabFiles, "Explorer")
		}
	}
	if cmdOrCtrlShift(ui.KeyO) && a.isEditorActive() {
		// Go to symbol (⌘⇧O) — the "@" palette mode.
		a.Palette.OpenSymbols()
		a.Palette.Query = "@"
	}
	if cmdOrCtrlShift(ui.KeyG) {
		if a.Mode == ModeEditor {
			a.IsGitClientOpen = !a.IsGitClientOpen
			if a.IsGitClientOpen {
				if a.Git != nil {
					go a.Git.Refresh()
				}
				a.loadGitRemoteURL()
			}
		} else {
			a.openGitClientSurface()
		}
	}
	if cmdOrCtrlShift(ui.KeyJ) {
		a.ShowRightDrawer = !a.ShowRightDrawer
		if !a.ShowRightDrawer {
			a.RightDrawerMaximized = false
		}
	}
	if cmdOrCtrlShift(ui.KeyL) {
		var urls []string
		if ts := a.displayedTerminal(); ts != nil {
			urls = ts.VisibleURLs()
		}
		a.OpenTerminalURLModal(urls)
	}
	if cmdOrCtrl(ui.KeyComma) {
		if a.Mode == ModeSettings {
			a.closeSettings()
		} else {
			a.openSettings()
		}
	}
	if cmdOrCtrl(ui.KeyB) {
		a.ShowLeftSidebar = !a.ShowLeftSidebar
	}
	if cmdOrCtrl(ui.KeyN) {
		if a.isEditorActive() && a.Editor != nil {
			a.Editor.NewUntitledFile()
		} else {
			a.handleNewTask()
		}
	}
	if cmdOrCtrlShift(ui.KeyN) {
		a.OpenNewTaskModal()
	}
	if cmdOrCtrl(ui.KeyM) {
		a.ShowModelPalette = !a.ShowModelPalette
		a.ModelSearchQuery = ""
	}
	// ⌘O stays unbound (user request): it used to open the folder picker and
	// fired accidentally while typing. Open-folder remains available through
	// the command palette ("Open Workspace Folder") and the sidebar header.
	if cmdOrCtrl(ui.Key1) {
		a.setMode(ModeAgent)
		a.IsGitClientOpen = false
		a.EditorPaneOpen = false
		a.AgentViewMode = AgentViewChat
	}
	if cmdOrCtrl(ui.Key2) {
		a.setMode(ModeBots)
		a.IsGitClientOpen = false
		a.EditorPaneOpen = false
	}
	if cmdOrCtrl(ui.Key3) {
		a.IsGitClientOpen = false
		a.ActiveTaskKind = "agent"
		a.openBoardSurface()
	}
	if cmdOrCtrl(ui.Key4) {
		a.enterEditorModeFromRail()
	}
	if cmdOrCtrl(ui.KeyH) {
		a.ShowSessionHistoryFlyout = !a.ShowSessionHistoryFlyout
		if a.ShowSessionHistoryFlyout {
			a.ShowQuotaPopover = false
			a.ShowSSHPopover = false
		}
	}
	if cmdOrCtrlShift(ui.KeyA) {
		a.ShowApprovalQueueModal = !a.ShowApprovalQueueModal
	}
	if cmdOrCtrlShift(ui.KeyBackslash) {
		a.SideToolsPinned = !a.SideToolsPinned
		if a.SideToolsPinned {
			a.ShowRightDrawer = true
		}
	}
	// ForgeADE v2 Multi-Pane Tiling shortcuts (⌘D, ⌘⇧D, ⌘⇧Z, ⌥⌘ Arrows)
	if cmdOrCtrl(ui.KeyD) {
		winW, winH := c.Size()
		a.ensureTilingMgr().SplitPane("", SplitHorizontal, PaneTab{
			ID:      fmt.Sprintf("term-%d", time.Now().UnixNano()),
			Title:   "Terminal",
			Surface: PaneSurface{Kind: SurfaceSSHTerminal},
		}, winW, winH)
		if a.Mode == ModeAgent && a.AgentSplitSessionID == "" && a.Agent != nil {
			if sess := a.Agent.ActiveSession(); sess != nil {
				a.AgentSplitSessionID = sess.ID
			}
		}
	}
	if cmdOrCtrlShift(ui.KeyD) {
		winW, winH := c.Size()
		a.ensureTilingMgr().SplitPane("", SplitVertical, PaneTab{
			ID:      fmt.Sprintf("term-%d", time.Now().UnixNano()),
			Title:   "Terminal",
			Surface: PaneSurface{Kind: SurfaceSSHTerminal},
		}, winW, winH)
		if a.Mode == ModeAgent {
			a.ShowAgentBottomTerminal = true
		} else if a.Mode == ModeEditor {
			a.ShowBottomTerminal = true
		}
	}
	if cmdOrCtrlShift(ui.KeyZ) {
		a.ensureTilingMgr().ToggleZoom()
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyLeft) {
		winW, winH := c.Size()
		a.ensureTilingMgr().MoveFocus("left", winW, winH)
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyRight) {
		winW, winH := c.Size()
		a.ensureTilingMgr().MoveFocus("right", winW, winH)
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyUp) {
		winW, winH := c.Size()
		a.ensureTilingMgr().MoveFocus("up", winW, winH)
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyDown) {
		winW, winH := c.Size()
		a.ensureTilingMgr().MoveFocus("down", winW, winH)
	}
	if cmdOrCtrl(ui.KeyBackslash) && a.Mode == ModeAgent {
		if !a.EditorPaneOpen {
			a.EditorPaneOpen = true
			a.AgentChatCollapsed = true
		} else {
			a.AgentChatCollapsed = !a.AgentChatCollapsed
		}
	}
	if a.Mode == ModeStudio && c.Shortcut(0, ui.KeyV) {
		a.studioTogglePinning()
	}
	if cmdOrCtrl(ui.KeyJ) {
		a.ShowRightDrawer = !a.ShowRightDrawer
		if !a.ShowRightDrawer {
			a.RightDrawerMaximized = false
		}
	}
	if cmdOrCtrl(ui.KeyBackquote) {
		a.toggleBottomTerminal()
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyO) {
		a.OpenProjectSwitcherModal()
	}
	if c.Shortcut(ui.Alt, ui.KeyS) {
		sessID := ""
		if ts := a.snippetDefaultTerminal(); ts != nil {
			sessID = ts.ActiveSessionID
		}
		a.OpenTerminalSnippetsModal(sessID, "", "")
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyR) || c.Shortcut(ui.Ctrl|ui.Alt, ui.KeyR) {
		path := ""
		if a.isEditorActive() && a.Editor != nil && a.Editor.ActiveDoc() != nil {
			path = a.Editor.ActiveDoc().FullPath
		}
		a.openInFinder(path)
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyT) || c.Shortcut(ui.Ctrl|ui.Alt, ui.KeyT) || cmdOrCtrlShift(ui.KeyC) {
		a.openExternalTerminal("")
	}
	if c.Shortcut(ui.Ctrl, ui.KeyTab) && a.isEditorActive() {
		a.Editor.CycleTab(1)
	}
	if c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab) && a.isEditorActive() {
		a.Editor.CycleTab(-1)
	}
	if cmdOrCtrl(ui.KeyW) {
		if a.isEditorActive() && a.Editor != nil && a.Editor.ActivePath != "" {
			// closeEditorTab cleans up terminal PTYs, asks before discarding
			// dirty buffers, and collapses EditorPaneOpen when the last tab closes.
			a.closeEditorTab(a.Editor.ActivePath)
		}
	}

	// ForgeADE v2 AppShell: single persistent 56px Branded Adaptive Rail across all modes,
	// zero global top header, zero bottom footer on non-editor modes.
	// Left Sidebar now behaves as a Floating Overlay Drawer (0px layout shift on main canvas).
	if a.Mode == ModeAgent || a.Mode == ModeStudio {
		ui.Box(c).Fill().Clip().Children(func() {
			ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
				a.renderNavRail(c)
				a.renderMainColumn(c)
			})
			if a.ShowLeftSidebar {
				// Click-outside transparent scrim to dismiss floating left drawer.
				scrim := ui.Box(c.Key("left-drawer-scrim")).Absolute().
					Left(NavRailWidth).Top(0).Right(0).Bottom(0).
					Background(ui.RGBA(0, 0, 0, 0.14))
				if scrim.Clicked() {
					a.ShowLeftSidebar = false
				}
				sbW := a.LeftSidebarWidth
				if sbW < 220 {
					sbW = LeftSidebarDefault
				}
				if sbW > 420 {
					sbW = 420
				}
				drawerTc := a.ThemeMgr.Colors()
				ui.Box(c.Key("left-floating-drawer")).Absolute().
					Left(NavRailWidth).Top(0).Bottom(0).Width(sbW).
					Background(drawerTc.Sidebar).
					BorderWidth(0, 1, 0, 0).BorderColor(drawerTc.BorderStrong).
					Shadow(8, 0, 28, 0, ui.RGBA(0, 0, 0, 0.24)).Clip().
					Children(func() {
						a.renderAgentSidebar(c)
					})
			}
		})
	} else if a.Mode == ModeBots {
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			a.renderNavRail(c)
			a.renderBotsStandaloneScreen(c)
		})
	} else if a.Mode == ModeEditor {
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			a.renderNavRail(c)
			a.renderMainColumn(c)
		})
	} else {
		a.renderMainColumn(c)
	}

	// L3/L4 Floating Rail Flyouts & Popovers (rendered above canvas panes)
	tc := a.ThemeMgr.Colors()
	a.renderRailProjectHoverPopover(c, tc)
	a.renderSessionHistoryFlyout(c, tc)
	a.renderRailQuotaPopover(c, tc)
	a.renderRailSSHPopover(c, tc)

	// Track editor cursor/buffer activity for the coding pet
	if a.isEditorActive() && a.Editor != nil && a.Pet != nil && a.Pet.Tracker != nil {
		if doc := a.Editor.ActiveDoc(); doc != nil && doc.Editor != nil && doc.Editor.Buffer != nil {
			pos := doc.Editor.CursorPos()
			sig := fmt.Sprintf("%s:%d:%d:%d:%v", doc.FullPath, doc.Editor.Buffer.LineCount(), pos.Line, pos.Col, doc.Editor.Buffer.Modified())
			if a.lastEditorActivitySig != "" && sig != a.lastEditorActivitySig {
				a.Pet.Tracker.RecordKeystroke()
				if doc.Editor.Buffer.Modified() {
					a.Pet.Tracker.RecordEdit()
					// Ergonomic auto-pause for Follow Agent Edits when user edits manually
					if a.FollowAgent && !a.FollowAgentPaused {
						a.FollowAgentPaused = true
					}
				}
			}
			a.lastEditorActivitySig = sig
		}
	}

	// Overlays & Modals
	a.renderPetOverlay(c)
	a.renderModals(c)

	// Cheap change detection stays on the render path; the disk write happens
	// on the ticker goroutine (prefsDirty) so View never does I/O.
	if time.Since(a.lastPrefsAt) >= time.Second {
		a.lastPrefsAt = time.Now()
		if snap := a.prefsSnapshot(); snap != a.lastPrefsSnap {
			a.lastPrefsSnap = snap
			a.prefsDirty.Store(true)
		}
	}
}

type dirExistsEntry struct {
	exists    bool
	checkedAt time.Time
}

// isExistingDirCached avoids per-frame os.Stat syscalls in the render loop
// (sidebar project grouping / project selector) using a short 10s TTL cache.
func (a *AppUI) isExistingDirCached(path string) bool {
	if path == "" {
		return false
	}
	if a.dirExistsCache == nil {
		a.dirExistsCache = make(map[string]dirExistsEntry)
	}
	if ent, ok := a.dirExistsCache[path]; ok && time.Since(ent.checkedAt) < 10*time.Second {
		return ent.exists
	}
	info, err := os.Stat(path)
	ok := err == nil && info.IsDir()
	a.dirExistsCache[path] = dirExistsEntry{exists: ok, checkedAt: time.Now()}
	return ok
}

// Close releases background tickers and terminal processes owned by AppUI.
func (a *AppUI) Close() {
	if a == nil {
		return
	}
	a.closeOnce.Do(func() {
		if a.closeCh != nil {
			close(a.closeCh)
		}
	})
	if a.tickerDone != nil {
		<-a.tickerDone
	}
	if a.prefsDirty.Swap(false) {
		a.SaveUIPrefs()
	}
	if a.Engine != nil {
		a.Engine.Close()
	}
	if a.CLIMgr != nil {
		a.CLIMgr.StopAll()
	}
	if a.Engine != nil && a.Engine.ShellMgr != nil {
		a.Engine.ShellMgr.StopAll()
	}
	if a.Editor != nil && a.Editor.LSP != nil {
		a.Editor.LSP.ShutdownAll()
	}
	if a.Pet != nil {
		a.Pet.Close()
	}
	if a.Driver != nil {
		a.Driver.Close()
	}
	a.closeBrowserPopout()
	// Close EVERY per-workspace terminal, not just the active one: switching
	// workspaces parks previous TerminalStates in this map and their PTY
	// children used to outlive the app (P1-4). a.Terminal is one of the map
	// entries; TerminalState.Close is idempotent.
	if a.WorkspaceTerminals != nil {
		for key, ts := range a.WorkspaceTerminals {
			if ts != nil {
				ts.Close()
			}
			delete(a.WorkspaceTerminals, key)
		}
	}
	if a.Terminal != nil {
		a.Terminal.Close()
	}
	if a.EditorBottomWorkspaceTerminals != nil {
		for key, ts := range a.EditorBottomWorkspaceTerminals {
			if ts != nil {
				ts.Close()
			}
			delete(a.EditorBottomWorkspaceTerminals, key)
		}
	}
	if a.EditorBottomTerminal != nil {
		a.EditorBottomTerminal.Close()
	}
	if a.AgentWorkspaceTerminals != nil {
		for key, ts := range a.AgentWorkspaceTerminals {
			if ts != nil {
				ts.Close()
			}
			delete(a.AgentWorkspaceTerminals, key)
		}
	}
	if a.AgentTerminal != nil {
		a.AgentTerminal.Close()
	}
	if a.RemoteTerminal != nil {
		a.RemoteTerminal.Close()
	}
	// Kill ACP CLI children (spawned with Setpgid:true): Manager.Close
	// SIGTERM→SIGKILLs each process group so agent harnesses never outlive
	// the app (P1-4).
	if a.Engine != nil && a.Engine.ACPMgr != nil {
		a.Engine.ACPMgr.Close()
	}
	if a.ACPMgr != nil {
		a.ACPMgr.Close()
	}
}

func (a *AppUI) toggleAppearance() {
	if a.ThemeMgr.Appearance == "dark" {
		a.ThemeMgr.Appearance = "light"
	} else {
		a.ThemeMgr.Appearance = "dark"
	}
}

// resolveBackgroundImage returns the decoded background image for path using the
// per-path TTL cache in getImageScaled, downscaling 4K+ wallpapers to 1920px
// on the longest side to keep VRAM and Metal blur passes lean.
func (a *AppUI) resolveBackgroundImage(path string) *cachedImage {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	return a.getImageScaled(path, 1920)
}

// pickBackgroundImageFile opens a native file dialog to pick a custom window
// background image and enables semi-transparent glass so it shows through.
func (a *AppUI) pickBackgroundImageFile() {
	if a.Window == nil || a.ThemeMgr == nil {
		return
	}
	win := a.Window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  "Choose Background Image",
			Filters: []mygo.FileFilter{
				{
					Name:       "Images",
					Extensions: []string{"png", "jpg", "jpeg", "webp", "gif", "bmp", "tiff", "tif", "avif", "svg"},
					MIMETypes:  []string{"image/*"},
				},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnUI(func() {
			a.ThemeMgr.BackgroundKind = theme.BackgroundKindImage
			a.ThemeMgr.BackgroundImage = paths[0]
			if !a.ThemeMgr.IsGlassActive() {
				a.ThemeMgr.GlassEnabled = true
			}
			a.bgImagePath = ""
			a.bgImageCached = nil
			a.SaveUIPrefs()
			a.invalidateUI()
		})
	}()
}

// renderWindowBackground draws the configured ambient gradient preset or custom
// image behind all workspace chrome.
func (a *AppUI) glassBlurActive() bool {
	return a != nil && a.ThemeMgr != nil && a.ThemeMgr.IsGlassActive() && a.ThemeMgr.HasBackground()
}

func (a *AppUI) renderWindowBackground(c *ui.Context) {
	if a.ThemeMgr == nil || !a.ThemeMgr.HasBackground() {
		return
	}
	tm := a.ThemeMgr
	dark := tm.IsDark()
	opacity := tm.EffectiveBackgroundOpacity()
	blur := tm.EffectiveBackgroundBlur()
	pad := blur * 3

	backdrop := ui.Box(c.Key("window-bg-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		ZIndex(-1).IgnoreInput(true).PassThrough().Clip()
	if !tm.SupportsVibrancy || !tm.IsGlassActive() {
		// Provide an opaque theme base behind partially transparent backgrounds
		// when OS vibrancy is not underneath.
		base := theme.BasePaletteColors(tm.PaletteID, dark)
		backdrop.Background(base.Canvas)
	}

	backdrop.Children(func() {
		switch tm.BackgroundKind {
		case theme.BackgroundKindPreset:
			preset, ok := theme.LookupBackgroundPreset(tm.BackgroundPreset)
			if !ok {
				return
			}
			rawStops := preset.DarkStops
			glowA, glowB := preset.DarkGlowA, preset.DarkGlowB
			if !dark {
				rawStops = preset.LightStops
				glowA, glowB = preset.LightGlowA, preset.LightGlowB
			}
			stops := make([]ui.GradientStop, len(rawStops))
			for i, st := range rawStops {
				stops[i] = ui.GradientStop{
					Color: st.Color.Alpha((float32(st.Color.A) / 255.0) * opacity),
					At:    st.At,
				}
			}
			glowA = glowA.Alpha((float32(glowA.A) / 255.0) * opacity)
			glowB = glowB.Alpha((float32(glowB.A) / 255.0) * opacity)
			layer := ui.Box(c.Key("window-bg-preset-" + preset.ID)).Absolute().
				Top(-pad).Left(-pad).Right(-pad).Bottom(-pad).
				LinearGradient(ui.LinearGradient{
					Angle: preset.Angle,
					Stops: stops,
					Oklab: true,
				})
			if blur > 0 {
				layer.Blur(blur)
			}
			layer.Children(func() {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
					RadialGradient(ui.RadialGradient{
						Center: ui.Point{X: 0.2, Y: 0.18},
						Stops: []ui.GradientStop{
							{Color: glowA, At: 0},
							{Color: glowA.Alpha(0), At: 0.7},
						},
						Oklab: true,
					})
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
					RadialGradient(ui.RadialGradient{
						Center: ui.Point{X: 0.82, Y: 0.8},
						Stops: []ui.GradientStop{
							{Color: glowB, At: 0},
							{Color: glowB.Alpha(0), At: 0.75},
						},
						Oklab: true,
					})
			})
		case theme.BackgroundKindImage:
			var ci *cachedImage
			if blur > 0 {
				ci = a.getImageScaledBlurred(strings.TrimSpace(tm.BackgroundImage), 1920, blur)
			} else {
				ci = a.resolveBackgroundImage(tm.BackgroundImage)
			}
			var src ui.ImageSource
			if ci != nil && ci.src != nil {
				src = ci.src
				if blur > 0 {
					a.bgBlurredFallbackPath = tm.BackgroundImage
					a.bgBlurredFallbackSrc = ci.src
				}
			} else if blur > 0 && a.bgBlurredFallbackPath == tm.BackgroundImage && a.bgBlurredFallbackSrc != nil {
				src = a.bgBlurredFallbackSrc
			}
			if src == nil {
				return
			}
			ui.Image(c.Key("window-bg-img"), src).Absolute().
				Top(0).Left(0).Right(0).Bottom(0).
				Fit(ui.Cover).Opacity(opacity)
		}
	})
}

// confirmDialog stages the reusable confirmation dialog. Escape and outside
// click cancel it (renderConfirmDialog clears the state); onConfirm runs only
// when the user accepts. Call from the UI thread; from goroutines wrap in
// runOnUI.
func (a *AppUI) confirmDialog(title, description string, onConfirm func()) {
	a.confirmDialogLabeled(title, description, "Confirm", onConfirm, nil)
}

// confirmDialogLabeled is confirmDialog with a destructive-action button
// label ("Delete", "Discard", "Sync") and an optional onCancel side effect
// (the dialog itself always closes either way).
func (a *AppUI) confirmDialogLabeled(title, description, confirmLabel string, onConfirm, onCancel func()) {
	a.ShowConfirmDialog = true
	a.ConfirmDialogTitle = title
	a.ConfirmDialogDesc = description
	a.ConfirmDialogLabel = confirmLabel
	a.confirmOnAccept = onConfirm
	a.confirmOnCancel = onCancel
}

// acceptConfirmDialog runs the staged confirm action and closes the dialog.
func (a *AppUI) acceptConfirmDialog() {
	action := a.confirmOnAccept
	a.clearConfirmDialog()
	if action != nil {
		action()
	}
}

// cancelConfirmDialog closes the dialog without running the staged action.
func (a *AppUI) cancelConfirmDialog() {
	onCancel := a.confirmOnCancel
	a.clearConfirmDialog()
	if onCancel != nil {
		onCancel()
	}
}

func (a *AppUI) clearConfirmDialog() {
	a.ShowConfirmDialog = false
	a.ConfirmDialogTitle = ""
	a.ConfirmDialogDesc = ""
	a.ConfirmDialogLabel = ""
	a.confirmOnAccept = nil
	a.confirmOnCancel = nil
}

// syncTerminalShell propagates the configured DefaultShell to the terminal
// spawner. An invalid shell toasts once and falls back to the user's login
// shell.
func (a *AppUI) syncTerminalShell() {
	if a.Settings == nil {
		return
	}
	shell := strings.TrimSpace(a.Settings.DefaultShell)
	if shell != "" {
		if _, err := exec.LookPath(shell); err != nil {
			if a.shellWarned.CompareAndSwap(false, true) {
				a.queueToast(ui.Toast{
					Title:       "Default Shell Unavailable",
					Description: shell + " was not found on PATH — using the system default shell",
					Type:        "error",
				})
			}
			shell = ""
		}
	}
	if a.Terminal != nil {
		a.Terminal.SetDefaultShell(shell)
	}
	if a.EditorBottomTerminal != nil {
		a.EditorBottomTerminal.SetDefaultShell(shell)
	}
	if a.AgentTerminal != nil {
		a.AgentTerminal.SetDefaultShell(shell)
	}
	for _, ts := range a.WorkspaceTerminals {
		if ts != nil {
			ts.SetDefaultShell(shell)
		}
	}
	for _, ts := range a.EditorBottomWorkspaceTerminals {
		if ts != nil {
			ts.SetDefaultShell(shell)
		}
	}
	for _, ts := range a.AgentWorkspaceTerminals {
		if ts != nil {
			ts.SetDefaultShell(shell)
		}
	}
}

// runCustomCommand seeds the agent composer with a custom slash command's
// prompt template (Settings → Slash Commands, surfaced in the ⌘K palette).
func (a *AppUI) runCustomCommand(prompt string) {
	if strings.TrimSpace(prompt) == "" {
		return
	}
	a.Mode = ModeAgent
	a.AgentViewMode = AgentViewChat
	a.ActiveTaskKind = "agent"
	if a.Agent != nil {
		a.Agent.InputText = prompt
	}
	a.invalidateUI()
}

// NewAgentTask switches to Agent Mode and opens the New Agent UI ("What should we do in <project>?")
// in the specified workspace (or active workspace if workspacePath is empty).
func (a *AppUI) NewAgentTask(workspacePath string) {
	a.Mode = ModeAgent
	a.AgentViewMode = AgentViewChat
	a.ActiveTaskKind = "agent"
	a.ShowNewTaskModal = false

	if workspacePath != "" && workspacePath != a.Workspace.RootDir {
		a.switchWorkspace(workspacePath)
	}

	if a.Agent != nil {
		a.Agent.ClearActiveSession()
		if a.Agent.ActiveAgentID != "" && a.Agent.ActiveAgentID != "agent-internal" {
			a.Agent.ActiveModel = a.Agent.ResolveModelForAgent(a.Agent.ActiveAgentID, a.Agent.ActiveModel)
			a.SelectedAgentModel = a.Agent.ActiveModel
		}
	}

	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// NewAgentTaskInProject switches to Agent Mode and opens the New Agent UI
// pre-targeted to the given sidebar project group ("General" resets to empty RootDir).
func (a *AppUI) NewAgentTaskInProject(projectName, folderPath string) {
	targetWs := folderPath
	if !strings.HasPrefix(targetWs, "ssh://") {
		targetWs = agentsession.NormalizeWorkspacePath(targetWs)
	}
	if strings.EqualFold(projectName, "General") {
		targetWs = ""
	}
	if studioDir := studioForgeRoot(); strings.EqualFold(projectName, "Studio") || (studioDir != "" && sameWorkspacePath(targetWs, studioDir)) {
		a.setMode(ModeStudio)
		a.handleNewStudioTask()
		return
	}
	curWs := ""
	if a.Workspace != nil {
		curWs = a.Workspace.RootDir
		if !strings.HasPrefix(curWs, "ssh://") {
			curWs = agentsession.NormalizeWorkspacePath(curWs)
		}
	}

	a.Mode = ModeAgent
	a.AgentViewMode = AgentViewChat
	a.ActiveTaskKind = "agent"
	a.ShowNewTaskModal = false
	a.ExplorerPinnedWorkspace = false
	a.ShowTurnStatusCard = false
	a.ChangesSeenFileCount = 0
	a.ReviewFileIdx = 0
	if projectName != "" && a.CollapsedProjectGroups != nil {
		// Opening this session expands its project group (default-collapsed
		// policy: an absent entry means collapsed, so set false explicitly).
		a.CollapsedProjectGroups[projectName] = false
	}

	if a.Workspace == nil || targetWs != curWs {
		a.switchWorkspace(targetWs)
	}

	if a.Agent != nil {
		a.Agent.ClearActiveSession()
		if a.Agent.ActiveAgentID != "" && a.Agent.ActiveAgentID != "agent-internal" {
			a.Agent.ActiveModel = a.Agent.ResolveModelForAgent(a.Agent.ActiveAgentID, a.Agent.ActiveModel)
			a.SelectedAgentModel = a.Agent.ActiveModel
		}
	}

	if a.Window != nil {
		a.Window.Invalidate()
	}
}

func (a *AppUI) openRenameSessionModal(sessID, currentTitle string, isCLI bool) {
	a.RenameSessionID = sessID
	a.RenameSessionIsCLI = isCLI
	a.RenameSessionTitle = currentTitle
	a.ShowRenameModal = true
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// selectACPAgentForNewTask switches the workspace if needed, resets the composer to
// a fresh New Task state without stopping running background sessions, and auto-selects
// the default model and reasoning effort defined by agentID.
func (a *AppUI) selectACPAgentForNewTask(agentID, wsPath string) {
	curWs := ""
	if a.Workspace != nil {
		curWs = a.Workspace.RootDir
	}
	if wsPath != "" && !sameWorkspacePath(wsPath, curWs) {
		a.switchWorkspace(wsPath)
	}
	if a.Agent != nil {
		a.Agent.ClearActiveSession()
		model := a.Agent.SelectACPAgent(agentID)
		a.SelectedAgentID = a.Agent.ActiveAgentID
		a.SelectedHarnessID = a.Agent.ActiveAgentID
		if model != "" {
			a.SelectedAgentModel = model
		}
	} else {
		a.SelectedAgentID = agentID
		a.SelectedHarnessID = agentID
	}
	a.ActiveTaskKind = "agent"
	a.Mode = ModeAgent
	a.AgentViewMode = AgentViewChat
	a.ShowNewTaskModal = false
	a.ShowTurnStatusCard = false
	a.ChangesSeenFileCount = 0
	a.ReviewFileIdx = 0
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// handleNewTask prepares a fresh task session in the current or general workspace
// without opening any modal dialog, exactly matching AgentSidebar.tsx handleNewTask.
func (a *AppUI) handleNewTask() {
	if a.Agent != nil {
		a.Agent.ClearActiveSession()
		if a.Agent.ActiveAgentID != "" && a.Agent.ActiveAgentID != "agent-internal" {
			a.Agent.ActiveModel = a.Agent.ResolveModelForAgent(a.Agent.ActiveAgentID, a.Agent.ActiveModel)
			a.SelectedAgentModel = a.Agent.ActiveModel
		}
	}
	a.ActiveTaskKind = "agent"
	a.Mode = ModeAgent
	a.AgentViewMode = AgentViewChat
	a.ShowNewTaskModal = false
	a.ShowTurnStatusCard = false
	a.ChangesSeenFileCount = 0
	a.ReviewFileIdx = 0
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// handleNewStudioTask clears the active chat session while staying in Studio Mode
// so the user can author a brand-new slide deck, motion composition, or 3D scene.
func (a *AppUI) handleNewStudioTask() {
	studioDir := studioForgeRoot()
	if studioDir != "" {
		a.StudioWorkspacePath = studioDir
		if a.Workspace == nil || !sameWorkspacePath(a.Workspace.RootDir, studioDir) {
			a.switchWorkspaceInternal(studioDir, false)
		}
	}
	a.StudioActiveSessionID = ""
	if a.Agent != nil {
		a.Agent.ClearActiveSession()
		if a.Agent.ActiveAgentID != "" && a.Agent.ActiveAgentID != "agent-internal" {
			a.Agent.ActiveModel = a.Agent.ResolveModelForAgent(a.Agent.ActiveAgentID, a.Agent.ActiveModel)
			a.SelectedAgentModel = a.Agent.ActiveModel
		}
	}
	a.ActiveTaskKind = "agent"
	a.Mode = ModeStudio
	a.syncModeDrawerState(ModeStudio)
	a.AgentViewMode = AgentViewChat
	a.ShowNewTaskModal = false
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

func (a *AppUI) OpenNewTaskModal() {
	a.ShowNewTaskModal = true
	a.NewTaskWorkspacePath = ""
	a.NewTaskTitle = ""
	a.NewTaskSearchQuery = ""
	a.NewTaskFilterTab = "all"
	a.NewTaskStep = "agent"
	a.NewTaskSelectedKind = ""
	a.NewTaskSelectedAgentID = ""
	a.NewTaskSelectedName = ""
	a.NewTaskSelectedExec = ""
	a.NewTaskSelectedArgs = nil
	a.NewTaskUninstalledOpen = false
	if a.ACPMgr != nil {
		a.ACPMgr.RefreshAvailability()
	}
	if a.CLIMgr != nil {
		a.CLIMgr.RefreshConfigs()
	}
}

// OpenNewTaskModalFor opens the ACP/CLI agent picker pre-bound to a project
// folder, as forge-ade's group-level "+ New task" does.
func (a *AppUI) OpenNewTaskModalFor(folderPath string) {
	a.OpenNewTaskModal()
	if !strings.HasPrefix(folderPath, "ssh://") {
		folderPath = agentsession.NormalizeWorkspacePath(folderPath)
	}
	a.NewTaskWorkspacePath = folderPath
}

// RemoteUploadItem tracks a file or folder in the RemoteFileUploaderModal queue.
type RemoteUploadItem struct {
	ID        string
	LocalPath string
	Name      string
	Size      int64
	DestPath  string
	Status    string // "pending" | "uploading" | "completed" | "error"
	ErrorMsg  string
}

// OpenRemoteFileUploader opens the RemoteFileUploaderModal for the current remote workspace.
func (a *AppUI) OpenRemoteFileUploader(targetDir string) {
	if targetDir == "" && a.Workspace != nil {
		targetDir = a.Workspace.RootDir
	}
	if strings.HasPrefix(targetDir, "ssh://") {
		_, remPath, _, _ := parseSSHWorkspaceURI(targetDir)
		targetDir = remPath
	}
	if targetDir == "" {
		targetDir = "/"
	}
	a.RemoteUploadTargetDir = targetDir
	a.clearRemoteUploadQueue()
	a.SSHUploadStatus = ""
	a.RemoteUploadIsUploading = false
	a.ShowRemoteUploadModal = true
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// ── Recent workspaces ────────────────────────────────────────────────────
// Persisted most-recent-first list of opened folders, shown on the welcome
// pane and in the workspace switcher menus.

const recentWorkspacesCap = 12

func recentWorkspacesPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".forge-ade", "recent-workspaces.json")
}

func (a *AppUI) isTestTempEngine() bool {
	return a.Engine != nil && agentsession.IsTempTestPath(a.Engine.DataDir)
}

func loadRecentWorkspacesForEngine(eng *engine.Engine) []string {
	if eng != nil && agentsession.IsTempTestPath(eng.DataDir) {
		return nil
	}
	return loadRecentWorkspaces()
}

// loadRecentWorkspaces reads the persisted opened-folder history.
func loadRecentWorkspaces() []string {
	path := recentWorkspacesPath()
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var raw []string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		norm := p
		if !strings.HasPrefix(norm, "ssh://") {
			norm = agentsession.NormalizeWorkspacePath(norm)
		}
		if norm == "" || norm == "/" || agentsession.IsTempTestPath(norm) || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	return out
}

func saveRecentWorkspaces(list []string) {
	path := recentWorkspacesPath()
	if path == "" {
		return
	}
	if data, err := json.MarshalIndent(list, "", "  "); err == nil {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, data, 0o644)
	}
}

// recordRecentWorkspace moves dir to the front of the history (deduped) and
// persists it. Empty paths (General) and temporary test paths are not recorded.
func (a *AppUI) recordRecentWorkspace(dir string) {
	if dir == "" || dir == "/" {
		return
	}
	norm := dir
	if !strings.HasPrefix(norm, "ssh://") {
		norm = agentsession.NormalizeWorkspacePath(dir)
		if norm != "" {
			norm = internalgit.ResolveMainRepoPath(norm)
		}
	}
	if norm == "" || norm == "/" || agentsession.IsTempTestPath(norm) {
		return
	}
	rest := make([]string, 0, len(a.RecentWorkspaces))
	for _, p := range a.RecentWorkspaces {
		normP := p
		if !strings.HasPrefix(normP, "ssh://") {
			normP = agentsession.NormalizeWorkspacePath(p)
		}
		if normP != "" && normP != norm && !agentsession.IsTempTestPath(normP) {
			rest = append(rest, normP)
		}
	}
	a.RecentWorkspaces = append([]string{norm}, rest...)
	if len(a.RecentWorkspaces) > recentWorkspacesCap {
		a.RecentWorkspaces = a.RecentWorkspaces[:recentWorkspacesCap]
	}
	if !a.isTestTempEngine() {
		saveRecentWorkspaces(a.RecentWorkspaces)
	}
}

// recordOpenWorkspace registers dir as an active workspace in the current window.
func (a *AppUI) recordOpenWorkspace(dir string) {
	if dir == "" || dir == "/" {
		return
	}
	norm := dir
	if !strings.HasPrefix(norm, "ssh://") {
		norm = agentsession.NormalizeWorkspacePath(dir)
		if norm != "" {
			norm = internalgit.ResolveMainRepoPath(norm)
		}
	}
	for _, ws := range a.OpenWorkspaces {
		if sameWorkspacePath(ws, norm) {
			return
		}
	}
	a.OpenWorkspaces = append(a.OpenWorkspaces, norm)
}

// closeWorkspaceFromWindow removes ws from the current window's active group
// while preserving it in RecentWorkspaces history (Zed-style project switcher).
func (a *AppUI) closeWorkspaceFromWindow(ws string) {
	normTarget := normalizeWorkspaceKey(ws)
	var remaining []string
	for _, open := range a.OpenWorkspaces {
		if normalizeWorkspaceKey(open) != normTarget {
			remaining = append(remaining, open)
		}
	}
	a.OpenWorkspaces = remaining

	// Terminate running terminal processes for this closed workspace (all modes/docks)
	if ts, ok := a.WorkspaceTerminals[normTarget]; ok && ts != nil {
		ts.Close()
		delete(a.WorkspaceTerminals, normTarget)
	}
	if ts, ok := a.EditorBottomWorkspaceTerminals[normTarget]; ok && ts != nil {
		ts.Close()
		delete(a.EditorBottomWorkspaceTerminals, normTarget)
	}
	if ts, ok := a.AgentWorkspaceTerminals[normTarget]; ok && ts != nil {
		ts.Close()
		delete(a.AgentWorkspaceTerminals, normTarget)
	}
	delete(a.WorkspaceEditorSnapshots, normTarget)

	cur := ""
	if a.Workspace != nil {
		cur = a.Workspace.RootDir
	}
	if normalizeWorkspaceKey(cur) == normTarget {
		if len(remaining) > 0 {
			a.switchWorkspace(remaining[0])
		} else {
			a.switchWorkspace("")
		}
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// OpenProjectSwitcherModal opens the Zed-style project switcher palette.
func (a *AppUI) OpenProjectSwitcherModal() {
	a.ShowProjectSwitcherModal = true
	a.ProjectSwitcherQuery = ""
	a.projectSwitcherSelected = 0
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// openSearchResult opens a search result (file or symbol) according to current mode:
// in Agent mode, it opens in the right sidebar without leaving agent chat;
// in Editor mode, it opens in the main editor pane.
func (a *AppUI) openSearchResult(relPath string, line int, query string) {
	if relPath == "" {
		return
	}
	ws := a.activeExplorerWorkspace()
	if ws == nil {
		ws = a.Workspace
	}
	full := ws.ResolveFullPath(relPath)
	a.SelectedFile = relPath

	if a.Mode == ModeAgent && !a.EditorPaneOpen {
		// Agent mode (chat-only): keep agent chat in main pane, open file in right sidebar only.
		doc, _ := a.Editor.LoadDoc(full, relPath)
		a.openSideFile(relPath)
		if doc != nil && line > 0 && doc.Editor != nil {
			a.jumpDocumentToLine(doc, line, 0)
		}
	} else {
		// Editor mix-pane or Editor mode: open in main editor pane.
		doc, _ := a.Editor.OpenFile(full, relPath)
		if doc != nil && line > 0 {
			a.jumpDocumentToLine(doc, line, 0)
		}
		a.EditorPaneOpen = true
		if a.Mode != ModeAgent {
			a.setMode(ModeEditor)
		}
		a.IsGitClientOpen = false
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// symbolUnderCursor returns the identifier under the active cursor or current selection.
func (a *AppUI) symbolUnderCursor(doc *editor.OpenDocument) string {
	if doc == nil || doc.Editor == nil || doc.Editor.Buffer == nil {
		return ""
	}
	selText := strings.TrimSpace(doc.Editor.SelectedText())
	if selText != "" && !strings.ContainsAny(selText, " \t\r\n(){}[],;:") {
		return selText
	}
	cursor := doc.Editor.Cursor()
	word, _, _ := editor.WordAtOffset(doc.Editor.Buffer, cursor)
	return word
}

// openSideFile opens a workspace file in the right sidebar's file tabs, as
// forge-ade's explorer "Open in Side Preview" does.
func (a *AppUI) openSideFile(relPath string) {
	full := relPath
	if a.Workspace != nil {
		full = a.Workspace.ResolveFullPath(relPath)
	}
	lower := strings.ToLower(relPath)
	if strings.HasSuffix(lower, ".pdf") {
		a.openPdfViewer(full)
	} else if isDeckOrMotionFile(lower) {
		a.openDeckViewer(full)
	} else if isImageOrSVG(lower) {
		a.SideFilePreviewImage = relPath
		a.SideFilePreviewMd = ""
		if doc := a.Editor.GetDoc(full); doc == nil {
			_, _ = a.Editor.LoadDoc(full, relPath)
		}
	} else {
		if err := validatePreviewableFile(full); err != nil {
			a.queueToast(ui.Toast{Title: "Cannot open file", Description: err.Error(), Type: "error"})
			return
		}
		if doc := a.Editor.GetDoc(full); doc == nil {
			if _, err := a.Editor.LoadDoc(full, relPath); err != nil {
				a.queueToast(ui.Toast{Title: "Open failed", Description: err.Error(), Type: "error"})
				return
			}
		}
	}
	for i, p := range a.SideFileTabs {
		if p == relPath {
			a.SideFileTabs = append(a.SideFileTabs[:i], a.SideFileTabs[i+1:]...)
			break
		}
	}
	a.SideFileTabs = append([]string{relPath}, a.SideFileTabs...)
	a.ActiveSideFile = relPath
	a.ShowRightDrawer = true
	a.RightDrawerTab = RightTabSideFile
	a.SelectedFile = relPath
}

// closeSideFile removes a file tab from the right sidebar.
func (a *AppUI) closeSideFile(relPath string) {
	lower := strings.ToLower(relPath)
	if strings.HasSuffix(lower, ".pdf") {
		a.closePdfViewer()
	} else if isDeckOrMotionFile(lower) {
		a.closeDeckViewer()
	}
	for i, p := range a.SideFileTabs {
		if p == relPath {
			a.SideFileTabs = append(a.SideFileTabs[:i], a.SideFileTabs[i+1:]...)
			break
		}
	}
	if a.ActiveSideFile == relPath {
		if len(a.SideFileTabs) > 0 {
			a.ActiveSideFile = a.SideFileTabs[0]
		} else {
			a.ActiveSideFile = ""
			for i, t := range a.DrawerTabs {
				if t.Kind == RightTabSideFile {
					a.closeDrawerTab(i)
					return
				}
			}
			a.RightDrawerTab = RightTabChanges
		}
	}
}

// deleteWorkspaceGroup removes every task session bound to a project folder
// across all tabs and removes it from recent workspaces (switching back to General
// when it is the active workspace). Files inside the project directory are untouched.
func (a *AppUI) deleteWorkspaceGroup(c *ui.Context, groupName, folderPath string) {
	normFolder := folderPath
	if !strings.HasPrefix(normFolder, "ssh://") {
		normFolder = agentsession.NormalizeWorkspacePath(folderPath)
	}
	if strings.EqualFold(groupName, "General") || (groupName == "" && normFolder == "") {
		return
	}
	if a.Agent != nil {
		a.Agent.DeleteSessionsByProject(groupName, normFolder)
	}
	if a.CLIMgr != nil {
		for _, cs := range a.CLIMgr.SortedSessions() {
			if cs == nil {
				continue
			}
			csWs := cs.Cwd
			if !strings.HasPrefix(csWs, "ssh://") {
				csWs = agentsession.NormalizeWorkspacePath(csWs)
			}
			if (normFolder != "" && csWs == normFolder) || (normFolder == "" && resolveProjectName(csWs) == groupName) {
				a.CLIMgr.DeleteSession(cs.ID)
			}
		}
	}
	if len(a.OpenWorkspaces) > 0 {
		keptOpen := make([]string, 0, len(a.OpenWorkspaces))
		for _, p := range a.OpenWorkspaces {
			normP := p
			if !strings.HasPrefix(normP, "ssh://") {
				normP = agentsession.NormalizeWorkspacePath(p)
			}
			if normP == "" {
				continue
			}
			if (normFolder != "" && normP == normFolder) || (groupName != "" && resolveProjectName(normP) == groupName) {
				continue
			}
			keptOpen = append(keptOpen, normP)
		}
		a.OpenWorkspaces = keptOpen
	}
	if len(a.RecentWorkspaces) > 0 {
		kept := make([]string, 0, len(a.RecentWorkspaces))
		for _, p := range a.RecentWorkspaces {
			normP := p
			if !strings.HasPrefix(normP, "ssh://") {
				normP = agentsession.NormalizeWorkspacePath(p)
			}
			if normP == "" {
				continue
			}
			if (normFolder != "" && normP == normFolder) || (groupName != "" && resolveProjectName(normP) == groupName) {
				continue
			}
			kept = append(kept, normP)
		}
		a.RecentWorkspaces = kept
		if !a.isTestTempEngine() {
			saveRecentWorkspaces(a.RecentWorkspaces)
		}
	}
	// Drop the deleted project from the persisted sidebar order too — stale
	// entries otherwise re-claim a slot if the folder is ever recreated.
	prunedOrder := make([]string, 0, len(a.ProjectOrder))
	for _, n := range a.ProjectOrder {
		if n == groupName || (normFolder != "" && n == normFolder) {
			continue
		}
		prunedOrder = append(prunedOrder, n)
	}
	a.ProjectOrder = prunedOrder
	a.prefsDirty.Store(true)
	if a.ProjectFilter == groupName {
		a.ProjectFilter = "all"
	}
	if a.Workspace != nil {
		curWs := a.Workspace.RootDir
		if !strings.HasPrefix(curWs, "ssh://") {
			curWs = agentsession.NormalizeWorkspacePath(curWs)
		}
		if (normFolder != "" && curWs == normFolder) || (normFolder == "" && resolveProjectName(curWs) == groupName) {
			a.switchWorkspace("")
		}
	}
	if c != nil {
		c.AddToast(ui.Toast{Title: "Workspace Removed", Description: groupName, Type: "info"})
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

func (a *AppUI) openWorkspaceFolder() {
	if a.Window == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.Window,
			Title:     "Open Workspace Folder",
			Directory: true,
		})
		if err != nil || len(paths) == 0 || paths[0] == "" {
			return
		}
		// switchWorkspace mutates the whole state tree — it must run on the
		// UI thread, not inside this dialog goroutine.
		a.runOnUI(func() {
			a.switchWorkspace(paths[0])
		})
	}()
}

// resolveSSHDisplayHost returns the friendly host name/IP for a connection ID.
func (a *AppUI) resolveSSHDisplayHost(connID string) string {
	for _, cfg := range a.SSHSavedConfigs {
		if cfg.ID == connID {
			if cfg.Host != "" {
				return cfg.Host
			}
			if cfg.Label != "" {
				return cfg.Label
			}
		}
	}
	return connID
}

func normalizeWorkspaceKey(dir string) string {
	if dir == "" || dir == "/" {
		return ""
	}
	if strings.HasPrefix(dir, "ssh://") {
		connID, remPath, _, _ := parseSSHWorkspaceURI(dir)
		if connID == "" {
			return strings.TrimRight(dir, "/")
		}
		if remPath != "/" {
			remPath = strings.TrimRight(remPath, "/")
		}
		if remPath == "" {
			remPath = "/"
		}
		return "ssh://" + connID + remPath
	}
	return agentsession.NormalizeWorkspacePath(dir)
}

func sameWorkspacePath(aDir, bDir string) bool {
	return normalizeWorkspaceKey(aDir) == normalizeWorkspaceKey(bDir)
}

// selectAgentSession activates the agent chat session first and switches the
// active workspace to match (if different) without clearing the newly selected session.
func (a *AppUI) selectAgentSession(s *agent.AgentSession) {
	if s == nil {
		return
	}
	if !a.navigatingHistory {
		a.recordSessionHistory(s.ID)
	}
	a.RailScrollToActive = true
	studioDir := studioForgeRoot()
	isStudioSess := studioDir != "" && sameWorkspacePath(s.WorkspacePath, studioDir)
	if a.Mode == ModeStudio && !isStudioSess {
		// Clicking a coding session while in Studio Mode exits Studio cleanly
		// without losing Studio's own active session.
		a.Mode = ModeAgent
		a.syncModeDrawerState(ModeAgent)
	}
	if a.Mode == ModeStudio {
		a.StudioActiveSessionID = s.ID
	} else {
		a.AgentActiveSessionID = s.ID
	}
	a.ActiveTaskKind = "agent"
	a.AgentViewMode = AgentViewChat
	a.ensureAgentTab(s.ID)
	if a.Agent != nil {
		a.Agent.SelectSession(s.ID)
		if a.Agent.ActiveModel != "" {
			a.SelectedAgentModel = a.Agent.ActiveModel
		}
		if a.Agent.ActiveAgentID != "" {
			a.SelectedHarnessID = a.Agent.ActiveAgentID
			a.SelectedAgentID = a.Agent.ActiveAgentID
		}
		if a.Mode == ModeStudio {
			a.studioImportAgentArtifacts(s.ID)
		}
	}
	a.EditorPaneOpen = false
	a.ActiveRemoteMainTabID = ""
	a.ShowTurnStatusCard = false
	a.ChangesSeenFileCount = 0
	a.ReviewFileIdx = 0
	a.ChangesCardCollapsed = nil
	targetWs := s.WorkspacePath
	if !strings.HasPrefix(targetWs, "ssh://") {
		targetWs = agentsession.NormalizeWorkspacePath(targetWs)
	}
	curWs := ""
	if a.Workspace != nil {
		curWs = a.Workspace.RootDir
	}
	a.ExplorerPinnedWorkspace = false
	if a.Workspace == nil || !sameWorkspacePath(curWs, targetWs) {
		a.switchWorkspaceInternal(targetWs, true)
	} else {
		if expWs := a.activeExplorerWorkspace(); expWs == nil || !sameWorkspacePath(expWs.RootDir, targetWs) {
			a.switchExplorerWorkspace(targetWs, false)
		} else if a.Window != nil {
			a.Window.Invalidate()
		}
	}
}

func (a *AppUI) recordSessionHistory(id string) {
	if id == "" {
		return
	}
	if a.SessionHistoryIdx >= 0 && a.SessionHistoryIdx < len(a.SessionHistory) {
		if a.SessionHistory[a.SessionHistoryIdx] == id {
			return
		}
		a.SessionHistory = append(a.SessionHistory[:a.SessionHistoryIdx+1], id)
	} else {
		a.SessionHistory = append(a.SessionHistory, id)
	}
	if len(a.SessionHistory) > 40 {
		a.SessionHistory = a.SessionHistory[len(a.SessionHistory)-40:]
	}
	a.SessionHistoryIdx = len(a.SessionHistory) - 1
}

// cycleAgentSession steps backward (delta < 0) or forward (delta > 0) through
// visited sessions or, when history has <2 entries, through active sessions.
func (a *AppUI) cycleAgentSession(delta int) {
	if a.Agent == nil {
		return
	}
	if len(a.SessionHistory) >= 2 {
		nextIdx := a.SessionHistoryIdx + delta
		if nextIdx >= 0 && nextIdx < len(a.SessionHistory) {
			targetID := a.SessionHistory[nextIdx]
			if s := a.findSessionByID(targetID); s != nil {
				a.SessionHistoryIdx = nextIdx
				a.navigatingHistory = true
				a.selectAgentSession(s)
				a.navigatingHistory = false
				return
			}
		}
	}
	a.Agent.Lock()
	sessions := append([]*agent.AgentSession(nil), a.Agent.Sessions...)
	activeID := a.Agent.ActiveSessionID
	a.Agent.Unlock()
	if len(sessions) == 0 {
		return
	}
	cur := 0
	for i, s := range sessions {
		if s.ID == activeID {
			cur = i
			break
		}
	}
	next := (cur + delta + len(sessions)) % len(sessions)
	a.selectAgentSession(sessions[next])
}

func (a *AppUI) findSessionByID(id string) *agent.AgentSession {
	if a.Agent == nil || id == "" {
		return nil
	}
	a.Agent.Lock()
	defer a.Agent.Unlock()
	for _, s := range a.Agent.Sessions {
		if s != nil && s.ID == id {
			return s
		}
	}
	return nil
}

// selectCLISession activates the CLI session first and switches the active
// workspace to match its working directory (if different).
func (a *AppUI) selectCLISession(cs *agent.AgentCLISession) {
	if cs == nil {
		return
	}
	a.ActiveTaskKind = "cli"
	a.AgentViewMode = AgentViewChat
	if a.CLIMgr != nil {
		a.CLIMgr.ActiveID = cs.ID
	}
	targetWs := agentsession.NormalizeWorkspacePath(cs.Cwd)
	curWs := ""
	if a.Workspace != nil {
		curWs = a.Workspace.RootDir
	}
	if a.Workspace == nil || !sameWorkspacePath(curWs, targetWs) {
		a.switchWorkspaceInternal(targetWs, true)
	} else if a.Window != nil {
		a.Window.Invalidate()
	}
}

// activeTerminal returns the independent TerminalState belonging to the current
// mode's dock/drawer (AgentTerminal in ModeAgent, EditorBottomTerminal in ModeEditor).
// Editor main-pane terminal tabs ("terminal://...") use a.Terminal separately.
func (a *AppUI) activeTerminal() *terminal.TerminalState {
	if a.Mode == ModeAgent && a.AgentTerminal != nil {
		return a.AgentTerminal
	}
	if a.EditorBottomTerminal != nil {
		return a.EditorBottomTerminal
	}
	return a.Terminal
}

// snippetDefaultTerminal returns the terminal that keyboard/toolbar snippet
// actions should target: the main-pane terminal when a "terminal://" tab is
// active in Editor Mode, otherwise the mode's active dock/drawer terminal.
func (a *AppUI) snippetDefaultTerminal() *terminal.TerminalState {
	if a.ActiveRemoteMainTabID != "" && !a.IsGitClientOpen && a.RemoteTerminal != nil {
		return a.RemoteTerminal
	}
	if a.isEditorActive() && a.Editor != nil && strings.HasPrefix(a.Editor.ActivePath, "terminal://") && a.Terminal != nil {
		return a.Terminal
	}
	return a.activeTerminal()
}

// displayedTerminal returns the terminal currently visible to the user across
// Agent CLI terminal surfaces, Remote SSH main-pane tabs, Editor
// main-pane terminal:// tabs, and the active mode's bottom/drawer terminal.
func (a *AppUI) displayedTerminal() *terminal.TerminalState {
	if a.ActiveRemoteMainTabID != "" && !a.IsGitClientOpen && a.RemoteTerminal != nil {
		return a.RemoteTerminal
	}
	if a.Mode == ModeAgent && a.ActiveTaskKind == "cli" && a.CLIMgr != nil {
		if sess := a.CLIMgr.ActiveSession(); sess != nil && sess.Terminal != nil {
			return sess.Terminal
		}
	}
	if a.isEditorActive() && a.Editor != nil && strings.HasPrefix(a.Editor.ActivePath, "terminal://") && a.Terminal != nil {
		return a.Terminal
	}
	return a.activeTerminal()
}

func (a *AppUI) saveActiveEditorFile(c *ui.Context) {
	if a.Editor == nil {
		return
	}
	err := a.Editor.SaveActiveFile()
	if err == nil {
		if a.Pet != nil && a.Pet.Tracker != nil {
			a.Pet.Tracker.RecordEdit()
		}
		doc := a.Editor.ActiveDoc()
		name := "File"
		if doc != nil {
			name = doc.RelativePath
		}
		a.queueToast(ui.Toast{
			Title:       "Saved",
			Description: fmt.Sprintf("%s saved to disk", name),
			Type:        "success",
		})
		return
	}
	if errors.Is(err, editor.ErrPendingOverwrite) {
		return
	}
	if errors.Is(err, editor.ErrUntitledBuffer) {
		doc := a.Editor.ActiveDoc()
		if doc == nil {
			return
		}
		oldPath := doc.FullPath
		rootDir := ""
		if a.Workspace != nil {
			rootDir = a.Workspace.RootDir
		}
		go func() {
			chosen, dlgErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent:            a.Window,
				Title:             "Save File As",
				DefaultPath:       rootDir,
				CreateDirectories: true,
			})
			if dlgErr != nil || chosen == "" {
				return
			}
			saveErr := a.Editor.SaveDocAs(oldPath, chosen, rootDir)
			a.runOnUI(func() {
				if saveErr != nil {
					a.queueToast(ui.Toast{Title: "Save Failed", Description: saveErr.Error(), Type: "error"})
				} else {
					if a.Pet != nil && a.Pet.Tracker != nil {
						a.Pet.Tracker.RecordEdit()
					}
					a.queueToast(ui.Toast{Title: "Saved", Description: fmt.Sprintf("%s saved to disk", filepath.Base(chosen)), Type: "success"})
				}
				a.invalidateUI()
			})
		}()
		return
	}
	a.queueToast(ui.Toast{Title: "Save Failed", Description: err.Error(), Type: "error"})
	_ = c
}

func (a *AppUI) isBottomTerminalVisible() bool {
	if a.Mode == ModeAgent && !a.isEditorActive() {
		return a.ShowAgentBottomTerminal
	}
	return a.ShowBottomTerminal
}

func (a *AppUI) setBottomTerminalVisible(visible bool) {
	if a.Mode == ModeAgent && !a.isEditorActive() {
		a.ShowAgentBottomTerminal = visible
		return
	}
	a.ShowBottomTerminal = visible
}

func (a *AppUI) toggleBottomTerminal() {
	a.setBottomTerminalVisible(!a.isBottomTerminalVisible())
}

// syncModeDrawerState swaps the right-drawer visibility and tab list when
// transitioning between ModeAgent, ModeEditor, and ModeStudio so each mode keeps
// its own independent drawer panes and terminal tab bindings.
func (a *AppUI) syncModeDrawerState(targetMode int) {
	if targetMode != ModeAgent && targetMode != ModeEditor && targetMode != ModeStudio {
		return
	}
	if a.activeDrawerMode == targetMode {
		return
	}
	cur := ModeDrawerState{
		Show:        a.ShowRightDrawer,
		Tab:         a.RightDrawerTab,
		Tabs:        a.DrawerTabs,
		Active:      a.drawerActiveIdx,
		LeftSidebar: a.ShowLeftSidebar,
		GitClient:   a.IsGitClientOpen,
	}
	if a.activeDrawerMode == ModeEditor {
		a.editorDrawerState = cur
	} else if a.activeDrawerMode == ModeStudio {
		a.studioDrawerState = cur
	} else {
		a.agentDrawerState = cur
	}

	var next ModeDrawerState
	if targetMode == ModeEditor {
		next = a.editorDrawerState
	} else if targetMode == ModeStudio {
		next = a.studioDrawerState
		if len(next.Tabs) == 0 {
			next.Tab = RightTabArtifacts
		}
	} else {
		next = a.agentDrawerState
	}
	a.ShowRightDrawer = next.Show
	a.RightDrawerTab = next.Tab
	a.DrawerTabs = next.Tabs
	a.drawerActiveIdx = next.Active
	a.ShowLeftSidebar = next.LeftSidebar
	a.IsGitClientOpen = next.GitClient
	a.activeDrawerMode = targetMode
}

func (a *AppUI) newWorkspaceTerminalState(rawDir string) *terminal.TerminalState {
	termDir := rawDir
	if termDir == "" {
		home, _ := os.UserHomeDir()
		termDir = home
	}
	ts := terminal.NewTerminalStateDeferred(termDir)
	if a.Settings != nil && strings.TrimSpace(a.Settings.DefaultShell) != "" {
		ts.SetDefaultShell(strings.TrimSpace(a.Settings.DefaultShell))
	}
	if strings.HasPrefix(rawDir, "ssh://") {
		ts.Cwd = rawDir
		if a.Engine != nil && a.Engine.RemoteFS != nil {
			if client, remotePath, ok := a.Engine.RemoteFS.ParseRemotePath(rawDir); ok && client != nil {
				suffix := fmt.Sprintf("ws-%d", time.Now().UnixNano())
				prog, args, env := client.SSHCommandForSession(remotePath, suffix)
				ts.Command = append([]string{prog}, args...)
				ts.Env = env
				_, remotePath, _, folderName := parseSSHWorkspaceURI(rawDir)
				if folderName == "" || folderName == "remote-root" || folderName == "." || folderName == "/" {
					folderName = filepath.Base(remotePath)
				}
				if folderName == "" || folderName == "." || folderName == "/" {
					folderName = "remote"
				}
				ts.Title = folderName
			}
		}
	} else {
		ts.Title = filepath.Base(termDir)
	}
	return ts
}

// setMode switches between ModeAgent, ModeEditor, and ModeSettings while
// preserving independent active workspaces and drawer/terminal state for Agent
// Mode and Editor Mode.
// isEditorActive reports whether the code editor pane is currently visible
// (either as a mix-pane inside Agent Mode or in standalone Editor layout).
func (a *AppUI) isEditorActive() bool {
	return a.Mode == ModeEditor || (a.Mode == ModeAgent && a.EditorPaneOpen)
}

// openEditorMixPane switches the center pane to the active Editor file tab.
func (a *AppUI) openEditorMixPane() {
	a.EditorPaneOpen = true
}

func (a *AppUI) setMode(mode int) {
	if mode == ModeEditor {
		a.EditorPaneOpen = false
		a.AgentChatCollapsed = false
	}
	if a.Mode == mode {
		return
	}
	prevMode := a.Mode
	curWs := ""
	if a.Workspace != nil {
		curWs = a.Workspace.RootDir
	}
	if prevMode == ModeAgent {
		a.AgentWorkspacePath = curWs
		if a.Agent != nil {
			if curID := a.Agent.SnapshotActiveSessionID(); curID != "" {
				if curSess := a.Agent.FindSession(curID); curSess != nil && curSess.BotID == "" {
					a.AgentActiveSessionID = curID
				}
			}
			a.agentSavedAgentID = a.Agent.ActiveAgentID
			a.agentSavedAgentType = a.Agent.ActiveAgentType
			a.agentSavedModel = a.Agent.ActiveModel
			a.agentSavedProvider = a.Agent.ActiveProvider
			a.agentSavedEffort = a.Agent.ReasoningEffort
			a.hasAgentSavedModel = true
		}
	} else if prevMode == ModeEditor {
		a.EditorWorkspacePath = curWs
	} else if prevMode == ModeStudio {
		if studioDir := studioForgeRoot(); studioDir != "" {
			a.StudioWorkspacePath = studioDir
		} else {
			a.StudioWorkspacePath = curWs
		}
		if a.Agent != nil {
			a.StudioActiveSessionID = a.Agent.SnapshotActiveSessionID()
		}
	}

	// Clean up active webviews from previous mode to guarantee zero idle background processes
	if prevMode == ModeStudio && mode != ModeStudio {
		a.closeStudioWebView()
		a.closeStudioNodeWebView()
	}
	if prevMode == ModeAgent && mode != ModeAgent {
		a.closeDeckViewer()
	}
	a.syncModeDrawerState(mode)
	a.ModelPaletteTargetBotID = ""
	a.Mode = mode
	if mode == ModeAgent {
		if normalizeWorkspaceKey(a.AgentWorkspacePath) != normalizeWorkspaceKey(curWs) {
			a.switchWorkspaceForMode(a.AgentWorkspacePath, true, prevMode)
		}
		gitTarget := a.AgentWorkspacePath
		if gitTarget == "" && a.Workspace != nil {
			gitTarget = a.Workspace.RootDir
		}
		if a.Git != nil && gitTarget != "" && normalizeWorkspaceKey(a.Git.Snapshot().RootDir) != normalizeWorkspaceKey(gitTarget) {
			a.Git.SetWorkspace(gitTarget)
		}
		if a.Agent != nil {
			if a.AgentWorkspacePath != "" {
				a.Agent.SetWorkspacePath(a.AgentWorkspacePath)
			}
			studioDir := studioForgeRoot()
			if a.AgentActiveSessionID != "" {
				if agSess := a.Agent.FindSession(a.AgentActiveSessionID); agSess != nil && agSess.BotID == "" && (studioDir == "" || !sameWorkspacePath(agSess.WorkspacePath, studioDir)) {
					a.Agent.SelectSession(a.AgentActiveSessionID)
				} else {
					a.AgentActiveSessionID = ""
				}
			}
			if a.AgentActiveSessionID == "" {
				if cur := a.Agent.ActiveSession(); cur != nil && (cur.BotID != "" || (studioDir != "" && sameWorkspacePath(cur.WorkspacePath, studioDir))) {
					// Never leak a Bot session into Agents mode: restore the most
					// recent non-bot, non-studio agent session instead.
					var fallback *agent.AgentSession
					for _, s := range a.Agent.AllSessions() {
						if s == nil || s.Archived || s.BotID != "" || s.ParentSessionID != "" {
							continue
						}
						if studioDir != "" && sameWorkspacePath(s.WorkspacePath, studioDir) {
							continue
						}
						if a.AgentWorkspacePath != "" && !sameWorkspacePath(s.WorkspacePath, a.AgentWorkspacePath) {
							continue
						}
						if fallback == nil || s.UpdatedAt.After(fallback.UpdatedAt) {
							fallback = s
						}
					}
					if fallback != nil {
						a.AgentActiveSessionID = fallback.ID
						a.Agent.SelectSession(fallback.ID)
					} else {
						a.Agent.ClearActiveSession()
					}
				}
				// Restore Agent Mode's own harness/model/provider/effort when
				// landing on the empty New Task screen so Bot Mode never leaks in.
				if a.AgentActiveSessionID == "" && a.hasAgentSavedModel {
					a.Agent.Lock()
					a.Agent.ActiveAgentID = a.agentSavedAgentID
					a.Agent.ActiveAgentType = a.agentSavedAgentType
					a.Agent.ActiveModel = a.agentSavedModel
					a.Agent.ActiveProvider = a.agentSavedProvider
					a.Agent.ReasoningEffort = a.agentSavedEffort
					a.Agent.Unlock()
				}
			}
		}
	} else if mode == ModeEditor {
		if normalizeWorkspaceKey(a.EditorWorkspacePath) != normalizeWorkspaceKey(curWs) {
			a.switchWorkspaceForMode(a.EditorWorkspacePath, true, prevMode)
		}
		if a.Git != nil && a.EditorWorkspacePath != "" && normalizeWorkspaceKey(a.Git.Snapshot().RootDir) != normalizeWorkspaceKey(a.EditorWorkspacePath) {
			a.Git.SetWorkspace(a.EditorWorkspacePath)
		}
	} else if mode == ModeStudio {
		studioDir := studioForgeRoot()
		if studioDir != "" {
			a.StudioWorkspacePath = studioDir
		}
		if normalizeWorkspaceKey(a.StudioWorkspacePath) != normalizeWorkspaceKey(curWs) {
			a.switchWorkspaceForMode(a.StudioWorkspacePath, true, prevMode)
		}
		if a.Agent != nil {
			if a.StudioWorkspacePath != "" {
				a.Agent.SetWorkspacePath(a.StudioWorkspacePath)
			}
			selected := false
			if a.StudioActiveSessionID != "" {
				if stSess := a.Agent.FindSession(a.StudioActiveSessionID); stSess != nil && (studioDir == "" || sameWorkspacePath(stSess.WorkspacePath, studioDir)) {
					a.Agent.SelectSession(a.StudioActiveSessionID)
					selected = true
				} else {
					a.StudioActiveSessionID = ""
				}
			}
			if !selected {
				// Pick most recent session belonging to Studio (~/.forge-ade), or start fresh.
				var studioSess *agent.AgentSession
				for _, s := range a.Agent.AllSessions() {
					if s != nil && !s.Archived && s.ParentSessionID == "" && studioDir != "" && sameWorkspacePath(s.WorkspacePath, studioDir) {
						if studioSess == nil || s.UpdatedAt.After(studioSess.UpdatedAt) {
							studioSess = s
						}
					}
				}
				if studioSess != nil {
					a.StudioActiveSessionID = studioSess.ID
					a.Agent.SelectSession(studioSess.ID)
				} else {
					a.Agent.ClearActiveSession()
				}
			}
		}
		if a.Studio != nil && a.Workspace != nil {
			a.Studio.SetWorkspace(a.Workspace.RootDir)
		}
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

func (a *AppUI) switchWorkspace(dir string) {
	a.switchWorkspaceInternal(dir, false)
}

func (a *AppUI) switchWorkspaceInternal(dir string, keepActiveSession bool) {
	a.switchWorkspaceForMode(dir, keepActiveSession, a.Mode)
}

func (a *AppUI) switchWorkspaceForMode(dir string, keepActiveSession bool, fromMode int) {
	rawDir := dir
	if !strings.HasPrefix(rawDir, "ssh://") {
		rawDir = agentsession.NormalizeWorkspacePath(dir)
	}

	prevWs := ""
	if a.Workspace != nil {
		prevWs = a.Workspace.RootDir
	}
	prevKey := normalizeWorkspaceKey(prevWs)
	newKey := normalizeWorkspaceKey(rawDir)

	if prevWs != "" && prevKey == newKey {
		if strings.HasPrefix(rawDir, "ssh://") && a.Workspace != nil && len(a.Workspace.Files) == 0 && !a.Workspace.IsRefreshing() {
			wsRef := a.Workspace
			go func() {
				wsRef.Refresh()
				a.runOnUI(func() {
					a.explorerTreeVersion = 0
					a.invalidateUI()
				})
			}()
		}
		if a.Window != nil {
			a.Window.Invalidate()
		}
		return
	}

	// 1. Stash outgoing workspace state (mode-isolated terminals and editor tabs)
	if a.WorkspaceTerminals == nil {
		a.WorkspaceTerminals = make(map[string]*terminal.TerminalState)
	}
	if a.EditorBottomWorkspaceTerminals == nil {
		a.EditorBottomWorkspaceTerminals = make(map[string]*terminal.TerminalState)
	}
	if a.AgentWorkspaceTerminals == nil {
		a.AgentWorkspaceTerminals = make(map[string]*terminal.TerminalState)
	}
	if a.WorkspaceEditorSnapshots == nil {
		a.WorkspaceEditorSnapshots = make(map[string]*editor.WorkspaceEditorSnapshot)
	}
	if prevWs != "" {
		if !a.ExplorerPinnedWorkspace && a.Editor != nil {
			a.WorkspaceEditorSnapshots[prevKey] = a.Editor.TakeSnapshot()
		}
		if fromMode == ModeEditor || a.EditorPaneOpen {
			if a.Terminal != nil {
				a.WorkspaceTerminals[prevKey] = a.Terminal
			}
			if a.EditorBottomTerminal != nil {
				a.EditorBottomWorkspaceTerminals[prevKey] = a.EditorBottomTerminal
			}
		}
		if fromMode != ModeEditor {
			if a.AgentTerminal != nil {
				a.AgentWorkspaceTerminals[prevKey] = a.AgentTerminal
			}
		}
	}

	// 2. Set up incoming workspace
	a.Workspace = workspace.NewWorkspaceState(rawDir)
	if a.Palette != nil {
		a.Palette.Workspace = a.Workspace
	}
	a.recordRecentWorkspace(rawDir)
	if rawDir != "" && rawDir != "/" {
		a.recordOpenWorkspace(rawDir)
	}
	if a.Engine != nil {
		a.Workspace.RemoteFS = a.Engine.RemoteFS
		if strings.HasPrefix(rawDir, "ssh://") {
			connID, _, _, _ := parseSSHWorkspaceURI(rawDir)
			if !a.Engine.IsSSHConnected(connID) {
				for _, cfg := range a.SSHSavedConfigs {
					if cfg.ID == connID {
						cfgCopy := cfg
						wsRef := a.Workspace
						go func() {
							_, _ = a.Engine.RemoteFS.Connect(cfgCopy)
							if wsRef != nil && wsRef.RootDir == rawDir {
								wsRef.Refresh()
							}
							a.runOnUI(func() {
								a.explorerTreeVersion = 0
								a.invalidateUI()
							})
						}()
						break
					}
				}
			} else {
				wsRef := a.Workspace
				go func() {
					if wsRef != nil && wsRef.RootDir == rawDir {
						wsRef.Refresh()
					}
					a.runOnUI(func() {
						a.explorerTreeVersion = 0
						a.invalidateUI()
					})
				}()
			}
		}
	}

	// 3. Restore or initialize editor state for new workspace when Explorer follows Agent
	hadEditorSnapshot := false
	if !a.ExplorerPinnedWorkspace {
		a.ExplorerWorkspace = a.Workspace
		if a.Editor != nil {
			a.Editor.WorkspaceDir = rawDir
			if a.Engine != nil {
				a.Editor.RemoteFS = a.Engine.RemoteFS
			}
			if snap, ok := a.WorkspaceEditorSnapshots[newKey]; ok && snap != nil {
				hadEditorSnapshot = true
				a.Editor.RestoreSnapshot(snap)
			} else {
				a.Editor.CloseAllForWorkspace(rawDir)
			}
		}
	}

	// 4. Update mode-specific active workspace & agent workspace
	if a.Mode == ModeEditor {
		a.EditorWorkspacePath = rawDir
	} else if a.Mode == ModeStudio {
		a.StudioWorkspacePath = rawDir
		if a.Studio != nil {
			a.Studio.SetWorkspace(rawDir)
		}
		if a.Agent != nil {
			a.Agent.SetWorkspacePath(rawDir)
		}
	} else {
		a.AgentWorkspacePath = rawDir
		if a.Engine != nil {
			a.Engine.WorkspaceRoot = rawDir
		}
		if a.Agent != nil {
			if !keepActiveSession {
				if sess := a.Agent.ActiveSession(); sess != nil && agentsession.NormalizeWorkspacePath(sess.WorkspacePath) != rawDir {
					a.Agent.ClearActiveSession()
				}
			}
			a.Agent.SetWorkspacePath(rawDir)
		}
		if a.Engine != nil && a.Engine.IPCDaemon != nil && a.Engine.IPCDaemon.Server() != nil {
			a.Engine.IPCDaemon.Server().SetWorkspace(rawDir)
		}
	}

	// 5. Restore or initialize mode-specific terminal state for new workspace
	if a.isEditorActive() {
		if existingTerm, ok := a.WorkspaceTerminals[newKey]; ok && existingTerm != nil {
			a.Terminal = existingTerm
		} else {
			ts := a.newWorkspaceTerminalState(rawDir)
			a.WorkspaceTerminals[newKey] = ts
			a.Terminal = ts
		}
		if existingBottom, ok := a.EditorBottomWorkspaceTerminals[newKey]; ok && existingBottom != nil {
			a.EditorBottomTerminal = existingBottom
		} else {
			ts := a.newWorkspaceTerminalState(rawDir)
			a.EditorBottomWorkspaceTerminals[newKey] = ts
			a.EditorBottomTerminal = ts
		}
	}
	if a.Mode != ModeEditor {
		if existingTerm, ok := a.AgentWorkspaceTerminals[newKey]; ok && existingTerm != nil {
			a.AgentTerminal = existingTerm
		} else {
			ts := a.newWorkspaceTerminalState(rawDir)
			a.AgentWorkspaceTerminals[newKey] = ts
			a.AgentTerminal = ts
		}
	}
	// Drop state bound to the old workspace so stale relative paths can never
	// render the wrong files against the new root.
	a.SelectedFile = ""
	a.SelectedDiffPath = ""
	a.SideFileTabs = nil
	a.ActiveSideFile = ""
	a.SideFilePreviewImage = ""
	a.SideFilePreviewMd = ""
	a.SideFileDiffMode = make(map[string]bool)
	a.FileSearchQuery = ""
	a.FileSearchHits = nil
	a.FileSearchBusy = false
	a.FileSearchReplaceOpen = false
	a.ContentHits = nil
	a.ContentHitsAt = ""
	a.SearchStatusMsg = ""
	a.ShowProjectSearch = false
	a.DeckFiles = nil
	a.DeckFilesScanned = false
	a.GitRemoteURL = ""
	a.gitRemoteRoot = ""
	a.gitRemoteLoading = false
	a.RuleFilesRoot = ""
	a.RuleFilesCache = nil
	a.PDFFileSize = 0
	a.PDFFileSizePath = ""
	a.closePdfViewer()
	a.closeDeckViewer()
	a.ShowThreadFind = false
	a.ThreadFindQuery = ""
	a.ThreadFindMatches = nil
	a.ShowTurnStatusCard = false
	a.ChangesSeenFileCount = 0
	a.ChangesCardCollapsed = nil
	a.ReviewFileIdx = 0
	a.LauncherWorktrees = nil
	a.ChatDiffCache.mu.Lock()
	a.ChatDiffCache.root = rawDir
	a.ChatDiffCache.additions = 0
	a.ChatDiffCache.deletions = 0
	a.ChatDiffCache.files = 0
	a.ChatDiffCache.lastRefresh = time.Time{}
	a.ChatDiffCache.mu.Unlock()

	// Re-point the living-memory brain at the new workspace (per-project
	// facts/digests/notes). SSH and empty workspaces have no local brain.
	if a.Engine != nil && a.Engine.AgentMgr != nil {
		if rawDir != "" && !strings.HasPrefix(rawDir, "ssh://") {
			if br, err := brain.Open(rawDir); err == nil {
				a.Engine.AgentMgr.SetBrain(br)
			} else {
				log.Printf("[app] brain open %s: %v", rawDir, err)
			}
		} else {
			a.Engine.AgentMgr.SetBrain(nil)
		}
	}

	if strings.HasPrefix(rawDir, "ssh://") {
		// Stop any active local filesystem watcher to prevent background CPU/RAM churn and descriptor leaks
		if a.Engine != nil {
			a.Engine.StopWatcher()
		}
		if a.Git != nil {
			a.Git = git.NewGitManagerLazy(nil, "", a.Git.OnFileSelect)
		}
		if a.Database != nil {
			a.Database.Workspace = a.Workspace
		}
		if !hadEditorSnapshot && a.isEditorActive() && a.Editor != nil && len(a.Editor.OpenTabPaths) == 0 {
			if first, ok := a.Workspace.FirstFile(); ok {
				a.SelectedFile = first.RelativePath
				_, _ = a.Editor.OpenFile(first.FullPath, first.RelativePath)
			}
		}
		if a.Window != nil {
			a.Window.Invalidate()
		}
		return
	}

	if a.Database != nil {
		a.Database.SetWorkspaceAndScan(a.Workspace)
	}
	if a.Git != nil {
		gitEng := a.Engine
		if rawDir == "" {
			gitEng = nil
		}
		a.Git = git.NewGitManagerLazy(gitEng, rawDir, a.Git.OnFileSelect)
		a.Git.OnNeedRedraw = func() {
			if a.Window != nil {
				a.Window.Invalidate()
			}
		}
		if rawDir != "" {
			go a.Git.Refresh()
		}
	}
	if rawDir != "" && a.Engine != nil {
		if a.Engine.MemoryMgr != nil {
			a.Engine.MemoryMgr.SetWorkspace(rawDir)
		}
		ws := a.Workspace
		ed := a.Editor
		gm := a.Git
		a.Engine.StartWatcher(rawDir, func() {
			if ws != nil {
				ws.Refresh()
			}
			if ed != nil {
				ed.ReloadAllCleanTabs()
			}
			if gm != nil {
				gm.Refresh()
			}
			if a.Window != nil {
				a.Window.Invalidate()
			}
		})
	} else if rawDir == "" && a.Engine != nil {
		a.Engine.StopWatcher()
	}
	if !hadEditorSnapshot && a.isEditorActive() && a.Editor != nil && len(a.Editor.OpenTabPaths) == 0 {
		if first, ok := a.Workspace.FirstFile(); ok {
			a.SelectedFile = first.RelativePath
			_, _ = a.Editor.OpenFile(first.FullPath, first.RelativePath)
		}
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// activeExplorerWorkspace returns the workspace state currently browsed by the
// Right Sidebar Explorer and Center Editor pane. When ExplorerPinnedWorkspace is
// false, it mirrors a.Workspace; when pinned to an independent project (e.g.,
// opening Project B while Agent A runs on Project A), it returns ExplorerWorkspace.
func (a *AppUI) activeExplorerWorkspace() *workspace.WorkspaceState {
	if a.ExplorerWorkspace != nil {
		return a.ExplorerWorkspace
	}
	return a.Workspace
}

// syncExplorerToAgentWorkspace unpins the Explorer/Editor workspace so it
// follows the active Agent workspace again.
func (a *AppUI) syncExplorerToAgentWorkspace() {
	agentWs := ""
	if a.Workspace != nil {
		agentWs = a.Workspace.RootDir
	}
	a.switchExplorerWorkspace(agentWs, false)
}

// switchExplorerWorkspace switches the Right Sidebar Explorer and Center Editor
// pane to dir without disturbing a.Workspace or any running Agent session.
func (a *AppUI) switchExplorerWorkspace(dir string, pin bool) {
	rawDir := dir
	if !strings.HasPrefix(rawDir, "ssh://") {
		rawDir = agentsession.NormalizeWorkspacePath(dir)
	}

	curWs := a.activeExplorerWorkspace()
	prevWs := ""
	if curWs != nil {
		prevWs = curWs.RootDir
	}
	prevKey := normalizeWorkspaceKey(prevWs)
	newKey := normalizeWorkspaceKey(rawDir)

	if prevWs != "" && prevKey == newKey {
		a.ExplorerPinnedWorkspace = pin
		if a.Window != nil {
			a.Window.Invalidate()
		}
		return
	}

	if a.WorkspaceEditorSnapshots == nil {
		a.WorkspaceEditorSnapshots = make(map[string]*editor.WorkspaceEditorSnapshot)
	}
	if prevWs != "" && a.Editor != nil {
		a.WorkspaceEditorSnapshots[prevKey] = a.Editor.TakeSnapshot()
	}

	var incoming *workspace.WorkspaceState
	if !pin && a.Workspace != nil && normalizeWorkspaceKey(a.Workspace.RootDir) == newKey {
		incoming = a.Workspace
	} else {
		incoming = workspace.NewWorkspaceState(rawDir)
		a.recordRecentWorkspace(rawDir)
		if rawDir != "" && rawDir != "/" {
			a.recordOpenWorkspace(rawDir)
		}
		if a.Engine != nil {
			incoming.RemoteFS = a.Engine.RemoteFS
			if strings.HasPrefix(rawDir, "ssh://") {
				connID, _, _, _ := parseSSHWorkspaceURI(rawDir)
				if !a.Engine.IsSSHConnected(connID) {
					for _, cfg := range a.SSHSavedConfigs {
						if cfg.ID == connID {
							cfgCopy := cfg
							go func() {
								_, _ = a.Engine.RemoteFS.Connect(cfgCopy)
								if a.activeExplorerWorkspace() == incoming {
									incoming.Refresh()
								}
								a.runOnUI(func() {
									a.explorerTreeVersion = 0
									a.invalidateUI()
								})
							}()
							break
						}
					}
				} else {
					go func() {
						if a.activeExplorerWorkspace() == incoming {
							incoming.Refresh()
						}
						a.runOnUI(func() {
							a.explorerTreeVersion = 0
							a.invalidateUI()
						})
					}()
				}
			}
		}
	}

	a.ExplorerWorkspace = incoming
	a.ExplorerPinnedWorkspace = pin
	a.explorerTreeRoot = ""
	a.explorerTreeVersion = 0
	a.SelectedFile = ""

	if a.Editor != nil {
		a.Editor.WorkspaceDir = rawDir
		if a.Engine != nil {
			a.Editor.RemoteFS = a.Engine.RemoteFS
		}
		if snap, ok := a.WorkspaceEditorSnapshots[newKey]; ok && snap != nil {
			a.Editor.RestoreSnapshot(snap)
		} else {
			a.Editor.CloseAllForWorkspace(rawDir)
		}
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// openEditorProjectSwitcher opens the project switcher targeting ONLY Editor Mode
// and the Git Client without touching Agent Mode's active workspace or chat session.
func (a *AppUI) openEditorProjectSwitcher() {
	a.ProjectSwitcherTarget = "editor"
	a.ProjectSwitcherQuery = ""
	a.projectSwitcherSelected = 0
	a.ShowProjectSwitcherModal = true
}

// switchEditorWorkspace updates the independent Editor & Git Client workspace
// without disturbing Agent Mode's active workspace or running chat sessions.
func (a *AppUI) switchEditorWorkspace(dir string) {
	rawDir := dir
	if !strings.HasPrefix(rawDir, "ssh://") {
		rawDir = agentsession.NormalizeWorkspacePath(dir)
	}
	if rawDir == "" {
		return
	}
	a.EditorWorkspacePath = rawDir
	a.switchExplorerWorkspace(rawDir, true)
	if a.Git != nil {
		a.Git.SetWorkspace(rawDir)
		a.Git.RefreshAsync()
	}
	a.loadGitRemoteURL()
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// openExplorerFolder opens a native folder picker for the Right Sidebar Explorer
// and pins the selected folder as the Explorer/Editor workspace.
func (a *AppUI) openExplorerFolder() {
	if a.Window == nil {
		return
	}
	win := a.Window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     "Open Folder in Explorer",
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnUI(func() {
			a.switchEditorWorkspace(paths[0])
		})
	}()
}

func (a *AppUI) openSettings(tab ...int) {
	if a.Mode != ModeSettings {
		a.PrevMode = a.Mode
	}
	a.Mode = ModeSettings
	if a.Settings != nil {
		a.Settings.IsOpen = true
		a.Settings.StatusMsg = ""
		if len(tab) > 0 {
			a.Settings.ActiveTab = tab[0]
		}
	}
}

func (a *AppUI) closeSettings() {
	if a.Settings != nil {
		a.Settings.IsOpen = false
		// Remember the last open tab so the next open lands on it.
		a.Settings.PersistSettingsTab(a.Settings.ActiveTab)
	}
	target := a.PrevMode
	if target == ModeSettings {
		target = ModeAgent
	}
	a.setMode(target)
}

func (a *AppUI) renderMainColumn(c *ui.Context) {
	if a.Mode != ModeStudio {
		// Enforce zero idle WebKit background processes when outside Studio Mode
		if a.StudioWebView != nil || a.StudioNodeWebView != nil {
			a.closeStudioWebView()
			a.closeStudioNodeWebView()
		}
	}

	if a.Mode == ModeSettings {
		a.renderSettingsScreen(c)
		return
	}
	if a.Mode == ModeStudio {
		tc := a.ThemeMgr.Colors()
		ui.Row(c).Grow(1).FillHeight().AlignItems(ui.Stretch).Background(tc.Chrome).Children(func() {
			if a.ShowRightDrawer && a.RightDrawerMaximized {
				a.renderRightDrawer(c)
			} else {
				ui.Column(c).Grow(1).FillHeight().Background(tc.Chrome).Children(func() {
					a.renderWorkspaceHeader(c)

					studioRow := ui.Row(c.Key("studio-rail-row")).Grow(1).AlignItems(ui.Stretch)
					studioRow.Children(func() {
						ui.Column(c).Grow(1).FillHeight().Padding(0).Children(func() {
							ui.Column(c).Grow(1).Fill().Background(tc.Canvas).
								BorderWidth(1, 0, 0, 0).BorderColor(tc.ToolbarBorder).Clip().Children(func() {
								a.renderStudioSurface(c)
							})
						})
					})
				})

				if a.ShowRightDrawer {
					maxRight := float32(750)
					if winW, _ := c.Size(); winW > 0 && winW*0.6 < maxRight {
						maxRight = winW * 0.6
					}
					LeftResizeHandle(c, &a.RightDrawerWidth, 280, maxRight, RightDrawerDefault)
					a.renderRightDrawer(c)
				}
			}
		})
		return
	}
	if a.Mode == ModeEditor {
		// CR-FORGE-UI-2026-02.1: Single flush-top 36px tab bar (no duplicate workspace header above editor tabs).
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
				a.renderEditorSurface(c)
			})

			a.renderStatusBar(c)
		})
		return
	}

	// Agent Mode multi-pane workspace: supports 1 (full), 2 (side-by-side),
	// 3 (left + 2 stacked right), or 4 (2×2 grid) full-featured Agent Chat panes
	// with drag-and-drop drop-zone splitting + collapsible right drawer.
	ui.Row(c).Grow(1).FillHeight().AlignItems(ui.Stretch).Children(func() {
		var splitIDs []string
		if !a.IsGitClientOpen && a.AgentViewMode == AgentViewChat {
			splitIDs = a.normalizedSplitSessions()
		}
		splitFile := ""
		if len(splitIDs) == 0 && a.AgentSplitFilePath != "" && !a.IsGitClientOpen && a.AgentViewMode == AgentViewChat {
			splitFile = a.AgentSplitFilePath
		}
		var orchData *orchBSPData
		if len(splitIDs) == 0 && splitFile == "" && !a.IsGitClientOpen && a.AgentViewMode == AgentViewChat {
			orchData = a.prepareBotOrchestratorBSP(c)
		}

		renderPrimaryPane := func() {
			tc := a.ThemeMgr.Colors()
			showWorkspaceHeader := a.IsGitClientOpen || (a.AgentViewMode != AgentViewBoard && a.AgentViewMode != AgentViewAutomations)
			ui.Column(c).Grow(1).FillHeight().Background(tc.Canvas).Children(func() {
				if showWorkspaceHeader {
					a.renderWorkspaceHeader(c)
				}

				mainRow := ui.Row(c.Key("primary-rail-row")).Grow(1).AlignItems(ui.Stretch)
				mainRow.Children(func() {
					// CR-01: Legacy second left rail (renderCollapsedLeftRail) removed.
					ui.Column(c).Grow(1).FillHeight().Padding(0).Children(func() {
						paneBody := ui.Column(c).Grow(1).Fill().Background(tc.Canvas).Clip()
						if a.IsGitClientOpen || a.AgentViewMode != AgentViewChat {
							paneBody.BorderWidth(1, 0, 0, 0).BorderColor(tc.ToolbarBorder)
						}
						paneBody.Children(func() {
							if a.ActiveRemoteMainTabID != "" && !a.IsGitClientOpen {
								a.renderRemoteMainPane(c)
							} else if a.EditorPaneOpen && !a.IsGitClientOpen {
								a.renderEditorMixPane(c)
							} else {
								a.renderAgentSurface(c)
							}
						})
					})
				})
			})
		}

		if a.ShowRightDrawer && a.RightDrawerMaximized {
			a.renderRightDrawer(c)
			return
		}
		if len(splitIDs) > 0 {
			a.renderMultiSplitWorkspace(c, a.ThemeMgr.Colors(), renderPrimaryPane)
		} else if splitFile != "" {
			half := float32(480)
			var avail float32
			if winW, _ := c.Size(); winW > 0 {
				avail = winW
				if a.ShowLeftSidebar {
					avail -= a.LeftSidebarWidth
				}
				if a.ShowRightDrawer && a.SideToolsPinned {
					avail -= a.RightDrawerWidth
				}
				if avail > 0 {
					half = avail / 2
					if half < 280 {
						half = 280
					}
				}
			}
			if a.AgentSplitWidth <= 0 {
				a.AgentSplitWidth = half
			} else if avail >= 680 {
				maxLeft := avail - 360
				if maxLeft < 280 {
					maxLeft = avail / 2
				}
				if a.AgentSplitWidth > maxLeft {
					a.AgentSplitWidth = maxLeft
				}
				if a.AgentSplitWidth < 280 {
					a.AgentSplitWidth = 280
				}
			}
			ui.Split(c, &a.AgentSplitWidth, func() {
				renderPrimaryPane()
			}, func() {
				a.renderSplitFilePane(c, a.ThemeMgr.Colors(), splitFile)
			}).SplitReset(half).Grow(1).FillHeight()
		} else if orchData != nil {
			var avail float32
			if winW, _ := c.Size(); winW > 0 {
				avail = winW
				if a.ShowLeftSidebar {
					avail -= a.LeftSidebarWidth
				}
				if a.ShowRightDrawer && a.SideToolsPinned {
					avail -= a.RightDrawerWidth
				}
			}
			defaultLeft := float32(440)
			if avail > 0 {
				defaultLeft = avail * 0.42
				if defaultLeft < 360 {
					defaultLeft = 360
				}
			}
			if a.OrchestratorSplitWidth <= 0 {
				a.OrchestratorSplitWidth = defaultLeft
			}
			if avail >= 800 {
				maxLeft := avail - 420
				if maxLeft < 360 {
					maxLeft = avail * 0.45
				}
				if a.OrchestratorSplitWidth > maxLeft {
					a.OrchestratorSplitWidth = maxLeft
				}
				if a.OrchestratorSplitWidth < 360 {
					a.OrchestratorSplitWidth = 360
				}
			}
			ui.Split(c, &a.OrchestratorSplitWidth, func() {
				renderPrimaryPane()
			}, func() {
				a.renderBotOrchestratorBSPGrid(c, a.ThemeMgr.Colors(), orchData)
			}).SplitReset(defaultLeft).Grow(1).FillHeight()
		} else {
			renderPrimaryPane()
		}

		if a.ShowRightDrawer {
			if a.SideToolsPinned {
				maxRight := float32(750)
				if winW, _ := c.Size(); winW > 0 && winW*0.6 < maxRight {
					maxRight = winW * 0.6
				}
				LeftResizeHandle(c, &a.RightDrawerWidth, 280, maxRight, RightDrawerDefault)
				a.renderRightDrawer(c)
			} else {
				// Floating rounded Side Tools Drawer positioned cleanly BELOW the 36px header.
				topOffset := WorkspaceTopBarHeight + 8
				rScrim := ui.Box(c.Key("right-drawer-scrim")).Absolute().
					Left(0).Top(WorkspaceTopBarHeight).Right(0).Bottom(0).
					Background(ui.RGBA(0, 0, 0, 0.10))
				if rScrim.Clicked() {
					a.ShowRightDrawer = false
					a.RightDrawerMaximized = false
				}
				dW := a.RightDrawerWidth
				if dW < 320 {
					dW = RightDrawerDefault
				}
				if winW, _ := c.Size(); winW > 0 && winW*0.58 < dW {
					dW = winW * 0.58
				}
				drawerTc := a.ThemeMgr.Colors()
				ui.Box(c.Key("right-floating-drawer")).Absolute().
					Right(10).Top(topOffset).Bottom(10).Width(dW).
					Radius(14).Background(drawerTc.Elevated).
					BorderWidth(1).BorderColor(drawerTc.BorderStrong).
					Shadow(-6, 10, 32, 0, ui.RGBA(0, 0, 0, 0.30)).Clip().
					Children(func() {
						a.renderRightDrawer(c)
					})
			}
		}
		// CR-03: Rightmost vertical icon strip (renderRightEdgeToolStrip) removed.
	})
}
