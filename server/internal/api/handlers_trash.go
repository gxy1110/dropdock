package api

import "net/http"

func (s *Server) handleListTrash(w http.ResponseWriter, r *http.Request) {
	items, err := s.trash.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleRestoreTrash(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	restored := make([]string, 0, len(req.IDs))
	for _, id := range req.IDs {
		p, err := s.trash.Restore(id)
		if err != nil {
			writeError(w, http.StatusBadRequest, "RESTORE_FAILED", err.Error())
			return
		}
		restored = append(restored, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"restored": restored})
}

func (s *Server) handlePurgeTrash(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
		All bool     `json:"all"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if req.All {
		n, err := s.trash.EmptyAll()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "PURGE_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"purged": n})
		return
	}
	purged := 0
	for _, id := range req.IDs {
		if err := s.trash.Purge(id); err == nil {
			purged++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"purged": purged})
}
