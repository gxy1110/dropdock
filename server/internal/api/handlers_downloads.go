package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"dropdock/server/internal/model"
	"dropdock/server/internal/netutil"
)

func (s *Server) handleDownloadProbe(w http.ResponseWriter, r *http.Request) {
	var req model.ProbeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	res, err := s.downloads.Probe(ctx, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "PROBE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleParseCurl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	parsed, err := netutil.ParseCURL(req.Command)
	if err != nil {
		writeError(w, http.StatusBadRequest, "PARSE_CURL_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, parsed)
}

func (s *Server) handleListDownloads(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	tasks, err := s.db.ListDownloadTasks(status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_DOWNLOADS_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (s *Server) handleCreateDownload(w http.ResponseWriter, r *http.Request) {
	var req model.CreateTaskRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	task, err := s.downloads.CreateTask(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "CREATE_DOWNLOAD_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (s *Server) handleBatchCreateDownload(w http.ResponseWriter, r *http.Request) {
	var req model.BatchCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	created := make([]*model.Task, 0, len(req.URLs))
	var failed []string
	for _, rawURL := range req.URLs {
		u := strings.TrimSpace(rawURL)
		if u == "" || strings.HasPrefix(u, "#") {
			continue
		}
		t, err := s.downloads.CreateTask(model.CreateTaskRequest{
			URL:              u,
			Engine:           req.Engine,
			RootID:           req.RootID,
			SaveSubdir:       req.SaveSubdir,
			UseSmartCategory: req.UseSmartCategory,
			Threads:          req.Threads,
			SpeedLimit:       req.SpeedLimit,
			Headers:          req.Headers,
			ProxyURL:         req.ProxyURL,
			InsecureTLS:      req.InsecureTLS,
			OutputFormat:     req.OutputFormat,
			YTDLPFormat:      req.YTDLPFormat,
			YTDLPExtraArgs:   req.YTDLPExtraArgs,
			CookieID:         req.CookieID,
			DuplicatePolicy:  req.DuplicatePolicy,
			MaxRetries:       req.MaxRetries,
			AllowSkipBadSegs: req.AllowSkipBadSegs,
			AutoStart:        req.AutoStart,
			AutoCloudMode:    req.AutoCloudMode,
			CloudProfileID:   req.CloudProfileID,
			CloudTargetDir:   req.CloudTargetDir,
			AutoTGMode:       req.AutoTGMode,
			TGProfileID:      req.TGProfileID,
		})
		if err != nil {
			failed = append(failed, u+": "+err.Error())
			continue
		}
		created = append(created, t)
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"created": created,
		"failed":  failed,
	})
}

func (s *Server) handlePauseDownload(w http.ResponseWriter, r *http.Request) {
	task, err := s.downloads.PauseTask(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleResumeDownload(w http.ResponseWriter, r *http.Request) {
	task, err := s.downloads.ResumeTask(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleRetryDownload(w http.ResponseWriter, r *http.Request) {
	task, err := s.downloads.RetryTask(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleDeleteDownload(w http.ResponseWriter, r *http.Request) {
	deleteFile := r.URL.Query().Get("delete_file") == "true" || r.URL.Query().Get("delete_file") == "1"
	if err := s.downloads.DeleteTask(r.PathValue("id"), deleteFile); err != nil {
		writeError(w, http.StatusNotFound, "DELETE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleDownloadToolsStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, map[string]any{
		"tools": []model.ToolStatus{
			s.downloads.FFmpeg().Status(ctx),
			s.downloads.YTDLP().Status(ctx),
		},
	})
}

func (s *Server) handleUpdateYTDLP(w http.ResponseWriter, r *http.Request) {
	settings, _ := s.db.GetDownloadSettings()
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	ver, err := s.downloads.YTDLP().Update(ctx, settings.ProxyURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_YTDLP_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": ver})
}
