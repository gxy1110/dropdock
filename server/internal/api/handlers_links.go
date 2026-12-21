package api

import (
	"errors"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"dropdock/server/internal/auth"
	"dropdock/server/internal/fsops"
	"dropdock/server/internal/links"
	"dropdock/server/internal/upload"
)

const linkTokenTTL = 12 * time.Hour

func (s *Server) handleListLinks(w http.ResponseWriter, r *http.Request) {
	items, err := s.links.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": items})
}

func (s *Server) handleCreateLink(w http.ResponseWriter, r *http.Request) {
	var req links.CreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	lnk, err := s.links.Create(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "CREATE_LINK_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, lnk)
}

func (s *Server) handleDeleteLink(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.links.Delete(id); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handlePublicLinkInfo(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	lnk, err := s.links.GetByCode(code)
	if err != nil {
		writeError(w, http.StatusNotFound, "LINK_NOT_FOUND", "link not found")
		return
	}
	if s.links.IsExpired(lnk) {
		writeError(w, http.StatusGone, "LINK_EXPIRED", "link has expired")
		return
	}
	if !lnk.TargetExists {
		_ = s.links.Delete(lnk.ID)
		writeError(w, http.StatusNotFound, "LINK_TARGET_MISSING", "shared file or directory no longer exists")
		return
	}
	name := path.Base(lnk.RelPath)
	if lnk.RelPath == "" {
		if root, ok := s.cfg.RootByID(lnk.RootID); ok {
			name = root.Name
		} else {
			name = lnk.RootID
		}
	}
	settings, _ := s.db.GetRuntimeSettings()
	writeJSON(w, http.StatusOK, map[string]any{
		"code":            lnk.Code,
		"type":            lnk.Type,
		"name":            name,
		"is_dir":          lnk.IsDir,
		"has_password":    lnk.HasPassword,
		"allow_list":      lnk.AllowList,
		"max_file_size":   lnk.MaxFileSize,
		"max_total_size":  lnk.MaxTotalSize,
		"used_total_size": lnk.UsedTotalSize,
		"max_downloads":   lnk.MaxDownloads,
		"download_count":  lnk.DownloadCount,
		"expires_at":      lnk.ExpiresAt,
		"server_name":     settings.ServerName,
	})
}

func (s *Server) handlePublicLinkVerify(w http.ResponseWriter, r *http.Request) {
	if !s.auth.AllowAuthAttempt(r) {
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many attempts, please try again later")
		return
	}
	code := r.PathValue("code")
	lnk, err := s.links.GetByCode(code)
	if err != nil {
		writeError(w, http.StatusNotFound, "LINK_NOT_FOUND", "link not found")
		return
	}
	if s.links.IsExpired(lnk) {
		writeError(w, http.StatusGone, "LINK_EXPIRED", "link has expired")
		return
	}
	if !lnk.TargetExists {
		_ = s.links.Delete(lnk.ID)
		writeError(w, http.StatusNotFound, "LINK_TARGET_MISSING", "shared file or directory no longer exists")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	_ = decodeJSON(r, &req)

	if lnk.HasPassword && !auth.VerifyPasswordHash(lnk.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "INVALID_PASSWORD", "incorrect extract password")
		return
	}

	tok, exp, err := s.auth.IssueLinkToken(lnk.Type, lnk.ID, lnk.Code, linkTokenTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to issue link token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"expires_at": exp,
	})
}

func joinUnderLinkBase(baseRel, subRel string) (string, error) {
	cleanSub, err := fsops.NormalizeRelPath(subRel)
	if err != nil {
		return "", err
	}
	if baseRel == "" {
		return cleanSub, nil
	}
	if cleanSub == "" {
		return baseRel, nil
	}
	return path.Join(baseRel, cleanSub), nil
}

func (s *Server) handlePublicCollectInit(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	var req upload.InitRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if err := s.links.CheckCollectQuota(lnk, req.FileSize); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "QUOTA_EXCEEDED", err.Error())
		return
	}
	fullDir, err := joinUnderLinkBase(lnk.RelPath, req.TargetDir)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error())
		return
	}
	req.RootID = lnk.RootID
	req.TargetDir = fullDir
	req.SourceLinkID = lnk.ID
	// Guest collect uploads never silently overwrite existing files.
	if req.ConflictPolicy == upload.ConflictOverwrite {
		req.ConflictPolicy = upload.ConflictRename
	}

	st, resumed, err := s.uploads.InitSession(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "UPLOAD_INIT_FAILED", err.Error())
		return
	}
	code := http.StatusCreated
	if resumed {
		code = http.StatusOK
	}
	writeJSON(w, code, st)
}

func (s *Server) handlePublicCollectStatus(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	st, err := s.uploads.GetSessionStatus(r.PathValue("id"), lnk.ID)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handlePublicCollectChunk(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	id := r.PathValue("id")
	idx, err := strconv.Atoi(r.PathValue("index"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_CHUNK_INDEX", "chunk index must be an integer")
		return
	}
	written, err := s.uploads.WriteChunk(r.Context(), id, lnk.ID, idx, r.Header.Get("X-Chunk-SHA256"), r.Body)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"index":    idx,
		"size":     written,
		"verified": true,
	})
}

func (s *Server) handlePublicCollectComplete(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	res, err := s.uploads.CompleteSession(r.PathValue("id"), lnk.ID)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	if s.openlist != nil {
		go s.openlist.EnqueueFromUpload(res)
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePublicCollectCancel(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	if err := s.uploads.CancelSession(r.PathValue("id"), lnk.ID); err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canceled": true})
}

func (s *Server) handlePublicCollectFiles(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	if !lnk.AllowList {
		writeError(w, http.StatusForbidden, "BLIND_COLLECT_LINK", "listing is disabled for this collect link")
		return
	}
	root, ok := s.cfg.RootByID(lnk.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "storage root unavailable")
		return
	}
	fullDir, err := joinUnderLinkBase(lnk.RelPath, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error())
		return
	}
	entries, _, err := fsops.ListDir(root.Path, fullDir, r.URL.Query().Get("q"), "mtime", "desc")
	if err != nil {
		writeError(w, http.StatusBadRequest, "LIST_FAILED", err.Error())
		return
	}
	// Strip root prefix so guest only sees paths relative to the collect folder.
	for i := range entries {
		entries[i].Path = trimLinkPrefix(entries[i].Path, lnk.RelPath)
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (s *Server) handlePublicShareFiles(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	root, ok := s.cfg.RootByID(lnk.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "storage root unavailable")
		return
	}
	if !lnk.IsDir {
		abs, _, err := fsops.ResolveInRoot(root.Path, lnk.RelPath)
		if err != nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "shared file unavailable")
			return
		}
		fi, err := os.Stat(abs)
		if err != nil || fi.IsDir() {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "shared file unavailable")
			return
		}
		single := []fsops.FileEntry{
			{
				Name:    fi.Name(),
				Path:    "",
				IsDir:   false,
				Size:    fi.Size(),
				ModTime: fi.ModTime().Unix(),
			},
		}
		writeJSON(w, http.StatusOK, map[string]any{"is_dir": false, "path": "", "entries": single})
		return
	}

	subPath := r.URL.Query().Get("path")
	fullDir, err := joinUnderLinkBase(lnk.RelPath, subPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error())
		return
	}
	entries, _, err := fsops.ListDir(root.Path, fullDir, r.URL.Query().Get("q"), r.URL.Query().Get("sort"), r.URL.Query().Get("order"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "LIST_FAILED", err.Error())
		return
	}
	for i := range entries {
		entries[i].Path = trimLinkPrefix(entries[i].Path, lnk.RelPath)
	}
	cleanSub, _ := fsops.NormalizeRelPath(subPath)
	writeJSON(w, http.StatusOK, map[string]any{"is_dir": true, "path": cleanSub, "entries": entries})
}

func (s *Server) handlePublicShareDownload(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	root, ok := s.cfg.RootByID(lnk.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "storage root unavailable")
		return
	}
	targetRel := lnk.RelPath
	if lnk.IsDir {
		joined, err := joinUnderLinkBase(lnk.RelPath, r.URL.Query().Get("path"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error())
			return
		}
		targetRel = joined
	}

	// Only charge download quota on full request or first byte range so resumable downloads work smoothly.
	rangeHdr := strings.TrimSpace(r.Header.Get("Range"))
	if rangeHdr == "" || strings.HasPrefix(rangeHdr, "bytes=0-") {
		if err := s.links.ConsumeDownload(lnk); err != nil {
			status := http.StatusForbidden
			code := "DOWNLOAD_LIMIT"
			if errors.Is(err, links.ErrLinkExpired) {
				status = http.StatusGone
				code = "LINK_EXPIRED"
			}
			writeError(w, status, code, err.Error())
			return
		}
	}
	serveSandboxedFile(w, r, root.Path, targetRel)
}

func (s *Server) handlePublicShareZip(w http.ResponseWriter, r *http.Request) {
	lnk := linkFromCtx(r)
	root, ok := s.cfg.RootByID(lnk.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "storage root unavailable")
		return
	}
	if err := s.links.ConsumeDownload(lnk); err != nil {
		writeError(w, http.StatusForbidden, "DOWNLOAD_LIMIT", err.Error())
		return
	}

	var req struct {
		Paths []string `json:"paths"`
	}
	_ = decodeJSON(r, &req)

	var resolved []string
	if !lnk.IsDir || len(req.Paths) == 0 {
		if lnk.RelPath == "" {
			writeError(w, http.StatusBadRequest, "INVALID_PATH", "please select paths to archive")
			return
		}
		resolved = []string{lnk.RelPath}
	} else {
		for _, p := range req.Paths {
			full, err := joinUnderLinkBase(lnk.RelPath, p)
			if err != nil {
				writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error())
				return
			}
			resolved = append(resolved, full)
		}
	}
	_ = fsops.StreamZip(w, root.Path, resolved, "")
}

func trimLinkPrefix(fullPath, baseRel string) string {
	if baseRel == "" {
		return fullPath
	}
	prefix := baseRel + "/"
	return strings.TrimPrefix(fullPath, prefix)
}
