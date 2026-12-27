package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// studioSendArtifactToAgent implements CR-S10 cross-mode bridge:
// Attaches @artifact:<slug>@v<N> to the active ModeAgent composer and switches cleanly to ModeAgent.
func (a *AppUI) studioSendArtifactToAgent(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	mention := fmt.Sprintf("@artifact:%s@v%d", m.Slug, m.ActiveVersion)
	if a.Agent != nil {
		if cur := strings.TrimSpace(a.Agent.InputText); cur != "" {
			a.Agent.InputText = cur + " " + mention
		} else {
			a.Agent.InputText = mention + " "
		}
	}
	a.setMode(ModeAgent)
	a.IsGitClientOpen = false
	a.EditorPaneOpen = false
	a.AgentViewMode = AgentViewChat
	a.queueToast(ui.Toast{Title: "Attached to Agent", Description: mention, Type: "success"})
}

// studioOpenArtifactInCodeEditor opens the artifact's current/index.html (or artifact.json)
// directly inside ModeEditor without breaking Studio live hot-reload.
func (a *AppUI) studioOpenArtifactInCodeEditor(m *corestudio.ArtifactManifest) {
	if m == nil {
		return
	}
	st := a.studioState()
	if st.Store == nil {
		return
	}
	target := st.Store.EntryHTMLPath(m.ID)
	if m.Kind == corestudio.KindPaint || !fileExists(target) {
		target = filepath.Join(st.Store.ArtifactDir(m.ID), "artifact.json")
	}
	if !fileExists(target) {
		a.queueToast(ui.Toast{Title: "Source file missing", Description: target, Type: "error"})
		return
	}
	a.setMode(ModeEditor)
	a.IsGitClientOpen = false
	if a.Editor != nil {
		_, _ = a.Editor.OpenFile(target, filepath.Base(target))
	}
}

// studioExportArtifactToWorkspaceRepo copies the active artifact into a chosen folder
// inside the active workspace repo so Git tracks the exported files.
func (a *AppUI) studioExportArtifactToWorkspaceRepo(m *corestudio.ArtifactManifest, relDir string) {
	if m == nil || a.Workspace == nil || strings.TrimSpace(a.Workspace.RootDir) == "" {
		a.queueToast(ui.Toast{Title: "No active workspace repo", Type: "error"})
		return
	}
	st := a.studioState()
	if relDir == "" {
		relDir = "web/public/demos"
	}
	destDir := filepath.Join(a.Workspace.RootDir, relDir)
	copied, err := corestudio.ExportToRepo(st.Store, m.ID, destDir)
	if err != nil {
		a.queueToast(ui.Toast{Title: "Repo Export Failed", Description: err.Error(), Type: "error"})
		return
	}
	if a.Git != nil {
		a.Git.RefreshAsync()
	}
	a.queueToast(ui.Toast{
		Title:       "Exported to Repo",
		Description: fmt.Sprintf("Copied %d files to %s", len(copied), relDir),
		Type:        "success",
	})
}

// studioAttachArtifactToBoardTask links the artifact reference into a Kanban board task.
func (a *AppUI) studioAttachArtifactToBoardTask(m *corestudio.ArtifactManifest, taskID string) {
	if m == nil || a.Board == nil || a.Board.Data == nil {
		return
	}
	ref := fmt.Sprintf("@artifact:%s@v%d", m.Slug, m.ActiveVersion)
	for ci := range a.Board.Data.Columns {
		for ti := range a.Board.Data.Columns[ci].Tasks {
			t := a.Board.Data.Columns[ci].Tasks[ti]
			if t != nil && t.ID == taskID {
				updated := strings.TrimSpace(t.Description + "\n\nVisual Artifact: " + ref)
				if _, err := a.Board.AddTask(t.Title, updated, t.Status, t.Priority); err == nil {
					a.queueToast(ui.Toast{Title: "Attached to Board Task", Description: ref, Type: "success"})
				}
				return
			}
		}
	}
}
