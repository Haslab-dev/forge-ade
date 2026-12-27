package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/terminal"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/remotefs"
)

const sshSavedHostsFile = "ssh_saved_hosts.json"

// parseSSHWorkspaceURI parses a ssh://<connID>/<remotePath> URI into its components.
func buildRemoteWorkspaceURI(connID, remotePath string) string {
	p := strings.TrimSpace(remotePath)
	if p == "" {
		p = "/"
	} else if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if p != "/" {
		p = strings.TrimRight(p, "/")
	}
	return fmt.Sprintf("ssh://%s%s", connID, p)
}

// openRemoteTerminal spawns the ssh client in the main pane so it stays open
// across workspace and agent-tab switches.
func (a *AppUI) openRemoteTerminal() {
	a.openRemoteTerminalPath("")
}

func (a *AppUI) openRemoteTerminalPath(targetURI string) {
	a.openRemoteMainShell(targetURI, nil)
}

func (a *AppUI) openRemoteMainShell(targetURI string, cfgOverride *remotefs.SSHConfig) {
	if a.Engine == nil || a.Engine.RemoteFS == nil {
		return
	}
	uri := targetURI
	if uri == "" {
		if cfgOverride != nil && cfgOverride.ID != "" {
			uri = buildRemoteWorkspaceURI(cfgOverride.ID, cfgOverride.RemotePath)
		} else if ws := a.activeExplorerWorkspace(); ws != nil {
			uri = ws.RootDir
		} else if a.Workspace != nil {
			uri = a.Workspace.RootDir
		}
	}
	if uri == "" && cfgOverride == nil {
		a.queueToast(ui.Toast{Title: "Remote Shell", Description: "No SSH host selected", Type: "warning"})
		return
	}

	var prog string
	var args, env []string
	title := "SSH"

	existingForURI := 0
	if uri != "" {
		normTarget := normalizeWorkspaceKey(uri)
		for _, rt := range a.RemoteMainTabs {
			if normalizeWorkspaceKey(rt.URI) == normTarget {
				existingForURI++
			}
		}
	}
	tabSuffix := ""
	if existingForURI > 0 {
		tabSuffix = fmt.Sprintf("t%d", time.Now().UnixNano())
	}

	if uri != "" {
		_, remPath, displayHost, folder := parseSSHWorkspaceURI(uri)
		if host := a.resolveSSHDisplayHost(displayHost); host != "" {
			title = host
		} else if folder != "" && folder != "remote-root" {
			title = folder
		} else if displayHost != "" {
			title = displayHost
		}
		if client, parsedPath, ok := a.Engine.RemoteFS.ParseRemotePath(uri); ok && client != nil {
			prog, args, env = client.SSHCommandForSession(parsedPath, tabSuffix)
		} else if cfgOverride == nil {
			connID, _, _, _ := parseSSHWorkspaceURI(uri)
			for i := range a.SSHSavedConfigs {
				if a.SSHSavedConfigs[i].ID == connID {
					c := a.SSHSavedConfigs[i]
					if remPath != "" {
						c.RemotePath = remPath
					}
					cfgOverride = &c
					break
				}
			}
		}
	}

	if prog == "" && cfgOverride != nil {
		if client := a.Engine.RemoteFS.GetClient(cfgOverride.ID); client != nil {
			prog, args, env = client.SSHCommandForSession(cfgOverride.RemotePath, tabSuffix)
		} else {
			prog, args = buildFallbackSSHArgs(*cfgOverride)
		}
		if cfgOverride.Host != "" {
			title = cfgOverride.Host
		}
	}

	if prog == "" {
		a.queueToast(ui.Toast{Title: "Could not open remote shell", Description: "Missing SSH host or connection details", Type: "error"})
		return
	}

	if a.RemoteTerminal == nil {
		a.RemoteTerminal = terminal.NewTerminalStateDeferred("")
	}

	fullCmd := append([]string{prog}, args...)

	// Allow multiple SSH terminal tabs for the same host; number subsequent tabs cleanly.
	tabTitle := title
	if uri != "" {
		normTarget := normalizeWorkspaceKey(uri)
		existingCount := 0
		for _, rt := range a.RemoteMainTabs {
			if normalizeWorkspaceKey(rt.URI) == normTarget {
				existingCount++
			}
		}
		if existingCount > 0 {
			tabTitle = fmt.Sprintf("%s · %d", title, existingCount+1)
		}
	}

	newTab, err := a.RemoteTerminal.NewTabCustom(tabTitle, uri, fullCmd, env)
	if err != nil || newTab == nil {
		desc := "unable to start remote shell"
		if err != nil {
			desc = err.Error()
		}
		a.queueToast(ui.Toast{Title: "Could not open remote shell", Description: desc, Type: "error"})
		return
	}

	var cfgCopy *remotefs.SSHConfig
	if cfgOverride != nil {
		c := *cfgOverride
		cfgCopy = &c
	}
	rtID := fmt.Sprintf("remote-term-%d", newTab.ID)
	rt := RemoteMainTab{
		ID:            rtID,
		Title:         tabTitle,
		URI:           uri,
		SessionID:     newTab.ID,
		SessionSuffix: tabSuffix,
		Config:        cfgCopy,
	}
	a.RemoteMainTabs = append(a.RemoteMainTabs, rt)
	a.ActiveRemoteMainTabID = rtID
	a.EditorPaneOpen = false
	a.invalidateUI()
}

func (a *AppUI) activateRemoteMainTab(id string) {
	for _, rt := range a.RemoteMainTabs {
		if rt.ID == id {
			a.ActiveRemoteMainTabID = id
			a.EditorPaneOpen = false
			if a.RemoteTerminal != nil {
				a.selectTerminalSessionByID(a.RemoteTerminal, rt.SessionID)
			}
			a.invalidateUI()
			return
		}
	}
}

func (a *AppUI) closeRemoteMainTab(id string) {
	idx := -1
	var sessionID int
	for i, rt := range a.RemoteMainTabs {
		if rt.ID == id {
			idx = i
			sessionID = rt.SessionID
			break
		}
	}
	if idx < 0 {
		return
	}
	if a.RemoteTerminal != nil && sessionID > 0 {
		tabs, _ := a.RemoteTerminal.SnapshotTabs()
		for ti, t := range tabs {
			if t.ID == sessionID {
				a.RemoteTerminal.CloseTab(ti)
				break
			}
		}
	}
	a.RemoteMainTabs = append(a.RemoteMainTabs[:idx], a.RemoteMainTabs[idx+1:]...)
	if a.ActiveRemoteMainTabID == id {
		if len(a.RemoteMainTabs) > 0 {
			nextIdx := idx
			if nextIdx >= len(a.RemoteMainTabs) {
				nextIdx = len(a.RemoteMainTabs) - 1
			}
			a.ActiveRemoteMainTabID = a.RemoteMainTabs[nextIdx].ID
			if a.RemoteTerminal != nil {
				a.selectTerminalSessionByID(a.RemoteTerminal, a.RemoteMainTabs[nextIdx].SessionID)
			}
		} else {
			a.ActiveRemoteMainTabID = ""
		}
	}
	a.invalidateUI()
}

func (a *AppUI) renderRemoteMainPane(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	if a.RemoteTerminal == nil {
		ui.Column(c.Key("remote-main-terminal-empty")).Fill().Background(tc.Canvas).Center().Children(func() {
			ui.Text(c, "Remote terminal initializing...").FontSize(12).TextColor(tc.TextMuted)
		})
		return
	}
	var activeTab *RemoteMainTab
	for i := range a.RemoteMainTabs {
		if a.RemoteMainTabs[i].ID == a.ActiveRemoteMainTabID {
			a.selectTerminalSessionByID(a.RemoteTerminal, a.RemoteMainTabs[i].SessionID)
			activeTab = &a.RemoteMainTabs[i]
			break
		}
	}
	activeURI := ""
	tabTitle := "SSH"
	if activeTab != nil {
		activeURI = activeTab.URI
		if activeTab.Title != "" {
			tabTitle = activeTab.Title
		}
	}
	isExited := a.RemoteTerminal.IsExited()
	ui.Column(c.Key("remote-main-terminal-" + a.ActiveRemoteMainTabID)).Grow(1).FillHeight().Background(tc.Canvas).Children(func() {
		// Slim contextual toolbar for Remote SSH Main Pane.
		ui.Row(c.Key("remote-main-toolbar")).Height(30).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			Background(tc.Surface).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
			dotColor := tc.Success
			if isExited {
				dotColor = tc.Error
			}
			ui.Box(c).Size(7, 7).Radius(4).Background(dotColor)
			ui.Text(c, tabTitle).FontSize(11).FontWeight(600).TextColor(tc.Text).SingleLine()
			if activeURI != "" {
				_, remPath, _, _ := parseSSHWorkspaceURI(activeURI)
				if remPath != "" {
					ui.Text(c, remPath).FontSize(10.5).Font(theme.FontMono).TextColor(tc.TextMuted).Grow(1).SingleLine()
				} else {
					ui.Box(c).Grow(1)
				}
			} else {
				ui.Box(c).Grow(1)
			}
			rtAction := func(key string, ic *ui.SVG, label string, onClick func()) {
				btn := ui.Row(c.Key("rt-tb-"+key)).Height(22).Radius(5).Padding(0, 7).Gap(4).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				btn.Children(func() {
					ui.Icon(c, ic).Width(11).Height(11).TextColor(tc.IconMuted)
					if label != "" {
						ui.Text(c, label).FontSize(10.5).TextColor(tc.TextMuted)
					}
				})
				if btn.Hovered() {
					btn.Background(tc.ToolbarControlHover)
				}
				if btn.Clicked() {
					onClick()
				}
			}
			rtAction("new", icons.TablerPlus, "New Tab", func() {
				var cfg *remotefs.SSHConfig
				if activeTab != nil {
					cfg = activeTab.Config
				}
				a.openRemoteMainShell(activeURI, cfg)
			})
			rtAction("snippets", icons.TablerCode, "Snippets", func() {
				a.OpenTerminalSnippetsModal(a.RemoteTerminal.ActiveSessionID, "", "")
			})
			rtAction("urls", icons.TablerExternalLink, "URLs", func() {
				a.OpenTerminalURLModal(a.RemoteTerminal.VisibleURLs())
			})
			if activeURI != "" {
				rtAction("sftp", icons.TablerUpload, "SFTP", func() {
					_, remPath, _, _ := parseSSHWorkspaceURI(activeURI)
					a.OpenRemoteFileUploader(remPath)
				})
			}
			rtAction("disconnect", icons.TablerUnplug, "Disconnect", func() {
				a.DisconnectSSH()
			})
		})

		if isExited {
			ui.Row(c.Key("remote-term-disconnected-bar")).Height(34).Padding(0, 12).Gap(8).
				AlignItems(ui.Center).Background(tc.Error.Alpha(0.1)).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Error.Alpha(0.3)).Children(func() {
				ui.Icon(c, icons.TablerAlertTriangle).Width(14).Height(14).TextColor(tc.Error)
				ui.Text(c, "SSH session exited").FontSize(12).FontWeight(500).TextColor(tc.Text).Grow(1)
				closeTabBtn := ui.Row(c.Key("remote-term-close-tab-btn")).Height(24).Radius(5).Padding(0, 10).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1).BorderColor(tc.Border)
				closeTabBtn.Children(func() {
					ui.Text(c, "Close Tab").FontSize(11).TextColor(tc.Text)
				})
				if closeTabBtn.Clicked() && activeTab != nil {
					a.closeRemoteMainTab(activeTab.ID)
				}
				reconnBtn := ui.Row(c.Key("remote-term-reconnect-btn")).Height(24).Radius(5).Padding(0, 10).Gap(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.Accent).Children(func() {
					ui.Icon(c, icons.TablerRefresh).Width(12).Height(12).TextColor(tc.Surface)
					ui.Text(c, "Reconnect").FontSize(11).FontWeight(600).TextColor(tc.Surface)
				})
				if reconnBtn.Clicked() {
					if activeURI != "" {
						a.ReconnectSSHForURI(activeURI)
					} else if activeTab != nil && activeTab.Config != nil {
						_ = a.RemoteTerminal.Restart()
					}
				}
			})
		}
		a.renderTerminal(c, a.RemoteTerminal)
	})
}

func buildFallbackSSHArgs(cfg remotefs.SSHConfig) (string, []string) {
	userHost := cfg.Host
	if cfg.User != "" {
		userHost = fmt.Sprintf("%s@%s", cfg.User, cfg.Host)
	}
	portStr := strconv.Itoa(cfg.Port)
	if cfg.Port <= 0 {
		portStr = "22"
	}
	args := []string{"-p", portStr, "-o", "StrictHostKeyChecking=accept-new"}
	if cfg.KeyPath != "" && cfg.AuthType == "key_file" {
		kp := cfg.KeyPath
		if strings.HasPrefix(kp, "~/") {
			home, _ := os.UserHomeDir()
			kp = filepath.Join(home, kp[2:])
		}
		args = append(args, "-i", kp)
	}
	args = append(args, userHost)
	if cfg.RemotePath != "" && cfg.RemotePath != "/" {
		args = append(args, "-t", fmt.Sprintf("cd %s && exec $SHELL -l", quoteRemotePath(cfg.RemotePath)))
	}
	return "ssh", args
}

func parseSSHWorkspaceURI(uri string) (connID, remotePath, displayHost, folderName string) {
	if !strings.HasPrefix(uri, "ssh://") {
		return "", uri, "", filepath.Base(uri)
	}
	trimmed := strings.TrimPrefix(uri, "ssh://")
	slashIdx := strings.Index(trimmed, "/")
	if slashIdx != -1 {
		connID = trimmed[:slashIdx]
		remotePath = trimmed[slashIdx:]
	} else {
		connID = trimmed
		remotePath = "/"
	}
	folderName = filepath.Base(remotePath)
	if folderName == "." || folderName == "/" || folderName == "" {
		folderName = "remote-root"
	}
	displayHost = connID
	return connID, remotePath, displayHost, folderName
}

// OpenSSHModal opens the SSH Connection dialog and resets/initializes form fields.
func (a *AppUI) OpenSSHModal() {
	a.ShowSSHModal = true
	a.ShowSSHQuickMenu = false
	a.SSHErrorMsg = ""
	a.SSHIsConnecting = false
	// Reopening (or resetting) the modal invalidates any in-flight connect:
	// its goroutine abandons save/switch when the generation moved on.
	a.sshConnectGen++
	a.sshSFTPBusyID = ""
	a.LoadSavedSSHConfigs()

	if len(a.SSHSavedConfigs) > 0 && a.SSHSelectedConfigID == "" {
		a.LoadSSHConfig(a.SSHSavedConfigs[0])
	} else if a.SSHHost == "" {
		a.ResetSSHForm()
	}

	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// ResetSSHForm clears input fields for a new host connection.
func (a *AppUI) ResetSSHForm() {
	a.SSHSelectedConfigID = ""
	a.SSHLabel = ""
	a.SSHHost = ""
	a.SSHPort = 22
	a.SSHPortText = "22"
	a.SSHUser = ""
	a.SSHAuthType = "key_file"
	a.SSHKeyPath = "~/.ssh/id_ed25519"
	a.SSHKeyPassphrase = ""
	a.SSHPassword = ""
	a.SSHRemotePath = ""
	a.SSHErrorMsg = ""
	a.SSHIsConnecting = false
	// Starting over abandons any in-flight connect for the old form values.
	a.sshConnectGen++
	a.sshSFTPBusyID = ""
}

// LoadSSHConfig populates form fields from a saved profile.
func (a *AppUI) LoadSSHConfig(cfg remotefs.SSHConfig) {
	a.SSHSelectedConfigID = cfg.ID
	a.SSHLabel = cfg.Label
	a.SSHHost = cfg.Host
	if cfg.Port > 0 {
		a.SSHPort = cfg.Port
	} else {
		a.SSHPort = 22
	}
	a.SSHPortText = strconv.Itoa(a.SSHPort)
	a.SSHUser = cfg.User
	if cfg.AuthType != "" {
		a.SSHAuthType = cfg.AuthType
	} else {
		a.SSHAuthType = "key_file"
	}
	if cfg.KeyPath != "" {
		a.SSHKeyPath = cfg.KeyPath
	} else {
		a.SSHKeyPath = "~/.ssh/id_ed25519"
	}
	a.SSHKeyPassphrase = cfg.KeyPassphrase
	a.SSHPassword = cfg.Password
	if cfg.RemotePath != "" {
		a.SSHRemotePath = cfg.RemotePath
	} else {
		a.SSHRemotePath = "/var/www"
	}
	a.SSHErrorMsg = ""
}

// sshStoragePath returns the JSON storage location for saved SSH configs.
func (a *AppUI) sshStoragePath() string {
	if a.Engine != nil && a.Engine.DataDir != "" {
		return filepath.Join(a.Engine.DataDir, sshSavedHostsFile)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".forge-ade", sshSavedHostsFile)
}

// LoadSavedSSHConfigs reads saved host profiles from disk.
func (a *AppUI) LoadSavedSSHConfigs() {
	filePath := a.sshStoragePath()
	data, err := os.ReadFile(filePath)
	if err != nil {
		return
	}
	var list []remotefs.SSHConfig
	if err := json.Unmarshal(data, &list); err == nil {
		a.SSHSavedConfigs = list
	}
	// The store holds plaintext passwords and key passphrases: repair files
	// written by older builds with world-readable permissions.
	if info, statErr := os.Stat(filePath); statErr == nil && info.Mode().Perm() != 0600 {
		_ = os.Chmod(filePath, 0600)
	}
}

// PersistSavedSSHConfigs writes saved host profiles to disk. The JSON stores
// plaintext secrets (passwords, key passphrases), so it is written
// owner-only: 0600 on the file, 0700 on the directory.
func (a *AppUI) PersistSavedSSHConfigs() {
	filePath := a.sshStoragePath()
	_ = os.MkdirAll(filepath.Dir(filePath), 0700)
	data, err := json.MarshalIndent(a.SSHSavedConfigs, "", "  ")
	if err == nil {
		_ = os.WriteFile(filePath, data, 0600)
	}
}

// SaveSSHConfig adds or updates a saved profile, deduplicating identical host+user+port+path entries.
func (a *AppUI) SaveSSHConfig(cfg remotefs.SSHConfig) {
	normPath := strings.TrimRight(strings.TrimSpace(cfg.RemotePath), "/")
	if normPath == "" {
		normPath = "/"
	}
	updated := make([]remotefs.SSHConfig, 0, len(a.SSHSavedConfigs)+1)
	for _, c := range a.SSHSavedConfigs {
		if c.ID == cfg.ID {
			continue
		}
		cPath := strings.TrimRight(strings.TrimSpace(c.RemotePath), "/")
		if cPath == "" {
			cPath = "/"
		}
		if strings.EqualFold(c.Host, cfg.Host) && c.Port == cfg.Port && c.User == cfg.User && cPath == normPath {
			continue
		}
		updated = append(updated, c)
	}
	updated = append([]remotefs.SSHConfig{cfg}, updated...)
	a.SSHSavedConfigs = updated
	a.PersistSavedSSHConfigs()
}

// DeleteSSHConfig removes a profile from saved hosts and cleans up any
// sidebar workspaces/sessions bound to that host so it does not reappear.
func (a *AppUI) DeleteSSHConfig(id string) {
	updated := make([]remotefs.SSHConfig, 0, len(a.SSHSavedConfigs))
	for _, c := range a.SSHSavedConfigs {
		if c.ID != id {
			updated = append(updated, c)
		}
	}
	a.SSHSavedConfigs = updated
	a.PersistSavedSSHConfigs()
	if a.SSHSelectedConfigID == id {
		a.ResetSSHForm()
	}
	if id != "" {
		if a.Engine != nil {
			_ = a.Engine.DisconnectSSH(id)
		}
		a.closeWorkspaceSSHTerminals(map[string]bool{id: true})
		var closeTabIDs []string
		for _, rt := range a.RemoteMainTabs {
			rtConn, _, _, _ := parseSSHWorkspaceURI(rt.URI)
			if rtConn == id || (rt.Config != nil && rt.Config.ID == id) {
				closeTabIDs = append(closeTabIDs, rt.ID)
			}
		}
		for _, tid := range closeTabIDs {
			a.closeRemoteMainTab(tid)
		}
		hostPrefix := "ssh://" + id
		matchesHost := func(ws string) bool {
			return ws == hostPrefix || strings.HasPrefix(ws, hostPrefix+"/")
		}
		var toRemove []string
		for _, p := range a.RecentWorkspaces {
			if matchesHost(p) {
				toRemove = append(toRemove, p)
			}
		}
		for _, p := range a.OpenWorkspaces {
			if matchesHost(p) {
				toRemove = append(toRemove, p)
			}
		}
		if a.Agent != nil {
			for _, s := range a.Agent.AllSessions() {
				if s != nil && matchesHost(s.WorkspacePath) {
					toRemove = append(toRemove, s.WorkspacePath)
				}
			}
		}
		seen := make(map[string]bool, len(toRemove))
		for _, ws := range toRemove {
			if seen[ws] {
				continue
			}
			seen[ws] = true
			a.deleteWorkspaceGroup(nil, resolveProjectName(ws), ws)
		}
	}
}

// ConnectCurrentSSH initiates connection using the current form values.
// A generation counter guards the goroutine: cancelling or reopening the
// modal invalidates in-flight results (no save, no workspace switch), and a
// re-entrant click while a connect is running is ignored.
func (a *AppUI) ConnectCurrentSSH() {
	if a.SSHIsConnecting {
		return // a connect is already in flight
	}
	if strings.TrimSpace(a.SSHHost) == "" || strings.TrimSpace(a.SSHUser) == "" {
		a.SSHErrorMsg = "Host and Username are required."
		return
	}

	// Port validation: an unparsable port is surfaced instead of silently
	// keeping the previous value.
	port := 22
	if txt := strings.TrimSpace(a.SSHPortText); txt != "" {
		parsed, parseErr := strconv.Atoi(txt)
		if parseErr != nil || parsed <= 0 || parsed > 65535 {
			a.queueToast(ui.Toast{
				Title:       "Invalid Port",
				Description: fmt.Sprintf("“%s” is not a valid port (1–65535). Fix it and connect again.", txt),
				Type:        "error",
			})
			return
		}
		port = parsed
		a.SSHPort = parsed
	}

	lbl := strings.TrimSpace(a.SSHLabel)
	if lbl == "" {
		lbl = fmt.Sprintf("%s@%s", strings.TrimSpace(a.SSHUser), strings.TrimSpace(a.SSHHost))
	}
	remPath := strings.TrimSpace(a.SSHRemotePath)
	if remPath == "" {
		remPath = "/"
	}
	host := strings.TrimSpace(a.SSHHost)
	user := strings.TrimSpace(a.SSHUser)

	configID := a.SSHSelectedConfigID
	if configID == "" {
		normPath := strings.TrimRight(remPath, "/")
		if normPath == "" {
			normPath = "/"
		}
		for _, existing := range a.SSHSavedConfigs {
			exPath := strings.TrimRight(strings.TrimSpace(existing.RemotePath), "/")
			if exPath == "" {
				exPath = "/"
			}
			if strings.EqualFold(existing.Host, host) && existing.Port == port && existing.User == user && exPath == normPath {
				configID = existing.ID
				break
			}
		}
	}
	if configID == "" {
		configID = fmt.Sprintf("ssh-%d", time.Now().UnixNano())
	}

	cfg := remotefs.SSHConfig{
		ID:            configID,
		Label:         lbl,
		Host:          host,
		Port:          port,
		User:          user,
		AuthType:      a.SSHAuthType,
		Password:      a.SSHPassword,
		KeyPath:       strings.TrimSpace(a.SSHKeyPath),
		KeyPassphrase: a.SSHKeyPassphrase,
		RemotePath:    remPath,
	}

	a.startSSHConnect(cfg, func(status *remotefs.ConnectionStatus) {
		// Save profile and open an SSH shell terminal session directly in the main pane
		// (instead of popping open the right sidebar SSH folder).
		a.SaveSSHConfig(cfg)
		remoteURI := buildRemoteWorkspaceURI(status.ID, status.RemotePath)
		a.ShowSSHModal = false
		if a.Mode != ModeAgent {
			a.setMode(ModeAgent)
		}
		a.IsGitClientOpen = false
		a.EditorPaneOpen = false
		a.AgentViewMode = AgentViewChat
		a.openRemoteMainShell(remoteURI, &cfg)
	})
}

// startSSHConnect runs Engine.ConnectSSH off the UI thread and publishes the
// result through runOnUI. onConnected (UI thread) runs only when the connect
// succeeded AND the generation captured at start is still current.
func (a *AppUI) startSSHConnect(cfg remotefs.SSHConfig, onConnected func(status *remotefs.ConnectionStatus)) {
	if a.SSHIsConnecting {
		return
	}
	if a.Engine == nil {
		a.SSHErrorMsg = "Engine unavailable — cannot connect."
		a.invalidateUI()
		return
	}
	a.SSHIsConnecting = true
	a.SSHErrorMsg = ""
	a.sshConnectGen++
	gen := a.sshConnectGen
	a.invalidateUI()

	go func() {
		status, err := a.Engine.ConnectSSH(cfg)
		a.runOnUI(func() {
			if gen != a.sshConnectGen {
				// Modal was cancelled/reopened while connecting: abandon the
				// result entirely (no save, no switch, no error surface).
				return
			}
			a.SSHIsConnecting = false
			switch {
			case err != nil:
				// Includes TOFU host-key mismatch text from core/remotefs,
				// which names the pinned-key file to delete.
				a.SSHErrorMsg = err.Error()
			case status == nil || !status.Connected:
				errMsg := "Failed to connect to remote SSH server."
				if status != nil && status.Error != "" {
					errMsg = status.Error
				}
				a.SSHErrorMsg = errMsg
			default:
				if onConnected != nil {
					onConnected(status)
				}
			}
			a.invalidateUI()
		})
	}()
}

// connectAndOpenSFTP backs the saved-host SFTP buttons: uploads always run
// against the ACTIVE connection, so a non-active host connects first and the
// uploader only opens on success.
func (a *AppUI) connectAndOpenSFTP(cfg remotefs.SSHConfig) {
	if a.sshSFTPBusyID != "" {
		return // a connect-then-upload chain is already running
	}
	if a.sshHostActive(cfg) {
		a.ShowSSHModal = false
		a.OpenRemoteFileUploader(cfg.RemotePath)
		return
	}
	if a.SSHIsConnecting || a.Engine == nil {
		return
	}
	a.sshSFTPBusyID = cfg.ID
	a.LoadSSHConfig(cfg)
	a.startSSHConnect(cfg, func(status *remotefs.ConnectionStatus) {
		a.sshSFTPBusyID = ""
		a.SaveSSHConfig(cfg)
		remoteURI := buildRemoteWorkspaceURI(status.ID, status.RemotePath)
		a.ShowSSHModal = false
		if a.Mode != ModeAgent {
			a.setMode(ModeAgent)
		}
		a.ExplorerPinnedWorkspace = false
		a.ShowRightDrawer = true
		a.pickDrawerPaneSingleton(RightTabFiles, "Explorer")
		a.switchWorkspace(remoteURI)
		a.OpenRemoteFileUploader(cfg.RemotePath)
	})
}

// sshHostActive reports whether the saved host owns the active remote
// workspace connection.
func (a *AppUI) sshHostActive(cfg remotefs.SSHConfig) bool {
	root := ""
	if a.Workspace != nil {
		root = a.Workspace.RootDir
	}
	if !strings.HasPrefix(root, "ssh://") {
		return false
	}
	connID, _, _, _ := parseSSHWorkspaceURI(root)
	return connID != "" && connID == cfg.ID
}

// cancelSSHModal dismisses the connection dialog and abandons any in-flight
// connect by bumping the generation counter.
func (a *AppUI) cancelSSHModal() {
	a.ShowSSHModal = false
	a.sshConnectGen++
	a.sshSFTPBusyID = ""
	if !a.SSHIsConnecting {
		return
	}
	// The in-flight goroutine will abandon its result; clear the spinner now.
	a.SSHIsConnecting = false
	a.invalidateUI()
}

// quoteRemotePath single-quotes a remote path for POSIX shells so spaces and
// metacharacters survive the ssh command line ('\' escaping included).
func quoteRemotePath(p string) string {
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// ReconnectSSH re-establishes the active remote SSH workspace connection
// if the network was dropped or disconnected, refreshing the explorer
// and restarting any dead terminal tabs.
func (a *AppUI) ReconnectSSH() {
	targetURI := ""
	if a.Workspace != nil && strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
		targetURI = a.Workspace.RootDir
	} else if a.ActiveRemoteMainTabID != "" {
		for _, rt := range a.RemoteMainTabs {
			if rt.ID == a.ActiveRemoteMainTabID && strings.HasPrefix(rt.URI, "ssh://") {
				targetURI = rt.URI
				break
			}
		}
	}
	a.ReconnectSSHForURI(targetURI)
}

// ReconnectSSHForURI re-establishes the SSH connection for targetURI and
// restarts any dead terminal tabs in-place without creating duplicate tabs.
func (a *AppUI) ReconnectSSHForURI(targetURI string) {
	if a.Engine == nil || !strings.HasPrefix(targetURI, "ssh://") {
		return
	}
	connID, _, displayHost, _ := parseSSHWorkspaceURI(targetURI)
	if connID == "" {
		return
	}
	if friendly := a.resolveSSHDisplayHost(connID); friendly != "" {
		displayHost = friendly
	}
	a.queueToast(ui.Toast{Title: "Reconnecting SSH...", Description: fmt.Sprintf("Connecting to %s", displayHost), Type: "info"})
	go func() {
		status, err := a.Engine.ReconnectSSH(connID)
		a.runOnUI(func() {
			if err != nil {
				a.queueToast(ui.Toast{Title: "SSH Reconnect Failed", Description: err.Error(), Type: "error"})
				return
			}
			a.queueToast(ui.Toast{Title: "SSH Reconnected", Description: fmt.Sprintf("Connected to %s — resuming terminal session", status.Host), Type: "success"})
			if a.Workspace != nil && sameWorkspacePath(a.Workspace.RootDir, targetURI) {
				wsRef := a.Workspace
				go func() {
					wsRef.Refresh()
					a.runOnUI(func() {
						a.explorerTreeVersion = 0
						a.invalidateUI()
					})
				}()
			}

			// Re-attach any open remote terminals (RemoteMainTabs, Editor terminal tabs,
			// and Bottom terminal) in-place using fresh SSH commands so tmux resumes
			// without sharing/leaking the main-pane RemoteMainTabs tmux session.
			if a.Engine != nil && a.Engine.RemoteFS != nil {
				if client, remotePath, ok := a.Engine.RemoteFS.ParseRemotePath(targetURI); ok && client != nil {
					restarted := map[*terminal.TerminalState]bool{}
					reattach := func(ts *terminal.TerminalState, role string) {
						if ts == nil || restarted[ts] {
							return
						}
						restarted[ts] = true
						rp := remotePath
						if cwd := ts.ActiveTabCwd(); strings.HasPrefix(cwd, "ssh://") {
							if _, tabPath, _, _ := parseSSHWorkspaceURI(cwd); tabPath != "" {
								rp = tabPath
							}
						}
						suffix := fmt.Sprintf("%s-%d", role, time.Now().UnixNano())
						prog, args, env := client.SSHCommandForSession(rp, suffix)
						ts.Command = append([]string{prog}, args...)
						ts.Env = append([]string(nil), env...)
						_ = ts.Restart()
					}

					// 0. Main-pane RemoteMainTabs matching this connection (restart in-place).
					if a.RemoteTerminal != nil {
						for _, rt := range a.RemoteMainTabs {
							rtConn, rtPath, _, _ := parseSSHWorkspaceURI(rt.URI)
							if rtConn == connID {
								rtProg, rtArgs, rtEnv := client.SSHCommandForSession(rtPath, rt.SessionSuffix)
								a.selectTerminalSessionByID(a.RemoteTerminal, rt.SessionID)
								a.RemoteTerminal.Command = append([]string{rtProg}, rtArgs...)
								a.RemoteTerminal.Env = append([]string(nil), rtEnv...)
								_ = a.RemoteTerminal.Restart()
							}
						}
						// Restore active selection if a RemoteMainTab is currently focused.
						for _, rt := range a.RemoteMainTabs {
							if rt.ID == a.ActiveRemoteMainTabID {
								a.selectTerminalSessionByID(a.RemoteTerminal, rt.SessionID)
								break
							}
						}
					}

					// 1. Editor main-pane terminal tabs (only when bound to this SSH connection).
					hasEditorTermTab := false
					if a.Editor != nil {
						for _, tabPath := range a.Editor.OpenTabs() {
							if strings.HasPrefix(tabPath, "terminal://") {
								hasEditorTermTab = true
								break
							}
						}
					}
					if hasEditorTermTab && a.Terminal != nil && a.Terminal.MatchesSSHConnection(connID) {
						reattach(a.Terminal, "ed")
					}

					// 2. Active mode terminal (Bottom terminal / Right drawer terminal):
					// only reattach if it already belongs to this SSH connection and is open.
					// Never overwrite a deferred or local terminal just because IsExited is true.
					if ts := a.activeTerminal(); ts != nil && ts.MatchesSSHConnection(connID) {
						if a.isBottomTerminalVisible() || (a.ShowRightDrawer && a.RightDrawerTab == RightTabTerminal) {
							reattach(ts, "ws")
						}
					}
				}
			}
			if a.Window != nil {
				a.Window.Invalidate()
			}
		})
	}()
}

// populateTopTabNewMenu fills the top tab-bar "+" / Terminal-SSH dropdown
// with 1-click actions to open a new Agent session, Local terminal, or any
// connected/saved SSH host shell directly without navigating Explorer.
func (a *AppUI) populateTopTabNewMenu(m *ui.Menu) {
	if m.Item("New Agent Session").Shortcut(ui.Cmd, ui.KeyN).Chosen() {
		a.handleNewTask()
	}
	if m.Item("New Local Terminal").Chosen() {
		a.openLocalTerminalTab()
	}

	seen := map[string]bool{}
	var sshItems []remotefs.SSHConfig
	for _, cfg := range a.SSHSavedConfigs {
		key := cfg.ID
		if key == "" {
			key = fmt.Sprintf("%s@%s:%d", cfg.User, cfg.Host, cfg.Port)
		}
		if !seen[key] {
			seen[key] = true
			sshItems = append(sshItems, cfg)
		}
	}
	if a.Engine != nil {
		for _, conn := range a.Engine.ListSSHConnections() {
			if !conn.Connected || seen[conn.ID] {
				continue
			}
			seen[conn.ID] = true
			sshItems = append(sshItems, remotefs.SSHConfig{
				ID:         conn.ID,
				Label:      conn.Label,
				Host:       conn.Host,
				Port:       conn.Port,
				User:       conn.User,
				RemotePath: conn.RemotePath,
			})
		}
	}

	if len(sshItems) > 0 {
		m.Separator()
		for _, cfg := range sshItems {
			itemCfg := cfg
			lbl := itemCfg.Host
			if itemCfg.User != "" && itemCfg.Host != "" {
				lbl = itemCfg.User + "@" + itemCfg.Host
			}
			if itemCfg.Label != "" && itemCfg.Label != itemCfg.Host {
				lbl = fmt.Sprintf("%s (%s)", itemCfg.Label, lbl)
			}
			if m.Item("Open SSH: " + lbl).Chosen() {
				a.connectSSHShell(itemCfg)
			}
		}
	}

	m.Separator()
	if m.Item("Manage SSH Hosts…").Shortcut(ui.Cmd|ui.Shift, ui.KeyR).Chosen() {
		a.OpenSSHModal()
	}
	hasActiveSSH := len(a.RemoteMainTabs) > 0 ||
		(a.Workspace != nil && strings.HasPrefix(a.Workspace.RootDir, "ssh://"))
	if !hasActiveSSH && a.Engine != nil {
		for _, conn := range a.Engine.ListSSHConnections() {
			if conn.Connected {
				hasActiveSSH = true
				break
			}
		}
	}
	if hasActiveSSH {
		if m.Item("Disconnect SSH").Danger().Chosen() {
			a.DisconnectSSH()
		}
	}
}

// closeWorkspaceSSHTerminals closes and removes any cached or active dock/editor
// TerminalState bound to one of the disconnected SSH connection IDs so no dead
// remote SSH PTY leaks after DisconnectSSH or DeleteSSHConfig.
func (a *AppUI) closeWorkspaceSSHTerminals(connIDs map[string]bool) {
	if len(connIDs) == 0 {
		return
	}
	matchesAny := func(ts *terminal.TerminalState) bool {
		if ts == nil {
			return false
		}
		for cid := range connIDs {
			if ts.MatchesSSHConnection(cid) {
				return true
			}
		}
		return false
	}
	pruneMap := func(m map[string]*terminal.TerminalState) {
		for k, ts := range m {
			if matchesAny(ts) {
				ts.Close()
				delete(m, k)
			}
		}
	}
	pruneMap(a.WorkspaceTerminals)
	pruneMap(a.EditorBottomWorkspaceTerminals)
	pruneMap(a.AgentWorkspaceTerminals)
	if matchesAny(a.Terminal) {
		a.Terminal.Close()
	}
	if matchesAny(a.EditorBottomTerminal) {
		a.EditorBottomTerminal.Close()
	}
	if matchesAny(a.AgentTerminal) {
		a.AgentTerminal.Close()
	}
}

// DisconnectSSH closes active remote SSH connections and reverts SSH workspaces to local.
func (a *AppUI) DisconnectSSH() {
	disconnected := map[string]bool{}
	wasOnSSH := false
	disconnectURI := func(uri string) {
		if !strings.HasPrefix(uri, "ssh://") {
			return
		}
		wasOnSSH = true
		connID, _, _, _ := parseSSHWorkspaceURI(uri)
		if connID != "" && !disconnected[connID] && a.Engine != nil {
			disconnected[connID] = true
			_ = a.Engine.DisconnectSSH(connID)
		}
	}
	if a.Workspace != nil {
		disconnectURI(a.Workspace.RootDir)
	}
	if expWs := a.activeExplorerWorkspace(); expWs != nil {
		disconnectURI(expWs.RootDir)
	}
	if a.Engine != nil {
		for _, conn := range a.Engine.ListSSHConnections() {
			if conn.Connected && conn.ID != "" && !disconnected[conn.ID] {
				disconnected[conn.ID] = true
				_ = a.Engine.DisconnectSSH(conn.ID)
			}
		}
	}
	a.ShowSSHQuickMenu = false
	closedTabs := 0
	for _, rt := range append([]RemoteMainTab(nil), a.RemoteMainTabs...) {
		rtConn, _, _, _ := parseSSHWorkspaceURI(rt.URI)
		if disconnected[rtConn] || (rt.Config != nil && disconnected[rt.Config.ID]) || rt.URI == "" || len(disconnected) == 0 {
			a.closeRemoteMainTab(rt.ID)
			closedTabs++
		}
	}
	a.closeWorkspaceSSHTerminals(disconnected)
	if wasOnSSH {
		a.ExplorerPinnedWorkspace = false
		home, _ := os.UserHomeDir()
		a.switchWorkspace(home)
	}
	if len(disconnected) > 0 || closedTabs > 0 {
		a.queueToast(ui.Toast{Title: "SSH Disconnected", Description: fmt.Sprintf("Closed %d connection(s), %d tab(s)", len(disconnected), closedTabs), Type: "info"})
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// connectSSHShell launches an interactive SSH session in the main pane.
func (a *AppUI) connectSSHShell(cfg remotefs.SSHConfig) {
	a.ShowSSHModal = false
	uri := ""
	if cfg.ID != "" {
		uri = buildRemoteWorkspaceURI(cfg.ID, cfg.RemotePath)
	}
	a.openRemoteMainShell(uri, &cfg)
}

// renderSSHConnectModal renders the Termius-style SSH connection & SFTP management dialog.
func (a *AppUI) renderSSHConnectModal(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	if c.Shortcut(0, ui.KeyEscape) && a.ShowSSHModal {
		a.cancelSSHModal()
		return
	}
	wasOpen := a.ShowSSHModal
	a.modal(c, &a.ShowSSHModal, func() {
		ui.Column(c).Width(720).Height(520).Radius(12).Background(tc.Surface).
			BorderWidth(1).BorderColor(tc.Border).Shadow(0, 24, 64, -20, tc.ShadowLg).Clip().Children(func() {
			// Header (Fixed)
			ui.Row(c).Height(52).Padding(0, 18).AlignItems(ui.Center).
				Background(tc.Canvas).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Row(c).Size(32, 32).Radius(8).Background(tc.Accent.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerServer).Width(18).Height(18).TextColor(tc.Accent)
				})
				ui.Box(c).Width(10)
				ui.Column(c).Grow(1).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Remote Server Connections").FontSize(13).FontWeight(600).TextColor(tc.Text)
						ui.Row(c).Padding(1, 5).Radius(4).Background(tc.Accent.Alpha(0.15)).Children(func() {
							ui.Text(c, "SSH / SFTP").FontSize(9).FontWeight(700).TextColor(tc.Accent)
						})
					})
					ui.Text(c, "Browse, edit, sync remote files and manage shells natively").
						FontSize(11).TextColor(tc.TextMuted)
				})
				closeBtn := ui.Row(c.Key("ssh-modal-close-btn")).Size(26, 26).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(15).Height(15).TextColor(tc.IconMuted)
				})
				if closeBtn.Hovered() {
					closeBtn.Background(tc.Text.Alpha(0.08))
				}
				if closeBtn.Clicked() {
					a.cancelSSHModal()
				}
			})

			// Body: Left Saved Hosts List + Right Connection Form
			ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
				// Left Saved Hosts Sidebar (Termius-like host list)
				ui.Column(c).Width(230).FillHeight().Background(tc.Canvas).BorderWidth(0, 1, 0, 0).BorderColor(tc.Border).Children(func() {
					// Sidebar Top: Header + New Host button
					ui.Row(c).Height(36).Padding(0, 10).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
						ui.Text(c, "SAVED HOSTS").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted)
						if len(a.SSHSavedConfigs) > 0 {
							ui.Box(c).Width(4)
							ui.Row(c).Padding(1, 5).Radius(4).Background(tc.Text.Alpha(0.06)).Children(func() {
								ui.Text(c, fmt.Sprintf("%d", len(a.SSHSavedConfigs))).FontSize(9).TextColor(tc.TextMuted)
							})
						}
						ui.Box(c).Grow(1)
						newBtn := ui.Row(c.Key("new-ssh-host")).Height(22).Radius(4).Padding(0, 8).Gap(4).
							Background(tc.Accent.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						newBtn.Children(func() {
							ui.Icon(c, icons.TablerPlus).Width(11).Height(11).TextColor(tc.Accent)
							ui.Text(c, "New").FontSize(10).FontWeight(600).TextColor(tc.Accent)
						})
						if newBtn.Hovered() {
							newBtn.Background(tc.Accent.Alpha(0.2))
						}
						if newBtn.Clicked() {
							a.ResetSSHForm()
						}
					})

					// Search Filter Input
					ui.Row(c).Height(34).Padding(0, 8).Gap(6).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
						ui.Icon(c, icons.TablerSearch).Width(12).Height(12).TextColor(tc.IconMuted)
						ui.TextInputBase(c, &a.SSHHostSearch).Placeholder("Search hosts...").Grow(1)
						if a.SSHHostSearch != "" {
							clrBtn := ui.Row(c.Key("clear-host-search")).Size(16, 16).Radius(8).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
							clrBtn.Children(func() {
								ui.Icon(c, icons.TablerX).Width(10).Height(10).TextColor(tc.IconMuted)
							})
							if clrBtn.Clicked() {
								a.SSHHostSearch = ""
							}
						}
					})

					// Filtered Host list
					q := strings.ToLower(strings.TrimSpace(a.SSHHostSearch))
					var matchedConfigs []remotefs.SSHConfig
					for _, cfg := range a.SSHSavedConfigs {
						if q == "" ||
							strings.Contains(strings.ToLower(cfg.Label), q) ||
							strings.Contains(strings.ToLower(cfg.Host), q) ||
							strings.Contains(strings.ToLower(cfg.User), q) ||
							strings.Contains(strings.ToLower(cfg.RemotePath), q) {
							matchedConfigs = append(matchedConfigs, cfg)
						}
					}

					ui.Scroll(c).Grow(1).Children(func() {
						ui.Column(c).Padding(6, 6).Gap(4).Children(func() {
							if len(matchedConfigs) == 0 {
								ui.Column(c).Padding(24, 10).AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Icon(c, icons.TablerServer).Width(24).Height(24).TextColor(tc.IconMuted.Alpha(0.4))
									ui.Text(c, "No hosts found").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
									if q != "" {
										ui.Text(c, "Try a different search term").FontSize(10).TextColor(tc.TextMuted.Alpha(0.8))
									}
								})
							} else {
								for _, cfg := range matchedConfigs {
									itemCfg := cfg
									isSelected := (a.SSHSelectedConfigID == itemCfg.ID)
									isActive := a.sshHostActive(itemCfg)

									card := ui.Column(c.Key("saved-ssh-"+itemCfg.ID)).Radius(6).
										Padding(7, 8).Gap(3).BorderWidth(1).Cursor(ui.CursorPointer)
									if isSelected {
										card.Background(tc.SurfaceRaised).BorderColor(tc.Accent)
									} else {
										card.Background(tc.Surface.Alpha(0.4)).BorderColor(tc.BorderSubtle)
										if card.Hovered() {
											card.Background(tc.SurfaceRaised.Alpha(0.6)).BorderColor(tc.Border)
										}
									}

									card.Children(func() {
										// Top line: Server icon + Label + Online dot
										ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
											iconBox := ui.Row(c).Size(20, 20).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
											if isActive {
												iconBox.Background(tc.Success.Alpha(0.18))
											} else {
												iconBox.Background(tc.Accent.Alpha(0.1))
											}
											iconBox.Children(func() {
												icColor := tc.Accent
												if isActive {
													icColor = tc.Success
												}
												ui.Icon(c, icons.TablerServer).Width(12).Height(12).TextColor(icColor)
											})

											titleTxt := itemCfg.Label
											if titleTxt == "" {
												titleTxt = itemCfg.Host
											}
											ui.Text(c, titleTxt).FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()

											if isActive {
												ui.Box(c).Size(6, 6).Radius(3).Background(tc.Success)
											}
										})

										// Second line: user@host:port
										hostDisplay := fmt.Sprintf("%s@%s:%d", itemCfg.User, itemCfg.Host, itemCfg.Port)
										ui.Text(c, hostDisplay).FontSize(10).TextColor(tc.TextMuted).SingleLine()

										// Third line: Remote path badge if set
										if itemCfg.RemotePath != "" {
											ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
												ui.Icon(c, icons.TablerFolder).Width(10).Height(10).TextColor(tc.IconMuted)
												ui.Text(c, itemCfg.RemotePath).FontSize(9).TextColor(tc.TextMuted).SingleLine()
											})
										}

										// Termius 1-Click Action Buttons
										ui.Row(c).Gap(4).Margin(2, 0, 0, 0).AlignItems(ui.Center).Children(func() {
											connectBtn := ui.Row(c.Key("act-conn-"+itemCfg.ID)).Height(20).Radius(4).Padding(0, 6).Gap(3).
												Background(tc.Accent.Alpha(0.14)).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
											connectBtn.Children(func() {
												ui.Icon(c, icons.TablerPlug).Width(9).Height(9).TextColor(tc.Accent)
												ui.Text(c, "Connect").FontSize(9).FontWeight(600).TextColor(tc.Accent)
											})
											if connectBtn.Hovered() {
												connectBtn.Background(tc.Accent.Alpha(0.24))
											}
											if connectBtn.Clicked() {
												a.LoadSSHConfig(itemCfg)
												a.ConnectCurrentSSH()
											}

											shellBtn := ui.Row(c.Key("act-shell-"+itemCfg.ID)).Size(20, 20).Radius(4).
												Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).
												AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
											shellBtn.Children(func() {
												ui.Icon(c, icons.TablerTerminal).Width(10).Height(10).TextColor(tc.TextMuted)
											})
											if shellBtn.Hovered() {
												shellBtn.Background(tc.Text.Alpha(0.08))
											}
											if shellBtn.Clicked() {
												a.connectSSHShell(itemCfg)
											}

											sftpBtn := ui.Row(c.Key("act-sftp-"+itemCfg.ID)).Size(20, 20).Radius(4).
												Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).
												AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
											sftpBtn.Children(func() {
												// Uploads always use the ACTIVE connection, so a
												// non-active host first connects (spinner on the
												// button) and the uploader only opens on success.
												if a.sshSFTPBusyID == itemCfg.ID {
													ui.Spinner(c).Size(10, 10)
												} else {
													ui.Icon(c, icons.TablerUpload).Width(10).Height(10).TextColor(tc.TextMuted)
												}
											})
											if sftpBtn.Hovered() && a.sshSFTPBusyID != itemCfg.ID {
												sftpBtn.Background(tc.Text.Alpha(0.08))
											}
											if sftpBtn.Clicked() && a.sshSFTPBusyID != itemCfg.ID {
												a.connectAndOpenSFTP(itemCfg)
											}

											ui.Box(c).Grow(1)

											delBtn := ui.Row(c.Key("del-ssh-"+itemCfg.ID)).Size(20, 20).Radius(4).
												AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
											delBtn.Children(func() {
												ui.Icon(c, icons.TablerTrash).Width(10).Height(10).TextColor(tc.IconMuted)
											})
											if delBtn.Hovered() {
												delBtn.Background(tc.Error.Alpha(0.18))
											}
											if delBtn.Clicked() {
												// Destructive: confirm before removing the saved profile.
												title := itemCfg.Label
												if title == "" {
													title = itemCfg.Host
												}
												a.confirmDialogLabeled("Delete Saved Host?", fmt.Sprintf("“%s” will be removed from saved SSH hosts (including its stored credentials).", title), "Delete", func() {
													a.DeleteSSHConfig(itemCfg.ID)
												}, nil)
											}
										})
									})

									if card.Clicked() {
										a.LoadSSHConfig(itemCfg)
									}
								}
							}
						})
					})
				})

				// Right Form Container (Termius-like server configuration with fixed footer)
				ui.Column(c).Grow(1).FillHeight().Children(func() {
					// Form Top Bar
					ui.Row(c).Height(36).Padding(0, 18).AlignItems(ui.Center).
						Background(tc.Surface).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
						headerTitle := "New Remote Host"
						if a.SSHSelectedConfigID != "" {
							lbl := a.SSHLabel
							if lbl == "" {
								lbl = a.SSHHost
							}
							headerTitle = fmt.Sprintf("Config: %s", lbl)
						}
						ui.Text(c, headerTitle).FontSize(11).FontWeight(600).TextColor(tc.TextMuted).Grow(1)

						if a.SSHHost != "" {
							quickShellBtn := ui.Row(c.Key("quick-shell-btn")).Height(22).Radius(4).Padding(0, 8).Gap(4).
								Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							quickShellBtn.Children(func() {
								ui.Icon(c, icons.TablerTerminal).Width(11).Height(11).TextColor(tc.Accent)
								ui.Text(c, "Shell").FontSize(10).TextColor(tc.Text)
							})
							if quickShellBtn.Clicked() {
								p, _ := strconv.Atoi(a.SSHPortText)
								if p <= 0 {
									p = 22
								}
								a.connectSSHShell(remotefs.SSHConfig{
									ID:            a.SSHSelectedConfigID,
									Label:         a.SSHLabel,
									Host:          a.SSHHost,
									Port:          p,
									User:          a.SSHUser,
									AuthType:      a.SSHAuthType,
									KeyPath:       a.SSHKeyPath,
									KeyPassphrase: a.SSHKeyPassphrase,
									Password:      a.SSHPassword,
									RemotePath:    a.SSHRemotePath,
								})
							}

							ui.Box(c).Width(6)

							quickSftpBtn := ui.Row(c.Key("quick-sftp-btn")).Height(22).Radius(4).Padding(0, 8).Gap(4).
								Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							quickSftpBtn.Children(func() {
								ui.Icon(c, icons.TablerUpload).Width(11).Height(11).TextColor(tc.Accent)
								ui.Text(c, "SFTP Upload").FontSize(10).TextColor(tc.Text)
							})
							if quickSftpBtn.Clicked() {
								p, _ := strconv.Atoi(a.SSHPortText)
								if p <= 0 {
									p = 22
								}
								cfg := remotefs.SSHConfig{
									ID:            a.SSHSelectedConfigID,
									Label:         a.SSHLabel,
									Host:          a.SSHHost,
									Port:          p,
									User:          a.SSHUser,
									AuthType:      a.SSHAuthType,
									KeyPath:       a.SSHKeyPath,
									KeyPassphrase: a.SSHKeyPassphrase,
									Password:      a.SSHPassword,
									RemotePath:    a.SSHRemotePath,
								}
								if cfg.ID == "" {
									cfg.ID = fmt.Sprintf("ssh-%d", time.Now().UnixNano())
									a.SSHSelectedConfigID = cfg.ID
								}
								a.connectAndOpenSFTP(cfg)
							}
						}
					})

					// Scrollable Form Body
					ui.Scroll(c).Grow(1).Children(func() {
						ui.Column(c).Padding(14, 18).Gap(10).Children(func() {
							// Error Banner
							if a.SSHErrorMsg != "" {
								ui.Row(c).Radius(6).Padding(8, 10).Gap(8).Background(tc.Error.Alpha(0.12)).
									BorderWidth(1).BorderColor(tc.Error.Alpha(0.3)).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, icons.TablerAlertTriangle).Width(15).Height(15).TextColor(tc.Error)
									ui.Text(c, a.SSHErrorMsg).FontSize(11).TextColor(tc.Error).Grow(1)
								})
							}

							// Row 1: Host + Port
							ui.Row(c).Gap(10).Children(func() {
								ui.Column(c).Grow(3).Gap(4).Children(func() {
									ui.Text(c, "Host / IP Address *").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
									ui.TextInput(c, &a.SSHHost).Placeholder("vps.example.com or 192.168.1.50").Grow(1)
								})
								ui.Column(c).Width(90).Gap(4).Children(func() {
									ui.Text(c, "Port").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
									ui.TextInput(c, &a.SSHPortText).Placeholder("22").Grow(1)
								})
							})

							// Row 2: Username + Label
							ui.Row(c).Gap(10).Children(func() {
								ui.Column(c).Grow(1).Gap(4).Children(func() {
									ui.Text(c, "Username *").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
									ui.TextInput(c, &a.SSHUser).Placeholder("ubuntu or root").Grow(1)
								})
								ui.Column(c).Grow(1).Gap(4).Children(func() {
									ui.Text(c, "Display Label (Optional)").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
									ui.TextInput(c, &a.SSHLabel).Placeholder("e.g. Production API").Grow(1)
								})
							})

							// Row 3: Auth Method Tabs
							ui.Column(c).Gap(6).Children(func() {
								ui.Text(c, "Authentication Method").FontSize(11).FontWeight(500).TextColor(tc.TextMuted)
								ui.Row(c).Gap(6).Children(func() {
									authTab := func(id, label string, icon *ui.SVG) {
										isCur := (a.SSHAuthType == id)
										tab := ui.Row(c.Key("auth-tab-" + id)).Height(28).Radius(6).Grow(1).
											BorderWidth(1).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
										if isCur {
											tab.Background(tc.Accent.Alpha(0.12)).BorderColor(tc.Accent)
										} else {
											tab.Background(tc.Canvas).BorderColor(tc.Border)
											if tab.Hovered() {
												tab.Background(tc.SurfaceRaised)
											}
										}
										tab.Children(func() {
											ic := ui.Icon(c, icon).Width(12).Height(12)
											if isCur {
												ic.TextColor(tc.Accent)
											} else {
												ic.TextColor(tc.IconMuted)
											}
											lbl := ui.Text(c, label).FontSize(11).FontWeight(500)
											if isCur {
												lbl.TextColor(tc.Accent)
											} else {
												lbl.TextColor(tc.TextMuted)
											}
										})
										if tab.Clicked() {
											a.SSHAuthType = id
										}
									}
									authTab("key_file", "Private Key", icons.TablerKey)
									authTab("password", "Password", icons.TablerLock)
									authTab("agent", "SSH Agent", icons.TablerServer)
								})
							})

							// Auth details box
							switch a.SSHAuthType {
							case "key_file":
								ui.Column(c).Padding(10, 12).Radius(8).Gap(8).Background(tc.Canvas).
									BorderWidth(1).BorderColor(tc.Border).Children(func() {
									ui.Column(c).Gap(3).Children(func() {
										ui.Row(c).AlignItems(ui.Center).Children(func() {
											ui.Text(c, "Private Key Path").FontSize(10).FontWeight(600).TextColor(tc.TextMuted).Grow(1)
											browseKeyBtn := ui.Row(c.Key("browse-ssh-key")).Height(20).Radius(4).Padding(0, 6).Gap(3).
												Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
											browseKeyBtn.Children(func() {
												ui.Icon(c, icons.TablerFolder).Width(10).Height(10).TextColor(tc.IconMuted)
												ui.Text(c, "Browse…").FontSize(9).TextColor(tc.Text)
											})
											if browseKeyBtn.Clicked() && a.Window != nil {
												win := a.Window
												go func() {
													paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
														Parent:   win,
														Title:    "Select SSH Private Key",
														Multiple: false,
													})
													if err == nil && len(paths) > 0 {
														// SSHKeyPath is rendered state: publish on the UI thread.
														a.runOnUI(func() {
															a.SSHKeyPath = paths[0]
															a.invalidateUI()
														})
													}
												}()
											}
										})
										ui.TextInput(c, &a.SSHKeyPath).Placeholder("~/.ssh/id_ed25519").Grow(1)
										ui.Row(c).Gap(4).Padding(2, 0).Children(func() {
											for _, kp := range []string{"~/.ssh/id_ed25519", "~/.ssh/id_rsa"} {
												val := kp
												chip := ui.Row(c.Key("key-chip-"+val)).Radius(3).Padding(1, 5).
													Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
												chip.Children(func() {
													ui.Text(c, val).FontSize(9).TextColor(tc.TextMuted)
												})
												if chip.Clicked() {
													a.SSHKeyPath = val
												}
											}
										})
									})
									ui.Column(c).Gap(3).Children(func() {
										ui.Text(c, "Passphrase (Leave empty if unencrypted)").FontSize(10).FontWeight(600).TextColor(tc.TextMuted)
										ui.TextInput(c, &a.SSHKeyPassphrase).Placeholder("Optional passphrase").Password().Grow(1)
									})
								})
							case "password":
								ui.Column(c).Padding(10, 12).Radius(8).Gap(4).Background(tc.Canvas).
									BorderWidth(1).BorderColor(tc.Border).Children(func() {
									ui.Text(c, "SSH Password").FontSize(10).FontWeight(600).TextColor(tc.TextMuted)
									ui.TextInput(c, &a.SSHPassword).Placeholder("Enter SSH password").Password().Grow(1)
								})
							case "agent":
								ui.Row(c).Padding(12, 12).Radius(8).Background(tc.Canvas).
									BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Icon(c, icons.TablerServer).Width(16).Height(16).TextColor(tc.Accent)
									ui.Text(c, "Authenticates via local SSH agent ($SSH_AUTH_SOCK) with your unlocked keys.").
										FontSize(11).TextColor(tc.TextMuted)
								})
							}

							// Remote Workspace Folder Path
							ui.Column(c).Gap(4).Children(func() {
								ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, icons.TablerFolder).Width(13).Height(13).TextColor(tc.Warning)
									ui.Text(c, "Remote Workspace Folder Path").FontSize(11).FontWeight(500).TextColor(tc.Text)
								})
								ui.TextInput(c, &a.SSHRemotePath).Placeholder("/var/www/my-project or /home/ubuntu").Grow(1)
								ui.Row(c).Gap(4).AlignItems(ui.Center).Padding(2, 0).Children(func() {
									ui.Text(c, "Quick paths:").FontSize(10).TextColor(tc.TextMuted)
									quickPaths := []string{"/var/www", "/home", "/etc", "/opt", "/root", "/"}
									for _, qp := range quickPaths {
										pathStr := qp
										isCur := (a.SSHRemotePath == pathStr)
										chip := ui.Row(c.Key("qp-"+pathStr)).Radius(3).Padding(1, 5).Cursor(ui.CursorPointer)
										if isCur {
											chip.Background(tc.Accent)
										} else {
											chip.Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border)
										}
										chip.Children(func() {
											txt := ui.Text(c, pathStr).FontSize(9)
											if isCur {
												txt.TextColor(tc.AccentForeground).FontWeight(600)
											} else {
												txt.TextColor(tc.TextMuted)
											}
										})
										if chip.Clicked() {
											a.SSHRemotePath = pathStr
										}
									}
								})
							})
						})
					})

					// FIXED FOOTER (PINNED AT BOTTOM OUTSIDE SCROLL)
					ui.Row(c).Height(50).Padding(0, 18).Background(tc.Surface).
						BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).AlignItems(ui.Center).Children(func() {
						if a.SSHIsConnecting {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Spinner(c).Size(12, 12).Label("connecting")
								ui.Text(c, "Connecting to host via SFTP...").FontSize(11).TextColor(tc.Accent)
							})
						}
						ui.Spacer(c)

						cancelBtn := ui.Row(c.Key("ssh-cancel-btn")).Height(30).Radius(6).Padding(0, 14).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						cancelBtn.Children(func() {
							ui.Text(c, "Cancel").FontSize(11).TextColor(tc.TextMuted)
						})
						if cancelBtn.Hovered() {
							cancelBtn.Background(tc.Text.Alpha(0.04))
						}
						if cancelBtn.Clicked() {
							// Cancelling abandons any in-flight connect (generation bump),
							// so it can no longer save or switch the workspace.
							a.cancelSSHModal()
						}

						ui.Box(c).Width(8)

						saveBtn := ui.Row(c.Key("ssh-save-btn")).Height(30).Radius(6).Padding(0, 14).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						saveBtn.Children(func() {
							ui.Text(c, "Save").FontSize(11).TextColor(tc.Text)
						})
						if saveBtn.Hovered() {
							saveBtn.Background(tc.Text.Alpha(0.04))
						}
						if saveBtn.Clicked() && strings.TrimSpace(a.SSHHost) != "" {
							p, _ := strconv.Atoi(a.SSHPortText)
							if p <= 0 {
								p = 22
							}
							id := a.SSHSelectedConfigID
							if id == "" {
								id = fmt.Sprintf("ssh-%d", time.Now().UnixNano())
								a.SSHSelectedConfigID = id
							}
							cfg := remotefs.SSHConfig{
								ID:            id,
								Label:         strings.TrimSpace(a.SSHLabel),
								Host:          strings.TrimSpace(a.SSHHost),
								Port:          p,
								User:          strings.TrimSpace(a.SSHUser),
								AuthType:      a.SSHAuthType,
								KeyPath:       strings.TrimSpace(a.SSHKeyPath),
								KeyPassphrase: a.SSHKeyPassphrase,
								Password:      a.SSHPassword,
								RemotePath:    strings.TrimSpace(a.SSHRemotePath),
							}
							a.SaveSSHConfig(cfg)
							a.queueToast(ui.Toast{Title: "Saved SSH Host", Description: cfg.Host, Type: "success"})
						}

						ui.Box(c).Width(8)

						connectBtn := ui.Row(c.Key("ssh-connect-btn")).Height(30).Radius(6).Padding(0, 16).
							Background(tc.Accent).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
						connectBtn.Children(func() {
							label := "Connect & Open Workspace"
							if a.SSHIsConnecting {
								label = "Connecting..."
							}
							ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
							if !a.SSHIsConnecting {
								ui.Icon(c, icons.TablerArrowRight).Width(13).Height(13).TextColor(tc.AccentForeground)
							}
						})
						if connectBtn.Hovered() && !a.SSHIsConnecting {
							connectBtn.Background(tc.Accent.Alpha(0.85))
						}
						if connectBtn.Clicked() && !a.SSHIsConnecting {
							a.ConnectCurrentSSH()
						}
					})
				})
			})
		})
	})
	if wasOpen && !a.ShowSSHModal {
		a.cancelSSHModal()
	}
}

// renderSSHQuickMenuModal renders the popup remote actions drawer/menu for active SSH sessions.
func (a *AppUI) renderSSHQuickMenuModal(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	connID, remotePath, displayHost, _ := parseSSHWorkspaceURI(a.Workspace.RootDir)
	var activeConns []remotefs.ConnectionStatus
	if a.Engine != nil {
		activeConns = a.Engine.ListSSHConnections()
	}
	labelDisplay := displayHost
	for _, ac := range activeConns {
		if ac.ID == connID {
			if ac.Label != "" {
				labelDisplay = ac.Label
			}
			displayHost = fmt.Sprintf("%s@%s:%d", ac.User, ac.Host, ac.Port)
			break
		}
	}

	a.modal(c, &a.ShowSSHQuickMenu, func() {
		ui.Column(c).Width(480).Radius(12).Background(tc.Surface).
			BorderWidth(1).BorderColor(tc.Border).Shadow(0, 24, 64, -20, tc.ShadowLg).Clip().Children(func() {
			// Header
			ui.Row(c).Height(62).Padding(0, 16).AlignItems(ui.Center).
				Background(tc.Canvas).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Row(c).Size(38, 38).Radius(8).Background(tc.Accent.Alpha(0.15)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerServer).Width(20).Height(20).TextColor(tc.Accent)
				})
				ui.Box(c).Width(10)
				ui.Column(c).Grow(1).Children(func() {
					isConnected := a.Engine != nil && a.Engine.IsSSHConnected(connID)
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, labelDisplay).FontSize(13).FontWeight(600).TextColor(tc.Text)
						if isConnected {
							ui.Row(c).Padding(1, 5).Radius(4).Background(tc.Success.Alpha(0.15)).Gap(4).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(5, 5).Radius(2.5).Background(tc.Success)
								ui.Text(c, "Connected").FontSize(9).FontWeight(600).TextColor(tc.Success)
							})
						} else {
							ui.Row(c).Padding(1, 5).Radius(4).Background(tc.Warning.Alpha(0.15)).Gap(4).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(5, 5).Radius(2.5).Background(tc.Warning)
								ui.Text(c, "Disconnected").FontSize(9).FontWeight(600).TextColor(tc.Warning)
							})
						}
					})
					subText := fmt.Sprintf("%s • %s", displayHost, remotePath)
					ui.Text(c, subText).FontSize(11).TextColor(tc.TextMuted).SingleLine()
				})
				closeBtn := ui.Row(c).Size(26, 26).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(15).Height(15).TextColor(tc.IconMuted)
				})
				if closeBtn.Hovered() {
					closeBtn.Background(tc.Text.Alpha(0.08))
				}
				if closeBtn.Clicked() {
					a.ShowSSHQuickMenu = false
				}
			})

			// Change Directory Sub-panel (if toggled)
			if a.SSHIsChangingDir {
				ui.Column(c).Padding(12, 16).Background(tc.Canvas).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Gap(8).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerFolder).Width(13).Height(13).TextColor(tc.Accent)
						ui.Box(c).Width(6)
						ui.Text(c, "Change Remote Directory").FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1)
						cancelChange := ui.Row(c).Padding(2, 6).Radius(4)
						cancelChange.Children(func() {
							ui.Text(c, "Cancel").FontSize(10).TextColor(tc.TextMuted)
						})
						if cancelChange.Hovered() {
							cancelChange.Background(tc.Text.Alpha(0.05))
						}
						if cancelChange.Clicked() {
							a.SSHIsChangingDir = false
						}
					})
					ui.Row(c).Gap(6).Children(func() {
						dirIn := ui.TextInput(c, &a.SSHNewDirPath).Placeholder("/home/user/project").Grow(1)
						switchBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 12).
							Background(tc.Accent).AlignItems(ui.Center).Justify(ui.Center).Gap(4).Cursor(ui.CursorPointer)
						switchBtn.Children(func() {
							ui.Text(c, "Switch").FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
							ui.Icon(c, icons.TablerArrowRight).Width(12).Height(12).TextColor(tc.AccentForeground)
						})
						if switchBtn.Clicked() || dirIn.Submitted() {
							clean := strings.TrimSpace(a.SSHNewDirPath)
							if clean != "" {
								if !strings.HasPrefix(clean, "/") {
									clean = "/" + clean
								}
								newURI := fmt.Sprintf("ssh://%s%s", connID, clean)
								a.ShowSSHQuickMenu = false
								a.SSHIsChangingDir = false
								a.switchWorkspace(newURI)
							}
						}
					})
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Quick jump:").FontSize(10).TextColor(tc.TextMuted)
						quickPaths := []string{"/var/www", "/home", "/etc", "/opt", "/root", "/"}
						for _, qp := range quickPaths {
							pathStr := qp
							chip := ui.Row(c.Key("qjump-"+pathStr)).Radius(3).Padding(1, 5).
								Background(tc.Surface).BorderWidth(1, 1, 1, 1).BorderColor(tc.Border)
							chip.Children(func() {
								ui.Text(c, pathStr).FontSize(9).TextColor(tc.TextMuted)
							})
							if chip.Clicked() {
								a.SSHNewDirPath = pathStr
							}
						}
					})
				})
			}

			// Action list
			ui.Column(c).Padding(6, 8).Gap(2).Children(func() {
				actionItem := func(icon *ui.SVG, title, subtitle, shortcut string, isDanger bool, onPick func()) {
					item := ui.Row(c).Height(46).Radius(6).Padding(0, 10).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
					if isDanger {
						if item.Hovered() {
							item.Background(tc.Error.Alpha(0.12))
						}
					} else {
						if item.Hovered() {
							item.Background(tc.Text.Alpha(0.04))
						}
					}
					item.Children(func() {
						iconBox := ui.Row(c).Size(30, 30).Radius(6).AlignItems(ui.Center).Justify(ui.Center)
						if isDanger {
							iconBox.Background(tc.Error.Alpha(0.15))
							ui.Icon(c, icon).Width(15).Height(15).TextColor(tc.Error)
						} else {
							iconBox.Background(tc.Text.Alpha(0.06))
							ui.Icon(c, icon).Width(15).Height(15).TextColor(tc.Accent)
						}
						ui.Column(c).Grow(1).Children(func() {
							txt := ui.Text(c, title).FontSize(11).FontWeight(500)
							if isDanger {
								txt.TextColor(tc.Error)
							} else {
								txt.TextColor(tc.Text)
							}
							ui.Text(c, subtitle).FontSize(10).TextColor(tc.TextMuted)
						})
						if shortcut != "" {
							ui.Text(c, shortcut).FontSize(10).TextColor(tc.TextMuted)
						}
					})
					if item.Clicked() {
						onPick()
					}
				}

				actionItem(icons.TablerTerminal, "Open Remote Terminal", "Launch an interactive terminal in this directory", "", false, func() {
					a.ShowSSHQuickMenu = false
					a.openRemoteTerminal()
				})

				actionItem(icons.TablerFolderOpen, "Change Remote Directory", fmt.Sprintf("Switch to another path on %s", displayHost), "", false, func() {
					a.SSHIsChangingDir = !a.SSHIsChangingDir
					a.SSHNewDirPath = remotePath
				})

				actionItem(icons.TablerRefresh, "Reconnect SSH Connection", "Restore connection if network was dropped or interrupted", "", false, func() {
					a.ShowSSHQuickMenu = false
					a.ReconnectSSH()
				})

				actionItem(icons.TablerRefresh, "Refresh Remote Explorer", "Reload remote file and directory tree from server", "", false, func() {
					a.ShowSSHQuickMenu = false
					a.Workspace.Refresh()
					if a.Window != nil {
						a.Window.Invalidate()
					}
				})

				actionItem(icons.TablerGlobe, "Connect to Another Host...", "Open saved SSH hosts or connect to a new server", "", false, func() {
					a.ShowSSHQuickMenu = false
					a.OpenSSHModal()
				})

				actionItem(icons.TablerUpload, "Upload Files to Remote", "Pick local files and upload them over SFTP", "", false, func() {
					a.ShowSSHQuickMenu = false
					a.OpenRemoteFileUploader(remotePath)
				})

				actionItem(icons.TablerUnplug, "Disconnect SSH Remote", "Close remote workspace and return to local files", "", true, func() {
					a.DisconnectSSH()
				})
			})

			// Footer
			ui.Row(c).Height(30).Padding(0, 16).AlignItems(ui.Center).
				Background(tc.Canvas).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Children(func() {
				ui.Text(c, "ForgeADE Remote SSH SFTP").FontSize(10).TextColor(tc.TextMuted).Grow(1)
				ui.Text(c, "Press Esc to close").FontSize(10).TextColor(tc.TextMuted)
			})
		})
	})
}

// ── Remote upload queue ────────────────────────────────────────────────────
// The queue is appended to by Browse dialog goroutines and rewritten by the
// upload goroutine; every access goes through these mutex-guarded helpers.

func (a *AppUI) enqueueRemoteUpload(item RemoteUploadItem) {
	a.uploadQueueMu.Lock()
	a.RemoteUploadQueue = append(a.RemoteUploadQueue, item)
	a.uploadQueueMu.Unlock()
}

func (a *AppUI) remoteUploadQueueSnapshot() []RemoteUploadItem {
	a.uploadQueueMu.Lock()
	defer a.uploadQueueMu.Unlock()
	out := make([]RemoteUploadItem, len(a.RemoteUploadQueue))
	copy(out, a.RemoteUploadQueue)
	return out
}

func (a *AppUI) remoteUploadQueueLen() int {
	a.uploadQueueMu.Lock()
	defer a.uploadQueueMu.Unlock()
	return len(a.RemoteUploadQueue)
}

func (a *AppUI) setRemoteUploadStatus(id, status, errMsg string) {
	a.uploadQueueMu.Lock()
	for i := range a.RemoteUploadQueue {
		if a.RemoteUploadQueue[i].ID == id {
			a.RemoteUploadQueue[i].Status = status
			a.RemoteUploadQueue[i].ErrorMsg = errMsg
			break
		}
	}
	a.uploadQueueMu.Unlock()
}

func (a *AppUI) removeRemoteUpload(id string) {
	a.uploadQueueMu.Lock()
	for i := range a.RemoteUploadQueue {
		if a.RemoteUploadQueue[i].ID == id {
			a.RemoteUploadQueue = append(a.RemoteUploadQueue[:i], a.RemoteUploadQueue[i+1:]...)
			break
		}
	}
	a.uploadQueueMu.Unlock()
}

func (a *AppUI) clearRemoteUploadQueue() {
	a.uploadQueueMu.Lock()
	a.RemoteUploadQueue = nil
	a.uploadQueueMu.Unlock()
}

// renderRemoteFileUploaderModal renders the full SFTP file/folder upload modal (RemoteFileUploaderModal parity).
func (a *AppUI) renderRemoteFileUploaderModal(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowRemoteUploadModal = false
	}

	a.modal(c, &a.ShowRemoteUploadModal, func() {
		ui.Column(c).Width(600).Radius(12).Background(tc.Surface).
			BorderWidth(1).BorderColor(tc.Border).Shadow(0, 24, 64, -20, tc.ShadowLg).Clip().Children(func() {
			// Header
			ui.Row(c).Height(56).Padding(0, 16).AlignItems(ui.Center).
				Background(tc.Canvas).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Row(c).Size(32, 32).Radius(8).Background(tc.Accent.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerUpload).Width(16).Height(16).TextColor(tc.Accent)
				})
				ui.Box(c).Width(10)
				ui.Column(c).Grow(1).Children(func() {
					ui.Text(c, "Remote File Uploader").FontSize(13).FontWeight(600).TextColor(tc.Text)
					ui.Text(c, "Upload local files or directories to remote server via SFTP").FontSize(10).TextColor(tc.TextMuted)
				})
				closeBtn := ui.Row(c).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(14).Height(14).TextColor(tc.IconMuted)
				})
				if closeBtn.Hovered() {
					closeBtn.Background(tc.Text.Alpha(0.08))
				}
				if closeBtn.Clicked() {
					a.ShowRemoteUploadModal = false
				}
			})

			// Target Directory input
			ui.Column(c).Padding(12, 16).Gap(4).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Text(c, "Remote Target Directory").FontSize(11).FontWeight(600).TextColor(tc.Text)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerFolder).Width(14).Height(14).TextColor(tc.Accent)
					ui.TextInput(c, &a.RemoteUploadTargetDir).Placeholder("/remote/path/destination").Grow(1)
				})
			})

			// Live upload status line (progress from the active SFTP run).
			if a.SSHUploadStatus != "" {
				ui.Row(c).Padding(0, 16, 8, 16).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerUpload).Width(12).Height(12).TextColor(tc.Accent)
					ui.Text(c, a.SSHUploadStatus).FontSize(11).TextColor(tc.TextMuted).Grow(1)
				})
			}

			// Add Files / Browse area
			ui.Column(c).Padding(12, 16).Gap(8).Children(func() {
				dropBox := ui.Column(c).Radius(8).Padding(16, 20).Background(tc.Canvas.Alpha(0.5)).
					BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Gap(8)
				dropBox.Children(func() {
					ui.Icon(c, icons.TablerUpload).Width(24).Height(24).TextColor(tc.IconMuted)
					ui.Text(c, "Select local files or whole directories to upload").FontSize(11).TextColor(tc.TextMuted)
					ui.Row(c).Gap(8).Children(func() {
						addFilesBtn := ui.Row(c).Height(28).Radius(6).Padding(0, 10).Background(tc.SurfaceRaised).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Gap(6)
						addFilesBtn.Children(func() {
							ui.Icon(c, icons.TablerFileText).Width(12).Height(12).TextColor(tc.Text)
							ui.Text(c, "Browse Files…").FontSize(11).FontWeight(500).TextColor(tc.Text)
						})
						if addFilesBtn.Hovered() {
							addFilesBtn.Background(tc.Text.Alpha(0.06))
						}
						if addFilesBtn.Clicked() && a.Window != nil {
							win := a.Window
							go func() {
								paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
									Parent:   win,
									Title:    "Select Files to Upload",
									Multiple: true,
								})
								if err == nil && len(paths) > 0 {
									for _, p := range paths {
										info, _ := os.Stat(p)
										var sz int64
										if info != nil {
											sz = info.Size()
										}
										name := filepath.Base(p)
										dest := filepath.Join(a.RemoteUploadTargetDir, name)
										a.enqueueRemoteUpload(RemoteUploadItem{
											ID:        fmt.Sprintf("up-%d-%s", time.Now().UnixNano(), name),
											LocalPath: p,
											Name:      name,
											Size:      sz,
											DestPath:  dest,
											Status:    "pending",
										})
									}
									win.Invalidate()
								}
							}()
						}

						addFolderBtn := ui.Row(c).Height(28).Radius(6).Padding(0, 10).Background(tc.SurfaceRaised).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Gap(6)
						addFolderBtn.Children(func() {
							ui.Icon(c, icons.TablerFolder).Width(12).Height(12).TextColor(tc.Text)
							ui.Text(c, "Browse Folder…").FontSize(11).FontWeight(500).TextColor(tc.Text)
						})
						if addFolderBtn.Hovered() {
							addFolderBtn.Background(tc.Text.Alpha(0.06))
						}
						if addFolderBtn.Clicked() && a.Window != nil {
							win := a.Window
							go func() {
								dirPaths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
									Parent:    win,
									Title:     "Select Folder to Upload",
									Directory: true,
								})
								if err == nil && len(dirPaths) > 0 && dirPaths[0] != "" {
									dirPath := dirPaths[0]
									name := filepath.Base(dirPath)
									dest := filepath.Join(a.RemoteUploadTargetDir, name)
									a.enqueueRemoteUpload(RemoteUploadItem{
										ID:        fmt.Sprintf("up-%d-%s", time.Now().UnixNano(), name),
										LocalPath: dirPath,
										Name:      name,
										Size:      0,
										DestPath:  dest,
										Status:    "pending",
									})
									win.Invalidate()
								}
							}()
						}
					})
				})

				// Queue items (rendered from a mutex-guarded snapshot so Browse
				// dialogs appending concurrently can never race the render).
				queueSnap := a.remoteUploadQueueSnapshot()
				if len(queueSnap) == 0 {
					ui.Row(c).Padding(12, 0).Justify(ui.Center).Children(func() {
						ui.Text(c, "Upload queue is empty").FontSize(11).TextColor(tc.TextMuted)
					})
				} else {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("Queue (%d items)", len(queueSnap))).FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1)
						clearBtn := ui.Row(c).Padding(2, 6).Radius(4)
						clearBtn.Children(func() {
							ui.Text(c, "Clear all").FontSize(10).TextColor(tc.TextMuted)
						})
						if clearBtn.Hovered() {
							clearBtn.Background(tc.Text.Alpha(0.06))
						}
						if clearBtn.Clicked() && !a.RemoteUploadIsUploading {
							a.clearRemoteUploadQueue()
						}
					})

					scroll := ui.Scroll(c).MaxHeight(200)
					scroll.Children(func() {
						ui.Column(c).Gap(4).Children(func() {
							for _, item := range queueSnap {
								it := item
								row := ui.Row(c.Key("upq-"+it.ID)).Height(32).Padding(0, 8).Radius(6).
									Background(tc.Canvas.Alpha(0.6)).AlignItems(ui.Center).Gap(8)
								row.Children(func() {
									icons.RenderFileIcon(c, it.Name, 14, tc.IconMuted)
									ui.Text(c, it.Name).FontSize(11).Font(theme.FontMono).TextColor(tc.Text).SingleLine().Grow(1)
									if it.Size > 0 {
										ui.Text(c, formatBytes(it.Size)).FontSize(10).TextColor(tc.TextMuted)
									}
									// Status pill
									switch it.Status {
									case "uploading":
										ui.Box(c).Radius(4).Padding(1, 5).Background(tc.Accent.Alpha(0.15)).Children(func() {
											ui.Text(c, "Uploading…").FontSize(9).FontWeight(600).TextColor(tc.Accent)
										})
									case "completed":
										ui.Box(c).Radius(4).Padding(1, 5).Background(tc.Success.Alpha(0.15)).Children(func() {
											ui.Text(c, "Uploaded").FontSize(9).FontWeight(600).TextColor(tc.Success)
										})
									case "error":
										ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
											ui.Box(c).Radius(4).Padding(1, 5).Background(tc.Error.Alpha(0.15)).Children(func() {
												ui.Text(c, "Failed").FontSize(9).FontWeight(600).TextColor(tc.Error)
											})
											if it.ErrorMsg != "" {
												ui.Text(c, truncRunes(it.ErrorMsg, 48)).FontSize(9).TextColor(tc.Error)
											}
										})
									default:
										ui.Box(c).Radius(4).Padding(1, 5).Background(tc.Text.Alpha(0.06)).Children(func() {
											ui.Text(c, "Pending").FontSize(9).TextColor(tc.TextMuted)
										})
									}
									if !a.RemoteUploadIsUploading {
										rmBtn := ui.Row(c).Size(18, 18).Radius(3).AlignItems(ui.Center).Justify(ui.Center)
										rmBtn.Children(func() {
											ui.Icon(c, icons.TablerX).Width(11).Height(11).TextColor(tc.IconMuted)
										})
										if rmBtn.Hovered() {
											rmBtn.Background(tc.Text.Alpha(0.08))
										}
										if rmBtn.Clicked() {
											a.removeRemoteUpload(it.ID)
										}
									}
								})
							}
						})
					})
				}
			})

			// Footer Actions
			ui.Row(c).Height(48).Padding(0, 16).AlignItems(ui.Center).
				Background(tc.Canvas).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Children(func() {
				cancelBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 12).
					BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				cancelBtn.Children(func() {
					ui.Text(c, "Close").FontSize(11).TextColor(tc.Text)
				})
				if cancelBtn.Hovered() {
					cancelBtn.Background(tc.Text.Alpha(0.05))
				}
				if cancelBtn.Clicked() {
					a.ShowRemoteUploadModal = false
				}

				ui.Box(c).Grow(1)

				queueSnap := a.remoteUploadQueueSnapshot()
				if len(queueSnap) > 0 {
					failedCount := 0
					for _, qit := range queueSnap {
						if qit.Status == "error" {
							failedCount++
						}
					}
					if failedCount > 0 && !a.RemoteUploadIsUploading {
						retryBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 12).
							Background(tc.Warning.Alpha(0.18)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.4)).
							AlignItems(ui.Center).Justify(ui.Center).Gap(5).Cursor(ui.CursorPointer)
						retryBtn.Children(func() {
							ui.Icon(c, icons.TablerRefresh).Width(12).Height(12).TextColor(tc.Warning)
							ui.Text(c, fmt.Sprintf("Retry Failed (%d)", failedCount)).FontSize(11).FontWeight(600).TextColor(tc.Warning)
						})
						if retryBtn.Clicked() && a.Engine != nil && a.Engine.RemoteFS != nil {
							a.RemoteUploadIsUploading = true
							targetDir := a.RemoteUploadTargetDir
							pending := a.remoteUploadQueueSnapshot()
							go func() {
								okCount, errCount := 0, 0
								for _, item := range pending {
									if item.Status != "error" {
										continue
									}
									a.runOnUI(func() {
										a.setRemoteUploadStatus(item.ID, "uploading", "")
										a.invalidateUI()
									})
									dest := path.Join(targetDir, item.Name)
									err := a.Engine.RemoteFS.UploadFileToRemote(item.LocalPath, dest)
									if err != nil {
										a.setRemoteUploadStatus(item.ID, "error", err.Error())
										errCount++
									} else {
										a.setRemoteUploadStatus(item.ID, "completed", "")
										okCount++
									}
								}
								a.runOnUI(func() {
									a.RemoteUploadIsUploading = false
									a.SSHUploadStatus = fmt.Sprintf("Retried: %d uploaded, %d failed", okCount, errCount)
									a.Workspace.Refresh()
									a.invalidateUI()
								})
							}()
						}
						ui.Box(c).Width(6)
					}
					uploadBtn := ui.Row(c).Height(30).Radius(6).Padding(0, 14).
						Background(tc.Accent).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
					uploadBtn.Children(func() {
						if a.RemoteUploadIsUploading {
							ui.Spinner(c).Size(12, 12).Label("Uploading")
							ui.Text(c, "Uploading…").FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
						} else {
							ui.Icon(c, icons.TablerUpload).Width(12).Height(12).TextColor(tc.AccentForeground)
							ui.Text(c, fmt.Sprintf("Upload All (%d)", len(queueSnap))).FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
						}
					})
					if !a.RemoteUploadIsUploading && uploadBtn.Clicked() && a.Engine != nil && a.Engine.RemoteFS != nil {
						a.RemoteUploadIsUploading = true
						a.SSHUploadStatus = fmt.Sprintf("Uploading %d item(s)…", len(queueSnap))
						targetDir := a.RemoteUploadTargetDir
						// Iterate a snapshot: Browse dialogs may append to the
						// live queue while this goroutine runs.
						pending := a.remoteUploadQueueSnapshot()
						go func() {
							okCount, errCount := 0, 0
							for _, item := range pending {
								if item.Status == "completed" {
									continue
								}
								a.runOnUI(func() {
									a.setRemoteUploadStatus(item.ID, "uploading", "")
									a.invalidateUI()
								})
								dest := path.Join(targetDir, item.Name)
								err := a.Engine.RemoteFS.UploadFileToRemote(item.LocalPath, dest)
								if err != nil {
									a.setRemoteUploadStatus(item.ID, "error", err.Error())
									errCount++
								} else {
									a.setRemoteUploadStatus(item.ID, "completed", "")
									okCount++
								}
								done := okCount + errCount
								total := len(pending)
								a.runOnUI(func() {
									a.SSHUploadStatus = fmt.Sprintf("Uploading… %d/%d done", done, total)
									a.invalidateUI()
								})
							}
							a.runOnUI(func() {
								a.RemoteUploadIsUploading = false
								if errCount > 0 {
									a.SSHUploadStatus = fmt.Sprintf("Uploaded %d item(s), %d failed", okCount, errCount)
								} else {
									a.SSHUploadStatus = fmt.Sprintf("Uploaded %d item(s)", okCount)
								}
								a.Workspace.Refresh()
								a.invalidateUI()
							})
						}()
					}
				}
			})
		})
	})
}

func formatBytes(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	} else if bytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	} else if bytes < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	}
	return fmt.Sprintf("%.1f GB", float64(bytes)/(1024*1024*1024))
}
