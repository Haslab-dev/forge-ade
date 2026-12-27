package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	termplugin "github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/terminal"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/remotefs"
)

type termURLCacheEntry struct {
	urls      []string
	checkedAt time.Time
}

func (a *AppUI) termVisibleURLsCached(ts *terminal.TerminalState) []string {
	if a == nil || ts == nil {
		return nil
	}
	if a.termURLCache == nil {
		a.termURLCache = make(map[*terminal.TerminalState]termURLCacheEntry)
	}
	if ent, ok := a.termURLCache[ts]; ok && time.Since(ent.checkedAt) < 450*time.Millisecond {
		return ent.urls
	}
	urls := ts.VisibleURLs()
	a.termURLCache[ts] = termURLCacheEntry{urls: urls, checkedAt: time.Now()}
	return urls
}

// OpenTerminalURLModal opens the centered modal listing URLs detected in the terminal.
func (a *AppUI) OpenTerminalURLModal(urls []string) {
	a.TerminalURLModalURLs = urls
	a.ShowTerminalURLModal = true
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// renderTerminalTabsStrip draws the clickable tab strip for a TerminalState.
func (a *AppUI) renderTerminalTabsStrip(c *ui.Context, tc theme.ThemeColors, ts *terminal.TerminalState, keyPrefix string, onSelect ...func(snap terminal.TerminalTabSnapshot)) {
	if ts == nil {
		return
	}
	tabs, activeIdx := ts.SnapshotTabs()
	if len(tabs) == 0 {
		title := ts.GetTitle()
		if title == "" {
			title = "shell"
		}
		tabs = []terminal.TerminalTabSnapshot{{Index: 0, ID: 0, Title: title, Exited: ts.IsExited()}}
		activeIdx = 0
	}
	ui.ScrollHorizontal(c).Grow(1).Scrollbars(false).Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			for _, tabSnap := range tabs {
				tabSnap := tabSnap
				isActive := tabSnap.Index == activeIdx
				title := tabSnap.Title
				if title == "" {
					title = "Terminal"
				}
				tab := ui.Row(c.Key(fmt.Sprintf("%s-tab-%d-%d", keyPrefix, tabSnap.ID, tabSnap.Index))).
					Height(26).Radius(999).Padding(0, 10).Gap(6).AlignItems(ui.Center).
					Cursor(ui.CursorPointer)
				if isActive {
					tab.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Input)
				} else if tab.Hovered() {
					tab.Background(tc.Text.Alpha(0.06))
				}

				tab.ContextMenu(func(m *ui.Menu) {
					if m.Item("Terminal Snippets...").Shortcut(ui.Alt, ui.KeyS).Chosen() {
						sessID := ""
						if ts != nil {
							sessID = ts.ActiveSessionID
						}
						a.OpenTerminalSnippetsModal(sessID, "", "")
					}
					m.Separator()
					if m.Item("New Tab").Chosen() {
						if ts != nil {
							_ = ts.NewTab("")
							tabsAfter, activeAfter := ts.SnapshotTabs()
							if len(tabsAfter) > 0 && activeAfter >= 0 && activeAfter < len(tabsAfter) {
								if len(onSelect) > 0 && onSelect[0] != nil {
									onSelect[0](tabsAfter[activeAfter])
								}
							}
							if a.Window != nil {
								a.Window.Invalidate()
							}
						}
					}
					if m.Item("Clear Terminal").Chosen() {
						if ts != nil {
							ts.SendInput("\x0c")
						}
					}
					if m.Item("Restart Shell").Chosen() {
						if ts != nil {
							_ = ts.Restart()
						}
					}
					m.Separator()
					if m.Item("Close Tab").Chosen() {
						if ts != nil {
							if keyPrefix == "bottom-term" && ts.TabCount() <= 1 {
								ts.Close()
								a.setBottomTerminalVisible(false)
							} else if ts.TabCount() > 0 {
								ts.CloseTab(tabSnap.Index)
								tabsAfter, activeAfter := ts.SnapshotTabs()
								if len(tabsAfter) > 0 && activeAfter >= 0 && activeAfter < len(tabsAfter) {
									if len(onSelect) > 0 && onSelect[0] != nil {
										onSelect[0](tabsAfter[activeAfter])
									}
								}
							} else {
								_ = ts.Restart()
							}
							a.invalidateUI()
						}
					}
				})

				closedThisTab := false
				tab.Children(func() {
					labelColor := tc.TextMuted
					if isActive {
						labelColor = tc.Text
					}
					ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(labelColor).SingleLine().MaxWidth(120)
					closeTab := ui.Row(c.Key(fmt.Sprintf("%s-tab-x-%d-%d", keyPrefix, tabSnap.ID, tabSnap.Index))).
						Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					closeTab.Children(func() {
						ui.Icon(c, icons.TablerX).Width(9).Height(9).TextColor(tc.IconMuted)
					})
					if closeTab.Hovered() {
						closeTab.Background(tc.Text.Alpha(0.1))
					}
					if closeTab.Clicked() {
						closedThisTab = true
						if keyPrefix == "bottom-term" && ts.TabCount() <= 1 {
							ts.Close()
							a.setBottomTerminalVisible(false)
						} else if ts.TabCount() > 0 {
							ts.CloseTab(tabSnap.Index)
							tabsAfter, activeAfter := ts.SnapshotTabs()
							if len(tabsAfter) > 0 && activeAfter >= 0 && activeAfter < len(tabsAfter) {
								if len(onSelect) > 0 && onSelect[0] != nil {
									onSelect[0](tabsAfter[activeAfter])
								}
							}
						} else {
							_ = ts.Restart()
						}
						a.invalidateUI()
					}
				})
				if !closedThisTab && tab.Clicked() && !isActive && ts.TabCount() > 0 {
					ts.SelectTab(tabSnap.Index)
					if len(onSelect) > 0 && onSelect[0] != nil {
						onSelect[0](tabSnap)
					}
					if a.Window != nil {
						a.Window.Invalidate()
					}
				}
			}
		})
	})
}

// renderBottomTerminal renders the bottom collapsible terminal drawer.
func (a *AppUI) renderBottomTerminal(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	ts := a.activeTerminal()

	ui.Column(c).Height(a.BottomTerminalHeight).Background(tc.Canvas).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Children(func() {
		// Terminal Drawer Header — ZCode dock style: bold label, shell name,
		// session tab strip, then compact actions menu + new/close on the right.
		hdr := ui.Row(c).Height(TerminalHeaderHeight).Padding(0, 14).Gap(10).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.Border)
		hdr.ContextMenu(func(m *ui.Menu) {
			if m.Item("Add Snippet...").Chosen() {
				sessID := ""
				if ts != nil {
					sessID = ts.ActiveSessionID
				}
				clipText := mygo.Clipboard.ReadText()
				a.OpenAddSnippetModal(sessID, clipText)
			}
			if m.Item("Terminal Snippets...").Shortcut(ui.Alt, ui.KeyS).Chosen() {
				sessID := ""
				if ts != nil {
					sessID = ts.ActiveSessionID
				}
				a.OpenTerminalSnippetsModal(sessID, "", "")
			}
			if m.Item("Command History...").Shortcut(ui.Ctrl, ui.KeyR).Chosen() {
				a.TerminalHistoryOpen = true
				a.TerminalHistoryQuery = ""
			}
			if m.Item("Explain Output with AI").Chosen() {
				a.askAgentFromTerminalWithMode("explain")
			}
			if m.Item("Fix Last Command with AI").Chosen() {
				a.askAgentFromTerminalWithMode("fix")
			}
			m.Separator()
			if m.Item("New Tab").Chosen() && ts != nil {
				cwd := ""
				if a.Workspace != nil && a.Workspace.RootDir != "" && !strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
					cwd = a.Workspace.RootDir
				}
				_ = ts.NewTab(cwd)
			}
			if m.Item("Clear Terminal").Chosen() && ts != nil {
				ts.SendInput("\x0c")
			}
			if m.Item("Restart Shell").Chosen() && ts != nil {
				_ = ts.Restart()
			}
			m.Separator()
			if m.Item("Close Dock").Shortcut(ui.Cmd, ui.KeyBackquote).Chosen() {
				a.setBottomTerminalVisible(false)
			}
		})
		hdr.Children(func() {
			termTitle := "Terminal"
			activeCwd := ""
			if ts != nil {
				activeCwd = ts.ActiveTabCwd()
			}
			if activeCwd == "" && a.Workspace != nil {
				activeCwd = a.Workspace.RootDir
			}
			if activeCwd != "" {
				termTitle = resolveProjectName(activeCwd)
			}
			ui.Text(c, termTitle).FontSize(13).FontWeight(600)
			shellName := "zsh"
			if strings.HasPrefix(activeCwd, "ssh://") {
				connID, _, displayHost, _ := parseSSHWorkspaceURI(activeCwd)
				host := a.resolveSSHDisplayHost(connID)
				if host == "" {
					host = displayHost
				}
				shellName = fmt.Sprintf("ssh (%s)", host)
			} else if a.Settings != nil && a.Settings.DefaultShell != "" {
				shellName = filepath.Base(a.Settings.DefaultShell)
			}
			ui.Text(c, shellName).FontSize(12).TextColor(tc.TextMuted)
			a.renderTerminalFocusBadge(c, tc, ts)

			a.renderTerminalTabsStrip(c, tc, ts, "bottom-term")

			if urls := a.termVisibleURLsCached(ts); len(urls) > 0 {
				urlBtn := IconButton(c.Key("term-hdr-urls"), tc, icons.TablerExternalLink, 13).Cursor(ui.CursorPointer)
				urlBtn.Tooltip("Open Terminal URLs (⇧⌘L)")
				if urlBtn.Clicked() {
					fresh := ts.VisibleURLs()
					if len(fresh) == 0 {
						fresh = urls
					}
					a.OpenTerminalURLModal(fresh)
				}
			}

			moreBtn := ui.Row(c.Key("term-actions-menu")).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			moreBtn.Children(func() {
				ui.Icon(c, icons.TablerDots).Width(14).Height(14).TextColor(tc.IconMuted)
			})
			if moreBtn.Hovered() {
				moreBtn.Background(tc.Text.Alpha(0.06))
			}
			moreBtn.Menu(func(m *ui.Menu) {
				if m.Item("Ask Agent Diagnostic").Chosen() {
					a.askAgentFromTerminal()
				}
				if m.Item("Add Snippet...").Chosen() {
					sessID := ""
					if ts != nil {
						sessID = ts.ActiveSessionID
					}
					clipText := mygo.Clipboard.ReadText()
					a.OpenAddSnippetModal(sessID, clipText)
				}
				if m.Item("Terminal Snippets").Shortcut(ui.Alt, ui.KeyS).Chosen() {
					sessID := ""
					if ts != nil {
						sessID = ts.ActiveSessionID
					}
					a.OpenTerminalSnippetsModal(sessID, "", "")
				}
				if ts != nil {
					m.Separator()
					if m.Item("Scroll Up (Page)").Shortcut(ui.Shift, ui.KeyPageUp).Chosen() {
						ts.ScrollPageUp()
					}
					if m.Item("Scroll to Bottom").Shortcut(ui.Cmd, ui.KeyEnd).Chosen() {
						ts.ScrollToBottom()
					}
					if m.Item("Scroll to Top").Shortcut(ui.Cmd, ui.KeyHome).Chosen() {
						ts.ScrollToTop()
					}
					m.Separator()
					if m.Item("Clear Terminal").Chosen() {
						ts.SendInput("\x0c")
					}
					if m.Item("Restart Shell").Chosen() {
						_ = ts.Restart()
					}
				}
			})

			if IconButton(c.Key("term-hdr-scroll-up"), tc, icons.TablerArrowUp, 13).Cursor(ui.CursorPointer).Tooltip("Scroll Up (Page)").Clicked() && ts != nil {
				ts.ScrollPageUp()
			}
			if IconButton(c.Key("term-hdr-scroll-bottom"), tc, icons.TablerArrowDownToLine, 13).Cursor(ui.CursorPointer).Tooltip("Scroll to Bottom").Clicked() && ts != nil {
				ts.ScrollToBottom()
			}
			if IconButton(c.Key("term-hdr-new-tab"), tc, icons.TablerPlus, 13).Cursor(ui.CursorPointer).Clicked() && ts != nil {
				cwd := ""
				if a.Workspace != nil && a.Workspace.RootDir != "" && !strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
					cwd = a.Workspace.RootDir
				}
				_ = ts.NewTab(cwd)
			}
			closeDockBtn := IconButton(c.Key("term-hdr-close"), tc, icons.TablerX, 13).Cursor(ui.CursorPointer).Tooltip("Close Terminal Dock (⌘`)")
			if closeDockBtn.Clicked() {
				a.setBottomTerminalVisible(false)
				a.invalidateUI()
			}
		})

		// Terminal Viewport
		if ts != nil {
			a.renderTerminal(c, ts)
		}
	})
}

func (a *AppUI) isTerminalFocused(ts *terminal.TerminalState) bool {
	if ts == nil || a.termFocusWasFocused == nil {
		return false
	}
	return a.termFocusWasFocused[ts]
}

func (a *AppUI) renderTerminalFocusBadge(c *ui.Context, tc theme.ThemeColors, ts *terminal.TerminalState) {
	if !a.isTerminalFocused(ts) {
		return
	}
	pill := ui.Row(c.Key("term-active-badge")).Height(18).Radius(9).Padding(0, 6).Gap(4).
		AlignItems(ui.Center).Shrink(0).
		Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
	pill.Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(tc.Success)
		ui.Text(c, "Active").FontSize(10).FontWeight(600).TextColor(tc.Accent)
	})
}

// renderTerminal renders the Ghostty terminal viewport (native blinking cursor
// activates automatically while focused).
func (a *AppUI) renderTerminal(c *ui.Context, ts *terminal.TerminalState) {
	if ts == nil {
		return
	}
	t := c.Theme()

	term := ts.Term()
	if term == nil && ts.IsExited() {
		_ = ts.Restart()
		term = ts.Term()
	}
	if term != nil {
		tc := a.ThemeMgr.Colors()
		if a.termFocusWasFocused == nil {
			a.termFocusWasFocused = make(map[*terminal.TerminalState]bool)
		}
		// Wrap the transparent terminal view in a box carrying tc.TerminalBackground
		// so glass translucency and custom backgrounds show through naturally.
		ui.Box(c).Grow(1).Fill().Background(tc.TerminalBackground).Children(func() {
			visibleURLs := a.termVisibleURLsCached(ts)
			hoveredRaw, hoveredPath, _ := term.HoveredLink()
			hoveredURL := ""
			if hoveredRaw != "" && !hoveredPath {
				low := strings.ToLower(strings.TrimSpace(hoveredRaw))
				if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
					hoveredURL = ts.ResolveURL(hoveredRaw)
				}
			}

			primaryURL := hoveredURL
			if primaryURL == "" && len(visibleURLs) > 0 {
				primaryURL = visibleURLs[0]
			}

			// Key by active session on the Context BEFORE View() builds the box so
			// wheel/pointer/keyboard handlers bind stably to the keyed element.
			termView := termplugin.View(c.Key(fmt.Sprintf("term-sess-%s", ts.ActiveSessionID)), term).Fill().AutoFocus().ContextMenu(func(m *ui.Menu) {
				if primaryURL != "" {
					if m.Item(fmt.Sprintf("Open %s in Browser", terminal.URLHostLabel(primaryURL))).Chosen() {
						u := primaryURL
						go func() { _ = mygo.Shell.OpenExternal(u) }()
					}
					if m.Item("Open URLs Modal...").Shortcut(ui.Cmd|ui.Shift, ui.KeyL).Chosen() {
						urls := ts.VisibleURLs()
						if len(urls) == 0 {
							urls = visibleURLs
						}
						if len(urls) == 0 {
							urls = []string{primaryURL}
						}
						a.OpenTerminalURLModal(urls)
					}
					if m.Item("Copy URL").Chosen() {
						mygo.Clipboard.WriteText(primaryURL)
					}
					m.Separator()
				}
				// No "Copy" item: the terminal copies on select (copy-on-select)
				// and ⌘C is handled by the terminal itself; mygo exposes no API to
				// read back the terminal selection to copy it manually.
				if m.Item("Paste").Shortcut(ui.Cmd, ui.KeyV).Chosen() {
					if text := mygo.Clipboard.ReadText(); text != "" {
						term.Paste(text)
					}
				}
				if m.Item("Clear Terminal").Chosen() {
					ts.SendInput("\x0c")
				}
				m.Separator()
				if m.Item("Scroll Up (Page)").Chosen() {
					ts.ScrollPageUp()
				}
				if m.Item("Scroll Down (Page)").Chosen() {
					ts.ScrollPageDown()
				}
				if m.Item("Scroll to Bottom").Chosen() {
					ts.ScrollToBottom()
				}
				m.Separator()
				if m.Item("Add Snippet...").Chosen() {
					sessID := ts.ActiveSessionID
					clipText := mygo.Clipboard.ReadText()
					a.OpenAddSnippetModal(sessID, clipText)
				}
				if m.Item("Terminal Snippets...").Shortcut(ui.Alt, ui.KeyS).Chosen() {
					sessID := ts.ActiveSessionID
					a.OpenTerminalSnippetsModal(sessID, "", "")
				}
				if m.Item("Ask Agent Diagnostic").Chosen() {
					a.askAgentFromTerminal()
				}
				m.Separator()
				if m.Item("New Tab").Chosen() {
					if ts == a.RemoteTerminal {
						var activeURI string
						var activeCfg *remotefs.SSHConfig
						for _, rt := range a.RemoteMainTabs {
							if rt.ID == a.ActiveRemoteMainTabID {
								activeURI = rt.URI
								activeCfg = rt.Config
								break
							}
						}
						a.openRemoteMainShell(activeURI, activeCfg)
					} else {
						_ = ts.NewTab("")
					}
				}
				if m.Item("Restart Shell").Chosen() {
					_ = ts.Restart()
				}
			})
			a.termFocusWasFocused[ts] = termView.Focused()
		})
	} else {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "Terminal not available").TextColor(t.TextMuted)
			if ui.PrimaryButton(c, "Start Terminal").Clicked() {
				_ = ts.Restart()
			}
		})
	}
}

// askAgentFromTerminal captures recent output from the displayed terminal and sends a diagnostic prompt to the agent composer.
func (a *AppUI) askAgentFromTerminal() {
	a.askAgentFromTerminalWithMode("fix")
}

// askAgentFromTerminalWithMode captures recent terminal output and prepares either
// an "explain" or "fix" prompt in the agent composer without auto-executing commands.
func (a *AppUI) askAgentFromTerminalWithMode(mode string) {
	output := ""
	if ts := a.displayedTerminal(); ts != nil {
		output = ts.RecentOutput(40)
	}
	if strings.TrimSpace(output) == "" {
		output = "No recent terminal output recorded."
	}
	var prompt string
	if mode == "explain" {
		prompt = fmt.Sprintf("Explain what this terminal output means:\n```\n%s\n```", strings.TrimSpace(output))
	} else {
		prompt = fmt.Sprintf("Here is the recent terminal output:\n```\n%s\n```\n\nPlease diagnose any errors and suggest the fixed command.", strings.TrimSpace(output))
	}
	a.setMode(ModeAgent)
	a.AgentViewMode = AgentViewChat
	a.IsGitClientOpen = false
	a.ActiveTaskKind = "agent"
	if a.Agent != nil {
		a.Agent.InputText = prompt
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// readShellCommandHistory reads recent unique commands from ~/.zsh_history or ~/.bash_history.
func readShellCommandHistory(limit int) []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	var lines []string
	for _, name := range []string{".zsh_history", ".bash_history"} {
		data, err := os.ReadFile(filepath.Join(home, name))
		if err == nil && len(data) > 0 {
			lines = append(lines, strings.Split(string(data), "\n")...)
		}
	}
	seen := make(map[string]struct{})
	out := make([]string, 0, limit)
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		raw := strings.TrimSpace(lines[i])
		if raw == "" {
			continue
		}
		if strings.HasPrefix(raw, ":") {
			if idx := strings.Index(raw, ";"); idx >= 0 {
				raw = strings.TrimSpace(raw[idx+1:])
			}
		}
		if raw == "" {
			continue
		}
		if _, ok := seen[raw]; ok {
			continue
		}
		seen[raw] = struct{}{}
		out = append(out, raw)
	}
	return out
}

// renderTerminalHistoryModal renders a searchable command history picker that
// inserts the chosen command into the active terminal without auto-running it.
func (a *AppUI) renderTerminalHistoryModal(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	a.modal(c, &a.TerminalHistoryOpen, func() {
		ui.Column(c).Width(560).MaxHeight(460).Radius(12).Background(modalOpaqueSurface(tc)).
			BorderWidth(1).BorderColor(tc.Border).Padding(12).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, icons.TablerHistory).Width(15).Height(15).TextColor(tc.IconMuted)
				ui.Text(c, "Command History").FontSize(13).FontWeight(600).TextColor(tc.Text).Grow(1)
				ui.Text(c, "Click to insert at prompt").FontSize(11).TextColor(tc.TextMuted)
			})
			ui.Row(c).Height(32).Radius(8).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Icon(c, icons.TablerSearch).Width(13).Height(13).TextColor(tc.IconMuted)
				ui.TextInputBase(c, &a.TerminalHistoryQuery).Placeholder("Search commands...").Grow(1).AutoFocus()
			})
			cmds := readShellCommandHistory(200)
			q := strings.ToLower(strings.TrimSpace(a.TerminalHistoryQuery))
			var filtered []string
			for _, cmd := range cmds {
				if q == "" || strings.Contains(strings.ToLower(cmd), q) {
					filtered = append(filtered, cmd)
					if len(filtered) >= 60 {
						break
					}
				}
			}
			ui.Scroll(c).Grow(1).MaxHeight(320).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					if len(filtered) == 0 {
						ui.Text(c, "No matching commands").FontSize(12).TextColor(tc.TextMuted).Padding(12, 4)
					}
					for i, cmd := range filtered {
						cmd := cmd
						row := ui.Row(c.Key(fmt.Sprintf("term-hist-%d", i))).Height(28).Radius(6).Padding(0, 8).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if row.Hovered() {
							row.Background(tc.Text.Alpha(0.06))
						}
						row.Children(func() {
							ui.Text(c, cmd).FontSize(11.5).Font(theme.FontMono).TextColor(tc.Text).SingleLine().Grow(1)
						})
						if row.Clicked() {
							if ts := a.displayedTerminal(); ts != nil {
								ts.SendInput(cmd)
							}
							a.TerminalHistoryOpen = false
						}
					}
				})
			})
		})
	})
}
