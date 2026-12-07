package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Haslab-dev/RakitKode/search"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/app/native/pkg/workspace"
)

// Shared project explorer: the hierarchical tree, its context menus, and the
// right-drawer Files pane. The agent sidebar's Files view and the drawer pane
// render the same tree, mirroring forge-ade's SidebarFileExplorer.

func (a *AppUI) collapseAllExplorerFolders() {
	for k := range a.ExpandedFileTreeFolders {
		a.ExpandedFileTreeFolders[k] = false
	}
	for _, n := range a.explorerTreeCached {
		if n.IsDir {
			a.ExpandedFileTreeFolders[n.RelativePath] = false
		}
	}
}

// renderExplorerTree renders the hierarchical workspace tree with context
// menus, shared by the sidebar Files view and the drawer Files pane.
func (a *AppUI) renderExplorerTree(c *ui.Context, tc theme.ThemeColors) {
	ws := a.activeExplorerWorkspace()
	if ws == nil {
		return
	}
	// Lazy per-directory loading (webview GetDirectoryTree parity): when an
	// expanded folder was never listed, read it live before building the
	// tree so expanding always reveals real children.
	var ensureLoaded func(nodes []*FileTreeNode, depth int) bool
	if ws.FilterQuery == "" && !ws.IsRemote() {
		ensureLoaded = func(nodes []*FileTreeNode, depth int) bool {
			loadedAny := false
			for _, n := range nodes {
				if !n.IsDir {
					continue
				}
				if a.isFolderExpanded(n.RelativePath, depth) {
					if len(n.Children) == 0 && ws.NeedsLoad(n.RelativePath) {
						ws.LoadDir(n.RelativePath)
						loadedAny = true
					}
					if ensureLoaded(n.Children, depth+1) {
						loadedAny = true
					}
				}
			}
			return loadedAny
		}
	} else {
		ensureLoaded = func(nodes []*FileTreeNode, depth int) bool { return false }
	}

	wsVer := ws.SnapshotVersion()
	var treeNodes []*FileTreeNode
	if a.explorerTreeCached != nil &&
		a.explorerTreeRoot == ws.RootDir &&
		a.explorerTreeVersion == wsVer &&
		a.explorerTreeQuery == ws.FilterQuery {
		treeNodes = a.explorerTreeCached
	} else {
		filtered := ws.FilteredFiles()
		treeNodes = buildFileTree(filtered, ws.RootDir)
		for pass := 0; pass < 3; pass++ {
			if !ensureLoaded(treeNodes, 0) {
				break
			}
			filtered = ws.FilteredFiles()
			treeNodes = buildFileTree(filtered, ws.RootDir)
		}
		a.explorerTreeRoot = ws.RootDir
		a.explorerTreeVersion = ws.SnapshotVersion()
		a.explorerTreeQuery = ws.FilterQuery
		a.explorerTreeCached = treeNodes
	}

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(2, 6).Gap(0).Children(func() {
			// No workspace opened yet — invite the user to open a folder.
			if ws.RootDir == "" {
				ui.Column(c).Padding(16, 12).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "No folder opened").FontSize(12).TextColor(tc.TextMuted)
					openBtn := ui.Row(c).Height(28).Radius(6).Padding(0, 12).Gap(6).AlignItems(ui.Center).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
					openBtn.Children(func() {
						ui.Icon(c, icons.TablerFolder).Width(13).Height(13).TextColor(tc.Accent)
						ui.Text(c, "Open Folder…").FontSize(11).FontWeight(500).TextColor(tc.Text)
					})
					if openBtn.Clicked() {
						a.openExplorerFolder()
					}
				})
				return
			}
			var renderNode func(node *FileTreeNode, depth int)
			renderNode = func(node *FileTreeNode, depth int) {
				indent := float32(4 + depth*14)

				if node.IsDir {
					isOpen := a.isFolderExpanded(node.RelativePath, depth)
					row := ui.Row(c.Key("fdir-"+node.RelativePath)).Height(FileTreeRowHeight).Radius(4).
						Padding(0, 6, 0, indent).Gap(4).AlignItems(ui.Center)
					row.Children(func() {
						if isOpen {
							ui.Icon(c, icons.TablerChevronDown).Width(11).Height(11).TextColor(tc.IconMuted)
							ui.Icon(c, icons.TablerFolderOpen).Width(14).Height(14).TextColor(tc.Accent)
						} else {
							ui.Icon(c, icons.TablerChevronRight).Width(11).Height(11).TextColor(tc.IconMuted)
							ui.Icon(c, icons.TablerFolder).Width(14).Height(14).TextColor(tc.IconMuted)
						}
						ui.Text(c, node.Name).FontSize(12).FontWeight(500).Grow(1).SingleLine()
					})
					if row.Hovered() {
						row.Background(tc.Text.Alpha(0.04))
					}
					if row.Clicked() {
						a.ExpandedFileTreeFolders[node.RelativePath] = !isOpen
						if !isOpen {
							a.explorerTreeVersion = 0
							if ws.NeedsLoad(node.RelativePath) {
								go func(p string) {
									ws.LoadDir(p)
									if a.Window != nil {
										a.Window.Invalidate()
									}
								}(node.RelativePath)
							}
						}
					}
					a.attachExplorerMenu(c, row, node, tc)

					if isOpen {
						for _, child := range node.Children {
							renderNode(child, depth+1)
						}
					}
				} else {
					// File node
					selected := (a.SelectedFile == node.RelativePath)
					dirty := false
					if doc := a.Editor.GetDoc(node.FullPath); doc != nil && doc.Editor.Buffer.Modified() {
						dirty = true
					}

					row := ui.Row(c.Key("ffile-"+node.RelativePath)).Height(FileTreeRowHeight).Radius(4).
						Padding(0, 6, 0, indent+15).Gap(6).AlignItems(ui.Center)
					row.Children(func() {
						icons.RenderFileIcon(c, node.RelativePath, 14, tc.IconMuted)
						ui.Text(c, node.Name).FontSize(12).Grow(1).SingleLine()
						if dirty {
							ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warning)
						}
					})
					if selected {
						row.Background(tc.Accent.Alpha(0.12))
					} else if row.Hovered() {
						row.Background(tc.Text.Alpha(0.04))
					}
					if row.Clicked() {
						a.openExplorerNode(node)
					}
					a.attachExplorerMenu(c, row, node, tc)
				}
			}

			if len(treeNodes) == 0 {
				if strings.HasPrefix(ws.RootDir, "ssh://") {
					ui.Column(c).Padding(16, 12).Gap(8).AlignItems(ui.Center).Children(func() {
						if ws.IsRefreshing() {
							ui.Text(c, "Loading remote files...").FontSize(11).TextColor(tc.TextMuted)
						} else {
							ui.Text(c, "No remote files found").FontSize(11).TextColor(tc.TextMuted)
							refreshBtn := ui.Row(c).Height(26).Radius(5).Padding(0, 10).
								Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
								AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
							refreshBtn.Children(func() {
								ui.Icon(c, icons.TablerRefresh).Width(12).Height(12).TextColor(tc.Accent)
								ui.Text(c, "Refresh Remote Explorer").FontSize(10).FontWeight(500).TextColor(tc.Text)
							})
							if refreshBtn.Clicked() {
								wsRef := ws
								go func() {
									if wsRef != nil {
										wsRef.Refresh()
									}
									a.runOnUI(func() {
										a.explorerTreeVersion = 0
										a.invalidateUI()
									})
								}()
							}
						}
					})
				} else {
					ui.Column(c).Padding(16, 12).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "No files matching filter").FontSize(11).TextColor(tc.TextMuted)
						connectSSHBtn := ui.Row(c).Height(26).Radius(5).Padding(0, 10).
							Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
							AlignItems(ui.Center).Justify(ui.Center).Gap(6)
						connectSSHBtn.Children(func() {
							ui.Icon(c, icons.TablerServer).Width(12).Height(12).TextColor(tc.Accent)
							ui.Text(c, "Connect via SSH Remote").FontSize(10).FontWeight(500).TextColor(tc.Text)
						})
						if connectSSHBtn.Clicked() {
							a.OpenSSHModal()
						}
					})
				}
			} else {
				for _, rootNode := range treeNodes {
					renderNode(rootNode, 0)
				}
			}
		})
	})
}

// maxOpenTextBytes guards the explorer against loading huge text files into
// an editor buffer (10 MB matches the SearchManager's replace ceiling).
const maxOpenTextBytes = 10 << 20

// openExplorerNode opens a file from the explorer: database files inspect in
// the DB pane, binary/preview formats route to their viewers, and text files
// open in the editor, as forge-ade does.
func (a *AppUI) openExplorerNode(node *FileTreeNode) {
	a.SelectedFile = node.RelativePath
	ext := strings.ToLower(filepath.Ext(node.RelativePath))
	if ext == ".sqlite" || ext == ".sqlite3" || ext == ".db" || ext == ".db3" || ext == ".duckdb" {
		if a.Database != nil {
			a.Database.Inspect(node.FullPath)
			a.RightDrawerTab = RightTabDatabase
			a.ShowRightDrawer = true
		}
		return
	}
	a.openExplorerFileInEditor(node.FullPath, node.RelativePath)
	a.openEditorMixPane()
}

// openExplorerFileInEditor opens a file in the editor surface from the
// explorer, routing formats with dedicated viewers before any text loading:
// PDFs and decks go to their viewer panes, images to the image viewer (all
// three are ActivePath-driven and never load the bytes as text), and
// oversized text files are refused with a toast instead of stalling the
// buffer.
func (a *AppUI) openExplorerFileInEditor(fullPath, relPath string) {
	lower := strings.ToLower(relPath)
	em := a.Editor
	switch {
	case strings.HasSuffix(lower, ".pdf"):
		a.openPdfViewer(fullPath)
		em.EnsureViewerTab(fullPath)
		return
	case isDeckOrMotionFile(lower):
		if a.shouldShowHTMLPlayer(fullPath) {
			a.openDeckViewer(fullPath)
			em.EnsureViewerTab(fullPath)
			return
		}
	case isImageOrSVG(lower):
		em.EnsureViewerTab(fullPath)
		return
	}
	if !strings.HasPrefix(fullPath, "ssh://") {
		if err := validatePreviewableFile(fullPath); err != nil {
			a.queueToast(ui.Toast{
				Title:       "Cannot open file",
				Description: err.Error(),
				Type:        "error",
			})
			return
		}
	}
	if _, err := em.OpenFile(fullPath, relPath); err != nil {
		a.queueToast(ui.Toast{Title: "Open failed", Description: err.Error(), Type: "error"})
	}
}

// attachExplorerMenu gives an explorer row forge-ade's file context menu:
// new file/folder, open, rename, delete, clipboard paths, reveal, terminal.
func (a *AppUI) attachExplorerMenu(c *ui.Context, row ui.Element, node *FileTreeNode, tc theme.ThemeColors) {
	row.ContextMenu(func(m *ui.Menu) {
		if !node.IsDir {
			if m.Item("Open in Editor").Chosen() {
				a.openExplorerNode(node)
			}
			if m.Item("Open in Side Preview").Chosen() {
				a.openSidePreviewFile(c, node.RelativePath)
			}
			m.Separator()
		}
		if m.Item("New File...").Chosen() {
			a.ShowNewFileModal = true
			if node.IsDir {
				a.NewFileName = node.RelativePath + "/"
			} else {
				a.NewFileName = filepath.Dir(node.RelativePath) + "/"
				if a.NewFileName == "./" || a.NewFileName == "/." {
					a.NewFileName = ""
				}
			}
		}
		if m.Item("New Folder...").Chosen() {
			a.ShowNewFolderModal = true
			if node.IsDir {
				a.NewFolderName = node.RelativePath + "/"
			} else {
				a.NewFolderName = filepath.Dir(node.RelativePath) + "/"
				if a.NewFolderName == "./" || a.NewFolderName == "/." {
					a.NewFolderName = ""
				}
			}
		}
		m.Separator()
		if m.Item("Copy Path").Chosen() {
			mygo.Clipboard.WriteText(node.FullPath)
			c.AddToast(ui.Toast{Title: "Path Copied", Description: node.FullPath, Type: "success"})
		}
		if m.Item("Copy Relative Path").Chosen() {
			mygo.Clipboard.WriteText(node.RelativePath)
			c.AddToast(ui.Toast{Title: "Relative Path Copied", Description: node.RelativePath, Type: "success"})
		}
		expWs := a.activeExplorerWorkspace()
		if expWs != nil && !strings.HasPrefix(expWs.RootDir, "ssh://") {
			if m.Item("Reveal in Finder").Chosen() {
				mygo.Shell.ShowItemInFolder(node.FullPath)
			}
			if m.Item("Open in Terminal").Chosen() {
				dir := node.FullPath
				if !node.IsDir {
					dir = filepath.Dir(dir)
				}
				if a.Mode == ModeAgent {
					a.OpenDrawerPaneTerminalInDir(dir)
				} else {
					a.ShowBottomTerminal = true
					if ts := a.activeTerminal(); ts != nil {
						_ = ts.ResetShell(dir)
					}
				}
			}
			m.Separator()
		} else {
			if node.IsDir {
				if m.Item("Upload Files Here (SFTP)...").Chosen() {
					_, remPath, _, _ := parseSSHWorkspaceURI(node.FullPath)
					a.OpenRemoteFileUploader(remPath)
				}
			}
			if m.Item("Open Remote Terminal Here").Chosen() {
				a.openRemoteTerminalPath(node.FullPath)
			}
			m.Separator()
		}
		if m.Item("Rename...").Chosen() {
			a.ShowRenameFileModal = true
			a.RenameFileOldPath = node.RelativePath
			a.RenameFilePath = node.RelativePath
		}
		if m.Item("Delete").Danger().Chosen() {
			a.deleteExplorerNode(c, node)
		}
	})
}

// deleteExplorerNode deletes a file or folder (to the system trash locally,
// over SFTP remotely) and refreshes the workspace. Every open tab under the
// deleted path — the node itself and, for folders, all children — closes via
// the discard-confirmation contract.
func (a *AppUI) deleteExplorerNode(c *ui.Context, node *FileTreeNode) {
	ws := a.activeExplorerWorkspace()
	if ws == nil {
		return
	}
	rel := node.RelativePath
	for _, f := range ws.FilesUnder(rel) {
		if a.Editor.GetDoc(f.FullPath) != nil {
			a.Editor.RequestClose(f.FullPath)
		}
	}
	if a.Editor.GetDoc(node.FullPath) != nil {
		a.Editor.RequestClose(node.FullPath)
	}
	go func() {
		if err := ws.DeleteFile(rel); err != nil {
			a.queueToast(ui.Toast{Title: "Delete failed", Description: err.Error(), Type: "error"})
			if a.Window != nil {
				a.Window.Invalidate()
			}
			return
		}
		if a.Git != nil {
			a.Git.Refresh()
		}
		if a.Window != nil {
			a.Window.Invalidate()
		}
	}()
	c.AddToast(ui.Toast{Title: "Deleted", Description: rel, Type: "info"})
}

// renderRenameFileModal renders the file/folder rename dialog.
func (a *AppUI) renderRenameFileModal(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	a.modal(c, &a.ShowRenameFileModal, func() {
		ui.Column(c).Width(420).Radius(12).Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).Padding(16, 18).Gap(10).
			Shadow(0, 24, 64, -24, ui.RGBA(0, 0, 0, 0.45)).
			Children(func() {
				ui.Text(c, "Rename").FontSize(14).FontWeight(600)
				ui.Text(c, a.RenameFileOldPath).FontSize(11).TextColor(tc.TextMuted).SingleLine()
				in := ui.TextInput(c, &a.RenameFilePath).Grow(1).AutoFocus()
				save := func() {
					if a.RenameFilePath == "" || a.RenameFilePath == a.RenameFileOldPath {
						a.ShowRenameFileModal = false
						return
					}
					ws := a.activeExplorerWorkspace()
					if ws == nil {
						a.ShowRenameFileModal = false
						return
					}
					oldFull := ws.ResolveFullPath(a.RenameFileOldPath)
					oldDoc := a.Editor.GetDoc(oldFull)
					if err := ws.RenameFile(a.RenameFileOldPath, a.RenameFilePath); err != nil {
						c.AddToast(ui.Toast{Title: "Rename Failed", Description: err.Error(), Type: "error"})
						a.ShowRenameFileModal = false
						return
					}
					// Keep the editor tab following the file, as forge-ade does.
					if oldDoc != nil {
						newFull := ws.ResolveFullPath(a.RenameFilePath)
						a.Editor.RenameOpenTab(oldFull, newFull, a.RenameFilePath)
						a.SelectedFile = a.RenameFilePath
					}
					if a.Git != nil {
						go a.Git.Refresh()
					}
					a.ShowRenameFileModal = false
				}
				if in.Submitted() {
					save()
				}
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Box(c).Grow(1)
					if ui.Button(c, "Cancel").Clicked() {
						a.ShowRenameFileModal = false
					}
					if ui.PrimaryButton(c, "Rename").Clicked() {
						save()
					}
				})
			})
	})
}

// renderFilesPane is the right drawer's project explorer tab: browse the
// project, open files into the editor, and act on them via context menus,
// following forge-ade's SidebarFileExplorer interaction model.
func (a *AppUI) renderFilesPane(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	ws := a.activeExplorerWorkspace()
	if ws == nil {
		return
	}

	ui.Row(c).Height(40).Padding(0, 12).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Text(c, "Explorer").FontSize(12).FontWeight(600)
		if strings.HasPrefix(ws.RootDir, "ssh://") {
			Badge(c, tc, "SSH", tc.Accent)
		}
		ui.Box(c).Grow(1)
		if IconButton(c, tc, icons.TablerFilePlus, 12).Clicked() {
			a.ShowNewFileModal = true
			a.NewFileName = ""
		}
		if IconButton(c, tc, icons.TablerFolderPlus, 12).Clicked() {
			a.ShowNewFolderModal = true
			a.NewFolderName = ""
		}
		if IconButton(c, tc, icons.TablerRefresh, 12).Clicked() {
			if ws.IsRemote() {
				wsRef := ws
				go func() {
					wsRef.Refresh()
					a.runOnUI(func() {
						a.explorerTreeVersion = 0
						a.invalidateUI()
					})
				}()
			} else {
				ws.Refresh()
			}
			if a.Git != nil {
				go a.Git.Refresh()
			}
		}
		if IconButton(c, tc, icons.TablerChevronDown, 12).Clicked() {
			a.collapseAllExplorerFolders()
		}
	})

	// Workspace selector dropdown: switch between Active Workspaces and History
	// Workspaces independently of the running Agent's workspace.
	a.renderExplorerWorkspaceDropdown(c, tc, ws)

	// Dedicated Remote SSH Quick Actions bar (discoverable 1-click Terminal, Upload, Disconnect)
	if strings.HasPrefix(ws.RootDir, "ssh://") {
		a.renderRemoteExplorerActionBar(c, tc, ws)
	}

	// Search mode tabs in Explorer: Files & Folders | Content | Symbols
	ui.Row(c.Key("exp-search-modes")).Padding(4, 10, 2, 10).Gap(4).AlignItems(ui.Center).Children(func() {
		expMode := a.ExplorerSearchMode
		if expMode == "" {
			expMode = "files"
		}
		modeTab := func(id, lbl string) {
			active := expMode == id
			btn := ui.Row(c.Key("exp-mode-"+id)).Height(22).Radius(6).Padding(0, 8).AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
			if active {
				btn.Background(tc.Accent.Alpha(0.14)).BorderColor(tc.Accent.Alpha(0.45))
			} else {
				btn.Background(tc.Surface).BorderColor(tc.Border.Alpha(0.7))
			}
			btn.Children(func() {
				col := tc.TextMuted
				if active {
					col = tc.Accent
				}
				ui.Text(c, lbl).FontSize(10.5).FontWeight(600).TextColor(col)
			})
			if btn.Clicked() {
				a.ExplorerSearchMode = id
				if id != "files" {
					a.FileSearchMode = id
					if strings.TrimSpace(a.FileSearchQuery) == "" && strings.TrimSpace(ws.FilterQuery) != "" {
						a.FileSearchQuery = ws.FilterQuery
					}
					a.ContentHitsAt = ""
					a.SymbolSearchAt = ""
					if strings.TrimSpace(a.FileSearchQuery) != "" {
						a.runEditorSearch()
					}
				}
			}
		}
		modeTab("files", "Files")
		modeTab("content", "Content")
		modeTab("symbols", "Symbols")
	})

	expMode := a.ExplorerSearchMode
	if expMode == "" || expMode == "files" {
		// Filter files & folders in Explorer tree
		ui.Row(c).Padding(4, 10).Children(func() {
			ui.TextInput(c.Key("exp-filter-input"), &ws.FilterQuery).Placeholder("Filter files & folders...").Grow(1)
		})
		a.renderExplorerTree(c, tc)
	} else {
		// Content or Symbols search right inside Explorer pane
		ui.Row(c).Padding(4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
			ph := "Search content… (⏎)"
			if expMode == "symbols" {
				ph = "Search symbols… (⏎)"
			}
			in := ui.TextInput(c.Key("exp-search-input"), &a.FileSearchQuery).Placeholder(ph).Grow(1)
			if in.Changed() {
				a.FileSearchMode = expMode
				a.scheduleEditorSearch()
			}
			if in.Submitted() {
				a.FileSearchMode = expMode
				a.runEditorSearch()
			}
		})
		a.renderExplorerSearchResults(c, tc, expMode)
	}

	// Opened-files quick list, mirroring forge-ade's side file tabs
	if len(a.Editor.OpenTabPaths) > 0 {
		ui.Row(c).Height(32).Padding(0, 12).Gap(6).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Children(func() {
			ui.Text(c, "OPEN FILES").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted)
			ui.Box(c).Grow(1)
			ui.Text(c, fmt.Sprintf("%d", len(a.Editor.OpenTabPaths))).FontSize(10).TextColor(tc.TextMuted)
		})
		ui.Scroll(c).Height(minF(120, float32(len(a.Editor.OpenTabPaths))*26+8)).Children(func() {
			ui.Column(c).Padding(2, 8).Gap(1).Children(func() {
				for _, p := range a.Editor.OpenTabPaths {
					path := p
					doc := a.Editor.GetDoc(path)
					if doc == nil {
						continue
					}
					active := a.Editor.ActivePath == path
					row := ui.Row(c.Key("drawer-open-"+path)).Height(26).Radius(6).Padding(0, 8).Gap(6).AlignItems(ui.Center)
					closedThis := false
					row.Children(func() {
						icons.RenderFileIcon(c, doc.RelativePath, 12, tc.IconMuted)
						ui.Text(c, filepath.Base(doc.RelativePath)).FontSize(11).Grow(1).SingleLine()
						if doc.Editor.Buffer.Modified() {
							ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warning)
						}
						closeBtn := ui.Row(c).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
						closeBtn.Children(func() {
							ui.Icon(c, icons.TablerX).Width(10).Height(10).TextColor(tc.IconMuted)
						})
						if closeBtn.Hovered() {
							closeBtn.Background(tc.Text.Alpha(0.06))
						}
						if closeBtn.Clicked() {
							closedThis = true
							a.closeEditorTab(path)
						}
					})
					if active {
						row.Background(tc.Accent.Alpha(0.12))
					} else if row.Hovered() {
						row.Background(tc.Text.Alpha(0.04))
					}
					if !closedThis && row.Clicked() {
						a.Editor.ActivePath = path
						a.Editor.SyncActivePanePath(path)
						a.SelectedFile = doc.RelativePath
						a.EditorPaneOpen = true
					}
				}
			})
		})
	}
}

// sshWorkspaceCanonicalKey returns a deduplication key for workspace paths in
// dropdowns. For ssh:// URIs, it resolves the saved host+port+user+remotePath
// when available so duplicate ssh-<timestamp> profiles pointing to the exact
// same remote directory collapse into a single entry.
func (a *AppUI) sshWorkspaceCanonicalKey(p string) string {
	k := normalizeWorkspaceKey(p)
	if !strings.HasPrefix(k, "ssh://") {
		return k
	}
	connID, remPath, _, _ := parseSSHWorkspaceURI(k)
	if remPath != "/" {
		remPath = strings.TrimRight(remPath, "/")
	}
	for _, cfg := range a.SSHSavedConfigs {
		if cfg.ID == connID {
			return fmt.Sprintf("ssh-target://%s@%s:%d%s", cfg.User, strings.ToLower(cfg.Host), cfg.Port, remPath)
		}
	}
	return k
}

// renderRemoteExplorerActionBar renders a clear, discoverable action bar for
// remote SSH workspaces: Terminal, Upload (SFTP), and Disconnect.
func (a *AppUI) renderRemoteExplorerActionBar(c *ui.Context, tc theme.ThemeColors, ws *workspace.WorkspaceState) {
	if ws == nil || !strings.HasPrefix(ws.RootDir, "ssh://") {
		return
	}
	ui.Row(c.Key("remote-explorer-actions")).Padding(4, 10, 4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
		actionPill := func(key string, icon *ui.SVG, label string, accent bool, onClick func()) {
			btn := ui.Row(c.Key(key)).Height(24).Radius(6).Padding(0, 8).Gap(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
			if accent {
				btn.Background(tc.Accent.Alpha(0.12)).BorderColor(tc.Accent.Alpha(0.35))
			} else {
				btn.Background(tc.Surface).BorderColor(tc.Border)
			}
			if btn.Hovered() {
				if accent {
					btn.Background(tc.Accent.Alpha(0.2))
				} else {
					btn.Background(tc.ToolbarControlHover)
				}
			}
			btn.Children(func() {
				icCol := tc.IconMuted
				txtCol := tc.Text
				if accent {
					icCol = tc.Accent
					txtCol = tc.Accent
				}
				ui.Icon(c, icon).Width(12).Height(12).TextColor(icCol)
				ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(txtCol).SingleLine()
			})
			if btn.Clicked() && onClick != nil {
				onClick()
			}
		}

		actionPill("remote-act-terminal", icons.TablerTerminal, "Terminal", true, func() {
			a.openRemoteTerminalPath(ws.RootDir)
		})
		actionPill("remote-act-upload", icons.TablerUpload, "Upload", false, func() {
			_, remPath, _, _ := parseSSHWorkspaceURI(ws.RootDir)
			a.OpenRemoteFileUploader(remPath)
		})
		ui.Box(c).Grow(1)
		unplugBtn := IconButton(c, tc, icons.TablerUnplug, 13).Tooltip("Disconnect SSH")
		if unplugBtn.Clicked() {
			a.DisconnectSSH()
		}
	})
}

// renderExplorerWorkspaceDropdown renders the workspace selector at the top of
// the Right Sidebar Explorer, letting the user switch between Active Workspaces
// and History Workspaces independently of the running Agent's workspace.
func (a *AppUI) renderExplorerWorkspaceDropdown(c *ui.Context, tc theme.ThemeColors, ws *workspace.WorkspaceState) {
	current := ""
	if ws != nil {
		current = ws.RootDir
	}
	label := "No Workspace"
	if current != "" {
		label = resolveProjectName(current)
	}
	wsIcon := icons.TablerFolder
	if strings.HasPrefix(current, "ssh://") {
		wsIcon = icons.TablerServer
	}

	ui.Row(c).Padding(6, 10, 2, 10).Gap(4).AlignItems(ui.Center).Children(func() {
		drop := ui.Row(c.Key("explorer-ws-dropdown")).Height(28).Grow(1).Radius(6).Padding(0, 8).Gap(6).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		drop.Children(func() {
			ui.Icon(c, wsIcon).Width(13).Height(13).TextColor(tc.Accent)
			ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
			if a.ExplorerPinnedWorkspace && (a.Workspace == nil || !sameWorkspacePath(current, a.Workspace.RootDir)) {
				Badge(c, tc, "PINNED", tc.Accent)
			}
			ui.Icon(c, icons.TablerChevronDown).Width(11).Height(11).TextColor(tc.IconMuted)
		})
		if drop.Hovered() {
			drop.Background(tc.ToolbarControlHover)
		}
		drop.Menu(func(m *ui.Menu) {
			if a.ExplorerPinnedWorkspace {
				agentName := "Active Agent"
				if a.Workspace != nil && a.Workspace.RootDir != "" {
					agentName = resolveProjectName(a.Workspace.RootDir)
				}
				if m.Item("Follow Agent (" + agentName + ")").Chosen() {
					a.syncExplorerToAgentWorkspace()
				}
				m.Separator()
			}

			seen := make(map[string]bool)
			var activeList []string
			addActive := func(p string) {
				if p == "" || p == "/" {
					return
				}
				k := a.sshWorkspaceCanonicalKey(p)
				if seen[k] {
					return
				}
				seen[k] = true
				activeList = append(activeList, p)
			}
			if a.Workspace != nil {
				addActive(a.Workspace.RootDir)
			}
			for _, p := range a.OpenWorkspaces {
				addActive(p)
			}
			if a.Agent != nil {
				for _, s := range a.Agent.Sessions {
					if s != nil {
						addActive(s.WorkspacePath)
					}
				}
			}

			if len(activeList) > 0 {
				m.Item("Active Workspaces").Disabled(true)
				for _, p := range activeList {
					wsPath := p
					name := resolveProjectName(wsPath)
					if strings.HasPrefix(wsPath, "ssh://") {
						name = name + " [SSH]"
					}
					isCur := a.sshWorkspaceCanonicalKey(wsPath) == a.sshWorkspaceCanonicalKey(current)
					if m.Item(menuChecked(isCur, name)).Chosen() {
						pin := a.Workspace == nil || a.sshWorkspaceCanonicalKey(wsPath) != a.sshWorkspaceCanonicalKey(a.Workspace.RootDir)
						a.switchExplorerWorkspace(wsPath, pin)
					}
				}
			}

			var historyList []string
			for _, p := range a.RecentWorkspaces {
				if p == "" || p == "/" {
					continue
				}
				k := a.sshWorkspaceCanonicalKey(p)
				if seen[k] {
					continue
				}
				seen[k] = true
				historyList = append(historyList, p)
			}
			if len(historyList) > 0 {
				m.Separator()
				m.Item("History Workspaces").Disabled(true)
				for _, p := range historyList {
					wsPath := p
					name := resolveProjectName(wsPath)
					if strings.HasPrefix(wsPath, "ssh://") {
						name = name + " [SSH]"
					}
					isCur := a.sshWorkspaceCanonicalKey(wsPath) == a.sshWorkspaceCanonicalKey(current)
					if m.Item(menuChecked(isCur, name)).Chosen() {
						pin := a.Workspace == nil || a.sshWorkspaceCanonicalKey(wsPath) != a.sshWorkspaceCanonicalKey(a.Workspace.RootDir)
						a.switchExplorerWorkspace(wsPath, pin)
					}
				}
			}

			m.Separator()
			if m.Item("Open Folder…").Chosen() {
				a.openExplorerFolder()
			}
			if m.Item("Connect via SSH…").Chosen() {
				a.OpenSSHModal()
			}
		})
	})
}

func (a *AppUI) renderExplorerSearchResults(c *ui.Context, tc theme.ThemeColors, expMode string) {
	q := strings.TrimSpace(a.FileSearchQuery)
	if a.FileSearchBusy {
		ui.Row(c).Padding(6, 12).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c).Size(12, 12).Label("Searching...")
		})
	}
	if q == "" {
		ui.Column(c).Grow(1).Padding(16, 12).Gap(4).Children(func() {
			msg := "Type to search file contents across workspace."
			if expMode == "symbols" {
				msg = "Type to search symbols (functions, structs, classes)."
			}
			ui.Text(c, msg).FontSize(11).TextColor(tc.TextMuted)
		})
		return
	}

	ui.Scroll(c.Key("exp-search-scroll")).Grow(1).Children(func() {
		ui.Column(c).Padding(4, 8).Gap(2).Children(func() {
			if expMode == "symbols" {
				if len(a.SymbolSearchHits) == 0 && !a.FileSearchBusy {
					ui.Text(c, "No matching symbols").FontSize(11).TextColor(tc.TextMuted).Padding(6, 6)
					return
				}
				for i, sym := range a.SymbolSearchHits {
					s := sym
					row := ui.Row(c.Key(fmt.Sprintf("exp-sym-%d-%s-%d", i, s.Path, s.Line))).Height(26).Radius(6).
						Padding(0, 8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					row.Children(func() {
						ui.Icon(c, icons.TablerSymbol).Width(12).Height(12).TextColor(tc.Accent)
						ui.Text(c, truncRunes(s.Content, 36)).FontSize(11.5).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
						ui.Text(c, fmt.Sprintf("%s:%d", filepath.Base(s.Path), s.Line)).FontSize(10).TextColor(tc.TextMuted).SingleLine()
					})
					if row.Hovered() {
						row.Background(tc.Text.Alpha(0.05))
					}
					if row.Clicked() {
						a.openSearchResultChecked(s.Path, s.Line, a.FileSearchQuery)
					}
				}
				return
			}

			if len(a.ContentHits) == 0 && !a.FileSearchBusy {
				ui.Text(c, "No matches").FontSize(11).TextColor(tc.TextMuted).Padding(6, 6)
				return
			}
			grouped := map[string][]search.RankedResult{}
			var paths []string
			for _, h := range a.ContentHits {
				if _, ok := grouped[h.Path]; !ok {
					paths = append(paths, h.Path)
				}
				grouped[h.Path] = append(grouped[h.Path], h)
			}
			sort.Strings(paths)
			for _, p := range paths {
				p := p
				hits := grouped[p]
				ui.Row(c.Key("exp-ch-"+p)).Height(24).Radius(5).Padding(0, 6).Gap(6).AlignItems(ui.Center).Children(func() {
					icons.RenderFileIcon(c, p, 12, tc.IconMuted)
					ui.Text(c, filepath.Base(p)).FontSize(11).FontWeight(600).Grow(1).SingleLine()
					ui.Text(c, fmt.Sprintf("%d", len(hits))).FontSize(10).TextColor(tc.TextMuted)
				})
				for j, h := range hits {
					j, h := j, h
					row := ui.Row(c.Key(fmt.Sprintf("exp-c-%s-%d", p, j))).Height(22).Radius(4).
						Padding(0, 6, 0, 20).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					row.Children(func() {
						ui.Text(c, fmt.Sprintf("%d", h.Line)).FontSize(10).TextColor(tc.TextMuted)
						ui.Text(c, truncRunes(h.Content, 42)).FontSize(11).Grow(1).SingleLine()
					})
					if row.Hovered() {
						row.Background(tc.Text.Alpha(0.04))
					}
					if row.Clicked() {
						a.openSearchResultChecked(p, h.Line, a.FileSearchQuery)
					}
				}
			}
		})
	})
}
