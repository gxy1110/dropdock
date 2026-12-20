package api

import (
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"dropdock/server/internal/fsops"
)

func (s *Server) handleListRoots(w http.ResponseWriter, r *http.Request) {
	type rootResp struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		TotalBytes uint64 `json:"total_bytes"`
		FreeBytes  uint64 `json:"free_bytes"`
	}
	out := make([]rootResp, 0, len(s.cfg.Roots))
	for _, rt := range s.cfg.Roots {
		usage := fsops.StatDisk(rt.Path)
		out = append(out, rootResp{
			ID:         rt.ID,
			Name:       rt.Name,
			TotalBytes: usage.TotalBytes,
			FreeBytes:  usage.FreeBytes,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"roots": out})
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rootID := q.Get("root")
	if rootID == "" && len(s.cfg.Roots) > 0 {
		rootID = s.cfg.Roots[0].ID
	}
	root, ok := s.cfg.RootByID(rootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	entries, cleanRel, err := fsops.ListDir(root.Path, q.Get("path"), q.Get("q"), q.Get("sort"), q.Get("order"))
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "directory not found")
			return
		}
		writeError(w, http.StatusBadRequest, "LIST_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"root_id": root.ID,
		"path":    cleanRel,
		"entries": entries,
	})
}

func (s *Server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RootID string `json:"root_id"`
		Path   string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	root, ok := s.cfg.RootByID(req.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	abs, cleanRel, err := fsops.ResolveInRoot(root.Path, req.Path)
	if err != nil || cleanRel == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", "invalid folder path")
		return
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "MKDIR_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"root_id": root.ID,
		"path":    cleanRel,
	})
}

func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RootID  string `json:"root_id"`
		Path    string `json:"path"`
		NewName string `json:"new_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	root, ok := s.cfg.RootByID(req.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	if err := fsops.ValidateFilename(req.NewName); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_NAME", err.Error())
		return
	}
	srcAbs, srcRel, err := fsops.ResolveInRoot(root.Path, req.Path)
	if err != nil || srcRel == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", "invalid source path")
		return
	}
	if _, err := os.Lstat(srcAbs); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "source does not exist")
		return
	}
	parentRel := path.Dir(srcRel)
	if parentRel == "." {
		parentRel = ""
	}
	dstRel := req.NewName
	if parentRel != "" {
		dstRel = path.Join(parentRel, req.NewName)
	}
	dstAbs, dstClean, err := fsops.ResolveInRoot(root.Path, dstRel)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error())
		return
	}
	if _, err := os.Lstat(dstAbs); err == nil {
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", "target name already exists")
		return
	}
	if err := os.Rename(srcAbs, dstAbs); err != nil {
		writeError(w, http.StatusInternalServerError, "RENAME_FAILED", err.Error())
		return
	}
	_, _ = s.links.SyncMovedPath(root.ID, srcRel, dstClean)
	writeJSON(w, http.StatusOK, map[string]any{
		"root_id": root.ID,
		"path":    dstClean,
	})
}

func (s *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RootID    string   `json:"root_id"`
		Paths     []string `json:"paths"`
		TargetDir string   `json:"target_dir"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	root, ok := s.cfg.RootByID(req.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	dstDirAbs, dstDirRel, err := fsops.ResolveInRoot(root.Path, req.TargetDir)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", "invalid target directory")
		return
	}
	if fi, err := os.Stat(dstDirAbs); err != nil || !fi.IsDir() {
		writeError(w, http.StatusBadRequest, "INVALID_TARGET", "target directory does not exist")
		return
	}

	moved := make([]string, 0, len(req.Paths))
	for _, p := range req.Paths {
		srcAbs, srcRel, err := fsops.ResolveInRoot(root.Path, p)
		if err != nil || srcRel == "" {
			writeError(w, http.StatusBadRequest, "INVALID_PATH", "invalid source path: "+p)
			return
		}
		if dstDirRel == srcRel || strings.HasPrefix(dstDirRel, srcRel+"/") {
			writeError(w, http.StatusBadRequest, "INVALID_MOVE", "cannot move a directory inside itself")
			return
		}
		base := path.Base(srcRel)
		finalName, dstAbs := fsops.UniqueFilename(dstDirAbs, base)
		if filepath.Clean(srcAbs) == filepath.Clean(dstAbs) {
			continue
		}
		if err := os.Rename(srcAbs, dstAbs); err != nil {
			writeError(w, http.StatusInternalServerError, "MOVE_FAILED", err.Error())
			return
		}
		newRel := finalName
		if dstDirRel != "" {
			newRel = path.Join(dstDirRel, finalName)
		}
		_, _ = s.links.SyncMovedPath(root.ID, srcRel, newRel)
		moved = append(moved, newRel)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"moved": moved,
	})
}

func (s *Server) handleDeleteFiles(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RootID    string   `json:"root_id"`
		Paths     []string `json:"paths"`
		Permanent bool     `json:"permanent"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	root, ok := s.cfg.RootByID(req.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	deleted := 0
	for _, p := range req.Paths {
		_, cleanRel, _ := fsops.ResolveInRoot(root.Path, p)
		if err := s.trash.DeletePath(root, p, req.Permanent); err != nil {
			if os.IsNotExist(err) {
				if cleanRel != "" {
					_, _ = s.links.DeleteByPathPrefix(root.ID, cleanRel)
				}
				continue
			}
			writeError(w, http.StatusInternalServerError, "DELETE_FAILED", err.Error())
			return
		}
		if cleanRel != "" {
			_, _ = s.links.DeleteByPathPrefix(root.ID, cleanRel)
		}
		deleted++
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

func (s *Server) handleDownloadFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	root, ok := s.cfg.RootByID(q.Get("root"))
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	serveSandboxedFile(w, r, root.Path, q.Get("path"))
}

func (s *Server) handleDownloadZip(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RootID      string   `json:"root_id"`
		Paths       []string `json:"paths"`
		ArchiveName string   `json:"archive_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	root, ok := s.cfg.RootByID(req.RootID)
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	if err := fsops.StreamZip(w, root.Path, req.Paths, req.ArchiveName); err != nil {
		// Headers may already be sent if streaming started mid-way.
		if errors.Is(err, fsops.ErrInvalidPath) || errors.Is(err, fsops.ErrEscapeRoot) {
			writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error())
		}
	}
}

func serveSandboxedFile(w http.ResponseWriter, r *http.Request, rootPath, relPath string) {
	abs, cleanRel, err := fsops.ResolveInRoot(rootPath, relPath)
	if err != nil || cleanRel == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", "invalid file path")
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "OPEN_FAILED", err.Error())
		return
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		writeError(w, http.StatusBadRequest, "IS_DIRECTORY", "use download-zip for directories")
		return
	}
	w.Header().Set("Content-Disposition", fsops.ContentDispositionAttachment(fi.Name()))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// http.ServeContent natively handles Range, Accept-Ranges, 206 Partial Content, If-Range.
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}
