package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/core/agentsession"
	internalgit "github.com/hasdev/forge-ade/core/git"
)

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
