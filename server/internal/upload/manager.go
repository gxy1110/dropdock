package upload

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"dropdock/server/internal/config"
	"dropdock/server/internal/fsops"
	"dropdock/server/internal/storage"
)

const (
	StatusActive    = "active"
	StatusCompleted = "completed"
	StatusCanceled  = "canceled"
	StatusExpired   = "expired"

	ConflictRename    = "rename"
	ConflictOverwrite = "overwrite"
	ConflictSkip      = "skip"
)

var (
	ErrSessionNotFound     = errors.New("upload session not found")
	ErrSessionNotActive    = errors.New("upload session is not active")
	ErrSessionExpired      = errors.New("upload session expired")
	ErrInvalidChunkIndex   = errors.New("invalid chunk index")
	ErrChunkSizeMismatch   = errors.New("chunk size mismatch")
	ErrChunkHashMismatch   = errors.New("chunk sha256 mismatch")
	ErrIncompleteUpload    = errors.New("upload is missing chunks")
	ErrQuotaExceeded       = errors.New("upload quota exceeded")
)

type IncompleteError struct {
	MissingChunks []int
}

func (e *IncompleteError) Error() string {
	return fmt.Sprintf("upload missing %d chunks", len(e.MissingChunks))
}

func (e *IncompleteError) Unwrap() error {
	return ErrIncompleteUpload
}

type InitRequest struct {
	RootID             string `json:"root_id"`
	TargetDir          string `json:"target_dir"`
	Filename           string `json:"filename"`
	FileSize           int64  `json:"file_size"`
	Fingerprint        string `json:"fingerprint"`
	ConflictPolicy     string `json:"conflict_policy"`
	PreferredChunkSize int64  `json:"preferred_chunk_size"`
	AutoCloudMode      string `json:"auto_cloud_mode,omitempty"`
	CloudProfileID     string `json:"cloud_profile_id,omitempty"`
	CloudTargetDir     string `json:"cloud_target_dir,omitempty"`
	AutoTGMode         string `json:"auto_tg_mode,omitempty"`
	TGProfileID        string `json:"tg_profile_id,omitempty"`
	SourceLinkID       string `json:"-"`
}

type SessionStatus struct {
	UploadID       string `json:"upload_id"`
	RootID         string `json:"root_id"`
	TargetDir      string `json:"target_dir"`
	Filename       string `json:"filename"`
	FileSize       int64  `json:"file_size"`
	ChunkSize      int64  `json:"chunk_size"`
	TotalChunks    int    `json:"total_chunks"`
	UploadedChunks []int  `json:"uploaded_chunks"`
	UploadedBytes  int64  `json:"uploaded_bytes"`
	ConflictPolicy string `json:"conflict_policy"`
	Status         string `json:"status"`
	FinalPath      string `json:"final_path,omitempty"`
	Resumed        bool   `json:"resumed,omitempty"`
	SourceLinkID   string `json:"source_link_id,omitempty"`
	CreatedAt      int64  `json:"created_at"`
	UpdatedAt      int64  `json:"updated_at"`
	ExpiresAt      int64  `json:"expires_at"`
}

type CompleteResult struct {
	UploadID       string `json:"upload_id"`
	RootID         string `json:"root_id"`
	FinalPath      string `json:"final_path"`
	Filename       string `json:"filename"`
	Size           int64  `json:"size"`
	Skipped        bool   `json:"skipped"`
	AutoCloudMode  string `json:"auto_cloud_mode,omitempty"`
	CloudProfileID string `json:"cloud_profile_id,omitempty"`
	CloudTargetDir string `json:"cloud_target_dir,omitempty"`
	AutoTGMode     string `json:"auto_tg_mode,omitempty"`
	TGProfileID    string `json:"tg_profile_id,omitempty"`
}

type sessionRecord struct {
	ID             string
	RootID         string
	TargetRelPath  string
	Filename       string
	FileSize       int64
	ChunkSize      int64
	TotalChunks    int
	Fingerprint    string
	ConflictPolicy string
	Status         string
	SourceLinkID   string
	FinalRelPath   string
	AutoCloudMode  string
	CloudProfileID string
	CloudTargetDir string
	AutoTGMode     string
	TGProfileID    string
	CreatedAt      int64
	UpdatedAt      int64
	ExpiresAt      int64
}

type Manager struct {
	cfg   *config.Config
	db    *storage.DB
	locks sync.Map // map[sessionID]*sync.RWMutex
}

func NewManager(cfg *config.Config, db *storage.DB) *Manager {
	return &Manager{cfg: cfg, db: db}
}

func (m *Manager) sessionLock(id string) *sync.RWMutex {
	v, _ := m.locks.LoadOrStore(id, &sync.RWMutex{})
	return v.(*sync.RWMutex)
}

func (m *Manager) partFilePath(root config.RootConfig, sessionID string) (string, error) {
	tmpDir, err := fsops.ResolveInternalDir(root.Path, fsops.UploadTmpDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(tmpDir, sessionID+".part"), nil
}

func normalizeConflictPolicy(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case ConflictOverwrite:
		return ConflictOverwrite
	case ConflictSkip:
		return ConflictSkip
	default:
		return ConflictRename
	}
}

func (m *Manager) clampChunkSize(preferred int64) int64 {
	const minChunk int64 = 1 * 1024 * 1024 // 1 MiB
	maxChunk := int64(m.cfg.MaxChunkSizeMB) * 1024 * 1024
	if preferred <= 0 {
		settings, err := m.db.GetRuntimeSettings()
		if err == nil && settings.DefaultWANChunkMB > 0 {
			preferred = int64(settings.DefaultWANChunkMB) * 1024 * 1024
		} else {
			preferred = 8 * 1024 * 1024
		}
	}
	if preferred < minChunk {
		return minChunk
	}
	if preferred > maxChunk {
		return maxChunk
	}
	return preferred
}

func (m *Manager) InitSession(req InitRequest) (*SessionStatus, bool, error) {
	root, ok := m.cfg.RootByID(req.RootID)
	if !ok {
		return nil, false, fmt.Errorf("unknown storage root %q", req.RootID)
	}
	if req.FileSize < 0 {
		return nil, false, errors.New("file_size must be >= 0")
	}
	if err := fsops.ValidateFilename(req.Filename); err != nil {
		return nil, false, fmt.Errorf("invalid filename: %w", err)
	}
	_, cleanDir, err := fsops.ResolveInRoot(root.Path, req.TargetDir)
	if err != nil {
		return nil, false, fmt.Errorf("invalid target_dir: %w", err)
	}
	req.ConflictPolicy = normalizeConflictPolicy(req.ConflictPolicy)
	req.Fingerprint = strings.TrimSpace(req.Fingerprint)

	now := time.Now()
	settings, err := m.db.GetRuntimeSettings()
	if err != nil {
		return nil, false, err
	}
	ttl := time.Duration(settings.UploadTTLDays) * 24 * time.Hour

	// Attempt fast fingerprint resume if fingerprint provided.
	if req.Fingerprint != "" {
		var existingID string
		err := m.db.SQL.QueryRow(
			`SELECT id FROM upload_sessions
			 WHERE status = ? AND root_id = ? AND target_rel_path = ? AND filename = ?
			   AND file_size = ? AND fingerprint = ? AND source_link_id = ? AND expires_at > ?
			 ORDER BY updated_at DESC LIMIT 1`,
			StatusActive, root.ID, cleanDir, req.Filename, req.FileSize, req.Fingerprint, req.SourceLinkID, now.Unix(),
		).Scan(&existingID)
		if err == nil && existingID != "" {
			partPath, err := m.partFilePath(root, existingID)
			if err == nil {
				_, statErr := os.Stat(partPath)
				if req.FileSize == 0 || statErr == nil {
					// Extend expiration on resume.
					newExp := now.Add(ttl).Unix()
					_, _ = m.db.SQL.Exec(
						`UPDATE upload_sessions SET updated_at = ?, expires_at = ?, conflict_policy = ? WHERE id = ?`,
						now.Unix(), newExp, req.ConflictPolicy, existingID,
					)
					st, err := m.GetSessionStatus(existingID, req.SourceLinkID)
					if err == nil {
						st.Resumed = true
						return st, true, nil
					}
				}
			}
		}
	}

	chunkSize := m.clampChunkSize(req.PreferredChunkSize)
	totalChunks := 0
	if req.FileSize > 0 {
		totalChunks = int((req.FileSize + chunkSize - 1) / chunkSize)
	}

	id := "up_" + storage.RandomHex(12)
	partPath, err := m.partFilePath(root, id)
	if err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, false, fmt.Errorf("create part file: %w", err)
	}
	_ = f.Close()

	autoCloudMode := strings.TrimSpace(req.AutoCloudMode)
	if autoCloudMode != "enabled" && autoCloudMode != "disabled" {
		autoCloudMode = "default"
	}
	cloudProf := strings.TrimSpace(req.CloudProfileID)
	cloudDir := strings.TrimSpace(req.CloudTargetDir)
	autoTGMode := strings.TrimSpace(req.AutoTGMode)
	if autoTGMode != "enabled" && autoTGMode != "disabled" {
		autoTGMode = "default"
	}
	tgProf := strings.TrimSpace(req.TGProfileID)

	exp := now.Add(ttl).Unix()
	_, err = m.db.SQL.Exec(
		`INSERT INTO upload_sessions(
			id, root_id, target_rel_path, filename, file_size, chunk_size, total_chunks,
			fingerprint, conflict_policy, status, source_link_id, final_rel_path,
			auto_cloud_mode, cloud_profile_id, cloud_target_dir,
			auto_tg_mode, tg_profile_id,
			created_at, updated_at, expires_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, root.ID, cleanDir, req.Filename, req.FileSize, chunkSize, totalChunks,
		req.Fingerprint, req.ConflictPolicy, StatusActive, req.SourceLinkID,
		autoCloudMode, cloudProf, cloudDir,
		autoTGMode, tgProf,
		now.Unix(), now.Unix(), exp,
	)
	if err != nil {
		_ = os.Remove(partPath)
		return nil, false, err
	}

	return &SessionStatus{
		UploadID:       id,
		RootID:         root.ID,
		TargetDir:      cleanDir,
		Filename:       req.Filename,
		FileSize:       req.FileSize,
		ChunkSize:      chunkSize,
		TotalChunks:    totalChunks,
		UploadedChunks: []int{},
		UploadedBytes:  0,
		ConflictPolicy: req.ConflictPolicy,
		Status:         StatusActive,
		Resumed:        false,
		SourceLinkID:   req.SourceLinkID,
		CreatedAt:      now.Unix(),
		UpdatedAt:      now.Unix(),
		ExpiresAt:      exp,
	}, false, nil
}

func (m *Manager) loadSession(id string) (*sessionRecord, error) {
	var rec sessionRecord
	err := m.db.SQL.QueryRow(
		`SELECT id, root_id, target_rel_path, filename, file_size, chunk_size, total_chunks,
		        fingerprint, conflict_policy, status, source_link_id, final_rel_path,
		        auto_cloud_mode, cloud_profile_id, cloud_target_dir,
		        auto_tg_mode, tg_profile_id,
		        created_at, updated_at, expires_at
		 FROM upload_sessions WHERE id = ?`,
		id,
	).Scan(
		&rec.ID, &rec.RootID, &rec.TargetRelPath, &rec.Filename, &rec.FileSize,
		&rec.ChunkSize, &rec.TotalChunks, &rec.Fingerprint, &rec.ConflictPolicy,
		&rec.Status, &rec.SourceLinkID, &rec.FinalRelPath,
		&rec.AutoCloudMode, &rec.CloudProfileID, &rec.CloudTargetDir,
		&rec.AutoTGMode, &rec.TGProfileID,
		&rec.CreatedAt, &rec.UpdatedAt, &rec.ExpiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (m *Manager) loadUploadedChunks(sessionID string) ([]int, int64, error) {
	rows, err := m.db.SQL.Query(
		`SELECT chunk_index, size FROM upload_chunks WHERE session_id = ? ORDER BY chunk_index ASC`,
		sessionID,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	indices := make([]int, 0)
	var totalBytes int64
	for rows.Next() {
		var idx int
		var sz int64
		if err := rows.Scan(&idx, &sz); err != nil {
			return nil, 0, err
		}
		indices = append(indices, idx)
		totalBytes += sz
	}
	return indices, totalBytes, rows.Err()
}

func (m *Manager) GetSessionStatus(sessionID, expectedLinkID string) (*SessionStatus, error) {
	rec, err := m.loadSession(sessionID)
	if err != nil {
		return nil, err
	}
	if expectedLinkID != "" && rec.SourceLinkID != expectedLinkID {
		return nil, ErrSessionNotFound
	}
	chunks, uploadedBytes, err := m.loadUploadedChunks(rec.ID)
	if err != nil {
		return nil, err
	}
	if rec.Status == StatusCompleted {
		uploadedBytes = rec.FileSize
	}
	return &SessionStatus{
		UploadID:       rec.ID,
		RootID:         rec.RootID,
		TargetDir:      rec.TargetRelPath,
		Filename:       rec.Filename,
		FileSize:       rec.FileSize,
		ChunkSize:      rec.ChunkSize,
		TotalChunks:    rec.TotalChunks,
		UploadedChunks: chunks,
		UploadedBytes:  uploadedBytes,
		ConflictPolicy: rec.ConflictPolicy,
		Status:         rec.Status,
		FinalPath:      rec.FinalRelPath,
		SourceLinkID:   rec.SourceLinkID,
		CreatedAt:      rec.CreatedAt,
		UpdatedAt:      rec.UpdatedAt,
		ExpiresAt:      rec.ExpiresAt,
	}, nil
}

func (m *Manager) expectedChunkLen(rec *sessionRecord, chunkIndex int) (int64, error) {
	if chunkIndex < 0 || chunkIndex >= rec.TotalChunks {
		return 0, ErrInvalidChunkIndex
	}
	offset := int64(chunkIndex) * rec.ChunkSize
	remaining := rec.FileSize - offset
	if remaining <= 0 {
		return 0, ErrInvalidChunkIndex
	}
	if remaining < rec.ChunkSize {
		return remaining, nil
	}
	return rec.ChunkSize, nil
}

// WriteChunk streams a chunk directly to its exact byte offset inside the .part file
// using a constant 64KB buffer while computing SHA-256 on the fly.
func (m *Manager) WriteChunk(ctx context.Context, sessionID, expectedLinkID string, chunkIndex int, expectedSHA256 string, body io.Reader) (int64, error) {
	expectedSHA256 = strings.ToLower(strings.TrimSpace(expectedSHA256))
	if len(expectedSHA256) != 64 {
		return 0, ErrChunkHashMismatch
	}
	if _, err := hex.DecodeString(expectedSHA256); err != nil {
		return 0, ErrChunkHashMismatch
	}

	mu := m.sessionLock(sessionID)
	mu.RLock()
	defer mu.RUnlock()

	rec, err := m.loadSession(sessionID)
	if err != nil {
		return 0, err
	}
	if expectedLinkID != "" && rec.SourceLinkID != expectedLinkID {
		return 0, ErrSessionNotFound
	}
	if rec.Status != StatusActive {
		return 0, ErrSessionNotActive
	}
	if time.Now().Unix() > rec.ExpiresAt {
		return 0, ErrSessionExpired
	}

	expectedLen, err := m.expectedChunkLen(rec, chunkIndex)
	if err != nil {
		return 0, err
	}
	root, ok := m.cfg.RootByID(rec.RootID)
	if !ok {
		return 0, fmt.Errorf("storage root %q unavailable", rec.RootID)
	}
	partPath, err := m.partFilePath(root, rec.ID)
	if err != nil {
		return 0, err
	}

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, fmt.Errorf("open part file: %w", err)
	}
	defer f.Close()

	offset := int64(chunkIndex) * rec.ChunkSize
	hasher := sha256.New()
	limited := io.LimitReader(body, expectedLen+1)
	buf := make([]byte, 64*1024)

	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		nr, rerr := limited.Read(buf)
		if nr > 0 {
			if written+int64(nr) > expectedLen {
				return 0, ErrChunkSizeMismatch
			}
			nw, werr := f.WriteAt(buf[:nr], offset+written)
			if werr != nil {
				return 0, fmt.Errorf("write chunk at offset %d: %w", offset+written, werr)
			}
			if nw != nr {
				return 0, io.ErrShortWrite
			}
			_, _ = hasher.Write(buf[:nr])
			written += int64(nr)
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return 0, rerr
		}
	}

	if written != expectedLen {
		return 0, ErrChunkSizeMismatch
	}
	actualHex := hex.EncodeToString(hasher.Sum(nil))
	if actualHex != expectedSHA256 {
		return 0, ErrChunkHashMismatch
	}

	now := time.Now().Unix()
	_, err = m.db.SQL.Exec(
		`INSERT INTO upload_chunks(session_id, chunk_index, size, sha256, uploaded_at)
		 VALUES(?, ?, ?, ?, ?)
		 ON CONFLICT(session_id, chunk_index) DO UPDATE
		 SET size=excluded.size, sha256=excluded.sha256, uploaded_at=excluded.uploaded_at`,
		rec.ID, chunkIndex, written, actualHex, now,
	)
	if err != nil {
		return 0, err
	}
	_, _ = m.db.SQL.Exec(`UPDATE upload_sessions SET updated_at = ? WHERE id = ?`, now, rec.ID)
	return written, nil
}

func (m *Manager) CompleteSession(sessionID, expectedLinkID string) (*CompleteResult, error) {
	mu := m.sessionLock(sessionID)
	mu.Lock()
	defer mu.Unlock()

	rec, err := m.loadSession(sessionID)
	if err != nil {
		return nil, err
	}
	if expectedLinkID != "" && rec.SourceLinkID != expectedLinkID {
		return nil, ErrSessionNotFound
	}
	if rec.Status == StatusCompleted {
		return &CompleteResult{
			UploadID:  rec.ID,
			RootID:    rec.RootID,
			FinalPath: rec.FinalRelPath,
			Filename:  path.Base(rec.FinalRelPath),
			Size:      rec.FileSize,
		}, nil
	}
	if rec.Status != StatusActive {
		return nil, ErrSessionNotActive
	}

	uploaded, _, err := m.loadUploadedChunks(rec.ID)
	if err != nil {
		return nil, err
	}
	if len(uploaded) != rec.TotalChunks {
		present := make(map[int]struct{}, len(uploaded))
		for _, idx := range uploaded {
			present[idx] = struct{}{}
		}
		missing := make([]int, 0, rec.TotalChunks-len(uploaded))
		for i := 0; i < rec.TotalChunks; i++ {
			if _, ok := present[i]; !ok {
				missing = append(missing, i)
			}
		}
		return nil, &IncompleteError{MissingChunks: missing}
	}

	root, ok := m.cfg.RootByID(rec.RootID)
	if !ok {
		return nil, fmt.Errorf("storage root %q unavailable", rec.RootID)
	}
	partPath, err := m.partFilePath(root, rec.ID)
	if err != nil {
		return nil, err
	}

	// Ensure durability before atomic rename.
	if f, err := os.OpenFile(partPath, os.O_RDWR, 0o644); err == nil {
		_ = f.Truncate(rec.FileSize)
		_ = f.Sync()
		_ = f.Close()
	} else {
		return nil, fmt.Errorf("part file missing before finalize: %w", err)
	}

	destDirAbs, cleanDir, err := fsops.ResolveInRoot(root.Path, rec.TargetRelPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(destDirAbs, 0o755); err != nil {
		return nil, fmt.Errorf("create target directories: %w", err)
	}

	finalName := rec.Filename
	destAbs := filepath.Join(destDirAbs, finalName)
	skipped := false

	if _, statErr := os.Lstat(destAbs); statErr == nil {
		switch rec.ConflictPolicy {
		case ConflictSkip:
			skipped = true
			_ = os.Remove(partPath)
		case ConflictOverwrite:
			// Remove existing destination first for Windows os.Rename compatibility.
			if err := os.Remove(destAbs); err != nil {
				return nil, fmt.Errorf("overwrite existing file: %w", err)
			}
		default: // ConflictRename
			finalName, destAbs = fsops.UniqueFilename(destDirAbs, rec.Filename)
		}
	}

	if !skipped {
		if err := os.Rename(partPath, destAbs); err != nil {
			return nil, fmt.Errorf("finalize atomic rename: %w", err)
		}
	}

	finalRel := finalName
	if cleanDir != "" {
		finalRel = path.Join(cleanDir, finalName)
	}

	now := time.Now().Unix()
	_, err = m.db.SQL.Exec(
		`UPDATE upload_sessions SET status = ?, final_rel_path = ?, updated_at = ? WHERE id = ?`,
		StatusCompleted, finalRel, now, rec.ID,
	)
	if err != nil {
		return nil, err
	}
	// Release per-chunk index rows after completion to keep SQLite compact.
	_, _ = m.db.SQL.Exec(`DELETE FROM upload_chunks WHERE session_id = ?`, rec.ID)

	if rec.SourceLinkID != "" && !skipped {
		_, _ = m.db.SQL.Exec(
			`UPDATE share_links SET used_total_size = used_total_size + ? WHERE id = ?`,
			rec.FileSize, rec.SourceLinkID,
		)
	}

	m.locks.Delete(sessionID)

	return &CompleteResult{
		UploadID:       rec.ID,
		RootID:         rec.RootID,
		FinalPath:      finalRel,
		Filename:       finalName,
		Size:           rec.FileSize,
		Skipped:        skipped,
		AutoCloudMode:  rec.AutoCloudMode,
		CloudProfileID: rec.CloudProfileID,
		CloudTargetDir: rec.CloudTargetDir,
		AutoTGMode:     rec.AutoTGMode,
		TGProfileID:    rec.TGProfileID,
	}, nil
}

func (m *Manager) CancelSession(sessionID, expectedLinkID string) error {
	mu := m.sessionLock(sessionID)
	mu.Lock()
	defer mu.Unlock()

	rec, err := m.loadSession(sessionID)
	if err != nil {
		return err
	}
	if expectedLinkID != "" && rec.SourceLinkID != expectedLinkID {
		return ErrSessionNotFound
	}

	// Non-active sessions (completed/canceled/expired) are history records:
	// allow admins to remove the DB record without touching finalized files on disk.
	if rec.Status != StatusActive {
		if expectedLinkID != "" {
			return ErrSessionNotActive
		}
		if _, err := m.db.SQL.Exec(`DELETE FROM upload_sessions WHERE id = ?`, rec.ID); err != nil {
			return err
		}
		_, _ = m.db.SQL.Exec(`DELETE FROM upload_chunks WHERE session_id = ?`, rec.ID)
		m.locks.Delete(sessionID)
		return nil
	}

	if root, ok := m.cfg.RootByID(rec.RootID); ok {
		if partPath, err := m.partFilePath(root, rec.ID); err == nil {
			_ = os.Remove(partPath)
		}
	}
	now := time.Now().Unix()
	_, err = m.db.SQL.Exec(`UPDATE upload_sessions SET status = ?, updated_at = ? WHERE id = ?`, StatusCanceled, now, rec.ID)
	if err != nil {
		return err
	}
	_, _ = m.db.SQL.Exec(`DELETE FROM upload_chunks WHERE session_id = ?`, rec.ID)
	m.locks.Delete(sessionID)
	return nil
}

// ClearFinishedSessions removes all non-active (completed/canceled/expired) upload
// history records from SQLite without deleting any uploaded files on disk.
func (m *Manager) ClearFinishedSessions() (int64, error) {
	res, err := m.db.SQL.Exec(
		`DELETE FROM upload_sessions WHERE status IN (?, ?, ?)`,
		StatusCompleted, StatusCanceled, StatusExpired,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (m *Manager) ListSessions(limit int) ([]SessionStatus, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := m.db.SQL.Query(
		`SELECT id FROM upload_sessions ORDER BY updated_at DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	_ = rows.Close()

	out := make([]SessionStatus, 0, len(ids))
	for _, id := range ids {
		if st, err := m.GetSessionStatus(id, ""); err == nil {
			out = append(out, *st)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Status == StatusActive) != (out[j].Status == StatusActive) {
			return out[i].Status == StatusActive
		}
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out, nil
}

func (m *Manager) CleanExpired() (int, error) {
	now := time.Now().Unix()
	rows, err := m.db.SQL.Query(
		`SELECT id, root_id FROM upload_sessions WHERE status = ? AND expires_at <= ?`,
		StatusActive, now,
	)
	if err != nil {
		return 0, err
	}
	type expiredItem struct {
		id     string
		rootID string
	}
	var list []expiredItem
	for rows.Next() {
		var it expiredItem
		if err := rows.Scan(&it.id, &it.rootID); err == nil {
			list = append(list, it)
		}
	}
	_ = rows.Close()

	cleaned := 0
	for _, it := range list {
		mu := m.sessionLock(it.id)
		mu.Lock()
		if root, ok := m.cfg.RootByID(it.rootID); ok {
			if partPath, err := m.partFilePath(root, it.id); err == nil {
				_ = os.Remove(partPath)
			}
		}
		_, _ = m.db.SQL.Exec(`UPDATE upload_sessions SET status = ?, updated_at = ? WHERE id = ?`, StatusExpired, now, it.id)
		_, _ = m.db.SQL.Exec(`DELETE FROM upload_chunks WHERE session_id = ?`, it.id)
		mu.Unlock()
		m.locks.Delete(it.id)
		cleaned++
	}

	// Prune old completed/canceled/expired session records older than 30 days.
	pruneBefore := time.Now().Add(-30 * 24 * time.Hour).Unix()
	_, _ = m.db.SQL.Exec(`DELETE FROM upload_sessions WHERE status != ? AND updated_at < ?`, StatusActive, pruneBefore)

	return cleaned, nil
}
