package remote

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Haslab-dev/RakitKode/events"
	"github.com/coder/websocket/wsjson"
)

func (s *Server) handleWSTerminal(w http.ResponseWriter, r *http.Request) {
	conn, err := s.acceptWS(w, r)
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	var writeMu sync.Mutex
	_, dev, ok := authenticateWS(ctx, conn, s.store, &writeMu)
	if !ok {
		return
	}

	termEpoch := NewEpoch()
	var seqCounter atomic.Uint64

	if err := writeWSJSON(ctx, conn, &writeMu, AuthOKFrame{
		Type:            FrameAuthOK,
		ProtocolVersion: ProtocolVersion,
		Epoch:           termEpoch,
		LatestSeq:       0,
		Role:            dev.Role,
	}); err != nil {
		return
	}

	var attachedMu sync.RWMutex
	attached := make(map[string]struct{})
	isAttached := func(id string) bool {
		attachedMu.RLock()
		defer attachedMu.RUnlock()
		_, ok := attached[id]
		return ok
	}
	setAttached := func(id string) {
		attachedMu.Lock()
		attached[id] = struct{}{}
		attachedMu.Unlock()
	}

	termCh := make(chan events.Event, 512)
	var unsubs []func()
	if s.deps.Bus != nil {
		for _, evType := range []events.EventType{
			events.TerminalOpened,
			events.TerminalOutput,
			events.TerminalClosed,
			events.TerminalResized,
		} {
			unsub := s.deps.Bus.Subscribe(evType, func(ev events.Event) {
				select {
				case termCh <- ev:
				default:
					// Drop rather than blocking the bus on a slow terminal consumer.
				}
			})
			unsubs = append(unsubs, unsub)
		}
	}
	defer func() {
		for _, unsub := range unsubs {
			unsub()
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(s.cfg.PingInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-termCh:
				if ev.Type == events.TerminalOutput {
					id, _ := ev.Data["id"].(string)
					if id == "" || !isAttached(id) {
						continue
					}
				}
				frame := EventFrame{
					Type:      FrameEvent,
					Epoch:     termEpoch,
					Seq:       seqCounter.Add(1),
					EventType: string(ev.Type),
					Payload:   cloneMap(ev.Data),
				}
				if err := writeWSJSON(ctx, conn, &writeMu, frame); err != nil {
					select {
					case errCh <- err:
					default:
					}
					return
				}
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
		case FrameReq:
			req := ReqFrame{
				Type:      FrameReq,
				ID:        in.ID,
				CommandID: in.CommandID,
				Method:    in.Method,
				Params:    in.Params,
			}
			res, scrollback := s.dispatchTerminalRPC(dev, req, setAttached)
			if err := writeWSJSON(ctx, conn, &writeMu, res); err != nil {
				return
			}
			if scrollback != nil {
				scrollback.Epoch = termEpoch
				scrollback.Seq = seqCounter.Add(1)
				if err := writeWSJSON(ctx, conn, &writeMu, scrollback); err != nil {
					return
				}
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

func isTerminalMutatingMethod(method string) bool {
	switch method {
	case "create", "write", "resize", "close":
		return true
	default:
		return false
	}
}

func (s *Server) dispatchTerminalRPC(dev DeviceRecord, req ReqFrame, setAttached func(string)) (ResFrame, *EventFrame) {
	if isTerminalMutatingMethod(req.Method) {
		if err := RequireMutation(dev.Role); err != nil {
			return rpcErrRes(req.ID, "forbidden", err.Error()), nil
		}
	}
	if s.deps.ShellMgr == nil {
		return rpcErrRes(req.ID, "unavailable", "terminal manager is not configured"), nil
	}

	switch req.Method {
	case "list":
		sessions := s.deps.ShellMgr.List()
		return ResFrame{
			Type:   FrameRes,
			ID:     req.ID,
			OK:     true,
			Result: map[string]any{"sessions": sessions},
		}, nil

	case "attach":
		var p struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.ID) == "" {
			return rpcErrRes(req.ID, "invalid_params", "id is required"), nil
		}
		sess, ok := s.deps.ShellMgr.Get(p.ID)
		if !ok {
			return rpcErrRes(req.ID, "not_found", "terminal session not found"), nil
		}
		setAttached(p.ID)
		var scrollback *EventFrame
		if recent := sess.RecentOutput(32 * 1024); recent != "" {
			scrollback = &EventFrame{
				Type:      FrameEvent,
				EventType: string(events.TerminalOutput),
				Payload: map[string]any{
					"id":         p.ID,
					"data":       recent,
					"scrollback": true,
				},
			}
		}
		return ResFrame{
			Type:   FrameRes,
			ID:     req.ID,
			OK:     true,
			Result: map[string]any{"session": sess},
		}, scrollback

	case "create":
		var p struct {
			Name   string `json:"name"`
			Folder string `json:"folder"`
		}
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &p); err != nil {
				return rpcErrRes(req.ID, "invalid_params", "invalid params"), nil
			}
		}
		folder := p.Folder
		if s.deps.WorkspaceRoot != "" {
			confined, err := ConfinePath(s.deps.WorkspaceRoot, folder)
			if err != nil {
				code := "invalid_path"
				if errors.Is(err, ErrPathOutsideRoot) {
					code = "forbidden"
				}
				return rpcErrRes(req.ID, code, err.Error()), nil
			}
			folder = confined
		}
		sess, err := s.deps.ShellMgr.CreateShell(p.Name, folder)
		if err != nil {
			return rpcErrRes(req.ID, "create_failed", err.Error()), nil
		}
		setAttached(sess.ID)
		return ResFrame{
			Type:   FrameRes,
			ID:     req.ID,
			OK:     true,
			Result: map[string]any{"session": sess},
		}, nil

	case "write":
		var p struct {
			ID   string `json:"id"`
			Data string `json:"data"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.ID) == "" {
			return rpcErrRes(req.ID, "invalid_params", "id and data are required"), nil
		}
		n, err := s.deps.ShellMgr.Write(p.ID, []byte(p.Data))
		if err != nil {
			return rpcErrRes(req.ID, "write_failed", err.Error()), nil
		}
		return ResFrame{
			Type:   FrameRes,
			ID:     req.ID,
			OK:     true,
			Result: map[string]any{"written": n},
		}, nil

	case "resize":
		var p struct {
			ID   string `json:"id"`
			Rows uint16 `json:"rows"`
			Cols uint16 `json:"cols"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.ID) == "" || p.Rows == 0 || p.Cols == 0 {
			return rpcErrRes(req.ID, "invalid_params", "id, rows, and cols are required"), nil
		}
		if err := s.deps.ShellMgr.Resize(p.ID, p.Rows, p.Cols); err != nil {
			return rpcErrRes(req.ID, "resize_failed", err.Error()), nil
		}
		return ResFrame{
			Type:   FrameRes,
			ID:     req.ID,
			OK:     true,
			Result: map[string]any{"ok": true},
		}, nil

	case "close":
		var p struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.ID) == "" {
			return rpcErrRes(req.ID, "invalid_params", "id is required"), nil
		}
		if err := s.deps.ShellMgr.Stop(p.ID); err != nil {
			return rpcErrRes(req.ID, "close_failed", err.Error()), nil
		}
		return ResFrame{
			Type:   FrameRes,
			ID:     req.ID,
			OK:     true,
			Result: map[string]any{"closed": true},
		}, nil

	default:
		return rpcErrRes(req.ID, "method_not_found", "unknown terminal method: "+req.Method), nil
	}
}
