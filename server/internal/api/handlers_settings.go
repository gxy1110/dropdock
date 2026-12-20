package api

import (
	"net/http"

	"dropdock/server/internal/storage"
)

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	rt, err := s.db.GetRuntimeSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"runtime":          rt,
		"max_chunk_size_mb": s.cfg.MaxChunkSizeMB,
		"locked_roots":     s.cfg.Roots,
		"version":          Version,
	})
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServerName          *string `json:"server_name"`
		TrashEnabled        *bool   `json:"trash_enabled"`
		TrashTTLDays        *int    `json:"trash_ttl_days"`
		UploadTTLDays       *int    `json:"upload_ttl_days"`
		DefaultWANChunkMB   *int    `json:"default_wan_chunk_mb"`
		DefaultLANChunkMB   *int    `json:"default_lan_chunk_mb"`
		SessionTTLHours     *int    `json:"session_ttl_hours"`
		InvalidateOnRestart *bool   `json:"invalidate_on_restart"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	updated, err := s.db.UpdateRuntimeSettings(func(st *storage.RuntimeSettings) {
		if req.ServerName != nil {
			st.ServerName = *req.ServerName
		}
		if req.TrashEnabled != nil {
			st.TrashEnabled = *req.TrashEnabled
		}
		if req.TrashTTLDays != nil {
			st.TrashTTLDays = *req.TrashTTLDays
		}
		if req.UploadTTLDays != nil {
			st.UploadTTLDays = *req.UploadTTLDays
		}
		if req.DefaultWANChunkMB != nil {
			st.DefaultWANChunkMB = *req.DefaultWANChunkMB
		}
		if req.DefaultLANChunkMB != nil {
			st.DefaultLANChunkMB = *req.DefaultLANChunkMB
		}
		if req.SessionTTLHours != nil {
			st.SessionTTLHours = *req.SessionTTLHours
		}
		if req.InvalidateOnRestart != nil {
			st.InvalidateOnRestart = *req.InvalidateOnRestart
		}
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"runtime": updated,
	})
}
