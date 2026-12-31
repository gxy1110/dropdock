package api

import (
	"errors"
	"net/http"
	"strconv"

	"dropdock/server/internal/upload"
)

func (s *Server) handleListUploads(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	list, err := s.uploads.ListSessions(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
}

func (s *Server) handleUploadInit(w http.ResponseWriter, r *http.Request) {
	var req upload.InitRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	req.SourceLinkID = ""
	status, resumed, err := s.uploads.InitSession(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "UPLOAD_INIT_FAILED", err.Error())
		return
	}
	code := http.StatusCreated
	if resumed {
		code = http.StatusOK
	}
	writeJSON(w, code, status)
}

func (s *Server) handleUploadStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	st, err := s.uploads.GetSessionStatus(id, "")
	if err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	idx, err := strconv.Atoi(r.PathValue("index"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_CHUNK_INDEX", "chunk index must be an integer")
		return
	}
	expectedHash := r.Header.Get("X-Chunk-SHA256")
	written, err := s.uploads.WriteChunk(r.Context(), id, "", idx, expectedHash, r.Body)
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

func (s *Server) handleUploadComplete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := s.uploads.CompleteSession(id, "")
	if err != nil {
		writeUploadError(w, err)
		return
	}
	if s.openlist != nil {
		go s.openlist.EnqueueFromUpload(res)
	}
	if s.tg != nil {
		go s.tg.EnqueueFromUpload(res)
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUploadCancel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.uploads.CancelSession(id, ""); err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canceled": true})
}

func (s *Server) handleUploadClearFinished(w http.ResponseWriter, r *http.Request) {
	cleared, err := s.uploads.ClearFinishedSessions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CLEAR_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cleared": cleared})
}

func writeUploadError(w http.ResponseWriter, err error) {
	var incomplete *upload.IncompleteError
	if errors.As(err, &incomplete) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": map[string]any{
				"code":           "INCOMPLETE_UPLOAD",
				"message":        incomplete.Error(),
				"missing_chunks": incomplete.MissingChunks,
			},
		})
		return
	}
	switch {
	case errors.Is(err, upload.ErrSessionNotFound):
		writeError(w, http.StatusNotFound, "SESSION_NOT_FOUND", err.Error())
	case errors.Is(err, upload.ErrSessionExpired):
		writeError(w, http.StatusGone, "SESSION_EXPIRED", err.Error())
	case errors.Is(err, upload.ErrSessionNotActive):
		writeError(w, http.StatusConflict, "SESSION_NOT_ACTIVE", err.Error())
	case errors.Is(err, upload.ErrInvalidChunkIndex):
		writeError(w, http.StatusBadRequest, "INVALID_CHUNK_INDEX", err.Error())
	case errors.Is(err, upload.ErrChunkSizeMismatch):
		writeError(w, http.StatusBadRequest, "CHUNK_SIZE_MISMATCH", err.Error())
	case errors.Is(err, upload.ErrChunkHashMismatch):
		writeError(w, http.StatusBadRequest, "CHUNK_HASH_MISMATCH", err.Error())
	case errors.Is(err, upload.ErrQuotaExceeded):
		writeError(w, http.StatusRequestEntityTooLarge, "QUOTA_EXCEEDED", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "UPLOAD_ERROR", err.Error())
	}
}
