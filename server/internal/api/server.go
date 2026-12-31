package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"dropdock/server/internal/auth"
	"dropdock/server/internal/config"
	"dropdock/server/internal/dl"
	"dropdock/server/internal/fsops"
	"dropdock/server/internal/links"
	"dropdock/server/internal/notify"
	"dropdock/server/internal/openlist"
	"dropdock/server/internal/storage"
	"dropdock/server/internal/tg"
	"dropdock/server/internal/upload"
	"dropdock/server/internal/webembed"
)

const Version = "0.3.0"

type Server struct {
	cfg        *config.Config
	db         *storage.DB
	auth       *auth.Service
	trash      *fsops.TrashService
	uploads    *upload.Manager
	links      *links.Service
	downloads  *dl.Manager
	openlist   *openlist.Manager
	tg         *tg.Manager
	notifier   *notify.Notifier
	wsHub      *WSHub
	previewSem chan struct{}
	mux        *http.ServeMux
}

func NewServer(
	cfg *config.Config,
	db *storage.DB,
	authSvc *auth.Service,
	trashSvc *fsops.TrashService,
	uploadMgr *upload.Manager,
	linkSvc *links.Service,
	dlMgr *dl.Manager,
	olMgr *openlist.Manager,
	tgMgr *tg.Manager,
	notifier *notify.Notifier,
	wsHub *WSHub,
) *Server {
	s := &Server{
		cfg:        cfg,
		db:         db,
		auth:       authSvc,
		trash:      trashSvc,
		uploads:    uploadMgr,
		links:      linkSvc,
		downloads:  dlMgr,
		openlist:   olMgr,
		tg:         tgMgr,
		notifier:   notifier,
		wsHub:      wsHub,
		previewSem: make(chan struct{}, 2),
		mux:        http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.corsMiddleware(s.recoveryMiddleware(s.mux))
}

func (s *Server) registerRoutes() {
	// Health & LAN/WAN discovery
	s.mux.HandleFunc("GET /api/ping", s.handlePing)
	s.mux.HandleFunc("GET /api/health", s.handlePing)

	// WebSocket live event stream
	s.mux.HandleFunc("GET /api/ws", s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if s.wsHub != nil {
			s.wsHub.ServeHTTP(w, r)
		} else {
			writeError(w, http.StatusServiceUnavailable, "WS_UNAVAILABLE", "websocket disabled")
		}
	}))

	// Auth
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("GET /api/auth/me", s.requireAdmin(s.handleAuthMe))
	s.mux.HandleFunc("POST /api/auth/refresh", s.requireAdmin(s.handleRefreshToken))
	s.mux.HandleFunc("POST /api/auth/password", s.requireAdmin(s.handleChangePassword))
	s.mux.HandleFunc("POST /api/auth/logout-all", s.requireAdmin(s.handleLogoutAll))

	// Roots & File management
	s.mux.HandleFunc("GET /api/roots", s.requireAdmin(s.handleListRoots))
	s.mux.HandleFunc("GET /api/files", s.requireAdmin(s.handleListFiles))
	s.mux.HandleFunc("POST /api/files/mkdir", s.requireAdmin(s.handleMkdir))
	s.mux.HandleFunc("POST /api/files/rename", s.requireAdmin(s.handleRename))
	s.mux.HandleFunc("POST /api/files/move", s.requireAdmin(s.handleMove))
	s.mux.HandleFunc("DELETE /api/files", s.requireAdmin(s.handleDeleteFiles))
	s.mux.HandleFunc("GET /api/files/download", s.requireAdmin(s.handleDownloadFile))
	s.mux.HandleFunc("POST /api/files/download-zip", s.requireAdmin(s.handleDownloadZip))
	s.mux.HandleFunc("GET /api/files/preview-meta", s.requireAdmin(s.handlePreviewMeta))
	s.mux.HandleFunc("GET /api/files/preview", s.requireAdmin(s.handlePreviewFile))

	// Trash
	s.mux.HandleFunc("GET /api/trash", s.requireAdmin(s.handleListTrash))
	s.mux.HandleFunc("POST /api/trash/restore", s.requireAdmin(s.handleRestoreTrash))
	s.mux.HandleFunc("DELETE /api/trash", s.requireAdmin(s.handlePurgeTrash))

	// Resumable Uploads (Admin)
	s.mux.HandleFunc("GET /api/uploads", s.requireAdmin(s.handleListUploads))
	s.mux.HandleFunc("POST /api/uploads/init", s.requireAdmin(s.handleUploadInit))
	s.mux.HandleFunc("POST /api/uploads/clear", s.requireAdmin(s.handleUploadClearFinished))
	s.mux.HandleFunc("GET /api/uploads/{id}/status", s.requireAdmin(s.handleUploadStatus))
	s.mux.HandleFunc("PUT /api/uploads/{id}/chunks/{index}", s.requireAdmin(s.handleUploadChunk))
	s.mux.HandleFunc("POST /api/uploads/{id}/complete", s.requireAdmin(s.handleUploadComplete))
	s.mux.HandleFunc("DELETE /api/uploads/{id}", s.requireAdmin(s.handleUploadCancel))

	// Offline Downloads (StreamDock merged engine)
	s.mux.HandleFunc("POST /api/downloads/probe", s.requireAdmin(s.handleDownloadProbe))
	s.mux.HandleFunc("POST /api/downloads/parse-curl", s.requireAdmin(s.handleParseCurl))
	s.mux.HandleFunc("GET /api/downloads", s.requireAdmin(s.handleListDownloads))
	s.mux.HandleFunc("POST /api/downloads", s.requireAdmin(s.handleCreateDownload))
	s.mux.HandleFunc("POST /api/downloads/batch", s.requireAdmin(s.handleBatchCreateDownload))
	s.mux.HandleFunc("POST /api/downloads/{id}/pause", s.requireAdmin(s.handlePauseDownload))
	s.mux.HandleFunc("POST /api/downloads/{id}/resume", s.requireAdmin(s.handleResumeDownload))
	s.mux.HandleFunc("POST /api/downloads/{id}/retry", s.requireAdmin(s.handleRetryDownload))
	s.mux.HandleFunc("DELETE /api/downloads/{id}", s.requireAdmin(s.handleDeleteDownload))
	s.mux.HandleFunc("GET /api/downloads/tools", s.requireAdmin(s.handleDownloadToolsStatus))
	s.mux.HandleFunc("POST /api/downloads/tools/update-ytdlp", s.requireAdmin(s.handleUpdateYTDLP))

	// OpenList Multi-Instance & Cloud Transfers
	s.mux.HandleFunc("GET /api/openlist/profiles", s.requireAdmin(s.handleListOpenListProfiles))
	s.mux.HandleFunc("POST /api/openlist/profiles", s.requireAdmin(s.handleCreateOpenListProfile))
	s.mux.HandleFunc("PATCH /api/openlist/profiles/{id}", s.requireAdmin(s.handleUpdateOpenListProfile))
	s.mux.HandleFunc("DELETE /api/openlist/profiles/{id}", s.requireAdmin(s.handleDeleteOpenListProfile))
	s.mux.HandleFunc("POST /api/openlist/profiles/{id}/test", s.requireAdmin(s.handleTestOpenListProfile))
	s.mux.HandleFunc("POST /api/openlist/profiles/{id}/browse", s.requireAdmin(s.handleBrowseOpenListRemote))
	s.mux.HandleFunc("GET /api/openlist/jobs", s.requireAdmin(s.handleListOpenListJobs))
	s.mux.HandleFunc("POST /api/openlist/jobs", s.requireAdmin(s.handleCreateOpenListJobs))
	s.mux.HandleFunc("POST /api/openlist/jobs/{id}/retry", s.requireAdmin(s.handleRetryOpenListJob))
	s.mux.HandleFunc("POST /api/openlist/jobs/{id}/cancel", s.requireAdmin(s.handleCancelOpenListJob))
	s.mux.HandleFunc("DELETE /api/openlist/jobs/{id}", s.requireAdmin(s.handleDeleteOpenListJob))
	s.mux.HandleFunc("POST /api/openlist/jobs/clear", s.requireAdmin(s.handleClearOpenListJobs))

	// Telegram Push Profiles & Jobs
	s.mux.HandleFunc("GET /api/tg/profiles", s.requireAdmin(s.handleListTGProfiles))
	s.mux.HandleFunc("POST /api/tg/profiles", s.requireAdmin(s.handleCreateTGProfile))
	s.mux.HandleFunc("PATCH /api/tg/profiles/{id}", s.requireAdmin(s.handleUpdateTGProfile))
	s.mux.HandleFunc("DELETE /api/tg/profiles/{id}", s.requireAdmin(s.handleDeleteTGProfile))
	s.mux.HandleFunc("POST /api/tg/profiles/{id}/test", s.requireAdmin(s.handleTestTGProfile))
	s.mux.HandleFunc("GET /api/tg/jobs", s.requireAdmin(s.handleListTGJobs))
	s.mux.HandleFunc("POST /api/tg/jobs", s.requireAdmin(s.handleCreateTGJobs))
	s.mux.HandleFunc("POST /api/tg/jobs/{id}/retry", s.requireAdmin(s.handleRetryTGJob))
	s.mux.HandleFunc("POST /api/tg/jobs/{id}/cancel", s.requireAdmin(s.handleCancelTGJob))
	s.mux.HandleFunc("DELETE /api/tg/jobs/{id}", s.requireAdmin(s.handleDeleteTGJob))
	s.mux.HandleFunc("POST /api/tg/jobs/clear", s.requireAdmin(s.handleClearTGJobs))

	// Links (Admin)
	s.mux.HandleFunc("GET /api/links", s.requireAdmin(s.handleListLinks))
	s.mux.HandleFunc("POST /api/links", s.requireAdmin(s.handleCreateLink))
	s.mux.HandleFunc("DELETE /api/links/{id}", s.requireAdmin(s.handleDeleteLink))

	// Settings, Cookies, API Keys & Notifications (Admin)
	s.mux.HandleFunc("GET /api/settings", s.requireAdmin(s.handleGetSettings))
	s.mux.HandleFunc("PATCH /api/settings", s.requireAdmin(s.handleUpdateSettings))
	s.mux.HandleFunc("GET /api/settings/advanced", s.requireAdmin(s.handleGetAdvancedSettings))
	s.mux.HandleFunc("PATCH /api/settings/advanced", s.requireAdmin(s.handleUpdateAdvancedSettings))
	s.mux.HandleFunc("POST /api/settings/notify/test", s.requireAdmin(s.handleTestNotify))

	s.mux.HandleFunc("GET /api/apikeys", s.requireAdmin(s.handleListAPIKeys))
	s.mux.HandleFunc("POST /api/apikeys", s.requireAdmin(s.handleCreateAPIKey))
	s.mux.HandleFunc("DELETE /api/apikeys/{id}", s.requireAdmin(s.handleDeleteAPIKey))

	s.mux.HandleFunc("GET /api/cookies", s.requireAdmin(s.handleListCookies))
	s.mux.HandleFunc("POST /api/cookies", s.requireAdmin(s.handleSaveCookie))
	s.mux.HandleFunc("DELETE /api/cookies/{id}", s.requireAdmin(s.handleDeleteCookie))

	// Public Guest Links
	s.mux.HandleFunc("GET /api/public/links/{code}", s.handlePublicLinkInfo)
	s.mux.HandleFunc("POST /api/public/links/{code}/verify", s.handlePublicLinkVerify)

	s.mux.HandleFunc("POST /api/public/collect/{code}/uploads/init", s.requireLink(links.TypeCollect, s.handlePublicCollectInit))
	s.mux.HandleFunc("GET /api/public/collect/{code}/uploads/{id}/status", s.requireLink(links.TypeCollect, s.handlePublicCollectStatus))
	s.mux.HandleFunc("PUT /api/public/collect/{code}/uploads/{id}/chunks/{index}", s.requireLink(links.TypeCollect, s.handlePublicCollectChunk))
	s.mux.HandleFunc("POST /api/public/collect/{code}/uploads/{id}/complete", s.requireLink(links.TypeCollect, s.handlePublicCollectComplete))
	s.mux.HandleFunc("DELETE /api/public/collect/{code}/uploads/{id}", s.requireLink(links.TypeCollect, s.handlePublicCollectCancel))
	s.mux.HandleFunc("GET /api/public/collect/{code}/files", s.requireLink(links.TypeCollect, s.handlePublicCollectFiles))

	s.mux.HandleFunc("GET /api/public/share/{code}/files", s.requireLink(links.TypeShare, s.handlePublicShareFiles))
	s.mux.HandleFunc("GET /api/public/share/{code}/download", s.requireLink(links.TypeShare, s.handlePublicShareDownload))
	s.mux.HandleFunc("POST /api/public/share/{code}/download-zip", s.requireLink(links.TypeShare, s.handlePublicShareZip))

	// Catch-all for unknown API routes + Embedded Web SPA
	s.mux.HandleFunc("/", s.handleSPA)
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	settings, err := s.db.GetRuntimeSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load server metadata")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"server_id":             settings.ServerID,
		"server_name":           settings.ServerName,
		"version":               Version,
		"protocol":              2,
		"features":              []string{"uploads", "downloads", "openlist", "ws", "apikeys"},
		"default_wan_chunk_mb":  settings.DefaultWANChunkMB,
		"default_lan_chunk_mb":  settings.DefaultLANChunkMB,
		"max_chunk_size_mb":     s.cfg.MaxChunkSizeMB,
		"session_ttl_hours":     settings.SessionTTLHours,
		"invalidate_on_restart": settings.InvalidateOnRestart,
		"server_time":           time.Now().Unix(),
	})
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "endpoint not found")
		return
	}

	dist, ok := webembed.DistFS()
	if !ok {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("DropDock server is running (Web UI assets not embedded in this dev build)."))
		return
	}

	reqPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if reqPath == "" || reqPath == "." {
		reqPath = "index.html"
	}

	if f, err := dist.Open(reqPath); err == nil {
		stat, statErr := f.Stat()
		_ = f.Close()
		if statErr == nil && !stat.IsDir() {
			http.FileServer(http.FS(dist)).ServeHTTP(w, r)
			return
		}
	}

	raw, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		http.Error(w, "index.html missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

type ctxKey string

const (
	ctxKeyClaims ctxKey = "claims"
	ctxKeyLink   ctxKey = "link"
)

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Support X-API-Key header (or ?api_key=...) for automation / shortcuts / browser extensions.
		if apiKey := strings.TrimSpace(r.Header.Get("X-API-Key")); apiKey != "" {
			if ok, err := s.db.VerifyAPIKeyHash(hashAPIKey(apiKey)); err == nil && ok {
				ctx := context.WithValue(r.Context(), ctxKeyClaims, &auth.Claims{Role: auth.RoleAdmin})
				next(w, r.WithContext(ctx))
				return
			}
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid api key")
			return
		}

		tok := s.auth.ExtractBearerToken(r)
		if tok == "" {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing authentication token")
			return
		}
		if strings.HasPrefix(tok, "ddk_") {
			if ok, err := s.db.VerifyAPIKeyHash(hashAPIKey(tok)); err == nil && ok {
				ctx := context.WithValue(r.Context(), ctxKeyClaims, &auth.Claims{Role: auth.RoleAdmin})
				next(w, r.WithContext(ctx))
				return
			}
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid api key")
			return
		}

		claims, err := s.auth.ParseToken(tok)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired token")
			return
		}
		if err := s.auth.ValidateAdminClaims(claims); err != nil {
			writeError(w, http.StatusUnauthorized, "SESSION_INVALIDATED", err.Error())
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyClaims, claims)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) requireLink(expectedType string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		tok := s.auth.ExtractBearerToken(r)
		if tok == "" {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "link verification required")
			return
		}
		claims, err := s.auth.ParseToken(tok)
		if err != nil || claims.Role != expectedType || claims.LinkCode != code {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired link token")
			return
		}
		lnk, err := s.links.GetByCode(code)
		if err != nil {
			writeError(w, http.StatusNotFound, "LINK_NOT_FOUND", "link no longer exists")
			return
		}
		if lnk.ID != claims.LinkID || lnk.Type != expectedType {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "link mismatch")
			return
		}
		if s.links.IsExpired(lnk) {
			writeError(w, http.StatusGone, "LINK_EXPIRED", "link has expired")
			return
		}
		if !lnk.TargetExists {
			_ = s.links.Delete(lnk.ID)
			writeError(w, http.StatusNotFound, "LINK_TARGET_MISSING", "target no longer exists")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyLink, lnk)
		next(w, r.WithContext(ctx))
	}
}

func linkFromCtx(r *http.Request) *links.ShareLink {
	v, _ := r.Context().Value(ctxKeyLink).(*links.ShareLink)
	return v
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Chunk-SHA256, X-API-Key, Range")
			w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition, Content-Length, Accept-Ranges, Content-Range")
			w.Header().Set("Access-Control-Max-Age", "86400")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic handling %s %s: %v", r.Method, r.URL.Path, rec)
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid json body")
	}
	return nil
}
