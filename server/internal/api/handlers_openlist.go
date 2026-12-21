package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dropdock/server/internal/model"
)

func (s *Server) handleListOpenListProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := s.db.ListOpenListProfiles()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_PROFILES_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": profiles})
}

func (s *Server) handleCreateOpenListProfile(w http.ResponseWriter, r *http.Request) {
	var req model.OpenListProfile
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	req.ID = ""
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.BaseURL) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PROFILE", "name and base_url are required")
		return
	}
	if err := s.db.SaveOpenListProfile(&req, true, true); err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_PROFILE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleUpdateOpenListProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.db.GetOpenListProfileSecrets(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", "openlist profile not found")
		return
	}

	var req struct {
		Name                  *string                      `json:"name"`
		BaseURL               *string                      `json:"base_url"`
		AuthMode              *string                      `json:"auth_mode"`
		Username              *string                      `json:"username"`
		Password              *string                      `json:"password"`
		StaticToken           *string                      `json:"static_token"`
		UseHashLogin          *bool                        `json:"use_hash_login"`
		DefaultTargetDir      *string                      `json:"default_target_dir"`
		DefaultTransferMode   *string                      `json:"default_transfer_mode"`
		DefaultConflictPolicy *string                      `json:"default_conflict_policy"`
		DefaultLocalAction    *string                      `json:"default_local_action"`
		PathMappings          []model.OpenListPathMapping  `json:"path_mappings"`
		TargetPresets         []model.OpenListTargetPreset `json:"target_presets"`
		Enabled               *bool                        `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	p := existing.Profile
	if req.Name != nil {
		p.Name = strings.TrimSpace(*req.Name)
	}
	if req.BaseURL != nil {
		p.BaseURL = strings.TrimSpace(*req.BaseURL)
	}
	if req.AuthMode != nil {
		p.AuthMode = *req.AuthMode
	}
	if req.Username != nil {
		p.Username = strings.TrimSpace(*req.Username)
	}
	updatePw := false
	if req.Password != nil && *req.Password != "" {
		p.Password = *req.Password
		updatePw = true
	}
	updateTok := false
	if req.StaticToken != nil && *req.StaticToken != "" {
		p.StaticToken = *req.StaticToken
		updateTok = true
	}
	if req.UseHashLogin != nil {
		p.UseHashLogin = *req.UseHashLogin
	}
	if req.DefaultTargetDir != nil {
		p.DefaultTargetDir = *req.DefaultTargetDir
	}
	if req.DefaultTransferMode != nil {
		p.DefaultTransferMode = *req.DefaultTransferMode
	}
	if req.DefaultConflictPolicy != nil {
		p.DefaultConflictPolicy = *req.DefaultConflictPolicy
	}
	if req.DefaultLocalAction != nil {
		p.DefaultLocalAction = *req.DefaultLocalAction
	}
	if req.PathMappings != nil {
		p.PathMappings = req.PathMappings
	}
	if req.TargetPresets != nil {
		p.TargetPresets = req.TargetPresets
	}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}

	if err := s.db.SaveOpenListProfile(&p, updatePw, updateTok); err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_PROFILE_FAILED", err.Error())
		return
	}
	s.openlist.InvalidateProfileClient(id)
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteOpenListProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.openlist.InvalidateProfileClient(id)
	if err := s.db.DeleteOpenListProfile(id); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_PROFILE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleTestOpenListProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	msg, err := s.openlist.TestProfile(ctx, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "OPENLIST_TEST_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
}

func (s *Server) handleBrowseOpenListRemote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Path    string `json:"path"`
		Refresh bool   `json:"refresh"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if req.Path == "" {
		req.Path = "/"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	entries, err := s.openlist.BrowseRemote(ctx, id, req.Path, req.Refresh)
	if err != nil {
		writeError(w, http.StatusBadRequest, "OPENLIST_BROWSE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":    req.Path,
		"entries": entries,
	})
}

func (s *Server) handleListOpenListJobs(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	jobs, err := s.db.ListOpenListJobs(status, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_JOBS_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) handleCreateOpenListJobs(w http.ResponseWriter, r *http.Request) {
	var req model.CreateOpenListJobRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	jobs, err := s.openlist.EnqueueManual(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "CREATE_JOBS_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"jobs":  jobs,
		"count": len(jobs),
	})
}

func (s *Server) handleRetryOpenListJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.openlist.RetryJob(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "RETRY_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleCancelOpenListJob(w http.ResponseWriter, r *http.Request) {
	if err := s.openlist.CancelJob(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, "CANCEL_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canceled": true})
}

func (s *Server) handleDeleteOpenListJob(w http.ResponseWriter, r *http.Request) {
	if err := s.openlist.DeleteJob(r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleClearOpenListJobs(w http.ResponseWriter, r *http.Request) {
	n, err := s.db.ClearFinishedOpenListJobs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CLEAR_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cleared": n})
}
