package ui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	mygoeditor "github.com/egoist/mygo/ui/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func summarizeTools(tools []*agent.ToolExecution) (string, bool, bool) {
	commands, reads, edits, searches, skills, mcps, designs, others := 0, 0, 0, 0, 0, 0, 0, 0
	hasRunning := false
	hasFailed := false

	for _, t := range tools {
		if t.Status == "running" {
			hasRunning = true
		}
		if t.Status == "failed" || strings.Contains(t.Output, "<tool_use_error>") {
			hasFailed = true
		}

		n := strings.ToLower(t.ToolName)
		switch {
		case strings.Contains(n, "skill"):
			skills++
		case strings.HasPrefix(n, "mcp__") || strings.HasPrefix(n, "mcp_") || strings.Contains(n, "mcp"):
			mcps++
		case strings.Contains(n, "deck") || strings.Contains(n, "motion") || strings.Contains(n, "opendesign") || strings.Contains(n, "open-design") || strings.Contains(n, "forge-design"):
			designs++
		case strings.Contains(n, "bash") || strings.Contains(n, "shell") || strings.Contains(n, "command") || strings.Contains(n, "exec") || strings.Contains(n, "terminal") || strings.Contains(n, "run_command"):
			commands++
		case strings.Contains(n, "read") || strings.Contains(n, "view") || strings.Contains(n, "cat"):
			reads++
		case strings.Contains(n, "edit") || strings.Contains(n, "write") || strings.Contains(n, "patch") || strings.Contains(n, "create"):
			edits++
		case strings.Contains(n, "search") || strings.Contains(n, "grep") || strings.Contains(n, "find") || strings.Contains(n, "glob"):
			searches++
		default:
			others++
		}
	}

	var parts []string
	if skills > 0 {
		if skills == 1 {
			parts = append(parts, "Loaded 1 skill")
		} else {
			parts = append(parts, fmt.Sprintf("Loaded %d skills", skills))
		}
	}
	if mcps > 0 {
		if mcps == 1 {
			parts = append(parts, "Ran 1 MCP tool")
		} else {
			parts = append(parts, fmt.Sprintf("Ran %d MCP tools", mcps))
		}
	}
	if designs > 0 {
		parts = append(parts, "Generated design block")
	}
	if commands > 0 {
		if commands == 1 {
			parts = append(parts, "Ran 1 command")
		} else {
			parts = append(parts, fmt.Sprintf("Ran %d commands", commands))
		}
	}
	if reads > 0 {
		if reads == 1 {
			parts = append(parts, "Read 1 file")
		} else {
			parts = append(parts, fmt.Sprintf("Read %d files", reads))
		}
	}
	if edits > 0 {
		if edits == 1 {
			parts = append(parts, "Edited 1 file")
		} else {
			parts = append(parts, fmt.Sprintf("Edited %d files", edits))
		}
	}
	if searches > 0 {
		if searches == 1 {
			parts = append(parts, "Ran 1 search")
		} else {
			parts = append(parts, fmt.Sprintf("Ran %d searches", searches))
		}
	}
	if others > 0 && len(parts) == 0 {
		if others == 1 {
			parts = append(parts, "Executed 1 tool")
		} else {
			parts = append(parts, fmt.Sprintf("Executed %d tools", others))
		}
	}

	summary := strings.Join(parts, " · ")
	if summary == "" {
		summary = fmt.Sprintf("%d tool calls", len(tools))
	}
	return summary, hasRunning, hasFailed
}

func (a *AppUI) tryHandleSlashCommand(trimmed string) bool {
	as := a.Agent
	switch trimmed {
	case "/usage":
		a.openUsageModal()
		as.InputText = ""
		return true
	case "/settings", "/setup":
		a.openSettings()
		as.InputText = ""
		return true
	case "/model":
		a.ShowModelPalette = true
		a.ModelSearchQuery = ""
		as.InputText = ""
		return true
	case "/clear":
		// Shared locked implementation: nils both the session messages and
		// the active alias, resets streaming state, persists async.
		as.ClearConversation()
		as.InputText = ""
		return true
	}
	return false
}

type EditPair struct {
	OldString string
	NewString string
}

type ParsedToolArgs struct {
	Path      string
	Cmd       string
	Content   string
	OldString string
	NewString string
	Query     string
	Edits     []EditPair
}

type toolArgsCacheKey struct {
	toolName string
	command  string
}

var (
	parsedToolArgsMu    sync.RWMutex
	parsedToolArgsCache = make(map[toolArgsCacheKey]ParsedToolArgs, 256)
)

const maxParsedToolArgsEntries = 2048

func parseToolArgsCached(t *agent.ToolExecution) ParsedToolArgs {
	if t == nil {
		return ParsedToolArgs{}
	}
	if p, ok := t.ParsedArgs.(ParsedToolArgs); ok {
		return p
	}
	// ActiveTranscriptSnapshot clones streaming ToolExecution structs each frame
	// before UI reads them, so cache by (ToolName, Command) as well to avoid
	// re-unmarshaling unchanged tool JSON across frames.
	if len(t.Command) <= 16*1024 {
		key := toolArgsCacheKey{toolName: t.ToolName, command: t.Command}
		parsedToolArgsMu.RLock()
		cached, ok := parsedToolArgsCache[key]
		parsedToolArgsMu.RUnlock()
		if ok {
			t.ParsedArgs = cached
			return cached
		}
		parsed := parseToolArgs(t.Command, t.ToolName)
		parsedToolArgsMu.Lock()
		if len(parsedToolArgsCache) >= maxParsedToolArgsEntries {
			clear(parsedToolArgsCache)
		}
		parsedToolArgsCache[key] = parsed
		parsedToolArgsMu.Unlock()
		t.ParsedArgs = parsed
		return parsed
	}
	parsed := parseToolArgs(t.Command, t.ToolName)
	t.ParsedArgs = parsed
	return parsed
}

func parseToolArgs(raw string, toolName string) ParsedToolArgs {
	var res ParsedToolArgs
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "{") {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &m); err == nil {
			for k, v := range m {
				strVal, ok := v.(string)
				if !ok {
					continue
				}
				kl := strings.ToLower(k)
				switch kl {
				case "path", "filepath", "file_path", "file", "filename", "target_file", "targetfile", "target_path", "targetpath":
					if res.Path == "" {
						res.Path = cleanArgPath(strVal)
					}
				case "command", "cmd", "script", "commandline", "command_line":
					if res.Cmd == "" {
						res.Cmd = strVal
					}
				case "content", "text", "code", "body", "file_content":
					if res.Content == "" {
						res.Content = strVal
					}
				case "old_string", "oldstring", "old", "old_text", "target":
					if res.OldString == "" {
						res.OldString = strVal
					}
				case "search":
					if isSearchTool(toolName) {
						if res.Query == "" {
							res.Query = strVal
						}
					} else if res.OldString == "" {
						res.OldString = strVal
					}
				case "query", "pattern", "regex", "glob", "search_query":
					if res.Query == "" {
						res.Query = strVal
					}
				case "new_string", "newstring", "new", "new_text", "replacement", "replace":
					if res.NewString == "" {
						res.NewString = strVal
					}
				}
			}
			for _, arrKey := range []string{"edits", "changes", "chunks"} {
				arr, ok := m[arrKey].([]interface{})
				if !ok {
					continue
				}
				for _, item := range arr {
					obj, ok := item.(map[string]interface{})
					if !ok {
						continue
					}
					var ep EditPair
					for ek, ev := range obj {
						sv, ok := ev.(string)
						if !ok {
							continue
						}
						switch strings.ToLower(ek) {
						case "old_string", "oldstring", "old", "old_text", "target", "search":
							if ep.OldString == "" {
								ep.OldString = sv
							}
						case "new_string", "newstring", "new", "new_text", "replacement", "replace":
							if ep.NewString == "" {
								ep.NewString = sv
							}
						}
					}
					if ep.OldString != "" || ep.NewString != "" {
						res.Edits = append(res.Edits, ep)
					}
				}
			}
			if len(res.Edits) == 1 && res.OldString == "" && res.NewString == "" {
				res.OldString = res.Edits[0].OldString
				res.NewString = res.Edits[0].NewString
			}
		}
	}

	if res.Cmd == "" && res.Path == "" {
		if raw != "{}" && !strings.HasPrefix(raw, "{\"") {
			res.Cmd = raw
		}
	}

	if res.Path == "" {
		nl := strings.ToLower(toolName)
		if nl != "read_board" && (strings.Contains(nl, "read") || strings.Contains(nl, "view") || strings.Contains(nl, "edit") || strings.Contains(nl, "write")) {
			cand := cleanArgPath(raw)
			if !strings.HasPrefix(cand, "{") && len(cand) < 260 {
				res.Path = cand
			}
		}
	}

	return res
}

func isSearchTool(name string) bool {
	nl := strings.ToLower(name)
	return strings.Contains(nl, "search") || strings.Contains(nl, "grep") || strings.Contains(nl, "glob") || strings.Contains(nl, "find")
}

func cleanArgPath(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, " \"'`{}[]\n\r\t")
	for _, p := range []string{"path:", "filepath:", "file:", "command:", "content:", "\"path\":", "\"command\":"} {
		if strings.HasPrefix(strings.ToLower(s), p) {
			s = strings.TrimSpace(s[len(p):])
			s = strings.Trim(s, " \"'`{}[]\n\r\t")
		}
	}
	return s
}

func extractShellCommand(raw, fallback string) string {
	candidate := strings.TrimSpace(fallback)
	if candidate == "" {
		candidate = strings.TrimSpace(raw)
	}
	if strings.HasPrefix(candidate, "{") {
		p := parseToolArgs(candidate, "bash")
		if p.Cmd != "" {
			candidate = p.Cmd
		}
	}
	lines := strings.Split(candidate, "\n")
	first := strings.TrimSpace(lines[0])
	if first != "" {
		return first
	}
	return candidate
}

// ── Structured questions (ask tool) ────────────────────────────────────────
// Port of PendingQuestionsCard / AgentQuestionModal: per-question option
// chips (single/multi select, "(Recommended)" badge), custom free-text
// answers (drafted in AppUI.QuestionDrafts), submit back through
// RespondAgentAsk, plus an "Open dialog" affordance.

// questionDraftKey is the composer-draft key of one question's custom answer.
func questionDraftKey(sessionID string, qi int, inDialog bool) string {
	return fmt.Sprintf("q:%s:%d:%v", sessionID, qi, inDialog)
}

// questionDraftsMu guards AppUI.QuestionDrafts: render reads/writes the map
// in-frame while submit goroutines clear it (a concurrent map write crashes).
// No other file touches the map, so a package-level lock here is sufficient.
var questionDraftsMu sync.Mutex

// questionDraft returns (creating if needed) the draft string for a key.
func (a *AppUI) questionDraft(key string) *string {
	questionDraftsMu.Lock()
	defer questionDraftsMu.Unlock()
	d, ok := a.QuestionDrafts[key]
	if !ok || d == nil {
		d = new(string)
		a.QuestionDrafts[key] = d
	}
	return d
}

func (a *AppUI) renderPendingQuestionsCard(c *ui.Context, tc theme.ThemeColors, sessionID string, m *agent.ChatMessage) {
	card := ui.Column(c.Key("qcard-" + sessionID)).Radius(12).Padding(14).Gap(10).
		Background(tc.Accent.Alpha(0.05)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35))
	card.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerHelp).Width(16).Height(16).TextColor(tc.Accent)
			ui.Text(c, "Agent has questions").FontSize(13).FontWeight(600)
			ui.Box(c).Grow(1)
			openDlg := composerControlChip(c, tc, icons.TablerExternalLink, "Open dialog", "", false)
			if openDlg.Clicked() {
				a.ShowQuestionModal = true
			}
		})

		for qi := range m.PendingQuestions {
			a.renderQuestionBlock(c, tc, sessionID, qi, false)
		}

		actions := ui.Row(c).Gap(6).Justify(ui.End).AlignItems(ui.Center)
		actions.Children(func() {
			submit := ui.Row(c).Height(28).Radius(8).Padding(0, 14).Gap(6).AlignItems(ui.Center).Background(tc.Accent)
			submit.Children(func() {
				ui.Text(c, "Submit answers").FontSize(12).FontWeight(600).TextColor(tc.AccentForeground)
			})
			if submit.Clicked() {
				session := sessionID
				go func() {
					// SubmitQuestionAnswers restores the pending questions when
					// delivery fails, so only clear the drafts on success — the
					// user must be able to fix and retry (and AddToast from a
					// goroutine is silently dropped; use queueToast).
					if err := a.Agent.SubmitQuestionAnswers(session); err != nil {
						a.queueToast(ui.Toast{Title: "Couldn't Submit Answers", Description: err.Error(), Type: "error"})
						if a.Window != nil {
							a.Window.Invalidate()
						}
						return
					}
					a.clearQuestionDrafts(session)
					if a.Window != nil {
						a.Window.Invalidate()
					}
				}()
			}
		})
	})
}

// renderQuestionBlock draws one question: header chip, prompt, option chips
// with recommended badge, multi-select hint, and the custom answer input.
func (a *AppUI) renderQuestionBlock(c *ui.Context, tc theme.ThemeColors, sessionID string, qi int, inDialog bool) {
	qs := a.Agent.PendingQuestions(sessionID)
	if qi >= len(qs) {
		return
	}
	q := qs[qi]
	draftKey := questionDraftKey(sessionID, qi, inDialog)
	draft := a.questionDraft(draftKey)

	block := ui.Column(c.Key(fmt.Sprintf("q-%d-%v", qi, inDialog))).Padding(8, 10).Radius(10).Gap(8).
		Background(tc.Surface.Alpha(0.5)).BorderWidth(1).BorderColor(tc.BorderSubtle)
	block.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if q.Header != "" {
				hdr := ui.Row(c).Height(18).Radius(5).Padding(0, 6).AlignItems(ui.Center).Background(tc.Accent.Alpha(0.14))
				hdr.Children(func() {
					ui.Text(c, strings.ToUpper(q.Header)).FontSize(9).FontWeight(700).TextColor(tc.Accent)
				})
			}
			ui.Text(c, q.Question).FontSize(12).FontWeight(500).Grow(1)
			if q.Multi {
				ui.Text(c, "multi-select").FontSize(10).TextColor(tc.SecondaryLabel)
			}
		})

		// Option chips: click toggles; single-select clears the others.
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for oi, opt := range q.Options {
				oi, opt := oi, opt
				selected := slices.Contains(q.Selected, opt)
				chip := ui.Row(c.Key(fmt.Sprintf("qopt-%d-%d-%v", qi, oi, inDialog))).Height(26).Radius(8).Padding(0, 10).Gap(5).AlignItems(ui.Center)
				chip.Children(func() {
					if selected {
						ui.Icon(c, icons.TablerCheck).Width(12).Height(12).TextColor(tc.Accent)
					}
					ui.Text(c, opt).FontSize(12)
					if oi == q.Recommended {
						badge := ui.Row(c).Height(15).Radius(4).Padding(0, 5).AlignItems(ui.Center).Background(tc.Success.Alpha(0.16))
						badge.Children(func() {
							ui.Text(c, "(Recommended)").FontSize(9).FontWeight(600).TextColor(tc.Success)
						})
					}
				})
				if selected {
					chip.Background(tc.Accent.Alpha(0.16)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.5))
				} else {
					chip.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
				}
				if chip.Clicked() {
					a.Agent.UpdateQuestion(sessionID, qi, func(qu *agent.AgentQuestion) {
						if qu.Multi {
							if slices.Contains(qu.Selected, opt) {
								qu.Selected = slices.DeleteFunc(qu.Selected, func(s string) bool { return s == opt })
							} else {
								qu.Selected = append(qu.Selected, opt)
							}
						} else if selected {
							qu.Selected = nil
						} else {
							qu.Selected = []string{opt}
						}
					})
				}
			}
		})

		// Custom free-text answer, drafted in AppUI state so the input owns
		// live text between frames.
		customRow := ui.Row(c).Gap(6).AlignItems(ui.Center)
		customRow.Children(func() {
			ui.Text(c, "Other:").FontSize(11).TextColor(tc.TextMuted)
			ui.TextInput(c, draft).Placeholder("Type a custom answer…").Grow(1)
		})
	})

	// Only update & invalidate when the draft actually changed, avoiding a redraw loop every frame.
	if trimmed := strings.TrimSpace(*draft); trimmed != q.Custom {
		a.Agent.UpdateQuestion(sessionID, qi, func(qu *agent.AgentQuestion) {
			qu.Custom = trimmed
		})
	}
}

// clearQuestionDrafts drops the custom-answer drafts of a session.
func (a *AppUI) clearQuestionDrafts(sessionID string) {
	questionDraftsMu.Lock()
	defer questionDraftsMu.Unlock()
	for k := range a.QuestionDrafts {
		if strings.HasPrefix(k, "q:"+sessionID+":") {
			delete(a.QuestionDrafts, k)
		}
	}
}

// renderQuestionModal is the full AgentQuestionModal dialog: roomier blocks
// with dedicated custom-answer inputs per question.
func (a *AppUI) renderQuestionModal(c *ui.Context) {
	if a.Agent == nil || !a.ShowQuestionModal {
		return
	}
	tc := a.ThemeMgr.Colors()
	sessionID := a.Agent.ActiveSessionID

	a.modal(c, &a.ShowQuestionModal, func() {
		panel := ui.Column(c).Width(520).MaxHeight(560).Radius(16).Background(tc.SurfaceOverlay).
			BorderWidth(1).BorderColor(tc.Border).Padding(18).Gap(12).Clip().
			Shadow(0, 24, 72, -20, tc.ShadowLg)
		panel.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.TablerHelp).Width(18).Height(18).TextColor(tc.Accent)
				ui.Text(c, "Agent Questions").FontSize(15).FontWeight(600)
				ui.Box(c).Grow(1)
				if IconButton(c, tc, icons.TablerX, 14).Clicked() {
					a.ShowQuestionModal = false
				}
			})

			scroll := ui.Scroll(c)
			scroll.Children(func() {
				col := ui.Column(c).Gap(10)
				qs := a.Agent.PendingQuestions(sessionID)
				col.Children(func() {
					for qi := range qs {
						a.renderQuestionBlock(c, tc, sessionID, qi, true)
					}
				})
			}).Grow(1).MaxHeight(380)

			actions := ui.Row(c).Gap(8).Justify(ui.End)
			actions.Children(func() {
				cancel := composerControlChip(c, tc, icons.TablerX, "Cancel", "", false)
				if cancel.Clicked() {
					a.ShowQuestionModal = false
				}
				submit := ui.Row(c).Height(30).Radius(8).Padding(0, 16).Gap(6).AlignItems(ui.Center).Background(tc.Accent)
				submit.Children(func() {
					ui.Text(c, "Submit").FontSize(12).FontWeight(600).TextColor(tc.AccentForeground)
				})
				if submit.Clicked() {
					session := sessionID
					go func() {
						// Same restore-aware contract as the inline card: on
						// failure the questions come back and the modal stays
						// open so the user can retry; the modal closes only
						// after the answers were delivered.
						if err := a.Agent.SubmitQuestionAnswers(session); err != nil {
							a.queueToast(ui.Toast{Title: "Couldn't Submit Answers", Description: err.Error(), Type: "error"})
							return
						}
						a.clearQuestionDrafts(session)
						a.runOnUI(func() {
							a.ShowQuestionModal = false
							if a.Window != nil {
								a.Window.Invalidate()
							}
						})
					}()
				}
			})
		})
	})
}

// userMessageAttachments extracts the @path entries of a user message's
// "Attached files:" block (as SubmitMessage formats them).
func userMessageAttachments(text string) []string {
	idx := strings.Index(text, "Attached files:")
	if idx < 0 {
		return nil
	}
	// Back up to start of the line containing "Attached files:"
	lineStart := strings.LastIndexByte(text[:idx], '\n')
	if lineStart >= 0 {
		idx = lineStart + 1
	} else {
		idx = 0
	}
	var atts []string
	inBlock := false
	rest := text[idx:]
	for len(rest) > 0 {
		var line string
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			line = rest[:nl]
			rest = rest[nl+1:]
		} else {
			line = rest
			rest = ""
		}
		trimmed := strings.TrimSpace(line)
		if !inBlock {
			if strings.HasPrefix(trimmed, "Attached files:") {
				inBlock = true
			}
			continue
		}
		if trimmed == "" {
			break // blank line ends the attachment block
		}
		if strings.HasPrefix(trimmed, "@") {
			atts = append(atts, strings.TrimPrefix(trimmed, "@"))
		}
	}
	return atts
}

// stripUserMessageAttachments removes the leading/inline "Attached files:\n@..."
// block from a user message so the chat bubble renders only the prompt text
// alongside the dedicated file/image chips.
func stripUserMessageAttachments(text string) string {
	idx := strings.Index(text, "Attached files:")
	if idx < 0 {
		return text
	}
	lineStart := strings.LastIndexByte(text[:idx], '\n')
	if lineStart >= 0 {
		idx = lineStart + 1
	} else {
		idx = 0
	}
	before := strings.TrimRight(text[:idx], "\r\n")
	rest := text[idx:]
	inBlock := false
	for len(rest) > 0 {
		var line string
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			line = rest[:nl]
			rest = rest[nl+1:]
		} else {
			line = rest
			rest = ""
		}
		trimmed := strings.TrimSpace(line)
		if !inBlock {
			if strings.HasPrefix(trimmed, "Attached files:") {
				inBlock = true
			}
			continue
		}
		if trimmed == "" {
			break
		}
		if !strings.HasPrefix(trimmed, "@") {
			// Non-@ line ends the attachment block; keep it in `rest`.
			if rest != "" {
				rest = line + "\n" + rest
			} else {
				rest = line
			}
			break
		}
	}
	after := strings.TrimLeft(rest, "\r\n")
	if before != "" && after != "" {
		return before + "\n\n" + after
	}
	if before != "" {
		return before
	}
	return after
}

// extractDiffFromToolOutput extracts a unified diff from either raw unified
// diff text or a JSON tool output payload like {"additions":45,"diff":"@@ ..."}
// (including truncated JSON payloads ending in "... [truncated]").
func extractDiffFromToolOutput(out, filePath string) string {
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return ""
	}
	diffStr := ""
	if strings.HasPrefix(trimmed, "{") {
		var payload struct {
			Diff  string `json:"diff"`
			Patch string `json:"patch"`
		}
		if err := json.Unmarshal([]byte(trimmed), &payload); err == nil {
			if payload.Diff != "" {
				diffStr = payload.Diff
			} else if payload.Patch != "" {
				diffStr = payload.Patch
			}
		} else {
			// Handle truncated JSON where the closing quote/brace was cut off.
			for _, key := range []string{`"diff":"`, `"diff": "`, `"patch":"`, `"patch": "`} {
				if idx := strings.Index(trimmed, key); idx >= 0 {
					rest := trimmed[idx+len(key):]
					rest = strings.TrimSuffix(rest, "... [truncated]")
					rest = strings.TrimSuffix(rest, "… [truncated]")
					// Walk up to an unescaped closing quote if present, or end of prefix.
					var rawLit strings.Builder
					rawLit.WriteByte('"')
					escaped := false
					for i := 0; i < len(rest); i++ {
						ch := rest[i]
						if escaped {
							rawLit.WriteByte(ch)
							escaped = false
							continue
						}
						if ch == '\\' {
							// Avoid dangling backslash at the very end of a truncated string.
							if i == len(rest)-1 {
								break
							}
							rawLit.WriteByte(ch)
							escaped = true
							continue
						}
						if ch == '"' {
							break
						}
						rawLit.WriteByte(ch)
					}
					rawLit.WriteByte('"')
					var decoded string
					if err := json.Unmarshal([]byte(rawLit.String()), &decoded); err == nil {
						// Drop any incomplete trailing line after truncation.
						if lastNL := strings.LastIndex(decoded, "\n"); lastNL > 0 {
							decoded = decoded[:lastNL]
						}
						diffStr = decoded
					}
					break
				}
			}
		}
	} else if strings.Contains(trimmed, "@@ -") {
		diffStr = trimmed
	}

	diffStr = strings.TrimSpace(diffStr)
	if !strings.Contains(diffStr, "@@ -") {
		return ""
	}
	if !strings.Contains(diffStr, "--- ") || !strings.Contains(diffStr, "+++ ") {
		name := filePath
		if name == "" {
			name = "file"
		}
		diffStr = fmt.Sprintf("--- a/%s\n+++ b/%s\n%s\n", name, name, diffStr)
	}
	return diffStr
}

// renderToolEditDiff draws the old/new strings of an edit tool call as a
// native MyGo DiffView with syntax coloring, line numbers, word-level diff highlights,
// and quick Copy / Open in Editor actions.
func (a *AppUI) renderToolEditDiff(c *ui.Context, tc theme.ThemeColors, key, filePath, oldStr, newStr string) {
	if oldStr == "" && newStr == "" {
		return
	}
	d := a.Editor.GetOrCreateBufferDiffWithLang("tool-edit-"+key, filePath, oldStr, newStr, a.ThemeMgr)
	if d == nil {
		return
	}
	box := ui.Column(c).Radius(8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.BorderSubtle).Clip()
	box.Children(func() {
		if filePath != "" {
			ui.Row(c).Height(26).Padding(0, 10).Gap(6).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
				icons.RenderFileIcon(c, filePath, 13, tc.IconMuted)
				ui.Text(c, filepath.Base(filePath)).FontSize(11).FontWeight(600).TextColor(tc.Text).Grow(1).SingleLine()
				copyBtn := ui.Row(c.Key("tdiff-copy-"+key)).Height(18).Radius(4).Padding(0, 6).Gap(3).AlignItems(ui.Center).
					Cursor(ui.CursorPointer).Tooltip("Copy new content")
				copyBtn.Children(func() {
					ui.Icon(c, icons.TablerCopy).Width(10).Height(10).TextColor(tc.IconMuted)
					ui.Text(c, "Copy").FontSize(10).TextColor(tc.TextMuted)
				})
				if copyBtn.Hovered() {
					copyBtn.Background(tc.Text.Alpha(0.06))
				}
				if copyBtn.Clicked() {
					mygo.Clipboard.WriteText(newStr)
					c.AddToast(ui.Toast{Title: "Copied Diff Content", Type: "success"})
				}
				openBtn := ui.Row(c.Key("tdiff-open-"+key)).Height(18).Radius(4).Padding(0, 6).Gap(3).AlignItems(ui.Center).
					Cursor(ui.CursorPointer).Tooltip("Open in Editor")
				openBtn.Children(func() {
					ui.Icon(c, icons.TablerCode).Width(10).Height(10).TextColor(tc.IconMuted)
					ui.Text(c, "Open").FontSize(10).TextColor(tc.TextMuted)
				})
				if openBtn.Hovered() {
					openBtn.Background(tc.Text.Alpha(0.06))
				}
				if openBtn.Clicked() {
					a.openTranscriptFileInSidePane(filePath)
				}
			})
		}
		mygoeditor.DiffView(c, d).FillWidth()
	})
}

// chatColumnWidth computes the width actually available to the chat column
// (window minus optional left sidebar and right drawer), used to cap the
// transcript's intrinsic width.
func (a *AppUI) chatColumnWidth(c *ui.Context) float32 {
	if a.Mode == ModeStudio {
		if a.StudioLeftChatWidth > 0 {
			return a.StudioLeftChatWidth
		}
		return 420
	}
	w, _ := c.Size()
	if w <= 0 {
		return 800
	}
	if a.ShowLeftSidebar && a.Mode != ModeAgent {
		w -= a.LeftSidebarWidth
	}
	if a.ShowRightDrawer && a.SideToolsPinned {
		w -= a.RightDrawerWidth
		w -= 4 // resize handle
	}
	if a.isAnyAgentSplitOpen() {
		if a.OrchestratorBSP != nil && a.OrchestratorBSP.Root != nil && a.AgentSplitSessionID == "" && a.AgentSplitFilePath == "" {
			if a.OrchestratorSplitWidth > 0 && a.OrchestratorSplitWidth < w {
				w = a.OrchestratorSplitWidth
			} else {
				w = w * 0.42
			}
		} else if a.AgentSplitWidth > 0 && a.AgentSplitWidth < w {
			w = a.AgentSplitWidth
		} else {
			w = w / 2
		}
	}
	if w < 320 {
		w = 320
	}
	return w
}

// messagePlainText returns the assistant's response text for clipboard copy
// without appending tool calls or terminal outputs.
func messagePlainText(m *agent.ChatMessage) string {
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m.Text)
}

func (a *AppUI) openAttachDialog(as *agent.AgentState, title string, filters []mygo.FileFilter) {
	if a.Window == nil || as == nil {
		return
	}
	win := a.Window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   win,
			Title:    title,
			Multiple: true,
			Filters:  filters,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnUI(func() {
			a.attachPathsWithToast(as, paths)
		})
	}()
}

func (a *AppUI) attachPathsWithToast(as *agent.AgentState, paths []string) {
	if as == nil || len(paths) == 0 {
		return
	}
	added, errs := as.AttachFilesValidated(paths)
	if len(errs) > 0 {
		msg := errs[0]
		if len(errs) > 1 {
			msg = fmt.Sprintf("%s (+%d more)", errs[0], len(errs)-1)
		}
		title := "Attachment Rejected"
		if added > 0 {
			title = fmt.Sprintf("Attached %d file(s); some skipped", added)
		}
		a.queueToast(ui.Toast{Title: title, Description: msg, Type: "warning"})
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

func (a *AppUI) renderScheduleTimelineRow(c *ui.Context, tc theme.ThemeColors, rightInset, listLeftInset float32, m *agent.ChatMessage) {
	if m == nil {
		return
	}
	isEarly := m.Title == "early done"
	tint := tc.Warning
	ic := icons.TablerClock
	if isEarly {
		tint = tc.Success
		ic = icons.TablerCheck
	}
	ui.Row(c.Key(fmt.Sprintf("sched-tl-%d", m.ID))).Padding(6, rightInset, 6, listLeftInset).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).Height(1).Background(tc.BorderSubtle)
		ui.Row(c).Height(22).Padding(0, 10).Gap(6).Radius(999).AlignItems(ui.Center).
			Background(tint.Alpha(0.12)).BorderWidth(1).BorderColor(tint.Alpha(0.35)).Children(func() {
			ui.Icon(c, ic).Width(11).Height(11).TextColor(tint)
			ui.Text(c, m.Title).FontSize(10.5).FontWeight(600).TextColor(tint)
			if m.Text != "" {
				txt := m.Text
				if runes := []rune(txt); len(runes) > 56 {
					txt = string(runes[:53]) + "…"
				}
				ui.Text(c, txt).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
			}
			if !m.Timestamp.IsZero() {
				ui.Text(c, m.Timestamp.Format("15:04")).FontSize(10).TextColor(tc.TextMuted)
			}
		})
		ui.Box(c).Grow(1).Height(1).Background(tc.BorderSubtle)
	})
}
