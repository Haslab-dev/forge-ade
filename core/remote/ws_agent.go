package remote

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func (s *Server) acceptWS(w http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	if !s.origin.CheckRequest(r) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return nil, errors.New("origin not allowed")
	}
	return websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: s.origin.PatternsForRequest(r),
	})
}

func authenticateWS(ctx context.Context, conn *websocket.Conn, store *DeviceStore, writeMu *sync.Mutex) (AuthFrame, DeviceRecord, bool) {
	authCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var frame AuthFrame
	if err := wsjson.Read(authCtx, conn, &frame); err != nil {
		_ = writeWSJSON(ctx, conn, writeMu, ErrorFrame{
			Type:    FrameError,
			Code:    "auth_required",
			Message: "expected auth frame",
		})
		_ = conn.Close(websocket.StatusPolicyViolation, "auth required")
		return AuthFrame{}, DeviceRecord{}, false
	}
	if frame.Type != FrameAuth {
		_ = writeWSJSON(ctx, conn, writeMu, ErrorFrame{
			Type:    FrameError,
			Code:    "auth_required",
			Message: "first frame must be auth",
		})
		_ = conn.Close(websocket.StatusPolicyViolation, "first frame must be auth")
		return AuthFrame{}, DeviceRecord{}, false
	}

	dev, ok := store.VerifyToken(strings.TrimSpace(frame.Token))
	if !ok {
		_ = writeWSJSON(ctx, conn, writeMu, ErrorFrame{
			Type:    FrameError,
			Code:    "unauthorized",
			Message: "invalid or revoked token",
		})
		_ = conn.Close(websocket.StatusPolicyViolation, "unauthorized")
		return AuthFrame{}, DeviceRecord{}, false
	}
	return frame, dev, true
}

func writeWSJSON(ctx context.Context, conn *websocket.Conn, mu *sync.Mutex, v any) error {
	mu.Lock()
	defer mu.Unlock()
	wCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return wsjson.Write(wCtx, conn, v)
}

func (s *Server) handleWSAgent(w http.ResponseWriter, r *http.Request) {
	conn, err := s.acceptWS(w, r)
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	var writeMu sync.Mutex
	auth, dev, ok := authenticateWS(ctx, conn, s.store, &writeMu)
	if !ok {
		return
	}

	subID, subCh := s.addSubscriber()
	defer s.removeSubscriber(subID)

	latestSeq := s.events.LatestSeq()
	if err := writeWSJSON(ctx, conn, &writeMu, AuthOKFrame{
		Type:            FrameAuthOK,
		ProtocolVersion: ProtocolVersion,
		Epoch:           s.events.Epoch(),
		LatestSeq:       latestSeq,
		Role:            dev.Role,
	}); err != nil {
		return
	}

	var lastSentSeq uint64
	if auth.LastSeq > 0 || (auth.Epoch != "" && auth.Epoch != s.events.Epoch()) {
		replayed, gap, _ := s.events.Replay(auth.Epoch, auth.LastSeq)
		if gap != nil {
			if err := writeWSJSON(ctx, conn, &writeMu, gap); err != nil {
				return
			}
		} else {
			for _, ev := range replayed {
				if err := writeWSJSON(ctx, conn, &writeMu, ev); err != nil {
					return
				}
				if ev.Seq > lastSentSeq {
					lastSentSeq = ev.Seq
				}
			}
		}
	}

	// Event + heartbeat writer goroutine.
	errCh := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(s.cfg.PingInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case ev, open := <-subCh:
				if !open {
					return
				}
				if ev.Seq <= lastSentSeq {
					continue
				}
				if err := writeWSJSON(ctx, conn, &writeMu, ev); err != nil {
					select {
					case errCh <- err:
					default:
					}
					return
				}
				lastSentSeq = ev.Seq
			case <-ticker.C:
				if err := writeWSJSON(ctx, conn, &writeMu, PingPongFrame{
					Type:      FramePing,
					Timestamp: time.Now().UnixMilli(),
				}); err != nil {
					select {
					case errCh <- err:
					default:
					}
					return
				}
			}
		}
	}()

	for {
		select {
		case <-errCh:
			return
		default:
		}

		var in InboundFrame
		if err := wsjson.Read(ctx, conn, &in); err != nil {
			return
		}

		switch in.Type {
		case FramePing:
			_ = writeWSJSON(ctx, conn, &writeMu, PingPongFrame{
				Type:      FramePong,
				Timestamp: in.Timestamp,
			})
		case FramePong:
			// Heartbeat acknowledged.
		case FrameReq:
			req := ReqFrame{
				Type:      FrameReq,
				ID:        in.ID,
				CommandID: in.CommandID,
				Method:    in.Method,
				Params:    in.Params,
			}
			res := s.dispatchAgentRPC(ctx, dev, req)
			if err := writeWSJSON(ctx, conn, &writeMu, res); err != nil {
				return
			}
		default:
			_ = writeWSJSON(ctx, conn, &writeMu, ErrorFrame{
				Type:    FrameError,
				Code:    "unknown_frame",
				Message: "unsupported frame type: " + in.Type,
			})
		}
	}
}

func isAgentMutatingMethod(method string) bool {
	switch method {
	case "send_prompt", "cancel", "respond_permission", "respond_question",
		"create_session", "delete_session", "set_model", "set_agent":
		return true
	default:
		return false
	}
}

func (s *Server) dispatchAgentRPC(ctx context.Context, dev DeviceRecord, req ReqFrame) ResFrame {
	mutating := isAgentMutatingMethod(req.Method)
	if mutating {
		if err := RequireMutation(dev.Role); err != nil {
			return rpcErrRes(req.ID, "forbidden", err.Error())
		}
		if req.CommandID != "" {
			if cached, ok := s.ledger.Get(req.CommandID); ok {
				cached.ID = req.ID
				return cached
			}
		}
	}

	var res ResFrame
	switch req.Method {
	case "list_sessions":
		res = s.rpcListSessions(ctx, req)
	case "create_session":
		res = s.rpcCreateSession(ctx, req)
	case "delete_session":
		res = s.rpcDeleteSession(ctx, req)
	case "get_session_history":
		res = s.rpcGetSessionHistory(ctx, req)
	case "list_models":
		res = s.rpcListModels(ctx, req)
	case "set_model":
		res = s.rpcSetModel(ctx, req)
	case "list_agents":
		res = s.rpcListAgents(ctx, req)
	case "set_agent":
		res = s.rpcSetAgent(ctx, req)
	case "send_prompt":
		res = s.rpcSendPrompt(ctx, req)
	case "cancel":
		res = s.rpcCancel(ctx, req)
	case "respond_permission":
		res = s.rpcRespondPermission(ctx, req)
	case "respond_question":
		res = s.rpcRespondQuestion(ctx, req)
	default:
		res = rpcErrRes(req.ID, "method_not_found", "unknown method: "+req.Method)
	}

	if mutating && req.CommandID != "" && res.OK {
		s.ledger.Set(req.CommandID, res)
	}
	return res
}

func (s *Server) rpcListSessions(ctx context.Context, req ReqFrame) ResFrame {
	sessions, err := s.collectSessions(ctx)
	if err != nil {
		return rpcErrRes(req.ID, "internal_error", err.Error())
	}
	result := map[string]any{"sessions": sessions}
	if projects := s.sidebarProjects(ctx); projects != nil {
		result["projects"] = projects
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: result}
}

// sidebarProjects returns the desktop sidebar project groups, or nil when no
// sidebar bridge is active (headless mode).
func (s *Server) sidebarProjects(ctx context.Context) []string {
	if s.deps.ListProjects == nil {
		return nil
	}
	return s.deps.ListProjects(ctx)
}

func (s *Server) collectSessions(ctx context.Context) ([]AgentSessionSummary, error) {
	sessions := []AgentSessionSummary{}
	if s.deps.ListSessions != nil {
		list, err := s.deps.ListSessions(ctx)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, list...)
	}
	if s.deps.ACPMgr != nil && s.sidebarProjects(ctx) == nil {
		for _, acpSess := range s.deps.ACPMgr.ListSessions() {
			if acpSess.Status == "closed" {
				continue
			}
			title := strings.TrimSpace(acpSess.Title)
			if title == "" {
				if acpSess.AgentID != "" {
					title = acpSess.AgentID
				} else {
					title = "ACP Session"
				}
			}
			sessions = append(sessions, AgentSessionSummary{
				ID:        acpSess.ID,
				Title:     title,
				AgentID:   acpSess.AgentID,
				Status:    acpSess.Status,
				Cwd:       acpSess.Cwd,
				Model:     acpSess.Model,
				Source:    "acp",
				UpdatedAt: acpSess.UpdatedAt,
			})
		}
	}
	return sessions, nil
}

func (s *Server) rpcCreateSession(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		Title       string `json:"title"`
		Model       string `json:"model"`
		AgentID     string `json:"agentId"`
		ProjectName string `json:"projectName"`
		Cwd         string `json:"cwd"`
	}
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcErrRes(req.ID, "invalid_params", "invalid params")
		}
	}
	var (
		sess AgentSessionSummary
		err  error
	)
	switch {
	case s.deps.CreateSessionWithOpts != nil:
		sess, err = s.deps.CreateSessionWithOpts(ctx, CreateSessionOpts{
			Title:       strings.TrimSpace(p.Title),
			Model:       strings.TrimSpace(p.Model),
			AgentID:     strings.TrimSpace(p.AgentID),
			ProjectName: strings.TrimSpace(p.ProjectName),
			Cwd:         strings.TrimSpace(p.Cwd),
		})
	case s.deps.CreateSession != nil:
		sess, err = s.deps.CreateSession(ctx, strings.TrimSpace(p.Title), strings.TrimSpace(p.Model))
	default:
		return rpcErrRes(req.ID, "unavailable", "create_session handler is not configured")
	}
	if err != nil {
		return rpcErrRes(req.ID, "create_failed", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"session": sess}}
}

func (s *Server) rpcDeleteSession(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.SessionID) == "" {
		return rpcErrRes(req.ID, "invalid_params", "sessionId is required")
	}
	if s.deps.DeleteSession == nil {
		return rpcErrRes(req.ID, "unavailable", "delete_session handler is not configured")
	}
	if err := s.deps.DeleteSession(ctx, p.SessionID); err != nil {
		return rpcErrRes(req.ID, "delete_failed", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"deleted": true}}
}

func (s *Server) rpcGetSessionHistory(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.SessionID) == "" {
		return rpcErrRes(req.ID, "invalid_params", "sessionId is required")
	}
	if s.deps.GetSessionHistory == nil {
		return rpcErrRes(req.ID, "unavailable", "get_session_history handler is not configured")
	}
	msgs, err := s.deps.GetSessionHistory(ctx, p.SessionID)
	if err != nil {
		return rpcErrRes(req.ID, "history_failed", err.Error())
	}
	if msgs == nil {
		msgs = []AgentMessageSummary{}
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"sessionId": p.SessionID, "messages": msgs}}
}

func (s *Server) collectModels(ctx context.Context, sessionID, agentID string) ([]ModelSummary, string, error) {
	models := []ModelSummary{}
	switch {
	case s.deps.ListModelsForAgent != nil:
		list, err := s.deps.ListModelsForAgent(ctx, sessionID, agentID)
		if err != nil {
			return nil, "", err
		}
		models = append(models, list...)
	case s.deps.ListModels != nil:
		list, err := s.deps.ListModels(ctx)
		if err != nil {
			return nil, "", err
		}
		models = append(models, list...)
	}
	active := ""
	for _, m := range models {
		if m.Active {
			active = m.ID
			break
		}
	}
	return models, active, nil
}

func (s *Server) rpcListModels(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string `json:"sessionId"`
		AgentID   string `json:"agentId"`
	}
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcErrRes(req.ID, "invalid_params", "invalid params")
		}
	}
	models, active, err := s.collectModels(ctx, strings.TrimSpace(p.SessionID), strings.TrimSpace(p.AgentID))
	if err != nil {
		return rpcErrRes(req.ID, "internal_error", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"models": models, "activeModel": active}}
}

func (s *Server) rpcSetModel(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string `json:"sessionId"`
		Model     string `json:"model"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcErrRes(req.ID, "invalid_params", "invalid params")
	}
	if strings.TrimSpace(p.SessionID) == "" || strings.TrimSpace(p.Model) == "" {
		return rpcErrRes(req.ID, "invalid_params", "sessionId and model are required")
	}
	if s.deps.SetSessionModel == nil {
		return rpcErrRes(req.ID, "unavailable", "set_model handler is not configured")
	}
	if err := s.deps.SetSessionModel(ctx, p.SessionID, p.Model); err != nil {
		return rpcErrRes(req.ID, "set_model_failed", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"sessionId": p.SessionID, "model": p.Model}}
}

func (s *Server) rpcListAgents(ctx context.Context, req ReqFrame) ResFrame {
	agents := []AgentSummary{}
	active := ""
	if s.deps.ListAgents != nil {
		list, act, err := s.deps.ListAgents(ctx)
		if err != nil {
			return rpcErrRes(req.ID, "internal_error", err.Error())
		}
		if list != nil {
			agents = list
		}
		active = act
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"agents": agents, "activeAgent": active}}
}

func (s *Server) rpcSetAgent(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string `json:"sessionId"`
		AgentID   string `json:"agentId"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcErrRes(req.ID, "invalid_params", "invalid params")
	}
	p.SessionID = strings.TrimSpace(p.SessionID)
	p.AgentID = strings.TrimSpace(p.AgentID)
	if p.SessionID == "" || p.AgentID == "" {
		return rpcErrRes(req.ID, "invalid_params", "sessionId and agentId are required")
	}
	if s.deps.SetSessionAgent == nil {
		return rpcErrRes(req.ID, "unavailable", "set_agent handler is not configured")
	}
	if err := s.deps.SetSessionAgent(ctx, p.SessionID, p.AgentID); err != nil {
		return rpcErrRes(req.ID, "set_agent_failed", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"sessionId": p.SessionID, "agentId": p.AgentID}}
}

func (s *Server) rpcSendPrompt(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string `json:"sessionId"`
		Prompt    string `json:"prompt"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcErrRes(req.ID, "invalid_params", "invalid params")
	}
	if strings.TrimSpace(p.SessionID) == "" || strings.TrimSpace(p.Prompt) == "" {
		return rpcErrRes(req.ID, "invalid_params", "sessionId and prompt are required")
	}

	if s.deps.SendPrompt != nil {
		if err := s.deps.SendPrompt(ctx, p.SessionID, p.Prompt); err != nil {
			return rpcErrRes(req.ID, "prompt_failed", err.Error())
		}
		return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"accepted": true}}
	}
	if s.deps.ACPMgr != nil {
		if _, ok := s.deps.ACPMgr.GetSession(p.SessionID); ok {
			if err := s.deps.ACPMgr.Prompt(p.SessionID, p.Prompt); err != nil {
				return rpcErrRes(req.ID, "prompt_failed", err.Error())
			}
			return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"accepted": true}}
		}
	}
	return rpcErrRes(req.ID, "unavailable", "send_prompt handler is not configured")
}

func (s *Server) rpcCancel(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcErrRes(req.ID, "invalid_params", "invalid params")
	}
	if strings.TrimSpace(p.SessionID) == "" {
		return rpcErrRes(req.ID, "invalid_params", "sessionId is required")
	}

	if s.deps.StopTurn != nil {
		if err := s.deps.StopTurn(ctx, p.SessionID); err != nil {
			return rpcErrRes(req.ID, "cancel_failed", err.Error())
		}
		return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"canceled": true}}
	}
	if s.deps.ACPMgr != nil {
		if _, ok := s.deps.ACPMgr.GetSession(p.SessionID); ok {
			if err := s.deps.ACPMgr.Cancel(p.SessionID); err != nil {
				return rpcErrRes(req.ID, "cancel_failed", err.Error())
			}
			return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"canceled": true}}
		}
	}
	return rpcErrRes(req.ID, "unavailable", "cancel handler is not configured")
}

func (s *Server) rpcRespondPermission(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string `json:"sessionId"`
		RequestID string `json:"requestId"`
		Allow     bool   `json:"allow"`
		OptionID  string `json:"optionId"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcErrRes(req.ID, "invalid_params", "invalid params")
	}
	if strings.TrimSpace(p.SessionID) == "" {
		return rpcErrRes(req.ID, "invalid_params", "sessionId is required")
	}

	if s.deps.RespondApproval != nil {
		if err := s.deps.RespondApproval(ctx, p.SessionID, p.RequestID, p.Allow, p.OptionID); err != nil {
			return rpcErrRes(req.ID, "permission_failed", err.Error())
		}
		return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"ok": true}}
	}
	if s.deps.ACPMgr != nil {
		if _, ok := s.deps.ACPMgr.GetSession(p.SessionID); ok {
			var err error
			if p.OptionID != "" {
				err = s.deps.ACPMgr.RespondPermissionOption(p.SessionID, p.RequestID, p.Allow, p.OptionID)
			} else {
				err = s.deps.ACPMgr.RespondPermission(p.SessionID, p.RequestID, p.Allow)
			}
			if err != nil {
				return rpcErrRes(req.ID, "permission_failed", err.Error())
			}
			return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"ok": true}}
		}
	}
	return rpcErrRes(req.ID, "unavailable", "respond_permission handler is not configured")
}

func (s *Server) rpcRespondQuestion(ctx context.Context, req ReqFrame) ResFrame {
	var p struct {
		SessionID string         `json:"sessionId"`
		Answers   map[string]any `json:"answers"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcErrRes(req.ID, "invalid_params", "invalid params")
	}
	if strings.TrimSpace(p.SessionID) == "" {
		return rpcErrRes(req.ID, "invalid_params", "sessionId is required")
	}
	if s.deps.RespondQuestion == nil {
		return rpcErrRes(req.ID, "unavailable", "respond_question handler is not configured")
	}
	if err := s.deps.RespondQuestion(ctx, p.SessionID, p.Answers); err != nil {
		return rpcErrRes(req.ID, "question_failed", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"ok": true}}
}

func rpcErrRes(id, code, message string) ResFrame {
	return ResFrame{
		Type: FrameRes,
		ID:   id,
		OK:   false,
		Error: &RPCError{
			Code:    code,
			Message: message,
		},
	}
}
