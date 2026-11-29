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
		OriginPatterns: s.origin.HostPatterns(),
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
	case "send_prompt", "cancel", "respond_permission", "respond_question":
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
	var sessions []AgentSessionSummary
	if s.deps.ListSessions != nil {
		list, err := s.deps.ListSessions(ctx)
		if err != nil {
			return rpcErrRes(req.ID, "internal_error", err.Error())
		}
		sessions = append(sessions, list...)
	}
	if s.deps.ACPMgr != nil {
		for _, acpSess := range s.deps.ACPMgr.ListSessions() {
			sessions = append(sessions, AgentSessionSummary{
				ID:        acpSess.ID,
				Title:     acpSess.Title,
				AgentID:   acpSess.AgentID,
				Status:    acpSess.Status,
				Cwd:       acpSess.Cwd,
				Model:     acpSess.Model,
				Source:    "acp",
				UpdatedAt: acpSess.UpdatedAt,
			})
		}
	}
	return ResFrame{
		Type:   FrameRes,
		ID:     req.ID,
		OK:     true,
		Result: map[string]any{"sessions": sessions},
	}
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

	if s.deps.ACPMgr != nil {
		if _, ok := s.deps.ACPMgr.GetSession(p.SessionID); ok {
			if err := s.deps.ACPMgr.Prompt(p.SessionID, p.Prompt); err != nil {
				return rpcErrRes(req.ID, "prompt_failed", err.Error())
			}
			return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"accepted": true}}
		}
	}
	if s.deps.SendPrompt == nil {
		return rpcErrRes(req.ID, "unavailable", "send_prompt handler is not configured")
	}
	if err := s.deps.SendPrompt(ctx, p.SessionID, p.Prompt); err != nil {
		return rpcErrRes(req.ID, "prompt_failed", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"accepted": true}}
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

	if s.deps.ACPMgr != nil {
		if _, ok := s.deps.ACPMgr.GetSession(p.SessionID); ok {
			if err := s.deps.ACPMgr.Cancel(p.SessionID); err != nil {
				return rpcErrRes(req.ID, "cancel_failed", err.Error())
			}
			return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"canceled": true}}
		}
	}
	if s.deps.StopTurn == nil {
		return rpcErrRes(req.ID, "unavailable", "cancel handler is not configured")
	}
	if err := s.deps.StopTurn(ctx, p.SessionID); err != nil {
		return rpcErrRes(req.ID, "cancel_failed", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"canceled": true}}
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
	if s.deps.RespondApproval == nil {
		return rpcErrRes(req.ID, "unavailable", "respond_permission handler is not configured")
	}
	if err := s.deps.RespondApproval(ctx, p.SessionID, p.RequestID, p.Allow, p.OptionID); err != nil {
		return rpcErrRes(req.ID, "permission_failed", err.Error())
	}
	return ResFrame{Type: FrameRes, ID: req.ID, OK: true, Result: map[string]any{"ok": true}}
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
