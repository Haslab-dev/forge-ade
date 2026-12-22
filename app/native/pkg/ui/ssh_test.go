package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/terminal"
	"github.com/hasdev/forge-ade/core/remotefs"
)

func TestParseSSHWorkspaceURI(t *testing.T) {
	connID, remotePath, displayHost, folderName := parseSSHWorkspaceURI("ssh://vps-prod/var/www/my-app")
	if connID != "vps-prod" {
		t.Fatalf("expected connID vps-prod, got %s", connID)
	}
	if remotePath != "/var/www/my-app" {
		t.Fatalf("expected remotePath /var/www/my-app, got %s", remotePath)
	}
	if folderName != "my-app" {
		t.Fatalf("expected folderName my-app, got %s", folderName)
	}
	if displayHost != "vps-prod" {
		t.Fatalf("expected displayHost vps-prod, got %s", displayHost)
	}

	// Root path
	connID, remotePath, _, folderName = parseSSHWorkspaceURI("ssh://host-123/")
	if connID != "host-123" {
		t.Fatalf("expected connID host-123, got %s", connID)
	}
	if remotePath != "/" {
		t.Fatalf("expected remotePath /, got %s", remotePath)
	}
	if folderName != "remote-root" {
		t.Fatalf("expected folderName remote-root, got %s", folderName)
	}
}

func TestSSHSavedConfigsPersistence(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "forge-ssh-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)

	if len(app.SSHSavedConfigs) != 0 {
		t.Fatalf("expected 0 initial configs, got %d", len(app.SSHSavedConfigs))
	}

	cfg := remotefs.SSHConfig{
		ID:         "ssh-test-1",
		Label:      "Staging VPS",
		Host:       "192.168.1.100",
		Port:       2222,
		User:       "deploy",
		AuthType:   "key_file",
		KeyPath:    "~/.ssh/staging",
		RemotePath: "/srv/app",
	}

	app.SaveSSHConfig(cfg)
	if len(app.SSHSavedConfigs) != 1 {
		t.Fatalf("expected 1 saved config, got %d", len(app.SSHSavedConfigs))
	}

	// Verify file was written to disk
	storagePath := filepath.Join(tmpDir, sshSavedHostsFile)
	if _, err := os.Stat(storagePath); os.IsNotExist(err) {
		t.Fatalf("storage file %s was not written", storagePath)
	}

	// Load into a new AppUI
	app2 := NewAppUI(eng, tmpDir)
	app2.LoadSavedSSHConfigs()
	if len(app2.SSHSavedConfigs) != 1 {
		t.Fatalf("expected 1 loaded config in app2, got %d", len(app2.SSHSavedConfigs))
	}
	if app2.SSHSavedConfigs[0].Label != "Staging VPS" {
		t.Fatalf("expected Staging VPS, got %s", app2.SSHSavedConfigs[0].Label)
	}

	// Delete config also cleans up matching RecentWorkspaces / OpenWorkspaces
	app.RecentWorkspaces = append(app.RecentWorkspaces, "ssh://ssh-test-1/srv/app")
	app.OpenWorkspaces = append(app.OpenWorkspaces, "ssh://ssh-test-1/srv/app")
	app.DeleteSSHConfig("ssh-test-1")
	if len(app.SSHSavedConfigs) != 0 {
		t.Fatalf("expected 0 configs after delete, got %d", len(app.SSHSavedConfigs))
	}
	for _, rw := range app.RecentWorkspaces {
		if rw == "ssh://ssh-test-1/srv/app" {
			t.Fatalf("expected ssh://ssh-test-1/srv/app removed from RecentWorkspaces")
		}
	}
	for _, ow := range app.OpenWorkspaces {
		if ow == "ssh://ssh-test-1/srv/app" {
			t.Fatalf("expected ssh://ssh-test-1/srv/app removed from OpenWorkspaces")
		}
	}
}

func TestSSHModalControlsAndForm(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "forge-ssh-modal-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)

	app.OpenSSHModal()
	if !app.ShowSSHModal {
		t.Fatal("expected ShowSSHModal to be true")
	}

	// Form defaults
	if app.SSHPort != 22 {
		t.Fatalf("expected default port 22, got %d", app.SSHPort)
	}
	if app.SSHAuthType != "key_file" {
		t.Fatalf("expected default authType key_file, got %s", app.SSHAuthType)
	}

	// Load config
	app.LoadSSHConfig(remotefs.SSHConfig{
		ID:         "test-id",
		Label:      "Dev Server",
		Host:       "dev.local",
		Port:       2200,
		User:       "ubuntu",
		AuthType:   "password",
		Password:   "secret",
		RemotePath: "/home/ubuntu/app",
	})

	if app.SSHHost != "dev.local" || app.SSHPort != 2200 || app.SSHAuthType != "password" {
		t.Fatalf("form fields not populated correctly: %+v", app)
	}

	// Disconnect SSH
	app.switchWorkspace("ssh://test-conn/var/www")
	if !app.Workspace.IsRemote() && app.Workspace.RootDir != "ssh://test-conn/var/www" {
		t.Fatalf("expected remote workspace root, got %s", app.Workspace.RootDir)
	}

	app.DisconnectSSH()
	if app.Workspace.RootDir == "ssh://test-conn/var/www" {
		t.Fatalf("expected local workspace after DisconnectSSH, got %s", app.Workspace.RootDir)
	}
}

func TestSSHRemoteTerminalAndWorkspacePaths(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "forge-ssh-term-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)

	// Switch to SSH workspace
	app.switchWorkspace("ssh://prod-server/var/www/my-app")
	if !app.Workspace.IsRemote() {
		t.Fatalf("expected remote workspace")
	}

	// 1. ResolveFullPath test
	resolved := app.Workspace.ResolveFullPath("src/index.js")
	if resolved != "ssh://prod-server/var/www/my-app/src/index.js" {
		t.Fatalf("expected clean ssh URI without corruption, got %s", resolved)
	}

	// 2. Terminal session name resolution in drawer
	title, _ := app.newTerminalSession()
	if title != "my-app" {
		t.Fatalf("expected terminal title 'my-app' for remote workspace, got %s", title)
	}

	// 3. Open remote terminal path
	app.openRemoteTerminalPath("ssh://prod-server/var/www/my-app/backend")
	if app.Terminal == nil {
		t.Fatalf("expected terminal to be created")
	}
}

func TestSSHPersistentTerminalAcrossWorkspaceSwitch(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "forge-ssh-persist-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	defer app.Close()

	cfg := remotefs.SSHConfig{
		ID:         "ssh-pchain-1",
		Label:      "pchain-api",
		Host:       "10.0.0.5",
		Port:       22,
		User:       "deploy",
		AuthType:   "key_file",
		RemotePath: "/var/www/pchain-api",
	}
	app.SaveSSHConfig(cfg)
	app.switchWorkspace(buildRemoteWorkspaceURI(cfg.ID, cfg.RemotePath))

	if app.Mode != ModeAgent {
		t.Fatalf("expected ModeAgent (%d), got %d", ModeAgent, app.Mode)
	}

	app.connectSSHShell(cfg)
	if len(app.RemoteMainTabs) != 1 {
		t.Fatalf("expected 1 RemoteMainTab after connectSSHShell, got %d", len(app.RemoteMainTabs))
	}
	if app.ActiveRemoteMainTabID != app.RemoteMainTabs[0].ID {
		t.Fatalf("expected ActiveRemoteMainTabID %q, got %q", app.RemoteMainTabs[0].ID, app.ActiveRemoteMainTabID)
	}
	if app.ShowAgentBottomTerminal {
		t.Fatalf("expected ShowAgentBottomTerminal to remain false (remote shell belongs in main pane)")
	}
	if app.RemoteTerminal == nil || app.RemoteTerminal.TabCount() == 0 {
		t.Fatalf("expected RemoteTerminal to have at least 1 tab")
	}
	if app.displayedTerminal() != app.RemoteTerminal {
		t.Fatalf("expected displayedTerminal() to return RemoteTerminal when remote main tab is active")
	}

	// Switch to a different local workspace (simulating switching agent tabs/workspaces)
	otherDir, err := os.MkdirTemp("", "forge-other-ws-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(otherDir)

	app.switchWorkspace(otherDir)
	if len(app.RemoteMainTabs) != 1 {
		t.Fatalf("expected RemoteMainTabs to persist across workspace switch, got %d", len(app.RemoteMainTabs))
	}
	if app.RemoteTerminal.TabCount() == 0 {
		t.Fatalf("expected RemoteTerminal tabs to persist across workspace switch")
	}
	// Re-activating the remote main-pane tab restores RemoteTerminal in main pane
	app.activateRemoteMainTab(app.RemoteMainTabs[0].ID)
	if app.displayedTerminal() != app.RemoteTerminal {
		t.Fatalf("expected displayedTerminal() to return RemoteTerminal after re-activating tab")
	}

	// Opening a second SSH shell creates a second remote tab in the main pane
	// so users can run multiple concurrent remote terminals.
	app.connectSSHShell(cfg)
	if len(app.RemoteMainTabs) != 2 {
		t.Fatalf("expected 2 remote tabs after opening second shell, got %d (%+v)", len(app.RemoteMainTabs), app.RemoteMainTabs)
	}
	if app.RemoteMainTabs[0].ID == app.RemoteMainTabs[1].ID {
		t.Fatalf("expected distinct tab IDs, got %+v", app.RemoteMainTabs)
	}

	app.closeRemoteMainTab(app.RemoteMainTabs[1].ID)
	app.closeRemoteMainTab(app.RemoteMainTabs[0].ID)
	if len(app.RemoteMainTabs) != 0 || app.ActiveRemoteMainTabID != "" {
		t.Fatalf("expected RemoteMainTabs and ActiveRemoteMainTabID cleared after close")
	}
}

func TestSSHWorkspaceDeduplication(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "forge-ssh-dedup-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	defer app.Close()

	// Save two configs pointing to the exact same host+user+port+path: SaveSSHConfig must deduplicate.
	app.SaveSSHConfig(remotefs.SSHConfig{
		ID:         "ssh-old-1",
		Host:       "prod.example.com",
		Port:       22,
		User:       "ubuntu",
		RemotePath: "/srv/pchain-api/",
	})
	app.SaveSSHConfig(remotefs.SSHConfig{
		ID:         "ssh-new-2",
		Host:       "prod.example.com",
		Port:       22,
		User:       "ubuntu",
		RemotePath: "/srv/pchain-api",
	})
	if len(app.SSHSavedConfigs) != 1 || app.SSHSavedConfigs[0].ID != "ssh-new-2" {
		t.Fatalf("expected SaveSSHConfig to deduplicate identical targets, got %+v", app.SSHSavedConfigs)
	}

	// normalizeWorkspaceKey should collapse trailing slashes on ssh:// URIs.
	k1 := normalizeWorkspaceKey("ssh://ssh-new-2/srv/pchain-api/")
	k2 := normalizeWorkspaceKey("ssh://ssh-new-2/srv/pchain-api")
	if k1 != k2 {
		t.Fatalf("expected trailing-slash SSH URIs to share key: %q vs %q", k1, k2)
	}

	// buildRemoteWorkspaceURI should normalize missing leading slash & trailing slash.
	if got := buildRemoteWorkspaceURI("conn1", "var/www/app/"); got != "ssh://conn1/var/www/app" {
		t.Fatalf("unexpected buildRemoteWorkspaceURI: %q", got)
	}
}

func TestUXAuditFixes_EditorTerminalAndSSH(t *testing.T) {
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	defer app.Close()

	// 1. Editor Mix-Pane bottom terminal toggle uses ShowBottomTerminal.
	app.Mode = ModeAgent
	app.EditorPaneOpen = true
	app.ShowBottomTerminal = false
	app.toggleBottomTerminal()
	if !app.ShowBottomTerminal || !app.isBottomTerminalVisible() {
		t.Fatal("expected toggleBottomTerminal in Editor Mix-Pane to toggle ShowBottomTerminal")
	}

	// 2. ResetSSHForm defaults remote path to empty (remote $HOME), not /var/www.
	app.ResetSSHForm()
	if app.SSHRemotePath != "" {
		t.Fatalf("expected default SSHRemotePath to be empty, got %q", app.SSHRemotePath)
	}

	// 3. sshHostActive matches strictly on connID == cfg.ID, not substring Host.
	app.Workspace.RootDir = "ssh://conn-a/srv/app"
	if app.sshHostActive(remotefs.SSHConfig{ID: "conn-b", Host: "conn-a"}) {
		t.Fatal("expected sshHostActive not to match on Host substring when ID differs")
	}
	if !app.sshHostActive(remotefs.SSHConfig{ID: "conn-a", Host: "other"}) {
		t.Fatal("expected sshHostActive to match when connID == cfg.ID")
	}

	// 4. connectSSHShell closes ShowSSHModal.
	app.ShowSSHModal = true
	app.connectSSHShell(remotefs.SSHConfig{ID: "conn-a", Host: "127.0.0.1"})
	if app.ShowSSHModal {
		t.Fatal("expected connectSSHShell to close ShowSSHModal")
	}
}

func TestDisconnectSSHClosesCachedWorkspaceSSHTerminals(t *testing.T) {
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	defer app.Close()

	sshKey := normalizeWorkspaceKey("ssh://conn-leak/srv/app")
	localKey := normalizeWorkspaceKey(tmpDir)

	sshAgentTS := terminal.NewTerminalStateDeferred("ssh://conn-leak/srv/app")
	sshEditorTS := terminal.NewTerminalStateDeferred("ssh://conn-leak/srv/app")
	localAgentTS := terminal.NewTerminalStateDeferred(tmpDir)

	app.AgentWorkspaceTerminals[sshKey] = sshAgentTS
	app.EditorBottomWorkspaceTerminals[sshKey] = sshEditorTS
	app.AgentWorkspaceTerminals[localKey] = localAgentTS
	app.AgentTerminal = sshAgentTS

	app.closeWorkspaceSSHTerminals(map[string]bool{"conn-leak": true})

	if _, ok := app.AgentWorkspaceTerminals[sshKey]; ok {
		t.Fatal("expected SSH AgentWorkspaceTerminals entry to be removed after disconnect")
	}
	if _, ok := app.EditorBottomWorkspaceTerminals[sshKey]; ok {
		t.Fatal("expected SSH EditorBottomWorkspaceTerminals entry to be removed after disconnect")
	}
	if _, ok := app.AgentWorkspaceTerminals[localKey]; !ok {
		t.Fatal("expected local AgentWorkspaceTerminals entry to remain intact")
	}
	if !sshAgentTS.IsExited() || !sshEditorTS.IsExited() {
		t.Fatal("expected disconnected SSH terminal states to be closed and marked exited")
	}
	if localAgentTS.MatchesSSHConnection("conn-leak") {
		t.Fatal("expected local terminal not to match SSH connection")
	}
}
