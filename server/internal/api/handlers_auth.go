package api

import (
	"net/http"
	"time"
)

const adminTokenTTL = 7 * 24 * time.Hour

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.auth.AllowAuthAttempt(r) {
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many login attempts, please wait a minute")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	ok, err := s.auth.VerifyAdminPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to verify password")
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "incorrect password")
		return
	}
	tok, exp, err := s.auth.IssueAdminToken(adminTokenTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to issue token")
		return
	}
	settings, _ := s.db.GetRuntimeSettings()
	writeJSON(w, http.StatusOK, map[string]any{
		"token":       tok,
		"expires_at":  exp,
		"server_id":   settings.ServerID,
		"server_name": settings.ServerName,
	})
}

func (s *Server) handleRefreshToken(w http.ResponseWriter, r *http.Request) {
	tok, exp, err := s.auth.IssueAdminToken(adminTokenTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to refresh token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"expires_at": exp,
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if err := s.auth.ChangeAdminPassword(req.CurrentPassword, req.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, "PASSWORD_CHANGE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
