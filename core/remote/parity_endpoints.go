package remote

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/hasdev/forge-ade/core/snapshots"
)

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(s.deps.WorkspaceRoot)
	if root == "" {
		writeJSONError(w, http.StatusBadRequest, "no_workspace", "workspace root is empty")
		return
	}
	mgr := snapshots.NewManager(root)
	switch r.Method {
	case http.MethodGet:
		list, err := mgr.List()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "snapshot_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"snapshots": list})
	case http.MethodPost:
		var req struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		snap, err := mgr.Create(req.Name, req.Description)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "snapshot_create_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"snapshot": snap})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) handleProjectMemory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	root := strings.TrimSpace(s.deps.WorkspaceRoot)
	if root == "" {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	data, err := os.ReadFile(filepath.Join(root, ".forge", "memory.json"))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	var items any
	if json.Unmarshal(data, &items) != nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
