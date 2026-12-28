package ui

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/hasdev/forge-ade/app/native/pkg/board"
	"github.com/hasdev/forge-ade/app/native/pkg/palette"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/core/accounts"
	"github.com/hasdev/forge-ade/core/quota"
)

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
		{ID: "studio-mode", Label: "Switch to Studio Mode", Detail: "Universal Creative Canvas, Paint Studio & Artifact Vault", Shortcut: "⌘5", Run: func() { a.setMode(ModeStudio) }},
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
	a.refreshAllGrokQuotasAsync()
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
	a.refreshAllGrokQuotasAsync()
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

// refreshAllGrokQuotasAsync refreshes live quota data for all signed-in Grok Build accounts.
func (a *AppUI) refreshAllGrokQuotasAsync() {
	if a.Engine == nil || a.Engine.AccountsMgr == nil {
		return
	}
	mgr := a.Engine.AccountsMgr
	for _, acc := range mgr.List(accounts.ProviderGrok) {
		if acc.SignedIn && a.AccountQuotaCheckingID != acc.ID {
			a.refreshGrokQuotaAsync(mgr, acc, false)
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
