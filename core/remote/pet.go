package remote

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// PetFrameRect describes one frame rectangle inside a pet spritesheet.
type PetFrameRect struct {
	X   int `json:"x"`
	Y   int `json:"y"`
	W   int `json:"w"`
	H   int `json:"h"`
	Row int `json:"row"`
}

// PetOption describes an installed pet pack.
type PetOption struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

// PetConfigResponse describes the active pet configuration and spritesheet layout.
type PetConfigResponse struct {
	ShowPet       bool           `json:"showPet"`
	PetID         string         `json:"petId"`
	DisplayName   string         `json:"displayName"`
	Size          float32        `json:"size"`
	OffsetRight   float32        `json:"offsetRight"`
	OffsetBottom  float32        `json:"offsetBottom"`
	FPS           int            `json:"fps"`
	HasSprite     bool           `json:"hasSprite"`
	Frames        []PetFrameRect `json:"frames,omitempty"`
	AvailablePets []PetOption    `json:"availablePets,omitempty"`
}

// PetUpdateReq updates pet visibility, selection, size, or position.
type PetUpdateReq struct {
	ShowPet      *bool    `json:"showPet,omitempty"`
	PetID        *string  `json:"petId,omitempty"`
	Size         *float32 `json:"size,omitempty"`
	OffsetRight  *float32 `json:"offsetRight,omitempty"`
	OffsetBottom *float32 `json:"offsetBottom,omitempty"`
}

func (s *Server) handlePetGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.GetPet == nil {
		writeJSON(w, http.StatusOK, PetConfigResponse{ShowPet: false})
		return
	}
	cfg, err := s.deps.GetPet(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "pet_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handlePetUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	dev, _ := deviceFromContext(r.Context())
	if err := RequireMutation(dev.Role); err != nil {
		writeJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	if s.deps.UpdatePet == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "pet update not configured")
		return
	}
	var req PetUpdateReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	cfg, err := s.deps.UpdatePet(r.Context(), req)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "pet_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handlePetSprite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	if s.deps.GetPetSprite == nil {
		writeJSONError(w, http.StatusNotFound, "not_found", "pet sprite not configured")
		return
	}
	petID := strings.TrimSpace(r.URL.Query().Get("id"))
	data, ct, err := s.deps.GetPetSprite(r.Context(), petID)
	if err != nil || len(data) == 0 {
		writeJSONError(w, http.StatusNotFound, "not_found", "pet sprite not found")
		return
	}
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// Keep context import used if needed by future handlers.
var _ = context.Background
