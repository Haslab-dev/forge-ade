package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// deriveSwarmTopicTitle builds a concise, unique, topic-focused title for a
// subagent pane from its first prompt instead of repeating generic persona names.
func deriveSwarmTopicTitle(fallbackName string, messages []subagentMessageSnapshot) string {
	var prompt string
	for _, m := range messages {
		if m.role == "user" && strings.TrimSpace(m.text) != "" {
			prompt = m.text
			break
		}
	}
	if prompt == "" {
		if fallbackName != "" {
			return fallbackName
		}
		return "Worker"
	}

	for _, marker := range []string{"[Persona Instructions]:", "[Structured Output Constraint]:", "<goal_directive>"} {
		if idx := strings.Index(prompt, marker); idx > 0 {
			prompt = prompt[:idx]
		}
	}
	prompt = strings.TrimSpace(prompt)

	project := ""
	for _, tok := range strings.Fields(prompt) {
		clean := strings.Trim(tok, ".,:;!?()[]{}\"'`")
		if strings.HasPrefix(clean, "/Users/") || strings.HasPrefix(clean, "/home/") || strings.HasPrefix(clean, "/") {
			if strings.Count(clean, "/") >= 2 {
				base := filepath.Base(strings.TrimRight(clean, "/"))
				if base != "" && base != "." && base != "/" {
					project = base
					break
				}
			}
		}
	}

	firstLine := prompt
	if nl := strings.IndexByte(firstLine, '\n'); nl > 0 {
		firstLine = firstLine[:nl]
	}
	firstLine = strings.TrimPrefix(firstLine, "Workspace:")
	firstLine = strings.TrimSpace(firstLine)
	if dot := strings.Index(firstLine, ". "); dot > 12 && dot < 60 {
		firstLine = firstLine[:dot]
	}
	if project != "" && strings.HasPrefix(firstLine, "/") {
		rest := strings.TrimSpace(strings.TrimPrefix(prompt, "Workspace:"))
		if sp := strings.IndexAny(rest, ".\n"); sp > 0 && sp+1 < len(rest) {
			firstLine = strings.TrimSpace(rest[sp+1:])
			if nl := strings.IndexByte(firstLine, '\n'); nl > 0 {
				firstLine = firstLine[:nl]
			}
		}
	}

	topic := clampRunes(strings.TrimSpace(firstLine), 38)
	if project != "" && !strings.Contains(strings.ToLower(topic), strings.ToLower(project)) {
		return project + " · " + clampRunes(topic, 26)
	}
	if topic != "" {
		return topic
	}
	return fallbackName
}

// cleanSwarmPromptForDisplay strips verbose schema/persona boilerplate from a
// subagent's opening prompt so the user sees the core task cleanly.
func cleanSwarmPromptForDisplay(raw string) string {
	s := raw
	for _, marker := range []string{"[Persona Instructions]:", "[Structured Output Constraint]:", "<goal_directive>"} {
		if idx := strings.Index(s, marker); idx > 0 {
			s = s[:idx]
		}
	}
	return strings.TrimSpace(s)
}

// formatSwarmMarkdown formats assistant output for markdown.View; if the text
// is raw JSON without fences, pretty-prints it inside a ```json block.
func formatSwarmMarkdown(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
		(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
		var buf bytes.Buffer
		if err := json.Indent(&buf, []byte(trimmed), "", "  "); err == nil {
			return "```json\n" + buf.String() + "\n```"
		}
	}
	return trimmed
}

// buildSubagentChatMessages converts a subagentSnapshot into main-agent
// ChatMessage turns so BSP swarm panes render with renderUserMessageBubble and
// renderAssistantResponseCard (Worked for Xs, Thought, grouped Tools, Markdown).
func buildSubagentChatMessages(sub subagentSnapshot, isRunning bool) []*agent.ChatMessage {
	var out []*agent.ChatMessage
	var curAsst *agent.ChatMessage
	var firstAsstTS, lastAsstTS time.Time
	nextID := 1

	flushAsst := func(done bool) {
		if curAsst == nil {
			return
		}
		curAsst.Done = done
		if !firstAsstTS.IsZero() && !lastAsstTS.IsZero() && lastAsstTS.After(firstAsstTS) {
			curAsst.ThinkingTimeSec = lastAsstTS.Sub(firstAsstTS).Seconds()
		}
		if !done && curAsst.Thinking != "" && curAsst.Text == "" {
			curAsst.IsThinking = true
		}
		out = append(out, curAsst)
		curAsst = nil
		firstAsstTS = time.Time{}
		lastAsstTS = time.Time{}
	}

	for _, msg := range sub.messages {
		if msg.role == "tool" {
			if !msg.timestamp.IsZero() && msg.timestamp.After(lastAsstTS) {
				lastAsstTS = msg.timestamp
			}
			continue
		}
		if msg.role == "user" {
			flushAsst(true)
			promptTxt := cleanSwarmPromptForDisplay(msg.text)
			if promptTxt == "" {
				continue
			}
			out = append(out, &agent.ChatMessage{
				ID:        nextID,
				Role:      "user",
				Text:      promptTxt,
				Done:      true,
				Timestamp: msg.timestamp,
			})
			nextID++
			continue
		}
		if curAsst == nil {
			curAsst = &agent.ChatMessage{
				ID:        nextID,
				Role:      "assistant",
				ShowTools: true,
				Timestamp: msg.timestamp,
			}
			nextID++
			firstAsstTS = msg.timestamp
		}
		if !msg.timestamp.IsZero() && (lastAsstTS.IsZero() || msg.timestamp.After(lastAsstTS)) {
			lastAsstTS = msg.timestamp
		}
		if th := strings.TrimSpace(msg.thinking); th != "" {
			if curAsst.Thinking != "" {
				curAsst.Thinking += "\n\n" + th
			} else {
				curAsst.Thinking = th
			}
		}
		for ti, te := range msg.toolExecs {
			teID := te.id
			if teID == "" {
				teID = fmt.Sprintf("%s-t-%d-%d", sub.id, curAsst.ID, ti)
			}
			curAsst.Tools = append(curAsst.Tools, &agent.ToolExecution{
				ID:       teID,
				ToolName: te.name,
				Command:  te.detail,
				Output:   te.output,
				Status:   te.status,
			})
		}
		if formatted := formatSwarmMarkdown(msg.text); formatted != "" {
			if curAsst.Text != "" {
				curAsst.Text += "\n\n" + formatted
			} else {
				curAsst.Text = formatted
			}
		}
	}
	flushAsst(!isRunning)
	return out
}

type orchSwarmEntry struct {
	ID        string
	Title     string
	Subtitle  string
	Status    string
	IsRunning bool
	Dismissed bool
}

func (a *AppUI) listBotSwarmEntries(parentSessionID string) []orchSwarmEntry {
	if a.Agent == nil || parentSessionID == "" {
		return nil
	}
	var out []orchSwarmEntry
	seen := make(map[string]bool)
	for _, s := range a.Agent.Sessions {
		if s == nil || s.Archived || s.ParentSessionID != parentSessionID {
			continue
		}
		seen[s.ID] = true
		sub := ""
		if s.WorkspacePath != "" {
			sub = filepath.Base(s.WorkspacePath)
		}
		st := s.Status
		if st == "" {
			st = "done"
		}
		out = append(out, orchSwarmEntry{
			ID:        s.ID,
			Title:     s.Title,
			Subtitle:  sub,
			Status:    st,
			IsRunning: st == "running",
			Dismissed: a.OrchestratorDismissedIDs[s.ID],
		})
	}
	for _, sub := range a.snapshotSubagents(parentSessionID) {
		if sub.isHybridWorker || sub.isToolTrace || seen[sub.id] {
			continue
		}
		title := deriveSwarmTopicTitle(sub.name, sub.messages)
		running := subagentRunning(sub.state)
		st := "done"
		if running {
			st = "running"
		}
		out = append(out, orchSwarmEntry{
			ID:        sub.id,
			Title:     title,
			Subtitle:  sub.roleFilter,
			Status:    st,
			IsRunning: running,
			Dismissed: a.OrchestratorDismissedIDs[sub.id],
		})
	}
	return out
}

func (a *AppUI) restoreSwarmPane(id string) {
	if a.OrchestratorDismissedIDs != nil {
		delete(a.OrchestratorDismissedIDs, id)
	}
	if a.OrchestratorManualPinned == nil {
		a.OrchestratorManualPinned = make(map[string]bool)
	}
	a.OrchestratorManualPinned[id] = true
	a.invalidateUI()
}

func (a *AppUI) restoreAllSwarmPanes(parentSessionID string) {
	if a.OrchestratorManualPinned == nil {
		a.OrchestratorManualPinned = make(map[string]bool)
	}
	a.OrchestratorSlideOffset = 0
	for _, e := range a.listBotSwarmEntries(parentSessionID) {
		if a.OrchestratorDismissedIDs != nil {
			delete(a.OrchestratorDismissedIDs, e.ID)
		}
		a.OrchestratorManualPinned[e.ID] = true
	}
	a.invalidateUI()
}

type orchBSPData struct {
	ParentID   string
	OrderedIDs []string
	Workers    map[string]*agent.AgentSession
	Subagents  map[string]subagentSnapshot
}

func (a *AppUI) ensureOrchestratorBSP() *BSPTree {
	if a.OrchestratorBSP == nil {
		a.OrchestratorBSP = NewBSPTree(4)
	}
	if a.OrchestratorWorkerInputs == nil {
		a.OrchestratorWorkerInputs = make(map[string]string)
	}
	if a.OrchestratorDismissedIDs == nil {
		a.OrchestratorDismissedIDs = make(map[string]bool)
	}
	if a.OrchestratorPromptOpen == nil {
		a.OrchestratorPromptOpen = make(map[string]bool)
	}
	if a.OrchestratorRawJSONOpen == nil {
		a.OrchestratorRawJSONOpen = make(map[string]bool)
	}
	if a.OrchestratorDoneAt == nil {
		a.OrchestratorDoneAt = make(map[string]time.Time)
	}
	if a.OrchestratorManualPinned == nil {
		a.OrchestratorManualPinned = make(map[string]bool)
	}
	return a.OrchestratorBSP
}

func (a *AppUI) shouldAutoCollapseWorker(id string, isRunning, needsApproval bool) bool {
	if isRunning || needsApproval {
		delete(a.OrchestratorDoneAt, id)
		return false
	}
	// Never auto-hide or flicker swarm panes inside standalone Bots Detailed view.
	if a.Mode == ModeBots {
		return false
	}
	if !a.OrchestratorAutoCollapseDone || a.OrchestratorManualPinned[id] {
		return false
	}
	doneAt, ok := a.OrchestratorDoneAt[id]
	if !ok {
		a.OrchestratorDoneAt[id] = time.Now()
		time.AfterFunc(3100*time.Millisecond, func() {
			a.invalidateUI()
		})
		return false
	}
	if time.Since(doneAt) >= 3*time.Second {
		a.OrchestratorDismissedIDs[id] = true
		if a.OrchestratorMaximizedID == id {
			a.OrchestratorMaximizedID = ""
		}
		return true
	}
	return false
}

// prepareBotOrchestratorBSP synchronizes the BSP worker tree for ANY active
// session or Dedicated Bot (both hybrid swarm workers and native task subagents).
// Returns non-nil when at least one worker pane should be shown alongside the chat.
func (a *AppUI) prepareBotOrchestratorBSP(c *ui.Context) *orchBSPData {
	if a.Agent == nil {
		return nil
	}
	active := a.Agent.ActiveSession()
	if active == nil {
		if a.OrchestratorBSP != nil {
			a.OrchestratorBSP.Root = nil
		}
		return nil
	}
	// Never leak Bot Swarm panes into Agent Mode.
	if a.Mode == ModeAgent && (active.BotID != "" || (a.Bots != nil && a.Bots.FindByHomeSessionID(active.ID) != nil)) {
		if a.OrchestratorBSP != nil {
			a.OrchestratorBSP.Root = nil
		}
		return nil
	}

	data := &orchBSPData{
		ParentID:  active.ID,
		Workers:   make(map[string]*agent.AgentSession),
		Subagents: make(map[string]subagentSnapshot),
	}

	for _, s := range a.Agent.Sessions {
		if s == nil || s.Archived || s.ParentSessionID != active.ID {
			continue
		}
		data.Workers[s.ID] = s
	}
	for _, sub := range a.snapshotSubagents(active.ID) {
		if sub.isHybridWorker || sub.isToolTrace {
			continue
		}
		if _, dup := data.Workers[sub.id]; !dup {
			data.Subagents[sub.id] = sub
		}
	}

	if len(data.Workers) == 0 && len(data.Subagents) == 0 {
		if a.OrchestratorBSP != nil {
			a.OrchestratorBSP.Root = nil
		}
		return nil
	}

	bsp := a.ensureOrchestratorBSP()
	liveSet := make(map[string]bool, len(data.Workers)+len(data.Subagents))
	ids := make([]string, 0, len(data.Workers)+len(data.Subagents))
	hints := make(map[string]string, len(data.Workers))

	for id, w := range data.Workers {
		liveSet[id] = true
		if a.OrchestratorDismissedIDs[id] {
			continue
		}
		if a.shouldAutoCollapseWorker(id, w.Status == "running", a.sessionNeedsApproval(w)) {
			bsp.RemoveWorker(id)
			continue
		}
		ids = append(ids, id)
		if w.LayoutHint != "" {
			hints[id] = w.LayoutHint
		}
	}
	for id, sub := range data.Subagents {
		liveSet[id] = true
		if a.OrchestratorDismissedIDs[id] {
			continue
		}
		isRunning := subagentRunning(sub.state)
		needsApp := len(sub.pendingTools) > 0
		if a.shouldAutoCollapseWorker(id, isRunning, needsApp) {
			bsp.RemoveWorker(id)
			continue
		}
		ids = append(ids, id)
	}

	// Sort deterministically so Go map iteration never reshuffles/flickers BSP panes every frame.
	sort.SliceStable(ids, func(i, j int) bool {
		var ti, tj time.Time
		if w := data.Workers[ids[i]]; w != nil {
			ti = w.UpdatedAt
		}
		if w := data.Workers[ids[j]]; w != nil {
			tj = w.UpdatedAt
		}
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return ids[i] < ids[j]
	})

	data.OrderedIDs = append([]string(nil), ids...)
	const maxSlidePanes = 4
	if a.OrchestratorSlideOffset < 0 {
		a.OrchestratorSlideOffset = 0
	}
	if a.OrchestratorSlideOffset >= len(ids) {
		a.OrchestratorSlideOffset = 0
	}
	pageIDs := ids
	if len(ids) > maxSlidePanes {
		end := a.OrchestratorSlideOffset + maxSlidePanes
		if end > len(ids) {
			end = len(ids)
		}
		pageIDs = ids[a.OrchestratorSlideOffset:end]
	}

	for _, mounted := range bsp.AllSessionIDs() {
		keep := false
		for _, pid := range pageIDs {
			if mounted == pid {
				keep = true
				break
			}
		}
		if !keep || !liveSet[mounted] {
			bsp.RemoveWorker(mounted)
		}
	}

	winW, winH := c.Size()
	if winW <= 0 {
		winW = 1280
	}
	if winH <= 0 {
		winH = 800
	}
	bsp.SyncWorkers(pageIDs, hints, winW*0.5, winH-80)
	if bsp.Root == nil {
		return nil
	}
	return data
}

// renderBotOrchestratorBSPGrid renders the auto-split BSP worker panes on the
// right side of a Dedicated Bot's chat while parallel workers are active.
func (a *AppUI) renderBotOrchestratorBSPGrid(c *ui.Context, tc theme.ThemeColors, data *orchBSPData) {
	bsp := a.ensureOrchestratorBSP()
	if bsp.Root == nil || data == nil {
		return
	}
	ui.Column(c.Key("orch-bsp-grid")).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Clip().Padding(8).Gap(8).
		Background(tc.Canvas).BorderWidth(0, 0, 0, 1).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
		// Stable Sub-agents Action List header with explicit Open action per worker/subagent.
		if len(data.OrderedIDs) > 0 && a.OrchestratorMaximizedID == "" {
			ui.Column(c.Key("orch-action-list")).FillWidth().Padding(8, 10).Gap(5).Radius(theme.RadiusCardV2).
				Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, icons.TablerCpu).Width(12).Height(12).TextColor(tc.Running)
					ui.Text(c, fmt.Sprintf("SUB-AGENTS (%d)", len(data.OrderedIDs))).FontSize(10).FontWeight(700).
						LetterSpacing(0.6).TextColor(tc.TextMuted).Grow(1)
				})
				maxRows := 6
				if len(data.OrderedIDs) < maxRows {
					maxRows = len(data.OrderedIDs)
				}
				for _, oid := range data.OrderedIDs[:maxRows] {
					id := oid
					name := id
					status := "idle"
					actionDesc := ""
					if w := data.Workers[id]; w != nil {
						if strings.TrimSpace(w.WorkerName) != "" {
							name = strings.TrimSpace(w.WorkerName)
						} else if strings.TrimSpace(w.Title) != "" {
							name = strings.TrimSpace(w.Title)
						}
						status = w.Status
						for j := len(w.Messages) - 1; j >= 0; j-- {
							m := w.Messages[j]
							if m != nil && len(m.Tools) > 0 && m.Tools[len(m.Tools)-1] != nil {
								actionDesc = m.Tools[len(m.Tools)-1].ToolName
								break
							}
						}
					} else if sub, ok := data.Subagents[id]; ok {
						name = sub.name
						status = sub.state
					}
					dotCol := tc.Ok
					if status == "running" || status == "working" || status == "streaming" {
						dotCol = tc.Running
					} else if status == "failed" || status == "error" {
						dotCol = tc.Danger
					}
					ui.Row(c.Key("orch-act-"+id)).Padding(4, 6).Gap(7).Radius(theme.RadiusPillV2).
						AlignItems(ui.Center).Background(tc.Elevated).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
						ui.Box(c).Size(6, 6).Radius(3).Background(dotCol).Shrink(0)
						ui.Text(c, name).FontSize(11).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
						if actionDesc != "" {
							ui.Text(c, actionDesc).FontSize(10).Font(theme.FontMono).TextColor(tc.TextMuted).MaxWidth(120).SingleLine()
						}
						openBtn := ui.Row(c.Key("orch-open-"+id)).Height(20).Padding(0, 8).Radius(5).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.PaneSubtle).
							BorderWidth(1).BorderColor(tc.Border)
						if openBtn.Hovered() {
							openBtn.Background(tc.Hover)
						}
						openBtn.Children(func() {
							ui.Text(c, "Open").FontSize(10).FontWeight(600).TextColor(tc.Text)
						})
						if openBtn.Clicked() {
							a.TaskInspectSessionID = id
							a.TaskInspectSelectedIdx = 0
							a.ShowTaskInspectModal = true
						}
					})
				}
			})
		}
		if len(data.OrderedIDs) > 4 && a.OrchestratorMaximizedID == "" {
			total := len(data.OrderedIDs)
			start := a.OrchestratorSlideOffset + 1
			end := a.OrchestratorSlideOffset + 4
			if end > total {
				end = total
			}
			ui.Row(c.Key("orch-slide-bar")).Height(28).Padding(0, 10).Gap(6).Radius(8).
				AlignItems(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				ui.Icon(c, icons.TablerCpu).Width(12).Height(12).TextColor(tc.IconMuted)
				ui.Text(c, fmt.Sprintf("Swarm · %d–%d of %d", start, end, total)).FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1)

				prevBtn := ui.Row(c.Key("orch-slide-prev")).Height(20).Padding(0, 7).Radius(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
				if a.OrchestratorSlideOffset == 0 {
					prevBtn.Opacity(0.45)
				} else if prevBtn.Hovered() {
					prevBtn.Background(tc.Text.Alpha(0.06))
				}
				prevBtn.Children(func() {
					ui.Text(c, "‹ Prev").FontSize(10.5).TextColor(tc.Text)
				})
				if prevBtn.Clicked() && a.OrchestratorSlideOffset > 0 {
					a.OrchestratorSlideOffset -= 4
					if a.OrchestratorSlideOffset < 0 {
						a.OrchestratorSlideOffset = 0
					}
				}

				nextBtn := ui.Row(c.Key("orch-slide-next")).Height(20).Padding(0, 7).Radius(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
				if end >= total {
					nextBtn.Opacity(0.45)
				} else if nextBtn.Hovered() {
					nextBtn.Background(tc.Text.Alpha(0.06))
				}
				nextBtn.Children(func() {
					ui.Text(c, "Next ›").FontSize(10.5).TextColor(tc.Text)
				})
				if nextBtn.Clicked() && end < total {
					a.OrchestratorSlideOffset += 4
				}
			})
		}
		if a.OrchestratorMaximizedID != "" {
			if w, ok := data.Workers[a.OrchestratorMaximizedID]; ok && w != nil {
				a.renderOrchestratorSessionLeaf(c, tc, &BSPNode{TabSessionIDs: []string{w.ID}, ActiveTabID: w.ID}, data, w, "max")
				return
			}
			if sub, ok := data.Subagents[a.OrchestratorMaximizedID]; ok {
				a.renderOrchestratorSubagentLeaf(c, tc, &BSPNode{TabSessionIDs: []string{sub.id}, ActiveTabID: sub.id}, data, sub, "max")
				return
			}
			a.OrchestratorMaximizedID = ""
		}
		a.renderOrchestratorBSPNode(c, tc, bsp.Root, data, "root")
	})
}

func (a *AppUI) renderOrchestratorBSPNode(c *ui.Context, tc theme.ThemeColors, node *BSPNode, data *orchBSPData, keyPath string) {
	if node == nil {
		return
	}
	if node.isLeaf() {
		a.renderOrchestratorWorkerLeaf(c, tc, node, data, keyPath)
		return
	}
	if node.Axis == BSPSplitVertical {
		ui.Row(c.Key("bsp-v-" + keyPath)).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Gap(8).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Clip().Children(func() {
				a.renderOrchestratorBSPNode(c, tc, node.Left, data, keyPath+"L")
			})
			ui.Box(c).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Clip().Children(func() {
				a.renderOrchestratorBSPNode(c, tc, node.Right, data, keyPath+"R")
			})
		})
		return
	}
	ui.Column(c.Key("bsp-h-" + keyPath)).Grow(1).MinWidth(0).MinHeight(0).FillWidth().Gap(8).AlignItems(ui.Stretch).Children(func() {
		ui.Box(c).Grow(1).MinWidth(0).MinHeight(0).FillWidth().Clip().Children(func() {
			a.renderOrchestratorBSPNode(c, tc, node.Left, data, keyPath+"T")
		})
		ui.Box(c).Grow(1).MinWidth(0).MinHeight(0).FillWidth().Clip().Children(func() {
			a.renderOrchestratorBSPNode(c, tc, node.Right, data, keyPath+"B")
		})
	})
}

func (a *AppUI) renderOrchestratorWorkerLeaf(c *ui.Context, tc theme.ThemeColors, leaf *BSPNode, data *orchBSPData, keyPath string) {
	if len(leaf.TabSessionIDs) == 0 || data == nil {
		return
	}
	activeID := leaf.ActiveTabID
	if activeID == "" {
		activeID = leaf.TabSessionIDs[0]
	}
	if w, ok := data.Workers[activeID]; ok && w != nil {
		a.renderOrchestratorSessionLeaf(c, tc, leaf, data, w, keyPath)
		return
	}
	if sub, ok := data.Subagents[activeID]; ok {
		a.renderOrchestratorSubagentLeaf(c, tc, leaf, data, sub, keyPath)
	}
}

func (a *AppUI) renderOrchestratorLeafTabs(c *ui.Context, tc theme.ThemeColors, leaf *BSPNode, data *orchBSPData, activeID string) {
	if len(leaf.TabSessionIDs) <= 1 {
		return
	}
	ui.Row(c).Height(28).Padding(0, 8).Gap(4).AlignItems(ui.Center).
		Background(tc.SurfaceRaised).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		for _, tid := range leaf.TabSessionIDs {
			lbl := tid
			if w, ok := data.Workers[tid]; ok && w != nil && w.Title != "" {
				lbl = w.Title
			} else if sub, ok := data.Subagents[tid]; ok {
				lbl = deriveSwarmTopicTitle(sub.name, sub.messages)
			}
			isTabActive := tid == activeID
			tabBtn := ui.Row(c.Key("orch-ltab-"+tid)).Height(20).Radius(5).Padding(0, 8).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if isTabActive {
				tabBtn.Background(tc.Accent.Alpha(0.18))
			}
			tabBtn.Children(func() {
				col := tc.TextMuted
				if isTabActive {
					col = tc.Accent
				}
				ui.Text(c, lbl).FontSize(10).FontWeight(600).TextColor(col).SingleLine()
			})
			if tabBtn.Clicked() {
				leaf.ActiveTabID = tid
			}
		}
	})
}

// renderCollapsibleTaskPrompt renders the worker's opening prompt as a compact
// 1-line bar once the worker has started responding, keeping screen focus on output.
func (a *AppUI) renderCollapsibleTaskPrompt(c *ui.Context, tc theme.ThemeColors, id, promptTxt string, autoCollapse bool) {
	if strings.TrimSpace(promptTxt) == "" {
		return
	}
	open, hasPref := a.OrchestratorPromptOpen[id]
	if !hasPref {
		open = !autoCollapse
	}
	preview := promptTxt
	if nl := strings.IndexByte(preview, '\n'); nl > 0 {
		preview = preview[:nl]
	}
	preview = clampRunes(strings.TrimSpace(preview), 64)

	ui.Column(c.Key("orch-ptog-" + id)).FillWidth().Radius(7).
		Background(tc.SurfaceRaised.Alpha(0.6)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.55)).Children(func() {
		hdr := ui.Row(c.Key("orch-phdr-"+id)).Height(26).Padding(0, 9).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		hdr.Children(func() {
			chev := icons.TablerChevronRight
			if open {
				chev = icons.TablerChevronDown
			}
			ui.Icon(c, chev).Width(11).Height(11).TextColor(tc.IconMuted).Shrink(0)
			ui.Text(c, "Task prompt").FontSize(10.5).FontWeight(600).TextColor(tc.TextMuted).Shrink(0)
			if !open {
				ui.Text(c, preview).FontSize(10.5).TextColor(tc.TextMuted.Alpha(0.8)).Grow(1).MinWidth(0).SingleLine()
			}
		})
		if hdr.Clicked() {
			a.OrchestratorPromptOpen[id] = !open
		}
		if open {
			ui.Box(c).Padding(4, 10, 8, 10).Children(func() {
				ui.Text(c, promptTxt).FontSize(11).TextColor(tc.Text)
			})
		}
	})
}

// extractSwarmJSONSummary parses a raw JSON response (with or without ```json fences)
// and returns key summary fields for a compact visual card above the raw JSON.
func extractSwarmJSONSummary(raw string) (status string, exitCode *int, summary string, hasSummary bool) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```json") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	} else if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	}
	if !strings.HasPrefix(s, "{") {
		return "", nil, "", false
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil || len(m) == 0 {
		return "", nil, "", false
	}
	if v, ok := m["status"].(string); ok {
		status = v
	}
	if v, ok := m["exit_code"].(float64); ok {
		ec := int(v)
		exitCode = &ec
	}
	for _, k := range []string{"summary", "purpose_summary", "git_status_summary", "git_summary", "project_type"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			summary = strings.TrimSpace(v)
			break
		}
	}
	return status, exitCode, summary, status != "" || exitCode != nil || summary != ""
}

// renderJSONSummaryCard renders a compact status/summary card above raw JSON
// output when the worker reports structured JSON.
func (a *AppUI) renderJSONSummaryCard(c *ui.Context, tc theme.ThemeColors, id, rawText string) bool {
	status, exitCode, summary, ok := extractSwarmJSONSummary(rawText)
	if !ok {
		return false
	}
	ui.Column(c.Key("orch-jsum-"+id)).FillWidth().Padding(8, 10).Gap(5).Radius(8).
		Background(tc.SurfaceRaised.Alpha(0.75)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			if status != "" {
				col := tc.Success
				if strings.EqualFold(status, "fail") || strings.EqualFold(status, "error") {
					col = tc.Error
				}
				Badge(c, tc, strings.ToUpper(status), col)
			}
			if exitCode != nil {
				col := tc.Success
				if *exitCode != 0 {
					col = tc.Error
				}
				Badge(c, tc, fmt.Sprintf("exit %d", *exitCode), col)
			}
			ui.Box(c).Grow(1)
			rawOpen := a.OrchestratorRawJSONOpen[id]
			tog := ui.Row(c.Key("orch-rawtog-"+id)).Height(20).Radius(4).Padding(0, 6).Gap(3).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Surface).
				BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
			tog.Children(func() {
				lbl := "Raw JSON ▸"
				if rawOpen {
					lbl = "Raw JSON ▾"
				}
				ui.Text(c, lbl).FontSize(10).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
			})
			if tog.Clicked() {
				a.OrchestratorRawJSONOpen[id] = !rawOpen
			}
		})
		if summary != "" {
			ui.Text(c, summary).FontSize(11.5).TextColor(tc.Text)
		}
	})
	return true
}

func (a *AppUI) renderOrchestratorSessionLeaf(c *ui.Context, tc theme.ThemeColors, leaf *BSPNode, data *orchBSPData, w *agent.AgentSession, keyPath string) {
	needsApproval := a.sessionNeedsApproval(w)
	isRunning := w.Status == "running"
	isHighlighted := a.OrchestratorHighlightedID == w.ID

	borderCol := tc.Border.Alpha(0.75)
	borderW := float32(1)
	if isHighlighted {
		borderCol = tc.Accent
		borderW = 1.5
	} else if needsApproval {
		borderCol = tc.Warning
		borderW = 1.5
	} else if isRunning {
		borderCol = tc.Accent.Alpha(0.6)
		borderW = 1.5
	}

	ui.Column(c.Key("orch-leaf-" + keyPath + "-" + w.ID)).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Radius(10).Clip().
		Background(tc.Surface).BorderWidth(borderW).BorderColor(borderCol).Children(func() {
		a.renderOrchestratorLeafTabs(c, tc, leaf, data, w.ID)

		// Worker HUD Header (clean single-line, no squished/wrapping badges)
		ui.Row(c).Height(32).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			Background(tc.SurfaceRaised).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
			if w.BotID != "" && a.Bots != nil {
				if bot := a.Bots.Get(w.BotID); bot != nil {
					a.renderBotAvatar(c, tc, bot, 16, 4)
				}
			} else {
				ui.Icon(c, icons.TablerCpu).Width(12).Height(12).TextColor(tc.IconMuted).Shrink(0)
			}

			ui.Text(c, w.Title).FontSize(11.5).FontWeight(600).TextColor(tc.Text).
				Tooltip(w.Title).Grow(1).MinWidth(0).SingleLine()

			if mLbl := shortModelLabel(w.Model); mLbl != "" {
				ui.Text(c, clampRunes(mLbl, 14)).FontSize(10).TextColor(tc.TextMuted).SingleLine().Shrink(0)
			}

			dotCol := tc.Success
			stLbl := "DONE"
			if needsApproval {
				dotCol = tc.Warning
				stLbl = "ASK"
			} else if isRunning {
				dotCol = tc.Accent
				stLbl = "RUN"
			} else if w.Status == "error" {
				dotCol = tc.Error
				stLbl = "ERR"
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
				ui.Text(c, stLbl).FontSize(9.5).FontWeight(600).TextColor(dotCol).SingleLine()
			})

			if isRunning {
				stopBtn := ui.Row(c.Key("orch-stop-"+w.ID)).Height(22).Radius(5).Padding(0, 7).Gap(4).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Error.Alpha(0.14)).
					BorderWidth(1).BorderColor(tc.Error.Alpha(0.4)).Shrink(0)
				stopBtn.Children(func() {
					ui.Icon(c, icons.TablerPlayerStop).Width(10).Height(10).TextColor(tc.Error)
					ui.Text(c, "Stop").FontSize(10).FontWeight(600).TextColor(tc.Error).SingleLine()
				})
				if stopBtn.Clicked() && a.Agent != nil {
					a.Agent.StopWorker(w.ID)
				}
			} else {
				if w.WorktreeBranch != "" {
					mergeBtn := ui.Row(c.Key("orch-merge-"+w.ID)).Height(22).Radius(5).Padding(0, 7).Gap(4).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Success.Alpha(0.14)).
						BorderWidth(1).BorderColor(tc.Success.Alpha(0.4)).Shrink(0)
					mergeBtn.Children(func() {
						ui.Icon(c, icons.TablerGitMerge).Width(10).Height(10).TextColor(tc.Success)
						ui.Text(c, "Merge").FontSize(10).FontWeight(600).TextColor(tc.Success).SingleLine()
					})
					if mergeBtn.Clicked() && a.Agent != nil {
						out, err := a.Agent.MergeWorkerWorktree(w.ID)
						if err != nil {
							a.queueToast(ui.Toast{Title: "Merge Failed", Description: err.Error(), Type: "error"})
						} else {
							a.queueToast(ui.Toast{Title: "Worktree Merged", Description: out, Type: "success"})
						}
					}
				}
				if IconButton(c, tc, icons.TablerRefresh, 12).Tooltip("Retry worker").Clicked() && a.Agent != nil {
					for _, msg := range w.Messages {
						if msg != nil && msg.Role == "user" && strings.TrimSpace(msg.Text) != "" {
							_ = a.Agent.MessageWorker(w.ID, msg.Text)
							break
						}
					}
				}
			}

			maxIcon := icons.TablerMaximize2
			maxTip := "Maximize pane"
			if a.OrchestratorMaximizedID == w.ID {
				maxIcon = icons.TablerMinimize2
				maxTip = "Restore grid"
			}
			if IconButton(c, tc, maxIcon, 12).Tooltip(maxTip).Clicked() {
				if a.OrchestratorMaximizedID == w.ID {
					a.OrchestratorMaximizedID = ""
				} else {
					a.OrchestratorMaximizedID = w.ID
				}
			}

			if IconButton(c, tc, icons.TablerX, 12).Tooltip("Collapse pane").Clicked() {
				if a.OrchestratorMaximizedID == w.ID {
					a.OrchestratorMaximizedID = ""
				}
				a.OrchestratorDismissedIDs[w.ID] = true
				a.ensureOrchestratorBSP().RemoveWorker(w.ID)
			}
		})

		// Worker Live Stream
		a.setupMarkdownOptions(a.Agent, tc)
		lastAsstID := 0
		hasAssistant := false
		for _, msg := range w.Messages {
			if msg != nil && msg.Role != "user" {
				lastAsstID = msg.ID
				hasAssistant = true
			}
		}
		ui.Scroll(c.Key("orch-wscroll-" + w.ID)).Grow(1).Children(func() {
			ui.Column(c).Padding(10, 12, 12, 12).Gap(6).Children(func() {
				firstUser := true
				for _, msg := range w.Messages {
					if msg == nil {
						continue
					}
					if msg.Role == "user" {
						if firstUser {
							firstUser = false
							a.renderCollapsibleTaskPrompt(c, tc, w.ID, cleanSwarmPromptForDisplay(msg.Text), hasAssistant || !isRunning)
						} else {
							ui.Column(c.Key(fmt.Sprintf("orch-wu-%s-%d", w.ID, msg.ID))).Padding(3, 0).AlignItems(ui.End).Children(func() {
								a.renderUserMessageBubble(c, tc, w.ID, msg, 360)
							})
						}
					} else {
						ui.Column(c.Key(fmt.Sprintf("orch-wa-%s-%d", w.ID, msg.ID))).Padding(3, 0).Children(func() {
							a.renderAssistantResponseCard(c, tc, w.ID, lastAsstID, msg)
						})
					}
				}
			})
		})

		// Inline Worker Steer / Follow-up Input
		draft := a.OrchestratorWorkerInputs[w.ID]
		sendWorker := func() {
			txt := strings.TrimSpace(a.OrchestratorWorkerInputs[w.ID])
			if txt == "" || a.Agent == nil {
				return
			}
			a.OrchestratorWorkerInputs[w.ID] = ""
			_ = a.Agent.MessageWorker(w.ID, txt)
		}
		ui.Box(c).Padding(6, 8).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				in := ui.TextInputBase(c.Key("orch-win-"+w.ID), &draft).Placeholder("Steer or reply to " + w.Title + "…").Grow(1)
				if in.Changed() {
					a.OrchestratorWorkerInputs[w.ID] = draft
				}
				if in.Submitted() {
					a.OrchestratorWorkerInputs[w.ID] = draft
					sendWorker()
				}
				sendBtn := ui.Row(c.Key("orch-wsend-"+w.ID)).Size(24, 24).Radius(12).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
					Background(tc.MessageAction)
				sendBtn.Children(func() {
					ui.Icon(c, icons.TablerArrowUp).Width(12).Height(12).TextColor(tc.MessageActionForeground)
				})
				if sendBtn.Clicked() {
					a.OrchestratorWorkerInputs[w.ID] = draft
					sendWorker()
				}
			})
		})
	})
}

func (a *AppUI) renderOrchestratorSubagentLeaf(c *ui.Context, tc theme.ThemeColors, leaf *BSPNode, data *orchBSPData, sub subagentSnapshot, keyPath string) {
	isRunning := subagentRunning(sub.state)
	needsApproval := len(sub.pendingTools) > 0

	isHighlighted := a.OrchestratorHighlightedID == sub.id

	borderCol := tc.Border.Alpha(0.75)
	borderW := float32(1)
	if isHighlighted {
		borderCol = tc.Accent
		borderW = 1.5
	} else if needsApproval {
		borderCol = tc.Warning
		borderW = 1.5
	} else if isRunning {
		borderCol = tc.Accent.Alpha(0.6)
		borderW = 1.5
	}

	title := deriveSwarmTopicTitle(sub.name, sub.messages)

	ui.Column(c.Key("orch-sleaf-" + keyPath + "-" + sub.id)).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Radius(10).Clip().
		Background(tc.Surface).BorderWidth(borderW).BorderColor(borderCol).Children(func() {
		a.renderOrchestratorLeafTabs(c, tc, leaf, data, sub.id)

		// Subagent HUD Header (clean single-line)
		ui.Row(c).Height(32).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			Background(tc.SurfaceRaised).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
			ui.Icon(c, icons.TablerCpu).Width(12).Height(12).TextColor(tc.IconMuted).Shrink(0)
			ui.Text(c, title).FontSize(11.5).FontWeight(600).TextColor(tc.Text).
				Tooltip(title).Grow(1).MinWidth(0).SingleLine()
			if mLbl := shortModelLabel(sub.model); mLbl != "" {
				ui.Text(c, clampRunes(mLbl, 14)).FontSize(10).TextColor(tc.TextMuted).SingleLine().Shrink(0)
			}
			dotCol := tc.Success
			stLbl := "DONE"
			if needsApproval {
				dotCol = tc.Warning
				stLbl = "ASK"
			} else if isRunning {
				dotCol = tc.Accent
				stLbl = "RUN"
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
				ui.Text(c, stLbl).FontSize(9.5).FontWeight(600).TextColor(dotCol).SingleLine()
			})

			if isRunning {
				stopBtn := ui.Row(c.Key("orch-sstop-"+sub.id)).Height(22).Radius(5).Padding(0, 7).Gap(4).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Error.Alpha(0.14)).
					BorderWidth(1).BorderColor(tc.Error.Alpha(0.4)).Shrink(0)
				stopBtn.Children(func() {
					ui.Icon(c, icons.TablerPlayerStop).Width(10).Height(10).TextColor(tc.Error)
					ui.Text(c, "Stop").FontSize(10).FontWeight(600).TextColor(tc.Error).SingleLine()
				})
				if stopBtn.Clicked() && a.Agent != nil {
					a.Agent.StopSubagent(data.ParentID, sub.id)
				}
			}

			maxIcon := icons.TablerMaximize2
			maxTip := "Maximize pane"
			if a.OrchestratorMaximizedID == sub.id {
				maxIcon = icons.TablerMinimize2
				maxTip = "Restore grid"
			}
			if IconButton(c, tc, maxIcon, 12).Tooltip(maxTip).Clicked() {
				if a.OrchestratorMaximizedID == sub.id {
					a.OrchestratorMaximizedID = ""
				} else {
					a.OrchestratorMaximizedID = sub.id
				}
			}

			if IconButton(c, tc, icons.TablerX, 12).Tooltip("Collapse pane").Clicked() {
				if a.OrchestratorMaximizedID == sub.id {
					a.OrchestratorMaximizedID = ""
				}
				a.OrchestratorDismissedIDs[sub.id] = true
				a.ensureOrchestratorBSP().RemoveWorker(sub.id)
			}
		})

		// Approval bar when subagent is paused on a dangerous tool
		if needsApproval && a.Engine != nil && a.Engine.AgentMgr != nil {
			ui.Row(c).Padding(8, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Warning.Alpha(0.12)).BorderWidth(0, 0, 1, 0).BorderColor(tc.Warning.Alpha(0.4)).Children(func() {
				ui.Text(c, "Approval: "+sub.pendingTools[0].name).FontSize(11).FontWeight(600).TextColor(tc.Warning).Grow(1).SingleLine()
				accBtn := ui.Row(c.Key("orch-sacc-"+sub.id)).Height(22).Radius(5).Padding(0, 8).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Success)
				accBtn.Children(func() {
					ui.Text(c, "Accept").FontSize(10).FontWeight(600).TextColor(tc.AccentForeground)
				})
				if accBtn.Clicked() {
					_ = a.Engine.AgentMgr.RespondApproval(context.Background(), sub.id, true, false)
				}
				rejBtn := ui.Row(c.Key("orch-srej-"+sub.id)).Height(22).Radius(5).Padding(0, 8).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Error.Alpha(0.18))
				rejBtn.Children(func() {
					ui.Text(c, "Reject").FontSize(10).FontWeight(600).TextColor(tc.Error)
				})
				if rejBtn.Clicked() {
					_ = a.Engine.AgentMgr.RespondApproval(context.Background(), sub.id, false, false)
				}
			})
		}

		// Live subagent messages rendered with the exact same main-agent components
		// (collapsible Task prompt + renderAssistantResponseCard + mini JSON summary card).
		a.setupMarkdownOptions(a.Agent, tc)
		chatMsgs := buildSubagentChatMessages(sub, isRunning)
		lastAsstID := 0
		hasAssistant := false
		for _, cm := range chatMsgs {
			if cm != nil && cm.Role != "user" {
				lastAsstID = cm.ID
				hasAssistant = true
			}
		}
		ui.Scroll(c.Key("orch-sscroll-" + sub.id)).Grow(1).Children(func() {
			ui.Column(c).Padding(10, 12, 12, 12).Gap(8).Children(func() {
				for _, cm := range chatMsgs {
					if cm == nil {
						continue
					}
					if cm.Role == "user" {
						a.renderCollapsibleTaskPrompt(c, tc, sub.id, cm.Text, hasAssistant || !isRunning)
					} else {
						displayMsg := cm
						if a.renderJSONSummaryCard(c, tc, sub.id, cm.Text) && !a.OrchestratorRawJSONOpen[sub.id] {
							clone := *cm
							clone.Text = ""
							displayMsg = &clone
						}
						ui.Column(c.Key(fmt.Sprintf("orch-sa-%s-%d", sub.id, cm.ID))).Padding(3, 0).Children(func() {
							a.renderAssistantResponseCard(c, tc, sub.id, lastAsstID, displayMsg)
						})
					}
				}
			})
		})
	})
}
