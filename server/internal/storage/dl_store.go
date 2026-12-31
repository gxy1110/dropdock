package storage

import (
	"database/sql"
	"encoding/json"
	"time"

	"dropdock/server/internal/model"
)

const downloadSettingsKey = "dl_cloud_settings_v1"

// ---------- Download / Notify / Cloud Auto-Transfer Settings ----------

func (d *DB) GetDownloadSettings() (model.Settings, error) {
	def := model.DefaultSettings()
	raw, ok, err := d.GetSetting(downloadSettingsKey)
	if err != nil || !ok || raw == "" {
		return def, err
	}
	if err := json.Unmarshal([]byte(raw), &def); err != nil {
		return model.DefaultSettings(), err
	}
	if def.TelegramBotToken != "" {
		if dec, err := d.Decrypt(def.TelegramBotToken); err == nil {
			def.TelegramBotToken = dec
		}
		def.TelegramHasToken = def.TelegramBotToken != ""
	}
	if def.OpenListMaxConcurrent < 1 {
		def.OpenListMaxConcurrent = 2
	}
	if def.AutoCloudUploadAction == "" {
		def.AutoCloudUploadAction = "keep"
	}
	if def.AutoCloudUploadConf == "" {
		def.AutoCloudUploadConf = "skip"
	}
	if def.AutoCloudDownloadAction == "" {
		def.AutoCloudDownloadAction = "keep"
	}
	if def.AutoCloudDownloadConf == "" {
		def.AutoCloudDownloadConf = "skip"
	}
	if def.TGMaxTranscode < 1 {
		def.TGMaxTranscode = 1
	}
	if def.AutoTGUploadAction == "" {
		def.AutoTGUploadAction = "keep"
	}
	if def.AutoTGDownloadAction == "" {
		def.AutoTGDownloadAction = "keep"
	}
	return def, nil
}

func (d *DB) SaveDownloadSettings(st model.Settings) error {
	copySt := st
	if copySt.TelegramBotToken != "" {
		enc, err := d.Encrypt(copySt.TelegramBotToken)
		if err != nil {
			return err
		}
		copySt.TelegramBotToken = enc
		copySt.TelegramHasToken = true
	} else {
		copySt.TelegramHasToken = false
	}
	if copySt.MaxConcurrentTasks < 1 {
		copySt.MaxConcurrentTasks = 1
	}
	if copySt.MaxConcurrentTasks > 20 {
		copySt.MaxConcurrentTasks = 20
	}
	if copySt.DefaultThreads < 1 {
		copySt.DefaultThreads = 1
	}
	if copySt.DefaultThreads > 32 {
		copySt.DefaultThreads = 32
	}
	if copySt.MaxRetries < 0 {
		copySt.MaxRetries = 0
	}
	if copySt.OpenListMaxConcurrent < 1 {
		copySt.OpenListMaxConcurrent = 1
	}
	if copySt.OpenListMaxConcurrent > 8 {
		copySt.OpenListMaxConcurrent = 8
	}
	if copySt.TGMaxTranscode < 1 {
		copySt.TGMaxTranscode = 1
	}
	if copySt.TGMaxTranscode > 4 {
		copySt.TGMaxTranscode = 4
	}
	if copySt.AutoTGUploadAction == "" {
		copySt.AutoTGUploadAction = "keep"
	}
	if copySt.AutoTGDownloadAction == "" {
		copySt.AutoTGDownloadAction = "keep"
	}
	raw, err := json.Marshal(copySt)
	if err != nil {
		return err
	}
	return d.SetSetting(downloadSettingsKey, string(raw))
}

// ---------- Download Tasks ----------

func (d *DB) CreateDownloadTask(t *model.Task) error {
	now := time.Now().UTC()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	headersJSON, _ := json.Marshal(t.Headers)
	if len(headersJSON) == 0 || string(headersJSON) == "null" {
		headersJSON = []byte("{}")
	}
	if t.AutoCloudMode == "" {
		t.AutoCloudMode = "default"
	}
	if t.AutoTGMode == "" {
		t.AutoTGMode = "default"
	}

	_, err := d.SQL.Exec(`
		INSERT INTO download_tasks (
			id, url, final_url, engine, status, root_id, filename, original_filename,
			save_dir, output_path, relative_path, category, mime_type, detected_ext,
			detection_source, total_size, downloaded_size, supports_range, threads,
			speed_limit, headers_json, proxy_url, insecure_tls, output_format,
			selected_variant, selected_audio, ytdlp_format, ytdlp_extra_args,
			cookie_id, duplicate_policy, max_retries, allow_skip_bad_segs,
			total_segments, completed_segments, failed_segments, cleaned_segments,
			auto_cloud_mode, cloud_profile_id, cloud_target_dir,
			auto_tg_mode, tg_profile_id,
			error_message, created_at, updated_at, completed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.URL, t.FinalURL, string(t.Engine), string(t.Status), t.RootID, t.Filename, t.OriginalFilename,
		t.SaveDir, t.OutputPath, t.RelativePath, t.Category, t.MimeType, t.DetectedExt,
		t.DetectionSource, t.TotalSize, t.DownloadedSize, boolToInt(t.SupportsRange), t.Threads,
		t.SpeedLimit, string(headersJSON), t.ProxyURL, boolToInt(t.InsecureTLS), t.OutputFormat,
		t.SelectedVariant, t.SelectedAudio, t.YTDLPFormat, t.YTDLPExtraArgs,
		t.CookieID, string(t.DuplicatePolicy), t.MaxRetries, boolToInt(t.AllowSkipBadSegs),
		t.TotalSegments, t.CompletedSegments, t.FailedSegments, t.CleanedSegments,
		t.AutoCloudMode, t.CloudProfileID, t.CloudTargetDir,
		t.AutoTGMode, t.TGProfileID,
		t.ErrorMessage, t.CreatedAt, t.UpdatedAt, t.CompletedAt,
	)
	return err
}

func (d *DB) UpdateDownloadTask(t *model.Task) error {
	t.UpdatedAt = time.Now().UTC()
	headersJSON, _ := json.Marshal(t.Headers)
	if len(headersJSON) == 0 || string(headersJSON) == "null" {
		headersJSON = []byte("{}")
	}

	_, err := d.SQL.Exec(`
		UPDATE download_tasks SET
			final_url=?, engine=?, status=?, root_id=?, filename=?, original_filename=?,
			save_dir=?, output_path=?, relative_path=?, category=?, mime_type=?,
			detected_ext=?, detection_source=?, total_size=?, downloaded_size=?,
			supports_range=?, threads=?, speed_limit=?, headers_json=?, proxy_url=?,
			insecure_tls=?, output_format=?, selected_variant=?, selected_audio=?,
			ytdlp_format=?, ytdlp_extra_args=?, cookie_id=?, duplicate_policy=?, max_retries=?,
			allow_skip_bad_segs=?, total_segments=?, completed_segments=?,
			failed_segments=?, cleaned_segments=?, auto_cloud_mode=?, cloud_profile_id=?,
			cloud_target_dir=?, auto_tg_mode=?, tg_profile_id=?, error_message=?, updated_at=?, completed_at=?
		WHERE id=?`,
		t.FinalURL, string(t.Engine), string(t.Status), t.RootID, t.Filename, t.OriginalFilename,
		t.SaveDir, t.OutputPath, t.RelativePath, t.Category, t.MimeType,
		t.DetectedExt, t.DetectionSource, t.TotalSize, t.DownloadedSize,
		boolToInt(t.SupportsRange), t.Threads, t.SpeedLimit, string(headersJSON), t.ProxyURL,
		boolToInt(t.InsecureTLS), t.OutputFormat, t.SelectedVariant, t.SelectedAudio,
		t.YTDLPFormat, t.YTDLPExtraArgs, t.CookieID, string(t.DuplicatePolicy), t.MaxRetries,
		boolToInt(t.AllowSkipBadSegs), t.TotalSegments, t.CompletedSegments,
		t.FailedSegments, t.CleanedSegments, t.AutoCloudMode, t.CloudProfileID,
		t.CloudTargetDir, t.AutoTGMode, t.TGProfileID, t.ErrorMessage, t.UpdatedAt, t.CompletedAt,
		t.ID,
	)
	return err
}

func (d *DB) GetDownloadTask(id string) (*model.Task, error) {
	row := d.SQL.QueryRow(`
		SELECT id, url, final_url, engine, status, root_id, filename, original_filename,
			save_dir, output_path, relative_path, category, mime_type, detected_ext,
			detection_source, total_size, downloaded_size, supports_range, threads,
			speed_limit, headers_json, proxy_url, insecure_tls, output_format,
			selected_variant, selected_audio, ytdlp_format, ytdlp_extra_args,
			cookie_id, duplicate_policy, max_retries, allow_skip_bad_segs,
			total_segments, completed_segments, failed_segments, cleaned_segments,
			auto_cloud_mode, cloud_profile_id, cloud_target_dir,
			auto_tg_mode, tg_profile_id,
			error_message, created_at, updated_at, completed_at
		FROM download_tasks WHERE id=?`, id)
	return scanDownloadTask(row)
}

func (d *DB) ListDownloadTasks(status string) ([]*model.Task, error) {
	q := `
		SELECT id, url, final_url, engine, status, root_id, filename, original_filename,
			save_dir, output_path, relative_path, category, mime_type, detected_ext,
			detection_source, total_size, downloaded_size, supports_range, threads,
			speed_limit, headers_json, proxy_url, insecure_tls, output_format,
			selected_variant, selected_audio, ytdlp_format, ytdlp_extra_args,
			cookie_id, duplicate_policy, max_retries, allow_skip_bad_segs,
			total_segments, completed_segments, failed_segments, cleaned_segments,
			auto_cloud_mode, cloud_profile_id, cloud_target_dir,
			auto_tg_mode, tg_profile_id,
			error_message, created_at, updated_at, completed_at
		FROM download_tasks`
	var rows *sql.Rows
	var err error
	if status != "" && status != "all" {
		q += ` WHERE status=? ORDER BY created_at DESC`
		rows, err = d.SQL.Query(q, status)
	} else {
		q += ` ORDER BY created_at DESC`
		rows, err = d.SQL.Query(q)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]*model.Task, 0)
	for rows.Next() {
		t, err := scanDownloadTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (d *DB) DeleteDownloadTask(id string) error {
	_, err := d.SQL.Exec(`DELETE FROM download_tasks WHERE id=?`, id)
	return err
}

func (d *DB) ResetInterruptedDownloadTasks() error {
	_, err := d.SQL.Exec(`UPDATE download_tasks SET status=?, updated_at=? WHERE status IN (?, ?, ?)`,
		string(model.StatusPaused), time.Now().UTC(),
		string(model.StatusDownloading), string(model.StatusProbing), string(model.StatusMerging),
	)
	return err
}

func (d *DB) SaveDownloadChunks(taskID string, chunks []model.ChunkState) error {
	tx, err := d.SQL.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM download_chunks WHERE task_id=?`, taskID); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO download_chunks(task_id, chunk_index, start_byte, end_byte, downloaded, completed) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, c := range chunks {
		if _, err := stmt.Exec(taskID, c.ChunkIndex, c.StartByte, c.EndByte, c.Downloaded, boolToInt(c.Completed)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) UpdateDownloadChunkProgress(taskID string, chunkIndex int, downloaded int64, completed bool) error {
	_, err := d.SQL.Exec(`UPDATE download_chunks SET downloaded=?, completed=? WHERE task_id=? AND chunk_index=?`,
		downloaded, boolToInt(completed), taskID, chunkIndex)
	return err
}

func (d *DB) GetDownloadChunks(taskID string) ([]model.ChunkState, error) {
	rows, err := d.SQL.Query(`SELECT task_id, chunk_index, start_byte, end_byte, downloaded, completed FROM download_chunks WHERE task_id=? ORDER BY chunk_index ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.ChunkState
	for rows.Next() {
		var c model.ChunkState
		var comp int
		if err := rows.Scan(&c.TaskID, &c.ChunkIndex, &c.StartByte, &c.EndByte, &c.Downloaded, &comp); err != nil {
			return nil, err
		}
		c.Completed = comp != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (d *DB) DeleteDownloadChunks(taskID string) error {
	_, err := d.SQL.Exec(`DELETE FROM download_chunks WHERE task_id=?`, taskID)
	return err
}

// ---------- API Keys ----------

func (d *DB) CreateAPIKey(id, name, prefix, keyHash string) error {
	_, err := d.SQL.Exec(`INSERT INTO api_keys(id, name, prefix, key_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, name, prefix, keyHash, time.Now().UTC())
	return err
}

func (d *DB) ListAPIKeys() ([]model.APIKey, error) {
	rows, err := d.SQL.Query(`SELECT id, name, prefix, created_at, last_used_at FROM api_keys ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.APIKey, 0)
	for rows.Next() {
		var k model.APIKey
		var lastUsed sql.NullTime
		if err := rows.Scan(&k.ID, &k.Name, &k.Prefix, &k.CreatedAt, &lastUsed); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			t := lastUsed.Time
			k.LastUsedAt = &t
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (d *DB) VerifyAPIKeyHash(keyHash string) (bool, error) {
	var id string
	err := d.SQL.QueryRow(`SELECT id FROM api_keys WHERE key_hash=?`, keyHash).Scan(&id)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, _ = d.SQL.Exec(`UPDATE api_keys SET last_used_at=? WHERE id=?`, time.Now().UTC(), id)
	return true, nil
}

func (d *DB) DeleteAPIKey(id string) error {
	_, err := d.SQL.Exec(`DELETE FROM api_keys WHERE id=?`, id)
	return err
}

// ---------- Site Cookies ----------

func (d *DB) SaveSiteCookie(c model.SiteCookie) error {
	_, err := d.SQL.Exec(`
		INSERT INTO site_cookies(id, name, domain, file_path, line_count, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, domain=excluded.domain, file_path=excluded.file_path, line_count=excluded.line_count, updated_at=excluded.updated_at`,
		c.ID, c.Name, c.Domain, c.FilePath, c.LineCount, c.UpdatedAt,
	)
	return err
}

func (d *DB) ListSiteCookies() ([]model.SiteCookie, error) {
	rows, err := d.SQL.Query(`SELECT id, name, domain, file_path, line_count, updated_at FROM site_cookies ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.SiteCookie, 0)
	for rows.Next() {
		var c model.SiteCookie
		if err := rows.Scan(&c.ID, &c.Name, &c.Domain, &c.FilePath, &c.LineCount, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (d *DB) GetSiteCookie(id string) (*model.SiteCookie, error) {
	var c model.SiteCookie
	err := d.SQL.QueryRow(`SELECT id, name, domain, file_path, line_count, updated_at FROM site_cookies WHERE id=?`, id).
		Scan(&c.ID, &c.Name, &c.Domain, &c.FilePath, &c.LineCount, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (d *DB) DeleteSiteCookie(id string) error {
	_, err := d.SQL.Exec(`DELETE FROM site_cookies WHERE id=?`, id)
	return err
}

type scannable interface {
	Scan(dest ...any) error
}

func scanDownloadTask(r scannable) (*model.Task, error) {
	var t model.Task
	var engine, status, headersJSON, dupPolicy string
	var supportsRange, insecureTLS, allowSkip int
	var completedAt sql.NullTime

	err := r.Scan(
		&t.ID, &t.URL, &t.FinalURL, &engine, &status, &t.RootID, &t.Filename, &t.OriginalFilename,
		&t.SaveDir, &t.OutputPath, &t.RelativePath, &t.Category, &t.MimeType, &t.DetectedExt,
		&t.DetectionSource, &t.TotalSize, &t.DownloadedSize, &supportsRange, &t.Threads,
		&t.SpeedLimit, &headersJSON, &t.ProxyURL, &insecureTLS, &t.OutputFormat,
		&t.SelectedVariant, &t.SelectedAudio, &t.YTDLPFormat, &t.YTDLPExtraArgs,
		&t.CookieID, &dupPolicy, &t.MaxRetries, &allowSkip,
		&t.TotalSegments, &t.CompletedSegments, &t.FailedSegments, &t.CleanedSegments,
		&t.AutoCloudMode, &t.CloudProfileID, &t.CloudTargetDir,
		&t.AutoTGMode, &t.TGProfileID,
		&t.ErrorMessage, &t.CreatedAt, &t.UpdatedAt, &completedAt,
	)
	if err != nil {
		return nil, err
	}
	t.Engine = model.TaskEngine(engine)
	t.Status = model.TaskStatus(status)
	t.DuplicatePolicy = model.DuplicatePolicy(dupPolicy)
	t.SupportsRange = supportsRange != 0
	t.InsecureTLS = insecureTLS != 0
	t.AllowSkipBadSegs = allowSkip != 0
	if completedAt.Valid {
		ct := completedAt.Time
		t.CompletedAt = &ct
	}
	if headersJSON != "" && headersJSON != "{}" {
		_ = json.Unmarshal([]byte(headersJSON), &t.Headers)
	}
	if t.TotalSize > 0 {
		t.Progress = float64(t.DownloadedSize) / float64(t.TotalSize) * 100
		if t.Progress > 100 {
			t.Progress = 100
		}
	} else if t.TotalSegments > 0 {
		t.Progress = float64(t.CompletedSegments) / float64(t.TotalSegments) * 100
	} else if t.Status == model.StatusCompleted {
		t.Progress = 100
	}
	return &t, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
