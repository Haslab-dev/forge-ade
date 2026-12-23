package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	mygoeditor "github.com/egoist/mygo/ui/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/terminal"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderEditorMixPane renders the active Editor document inside the center
// Agent workspace pane (using the top header tab strip, no second tab bar,
// and relying on the main Agent bottom bar instead of a duplicate footer).
func (a *AppUI) renderEditorMixPane(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	bg := tc.Canvas
	if a.glassBlurActive() {
		bg = tc.Canvas.Alpha(0.92)
	}
	ui.Column(c).Grow(1).FillHeight().Clip().Background(bg).Children(func() {
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			a.renderEditorContent(c)
		})
		if a.isBottomTerminalVisible() {
			TopResizeHandle(c, &a.BottomTerminalHeight, 120, 600, 240)
			a.renderBottomTerminal(c)
		}
	})
}

// renderEditorSurface renders the Editor mode layout: ActivityBar + Sidebar, Editor Tabs & Buffers, Bottom Terminal, Right Drawer.
func (a *AppUI) renderEditorSurface(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	// 1. Single Unified Project Sidebar (no duplicate ActivityBar or cramped mini Git pane —
	// the full Git Client lives on the left rail Git button).
	if a.ShowLeftSidebar && !a.IsGitClientOpen {
		sidebarW := a.LeftSidebarWidth
		if sidebarW < 200 {
			sidebarW = theme.SidebarWidthV2
		}
		if sidebarW > 480 {
			sidebarW = 480
		}
		expRoot := ""
		if expWs := a.activeExplorerWorkspace(); expWs != nil {
			expRoot = expWs.RootDir
		}
		edProjName := resolveProjectName(expRoot)
		sbOuter := ui.Box(c).Width(sidebarW).Shrink(0).FillHeight()
		if a.glassBlurActive() {
			sbOuter.Material(glass.Blur{Radius: 18})
		}
		sbOuter.Children(func() {
			ui.Column(c).Fill().Background(tc.PaneSubtle).BorderWidth(0, 1, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
				// Top cap aligned with macOS traffic lights + independent Editor/Git project selector.
				bar := c.TitleBar()
				topPadLeft := float32(36)
				if bar.Left > 0 {
					topPadLeft = max(bar.Left-NavRailWidth+16, 36)
				} else if runtime.GOOS == "darwin" {
					topPadLeft = 36
				}
				ui.Row(c.Key("v2-ed-sb-topcap")).Height(WorkspaceTopBarHeight).Padding(0, 8, 0, topPadLeft).Gap(6).
					AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).DragWindow().Children(func() {
					projBtn := ui.Row(c.Key("v2-ed-proj-sel")).Height(24).Padding(0, 7).Gap(5).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Grow(1).MinWidth(0).
						Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderSubtle).
						Tooltip("Switch Editor & Git project independently")
					if projBtn.Hovered() {
						projBtn.Background(tc.Hover).BorderColor(tc.Border)
					}
					projBtn.Children(func() {
						ui.Icon(c, icons.TablerFolder).Width(12).Height(12).TextColor(tc.Accent).Shrink(0)
						ui.Text(c, edProjName).FontSize(11.5).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
						ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.TextMuted).Shrink(0)
					})
					if projBtn.Clicked() {
						a.openEditorProjectSwitcher()
					}
					colBtn := ui.Box(c.Key("v2-ed-sb-collapse")).Size(24, 24).Radius(6).Shrink(0).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Toggle Sidebar (⌘B)")
					if colBtn.Hovered() {
						colBtn.Background(tc.Hover)
					}
					colBtn.Children(func() {
						ui.Icon(c, icons.TablerPanelLeft).Width(13).Height(13).TextColor(tc.TextMuted)
					})
					if colBtn.Clicked() {
						a.ShowLeftSidebar = false
					}
				})

				// Clean 3-tab sidebar header: Files | Symbols | Search (redundant mini Git removed)
				ui.Row(c.Key("v2-ed-sb-tabs")).Height(32).Padding(0, 10).Gap(14).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
					sbTab := func(key, label string, active bool, onClick func()) {
						btn := ui.Row(c.Key("v2-edtab-" + key)).Height(32).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if active {
							btn.BorderWidth(0, 0, 2, 0).BorderColor(tc.Running)
						}
						fg := tc.TextMuted
						if active {
							fg = tc.Text
						}
						btn.Children(func() {
							ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
						})
						if btn.Clicked() {
							onClick()
						}
					}
					sbTab("files", "Files", a.EditorActivity == ActivityExplorer || a.EditorActivity == ActivityGit, func() {
						a.EditorActivity = ActivityExplorer
						a.EditorSidebarTab = "files"
					})
					sbTab("symbols", "Symbols", a.EditorActivity == ActivitySearch && a.FileSearchMode == "symbols", func() {
						a.EditorActivity = ActivitySearch
						a.FileSearchMode = "symbols"
						a.EditorSidebarTab = "symbols"
					})
					sbTab("search", "Search", a.EditorActivity == ActivitySearch && a.FileSearchMode != "symbols", func() {
						a.EditorActivity = ActivitySearch
						a.FileSearchMode = "content"
						a.EditorSidebarTab = "search"
					})
				})

				switch a.EditorActivity {
				case ActivitySearch:
					a.renderFileSearch(c)
				case ActivityDatabase:
					a.renderDatabasePane(c)
				default:
					a.renderFileTree(c)
				}
			})
		})
		RightResizeHandle(c, &a.LeftSidebarWidth, 200, 480, theme.SidebarWidthV2)
	}

	// 2. Center Column: Editor Tabs + Virtualized Code Buffer / Diff +
	// Collapsible Bottom Terminal. The wrapping Box clips so non-wrapping
	// rows inside cannot freeze the column's minimum width and push the
	// right drawer off-screen (same flex-shrink protection as agent mode).
	ui.Box(c).Grow(1).FillHeight().Clip().Children(func() {
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			if a.IsGitClientOpen {
				a.renderGitClientSurface(c)
			} else {
				ui.Column(c).Grow(1).FillHeight().Children(func() {
					a.renderEditorView(c)
				})
			}

			if a.ShowBottomTerminal {
				TopResizeHandle(c, &a.BottomTerminalHeight, 120, 600, 240)
				a.renderBottomTerminal(c)
			}
		})
	})

	// 3. Collapsible Right Drawer with interactive drag resize handle
	if a.ShowRightDrawer {
		maxRight := float32(750)
		if winW, _ := c.Size(); winW > 0 && winW*0.6 < maxRight {
			maxRight = winW * 0.6
		}
		LeftResizeHandle(c, &a.RightDrawerWidth, 280, maxRight, RightDrawerDefault)
		a.renderRightDrawer(c)
	}
}

// renderEditorTabBar renders open tabs and buffer utility buttons.
func (a *AppUI) renderEditorTabBar(c *ui.Context) {
	em := a.Editor
	if em == nil {
		return
	}
	tc := a.ThemeMgr.Colors()

	// Clean VSCode-style flush tab bar (bottom hairline, vertical dividers, active tab blends into canvas).
	leftPad := float32(6)
	if !a.ShowLeftSidebar || a.IsGitClientOpen {
		bar := c.TitleBar()
		if bar.Left > 0 {
			leftPad = max(bar.Left-NavRailWidth+16, 36)
		} else if runtime.GOOS == "darwin" {
			leftPad = 36
		}
	}
	ui.Row(c).Height(EditorTabBarHeight).Padding(0, 6, 0, leftPad).AlignItems(ui.Center).
		Background(tc.Sidebar).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Box(c).Grow(1).Clip().Children(func() {
			ui.ScrollHorizontal(c).FillWidth().Scrollbars(false).Children(func() {
				ui.Row(c).Height(EditorTabBarHeight).AlignItems(ui.Center).Children(func() {
					for _, tabPath := range em.OpenTabs() {
						path := tabPath
						isTerm := strings.HasPrefix(path, "terminal://")
						var doc *editor.OpenDocument
						relPath := path
						if !isTerm {
							doc = em.GetDoc(path)
							if doc != nil {
								relPath = doc.RelativePath
							} else if a.Workspace != nil && a.Workspace.RootDir != "" {
								if r, err := filepath.Rel(a.Workspace.RootDir, path); err == nil && !strings.HasPrefix(r, "..") {
									relPath = r
								}
							}
						}

						isActive := (path == em.ActivePath)
						isModified := false
						if doc != nil && doc.Editor != nil && doc.Editor.Buffer != nil {
							isModified = doc.Editor.Buffer.Modified()
						}
						baseName := ""
						if isTerm {
							baseName = strings.TrimPrefix(path, "terminal://")
							if baseName == "" {
								baseName = "Terminal"
							}
						} else {
							baseName = filepath.Base(relPath)
						}
						isPinned := em.IsPinned(path)
						isReadOnly := em.IsReadOnly(path)
						closedThisTab := false

						tab := ui.Row(c.Key("tab-"+path)).Height(EditorTabBarHeight).Padding(0, 11).Gap(6).
							AlignItems(ui.Center).Shrink(0).BorderWidth(0, 1, 0, 0).BorderColor(tc.Border).Cursor(ui.CursorPointer)
						tabHovered := tab.Hovered()
						tab.Children(func() {
							if isActive {
								ui.Box(c).Absolute().Left(0).Right(0).Top(0).Height(2).Background(tc.Text)
							}
							if isTerm {
								ui.Icon(c, icons.TablerTerminal).Width(13).Height(13).TextColor(tc.IconMuted)
							} else {
								icons.RenderFileIcon(c, relPath, 13, tc.IconMuted)
							}
							if isPinned {
								ui.Icon(c, icons.TablerPinFilled).Width(9).Height(9).TextColor(tc.Text)
							}
							label := ui.Text(c, baseName).FontSize(12).SingleLine()
							if isActive {
								label.FontWeight(500).TextColor(tc.Text)
							} else {
								label.TextColor(tc.TextMuted)
							}
							if isReadOnly {
								// Read-only tabs render an italic title.
								label.Italic().TextColor(tc.TextMuted)
							}
							closeBtn := ui.Row(c.Key("tab-close-"+path)).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
							closeBtn.Children(func() {
								if isModified && !tabHovered {
									ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warning)
								} else if isActive || tabHovered {
									ui.Icon(c, icons.TablerX).Width(10).Height(10).TextColor(tc.IconMuted)
								}
							})
							if closeBtn.Hovered() {
								closeBtn.Background(tc.Text.Alpha(0.1))
							}
							if closeBtn.Clicked() {
								closedThisTab = true
								a.closeEditorTab(path)
							}
						})
						if isActive {
							tab.Background(tc.Canvas)
						} else if tabHovered {
							tab.Background(tc.Text.Alpha(0.04))
						}
						if !closedThisTab && tab.Clicked() {
							em.ActivePath = path
							em.SyncActivePanePath(path)
						}
						// Drag-to-reorder: while dragging horizontally, shift the tab in
						// the strip, as the webview's onMoveTab does.
						if dx, _, dragging := tab.Dragged(); dragging && dx != 0 {
							idx := em.TabIndex(path)
							if idx >= 0 {
								if dx > 24 && idx < len(em.OpenTabPaths)-1 {
									em.MoveTab(idx, idx+1)
								} else if dx < -24 && idx > 0 {
									em.MoveTab(idx, idx-1)
								}
							}
						}

						// Zed-style tab context menu, as forge-ade's tab bar has.
						tab.ContextMenu(func(m *ui.Menu) {
							if isTerm {
								if m.Item("Add Snippet...").Chosen() {
									sessID := ""
									if a.Terminal != nil {
										sessID = a.Terminal.ActiveSessionID
									}
									clipText := mygo.Clipboard.ReadText()
									a.OpenAddSnippetModal(sessID, clipText)
								}
								if m.Item("Terminal Snippets...").Shortcut(ui.Alt, ui.KeyS).Chosen() {
									sessID := ""
									if a.Terminal != nil {
										sessID = a.Terminal.ActiveSessionID
									}
									a.OpenTerminalSnippetsModal(sessID, "", "")
								}
								m.Separator()
								if m.Item("New Terminal Tab in Editor").Chosen() {
									a.openEditorTerminalTab("")
								}
								if a.Terminal != nil {
									if m.Item("Clear Terminal").Chosen() {
										a.Terminal.SendInput("\x0c")
									}
									if m.Item("Restart Shell").Chosen() {
										_ = a.Terminal.Restart()
									}
								}
								m.Separator()
								if len(em.Panes) > 1 {
									if m.Item("Move to Right Pane").Chosen() {
										em.MoveTabToPane(path, 1)
									}
									if m.Item("Move to Left Pane").Chosen() {
										em.MoveTabToPane(path, 0)
									}
								} else {
									if m.Item("Split Editor Right").Chosen() {
										em.SplitRight()
									}
								}
								m.Separator()
								if m.Item("Close Tab").Shortcut(ui.Ctrl, ui.KeyW).Chosen() {
									a.closeEditorTab(path)
								}
								if m.Item("Close Others").Chosen() {
									a.closeEditorTerminalTabsExcept(path)
									em.RequestCloseOthers(path)
								}
								if m.Item("Close All").Chosen() {
									a.closeEditorTerminalTabsExcept("")
									em.RequestCloseAll()
								}
								return
							}

							pinLabel := "Pin Tab"
							if isPinned {
								pinLabel = "Unpin Tab"
							}
							if m.Item(pinLabel).Chosen() {
								em.TogglePin(path)
							}
							roLabel := "Set Read-Only"
							if isReadOnly {
								roLabel = "Set Editable"
							}
							if m.Item(roLabel).Chosen() {
								em.ToggleReadOnly(path)
							}
							m.Separator()
							if m.Item("Close").Shortcut(ui.Ctrl, ui.KeyW).Chosen() {
								a.closeEditorTab(path)
							}
							if m.Item("Close Others").Chosen() {
								a.closeEditorTerminalTabsExcept(path)
								em.RequestCloseOthers(path)
							}
							if m.Item("Close to the Left").Chosen() {
								a.closeEditorTerminalTabsInRange(0, em.TabIndex(path))
								em.RequestCloseLeft(path)
							}
							if m.Item("Close to the Right").Chosen() {
								a.closeEditorTerminalTabsInRange(em.TabIndex(path)+1, len(em.OpenTabs()))
								em.RequestCloseRight(path)
							}
							if m.Item("Close All").Chosen() {
								a.closeEditorTerminalTabsExcept("")
								em.RequestCloseAll()
							}
							m.Separator()
							if len(em.Panes) > 1 {
								for pi := range em.Panes {
									pi := pi
									if m.Item(fmt.Sprintf("Move to Pane %d", pi+1)).Chosen() {
										em.MoveTabToPane(path, pi)
									}
								}
							} else {
								if m.Item("Split Editor Right").Chosen() {
									em.SplitRight()
								}
							}
							m.Separator()
							if m.Item("New Terminal Tab in Editor").Chosen() {
								a.openEditorTerminalTab("")
							}
							if m.Item("Add Snippet...").Chosen() {
								sessID := ""
								if a.Terminal != nil {
									sessID = a.Terminal.ActiveSessionID
								}
								clipText := mygo.Clipboard.ReadText()
								a.OpenAddSnippetModal(sessID, clipText)
							}
							if m.Item("Terminal Snippets...").Shortcut(ui.Alt, ui.KeyS).Chosen() {
								sessID := ""
								if a.Terminal != nil {
									sessID = a.Terminal.ActiveSessionID
								}
								a.OpenTerminalSnippetsModal(sessID, "", "")
							}
							m.Separator()
							if m.Item("Copy Path").Chosen() {
								mygo.Clipboard.WriteText(path)
							}
							if m.Item("Copy Relative Path").Chosen() {
								mygo.Clipboard.WriteText(relPath)
							}
							if !strings.HasPrefix(path, "ssh://") {
								if m.Item("Reveal in Finder").Chosen() {
									mygo.Shell.ShowItemInFolder(path)
								}
							}
						})
					}

					if len(em.OpenTabPaths) == 0 {
						ui.Text(c, "No open files").FontSize(12).TextColor(tc.TextMuted)
					}
				})
			})
		})

		iconActionBtn := func(key string, icon *ui.SVG, tip string, active bool, onPick func()) {
			btn := ui.Row(c.Key("ed-act-"+key)).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
				Cursor(ui.CursorPointer).Shrink(0)
			if tip != "" {
				btn.Tooltip(tip)
			}
			btn.Children(func() {
				ic := ui.Icon(c, icon).Width(13).Height(13).TextColor(tc.IconMuted)
				if active {
					ic.TextColor(tc.Accent)
				}
			})
			if active {
				btn.Background(tc.Accent.Alpha(0.14))
			} else if btn.Hovered() {
				btn.Background(tc.ToolbarControlHover)
			}
			if btn.Clicked() {
				onPick()
			}
		}

		ui.Row(c).Gap(3).AlignItems(ui.Center).Shrink(0).Padding(0, 0, 0, 6).Children(func() {
			iconActionBtn("save", icons.TablerDeviceFloppy, "Save File (⌘S)", false, func() {
				a.saveActiveEditorFile(c)
			})
			splitTip := "Split Editor Right"
			if len(em.Panes) > 1 {
				splitTip = "Single Pane"
			}
			iconActionBtn("split", icons.TablerColumns, splitTip, len(em.Panes) > 1, func() {
				if len(em.Panes) > 1 {
					em.Panes = nil
					em.PaneWeights = nil
					em.IsSplit = false
				} else {
					em.SplitRight()
				}
			})

			moreBtn := ui.Row(c.Key("ed-act-more")).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
				Cursor(ui.CursorPointer).Shrink(0).Tooltip("Editor Actions")
			moreBtn.Children(func() {
				ui.Icon(c, icons.TablerDots).Width(13).Height(13).TextColor(tc.IconMuted)
			})
			if moreBtn.Hovered() {
				moreBtn.Background(tc.ToolbarControlHover)
			}
			moreBtn.Menu(func(m *ui.Menu) {
				if m.Item("New Shell Tab").Chosen() {
					a.openEditorTerminalTab("")
				}
				diffLabel := "Toggle Diff View"
				if em.IsDiffView {
					diffLabel = "Exit Diff View"
				}
				if m.Item(diffLabel).Chosen() {
					em.IsDiffView = !em.IsDiffView
				}
				wrapLabel := "Enable Soft Wrap"
				if em.SoftWrap {
					wrapLabel = "Disable Soft Wrap"
				}
				if m.Item(wrapLabel).Chosen() {
					em.SoftWrap = !em.SoftWrap
				}
				if m.Item("Format Document").Shortcut(ui.Alt|ui.Shift, ui.KeyF).Chosen() {
					a.formatActiveDocument(c)
				}
			})

			ui.Box(c).Width(1).Height(14).Background(tc.Border.Alpha(0.7)).Margin(0, 3)

			// Compact AI Inline Edit pill
			aiActive := a.InlineAI != nil && a.InlineAI.Open
			aiBtn := ui.Row(c.Key("ed-act-ai")).Height(24).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Shrink(0).Tooltip("Inline AI Edit (⌘I)")
			if aiActive {
				aiBtn.Background(tc.Accent.Alpha(0.18)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
			} else {
				aiBtn.Background(tc.Accent.Alpha(0.10))
			}
			aiBtn.Children(func() {
				ui.Icon(c, icons.TablerSparkles).Width(12).Height(12).TextColor(tc.Accent)
				ui.Text(c, "AI Edit").FontSize(11).FontWeight(600).TextColor(tc.Accent)
			})
			if !aiActive && aiBtn.Hovered() {
				aiBtn.Background(tc.Accent.Alpha(0.18))
			}
			if aiBtn.Clicked() {
				a.openInlineAI()
			}

			// Mix-pane controls only apply inside Agent Mode; hide dead buttons in standalone Editor Mode.
			if a.Mode != ModeEditor {
				ui.Box(c).Width(1).Height(14).Background(tc.Border.Alpha(0.7)).Margin(0, 3)
				focusTip := "Editor Only (Collapse Chat)"
				if a.AgentChatCollapsed {
					focusTip = "Show Agent Chat Split"
				}
				iconActionBtn("editor-focus", icons.TablerSquare, focusTip, a.AgentChatCollapsed, func() {
					a.AgentChatCollapsed = !a.AgentChatCollapsed
				})
				iconActionBtn("editor-close", icons.TablerX, "Close Editor Pane", false, func() {
					a.EditorPaneOpen = false
					a.AgentChatCollapsed = false
				})
			}
		})
	})
}

// renderEditorView renders the tab bar, editor buffer(s) (split or single), or diff view.
func (a *AppUI) renderEditorView(c *ui.Context) {
	em := a.Editor
	if em == nil {
		return
	}
	tc := a.ThemeMgr.Colors()

	ui.Column(c).Fill().Children(func() {
		// Remote SSH disconnect banner right above the editor so users never edit
		// blindly on a dropped connection.
		expWs := a.activeExplorerWorkspace()
		if expWs != nil && strings.HasPrefix(expWs.RootDir, "ssh://") {
			connID, _, displayHost, _ := parseSSHWorkspaceURI(expWs.RootDir)
			if a.Engine != nil && !a.Engine.IsSSHConnected(connID) {
				ui.Row(c.Key("ed-ssh-disc-banner")).Height(34).Padding(0, 12).Gap(8).AlignItems(ui.Center).
					Background(tc.Warning.Alpha(0.12)).BorderWidth(0, 0, 1, 0).BorderColor(tc.Warning.Alpha(0.35)).Children(func() {
					ui.Icon(c, icons.TablerAlertTriangle).Width(14).Height(14).TextColor(tc.Warning)
					ui.Text(c, fmt.Sprintf("SSH connection to %s dropped — reconnect to load or save remote files.", displayHost)).
						FontSize(11.5).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
					reconBtn := ui.Row(c.Key("ed-ssh-banner-recon")).Height(22).Radius(5).Padding(0, 10).Gap(4).AlignItems(ui.Center).
						Background(tc.Warning.Alpha(0.2)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.45)).Cursor(ui.CursorPointer)
					reconBtn.Children(func() {
						ui.Icon(c, icons.TablerRefresh).Width(11).Height(11).TextColor(tc.Warning)
						ui.Text(c, "Reconnect").FontSize(11).FontWeight(600).TextColor(tc.Warning)
					})
					if reconBtn.Hovered() {
						reconBtn.Background(tc.Warning.Alpha(0.3))
					}
					if reconBtn.Clicked() {
						a.ReconnectSSH()
					}
				})
			}
		}
		a.renderEditorTabBar(c)
		a.renderEditorContent(c)
	})
}

// renderEditorContent renders diff, PDF, deck, terminal tab, multi-pane or single editor buffer.
func (a *AppUI) renderEditorContent(c *ui.Context) {
	em := a.Editor
	if em == nil {
		return
	}
	tc := a.ThemeMgr.Colors()

	// Multi-pane layout: N weighted panes with draggable dividers.
	// Checked before single-pane viewers so splitting keeps all panes intact.
	em.EnsurePanes()
	if panes := em.PaneDocs(); len(panes) > 1 {
		winW, _ := c.Size()
		resizeScale := maxF(360, winW)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			for i, panePath := range panes {
				panePath, paneIdx := panePath, i
				if i > 0 {
					handle := ui.Box(c.Key(fmt.Sprintf("pane-handle-%d", i))).Width(4).FillHeight().Cursor(ui.CursorResizeEW)
					dx, _, held := handle.Dragged()
					if handle.DoubleClicked() {
						eq := 1.0 / float32(len(panes))
						for k := range panes {
							em.SetPaneWeight(k, eq)
						}
					} else if held && dx != 0 {
						delta := dx / resizeScale
						em.SetPaneWeight(paneIdx-1, em.PaneWeight(paneIdx-1)+delta)
						em.SetPaneWeight(paneIdx, em.PaneWeight(paneIdx)-delta)
					}
					if held || handle.Hovered() {
						handle.Background(tc.Accent)
					} else {
						handle.Background(tc.Border)
					}
				}
				isActivePane := paneIdx == em.ActivePane
				paneCol := ui.Column(c.Key(fmt.Sprintf("pane-col-%d", paneIdx))).Grow(em.PaneWeight(paneIdx)).FillHeight().Clip()
				paneCol.Children(func() {
					paneDoc := em.GetDoc(panePath)
					paneLabel := filepath.Base(panePath)
					if paneDoc != nil {
						paneLabel = paneDoc.RelativePath
					} else if strings.HasPrefix(panePath, "terminal://") {
						paneLabel = "Terminal"
					}
					closedPane := false
					hdrBg := tc.Surface
					if isActivePane {
						hdrBg = tc.Canvas
					}
					paneHdr := ui.Row(c.Key(fmt.Sprintf("pane-hdr-%d", paneIdx))).Height(28).Padding(0, 10).Gap(6).AlignItems(ui.Center).
						Background(hdrBg).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Cursor(ui.CursorPointer)
					paneHdr.Children(func() {
						if isActivePane {
							ui.Box(c).Size(6, 6).Radius(3).Background(tc.Accent)
						}
						txt := ui.Text(c, paneLabel).FontSize(11.5).Grow(1).SingleLine()
						if isActivePane {
							txt.FontWeight(600).TextColor(tc.Text)
						} else {
							txt.FontWeight(400).TextColor(tc.TextMuted)
						}
						if IconButton(c, tc, icons.TablerX, 11).Tooltip("Close Pane").Clicked() {
							closedPane = true
							em.ClosePane(paneIdx)
						}
					})
					if !closedPane && paneHdr.Clicked() {
						em.ActivePane = paneIdx
						em.ActivePath = panePath
					}
					if strings.HasPrefix(panePath, "terminal://") {
						a.renderEditorMainTerminal(c, tc, panePath)
						return
					}
					if paneDoc == nil {
						switch {
						case strings.HasSuffix(strings.ToLower(panePath), ".pdf"):
							a.renderPdfViewerPane(c, tc, panePath, filepath.Base(panePath))
							return
						case isDeckOrMotionFile(panePath) && a.shouldShowHTMLPlayer(panePath):
							a.renderDeckPane(c)
							return
						case isImageOrSVG(panePath) && a.SVGViewMode[panePath] != "code":
							a.renderImageViewer(c, tc, panePath, filepath.Base(panePath), nil, false)
							return
						}
						ui.Column(c).Grow(1).Center().Children(func() {
							ui.Text(c, "No file").FontSize(12).TextColor(tc.TextMuted)
						})
						return
					}
					paneDoc.Editor.SoftWrap = em.SoftWrap
					em.ApplyTheme(paneDoc.Editor)

					switch {
					case strings.HasSuffix(strings.ToLower(panePath), ".pdf"):
						a.renderPdfViewerPane(c, tc, paneDoc.FullPath, filepath.Base(panePath))
					case isDeckOrMotionFile(panePath) && a.shouldShowHTMLPlayer(panePath):
						a.renderDeckPane(c)
					case isImageOrSVG(paneDoc.RelativePath) && a.SVGViewMode[paneDoc.FullPath] != "code":
						a.renderImageViewer(c, tc, paneDoc.FullPath, paneDoc.RelativePath, paneDoc, false)
					case isActivePane && em.IsDiffView:
						a.renderEditorDiff(c)
					default:
						em.NotifyBufferChange(paneDoc)
						a.renderBreadcrumbs(c, paneDoc)
						ui.Row(c).Grow(1).FillWidth().Children(func() {
							ui.Column(c).Grow(1).FillHeight().Children(func() {
								edView := mygoeditor.View(c, paneDoc.Editor).Grow(1).FillWidth()
								if isActivePane && !a.hasEditorOverlayOpen() {
									edView.AutoFocus()
								}
								a.attachEditorContextMenu(c, edView, paneDoc)
								if isActivePane {
									a.renderInlineAiBar(c, tc)
								}
							})
							a.renderMinimap(c, tc, paneDoc)
						})
					}
				})
				if !isActivePane && paneCol.Clicked() {
					em.ActivePane = paneIdx
					em.ActivePath = panePath
				}
			}
		})
		return
	}

	if strings.HasPrefix(em.ActivePath, "terminal://") {
		a.renderEditorMainTerminal(c, tc, em.ActivePath)
		return
	}

	if em.ActivePath != "" && strings.HasSuffix(strings.ToLower(em.ActivePath), ".pdf") {
		full := em.ActivePath
		if ws := a.activeExplorerWorkspace(); ws != nil && !filepath.IsAbs(full) {
			full = ws.ResolveFullPath(full)
		}
		a.renderPdfViewerPane(c, tc, full, filepath.Base(em.ActivePath))
		return
	}

	if em.ActivePath != "" && a.shouldShowHTMLPlayer(em.ActivePath) {
		a.renderDeckPane(c)
		return
	}

	if em.ActivePath != "" && isImageOrSVG(em.ActivePath) {
		full := em.ActivePath
		ws := a.activeExplorerWorkspace()
		if ws != nil && !filepath.IsAbs(full) {
			full = ws.ResolveFullPath(full)
		}
		doc := em.GetDoc(full)
		rel := em.ActivePath
		if ws != nil {
			if r, err := filepath.Rel(ws.RootDir, full); err == nil && !strings.HasPrefix(r, "..") {
				rel = r
			}
		}
		if a.SVGViewMode[full] != "code" {
			a.renderImageViewer(c, tc, full, rel, doc, false)
			return
		}
	}

	if em.IsDiffView {
		a.renderEditorDiff(c)
		return
	}

	a.renderEditorSingle(c)
}

func (a *AppUI) renderEditorSingle(c *ui.Context) {
	em := a.Editor
	if em == nil {
		return
	}
	tc := a.ThemeMgr.Colors()
	if strings.HasPrefix(em.ActivePath, "terminal://") {
		a.renderEditorMainTerminal(c, tc, em.ActivePath)
		return
	}
	doc := em.ActiveDoc()
	if doc == nil {
		renderEditorEmptyCard := func(maxW float32, body func()) {
			ui.Column(c).Grow(1).Fill().Center().Padding(24).Children(func() {
				outer := ui.Box(c).Radius(16).MaxWidth(maxW).Clip()
				if a.glassBlurActive() {
					outer.Material(glass.Blur{Radius: 20})
				}
				outer.Children(func() {
					ui.Column(c).Padding(26, 30).Radius(16).Center().Gap(12).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(body)
				})
			})
		}

		// No workspace opened: welcome pane with Open Folder + the recent
		// folders history (forge-ade's closeWorkspace flow, VS Code style).
		expWs := a.activeExplorerWorkspace()
		if expWs == nil || expWs.RootDir == "" {
			renderEditorEmptyCard(500, func() {
				ui.Icon(c, icons.ForgeSparkSVG).Width(48).Height(48).TextColor(tc.Text)
				ui.Text(c, "Welcome to ForgeADE").FontSize(19).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, "Open a folder to start working, or pick one from your history.").FontSize(13).TextColor(tc.TextMuted)

				openBtn := ui.Row(c).Height(34).Radius(8).Padding(0, 16).Gap(7).AlignItems(ui.Center).Justify(ui.Center).
					Background(tc.Accent).Margin(4, 0, 0, 0).Cursor(ui.CursorPointer)
				openBtn.Children(func() {
					ui.Icon(c, icons.TablerFolder).Width(15).Height(15).TextColor(tc.AccentForeground)
					ui.Text(c, "Open Folder…").FontSize(13).FontWeight(600).TextColor(tc.AccentForeground)
				})
				if openBtn.Clicked() {
					a.openExplorerFolder()
				}

				if len(a.RecentWorkspaces) > 0 {
					ui.Text(c, "RECENT FOLDERS").FontSize(10).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted).Margin(8, 0, 0, 0)
					ui.Scroll(c.Key("ed-recent-ws-scroll")).MaxHeight(260).Width(430).Children(func() {
						ui.Column(c).FillWidth().Gap(2).Children(func() {
							for _, ws := range a.RecentWorkspaces {
								thisPath := ws
								row := ui.Row(c.Key("recent-ws-"+thisPath)).Height(30).Radius(6).Padding(0, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								row.Children(func() {
									ui.Icon(c, icons.TablerFolder).Width(14).Height(14).TextColor(tc.IconMuted)
									ui.Text(c, filepath.Base(thisPath)).FontSize(12).FontWeight(500).TextColor(tc.Text)
									ui.Text(c, thisPath).FontSize(11).TextColor(tc.TextMuted).Grow(1).SingleLine()
								})
								if row.Hovered() {
									row.Background(tc.ToolbarControlHover)
								}
								if row.Clicked() {
									if a.Mode == ModeEditor {
										a.EditorWorkspacePath = thisPath
									}
									pin := a.Workspace == nil || !sameWorkspacePath(thisPath, a.Workspace.RootDir)
									a.switchExplorerWorkspace(thisPath, pin)
								}
							}
						})
					})
				}

				ui.Row(c).Gap(6).AlignItems(ui.Center).Margin(6, 0, 0, 0).Children(func() {
					sshBtn := ui.Row(c).Height(28).Radius(6).Padding(0, 12).Gap(5).AlignItems(ui.Center).
						Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
					sshBtn.Children(func() {
						ui.Icon(c, icons.TablerServer).Width(12).Height(12).TextColor(tc.Accent)
						ui.Text(c, "Connect via SSH").FontSize(11.5).FontWeight(500).TextColor(tc.Text)
					})
					if sshBtn.Hovered() {
						sshBtn.Background(tc.ToolbarControlHover)
					}
					if sshBtn.Clicked() {
						a.OpenSSHModal()
					}
				})
			})
			return
		}
		if strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
			_, remotePath, displayHost, _ := parseSSHWorkspaceURI(a.Workspace.RootDir)
			renderEditorEmptyCard(520, func() {
				ui.Row(c).Size(48, 48).Radius(12).Background(tc.Accent.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerServer).Width(24).Height(24).TextColor(tc.Accent)
				})
				ui.Text(c, fmt.Sprintf("Connected to %s", displayHost)).FontSize(15).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, remotePath).FontSize(12).TextColor(tc.TextMuted)
				ui.Row(c).Gap(8).Padding(6, 0).Children(func() {
					termBtn := ui.Row(c.Key("ed-ssh-term")).Height(30).Radius(6).Padding(0, 12).
						Background(tc.Accent).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
					termBtn.Children(func() {
						ui.Icon(c, icons.TablerTerminal).Width(13).Height(13).TextColor(tc.AccentForeground)
						ui.Text(c, "Remote Terminal").FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
					})
					if termBtn.Hovered() {
						termBtn.Background(tc.Accent.Alpha(0.85))
					}
					if termBtn.Clicked() {
						a.openEditorTerminalTab("")
					}

					uploadBtn := ui.Row(c.Key("ed-ssh-upload")).Height(30).Radius(6).Padding(0, 12).
						Background(tc.SurfaceRaised).BorderWidth(1, 1, 1, 1).BorderColor(tc.Border).
						AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
					uploadBtn.Children(func() {
						ui.Icon(c, icons.TablerUpload).Width(13).Height(13).TextColor(tc.Accent)
						ui.Text(c, "Upload Files (SFTP)").FontSize(11).FontWeight(500).TextColor(tc.Text)
					})
					if uploadBtn.Hovered() {
						uploadBtn.Background(tc.ToolbarControlHover)
					}
					if uploadBtn.Clicked() {
						a.OpenRemoteFileUploader("")
					}

					quickBtn := ui.Row(c.Key("ed-ssh-quick")).Height(30).Radius(6).Padding(0, 12).
						Background(tc.SurfaceRaised).BorderWidth(1, 1, 1, 1).BorderColor(tc.Border).
						AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
					quickBtn.Children(func() {
						ui.Icon(c, icons.TablerServer).Width(13).Height(13).TextColor(tc.Accent)
						ui.Text(c, "Remote Actions").FontSize(11).FontWeight(500).TextColor(tc.Text)
					})
					if quickBtn.Hovered() {
						quickBtn.Background(tc.ToolbarControlHover)
					}
					if quickBtn.Clicked() {
						a.ShowSSHQuickMenu = true
					}
				})
			})
			return
		}
		ui.Column(c).Grow(1).Fill().Center().Gap(12).Padding(24).Children(func() {
			ui.Box(c).Size(44, 44).Radius(12).Background(tc.ToolbarControl).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, icons.TablerFileCode).Width(22).Height(22).TextColor(tc.IconMuted)
			})
			ui.Text(c, "No file open").FontSize(15).FontWeight(600).TextColor(tc.Text)
			ui.Text(c, "Pick a file from Explorer or press ⌘P to jump straight in.").FontSize(12.5).TextColor(tc.TextMuted)
			ui.Row(c).Gap(8).Margin(8, 0, 0, 0).Wrap().Justify(ui.Center).Children(func() {
				openFileBtn := ui.Row(c).Height(32).Radius(999).Padding(0, 14).Shrink(0).
					Background(tc.Accent).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				openFileBtn.Children(func() {
					ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.AccentForeground).Shrink(0)
					ui.Text(c, "Open File (⌘P)").FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground).SingleLine()
				})
				if openFileBtn.Hovered() {
					openFileBtn.Opacity(0.9)
				}
				if openFileBtn.Clicked() {
					if a.Palette != nil {
						a.Palette.Toggle()
					}
				}

				symBtn := ui.Row(c.Key("ed-empty-sym")).Height(32).Radius(999).Padding(0, 14).Shrink(0).
					Background(tc.ToolbarControl).
					AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				symBtn.Children(func() {
					ui.Icon(c, icons.TablerSymbol).Width(13).Height(13).TextColor(tc.IconMuted).Shrink(0)
					ui.Text(c, "Symbols (⇧⌘O)").FontSize(11.5).FontWeight(500).TextColor(tc.Text).SingleLine()
				})
				if symBtn.Hovered() {
					symBtn.Background(tc.ToolbarControlHover)
				}
				if symBtn.Clicked() {
					if a.Mode == ModeEditor {
						a.ShowLeftSidebar = true
						a.IsGitClientOpen = false
						a.EditorActivity = ActivitySearch
						a.FileSearchMode = "symbols"
					} else if a.Palette != nil {
						a.Palette.OpenSymbols()
						a.Palette.Query = "@"
					}
				}

				regexBtn := ui.Row(c.Key("ed-empty-regex")).Height(32).Radius(999).Padding(0, 14).Shrink(0).
					Background(tc.ToolbarControl).
					AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				regexBtn.Children(func() {
					ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.IconMuted).Shrink(0)
					ui.Text(c, "Search Regex (⇧⌘F)").FontSize(11.5).FontWeight(500).TextColor(tc.Text).SingleLine()
				})
				if regexBtn.Hovered() {
					regexBtn.Background(tc.ToolbarControlHover)
				}
				if regexBtn.Clicked() {
					a.ShowLeftSidebar = true
					a.IsGitClientOpen = false
					a.EditorActivity = ActivitySearch
					a.FileSearchMode = "content"
					a.FileSearchRegex = true
				}

				shellBtn := ui.Row(c).Height(32).Radius(999).Padding(0, 14).Shrink(0).
					Background(tc.ToolbarControl).
					AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				shellBtn.Children(func() {
					ui.Icon(c, icons.TablerTerminal).Width(13).Height(13).TextColor(tc.Text).Shrink(0)
					ui.Text(c, "Open Shell").FontSize(11.5).FontWeight(500).TextColor(tc.Text).SingleLine()
				})
				if shellBtn.Hovered() {
					shellBtn.Background(tc.ToolbarControlHover)
				}
				if shellBtn.Clicked() {
					a.openEditorTerminalTab("")
				}

				snipBtn := ui.Row(c).Height(32).Radius(999).Padding(0, 14).Shrink(0).
					Background(tc.ToolbarControl).
					AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				snipBtn.Children(func() {
					ui.Icon(c, icons.TablerBook).Width(13).Height(13).TextColor(tc.IconMuted).Shrink(0)
					ui.Text(c, "Snippets (⌥S)").FontSize(11.5).FontWeight(500).TextColor(tc.Text).SingleLine()
				})
				if snipBtn.Hovered() {
					snipBtn.Background(tc.ToolbarControlHover)
				}
				if snipBtn.Clicked() {
					sessID := ""
					if a.Terminal != nil {
						sessID = a.Terminal.ActiveSessionID
					}
					a.OpenTerminalSnippetsModal(sessID, "", "")
				}
			})
		})
		return
	}

	if isImageOrSVG(doc.RelativePath) && a.SVGViewMode[doc.FullPath] != "code" {
		a.renderImageViewer(c, tc, doc.FullPath, doc.RelativePath, doc, false)
		return
	}

	doc.Editor.SoftWrap = em.SoftWrap
	em.ApplyTheme(doc.Editor)
	em.NotifyBufferChange(doc)

	ui.Column(c).Grow(1).FillWidth().Children(func() {
		// Breadcrumbs
		a.renderBreadcrumbs(c, doc)

		// Virtualized Code Editor View
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				edView := mygoeditor.View(c, doc.Editor).Grow(1).FillWidth()
				if !a.hasEditorOverlayOpen() {
					edView.AutoFocus()
				}
				a.attachEditorContextMenu(c, edView, doc)
				// Inline AI edit bar floats over the buffer (⌘I).
				a.renderInlineAiBar(c, tc)
			})
			a.renderMinimap(c, tc, doc)
		})
	})
	_ = tc
}

func isHTMLOrDeckFile(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm") || isDeckOrMotionFile(lower)
}

func (a *AppUI) shouldShowHTMLPlayer(fullPath string) bool {
	lower := strings.ToLower(fullPath)
	if strings.HasSuffix(lower, ".mp4") || strings.HasSuffix(lower, ".pptx") {
		return true
	}
	if !isHTMLOrDeckFile(lower) {
		return false
	}
	mode := ""
	if a.HTMLViewMode != nil {
		mode = a.HTMLViewMode[fullPath]
	}
	if a.Mode == ModeStudio {
		return mode != "code"
	}
	return mode == "player"
}

// renderEditorFileBody renders a single file path (for Split File Pane).
func (a *AppUI) renderEditorFileBody(c *ui.Context, tc theme.ThemeColors, filePath string) {
	em := a.Editor
	if em == nil || filePath == "" {
		return
	}
	if strings.HasPrefix(filePath, "terminal://") {
		a.renderEditorMainTerminal(c, tc, filePath)
		return
	}
	if strings.HasSuffix(strings.ToLower(filePath), ".pdf") {
		a.renderPdfViewerPane(c, tc, filePath, filepath.Base(filePath))
		return
	}
	if a.shouldShowHTMLPlayer(filePath) {
		if a.DeckCurrentPath != filePath {
			a.openDeckViewer(filePath)
		}
		a.renderDeckPane(c)
		return
	}
	doc := em.GetDoc(filePath)
	if doc == nil {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "File not loaded").FontSize(13).TextColor(tc.TextMuted)
		})
		return
	}
	if isImageOrSVG(doc.RelativePath) && a.SVGViewMode[doc.FullPath] != "code" {
		a.renderImageViewer(c, tc, doc.FullPath, doc.RelativePath, doc, false)
		return
	}
	doc.Editor.SoftWrap = em.SoftWrap
	em.ApplyTheme(doc.Editor)
	em.NotifyBufferChange(doc)
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		a.renderBreadcrumbs(c, doc)
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			edView := mygoeditor.View(c, doc.Editor).Grow(1).FillWidth()
			a.attachEditorContextMenu(c, edView, doc)
		})
	})
}

func (a *AppUI) renderBreadcrumbs(c *ui.Context, doc *editor.OpenDocument) {
	tc := a.ThemeMgr.Colors()

	ui.Row(c).Height(28).Gap(6).Padding(0, 12).AlignItems(ui.Center).
		Background(tc.Canvas).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Icon(c, icons.TablerFolder).Width(13).Height(13).TextColor(tc.IconMuted)
		parts := strings.Split(doc.RelativePath, "/")
		for i, part := range parts {
			if i > 0 {
				ui.Icon(c, icons.TablerChevronRight).Width(10).Height(10).TextColor(tc.IconMuted)
			}
			isLast := (i == len(parts)-1)
			if isLast {
				icons.RenderFileIcon(c, doc.RelativePath, 13, tc.IconMuted)
				ui.Text(c, part).FontSize(12).FontWeight(500).TextColor(tc.Text)
			} else {
				ui.Text(c, part).FontSize(12).TextColor(tc.TextMuted)
			}
		}
		if items := cachedOutlineItemsForDoc(doc, doc.RelativePath); len(items) > 0 {
			if scope := enclosingScopeFromItems(items, doc.Editor.CursorPos().Line+1); scope != nil && scope.Name != "" {
				ui.Icon(c, icons.TablerChevronRight).Width(10).Height(10).TextColor(tc.IconMuted)
				ui.Text(c, scope.Kind+" "+scope.Name).FontSize(11).FontWeight(500).TextColor(tc.Accent).SingleLine()
			}
		}
		ui.Box(c).Grow(1)
		if isSVG(doc.RelativePath) {
			svgToggle := ui.Row(c.Key("bc-svg-toggle")).Height(20).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
			svgToggle.Children(func() {
				ui.Icon(c, icons.TablerEye).Width(11).Height(11).TextColor(tc.Accent)
				ui.Text(c, "Preview Vector").FontSize(10).FontWeight(600).TextColor(tc.Accent)
			})
			if svgToggle.Hovered() {
				svgToggle.Background(tc.Accent.Alpha(0.12))
			}
			if svgToggle.Clicked() {
				a.SVGViewMode[doc.FullPath] = "preview"
			}
		}
		if isHTMLOrDeckFile(doc.RelativePath) && !strings.HasSuffix(strings.ToLower(doc.RelativePath), ".mp4") && !strings.HasSuffix(strings.ToLower(doc.RelativePath), ".pptx") {
			playBtn := ui.Row(c.Key("bc-html-play")).Height(20).Radius(4).Padding(0, 7).Gap(4).AlignItems(ui.Center).
				Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35)).Cursor(ui.CursorPointer)
			playBtn.Children(func() {
				ui.Icon(c, icons.TablerPlayerPlay).Width(11).Height(11).TextColor(tc.Accent)
				ui.Text(c, "Play").FontSize(10).FontWeight(600).TextColor(tc.Accent)
			})
			if playBtn.Hovered() {
				playBtn.Background(tc.Accent.Alpha(0.22))
			}
			if playBtn.Clicked() {
				if a.HTMLViewMode == nil {
					a.HTMLViewMode = make(map[string]string)
				}
				a.HTMLViewMode[doc.FullPath] = "player"
				a.openDeckViewer(doc.FullPath)
			}
		}
		// CR-FORGE-UI-2026-02.1: Keep breadcrumb purely for path/symbols;
		// Language, Ln/Col, and Ask Agent live strictly once in the 24px bottom footer.
		if a.EditorPaneOpen && a.Editor != nil {
			em := a.Editor
			bcBtn := func(key string, ic *ui.SVG, tip string, active bool, onClick func()) {
				btn := ui.Row(c.Key("bc-act-"+key+"-"+doc.FullPath)).Size(22, 20).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
				btn.Children(func() {
					col := tc.IconMuted
					if active {
						col = tc.Accent
					}
					ui.Icon(c, ic).Width(12).Height(12).TextColor(col)
				})
				if active {
					btn.Background(tc.Accent.Alpha(0.14))
				} else if btn.Hovered() {
					btn.Background(tc.ToolbarControlHover)
				}
				if btn.Clicked() {
					onClick()
				}
			}
			bcBtn("split", icons.TablerColumns, "Split Editor Right", len(em.Panes) > 1, func() {
				if len(em.Panes) > 1 {
					em.Panes = nil
					em.PaneWeights = nil
					em.IsSplit = false
				} else {
					em.SplitRight()
				}
			})
			bcBtn("diff", icons.TablerGitCompare, "Toggle Diff View", em.IsDiffView, func() { em.IsDiffView = !em.IsDiffView })
			bcBtn("wrap", icons.TablerList, "Toggle Soft Wrap", em.SoftWrap, func() { em.SoftWrap = !em.SoftWrap })
			bcBtn("format", icons.TablerWand, "Format Document (⌥⇧F)", false, func() { a.formatActiveDocument(c) })
			bcBtn("save", icons.TablerDeviceFloppy, "Save File (⌘S)", false, func() {
				a.saveActiveEditorFile(c)
			})
			bcBtn("ai", icons.TablerSparkles, "Inline AI Edit (⌘I)", a.InlineAI != nil && a.InlineAI.Open, func() {
				a.openInlineAI()
			})
		}
	})
}

func (a *AppUI) renderEditorDiff(c *ui.Context) {
	em := a.Editor
	if em == nil {
		return
	}
	tc := a.ThemeMgr.Colors()
	doc := em.ActiveDoc()
	if doc == nil {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "No file open").FontSize(17).FontWeight(600).TextColor(tc.TextMuted)
		})
		return
	}

	d := doc.Diff
	d.Wrap = em.SoftWrap
	d.Layout = mygoeditor.DiffLayout(em.DiffLayout)

	switch em.DiffInline {
	case "Characters":
		d.Inline = mygoeditor.DiffInlineChar
	case "Off":
		d.Inline = mygoeditor.DiffInlineNone
	default:
		d.Inline = mygoeditor.DiffInlineWordAlt
	}
	em.ApplyDiffTheme(d)

	// Diff Controls Subheader
	ui.Row(c).Gap(12).Padding(6, 12).AlignItems(ui.Center).Background(tc.Surface).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Text(c, fmt.Sprintf("Diff: %s", doc.RelativePath)).FontSize(12.5).FontWeight(600).TextColor(tc.Text)
		ui.Segmented(c, &em.DiffLayout, "Split", "Unified")
		ui.Select(c, &em.DiffInline, []string{"Words", "Characters", "Off"})
		ui.Box(c).Grow(1)
		added, deleted := d.Stats()
		if added > 0 || deleted > 0 {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if added > 0 {
					ui.Text(c, fmt.Sprintf("+%d", added)).FontSize(11).FontWeight(600).TextColor(tc.Success)
				}
				if deleted > 0 {
					ui.Text(c, fmt.Sprintf("−%d", deleted)).FontSize(11).FontWeight(600).TextColor(tc.Error)
				}
			})
		}
		ui.Text(c, "Wrap").FontSize(11.5).TextColor(tc.TextMuted)
		ui.Switch(c, &em.SoftWrap).Label("Soft wrap")
	})

	if len(d.Hunks()) == 0 {
		ui.Column(c).Grow(1).Center().Gap(4).Children(func() {
			ui.Text(c, "No uncommitted changes").FontSize(16).FontWeight(600).TextColor(tc.TextMuted)
			ui.Text(c, "Buffer matches the saved disk baseline.").FontSize(13).TextColor(tc.TextMuted)
		})
		return
	}

	mygoeditor.DiffView(c, d).Grow(1).FillWidth()
}

// renderStatusBar draws the 26px editor status bar.
func (a *AppUI) renderStatusBar(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	// Same naming as the header: "General" when no folder is open (a bare
	// filepath.Base("") used to render a lone "." chip).
	compactMix := false
	expWs := a.activeExplorerWorkspace()
	expRoot := ""
	if expWs != nil {
		expRoot = expWs.RootDir
	}
	projectName := resolveProjectName(expRoot)

	curPath := ""
	lineCol := "Ln 1, Col 1"
	langLabel := "Plain Text"
	lineCount := 0
	selChars := 0
	errCount := 0
	warnCount := 0
	eolLabel := "LF"
	encLabel := "UTF-8"
	indentLabel := "Spaces: 4"

	var activeDoc *editor.OpenDocument
	if doc := a.Editor.ActiveDoc(); doc != nil {
		activeDoc = doc
		curPath = doc.RelativePath
		pos := doc.Editor.CursorPos()
		lineCol = FormatLineCol(pos.Line, pos.Col)
		lineCount = doc.Editor.Buffer.LineCount()
		if l := doc.Editor.Buffer.Language(); l != nil {
			langLabel = l.Name
		}
		sel := doc.Editor.Selection()
		if sel.Head >= sel.Anchor {
			selChars = sel.Head - sel.Anchor
		} else {
			selChars = sel.Anchor - sel.Head
		}
		for _, d := range doc.Editor.Diagnostics() {
			if d.Severity == mygoeditor.SeverityError {
				errCount++
			} else if d.Severity == mygoeditor.SeverityWarning {
				warnCount++
			}
		}
		if doc.HasCRLF {
			eolLabel = "CRLF"
		}
		if doc.HasBOM {
			encLabel = "UTF-8 BOM"
		}
		tabW := doc.Editor.TabSize
		if tabW <= 0 {
			tabW = 4
		}
		if doc.Editor.Indent == mygoeditor.IndentTabs {
			indentLabel = fmt.Sprintf("Tabs: %d", tabW)
		} else {
			indentLabel = fmt.Sprintf("Spaces: %d", tabW)
		}
	}

	statusText := func(s string) {
		ui.Text(c, s).FontSize(11).TextColor(tc.TextMuted).SingleLine()
	}
	ui.Row(c).Height(StatusBarHeight).Gap(8).Padding(0, 10).AlignItems(ui.Center).Clip().
		Background(tc.Canvas).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Children(func() {
		// Remote SSH or Local folder indicator
		if strings.HasPrefix(expRoot, "ssh://") {
			connID, _, displayHost, folderName := parseSSHWorkspaceURI(expRoot)
			isConnected := a.Engine != nil && a.Engine.IsSSHConnected(connID)
			chipColor := tc.Accent
			statusDot := tc.Success
			statusExtra := ""
			if !isConnected {
				statusDot = tc.Warning
				statusExtra = " (Disconnected)"
			}
			remoteChip := ui.Row(c).Height(20).Radius(4).Padding(0, 6).Gap(5).AlignItems(ui.Center).
				Background(chipColor.Alpha(0.15)).BorderWidth(1, 1, 1, 1).BorderColor(chipColor.Alpha(0.3)).Cursor(ui.CursorPointer)
			remoteChip.Children(func() {
				ui.Icon(c, icons.TablerServer).Width(12).Height(12).TextColor(chipColor)
				ui.Box(c).Size(5, 5).Radius(2.5).Background(statusDot)
				ui.Text(c, fmt.Sprintf("SSH: %s%s", displayHost, statusExtra)).FontSize(11).FontWeight(600).TextColor(chipColor)
				ui.Text(c, fmt.Sprintf("(%s)", folderName)).FontSize(11).TextColor(tc.TextMuted)
			})
			if remoteChip.Hovered() {
				remoteChip.Background(chipColor.Alpha(0.25))
			}
			if remoteChip.Clicked() {
				a.ShowSSHQuickMenu = true
			}
			if !isConnected {
				reconBtn := ui.Row(c.Key("status-ssh-recon")).Height(20).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).
					Background(tc.Warning.Alpha(0.18)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.4)).Cursor(ui.CursorPointer)
				reconBtn.Children(func() {
					ui.Icon(c, icons.TablerRefresh).Width(10).Height(10).TextColor(tc.Warning)
					ui.Text(c, "Reconnect").FontSize(10).FontWeight(600).TextColor(tc.Warning)
				})
				if reconBtn.Hovered() {
					reconBtn.Background(tc.Warning.Alpha(0.3))
				}
				if reconBtn.Clicked() {
					a.ReconnectSSH()
				}
			}
			discBtn := ui.Row(c.Key("status-ssh-disc")).Height(20).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).
				Background(tc.Error.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.35)).Cursor(ui.CursorPointer)
			discBtn.Tooltip("Disconnect SSH")
			discBtn.Children(func() {
				ui.Icon(c, icons.TablerUnplug).Width(10).Height(10).TextColor(tc.Error)
				ui.Text(c, "Disconnect").FontSize(10).FontWeight(600).TextColor(tc.Error)
			})
			if discBtn.Hovered() {
				discBtn.Background(tc.Error.Alpha(0.25))
			}
			if discBtn.Clicked() {
				a.DisconnectSSH()
			}
		} else {
			folderChip := ui.Row(c.Key("ed-st-folder")).Height(20).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Tooltip("Switch Editor & Git Project")
			folderChip.Children(func() {
				ui.Icon(c, icons.TablerFolder).Width(12).Height(12).TextColor(tc.IconMuted)
				statusText(projectName)
				ui.Icon(c, icons.TablerChevronDown).Width(9).Height(9).TextColor(tc.TextMuted)
			})
			if folderChip.Hovered() {
				folderChip.Background(tc.ToolbarControlHover)
			}
			if folderChip.Clicked() {
				a.openEditorProjectSwitcher()
			}
		}

		if curPath != "" && !compactMix {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				icons.RenderFileIcon(c, curPath, 12, tc.IconMuted)
				statusText(truncRunes(curPath, 42))
			})
		}
		ui.Box(c).Grow(1)

		// Ask Agent bridge: attach active file context and ensure Agent Chat is visible.
		askChip := ui.Row(c.Key("ed-ask-agent")).Height(20).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).Shrink(0).
			Cursor(ui.CursorPointer).Background(tc.Accent.Alpha(0.12)).Tooltip("Attach current file to Agent Chat")
		askChip.Children(func() {
			ui.Icon(c, icons.TablerSparkles).Width(11).Height(11).TextColor(tc.Accent)
			ui.Text(c, "Ask Agent").FontSize(11).FontWeight(500).TextColor(tc.Accent).SingleLine()
		})
		if askChip.Hovered() {
			askChip.Background(tc.Accent.Alpha(0.22))
		}
		if askChip.Clicked() {
			if a.Agent != nil && curPath != "" {
				a.Agent.AttachFile(curPath)
			}
			a.setMode(ModeAgent)
			a.AgentChatCollapsed = false
			a.IsGitClientOpen = false
			a.AgentViewMode = AgentViewChat
			a.ActiveTaskKind = "agent"
		}

		// Follow Agent Edits pill: auto-pauses when user edits/scrolls manually.
		followChip := ui.Row(c.Key("ed-st-follow")).Height(18).Radius(4).Padding(0, 6).Gap(5).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Tooltip("Auto-follow files edited by the agent (auto-pauses on manual edit)")
		if a.FollowAgent && !a.FollowAgentPaused {
			followChip.Background(tc.RunningBg)
		} else if a.FollowAgent && a.FollowAgentPaused {
			followChip.Background(tc.WarnBg)
		} else if followChip.Hovered() {
			followChip.Background(tc.Hover)
		}
		followChip.Children(func() {
			dotCol := tc.TextMuted
			lbl := "Follow Agent Edits: OFF"
			if a.FollowAgent && !a.FollowAgentPaused {
				dotCol = tc.Running
				lbl = "Follow Agent Edits: ON"
			} else if a.FollowAgent && a.FollowAgentPaused {
				dotCol = tc.Warn
				lbl = "Follow: Paused — Resume"
			}
			ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
			ui.Text(c, lbl).FontSize(10.5).TextColor(tc.Text).SingleLine()
		})
		if followChip.Clicked() {
			if a.FollowAgent && a.FollowAgentPaused {
				a.FollowAgentPaused = false
			} else {
				a.FollowAgent = !a.FollowAgent
				a.FollowAgentPaused = false
			}
		}

		if selChars > 0 {
			statusText(fmt.Sprintf("%s (%d sel)", lineCol, selChars))
		} else {
			statusText(lineCol)
		}
		if activeDoc != nil && !compactMix {
			if errCount > 0 || warnCount > 0 {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if errCount > 0 {
						ui.Text(c, fmt.Sprintf("✕ %d", errCount)).FontSize(11).FontWeight(600).TextColor(tc.Error).SingleLine()
					}
					if warnCount > 0 {
						ui.Text(c, fmt.Sprintf("▲ %d", warnCount)).FontSize(11).FontWeight(600).TextColor(tc.Warning).SingleLine()
					}
				})
			}
			statusText(indentLabel)
			statusText(eolLabel)
			statusText(encLabel)
		}
		if compactMix {
			statusText(langLabel)
		} else {
			statusText(fmt.Sprintf("%d lines · %s", lineCount, langLabel))
		}

		if a.Git != nil {
			branch := a.Git.Snapshot().Branch
			if branch != "" {
				branchChip := ui.Row(c.Key("ed-st-branch")).Height(20).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).
					Cursor(ui.CursorPointer).Tooltip("Switch Git Branch")
				branchChip.Children(func() {
					ui.Icon(c, icons.TablerGitBranch).Width(12).Height(12).TextColor(tc.Accent)
					ui.Text(c, branch).FontSize(11).FontWeight(500).TextColor(tc.Accent)
				})
				if branchChip.Hovered() {
					branchChip.Background(tc.Accent.Alpha(0.12))
				}
				if branchChip.Clicked() {
					a.ShowBranchModal = true
					a.BranchSearchQuery = ""
					a.Git.Refresh()
				}
			}
		}

		if a.Agent != nil {
			modelLabel := a.Agent.ActiveModel
			if modelLabel == "" {
				modelLabel = "No model"
			}
			modelChip := ui.Row(c.Key("ed-st-model")).Height(20).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Tooltip("Select AI Model (⌘M)")
			modelChip.Children(func() {
				ui.Icon(c, icons.TablerCpu).Width(12).Height(12).TextColor(tc.IconMuted)
				statusText(modelLabel)
			})
			if modelChip.Hovered() {
				modelChip.Background(tc.ToolbarControlHover)
			}
			if modelChip.Clicked() {
				a.ShowModelPalette = true
				a.ModelSearchQuery = ""
			}
		}

		// Zed-style footer dock icon actions (Bottom Terminal, Side Conversation, Browser Preview)
		ui.Box(c).Width(1).Height(13).Background(tc.Border)
		footerDockBtn := func(key string, icon *ui.SVG, tip string, active bool, onClick func()) {
			btn := ui.Row(c.Key("ed-dock-"+key)).Size(22, 20).Radius(4).AlignItems(ui.Center).Justify(ui.Center).
				Cursor(ui.CursorPointer).Tooltip(tip)
			btn.Children(func() {
				ic := ui.Icon(c, icon).Width(13).Height(13)
				if active {
					ic.TextColor(tc.Accent)
				} else {
					ic.TextColor(tc.IconMuted)
				}
			})
			if active {
				btn.Background(tc.Accent.Alpha(0.15))
			} else if btn.Hovered() {
				btn.Background(tc.ToolbarControlHover)
			}
			if btn.Clicked() {
				onClick()
			}
		}

		ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
			footerDockBtn("term", icons.TablerTerminal, "Bottom Terminal (⌘`)", a.isBottomTerminalVisible(), func() {
				a.toggleBottomTerminal()
			})

			sideChatOpen := a.ShowRightDrawer && a.RightDrawerTab == RightTabChat
			footerDockBtn("chat", icons.TablerMessage, "Side Conversation (AI Chat)", sideChatOpen, func() {
				if sideChatOpen {
					a.ShowRightDrawer = false
				} else {
					a.ShowRightDrawer = true
					a.RightDrawerTab = RightTabChat
				}
			})

			browserOpen := a.ShowRightDrawer && a.RightDrawerTab == RightTabBrowser
			footerDockBtn("browser", icons.TablerWorld, "Browser Preview", browserOpen, func() {
				if browserOpen {
					a.ShowRightDrawer = false
				} else {
					a.ShowRightDrawer = true
					a.pickDrawerPaneSingleton(RightTabBrowser, "Browser")
					a.openBrowserTab("")
				}
			})
		})
	})
}

// FormatLineCol formats cursor position.
func FormatLineCol(line, col int) string {
	return fmt.Sprintf("Ln %d, Col %d", line+1, col+1)
}

// renderFileSearch renders forge-ade's project search: a query over all
// workspace files with per-line hits that open the file at the match.

// renderMinimap draws the compact content map beside the buffer: one bar per
// line sized to its length, the visible viewport highlighted, click jumps —
// the webview CodeEditorPane's minimap.
func (a *AppUI) renderMinimap(c *ui.Context, tc theme.ThemeColors, doc *editor.OpenDocument) {
	if doc == nil {
		return
	}
	const (
		minimapWidth = float32(64)
		linePitch    = float32(2)
		maxBuckets   = 180
	)

	buckets := doc.MinimapSummary(maxBuckets)
	totalLines := doc.Editor.Buffer.LineCount()
	if totalLines < 1 {
		totalLines = 1
	}
	first, last := doc.Editor.VisibleLines()

	rail := ui.Box(c.Key("minimap-"+doc.FullPath)).Width(minimapWidth).FillHeight().
		Background(tc.SurfaceRaised.Alpha(0.35)).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).
		Clip().Cursor(ui.CursorPointer)
	rail.Draw(func(p *ui.Painter, box ui.Rect) {
		n := len(buckets)
		if n == 0 || box.H <= 4 {
			return
		}
		dimCol := tc.Text.Alpha(0.18)
		viewCol := tc.Text.Alpha(0.45)
		contentW := minimapWidth - 4
		for i, b := range buckets {
			y := box.Y + 2 + float32(i)*linePitch
			if y >= box.Y+box.H-1 {
				break
			}
			indent := contentW * b.IndentRatio * 0.4
			w := contentW * b.LengthRatio
			if w < 1 && b.LengthRatio > 0 {
				w = 1
			}
			if indent+w > contentW {
				w = contentW - indent
			}
			if w <= 0 {
				continue
			}
			startLine := (i * totalLines) / n
			endLine := ((i + 1) * totalLines) / n
			col := dimCol
			if endLine >= first && startLine <= last {
				col = viewCol
			}
			p.Fill(ui.Rect{X: box.X + 2 + indent, Y: y, W: w, H: 1}, col, 0)
		}
	})
	if rail.Clicked() && len(buckets) > 0 {
		_, py, over := rail.PointerPosition()
		if over {
			idx := int((py - 2) / linePitch)
			if idx < 0 {
				idx = 0
			} else if idx >= len(buckets) {
				idx = len(buckets) - 1
			}
			startLine := (idx * totalLines) / len(buckets)
			doc.Editor.GoTo(editorPosAtLine(doc, startLine))
		}
	}
}

// editorPosAtLine builds a mygoeditor Pos for a 0-based line.
func editorPosAtLine(doc *editor.OpenDocument, line int) mygoeditor.Pos {
	return mygoeditor.Pos{Line: line, Col: 0}
}

// openEditorTerminalTab opens a terminal tab directly in the main editor pane
// (CodeEditorPane parity). Every tab owns a real, distinct PTY session: the
// terminal manager spawns a new session first and the editor tab binds to it;
// if the session cannot be created no tab is added.
func (a *AppUI) openEditorTerminalTab(title string) {
	a.openEditorTerminalTabForURI(title, "")
}

// openLocalTerminalTab always spawns a local computer shell, even when the
// active workspace or explorer points to an ssh:// remote host.
func (a *AppUI) openLocalTerminalTab() {
	a.openEditorTerminalTabForURI("Local Terminal", "local://")
}

func (a *AppUI) openEditorTerminalTabForURI(title string, targetURI string) {
	if a.Editor == nil {
		return
	}
	wsRoot := ""
	if ws := a.activeExplorerWorkspace(); ws != nil {
		wsRoot = ws.RootDir
	} else if a.Workspace != nil {
		wsRoot = a.Workspace.RootDir
	}
	if targetURI == "local://" {
		wsRoot = ""
		if a.Workspace != nil && a.Workspace.RootDir != "" && !strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
			wsRoot = a.Workspace.RootDir
		} else if home, err := os.UserHomeDir(); err == nil && home != "" {
			wsRoot = home
		}
	} else if targetURI != "" {
		wsRoot = targetURI
	}
	isRemote := strings.HasPrefix(wsRoot, "ssh://")
	if title == "" {
		if isRemote {
			_, remotePath, _, folder := parseSSHWorkspaceURI(wsRoot)
			if folder == "" || folder == "remote-root" || folder == "." || folder == "/" {
				folder = filepath.Base(remotePath)
			}
			if folder == "" || folder == "." || folder == "/" {
				folder = "remote"
			}
			title = folder
		} else {
			folder := filepath.Base(wsRoot)
			if folder == "" || folder == "." || folder == "/" {
				folder = "terminal"
			}
			title = folder
		}
	}
	if a.Terminal == nil {
		a.queueToast(ui.Toast{Title: "Terminal unavailable", Description: "The terminal manager is not ready", Type: "error"})
		return
	}
	var sessionID int
	if isRemote {
		var prog string
		var args, env []string
		if a.Engine != nil && a.Engine.RemoteFS != nil {
			if client, remotePath, ok := a.Engine.RemoteFS.ParseRemotePath(wsRoot); ok && client != nil {
				suffix := fmt.Sprintf("ed-%d", time.Now().UnixNano())
				prog, args, env = client.SSHCommandForSession(remotePath, suffix)
			}
		}
		if prog == "" {
			connID, remotePath, _, _ := parseSSHWorkspaceURI(wsRoot)
			foundHost := connID
			for _, cfg := range a.SSHSavedConfigs {
				if cfg.ID == connID {
					user := cfg.User
					if user == "" {
						user = "root"
					}
					foundHost = fmt.Sprintf("%s@%s", user, cfg.Host)
					if cfg.Port > 0 && cfg.Port != 22 {
						args = append(args, "-p", strconv.Itoa(cfg.Port))
					}
					break
				}
			}
			prog = "ssh"
			args = append(args, "-o", "StrictHostKeyChecking=accept-new", foundHost, "-t", fmt.Sprintf("cd '%s' && exec $SHELL -l", remotePath))
		}

		if a.Editor.TerminalSessionCount() == 0 && a.Terminal.TabCount() == 1 {
			tabs, _ := a.Terminal.SnapshotTabs()
			if len(tabs) > 0 {
				sessionID = tabs[0].ID
				a.Terminal.Command = append([]string{prog}, args...)
				a.Terminal.Env = env
				a.Terminal.Title = title
				if a.Terminal.Term() == nil || a.Terminal.IsExited() {
					_ = a.Terminal.Restart()
				}
			}
		} else {
			if newTab, err := a.Terminal.NewTabCustom(title, wsRoot, append([]string{prog}, args...), env); err == nil && newTab != nil {
				sessionID = newTab.ID
			} else if err != nil {
				a.queueToast(ui.Toast{Title: "Could not open terminal", Description: err.Error(), Type: "error"})
				return
			}
		}
	} else {
		forceLocal := targetURI == "local://"
		if !forceLocal && a.Editor.TerminalSessionCount() == 0 && a.Terminal.TabCount() == 1 {
			tabs, _ := a.Terminal.SnapshotTabs()
			if len(tabs) > 0 {
				sessionID = tabs[0].ID
				if a.Terminal.Term() == nil || a.Terminal.IsExited() {
					_ = a.Terminal.Restart()
				}
			}
		} else {
			cwd := wsRoot
			if err := a.Terminal.NewTab(cwd); err == nil {
				if tabs, active := a.Terminal.SnapshotTabs(); len(tabs) > 0 && active >= 0 && active < len(tabs) {
					sessionID = tabs[active].ID
				}
			} else {
				a.queueToast(ui.Toast{Title: "Could not open terminal", Description: err.Error(), Type: "error"})
				return
			}
		}
	}

	tabID := a.Editor.OpenTerminalTab(title)
	if sessionID > 0 {
		a.Editor.BindTerminalSession(tabID, sessionID)
	}
	if a.Mode != ModeEditor {
		a.setMode(ModeEditor)
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// restartOrReconnectTerminal refreshes or reconnects the active terminal session.
func (a *AppUI) restartOrReconnectTerminal() {
	if a.Terminal == nil {
		return
	}
	isRemote := strings.HasPrefix(a.Workspace.RootDir, "ssh://")
	if isRemote && a.Engine != nil {
		connID, _, _, _ := parseSSHWorkspaceURI(a.Workspace.RootDir)
		if connID != "" && !a.Engine.IsSSHConnected(connID) {
			a.ReconnectSSH()
			return
		}
	}
	_ = a.Terminal.Restart()
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// activeTerminalSessionID returns the TerminalState's active tab ID, 0 when
// none exists.
func (a *AppUI) activeTerminalSessionID() int {
	if a.Terminal == nil {
		return 0
	}
	tabs, active := a.Terminal.SnapshotTabs()
	if active < 0 || active >= len(tabs) {
		return 0
	}
	return tabs[active].ID
}

// renderEditorMainTerminal renders the interactive terminal directly in the main editor area.
// The editor tab bar above provides tab switching (1:1 with terminal sessions);
// the terminal viewport fills the pane cleanly with zero redundant headers or nested strips.
func (a *AppUI) renderEditorMainTerminal(c *ui.Context, tc theme.ThemeColors, tabPath string) {
	if a.Terminal == nil {
		ui.Column(c.Key("editor-main-terminal-" + tabPath)).Fill().Background(tc.Canvas).Center().Children(func() {
			ui.Text(c, "Terminal initializing...").FontSize(12).TextColor(tc.TextMuted)
		})
		return
	}

	if sessionID, ok := a.Editor.TerminalSessionFor(tabPath); ok && sessionID > 0 {
		a.selectTerminalSessionByID(a.Terminal, sessionID)
	}

	if a.Terminal.Term() == nil && a.Terminal.IsExited() {
		_ = a.Terminal.Restart()
	}

	ui.Column(c.Key("editor-main-terminal-" + tabPath)).Fill().Background(tc.Canvas).Children(func() {
		a.renderTerminal(c, a.Terminal)
	})
}

// attachEditorContextMenu wires Zed/VSCode-parity right-click actions onto the editor view.
func (a *AppUI) attachEditorContextMenu(c *ui.Context, el ui.Element, doc *editor.OpenDocument) ui.Element {
	if doc == nil || doc.Editor == nil {
		return el
	}
	return el.ContextMenu(func(m *ui.Menu) {
		sym := a.symbolUnderCursor(doc)
		wsDir := a.Workspace.RootDir
		em := a.Editor

		// Symbol scans try the active LSP first and fall back to workspace scans
		// off the render thread, applying results on the UI thread.
		pos := doc.Editor.CursorPos()
		fullPath := doc.FullPath
		scanAsync := func(action, notFound, lspKind string, scan func(symbol, wsDir string) []editor.PeekMatch) {
			if sym == "" {
				return
			}
			go func() {
				matches, ok := em.LSPFindLocations(lspKind, fullPath, pos.Line, pos.Col)
				if !ok || len(matches) == 0 {
					matches = scan(sym, wsDir)
				}
				a.runOnUI(func() {
					a.applyPeekMatches(action, notFound, sym, matches)
				})
			}()
		}

		// 1. Navigation / LSP
		if m.Item("Go to Definition").Shortcut(0, ui.KeyF12).Chosen() {
			if sym != "" {
				scanAsync("Go to Definition", "No definition found for ", "definition", em.FindDefinitions)
			} else {
				doc.Editor.Run(mygoeditor.GoToDefinition)
			}
		}

		if m.Item("Go to Declaration").Shortcut(ui.Ctrl, ui.KeyF12).Chosen() {
			scanAsync("Go to Declaration", "No declaration found for ", "definition", em.FindDefinitions)
		}

		if m.Item("Go to Type Definition").Shortcut(ui.Shift, ui.KeyF12).Chosen() {
			scanAsync("Go to Type Definition", "No type definition found for ", "typeDefinition", em.FindTypeDefinitions)
		}

		if m.Item("Go to Implementation").Shortcut(ui.Cmd, ui.KeyF12).Chosen() {
			scanAsync("Go to Implementation", "No implementation found for ", "implementation", em.FindImplementations)
		}

		if m.Item("Find All References").Shortcut(ui.Alt|ui.Shift, ui.KeyF12).Chosen() {
			scanAsync("Find All References", "No references found for ", "references", em.FindReferences)
		}

		if m.Item("Find References").Shortcut(ui.Alt|ui.Shift, ui.KeyH).Chosen() {
			scanAsync("Find References", "No references found for ", "references", em.FindReferences)
		}

		m.Separator()

		// 2. Refactoring & Formatting
		if m.Item("Rename Symbol").Shortcut(0, ui.KeyF2).Chosen() {
			if sym != "" {
				a.ShowRenameSymbolModal = true
				a.RenameSymbolTarget = sym
				a.RenameSymbolNewName = sym
			} else {
				c.AddToast(ui.Toast{Title: "Rename Symbol", Description: "Place cursor on a symbol to rename", Type: "info"})
			}
		}

		if m.Item("Format Buffer").Shortcut(ui.Alt|ui.Shift, ui.KeyF).Chosen() {
			a.formatDocument(c, doc)
		}

		if m.Item("Format Selections").Chosen() {
			a.formatDocumentSelection(c, doc)
		}

		if m.Item("Show Code Actions").Shortcut(ui.Cmd, ui.KeyPeriod).Chosen() {
			a.OpenQuickFixModal()
		}

		m.Separator()

		// 3. Clipboard & Selection
		if m.Item("Cut").Shortcut(ui.Cmd, ui.KeyX).Chosen() {
			doc.Editor.Run(mygoeditor.Cut)
		}

		if m.Item("Copy").Shortcut(ui.Cmd, ui.KeyC).Chosen() {
			doc.Editor.Run(mygoeditor.Copy)
		}

		if m.Item("Copy and Trim").Chosen() {
			sel := strings.TrimSpace(doc.Editor.SelectedText())
			if sel != "" {
				mygo.Clipboard.WriteText(sel)
				c.AddToast(ui.Toast{Title: "Copied & Trimmed", Description: sel, Type: "success"})
			}
		}

		if m.Item("Paste").Shortcut(ui.Cmd, ui.KeyV).Chosen() {
			doc.Editor.Run(mygoeditor.Paste)
		}

		m.Separator()

		// 4. File / System Integration
		if m.Item("Reveal in Finder").Shortcut(ui.Cmd|ui.Alt, ui.KeyR).Chosen() {
			mygo.Shell.ShowItemInFolder(doc.FullPath)
		}

		if m.Item("Open in Terminal").Chosen() {
			a.ShowBottomTerminal = true
			if ts := a.activeTerminal(); ts != nil {
				_ = ts.ResetShell(filepath.Dir(doc.FullPath))
			}
		}

		if m.Item("Copy Permalink to Line").Chosen() {
			line := doc.Editor.CursorPos().Line + 1
			permalink := fmt.Sprintf("%s#L%d", doc.RelativePath, line)
			mygo.Clipboard.WriteText(permalink)
			c.AddToast(ui.Toast{Title: "Permalink Copied", Description: permalink, Type: "success"})
		}
	})
}

// applyPeekMatches applies a finished symbol scan exactly as the inline
// context-menu actions did: a single match opens the file at the match,
// multiple matches open the peek modal, none toasts.
func (a *AppUI) applyPeekMatches(action, notFoundPrefix, sym string, matches []editor.PeekMatch) {
	switch {
	case len(matches) == 1:
		a.openSearchResultChecked(matches[0].Path, matches[0].Line, "")
	case len(matches) > 1:
		a.ShowPeekModal = true
		a.PeekSymbol = sym
		a.PeekResults = matches
	default:
		a.queueToast(ui.Toast{Title: action, Description: notFoundPrefix + sym, Type: "info"})
	}
}

func (a *AppUI) hasEditorOverlayOpen() bool {
	return (a.InlineAI != nil && a.InlineAI.Open) ||
		a.ShowQuickFixModal ||
		a.ShowRenameSymbolModal ||
		(a.Palette != nil && a.Palette.IsOpen) ||
		a.ShowModelPalette ||
		a.ShowSSHModal ||
		a.ShowProjectSwitcherModal
}

func (a *AppUI) closeEditorTerminalTabsExcept(keepPath string) {
	if a.Editor == nil || a.Terminal == nil {
		return
	}
	for _, p := range a.Editor.OpenTabs() {
		if p != keepPath && strings.HasPrefix(p, "terminal://") {
			if sid, ok := a.Editor.TerminalSessionFor(p); ok {
				a.closeTerminalSessionByID(a.Terminal, sid)
			}
		}
	}
}

func (a *AppUI) closeEditorTerminalTabsInRange(start, end int) {
	if a.Editor == nil || a.Terminal == nil {
		return
	}
	tabs := a.Editor.OpenTabs()
	for i, p := range tabs {
		if i >= start && i < end && strings.HasPrefix(p, "terminal://") {
			if sid, ok := a.Editor.TerminalSessionFor(p); ok {
				a.closeTerminalSessionByID(a.Terminal, sid)
			}
		}
	}
}

// closeEditorTab is the UI-facing close for every close control in the
// editor surface: editor-managed terminal tabs tear down their own PTY
// session, then the Request* path runs (discard confirmation aware).
func (a *AppUI) closeEditorTab(path string) {
	if strings.HasPrefix(path, "terminal://") && a.Terminal != nil {
		if sessionID, ok := a.Editor.TerminalSessionFor(path); ok {
			a.closeTerminalSessionByID(a.Terminal, sessionID)
		}
	}
	a.Editor.RequestClose(path)
	if a.Editor != nil && len(a.Editor.OpenTabPaths) == 0 {
		a.EditorPaneOpen = false
		a.AgentChatCollapsed = false
	}
}

// closeTerminalSessionByID closes the TerminalState tab with the given ID,
// if it still exists.
func (a *AppUI) closeTerminalSessionByID(ts *terminal.TerminalState, sessionID int) {
	tabs, _ := ts.SnapshotTabs()
	for _, tab := range tabs {
		if tab.ID == sessionID {
			ts.CloseTab(tab.Index)
			return
		}
	}
}

// selectTerminalSessionByID makes the bound session the TerminalState's
// active tab so the editor pane renders its own PTY, not a shared one.
func (a *AppUI) selectTerminalSessionByID(ts *terminal.TerminalState, sessionID int) {
	tabs, active := ts.SnapshotTabs()
	for _, tab := range tabs {
		if tab.ID == sessionID {
			if active != tab.Index {
				ts.SelectTab(tab.Index)
			}
			return
		}
	}
}
