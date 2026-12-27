package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// studioForgeRoot returns the global ~/.forge-ade directory where Studio artifacts live.
func studioForgeRoot() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".forge-ade")
}

// isUnderForgeDir reports whether path resides inside ~/.forge-ade.
func isUnderForgeDir(path string) bool {
	root := studioForgeRoot()
	if root == "" || path == "" {
		return false
	}
	absRoot, err1 := filepath.Abs(root)
	absPath, err2 := filepath.Abs(path)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// studioImportAgentArtifacts imports the files the agent wrote during its
// last turn into the active studio project, restricted strictly to ~/.forge-ade.
func (a *AppUI) studioImportAgentArtifacts(sessionID string) {
	if a.Studio == nil || a.Agent == nil {
		return
	}
	proj := a.Studio.ActiveProject()
	if proj == nil {
		return
	}

	// Candidates: the turn's write/edit tool calls first, then the change list.
	candidates := a.Agent.LastTurnWrittenFiles(sessionID)
	for _, ch := range a.Agent.LastTurnChangedFiles(sessionID) {
		candidates = append(candidates, ch.Path)
	}

	// Studio v2 Bundle-per-Artifact sync: if the agent created/updated a bundle
	// under ~/.forge-ade/studio/artifacts/<art_id>/, rebuild index and auto-open it!
	if st := a.studioState(); st != nil && st.Store != nil {
		storeArtifactsDir := filepath.Join(filepath.Clean(st.Store.Root()), "artifacts")
		for _, path := range candidates {
			resolved := a.studioResolveImportPath(sessionID, path)
			resolved = append([]string{filepath.Clean(path)}, resolved...)
			for _, cleaned := range resolved {
				if !strings.HasPrefix(cleaned, storeArtifactsDir+string(os.PathSeparator)) {
					continue
				}
				rel, err := filepath.Rel(storeArtifactsDir, cleaned)
				if err != nil {
					continue
				}
				parts := strings.Split(rel, string(os.PathSeparator))
				if len(parts) > 0 && strings.HasPrefix(parts[0], "art_") {
					artID := parts[0]
					_ = st.Store.RebuildIndex()
					if m := st.openArtifact(artID); m != nil {
						a.studioWebviewReload = true
						a.queueToast(ui.Toast{
							Title:       "Opened " + m.Kind.DisplayLabel(),
							Description: m.Title,
							Type:        "success",
						})
						return
					}
				}
			}
		}
	}

	for _, path := range candidates {
		for _, full := range a.studioResolveImportPath(sessionID, path) {
			if !isUnderForgeDir(full) {
				continue
			}
			flavor, targetType := detectPathFlavor(full)
			if targetType != "" && targetType != proj.Type {
				a.studioEnsureProjectForType(targetType)
				proj = a.Studio.ActiveProject()
			}
			imported, err := a.Studio.ImportAgentArtifact(full)
			if err != nil {
				continue
			}
			if imported {
				a.StudioPreviewPath = ""
				a.studioArtifactScanAt = time.Time{}
				a.studioArtifactCache = nil
				a.studioWebviewReload = true
				a.queueToast(ui.Toast{
					Title:       "Studio Import (" + strings.ToUpper(flavor) + ")",
					Description: filepath.Base(full) + " → " + proj.Name,
					Type:        "success",
				})
				return
			}
		}
	}
}

// studioResolveImportPath expands ~ and resolves a possibly-relative turn
// file against the agent session's workspace first, then the app workspace,
// then the home directory (a no-workspace session's files usually land
// under the user's home).
func (a *AppUI) studioResolveImportPath(sessionID, path string) []string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if filepath.IsAbs(path) {
		return []string{path}
	}
	var out []string
	if ws := a.Agent.SessionWorkspacePath(sessionID); ws != "" {
		out = append(out, filepath.Join(ws, path))
	}
	if a.Workspace != nil && a.Workspace.RootDir != "" {
		out = append(out, filepath.Join(a.Workspace.RootDir, path))
	}
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, filepath.Join(home, path))
	}
	return out
}

// studioArtifactFile is one browsable file the agent produced.
type studioArtifactFile struct {
	Path    string
	ModTime time.Time
}

// studioArtifactDirs lists the roots the explorer scans, strictly scoped to
// ~/.forge-ade/artifacts (plus legacy studio/slides/motion/3d/scenes folders),
// never ~/.forge-ade root itself so session/memory/board .md files never leak.
func (a *AppUI) studioArtifactDirs(_ string) []string {
	root := studioForgeRoot()
	if root == "" {
		return nil
	}
	candidates := []string{
		filepath.Join(root, "artifacts"),
		filepath.Join(root, "studio"),
		filepath.Join(root, "slides"),
		filepath.Join(root, "motion"),
		filepath.Join(root, "3d"),
		filepath.Join(root, "scenes"),
	}
	seen := map[string]bool{}
	var roots []string
	for _, p := range candidates {
		if seen[p] {
			continue
		}
		seen[p] = true
		if _, err := os.Stat(p); err == nil {
			roots = append(roots, p)
		}
	}
	return roots
}

// isSessionOrInternalMarkdown filters out UUID session dumps and internal
// instruction markdown files so only genuine creative artifacts appear.
func isSessionOrInternalMarkdown(name string) bool {
	lower := strings.ToLower(name)
	if !strings.HasSuffix(lower, ".md") {
		return false
	}
	if lower == "board_instructions.md" || lower == "readme.md" {
		return true
	}
	stem := strings.TrimSuffix(lower, ".md")
	// UUID v4 pattern: 8-4-4-4-12 hex chars (36 chars with 4 dashes).
	if len(stem) == 36 && stem[8] == '-' && stem[13] == '-' && stem[18] == '-' && stem[23] == '-' {
		return true
	}
	return false
}

// studioScanArtifactFiles browses ~/.forge-ade for creative artifacts (html/md/js/pdf/pptx),
// newest first. Scans are cached for 2s so the per-frame render never walks disk every frame.
func (a *AppUI) studioScanArtifactFiles(sessionID string) []studioArtifactFile {
	if !a.studioArtifactScanAt.IsZero() && time.Since(a.studioArtifactScanAt) < 2*time.Second {
		return a.studioArtifactCache
	}
	a.studioArtifactScanAt = time.Now()

	skipDir := map[string]bool{
		".git": true, "node_modules": true, "skills": true, "plugins": true,
		"memory": true, "sessions": true, "attachments": true, "logs": true,
		"cache": true, "outputs": true, "build": true, ".zcode": true, "studio_temp": true,
	}
	var files []studioArtifactFile
	seenFile := map[string]bool{}
	var walk func(root string, depth int)
	walk = func(root string, depth int) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return
		}
		for _, e := range entries {
			p := filepath.Join(root, e.Name())
			if e.IsDir() {
				if depth < 3 && !skipDir[e.Name()] {
					walk(p, depth+1)
				}
				continue
			}
			if seenFile[p] || isSessionOrInternalMarkdown(e.Name()) {
				continue
			}
			switch strings.ToLower(filepath.Ext(e.Name())) {
			case ".html", ".htm", ".md", ".js", ".jsx", ".tsx", ".pdf", ".pptx", ".png", ".jpg", ".jpeg", ".webp", ".svg", ".mp4", ".webm", ".mov":
			default:
				continue
			}
			seenFile[p] = true
			if info, err := e.Info(); err == nil {
				files = append(files, studioArtifactFile{Path: p, ModTime: info.ModTime()})
			}
		}
	}
	for _, r := range a.studioArtifactDirs(sessionID) {
		walk(r, 0)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime.After(files[j].ModTime) })
	if len(files) > 40 {
		files = files[:40]
	}
	a.studioArtifactCache = files
	return files
}

// studioImportArtifactFile imports an artifact from ~/.forge-ade into the active project,
// or opens external files in viewer-only preview mode without adding them to artifacts.
func (a *AppUI) studioImportArtifactFile(path string) {
	if !isUnderForgeDir(path) {
		a.openStudioPreviewFile(path)
		return
	}
	a.StudioPreviewPath = ""
	flavor, targetType := detectPathFlavor(path)
	if targetType != "" && a.Studio != nil {
		if cur := a.Studio.ActiveProject(); cur == nil || cur.Type != targetType {
			a.studioEnsureProjectForType(targetType)
		}
	}
	imported, err := a.Studio.ImportAgentArtifact(path)
	if err != nil || !imported {
		msg := "not importable into the active project"
		if err != nil {
			msg = err.Error()
		}
		a.queueToast(ui.Toast{Title: "Import Failed", Description: msg, Type: "error"})
		return
	}
	a.queueToast(ui.Toast{
		Title:       "Studio Import (" + strings.ToUpper(flavor) + ")",
		Description: filepath.Base(path) + " → unified viewer",
		Type:        "success",
	})
	a.invalidateUI()
}

// renderStudioArtifactsPane draws the browsable list of ~/.forge-ade artifacts
// in the Right Sidebar; clicking a row loads it into the active project's viewer.
func (a *AppUI) renderStudioArtifactsPane(c *ui.Context, tc theme.ThemeColors) {
	sessionID := ""
	if a.Agent != nil {
		sessionID = a.Agent.ActiveSessionID
	}
	files := a.studioScanArtifactFiles(sessionID)
	activeEntry := ""
	if a.Studio != nil && a.StudioPreviewPath == "" {
		if proj := a.Studio.ActiveProject(); proj != nil {
			if ver := proj.ActiveVersion(); ver != nil {
				activeEntry = ver.Data.EntryHTML
			}
		}
	}

	ui.Column(c.Key("studio-artifacts-pane")).Grow(1).FillHeight().Background(tc.Canvas).Children(func() {
		// Header Toolbar
		ui.Row(c.Key("artifacts-toolbar")).Height(36).Padding(0, 12).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
			ui.Icon(c, icons.TablerFolderOpen).Width(14).Height(14).TextColor(tc.Accent)
			ui.Text(c, "Artifacts").FontSize(12).FontWeight(600).TextColor(tc.Text)
			ui.Row(c).Padding(1, 5).Radius(3).Background(tc.Accent.Alpha(0.12)).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", len(files))).FontSize(10).FontWeight(600).TextColor(tc.Accent)
			})
			ui.Row(c).Padding(1, 5).Radius(3).Background(tc.ToolbarControl).Children(func() {
				ui.Text(c, "~/.forge-ade").FontSize(9).FontWeight(500).TextColor(tc.TextMuted)
			})
			ui.Box(c).Grow(1)

			// Rescan / Refresh
			refreshBtn := IconButton(c, tc, icons.TablerRefresh, 12)
			refreshBtn.Tooltip("Rescan ~/.forge-ade artifacts")
			if refreshBtn.Clicked() {
				a.studioArtifactScanAt = time.Time{}
				a.studioArtifactCache = nil
			}
		})

		// Filter Query Input
		ui.Row(c).Padding(6, 10).Children(func() {
			ui.TextInput(c, &a.StudioArtifactFilterQuery).Placeholder("Filter ~/.forge-ade/artifacts...").Grow(1)
		})

		// Filter files by query if set
		filtered := files
		if q := strings.TrimSpace(strings.ToLower(a.StudioArtifactFilterQuery)); q != "" {
			var match []studioArtifactFile
			for _, f := range files {
				if strings.Contains(strings.ToLower(filepath.Base(f.Path)), q) {
					match = append(match, f)
				}
			}
			filtered = match
		}

		if len(filtered) == 0 {
			ui.Column(c).Grow(1).Padding(24, 16).AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, icons.TablerSparkles).Width(24).Height(24).TextColor(tc.IconMuted)
				ui.Text(c, "No artifacts in ~/.forge-ade/artifacts").FontSize(12).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, "Ask Studio Agent to generate slides, motion, or 3D scenes — outputs are saved to ~/.forge-ade.").
					FontSize(11).TextColor(tc.TextMuted).Center()
			})
			return
		}

		ui.Scroll(c.Key("artifacts-list")).Grow(1).Children(func() {
			ui.Column(c).Padding(4, 8).Gap(2).Children(func() {
				for _, f := range filtered {
					f := f
					name := filepath.Base(f.Path)
					isActive := activeEntry != "" && activeEntry == f.Path
					row := ui.Row(c.Key("artifact-"+name+"-"+fmt.Sprint(f.ModTime.Unix()))).Height(34).Padding(0, 8).Radius(6).
						Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if isActive {
						row.Background(tc.Accent.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35))
					}
					row.Children(func() {
						flavor, _ := detectPathFlavor(f.Path)
						switch flavor {
						case "motion":
							ui.Icon(c, icons.TablerMovie).Width(14).Height(14).TextColor(tc.Accent)
						case "3d":
							ui.Icon(c, icons.TablerRotate).Width(14).Height(14).TextColor(tc.Success)
						case "pdf":
							ui.Icon(c, icons.TablerFileText).Width(14).Height(14).TextColor(tc.Error)
						case "pptx":
							ui.Icon(c, icons.TablerPresentation).Width(14).Height(14).TextColor(tc.Warning)
						case "slides":
							ui.Icon(c, icons.TablerPresentation).Width(14).Height(14).TextColor(tc.Accent)
						default:
							ui.Icon(c, icons.TablerFile).Width(14).Height(14).TextColor(tc.IconMuted)
						}
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, name).FontSize(11).FontWeight(600).TextColor(tc.Text).SingleLine()
							ui.Text(c, flavor).FontSize(9).TextColor(tc.TextMuted).SingleLine()
						})
						ui.Text(c, relativeTime(f.ModTime)).FontSize(9).TextColor(tc.TextMuted)
					})
					if !isActive && row.Hovered() {
						row.Background(tc.ToolbarControlHover)
					}
					if row.Clicked() {
						a.studioImportArtifactFile(f.Path)
					}
				}
			})
		})
	})
}

// openStudioWebView opens or navigates the dedicated studio webview. bg is
