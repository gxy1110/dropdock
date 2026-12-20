package api

import (
	"net/http"
	"time"

	"dropdock/server/internal/auth"
)

func (s *Server) resolveAdminSessionTTL(requestedHours int) (time.Duration, int) {
	settings, err := s.db.GetRuntimeSettings()
	maxHours := 24
	if err == nil && settings.SessionTTLHours > 0 {
		maxHours = settings.SessionTTLHours
	}
	hours := maxHours
	if requestedHours > 0 && requestedHours < maxHours {
		hours = requestedHours
	}
	if hours < 1 {
		hours = 1
	}
	return time.Duration(hours) * time.Hour, hours
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.auth.AllowAuthAttempt(r) {
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many login attempts, please wait a minute")
		return
	}
	var req struct {
		Password string `json:"password"`
		TTLHours int    `json:"ttl_hours"`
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
	ttl, ttlHours := s.resolveAdminSessionTTL(req.TTLHours)
	tok, exp, err := s.auth.IssueAdminToken(ttl)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to issue token")
		return
	}
	settings, _ := s.db.GetRuntimeSettings()
	writeJSON(w, http.StatusOK, map[string]any{
		"token":                 tok,
		"expires_at":            exp,
		"ttl_hours":             ttlHours,
		"server_id":             settings.ServerID,
		"server_name":           settings.ServerName,
		"invalidate_on_restart": settings.InvalidateOnRestart,
	})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(ctxKeyClaims).(*auth.Claims)
	settings, _ := s.db.GetRuntimeSettings()
	var exp, iat int64
	if claims != nil {
		exp = claims.ExpiresAt
		iat = claims.IssuedAt
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":         true,
		"issued_at":             iat,
		"expires_at":            exp,
		"server_id":             settings.ServerID,
		"server_name":           settings.ServerName,
		"session_ttl_hours":     settings.SessionTTLHours,
		"invalidate_on_restart": settings.InvalidateOnRestart,
	})
}

func (s *Server) handleRefreshToken(w http.ResponseWriter, r *http.Request) {
	ttl, ttlHours := s.resolveAdminSessionTTL(0)
	tok, exp, err := s.auth.IssueAdminToken(ttl)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to refresh token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"expires_at": exp,
		"ttl_hours":  ttlHours,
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
	// Issue a fresh token for the current caller so this session stays logged in while all other devices are revoked.
	ttl, _ := s.resolveAdminSessionTTL(0)
	tok, exp, _ := s.auth.IssueAdminToken(ttl)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"token":      tok,
		"expires_at": exp,
	})
}

func (s *Server) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.RevokeAllAdminTokens(); err != nil {
		writeError(w, http.StatusInternalServerError, "REVOKE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
