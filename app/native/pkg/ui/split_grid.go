package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// MaxSplitExtraPanes caps total Agent Chat panes at 4 (1 primary + 3 splits = 2×2 grid).
const MaxSplitExtraPanes = 3

// paneSessionDrag is the typed drag-and-drop payload carried by pane tabs and rail session badges.
type paneSessionDrag struct {
	SessionID  string
	SourcePane string // "primary", "split:<id>", or "rail"
}

// syncSplitLegacyField keeps AgentSplitSessionID synchronized with SplitSessionIDs[0]
// so legacy callers and prefs stay consistent.
func (a *AppUI) syncSplitLegacyField() {
	if len(a.SplitSessionIDs) > 0 {
		a.AgentSplitSessionID = a.SplitSessionIDs[0]
	} else {
		a.AgentSplitSessionID = ""
	}
}

// normalizedSplitSessions returns the deduplicated slice of valid split session IDs (max 3).
func (a *AppUI) normalizedSplitSessions() []string {
	var out []string
	seen := map[string]bool{}
	primaryID := ""
	if a.Agent != nil {
		primaryID = a.Agent.ActiveSessionID
		if primaryID != "" {
			seen[primaryID] = true
		}
	}
	// Pull legacy single split into the multi-split slice if present.
	candidates := append([]string(nil), a.SplitSessionIDs...)
	if len(candidates) == 0 && a.AgentSplitSessionID != "" {
		candidates = append(candidates, a.AgentSplitSessionID)
	}
	for _, id := range candidates {
		if id == "" || seen[id] {
			continue
		}
		if a.findAgentSessionByID(id) == nil {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if len(out) >= MaxSplitExtraPanes {
			break
		}
	}
	a.SplitSessionIDs = out
	a.syncSplitLegacyField()
	return out
}

// addSessionToSplit appends sessionID as a new split pane (up to 4 total panes).
func (a *AppUI) addSessionToSplit(sessionID, layout string) bool {
	if sessionID == "" || a.findAgentSessionByID(sessionID) == nil {
		return false
	}
	cur := a.normalizedSplitSessions()
	if a.Agent != nil && a.Agent.ActiveSessionID == sessionID {
		return false
	}
	for _, id := range cur {
		if id == sessionID {
			a.SplitFocusedSessionID = sessionID
			if layout != "" {
				a.SplitLayout = layout
			}
			return true
		}
	}
	if len(cur) >= MaxSplitExtraPanes {
		// Replace last pane when already at 4 total panes (2×2 cap).
		cur[len(cur)-1] = sessionID
	} else {
		cur = append(cur, sessionID)
	}
	a.SplitSessionIDs = cur
	a.syncSplitLegacyField()
	a.SplitFocusedSessionID = sessionID
	// Keep split panes deduplicated from primary tab strip so no tab appears twice.
	nextTabs := make([]string, 0, len(a.AgentOpenTabs))
	for _, tid := range a.AgentOpenTabs {
		if tid != sessionID {
			nextTabs = append(nextTabs, tid)
		}
	}
	a.AgentOpenTabs = nextTabs
	total := 1 + len(cur)
	if layout != "" {
		a.SplitLayout = layout
	} else if total == 2 {
		a.SplitLayout = "side"
	} else if total == 3 {
		a.SplitLayout = "three"
	} else if total >= 4 {
		a.SplitLayout = "grid"
	}
	return true
}

// removeSessionFromSplit closes a single split pane while leaving other panes intact.
func (a *AppUI) removeSessionFromSplit(sessionID string) {
	a.ensureAgentTab(sessionID)
	cur := a.normalizedSplitSessions()
	next := make([]string, 0, len(cur))
	for _, id := range cur {
		if id != sessionID {
			next = append(next, id)
		}
	}
	a.SplitSessionIDs = next
	a.syncSplitLegacyField()
	if a.SplitFocusedSessionID == sessionID {
		if a.Agent != nil {
			a.SplitFocusedSessionID = a.Agent.ActiveSessionID
		} else {
			a.SplitFocusedSessionID = ""
		}
	}
	switch 1 + len(next) {
	case 1:
		a.SplitLayout = ""
		a.AgentSplitWidth = 0
	case 2:
		a.SplitLayout = "side"
	case 3:
		a.SplitLayout = "three"
	}
}

// swapSplitWithPrimary exchanges a split pane session with the primary pane.
func (a *AppUI) swapSplitWithPrimary(sessionID string) {
	if a.Agent == nil || sessionID == "" {
		return
	}
	oldPrimary := a.Agent.ActiveSessionID
	cur := a.normalizedSplitSessions()
	for i, id := range cur {
		if id == sessionID {
			cur[i] = oldPrimary
			break
		}
	}
	a.SplitSessionIDs = cur
	a.Agent.SelectSession(sessionID)
	a.ensureAgentTab(sessionID)
	a.syncSplitLegacyField()
	a.SplitFocusedSessionID = sessionID
}

// applyPaneDrop handles dropping a dragged session onto targetSessionID in the given drop zone.
func (a *AppUI) applyPaneDrop(drag paneSessionDrag, targetSessionID string, targetIsPrimary bool, zone DropZone) {
	if drag.SessionID == "" || drag.SessionID == targetSessionID {
		return
	}
	switch zone {
	case DropZoneCenter:
		// Swap/replace session in target pane.
		if targetIsPrimary {
			if drag.SourcePane != "rail" {
				a.swapSplitWithPrimary(drag.SessionID)
			} else if s := a.findAgentSessionByID(drag.SessionID); s != nil {
				a.selectAgentSession(s)
			}
			return
		}
		cur := a.normalizedSplitSessions()
		for i, id := range cur {
			if id == targetSessionID {
				if drag.SourcePane == "primary" {
					a.swapSplitWithPrimary(targetSessionID)
					return
				}
				cur[i] = drag.SessionID
				a.SplitSessionIDs = cur
				a.syncSplitLegacyField()
				a.SplitFocusedSessionID = drag.SessionID
				return
			}
		}
	case DropZoneTop, DropZoneBottom:
		// Vertical drop promotes into 3-pane or 2×2 grid.
		total := 1 + len(a.normalizedSplitSessions())
		nextLayout := "three"
		if total >= 3 {
			nextLayout = "grid"
		}
		a.addSessionToSplit(drag.SessionID, nextLayout)
	case DropZoneLeft, DropZoneRight:
		// Horizontal drop adds/splits side-by-side (or 3-pane / 2×2 if already split).
		total := 1 + len(a.normalizedSplitSessions())
		nextLayout := "side"
		if total == 2 {
			nextLayout = "three"
		} else if total >= 3 {
			nextLayout = "grid"
		}
		a.addSessionToSplit(drag.SessionID, nextLayout)
	}
}

// applySplitPreset switches layout between 1x2 side-by-side, 3-pane, and 2x2 grid,
// auto-filling available non-archived sessions when needed.
func (a *AppUI) applySplitPreset(preset string) {
	need := 1
	switch preset {
	case "side":
		need = 1
	case "three":
		need = 2
	case "grid":
		need = 3
	default:
		for _, sid := range a.normalizedSplitSessions() {
			a.ensureAgentTab(sid)
		}
		a.SplitSessionIDs = nil
		a.SplitLayout = ""
		a.syncSplitLegacyField()
		return
	}
	cur := a.normalizedSplitSessions()
	if len(cur) > need {
		cur = cur[:need]
	} else if a.Agent != nil {
		used := map[string]bool{a.Agent.ActiveSessionID: true}
		for _, id := range cur {
			used[id] = true
		}
		for _, s := range a.Agent.AllSessions() {
			if len(cur) >= need {
				break
			}
			if s == nil || s.Archived || s.BotID != "" || s.ParentSessionID != "" || used[s.ID] {
				continue
			}
			cur = append(cur, s.ID)
			used[s.ID] = true
		}
	}
	a.SplitSessionIDs = cur
	a.SplitLayout = preset
	a.syncSplitLegacyField()
	// Remove split sessions from primary tab strip so every pane shows a distinct tab.
	inSplit := map[string]bool{}
	for _, sid := range cur {
		inSplit[sid] = true
	}
	nextTabs := make([]string, 0, len(a.AgentOpenTabs))
	for _, tid := range a.AgentOpenTabs {
		if !inSplit[tid] {
			nextTabs = append(nextTabs, tid)
		}
	}
	a.AgentOpenTabs = nextTabs
}

// renderMultiSplitWorkspace renders 2 (side-by-side), 3 (left + 2 stacked right),
// or 4 (2×2 grid) full-featured Agent Chat panes with drag-and-drop drop-zone overlays.
func (a *AppUI) renderMultiSplitWorkspace(c *ui.Context, tc theme.ThemeColors, renderPrimary func()) {
	splitIDs := a.normalizedSplitSessions()
	if len(splitIDs) == 0 {
		renderPrimary()
		return
	}
	// Resolve layout
	layout := a.SplitLayout
	if layout == "" {
		switch len(splitIDs) {
		case 1:
			layout = "side"
		case 2:
			layout = "three"
		default:
			layout = "grid"
		}
	}

	// Calculate approximate pane width for adaptive compact composer toolbars.
	winW, _ := c.Size()
	availW := winW - NavRailWidth
	if a.ShowLeftSidebar && a.Mode != ModeAgent {
		availW -= a.LeftSidebarWidth
	}
	if a.ShowRightDrawer && a.SideToolsPinned {
		availW -= a.RightDrawerWidth
	}
	if availW <= 0 {
		availW = 1000
	}

	paneDropWrap := func(key, sessID string, isPrimary bool, inner func()) {
		wrap := ui.Box(c.Key("dropwrap-" + key)).Grow(1).FillHeight().MinWidth(0).Clip()
		zone := DropZoneNone
		if _, over := ui.DragOver[paneSessionDrag](wrap); over {
			if px, py, ok := wrap.PointerPosition(); ok {
				b := wrap.Bounds()
				zone = DetectDropZone(px-b.X, py-b.Y, b.W, b.H)
			}
			if zone == DropZoneNone {
				zone = DropZoneCenter
			}
		}
		if dropped, ok := ui.Drop[paneSessionDrag](wrap); ok {
			if px, py, okP := wrap.PointerPosition(); okP {
				b := wrap.Bounds()
				zone = DetectDropZone(px-b.X, py-b.Y, b.W, b.H)
			}
			if zone == DropZoneNone {
				zone = DropZoneCenter
			}
			a.applyPaneDrop(dropped, sessID, isPrimary, zone)
		}
		if wrap.Clicked() {
			a.SplitFocusedSessionID = sessID
		}
		focused := a.SplitFocusedSessionID == sessID
		if focused && len(splitIDs) > 0 {
			wrap.BorderWidth(1).BorderColor(tc.FocusPaneRing)
		}
		wrap.Children(func() {
			inner()
			if zone != DropZoneNone {
				renderDropZoneOverlay(c, tc, zone)
			}
		})
	}

	primaryID := ""
	if a.Agent != nil {
		primaryID = a.Agent.ActiveSessionID
	}

	// Gutter gap between panes (matte backdrop)
	gutter := theme.GutterWidth

	switch {
	case layout == "grid" && len(splitIDs) >= 3:
		// 2×2 Grid (4 full-featured chat panes) with clean inner margins so corners never clip.
		s1 := a.findAgentSessionByID(splitIDs[0])
		s2 := a.findAgentSessionByID(splitIDs[1])
		s3 := a.findAgentSessionByID(splitIDs[2])
		paneW := availW / 2
		ui.Column(c.Key("split-grid-2x2")).Grow(1).FillHeight().Gap(gutter).Background(tc.Gutter).Padding(0, 0, 2, 0).Children(func() {
			ui.Row(c.Key("split-grid-top")).Grow(1).FillWidth().Gap(gutter).Children(func() {
				paneDropWrap("primary", primaryID, true, renderPrimary)
				if s1 != nil {
					paneDropWrap("s1", s1.ID, false, func() { a.renderFullSplitChatPane(c, tc, s1, paneW) })
				}
			})
			ui.Row(c.Key("split-grid-bot")).Grow(1).FillWidth().Gap(gutter).Children(func() {
				if s2 != nil {
					paneDropWrap("s2", s2.ID, false, func() { a.renderFullSplitChatPane(c, tc, s2, paneW) })
				}
				if s3 != nil {
					paneDropWrap("s3", s3.ID, false, func() { a.renderFullSplitChatPane(c, tc, s3, paneW) })
				}
			})
		})

	case (layout == "three" || len(splitIDs) == 2) && len(splitIDs) >= 2:
		// 3-Pane Split: left primary + 2 stacked right panes
		s1 := a.findAgentSessionByID(splitIDs[0])
		s2 := a.findAgentSessionByID(splitIDs[1])
		paneW := availW / 2
		ui.Row(c.Key("split-3pane")).Grow(1).FillHeight().Gap(gutter).Background(tc.Gutter).Children(func() {
			paneDropWrap("primary", primaryID, true, renderPrimary)
			ui.Column(c.Key("split-3pane-right")).Grow(1).FillHeight().Gap(gutter).Children(func() {
				if s1 != nil {
					paneDropWrap("s1", s1.ID, false, func() { a.renderFullSplitChatPane(c, tc, s1, paneW) })
				}
				if s2 != nil {
					paneDropWrap("s2", s2.ID, false, func() { a.renderFullSplitChatPane(c, tc, s2, paneW) })
				}
			})
		})

	default:
		// 2-Pane Side-by-Side (1×2)
		s1 := a.findAgentSessionByID(splitIDs[0])
		paneW := availW / 2
		ui.Row(c.Key("split-side-1x2")).Grow(1).FillHeight().Gap(gutter).Background(tc.Gutter).Children(func() {
			paneDropWrap("primary", primaryID, true, renderPrimary)
			if s1 != nil {
				paneDropWrap("s1", s1.ID, false, func() { a.renderFullSplitChatPane(c, tc, s1, paneW) })
			}
		})
	}
}

// renderFullSplitChatPane renders a split Agent session with 100% visual & functional
// parity with the primary chat pane (tab header with drag-to-split & layout presets,
// full markdown/tool/thinking/changes transcript, action bar, full composer card,
// and Local/SSH + branch + diff-stats foot strip).
func (a *AppUI) renderFullSplitChatPane(c *ui.Context, tc theme.ThemeColors, sess *agent.AgentSession, paneW float32) {
	if sess == nil {
		return
	}
	if a.SplitInputs == nil {
		a.SplitInputs = make(map[string]string)
	}
	statusColor := tc.Ok
	isRunning := sess.Status == "running" || sess.Status == "working" || sess.Status == "streaming"
	if a.sessionNeedsApproval(sess) {
		statusColor = tc.Warn
	} else if isRunning {
		statusColor = tc.Running
	}
	compact := paneW > 0 && paneW < 420

	ui.Column(c.Key("fsplit-" + sess.ID)).Grow(1).FillHeight().Background(tc.Pane).Clip().Children(func() {
		// 36px Flush-Top Tab Header (draggable onto any other pane to swap or re-split!)
		ui.Row(c).Height(WorkspaceTopBarHeight).Padding(0, 8, 0, 0).Gap(4).AlignItems(ui.Center).
			Background(tc.Chrome).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
			spTabTitle := sess.Title
			if sess.ParentSessionID != "" && strings.TrimSpace(sess.WorkerName) != "" {
				spTabTitle = strings.TrimSpace(sess.WorkerName)
			}
			spTab := ui.Row(c.Key("fsp-tab-"+sess.ID)).Height(WorkspaceTopBarHeight).Padding(0, 10).Gap(6).
				MinWidth(80).MaxWidth(210).Shrink(1).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Pane).BorderWidth(0, 1, 0, 0).BorderColor(tc.BorderSubtle).
				Tooltip("Drag tab onto another pane to swap or split")
			spTab.Drag(paneSessionDrag{SessionID: sess.ID, SourcePane: "split:" + sess.ID})
			spTab.Children(func() {
				if !isRunning {
					ui.Box(c).Size(6, 6).Radius(3).Background(statusColor).Shrink(0)
				} else {
					ui.Spinner(c).Size(10, 10).Label("").Shrink(0)
				}
				if sess.AgentType == "internal" || strings.Contains(strings.ToLower(sess.AgentID), "internal") {
					ui.Icon(c, icons.ProviderForgeADE).Width(12).Height(12).Shrink(0)
				} else if lookup := strings.TrimSpace(sess.AgentID + " " + sess.Model); lookup != "" {
					icons.RenderProviderIcon(c, lookup, 12)
				}
				ui.Text(c, spTabTitle).FontSize(12).FontWeight(500).TextColor(tc.Text).MinWidth(0).SingleLine()
			})

			// "+" Pick/switch session or open another split
			pickBtn := ui.Row(c.Key("fsp-pick-"+sess.ID)).Size(24, 24).Radius(6).Shrink(0).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Switch session in this pane")
			if pickBtn.Hovered() {
				pickBtn.Background(tc.Hover)
			}
			pickBtn.Children(func() {
				ui.Icon(c, icons.TablerPlus).Width(13).Height(13).TextColor(tc.TextMuted)
			})
			pickBtn.Menu(func(m *ui.Menu) {
				if a.Agent == nil {
					return
				}
				for _, s := range a.Agent.AllSessions() {
					if s == nil || s.Archived {
						continue
					}
					cand := s
					if m.Item(menuChecked(cand.ID == sess.ID, cand.Title)).Chosen() {
						cur := a.normalizedSplitSessions()
						for i, id := range cur {
							if id == sess.ID {
								cur[i] = cand.ID
								break
							}
						}
						a.SplitSessionIDs = cur
						a.syncSplitLegacyField()
					}
				}
			})

			ui.Box(c).Grow(1).FillHeight().DragWindow()

			// Layout preset switcher (1x2, 3-Pane, 2x2 Grid)
			presetBtn := IconButton(c.Key("fsp-layout-"+sess.ID), tc, icons.TablerLayoutGrid, 13).Shrink(0).Tooltip("Split Layout (1×2 / 3-Pane / 2×2)")
			presetBtn.Menu(func(m *ui.Menu) {
				if m.Item(menuChecked(a.SplitLayout == "side", "Side-by-Side (2 panes)")).Chosen() {
					a.applySplitPreset("side")
				}
				if m.Item(menuChecked(a.SplitLayout == "three", "3-Pane Split")).Chosen() {
					a.applySplitPreset("three")
				}
				if m.Item(menuChecked(a.SplitLayout == "grid", "2×2 Grid (4 panes)")).Chosen() {
					a.applySplitPreset("grid")
				}
				m.Separator()
				if m.Item("Swap with Primary Pane").Chosen() {
					a.swapSplitWithPrimary(sess.ID)
				}
				if m.Item("Close All Splits").Chosen() {
					a.applySplitPreset("")
				}
			})

			// Close this split pane + clean layout exit menu
			if IconButton(c.Key("fsp-close-"+sess.ID), tc, icons.TablerX, 13).Shrink(0).Tooltip("Close this pane (×)").Clicked() {
				a.removeSessionFromSplit(sess.ID)
			}
		})

		// Full Parity Transcript (matches primary Agent Chat styling!)
		a.setupMarkdownOptions(a.Agent, tc)
		lastAssistantID := 0
		for _, msg := range sess.Messages {
			if msg != nil && msg.Role != "user" {
				lastAssistantID = msg.ID
			}
		}

		padH := float32(20)
		if compact {
			padH = 12
		}

		splitScrollKey := "split:" + sess.ID
		if a.SplitScrollStates == nil {
			a.SplitScrollStates = map[string]*ui.ScrollState{}
		}
		splitSS, ok := a.SplitScrollStates[sess.ID]
		if !ok {
			splitSS = &ui.ScrollState{Y: math.MaxFloat32}
			a.SplitScrollStates[sess.ID] = splitSS
		}
		if a.shouldAutoScrollBot(splitScrollKey, splitSS, len(sess.Messages)) {
			splitSS.Y = math.MaxFloat32
		}

		ui.Scroll(c.Key("fsp-scroll-" + sess.ID)).Grow(1).FillWidth().TrackScroll(splitSS).Children(func() {
			ui.Column(c).FillWidth().Padding(14, padH, 12, padH).Gap(10).Children(func() {
				if len(sess.Messages) == 0 {
					ui.Column(c).Center().Padding(40, 16).Gap(4).Children(func() {
						ui.Text(c, sess.Title).FontSize(13.5).FontWeight(600).TextColor(tc.Text)
						ui.Text(c, "Send a message below to work in parallel.").FontSize(11.5).TextColor(tc.TextMuted)
					})
				}

				for _, msg := range sess.Messages {
					if msg == nil {
						continue
					}
					m := msg
					if m.Role == "user" {
						ui.Column(c.Key(fmt.Sprintf("fsp-u-%s-%d", sess.ID, m.ID))).Padding(6, 0, 2, 0).Gap(4).AlignItems(ui.End).Children(func() {
							a.renderUserMessageBubble(c, tc, sess.ID, m, 520)
							renderUserPromptCopyRow(c, tc, fmt.Sprintf("fsp-ucopy-%s-%d", sess.ID, m.ID), m)
						})
						continue
					}
					ui.Column(c.Key(fmt.Sprintf("fsp-a-%s-%d", sess.ID, m.ID))).Padding(4, 0, 6, 0).Gap(6).Children(func() {
						a.renderAssistantResponseCard(c, tc, sess.ID, lastAssistantID, m)

						// Full parity assistant action bar (Copy, Bookmark, Fork, Thumbs, Timestamp)
						if m.Done && (m.Text != "" || len(m.Tools) > 0) {
							ui.Row(c).Gap(6).Padding(2, 0, 0, 0).AlignItems(ui.Center).Children(func() {
								actIcon := func(k string, ic *ui.SVG, tip string, onClick func()) {
									b := ui.Row(c.Key(fmt.Sprintf("fsp-act-%s-%s-%d", k, sess.ID, m.ID))).Size(22, 22).Radius(4).
										AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(tip)
									if b.Hovered() {
										b.Background(tc.Hover)
									}
									b.Children(func() {
										ui.Icon(c, ic).Width(13).Height(13).TextColor(tc.IconMuted)
									})
									if b.Clicked() && onClick != nil {
										onClick()
									}
								}
								actIcon("copy", icons.TablerCopy, "Copy response", func() {
									mygo.Clipboard.WriteText(messagePlainText(m))
									c.AddToast(ui.Toast{Title: "Copied", Type: "success"})
								})
								actIcon("pin", icons.TablerBookmark, "Save to notes", func() {
									a.OpenThreadNotesModal()
								})
								actIcon("fork", icons.TablerGitFork, "Hand off / Fork", func() {
									a.selectAgentSession(sess)
									a.OpenHandoffModal()
								})
								if !m.Timestamp.IsZero() {
									ui.Text(c, m.Timestamp.Format("03:04 PM")).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
								}
							})
						}
					})
				}
			})
		})

		// Full Parity Composer Tray (identical look, controls, and foot strip as primary pane!)
		draft := a.SplitInputs[sess.ID]
		sendSplit := func() {
			prompt := strings.TrimSpace(a.SplitInputs[sess.ID])
			if prompt == "" || a.Agent == nil {
				return
			}
			a.SplitInputs[sess.ID] = ""
			a.requestBotScrollToEnd("split:" + sess.ID)
			_ = a.Agent.MessageWorker(sess.ID, prompt)
		}

		ui.Column(c).Padding(0, padH, 10, padH).Gap(4).Children(func() {
			ui.Column(c.Key("fsp-composer-"+sess.ID)).Radius(theme.RadiusDialog).
				Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Input).
				Padding(4, 4, 6, 4).Gap(2).Children(func() {
				// Row 1: Prompt Textarea
				ui.Row(c).Padding(10, 12, 4, 12).Children(func() {
					in := ui.TextAreaBase(c.Key("fsp-in-"+sess.ID), &draft).Lines(1, 6).
						Placeholder("Ask anything, @ threads or files, $ skills, or / commands").Grow(1)
					a.SplitInputs[sess.ID] = draft
					in.OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter && k.Mods == 0 {
							sendSplit()
							k.SetText("")
							return true
						}
						return false
					})
				})

				// Row 2: Full matching toolbar (+, Permission, Model, Effort, Voice, Send/Stop)
				ui.Row(c).Padding(2, 8, 4, 8).Gap(6).AlignItems(ui.Center).Children(func() {
					// Attach (+)
					attBtn := ui.Row(c.Key("fsp-att-"+sess.ID)).Size(26, 26).Radius(7).
						Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.BorderSubtle).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Attach context")
					if attBtn.Hovered() {
						attBtn.Background(tc.Hover)
					}
					attBtn.Children(func() {
						ui.Icon(c, icons.TablerPlus).Width(12).Height(12).TextColor(tc.IconMuted)
					})

					// Permission badge
					modeLabel := "Code"
					modeColor := tc.TextMuted
					if a.Agent != nil {
						switch a.Agent.ExecutionMode {
						case agent.ModeBypass:
							modeLabel = "Full access"
							modeColor = tc.FullAccess
						case agent.ModePlan:
							modeLabel = "Plan"
							modeColor = tc.Running
						case agent.ModeAsk:
							modeLabel = "Ask"
						}
					}
					permRow := ui.Row(c.Key("fsp-perm-"+sess.ID)).Height(26).Radius(7).Padding(0, 7).Gap(4).
						Shrink(0).AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Permission: " + modeLabel)
					if compact {
						permRow.Width(26).Padding(0, 0).Justify(ui.Center)
					}
					if permRow.Hovered() {
						permRow.Background(tc.Hover)
					}
					permRow.Children(func() {
						ui.Icon(c, icons.TablerShieldCheck).Width(13).Height(13).TextColor(modeColor).Shrink(0)
						if !compact {
							ui.Text(c, modeLabel).FontSize(11.5).FontWeight(500).TextColor(modeColor).SingleLine()
							ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.TextMuted)
						}
					})
					if permRow.Clicked() && a.Agent != nil {
						switch a.Agent.ExecutionMode {
						case agent.ModeBypass:
							a.Agent.ExecutionMode = agent.ModeCode
						case agent.ModeCode:
							a.Agent.ExecutionMode = agent.ModePlan
						case agent.ModePlan:
							a.Agent.ExecutionMode = agent.ModeAsk
						default:
							a.Agent.ExecutionMode = agent.ModeBypass
						}
					}

					ui.Box(c).Grow(1)

					// Provider icon + model picker
					modelBtn := ui.Row(c.Key("fsp-model-"+sess.ID)).Height(26).Radius(7).Padding(0, 7).Gap(5).
						MinWidth(0).Shrink(1).AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Switch Model")
					if modelBtn.Hovered() {
						modelBtn.Background(tc.Hover)
					}
					modelBtn.Children(func() {
						if sess.AgentType == "internal" || strings.Contains(strings.ToLower(sess.AgentID), "internal") {
							ui.Icon(c, icons.ProviderForgeADE).Width(12).Height(12).Shrink(0)
						} else if lookup := strings.TrimSpace(sess.AgentID + " " + sess.Model); lookup != "" {
							icons.RenderProviderIcon(c, lookup, 12)
						}
						if !compact {
							if mLbl := shortModelLabel(sess.Model); mLbl != "" {
								ui.Text(c, mLbl).FontSize(11.5).FontWeight(500).TextColor(tc.Text).MaxWidth(130).SingleLine()
							}
							ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.TextMuted)
						}
					})
					if modelBtn.Clicked() {
						a.selectAgentSession(sess)
						a.ShowModelPalette = true
						a.ModelSearchQuery = ""
						if sess != nil && sess.AgentID != "" {
							a.SelectedHarnessID = sess.AgentID
						}
					}

					// Reasoning effort chip
					if !compact && a.Agent != nil {
						effLbl := "Med"
						switch a.Agent.ReasoningEffort {
						case agent.EffortLow:
							effLbl = "Low"
						case agent.EffortHigh:
							effLbl = "High"
						}
						effBtn := ui.Row(c.Key("fsp-eff-"+sess.ID)).Height(24).Radius(6).Padding(0, 7).Gap(3).
							Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.BorderSubtle).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Reasoning effort")
						effBtn.Children(func() {
							ui.Text(c, effLbl).FontSize(10.5).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
							ui.Icon(c, icons.TablerChevronDown).Width(9).Height(9).TextColor(tc.TextMuted)
						})
						effBtn.Menu(func(m *ui.Menu) {
							for _, lvl := range []struct {
								id    agent.ReasoningEffort
								label string
							}{
								{agent.EffortLow, "Low"},
								{agent.EffortMedium, "Medium"},
								{agent.EffortHigh, "High"},
							} {
								l := lvl
								if m.Item(menuChecked(a.Agent.ReasoningEffort == l.id, l.label)).Chosen() {
									a.Agent.SetReasoningEffort(l.id)
								}
							}
						})
					}

					// Send / Stop circular button
					if isRunning {
						stopBtn := ui.Row(c.Key("fsp-stop-"+sess.ID)).Size(28, 28).Radius(14).Shrink(0).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
							Background(tc.DangerBg).BorderWidth(1).BorderColor(tc.Danger.Alpha(0.4))
						stopBtn.Children(func() {
							ui.Icon(c, icons.TablerSquare).Width(10).Height(10).TextColor(tc.Danger)
						})
						if stopBtn.Clicked() {
							a.Agent.StopWorker(sess.ID)
						}
					} else {
						sendBtn := ui.Row(c.Key("fsp-send-"+sess.ID)).Size(28, 28).Radius(14).Shrink(0).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
							Background(tc.ToolbarControl)
						if strings.TrimSpace(draft) != "" {
							sendBtn.Background(tc.Accent)
						}
						sendBtn.Children(func() {
							fg := tc.IconMuted
							if strings.TrimSpace(draft) != "" {
								fg = tc.AccentForeground
							}
							ui.Icon(c, icons.TablerArrowUp).Width(14).Height(14).TextColor(fg)
						})
						if sendBtn.Clicked() {
							sendSplit()
						}
					}
				})

				// Foot strip (Local/SSH · branch · N files +A -D) matching primary composer!
				dirtyFiles, adds, dels := a.gitDirtySummary()
				branchLbl := sess.WorktreeBranch
				if branchLbl == "" && a.Git != nil {
					snap := a.Git.Snapshot()
					wsRoot := a.activeWorkspaceRoot()
					if snap.RootDir == "" || wsRoot == "" || normalizeWorkspaceKey(snap.RootDir) == normalizeWorkspaceKey(wsRoot) {
						branchLbl = snap.Branch
					}
				}
				if branchLbl == "" {
					branchLbl = "main"
				}
				ui.Row(c).Padding(2, 10, 0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Icon(c, icons.TablerCpu).Width(10).Height(10).TextColor(tc.IconMuted)
						ui.Text(c, "Local").FontSize(10.5).TextColor(tc.TextMuted)
					})
					ui.Row(c).Gap(3).AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Icon(c, icons.TablerGitBranch).Width(10).Height(10).TextColor(tc.IconMuted)
						ui.Text(c, branchLbl).FontSize(10.5).TextColor(tc.TextMuted).MaxWidth(120).SingleLine()
					})
					if dirtyFiles > 0 && !compact {
						ui.Text(c, fmt.Sprintf("%d files", dirtyFiles)).FontSize(10).Font(theme.FontMono).TextColor(tc.TextMuted)
						ui.Text(c, fmt.Sprintf("+%d", adds)).FontSize(10).FontWeight(600).Font(theme.FontMono).TextColor(tc.Ok)
						ui.Text(c, fmt.Sprintf("-%d", dels)).FontSize(10).FontWeight(600).Font(theme.FontMono).TextColor(tc.Danger)
					}
				})
			})
		})
	})
}
