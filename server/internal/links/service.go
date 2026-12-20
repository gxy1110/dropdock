package links

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"time"

	"dropdock/server/internal/auth"
	"dropdock/server/internal/config"
	"dropdock/server/internal/fsops"
	"dropdock/server/internal/storage"
)

const (
	TypeCollect = "collect"
	TypeShare   = "share"
)

var (
	ErrLinkNotFound     = errors.New("link not found")
	ErrLinkExpired      = errors.New("link has expired")
	ErrDownloadLimit    = errors.New("download limit reached")
	ErrInvalidPassword  = errors.New("invalid password")
)

type ShareLink struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Type          string `json:"type"`
	RootID        string `json:"root_id"`
	RelPath       string `json:"rel_path"`
	HasPassword   bool   `json:"has_password"`
	PasswordHash  string `json:"-"`
	AllowList     bool   `json:"allow_list"`
	MaxFileSize   int64  `json:"max_file_size"`
	MaxTotalSize  int64  `json:"max_total_size"`
	UsedTotalSize int64  `json:"used_total_size"`
	MaxDownloads  int    `json:"max_downloads"`
	DownloadCount int    `json:"download_count"`
	ExpiresAt     int64  `json:"expires_at"`
	CreatedAt     int64  `json:"created_at"`
	IsDir         bool   `json:"is_dir"`
	TargetExists  bool   `json:"target_exists"`
}

type CreateRequest struct {
	Type           string `json:"type"`
	RootID         string `json:"root_id"`
	RelPath        string `json:"rel_path"`
	Password       string `json:"password"`
	AllowList      bool   `json:"allow_list"`
	MaxFileSize    int64  `json:"max_file_size"`
	MaxTotalSize   int64  `json:"max_total_size"`
	MaxDownloads   int    `json:"max_downloads"`
	ExpiresInHours int    `json:"expires_in_hours"`
}

type Service struct {
	cfg *config.Config
	db  *storage.DB
}

func NewService(cfg *config.Config, db *storage.DB) *Service {
	return &Service{cfg: cfg, db: db}
}

func (s *Service) Create(req CreateRequest) (*ShareLink, error) {
	linkType := strings.ToLower(strings.TrimSpace(req.Type))
	if linkType != TypeCollect && linkType != TypeShare {
		return nil, errors.New("type must be 'collect' or 'share'")
	}
	root, ok := s.cfg.RootByID(req.RootID)
	if !ok {
		return nil, fmt.Errorf("unknown root %q", req.RootID)
	}
	absPath, cleanRel, err := fsops.ResolveInRoot(root.Path, req.RelPath)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("target path does not exist: %w", err)
	}
	if linkType == TypeCollect && !fi.IsDir() {
		return nil, errors.New("collect link target must be a directory")
	}

	var pwHash string
	if pw := strings.TrimSpace(req.Password); pw != "" {
		pwHash, err = auth.HashPassword(pw)
		if err != nil {
			return nil, err
		}
	}

	now := time.Now()
	var exp int64
	if req.ExpiresInHours > 0 {
		exp = now.Add(time.Duration(req.ExpiresInHours) * time.Hour).Unix()
	}

	id := "lnk_" + storage.RandomHex(10)
	code := generateCode(8)
	allowListInt := 0
	if req.AllowList {
		allowListInt = 1
	}

	_, err = s.db.SQL.Exec(
		`INSERT INTO share_links(
			id, code, type, root_id, rel_path, password_hash, allow_list,
			max_file_size, max_total_size, used_total_size, max_downloads, download_count,
			expires_at, created_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, 0, ?, ?)`,
		id, code, linkType, root.ID, cleanRel, pwHash, allowListInt,
		maxInt64(0, req.MaxFileSize), maxInt64(0, req.MaxTotalSize), maxInt(0, req.MaxDownloads),
		exp, now.Unix(),
	)
	if err != nil {
		return nil, err
	}

	return &ShareLink{
		ID:           id,
		Code:         code,
		Type:         linkType,
		RootID:       root.ID,
		RelPath:      cleanRel,
		HasPassword:  pwHash != "",
		PasswordHash: pwHash,
		AllowList:    req.AllowList,
		MaxFileSize:  maxInt64(0, req.MaxFileSize),
		MaxTotalSize: maxInt64(0, req.MaxTotalSize),
		MaxDownloads: maxInt(0, req.MaxDownloads),
		ExpiresAt:    exp,
		CreatedAt:    now.Unix(),
		IsDir:        fi.IsDir(),
		TargetExists: true,
	}, nil
}

func (s *Service) List() ([]ShareLink, error) {
	// Clean up orphaned links whose storage root is mounted & online,
	// yet the target file/folder was deleted externally.
	_, _ = s.PruneMissingTargets()

	rows, err := s.db.SQL.Query(
		`SELECT id, code, type, root_id, rel_path, password_hash, allow_list,
		        max_file_size, max_total_size, used_total_size, max_downloads, download_count,
		        expires_at, created_at
		 FROM share_links ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ShareLink, 0)
	for rows.Next() {
		lnk, err := s.scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *lnk)
	}
	return out, rows.Err()
}

// SyncMovedPath keeps share/collect links valid and up-to-date when a file or folder
// is renamed or moved within the same storage root.
func (s *Service) SyncMovedPath(rootID, oldRel, newRel string) (int, error) {
	oldClean, err := fsops.NormalizeRelPath(oldRel)
	if err != nil || oldClean == "" {
		return 0, err
	}
	newClean, err := fsops.NormalizeRelPath(newRel)
	if err != nil || newClean == "" {
		return 0, err
	}
	if oldClean == newClean {
		return 0, nil
	}

	prefix := oldClean + "/"
	rows, err := s.db.SQL.Query(
		`SELECT id, rel_path FROM share_links WHERE root_id = ? AND (rel_path = ? OR rel_path LIKE ?)`,
		rootID, oldClean, prefix+"%",
	)
	if err != nil {
		return 0, err
	}
	type pair struct {
		id      string
		relPath string
	}
	var matches []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.id, &p.relPath); err == nil {
			matches = append(matches, p)
		}
	}
	_ = rows.Close()

	updated := 0
	for _, m := range matches {
		var nextRel string
		if m.relPath == oldClean {
			nextRel = newClean
		} else if strings.HasPrefix(m.relPath, prefix) {
			nextRel = newClean + "/" + strings.TrimPrefix(m.relPath, prefix)
		} else {
			continue
		}
		if _, err := s.db.SQL.Exec(`UPDATE share_links SET rel_path = ? WHERE id = ?`, nextRel, m.id); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

// DeleteByPathPrefix removes all share/collect links pointing to relPath or any descendant inside it.
func (s *Service) DeleteByPathPrefix(rootID, relPath string) (int, error) {
	clean, err := fsops.NormalizeRelPath(relPath)
	if err != nil || clean == "" {
		return 0, err
	}
	res, err := s.db.SQL.Exec(
		`DELETE FROM share_links WHERE root_id = ? AND (rel_path = ? OR rel_path LIKE ?)`,
		rootID, clean, clean+"/%",
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// PruneMissingTargets removes links whose target no longer exists on disk,
// ONLY when their parent storage root is online and readable (avoiding accidental
// deletion if an external drive is temporarily unmounted).
func (s *Service) PruneMissingTargets() (int, error) {
	rows, err := s.db.SQL.Query(`SELECT id, root_id, rel_path FROM share_links`)
	if err != nil {
		return 0, err
	}
	type rowItem struct {
		id      string
		rootID  string
		relPath string
	}
	var all []rowItem
	for rows.Next() {
		var it rowItem
		if err := rows.Scan(&it.id, &it.rootID, &it.relPath); err == nil {
			all = append(all, it)
		}
	}
	_ = rows.Close()

	pruned := 0
	for _, it := range all {
		root, ok := s.cfg.RootByID(it.rootID)
		if !ok {
			continue
		}
		if ri, err := os.Stat(root.Path); err != nil || !ri.IsDir() {
			continue
		}
		abs, _, err := fsops.ResolveInRoot(root.Path, it.relPath)
		if err != nil {
			continue
		}
		if _, err := os.Stat(abs); os.IsNotExist(err) {
			if _, delErr := s.db.SQL.Exec(`DELETE FROM share_links WHERE id = ?`, it.id); delErr == nil {
				pruned++
			}
		}
	}
	return pruned, nil
}

func (s *Service) GetByCode(code string) (*ShareLink, error) {
	row := s.db.SQL.QueryRow(
		`SELECT id, code, type, root_id, rel_path, password_hash, allow_list,
		        max_file_size, max_total_size, used_total_size, max_downloads, download_count,
		        expires_at, created_at
		 FROM share_links WHERE code = ?`,
		strings.TrimSpace(code),
	)
	lnk, err := s.scanRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLinkNotFound
	}
	if err != nil {
		return nil, err
	}
	return lnk, nil
}

func (s *Service) Delete(id string) error {
	_, err := s.db.SQL.Exec(`DELETE FROM share_links WHERE id = ?`, id)
	return err
}

func (s *Service) IsExpired(lnk *ShareLink) bool {
	return lnk.ExpiresAt > 0 && time.Now().Unix() > lnk.ExpiresAt
}

func (s *Service) CheckCollectQuota(lnk *ShareLink, incomingFileSize int64) error {
	if s.IsExpired(lnk) {
		return ErrLinkExpired
	}
	if lnk.MaxFileSize > 0 && incomingFileSize > lnk.MaxFileSize {
		return fmt.Errorf("file size exceeds link limit (%d bytes)", lnk.MaxFileSize)
	}
	if lnk.MaxTotalSize > 0 && lnk.UsedTotalSize+incomingFileSize > lnk.MaxTotalSize {
		return fmt.Errorf("upload exceeds remaining collect quota")
	}
	return nil
}

func (s *Service) ConsumeDownload(lnk *ShareLink) error {
	if s.IsExpired(lnk) {
		return ErrLinkExpired
	}
	if lnk.MaxDownloads > 0 {
		res, err := s.db.SQL.Exec(
			`UPDATE share_links SET download_count = download_count + 1
			 WHERE id = ? AND download_count < max_downloads`,
			lnk.ID,
		)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrDownloadLimit
		}
		return nil
	}
	_, err := s.db.SQL.Exec(`UPDATE share_links SET download_count = download_count + 1 WHERE id = ?`, lnk.ID)
	return err
}

type scanner interface {
	Scan(dest ...any) error
}

func (s *Service) scanRow(sc scanner) (*ShareLink, error) {
	var lnk ShareLink
	var allowListInt int
	err := sc.Scan(
		&lnk.ID, &lnk.Code, &lnk.Type, &lnk.RootID, &lnk.RelPath, &lnk.PasswordHash,
		&allowListInt, &lnk.MaxFileSize, &lnk.MaxTotalSize, &lnk.UsedTotalSize,
		&lnk.MaxDownloads, &lnk.DownloadCount, &lnk.ExpiresAt, &lnk.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	lnk.HasPassword = lnk.PasswordHash != ""
	lnk.AllowList = allowListInt != 0
	if root, ok := s.cfg.RootByID(lnk.RootID); ok {
		if abs, _, err := fsops.ResolveInRoot(root.Path, lnk.RelPath); err == nil {
			if fi, err := os.Stat(abs); err == nil {
				lnk.IsDir = fi.IsDir()
				lnk.TargetExists = true
			}
		}
	}
	return &lnk, nil
}

func generateCode(length int) string {
	const alphabet = "23456789abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ"
	max := big.NewInt(int64(len(alphabet)))
	var b strings.Builder
	b.Grow(length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			b.WriteByte(alphabet[i%len(alphabet)])
			continue
		}
		b.WriteByte(alphabet[n.Int64()])
	}
	return b.String()
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
