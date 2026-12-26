package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dropdock/server/internal/model"
)

func (s *Server) handleListTGProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := s.db.ListTGProfiles()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_TG_PROFILES_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": profiles})
}

func (s *Server) handleCreateTGProfile(w http.ResponseWriter, r *http.Request) {
	var req model.TGProfile
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	req.ID = ""
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.ChatID) == "" || strings.TrimSpace(req.BotToken) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_TG_PROFILE", "name, bot_token and chat_id are required")
		return
	}
	if err := s.db.SaveTGProfile(&req, true); err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_TG_PROFILE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleUpdateTGProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.db.GetTGProfileSecrets(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "TG_PROFILE_NOT_FOUND", "telegram profile not found")
		return
	}

	var req struct {
		Name               *string               `json:"name"`
		Enabled            *bool                 `json:"enabled"`
		IsDefault          *bool                 `json:"is_default"`
		APIBase            *string               `json:"api_base"`
		BotToken           *string               `json:"bot_token"`
		ChatID             *string               `json:"chat_id"`
		MessageThreadID    *int64                `json:"message_thread_id"`
		LocalPathEnabled   *bool                 `json:"local_path_enabled"`
		LocalPathMaps      []model.TGPathMapping `json:"local_path_maps"`
		MaxSegmentMB       *int                  `json:"max_segment_mb"`
		TranscodeMode      *string               `json:"transcode_mode"`
		ImageDualSend      *bool                 `json:"image_dual_send"`
		CaptionTemplate    *string               `json:"caption_template"`
		DedupEnabled       *bool                 `json:"dedup_enabled"`
		DefaultLocalAction *string               `json:"default_local_action"`
		SilentSend         *bool                 `json:"silent_send"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	p := existing.Profile
	if req.Name != nil {
		p.Name = strings.TrimSpace(*req.Name)
	}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	if req.IsDefault != nil {
		p.IsDefault = *req.IsDefault
	}
	if req.APIBase != nil {
		p.APIBase = strings.TrimSpace(*req.APIBase)
	}
	updateTok := false
	if req.BotToken != nil && strings.TrimSpace(*req.BotToken) != "" {
		p.BotToken = strings.TrimSpace(*req.BotToken)
		updateTok = true
	}
	if req.ChatID != nil {
		p.ChatID = strings.TrimSpace(*req.ChatID)
	}
	if req.MessageThreadID != nil {
		p.MessageThreadID = *req.MessageThreadID
	}
	if req.LocalPathEnabled != nil {
		p.LocalPathEnabled = *req.LocalPathEnabled
	}
	if req.LocalPathMaps != nil {
		p.LocalPathMaps = req.LocalPathMaps
	}
	if req.MaxSegmentMB != nil {
		p.MaxSegmentMB = *req.MaxSegmentMB
	}
	if req.TranscodeMode != nil {
		p.TranscodeMode = *req.TranscodeMode
	}
	if req.ImageDualSend != nil {
		p.ImageDualSend = *req.ImageDualSend
	}
	if req.CaptionTemplate != nil {
		p.CaptionTemplate = *req.CaptionTemplate
	}
	if req.DedupEnabled != nil {
		p.DedupEnabled = *req.DedupEnabled
	}
	if req.DefaultLocalAction != nil {
		p.DefaultLocalAction = *req.DefaultLocalAction
	}
	if req.SilentSend != nil {
		p.SilentSend = *req.SilentSend
	}

	if err := s.db.SaveTGProfile(&p, updateTok); err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_TG_PROFILE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteTGProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.db.DeleteTGProfile(id); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_TG_PROFILE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleTestTGProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	msg, err := s.tg.TestProfile(ctx, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "TG_TEST_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
}

func (s *Server) handleListTGJobs(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	jobs, err := s.db.ListTGJobs(status, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_TG_JOBS_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) handleCreateTGJobs(w http.ResponseWriter, r *http.Request) {
	var req model.CreateTGJobRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	jobs, err := s.tg.EnqueueManual(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "CREATE_TG_JOBS_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"jobs":  jobs,
		"count": len(jobs),
	})
}

func (s *Server) handleRetryTGJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.tg.RetryJob(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "RETRY_TG_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleCancelTGJob(w http.ResponseWriter, r *http.Request) {
	if err := s.tg.CancelJob(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, "CANCEL_TG_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canceled": true})
}

func (s *Server) handleDeleteTGJob(w http.ResponseWriter, r *http.Request) {
	if err := s.tg.DeleteJob(r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_TG_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleClearTGJobs(w http.ResponseWriter, r *http.Request) {
	n, err := s.db.ClearFinishedTGJobs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CLEAR_TG_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cleared": n})
}
