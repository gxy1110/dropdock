package fsops

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"time"

	"dropdock/server/internal/config"
	"dropdock/server/internal/storage"
)

type TrashItem struct {
	ID              string `json:"id"`
	RootID          string `json:"root_id"`
	OriginalRelPath string `json:"original_path"`
	Name            string `json:"name"`
	IsDir           bool   `json:"is_dir"`
	Size            int64  `json:"size"`
	DeletedAt       int64  `json:"deleted_at"`
	ExpiresAt       int64  `json:"expires_at"`
}

type TrashService struct {
	cfg *config.Config
	db  *storage.DB
}

func NewTrashService(cfg *config.Config, db *storage.DB) *TrashService {
	return &TrashService{cfg: cfg, db: db}
}

func (t *TrashService) DeletePath(root config.RootConfig, relPath string, permanent bool) error {
	absPath, cleanRel, err := ResolveInRoot(root.Path, relPath)
	if err != nil {
		return err
	}
	if cleanRel == "" {
		return ErrInvalidPath
	}
	info, err := os.Lstat(absPath)
	if err != nil {
		return err
	}

	settings, err := t.db.GetRuntimeSettings()
	if err != nil {
		return err
	}
	if permanent || !settings.TrashEnabled {
		return os.RemoveAll(absPath)
	}

	trashDir, err := ResolveInternalDir(root.Path, TrashDir)
	if err != nil {
		return err
	}
	id := "tr_" + storage.RandomHex(12)
	baseName := filepath.Base(absPath)
	trashEntryName := id + "_" + baseName
	trashAbs := filepath.Join(trashDir, trashEntryName)

	size := DirSizeQuick(absPath, info.IsDir())
	if err := os.Rename(absPath, trashAbs); err != nil {
		return fmt.Errorf("move to trash: %w", err)
	}

	now := time.Now()
	exp := now.Add(time.Duration(settings.TrashTTLDays) * 24 * time.Hour)
	isDirInt := 0
	if info.IsDir() {
		isDirInt = 1
	}
	_, err = t.db.SQL.Exec(
		`INSERT INTO trash_items(id, root_id, original_rel_path, trash_rel_path, name, is_dir, size, deleted_at, expires_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, root.ID, cleanRel, trashEntryName, baseName, isDirInt, size, now.Unix(), exp.Unix(),
	)
	return err
}

func (t *TrashService) List() ([]TrashItem, error) {
	rows, err := t.db.SQL.Query(
		`SELECT id, root_id, original_rel_path, name, is_dir, size, deleted_at, expires_at
		 FROM trash_items ORDER BY deleted_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]TrashItem, 0)
	for rows.Next() {
		var it TrashItem
		var isDirInt int
		if err := rows.Scan(&it.ID, &it.RootID, &it.OriginalRelPath, &it.Name, &isDirInt, &it.Size, &it.DeletedAt, &it.ExpiresAt); err != nil {
			return nil, err
		}
		it.IsDir = isDirInt != 0
		out = append(out, it)
	}
	return out, rows.Err()
}

func (t *TrashService) Restore(id string) (string, error) {
	var rootID, origRel, trashRel string
	err := t.db.SQL.QueryRow(
		`SELECT root_id, original_rel_path, trash_rel_path FROM trash_items WHERE id = ?`,
		id,
	).Scan(&rootID, &origRel, &trashRel)
	if err != nil {
		return "", err
	}

	root, ok := t.cfg.RootByID(rootID)
	if !ok {
		return "", fmt.Errorf("storage root %q is no longer mounted", rootID)
	}
	trashDir, err := ResolveInternalDir(root.Path, TrashDir)
	if err != nil {
		return "", err
	}
	srcAbs := filepath.Join(trashDir, filepath.Base(trashRel))
	if _, err := os.Lstat(srcAbs); err != nil {
		_, _ = t.db.SQL.Exec(`DELETE FROM trash_items WHERE id = ?`, id)
		return "", fmt.Errorf("trash item missing on disk: %w", err)
	}

	origDirRel := path.Dir(origRel)
	if origDirRel == "." {
		origDirRel = ""
	}
	destDirAbs, _, err := ResolveInRoot(root.Path, origDirRel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(destDirAbs, 0o755); err != nil {
		return "", err
	}
	finalName, destAbs := UniqueFilename(destDirAbs, path.Base(origRel))
	if err := os.Rename(srcAbs, destAbs); err != nil {
		return "", fmt.Errorf("restore from trash: %w", err)
	}
	_, _ = t.db.SQL.Exec(`DELETE FROM trash_items WHERE id = ?`, id)

	if origDirRel == "" {
		return finalName, nil
	}
	return path.Join(origDirRel, finalName), nil
}

func (t *TrashService) Purge(id string) error {
	var rootID, trashRel string
	err := t.db.SQL.QueryRow(
		`SELECT root_id, trash_rel_path FROM trash_items WHERE id = ?`,
		id,
	).Scan(&rootID, &trashRel)
	if err != nil {
		return err
	}
	if root, ok := t.cfg.RootByID(rootID); ok {
		if trashDir, err := ResolveInternalDir(root.Path, TrashDir); err == nil {
			_ = os.RemoveAll(filepath.Join(trashDir, filepath.Base(trashRel)))
		}
	}
	_, err = t.db.SQL.Exec(`DELETE FROM trash_items WHERE id = ?`, id)
	return err
}

func (t *TrashService) EmptyAll() (int, error) {
	items, err := t.List()
	if err != nil {
		return 0, err
	}
	count := 0
	for _, it := range items {
		if err := t.Purge(it.ID); err == nil {
			count++
		}
	}
	return count, nil
}

func (t *TrashService) CleanExpired() (int, error) {
	now := time.Now().Unix()
	rows, err := t.db.SQL.Query(`SELECT id FROM trash_items WHERE expires_at <= ?`, now)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	_ = rows.Close()

	cleaned := 0
	for _, id := range ids {
		if err := t.Purge(id); err == nil {
			cleaned++
		}
	}
	return cleaned, nil
}
