package remote

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type ctxKeyDevice struct{}

const maxFSReadBytes = 2 * 1024 * 1024 // 2 MiB

func deviceFromContext(ctx context.Context) (DeviceRecord, bool) {
	dev, ok := ctx.Value(ctxKeyDevice{}).(DeviceRecord)
	return dev, ok
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authz := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(authz, "Bearer ") {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized", "missing bearer token")
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
		dev, ok := s.store.VerifyToken(token)
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized", "invalid or revoked token")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyDevice{}, dev)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"protocolVersion": ProtocolVersion,
	})
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"protocolVersion": ProtocolVersion,
		"workspace":       s.deps.WorkspaceRoot,
		"role":            dev.Role,
		"deviceId":        dev.ID,
		"deviceName":      dev.Name,
		"epoch":           s.events.Epoch(),
		"latestSeq":       s.events.LatestSeq(),
	})
}

func (s *Server) handleFSTree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.Explorer == nil || s.deps.WorkspaceRoot == "" {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "workspace explorer is not configured")
		return
	}

	reqPath := r.URL.Query().Get("path")
	confined, err := ConfinePath(s.deps.WorkspaceRoot, reqPath)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrPathOutsideRoot) {
			status = http.StatusForbidden
		}
		writeJSONError(w, status, "invalid_path", err.Error())
		return
	}

	depth := 2
	if rawDepth := r.URL.Query().Get("depth"); rawDepth != "" {
		if parsed, err := strconv.Atoi(rawDepth); err == nil && parsed > 0 && parsed <= 8 {
			depth = parsed
		}
	}

	tree, err := s.deps.Explorer.GetTreeForDir(confined, depth)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "fs_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": tree})
}

func (s *Server) handleFSRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	reqPath := r.URL.Query().Get("path")
	if strings.TrimSpace(reqPath) == "" {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "path query parameter is required")
		return
	}
	confined, err := ConfinePath(s.deps.WorkspaceRoot, reqPath)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrPathOutsideRoot) {
			status = http.StatusForbidden
		}
		writeJSONError(w, status, "invalid_path", err.Error())
		return
	}

	info, err := os.Stat(confined)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "not_found", "file not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "fs_error", err.Error())
		return
	}
	if info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "is_directory", "cannot read a directory")
		return
	}

	f, err := os.Open(confined)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "fs_error", err.Error())
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxFSReadBytes+1))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "fs_error", err.Error())
		return
	}
	truncated := false
	if len(data) > maxFSReadBytes {
		data = data[:maxFSReadBytes]
		truncated = true
	}

	relPath := reqPath
	if absRoot, err := filepath.Abs(s.deps.WorkspaceRoot); err == nil {
		if resolved, err := filepath.EvalSymlinks(absRoot); err == nil {
			absRoot = resolved
		}
		if rel, err := filepath.Rel(absRoot, confined); err == nil {
			relPath = filepath.ToSlash(rel)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"path":      relPath,
		"size":      info.Size(),
		"truncated": truncated,
		"content":   string(data),
	})
}

func (s *Server) handleFSWrite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	if err := RequireMutation(dev.Role); err != nil {
		writeJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	var body struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxFSReadBytes+64*1024)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(body.Path) == "" {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "path is required")
		return
	}
	if len(body.Content) > maxFSReadBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "too_large", "file content exceeds 2 MiB limit")
		return
	}
	confined, err := ConfinePath(s.deps.WorkspaceRoot, body.Path)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrPathOutsideRoot) {
			status = http.StatusForbidden
		}
		writeJSONError(w, status, "invalid_path", err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(confined), 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "fs_error", err.Error())
		return
	}
	if err := os.WriteFile(confined, []byte(body.Content), 0o644); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "fs_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": body.Path, "size": len(body.Content)})
}

func (s *Server) handleGitStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.GitEngine == nil || s.deps.WorkspaceRoot == "" {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "git engine is not configured")
		return
	}
	status, err := s.deps.GitEngine.GetStatus(r.Context(), s.deps.WorkspaceRoot)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "git_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleGitDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.GitEngine == nil || s.deps.WorkspaceRoot == "" {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "git engine is not configured")
		return
	}

	reqPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if reqPath == "" {
		diff, err := s.deps.GitEngine.GetWorkingTreeDiff(r.Context(), s.deps.WorkspaceRoot)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "git_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"diff": diff})
		return
	}

	confined, err := ConfinePath(s.deps.WorkspaceRoot, reqPath)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrPathOutsideRoot) {
			status = http.StatusForbidden
		}
		writeJSONError(w, status, "invalid_path", err.Error())
		return
	}
	absRoot, _ := filepath.Abs(s.deps.WorkspaceRoot)
	if resolved, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = resolved
	}
	rel, err := filepath.Rel(absRoot, confined)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_path", err.Error())
		return
	}
	relSlash := filepath.ToSlash(rel)

	diff, err := s.deps.GitEngine.GetFileDiff(r.Context(), s.deps.WorkspaceRoot, relSlash)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "git_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": relSlash, "diff": diff})
}

func (s *Server) handleGitStage(w http.ResponseWriter, r *http.Request) {
	s.handleGitStageToggle(w, r, true)
}

func (s *Server) handleGitUnstage(w http.ResponseWriter, r *http.Request) {
	s.handleGitStageToggle(w, r, false)
}

func (s *Server) handleGitStageToggle(w http.ResponseWriter, r *http.Request, stage bool) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	if err := RequireMutation(dev.Role); err != nil {
		writeJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	if s.deps.GitEngine == nil || s.deps.WorkspaceRoot == "" {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "git engine is not configured")
		return
	}
	var body struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	var relPaths []string
	absRoot, _ := filepath.Abs(s.deps.WorkspaceRoot)
	if resolved, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = resolved
	}
	for _, p := range body.Paths {
		confined, err := ConfinePath(s.deps.WorkspaceRoot, p)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, ErrPathOutsideRoot) {
				status = http.StatusForbidden
			}
			writeJSONError(w, status, "invalid_path", err.Error())
			return
		}
		if rel, err := filepath.Rel(absRoot, confined); err == nil {
			relPaths = append(relPaths, filepath.ToSlash(rel))
		}
	}
	if len(relPaths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "paths is required")
		return
	}
	var err error
	if stage {
		err = s.deps.GitEngine.Stage(r.Context(), s.deps.WorkspaceRoot, relPaths)
	} else {
		err = s.deps.GitEngine.Unstage(r.Context(), s.deps.WorkspaceRoot, relPaths)
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "git_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGitCommit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	if err := RequireMutation(dev.Role); err != nil {
		writeJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	if s.deps.GitEngine == nil || s.deps.WorkspaceRoot == "" {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "git engine is not configured")
		return
	}
	var body struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	msg := strings.TrimSpace(body.Message)
	if msg == "" {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "message is required")
		return
	}
	if err := s.deps.GitEngine.Commit(r.Context(), s.deps.WorkspaceRoot, msg); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "git_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleBoardTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.BoardMgr == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "board manager is not configured")
		return
	}
	tasks, err := s.deps.BoardMgr.ListTasks(s.deps.WorkspaceRoot)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "board_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	sessions, err := s.collectSessions(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	q := r.URL.Query()
	models, active, err := s.collectModels(r.Context(), strings.TrimSpace(q.Get("sessionId")), strings.TrimSpace(q.Get("agentId")))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models, "activeModel": active})
}

func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.GetTheme == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "theme is not configured")
		return
	}
	theme, err := s.deps.GetTheme(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "theme_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, theme)
}

func (s *Server) handleThemeBackground(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.GetBackgroundImage == nil {
		writeJSONError(w, http.StatusNotFound, "not_found", "no background image configured")
		return
	}
	data, contentType, err := s.deps.GetBackgroundImage(r.Context())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "not_found", "background image not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "theme_error", err.Error())
		return
	}
	if len(data) == 0 {
		writeJSONError(w, http.StatusNotFound, "not_found", "no background image configured")
		return
	}
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": s.store.ListDevices()})
}

func (s *Server) handleDeviceRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	if err := RequireMutation(dev.Role); err != nil {
		writeJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}

	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(body.ID) == "" {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "id is required")
		return
	}
	if err := s.store.RevokeDevice(body.ID); err != nil {
		if errors.Is(err, ErrDeviceNotFound) {
			writeJSONError(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "store_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": body.ID})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": RPCError{Code: code, Message: message},
	})
}
