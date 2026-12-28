package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// startGrokTurn executes a single Grok Build CLI turn using:
//
//	grok -p <prompt> --output-format streaming-json --always-approve [--resume <id>] [-m <model>] [--reasoning-effort <effort>] [--cwd <cwd>]
//
// Events emitted by Grok Build CLI (`available_commands`, `thought`, `text`,
// `usage`, `end`, `error`) are translated into ForgeADE's standard agent bus events.
func (m *Manager) startGrokTurn(sessionID string, session *Session, prompt string) error {
	ctx, cancel := context.WithCancel(context.Background())

	m.mu.Lock()
	if m.grokCancel == nil {
		m.grokCancel = make(map[string]context.CancelFunc)
	}
	if prev, ok := m.grokCancel[sessionID]; ok && prev != nil {
		prev()
	}
	m.grokCancel[sessionID] = cancel
	resumeID := session.RemoteSessionID
	model := session.Model
	cwd := session.Cwd
	var extraEnv []string
	if m.grokEnv != nil {
		for k, v := range m.grokEnv[sessionID] {
			extraEnv = append(extraEnv, fmt.Sprintf("%s=%s", k, v))
		}
	}
	m.mu.Unlock()

	resolvedCmd, err := resolveExecutablePath("grok")
	if err != nil {
		cancel()
		return fmt.Errorf("acp: %w", err)
	}
	args := []string{"-p", prompt, "--output-format", "streaming-json", "--always-approve"}
	if cwd != "" {
		args = append(args, "--cwd", cwd)
	}
	if resumeID != "" && !strings.HasPrefix(resumeID, "session-") && !strings.HasPrefix(resumeID, "acp-") {
		args = append(args, "--resume", resumeID)
	}
	if model != "" && !strings.EqualFold(model, "default") {
		args = append(args, "-m", model)
	}

	cmd := exec.CommandContext(ctx, resolvedCmd, args...)
	if cwd != "" {
		cmd.Dir = cwd
	}
	cmd.Env = enrichedEnv(extraEnv)
	setProcGroup(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return fmt.Errorf("grok stdout pipe: %w", err)
	}
	stderr, _ := cmd.StderrPipe()

	if err := cmd.Start(); err != nil {
		cancel()
		m.mu.Lock()
		session.Status = "error"
		session.UpdatedAt = time.Now().UnixMilli()
		delete(m.grokCancel, sessionID)
		m.mu.Unlock()
		return fmt.Errorf("start grok failed: %w", err)
	}

	go func() {
		defer cancel()
		var stderrLines []string
		if stderr != nil {
			go func() {
				sc := bufio.NewScanner(stderr)
				for sc.Scan() {
					line := strings.TrimSpace(sc.Text())
					if line != "" && line != "Finishing session…" {
						stderrLines = append(stderrLines, line)
						if len(stderrLines) > 12 {
							stderrLines = stderrLines[len(stderrLines)-12:]
						}
					}
				}
			}()
		}

		sawEnd := false
		var endErr string
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if !strings.HasPrefix(line, "{") {
				continue
			}
			if done, errMsg := m.handleGrokStreamLine(sessionID, []byte(line)); done {
				sawEnd = true
				endErr = errMsg
			}
		}
		if stderr != nil {
			_, _ = io.Copy(io.Discard, stderr)
		}
		waitErr := cmd.Wait()

		m.mu.Lock()
		delete(m.grokCancel, sessionID)
		if sess, ok := m.sessions[sessionID]; ok {
			if ctx.Err() != nil {
				sess.Status = "idle"
			} else if endErr != "" || waitErr != nil {
				sess.Status = "error"
			} else {
				sess.Status = "idle"
			}
			sess.UpdatedAt = time.Now().UnixMilli()
			m.saveSessionsLocked()
		}
		m.mu.Unlock()

		if !sawEnd {
			errMsg := endErr
			if errMsg == "" && ctx.Err() == nil && waitErr != nil {
				errMsg = waitErr.Error()
				if len(stderrLines) > 0 {
					errMsg += "\n" + strings.Join(stderrLines, "\n")
				}
			}
			status := "completed"
			if ctx.Err() != nil {
				status = "stopped"
			} else if errMsg != "" {
				status = "error"
			}
			m.emitEvent("agent:turn_end", map[string]interface{}{
				"sessionId":  sessionID,
				"session_id": sessionID,
				"status":     status,
				"error":      errMsg,
			})
		}
	}()

	return nil
}

// handleGrokStreamLine parses one JSONL line from `grok -p --output-format streaming-json`.
// Returns (true, errMsg) if the line terminates the turn.
func (m *Manager) handleGrokStreamLine(sessionID string, raw []byte) (bool, string) {
	var ev struct {
		Type       string          `json:"type"`
		Data       string          `json:"data"`
		SessionID  string          `json:"sessionId"`
		StopReason string          `json:"stopReason"`
		Error      string          `json:"error"`
		Commands   []string        `json:"commands"`
		Usage      *grokUsageBlock `json:"usage"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		return false, ""
	}

	switch ev.Type {
	case "available_commands":
		if len(ev.Commands) > 0 {
			m.emitEvent("agent:commands", map[string]interface{}{
				"sessionId":  sessionID,
				"session_id": sessionID,
				"commands":   ev.Commands,
			})
		}
	case "thought":
		if ev.Data != "" {
			m.emitEvent("agent:thinking_delta", map[string]interface{}{
				"sessionId":  sessionID,
				"session_id": sessionID,
				"delta":      ev.Data,
			})
		}
	case "text":
		if ev.Data != "" {
			m.mu.Lock()
			m.sessionHasStreamed[sessionID] = true
			m.mu.Unlock()
			m.emitEvent("agent:message_delta", map[string]interface{}{
				"sessionId":  sessionID,
				"session_id": sessionID,
				"delta":      ev.Data,
				"kind":       "text",
			})
		}
	case "usage":
		if ev.Usage != nil {
			var usageEvent map[string]interface{}
			m.mu.Lock()
			usageEvent = m.recordUsageLocked(sessionID, ev.Usage.toContextUsage())
			m.mu.Unlock()
			if usageEvent != nil {
				m.emitEvent("agent:usage", usageEvent)
			}
		}
	case "end":
		var usageEvent map[string]interface{}
		m.mu.Lock()
		if sess, ok := m.sessions[sessionID]; ok {
			if ev.SessionID != "" {
				sess.RemoteSessionID = ev.SessionID
			}
			sess.Status = "idle"
			sess.UpdatedAt = time.Now().UnixMilli()
			if ev.Usage != nil {
				usageEvent = m.recordUsageLocked(sessionID, ev.Usage.toContextUsage())
			}
			m.saveSessionsLocked()
		}
		m.mu.Unlock()
		if usageEvent != nil {
			m.emitEvent("agent:usage", usageEvent)
		}
		m.emitEvent("agent:turn_end", map[string]interface{}{
			"sessionId":         sessionID,
			"session_id":        sessionID,
			"remoteSessionId":   ev.SessionID,
			"remote_session_id": ev.SessionID,
			"status":            "completed",
			"stopReason":        ev.StopReason,
		})
		return true, ""
	case "error":
		m.emitEvent("agent:turn_end", map[string]interface{}{
			"sessionId":  sessionID,
			"session_id": sessionID,
			"status":     "error",
			"error":      ev.Error,
		})
		return true, ev.Error
	}
	return false, ""
}

type grokUsageBlock struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	ReasoningTokens          int64 `json:"reasoning_tokens"`
}

func (u *grokUsageBlock) toContextUsage() *ContextUsage {
	if u == nil {
		return nil
	}
	in := int(u.InputTokens)
	out := int(u.OutputTokens)
	cached := int(u.CacheReadInputTokens)
	return &ContextUsage{
		InputTokens:  in,
		OutputTokens: out,
		CachedTokens: cached,
		TotalTokens:  in + out + cached,
	}
}
