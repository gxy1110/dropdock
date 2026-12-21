package storage

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"dropdock/server/internal/model"
)

// OpenListProfileSecrets holds decrypted credentials for runtime auth (never serialized to HTTP).
type OpenListProfileSecrets struct {
	Profile     model.OpenListProfile
	Password    string
	StaticToken string
}

func (d *DB) SaveOpenListProfile(p *model.OpenListProfile, updatePassword, updateStaticToken bool) error {
	now := time.Now().UTC()
	p.UpdatedAt = now
	if p.ID == "" {
		p.ID = "olp_" + RandomHex(8)
	}
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if p.AuthMode == "" {
		p.AuthMode = "password"
	}
	if p.DefaultTargetDir == "" {
		p.DefaultTargetDir = "/"
	}
	if p.DefaultTransferMode == "" {
		p.DefaultTransferMode = "auto"
	}
	if p.DefaultConflictPolicy == "" {
		p.DefaultConflictPolicy = "skip"
	}
	if p.DefaultLocalAction == "" {
		p.DefaultLocalAction = "keep"
	}
	if p.LastStatus == "" {
		p.LastStatus = "untested"
	}

	var existingPwEnc, existingTokEnc string
	_ = d.SQL.QueryRow(`SELECT password_enc, static_token_enc FROM openlist_profiles WHERE id=?`, p.ID).Scan(&existingPwEnc, &existingTokEnc)

	pwEnc := existingPwEnc
	if updatePassword {
		if p.Password == "" {
			pwEnc = ""
		} else {
			var err error
			pwEnc, err = d.Encrypt(p.Password)
			if err != nil {
				return err
			}
		}
	}
	tokEnc := existingTokEnc
	if updateStaticToken {
		if p.StaticToken == "" {
			tokEnc = ""
		} else {
			var err error
			tokEnc, err = d.Encrypt(p.StaticToken)
			if err != nil {
				return err
			}
		}
	}

	mappings := p.PathMappings
	if mappings == nil {
		mappings = []model.OpenListPathMapping{}
	}
	mappingsJSON, _ := json.Marshal(mappings)

	presets := p.TargetPresets
	if presets == nil {
		presets = []model.OpenListTargetPreset{}
	}
	presetsJSON, _ := json.Marshal(presets)

	_, err := d.SQL.Exec(`
		INSERT INTO openlist_profiles (
			id, name, base_url, auth_mode, username, password_enc, static_token_enc,
			use_hash_login, default_target_dir, default_transfer_mode, default_conflict_policy,
			default_local_action, path_mappings_json, target_presets_json, enabled,
			last_status, last_error, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name,
			base_url=excluded.base_url,
			auth_mode=excluded.auth_mode,
			username=excluded.username,
			password_enc=excluded.password_enc,
			static_token_enc=excluded.static_token_enc,
			use_hash_login=excluded.use_hash_login,
			default_target_dir=excluded.default_target_dir,
			default_transfer_mode=excluded.default_transfer_mode,
			default_conflict_policy=excluded.default_conflict_policy,
			default_local_action=excluded.default_local_action,
			path_mappings_json=excluded.path_mappings_json,
			target_presets_json=excluded.target_presets_json,
			enabled=excluded.enabled,
			last_status=excluded.last_status,
			last_error=excluded.last_error,
			updated_at=excluded.updated_at`,
		p.ID, p.Name, p.BaseURL, p.AuthMode, p.Username, pwEnc, tokEnc,
		boolToInt(p.UseHashLogin), p.DefaultTargetDir, p.DefaultTransferMode, p.DefaultConflictPolicy,
		p.DefaultLocalAction, string(mappingsJSON), string(presetsJSON), boolToInt(p.Enabled),
		p.LastStatus, p.LastError, p.UpdatedAt,
	)
	if err != nil {
		return err
	}
	p.HasPassword = pwEnc != ""
	p.HasStaticToken = tokEnc != ""
	p.Password = ""
	p.StaticToken = ""
	return nil
}

func (d *DB) UpdateOpenListProfileStatus(id, status, lastErr string) error {
	// Intentionally keep updated_at unchanged so status updates do not invalidate cached JWT clients.
	_, err := d.SQL.Exec(`UPDATE openlist_profiles SET last_status=?, last_error=? WHERE id=?`,
		status, lastErr, id)
	return err
}

func (d *DB) ListOpenListProfiles() ([]model.OpenListProfile, error) {
	rows, err := d.SQL.Query(`
		SELECT id, name, base_url, auth_mode, username, password_enc, static_token_enc,
			use_hash_login, default_target_dir, default_transfer_mode, default_conflict_policy,
			default_local_action, path_mappings_json, target_presets_json, enabled,
			last_status, last_error, updated_at
		FROM openlist_profiles ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.OpenListProfile, 0)
	for rows.Next() {
		sec, err := d.scanOpenListProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sec.Profile)
	}
	return out, rows.Err()
}

func (d *DB) GetOpenListProfileSecrets(id string) (*OpenListProfileSecrets, error) {
	row := d.SQL.QueryRow(`
		SELECT id, name, base_url, auth_mode, username, password_enc, static_token_enc,
			use_hash_login, default_target_dir, default_transfer_mode, default_conflict_policy,
			default_local_action, path_mappings_json, target_presets_json, enabled,
			last_status, last_error, updated_at
		FROM openlist_profiles WHERE id=?`, id)
	return d.scanOpenListProfile(row)
}

func (d *DB) DeleteOpenListProfile(id string) error {
	_, err := d.SQL.Exec(`DELETE FROM openlist_profiles WHERE id=?`, id)
	return err
}

func (d *DB) scanOpenListProfile(r scannable) (*OpenListProfileSecrets, error) {
	var p model.OpenListProfile
	var pwEnc, tokEnc, mappingsJSON, presetsJSON string
	var useHash, enabled int

	err := r.Scan(
		&p.ID, &p.Name, &p.BaseURL, &p.AuthMode, &p.Username, &pwEnc, &tokEnc,
		&useHash, &p.DefaultTargetDir, &p.DefaultTransferMode, &p.DefaultConflictPolicy,
		&p.DefaultLocalAction, &mappingsJSON, &presetsJSON, &enabled,
		&p.LastStatus, &p.LastError, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	p.UseHashLogin = useHash != 0
	p.Enabled = enabled != 0
	p.HasPassword = pwEnc != ""
	p.HasStaticToken = tokEnc != ""
	p.PathMappings = []model.OpenListPathMapping{}
	p.TargetPresets = []model.OpenListTargetPreset{}
	if mappingsJSON != "" {
		_ = json.Unmarshal([]byte(mappingsJSON), &p.PathMappings)
	}
	if presetsJSON != "" {
		_ = json.Unmarshal([]byte(presetsJSON), &p.TargetPresets)
	}
	pw, _ := d.Decrypt(pwEnc)
	tok, _ := d.Decrypt(tokEnc)
	return &OpenListProfileSecrets{
		Profile:     p,
		Password:    pw,
		StaticToken: tok,
	}, nil
}

// ---------- OpenList Transfer Jobs ----------

func (d *DB) CreateOpenListJob(j *model.OpenListJob) error {
	now := time.Now().UTC()
	if j.ID == "" {
		j.ID = "olj_" + RandomHex(10)
	}
	if j.CreatedAt.IsZero() {
		j.CreatedAt = now
	}
	j.UpdatedAt = now
	if j.Status == "" {
		j.Status = model.CloudStatusQueued
	}

	_, err := d.SQL.Exec(`
		INSERT INTO openlist_jobs (
			id, profile_id, source_type, source_ref_id, root_id, local_rel_path,
			is_dir, file_size, remote_dir, remote_name, transfer_mode, conflict_policy,
			local_action, status, skip_reason, remote_task_id, progress, bytes_sent,
			status_message, error_message, created_at, updated_at, completed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.ProfileID, j.SourceType, j.SourceRefID, j.RootID, j.LocalRelPath,
		boolToInt(j.IsDir), j.FileSize, j.RemoteDir, j.RemoteName, j.TransferMode, j.ConflictPolicy,
		j.LocalAction, string(j.Status), j.SkipReason, j.RemoteTaskID, j.Progress, j.BytesSent,
		j.StatusMessage, j.ErrorMessage, j.CreatedAt, j.UpdatedAt, j.CompletedAt,
	)
	return err
}

func (d *DB) UpdateOpenListJob(j *model.OpenListJob) error {
	j.UpdatedAt = time.Now().UTC()
	_, err := d.SQL.Exec(`
		UPDATE openlist_jobs SET
			remote_dir=?, remote_name=?, transfer_mode=?, status=?, skip_reason=?,
			remote_task_id=?, progress=?, bytes_sent=?, status_message=?, error_message=?,
			updated_at=?, completed_at=?
		WHERE id=?`,
		j.RemoteDir, j.RemoteName, j.TransferMode, string(j.Status), j.SkipReason,
		j.RemoteTaskID, j.Progress, j.BytesSent, j.StatusMessage, j.ErrorMessage,
		j.UpdatedAt, j.CompletedAt, j.ID,
	)
	return err
}

func (d *DB) GetOpenListJob(id string) (*model.OpenListJob, error) {
	row := d.SQL.QueryRow(`
		SELECT j.id, j.profile_id, COALESCE(p.name, ''), j.source_type, j.source_ref_id,
			j.root_id, j.local_rel_path, j.is_dir, j.file_size, j.remote_dir, j.remote_name,
			j.transfer_mode, j.conflict_policy, j.local_action, j.status, j.skip_reason,
			j.remote_task_id, j.progress, j.bytes_sent, j.status_message, j.error_message,
			j.created_at, j.updated_at, j.completed_at
		FROM openlist_jobs j
		LEFT JOIN openlist_profiles p ON p.id = j.profile_id
		WHERE j.id=?`, id)
	return scanOpenListJob(row)
}

func (d *DB) ListOpenListJobs(status string, limit int) ([]*model.OpenListJob, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	base := `
		SELECT j.id, j.profile_id, COALESCE(p.name, ''), j.source_type, j.source_ref_id,
			j.root_id, j.local_rel_path, j.is_dir, j.file_size, j.remote_dir, j.remote_name,
			j.transfer_mode, j.conflict_policy, j.local_action, j.status, j.skip_reason,
			j.remote_task_id, j.progress, j.bytes_sent, j.status_message, j.error_message,
			j.created_at, j.updated_at, j.completed_at
		FROM openlist_jobs j
		LEFT JOIN openlist_profiles p ON p.id = j.profile_id`
	var rows *sql.Rows
	var err error
	if status != "" && status != "all" {
		rows, err = d.SQL.Query(base+` WHERE j.status=? ORDER BY j.created_at DESC LIMIT ?`, status, limit)
	} else {
		rows, err = d.SQL.Query(base+` ORDER BY j.created_at DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]*model.OpenListJob, 0)
	for rows.Next() {
		j, err := scanOpenListJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (d *DB) DeleteOpenListJob(id string) error {
	_, err := d.SQL.Exec(`DELETE FROM openlist_jobs WHERE id=?`, id)
	return err
}

func (d *DB) ClearFinishedOpenListJobs() (int64, error) {
	res, err := d.SQL.Exec(`DELETE FROM openlist_jobs WHERE status IN (?, ?, ?)`,
		string(model.CloudStatusCompleted), string(model.CloudStatusSkipped), string(model.CloudStatusCanceled))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// RecoverInterruptedOpenListJobs re-queues jobs interrupted mid-flight on server restart,
// preserving polling jobs that already hold a remote_task_id so they resume polling without re-uploading.
func (d *DB) RecoverInterruptedOpenListJobs() error {
	now := time.Now().UTC()
	_, err := d.SQL.Exec(`
		UPDATE openlist_jobs SET status=?, updated_at=?
		WHERE status IN (?, ?) OR (status = ? AND remote_task_id = '')`,
		string(model.CloudStatusQueued), now,
		string(model.CloudStatusChecking), string(model.CloudStatusUploading), string(model.CloudStatusPolling),
	)
	return err
}

func scanOpenListJob(r scannable) (*model.OpenListJob, error) {
	var j model.OpenListJob
	var isDir int
	var status string
	var completedAt sql.NullTime
	err := r.Scan(
		&j.ID, &j.ProfileID, &j.ProfileName, &j.SourceType, &j.SourceRefID,
		&j.RootID, &j.LocalRelPath, &isDir, &j.FileSize, &j.RemoteDir, &j.RemoteName,
		&j.TransferMode, &j.ConflictPolicy, &j.LocalAction, &status, &j.SkipReason,
		&j.RemoteTaskID, &j.Progress, &j.BytesSent, &j.StatusMessage, &j.ErrorMessage,
		&j.CreatedAt, &j.UpdatedAt, &completedAt,
	)
	if err != nil {
		return nil, err
	}
	j.IsDir = isDir != 0
	j.Status = model.OpenListJobStatus(status)
	if completedAt.Valid {
		ct := completedAt.Time
		j.CompletedAt = &ct
	}
	return &j, nil
}
