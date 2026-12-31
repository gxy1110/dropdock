package storage

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type DB struct {
	SQL       *sql.DB
	dataDir   string
	secretKey []byte
}

type RuntimeSettings struct {
	ServerID            string `json:"server_id"`
	ServerName          string `json:"server_name"`
	TrashEnabled        bool   `json:"trash_enabled"`
	TrashTTLDays        int    `json:"trash_ttl_days"`
	UploadTTLDays       int    `json:"upload_ttl_days"`
	DefaultWANChunkMB   int    `json:"default_wan_chunk_mb"`
	DefaultLANChunkMB   int    `json:"default_lan_chunk_mb"`
	SessionTTLHours     int    `json:"session_ttl_hours"`
	InvalidateOnRestart bool   `json:"invalidate_on_restart"`
}

func Open(dataDir string) (*DB, error) {
	return OpenWithKey(dataDir, "")
}

func OpenWithKey(dataDir, envSecret string) (*DB, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create dataDir %q: %w", dataDir, err)
	}
	dbPath := filepath.Join(dataDir, "dropdock.db")
	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", dbPath, err)
	}
	// Serialize SQLite access via single connection + WAL to guarantee zero SQLITE_BUSY
	// while heavy file I/O (pwrite / hashing) runs concurrently outside DB locks.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, p := range pragmas {
		if _, err := sqlDB.Exec(p); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("exec %q: %w", p, err)
		}
	}

	key, err := loadOrCreateSecretKey(dataDir, envSecret)
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("init secret key: %w", err)
	}

	db := &DB{SQL: sqlDB, dataDir: dataDir, secretKey: key}
	if err := db.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return db, nil
}

func (d *DB) Close() error {
	if d == nil || d.SQL == nil {
		return nil
	}
	return d.SQL.Close()
}

func (d *DB) DataDir() string {
	return d.dataDir
}

func (d *DB) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS upload_sessions (
	id TEXT PRIMARY KEY,
	root_id TEXT NOT NULL,
	target_rel_path TEXT NOT NULL,
	filename TEXT NOT NULL,
	file_size INTEGER NOT NULL,
	chunk_size INTEGER NOT NULL,
	total_chunks INTEGER NOT NULL,
	fingerprint TEXT NOT NULL,
	conflict_policy TEXT NOT NULL DEFAULT 'rename',
	status TEXT NOT NULL DEFAULT 'active',
	source_link_id TEXT NOT NULL DEFAULT '',
	final_rel_path TEXT NOT NULL DEFAULT '',
	auto_cloud_mode TEXT NOT NULL DEFAULT 'default',
	cloud_profile_id TEXT NOT NULL DEFAULT '',
	cloud_target_dir TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_upload_resume
	ON upload_sessions(status, root_id, target_rel_path, filename, file_size, fingerprint, source_link_id);

CREATE INDEX IF NOT EXISTS idx_upload_expires
	ON upload_sessions(status, expires_at);

CREATE TABLE IF NOT EXISTS upload_chunks (
	session_id TEXT NOT NULL,
	chunk_index INTEGER NOT NULL,
	size INTEGER NOT NULL,
	sha256 TEXT NOT NULL,
	uploaded_at INTEGER NOT NULL,
	PRIMARY KEY (session_id, chunk_index),
	FOREIGN KEY (session_id) REFERENCES upload_sessions(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS share_links (
	id TEXT PRIMARY KEY,
	code TEXT NOT NULL UNIQUE,
	type TEXT NOT NULL,
	root_id TEXT NOT NULL,
	rel_path TEXT NOT NULL,
	password_hash TEXT NOT NULL DEFAULT '',
	allow_list INTEGER NOT NULL DEFAULT 0,
	max_file_size INTEGER NOT NULL DEFAULT 0,
	max_total_size INTEGER NOT NULL DEFAULT 0,
	used_total_size INTEGER NOT NULL DEFAULT 0,
	max_downloads INTEGER NOT NULL DEFAULT 0,
	download_count INTEGER NOT NULL DEFAULT 0,
	expires_at INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_share_links_code ON share_links(code);

CREATE TABLE IF NOT EXISTS trash_items (
	id TEXT PRIMARY KEY,
	root_id TEXT NOT NULL,
	original_rel_path TEXT NOT NULL,
	trash_rel_path TEXT NOT NULL,
	name TEXT NOT NULL,
	is_dir INTEGER NOT NULL,
	size INTEGER NOT NULL,
	deleted_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_trash_expires ON trash_items(expires_at);

CREATE TABLE IF NOT EXISTS download_tasks (
	id TEXT PRIMARY KEY,
	url TEXT NOT NULL,
	final_url TEXT NOT NULL DEFAULT '',
	engine TEXT NOT NULL DEFAULT 'auto',
	status TEXT NOT NULL DEFAULT 'queued',
	root_id TEXT NOT NULL DEFAULT '',
	filename TEXT NOT NULL DEFAULT '',
	original_filename TEXT NOT NULL DEFAULT '',
	save_dir TEXT NOT NULL DEFAULT '',
	output_path TEXT NOT NULL DEFAULT '',
	relative_path TEXT NOT NULL DEFAULT '',
	category TEXT NOT NULL DEFAULT 'Others',
	mime_type TEXT NOT NULL DEFAULT '',
	detected_ext TEXT NOT NULL DEFAULT '',
	detection_source TEXT NOT NULL DEFAULT '',
	total_size INTEGER NOT NULL DEFAULT 0,
	downloaded_size INTEGER NOT NULL DEFAULT 0,
	supports_range INTEGER NOT NULL DEFAULT 0,
	threads INTEGER NOT NULL DEFAULT 8,
	speed_limit INTEGER NOT NULL DEFAULT 0,
	headers_json TEXT NOT NULL DEFAULT '{}',
	proxy_url TEXT NOT NULL DEFAULT '',
	insecure_tls INTEGER NOT NULL DEFAULT 0,
	output_format TEXT NOT NULL DEFAULT 'mp4',
	selected_variant TEXT NOT NULL DEFAULT '',
	selected_audio TEXT NOT NULL DEFAULT '',
	ytdlp_format TEXT NOT NULL DEFAULT '',
	ytdlp_extra_args TEXT NOT NULL DEFAULT '',
	cookie_id TEXT NOT NULL DEFAULT '',
	duplicate_policy TEXT NOT NULL DEFAULT '',
	max_retries INTEGER NOT NULL DEFAULT 0,
	allow_skip_bad_segs INTEGER NOT NULL DEFAULT 1,
	total_segments INTEGER NOT NULL DEFAULT 0,
	completed_segments INTEGER NOT NULL DEFAULT 0,
	failed_segments INTEGER NOT NULL DEFAULT 0,
	cleaned_segments INTEGER NOT NULL DEFAULT 0,
	auto_cloud_mode TEXT NOT NULL DEFAULT 'default',
	cloud_profile_id TEXT NOT NULL DEFAULT '',
	cloud_target_dir TEXT NOT NULL DEFAULT '',
	error_message TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	completed_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_dl_tasks_status_created ON download_tasks(status, created_at DESC);

CREATE TABLE IF NOT EXISTS download_chunks (
	task_id TEXT NOT NULL,
	chunk_index INTEGER NOT NULL,
	start_byte INTEGER NOT NULL,
	end_byte INTEGER NOT NULL,
	downloaded INTEGER NOT NULL DEFAULT 0,
	completed INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (task_id, chunk_index),
	FOREIGN KEY (task_id) REFERENCES download_tasks(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS api_keys (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	prefix TEXT NOT NULL,
	key_hash TEXT NOT NULL UNIQUE,
	created_at DATETIME NOT NULL,
	last_used_at DATETIME
);

CREATE TABLE IF NOT EXISTS site_cookies (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	domain TEXT NOT NULL,
	file_path TEXT NOT NULL,
	line_count INTEGER NOT NULL DEFAULT 0,
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS openlist_profiles (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	base_url TEXT NOT NULL,
	auth_mode TEXT NOT NULL DEFAULT 'password',
	username TEXT NOT NULL DEFAULT '',
	password_enc TEXT NOT NULL DEFAULT '',
	static_token_enc TEXT NOT NULL DEFAULT '',
	use_hash_login INTEGER NOT NULL DEFAULT 0,
	default_target_dir TEXT NOT NULL DEFAULT '/',
	default_transfer_mode TEXT NOT NULL DEFAULT 'auto',
	default_conflict_policy TEXT NOT NULL DEFAULT 'skip',
	default_local_action TEXT NOT NULL DEFAULT 'keep',
	path_mappings_json TEXT NOT NULL DEFAULT '[]',
	target_presets_json TEXT NOT NULL DEFAULT '[]',
	enabled INTEGER NOT NULL DEFAULT 1,
	last_status TEXT NOT NULL DEFAULT 'untested',
	last_error TEXT NOT NULL DEFAULT '',
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS openlist_jobs (
	id TEXT PRIMARY KEY,
	profile_id TEXT NOT NULL,
	source_type TEXT NOT NULL DEFAULT 'manual',
	source_ref_id TEXT NOT NULL DEFAULT '',
	root_id TEXT NOT NULL,
	local_rel_path TEXT NOT NULL,
	is_dir INTEGER NOT NULL DEFAULT 0,
	file_size INTEGER NOT NULL DEFAULT 0,
	remote_dir TEXT NOT NULL,
	remote_name TEXT NOT NULL,
	transfer_mode TEXT NOT NULL DEFAULT 'auto',
	conflict_policy TEXT NOT NULL DEFAULT 'skip',
	local_action TEXT NOT NULL DEFAULT 'keep',
	status TEXT NOT NULL DEFAULT 'queued',
	skip_reason TEXT NOT NULL DEFAULT '',
	remote_task_id TEXT NOT NULL DEFAULT '',
	progress REAL NOT NULL DEFAULT 0,
	bytes_sent INTEGER NOT NULL DEFAULT 0,
	status_message TEXT NOT NULL DEFAULT '',
	error_message TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	completed_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_openlist_jobs_status_created ON openlist_jobs(status, created_at DESC);

CREATE TABLE IF NOT EXISTS tg_profiles (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	is_default INTEGER NOT NULL DEFAULT 0,
	api_base TEXT NOT NULL DEFAULT 'https://api.telegram.org',
	bot_token_enc TEXT NOT NULL DEFAULT '',
	bot_token_mask TEXT NOT NULL DEFAULT '',
	chat_id TEXT NOT NULL DEFAULT '',
	message_thread_id INTEGER NOT NULL DEFAULT 0,
	local_path_enabled INTEGER NOT NULL DEFAULT 0,
	local_path_maps_json TEXT NOT NULL DEFAULT '[]',
	max_segment_mb INTEGER NOT NULL DEFAULT 45,
	transcode_mode TEXT NOT NULL DEFAULT 'smart',
	image_dual_send INTEGER NOT NULL DEFAULT 1,
	caption_template TEXT NOT NULL DEFAULT '{name}',
	dedup_enabled INTEGER NOT NULL DEFAULT 1,
	default_local_action TEXT NOT NULL DEFAULT 'keep',
	silent_send INTEGER NOT NULL DEFAULT 0,
	last_status TEXT NOT NULL DEFAULT 'untested',
	last_error TEXT NOT NULL DEFAULT '',
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS tg_jobs (
	id TEXT PRIMARY KEY,
	profile_id TEXT NOT NULL,
	chat_id TEXT NOT NULL DEFAULT '',
	message_thread_id INTEGER NOT NULL DEFAULT 0,
	source_type TEXT NOT NULL DEFAULT 'manual',
	source_ref_id TEXT NOT NULL DEFAULT '',
	root_id TEXT NOT NULL,
	local_rel_path TEXT NOT NULL,
	source_name TEXT NOT NULL,
	file_size INTEGER NOT NULL DEFAULT 0,
	file_fingerprint TEXT NOT NULL DEFAULT '',
	caption TEXT NOT NULL DEFAULT '',
	local_action TEXT NOT NULL DEFAULT 'keep',
	force_push INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'queued',
	stage_message TEXT NOT NULL DEFAULT '',
	progress REAL NOT NULL DEFAULT 0,
	uploaded_bytes INTEGER NOT NULL DEFAULT 0,
	total_bytes INTEGER NOT NULL DEFAULT 0,
	total_parts INTEGER NOT NULL DEFAULT 0,
	sent_parts INTEGER NOT NULL DEFAULT 0,
	sent_message_ids_json TEXT NOT NULL DEFAULT '[]',
	skip_reason TEXT NOT NULL DEFAULT '',
	error_message TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	completed_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_tg_jobs_status_created ON tg_jobs(status, created_at DESC);

CREATE TABLE IF NOT EXISTS tg_push_history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	profile_id TEXT NOT NULL,
	chat_id TEXT NOT NULL,
	message_thread_id INTEGER NOT NULL DEFAULT 0,
	file_fingerprint TEXT NOT NULL,
	file_name TEXT NOT NULL,
	file_size INTEGER NOT NULL,
	message_ids_json TEXT NOT NULL DEFAULT '[]',
	pushed_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tg_history_dedup
	ON tg_push_history(profile_id, chat_id, message_thread_id, file_fingerprint);
`
	if _, err := d.SQL.Exec(schema); err != nil {
		return fmt.Errorf("migrate sqlite schema: %w", err)
	}

	// Backward-compatible incremental column additions for existing dropdock.db upgrades.
	alters := []string{
		`ALTER TABLE upload_sessions ADD COLUMN auto_cloud_mode TEXT NOT NULL DEFAULT 'default'`,
		`ALTER TABLE upload_sessions ADD COLUMN cloud_profile_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE upload_sessions ADD COLUMN cloud_target_dir TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE upload_sessions ADD COLUMN auto_tg_mode TEXT NOT NULL DEFAULT 'default'`,
		`ALTER TABLE upload_sessions ADD COLUMN tg_profile_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE download_tasks ADD COLUMN auto_tg_mode TEXT NOT NULL DEFAULT 'default'`,
		`ALTER TABLE download_tasks ADD COLUMN tg_profile_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE download_tasks ADD COLUMN ytdlp_extra_args TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE download_tasks ADD COLUMN cookie_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE download_tasks ADD COLUMN duplicate_policy TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE download_tasks ADD COLUMN max_retries INTEGER NOT NULL DEFAULT 0`,
	}
	for _, stmt := range alters {
		if _, err := d.SQL.Exec(stmt); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return fmt.Errorf("migrate alter %q: %w", stmt, err)
			}
		}
	}
	return nil
}

func (d *DB) GetSetting(key string) (string, bool, error) {
	var val string
	err := d.SQL.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

func (d *DB) SetSetting(key, value string) error {
	now := time.Now().Unix()
	_, err := d.SQL.Exec(
		`INSERT INTO settings(key, value, updated_at) VALUES(?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		key, value, now,
	)
	return err
}

func (d *DB) EnsureDefaults(defaultServerName string) error {
	if _, ok, err := d.GetSetting("server_id"); err != nil {
		return err
	} else if !ok {
		if err := d.SetSetting("server_id", NewUUID()); err != nil {
			return err
		}
	}

	defaults := map[string]string{
		"server_name":           defaultServerName,
		"trash_enabled":         "true",
		"trash_ttl_days":        "7",
		"upload_ttl_days":       "7",
		"default_wan_chunk_mb":  "8",
		"default_lan_chunk_mb":  "16",
		"session_ttl_hours":     "24",
		"invalidate_on_restart": "true",
		"token_version":         "1",
	}
	for k, v := range defaults {
		if _, ok, err := d.GetSetting(k); err != nil {
			return err
		} else if !ok {
			if err := d.SetSetting(k, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *DB) GetRuntimeSettings() (RuntimeSettings, error) {
	getStr := func(k, fallback string) string {
		v, ok, err := d.GetSetting(k)
		if err != nil || !ok {
			return fallback
		}
		return v
	}
	getInt := func(k string, fallback int) int {
		v := getStr(k, "")
		n, err := strconv.Atoi(v)
		if err != nil {
			return fallback
		}
		return n
	}

	return RuntimeSettings{
		ServerID:            getStr("server_id", ""),
		ServerName:          getStr("server_name", "DropDock Server"),
		TrashEnabled:        getStr("trash_enabled", "true") == "true",
		TrashTTLDays:        getInt("trash_ttl_days", 7),
		UploadTTLDays:       getInt("upload_ttl_days", 7),
		DefaultWANChunkMB:   getInt("default_wan_chunk_mb", 8),
		DefaultLANChunkMB:   getInt("default_lan_chunk_mb", 16),
		SessionTTLHours:     getInt("session_ttl_hours", 24),
		InvalidateOnRestart: getStr("invalidate_on_restart", "true") == "true",
	}, nil
}

func (d *DB) UpdateRuntimeSettings(patch func(*RuntimeSettings)) (RuntimeSettings, error) {
	cur, err := d.GetRuntimeSettings()
	if err != nil {
		return cur, err
	}
	patch(&cur)

	if cur.ServerName == "" {
		cur.ServerName = "DropDock Server"
	}
	if cur.TrashTTLDays < 1 {
		cur.TrashTTLDays = 1
	}
	if cur.TrashTTLDays > 365 {
		cur.TrashTTLDays = 365
	}
	if cur.UploadTTLDays < 1 {
		cur.UploadTTLDays = 1
	}
	if cur.UploadTTLDays > 90 {
		cur.UploadTTLDays = 90
	}
	if cur.DefaultWANChunkMB < 1 {
		cur.DefaultWANChunkMB = 1
	}
	if cur.DefaultWANChunkMB > 64 {
		cur.DefaultWANChunkMB = 64
	}
	if cur.DefaultLANChunkMB < 2 {
		cur.DefaultLANChunkMB = 2
	}
	if cur.DefaultLANChunkMB > 64 {
		cur.DefaultLANChunkMB = 64
	}
	if cur.SessionTTLHours < 1 {
		cur.SessionTTLHours = 1
	}
	if cur.SessionTTLHours > 720 {
		cur.SessionTTLHours = 720
	}

	pairs := map[string]string{
		"server_name":           cur.ServerName,
		"trash_enabled":         strconv.FormatBool(cur.TrashEnabled),
		"trash_ttl_days":        strconv.Itoa(cur.TrashTTLDays),
		"upload_ttl_days":       strconv.Itoa(cur.UploadTTLDays),
		"default_wan_chunk_mb":  strconv.Itoa(cur.DefaultWANChunkMB),
		"default_lan_chunk_mb":  strconv.Itoa(cur.DefaultLANChunkMB),
		"session_ttl_hours":     strconv.Itoa(cur.SessionTTLHours),
		"invalidate_on_restart": strconv.FormatBool(cur.InvalidateOnRestart),
	}
	for k, v := range pairs {
		if err := d.SetSetting(k, v); err != nil {
			return cur, err
		}
	}
	return cur, nil
}

func NewUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func RandomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
