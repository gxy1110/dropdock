package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"dropdock/server/internal/model"
)

// TGProfileSecrets holds the decrypted Telegram bot token for runtime API calls (never serialized to HTTP).
type TGProfileSecrets struct {
	Profile  model.TGProfile
	BotToken string
}

type TGPushRecord struct {
	FileName   string
	FileSize   int64
	MessageIDs []int64
	PushedAt   time.Time
}

// MaskBotToken returns a safe redacted representation such as "8344****:****abcd".
func MaskBotToken(token string) string {
	t := strings.TrimSpace(token)
	if t == "" {
		return ""
	}
	if idx := strings.IndexByte(t, ':'); idx > 0 {
		left := t[:idx]
		right := t[idx+1:]
		if len(left) > 4 {
			left = left[:4] + "****"
		}
		if len(right) > 4 {
			right = "****" + right[len(right)-4:]
		} else if len(right) > 0 {
			right = "****"
		}
		return left + ":" + right
	}
	if len(t) <= 8 {
		return "****"
	}
	return t[:4] + "****" + t[len(t)-4:]
}

func IsOfficialTGBotAPI(apiBase string) bool {
	u := strings.ToLower(strings.TrimRight(strings.TrimSpace(apiBase), "/"))
	return u == "" || u == "https://api.telegram.org" || u == "http://api.telegram.org"
}

func (d *DB) SaveTGProfile(p *model.TGProfile, updateToken bool) error {
	now := time.Now().UTC()
	p.UpdatedAt = now
	if p.ID == "" {
		p.ID = "tgp_" + RandomHex(8)
	}
	p.Name = strings.TrimSpace(p.Name)
	p.APIBase = strings.TrimRight(strings.TrimSpace(p.APIBase), "/")
	if p.APIBase == "" {
		p.APIBase = "https://api.telegram.org"
	}
	p.ChatID = strings.TrimSpace(p.ChatID)
	if p.TranscodeMode == "" {
		p.TranscodeMode = "smart"
	}
	if p.CaptionTemplate == "" {
		p.CaptionTemplate = "{name}"
	}
	if p.DefaultLocalAction == "" {
		p.DefaultLocalAction = "keep"
	}
	if p.LastStatus == "" {
		p.LastStatus = "untested"
	}
	if p.MaxSegmentMB <= 0 {
		if IsOfficialTGBotAPI(p.APIBase) {
			p.MaxSegmentMB = 45
		} else {
			p.MaxSegmentMB = 1800
		}
	}
	if IsOfficialTGBotAPI(p.APIBase) && p.MaxSegmentMB > 48 {
		p.MaxSegmentMB = 48
	}
	if p.MaxSegmentMB > 1950 {
		p.MaxSegmentMB = 1950
	}

	var existingEnc, existingMask string
	_ = d.SQL.QueryRow(`SELECT bot_token_enc, bot_token_mask FROM tg_profiles WHERE id=?`, p.ID).Scan(&existingEnc, &existingMask)

	tokEnc := existingEnc
	tokMask := existingMask
	if updateToken {
		if strings.TrimSpace(p.BotToken) == "" {
			tokEnc = ""
			tokMask = ""
		} else {
			var err error
			tokEnc, err = d.Encrypt(strings.TrimSpace(p.BotToken))
			if err != nil {
				return err
			}
			tokMask = MaskBotToken(p.BotToken)
		}
	}

	maps := p.LocalPathMaps
	if maps == nil {
		maps = []model.TGPathMapping{}
	}
	mapsJSON, _ := json.Marshal(maps)

	if p.IsDefault {
		_, _ = d.SQL.Exec(`UPDATE tg_profiles SET is_default=0 WHERE id != ?`, p.ID)
	}

	_, err := d.SQL.Exec(`
		INSERT INTO tg_profiles (
			id, name, enabled, is_default, api_base, bot_token_enc, bot_token_mask,
			chat_id, message_thread_id, local_path_enabled, local_path_maps_json,
			max_segment_mb, transcode_mode, image_dual_send, caption_template,
			dedup_enabled, default_local_action, silent_send,
			last_status, last_error, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name,
			enabled=excluded.enabled,
			is_default=excluded.is_default,
			api_base=excluded.api_base,
			bot_token_enc=excluded.bot_token_enc,
			bot_token_mask=excluded.bot_token_mask,
			chat_id=excluded.chat_id,
			message_thread_id=excluded.message_thread_id,
			local_path_enabled=excluded.local_path_enabled,
			local_path_maps_json=excluded.local_path_maps_json,
			max_segment_mb=excluded.max_segment_mb,
			transcode_mode=excluded.transcode_mode,
			image_dual_send=excluded.image_dual_send,
			caption_template=excluded.caption_template,
			dedup_enabled=excluded.dedup_enabled,
			default_local_action=excluded.default_local_action,
			silent_send=excluded.silent_send,
			last_status=excluded.last_status,
			last_error=excluded.last_error,
			updated_at=excluded.updated_at`,
		p.ID, p.Name, boolToInt(p.Enabled), boolToInt(p.IsDefault), p.APIBase, tokEnc, tokMask,
		p.ChatID, p.MessageThreadID, boolToInt(p.LocalPathEnabled), string(mapsJSON),
		p.MaxSegmentMB, p.TranscodeMode, boolToInt(p.ImageDualSend), p.CaptionTemplate,
		boolToInt(p.DedupEnabled), p.DefaultLocalAction, boolToInt(p.SilentSend),
		p.LastStatus, p.LastError, p.UpdatedAt,
	)
	if err != nil {
		return err
	}
	p.HasBotToken = tokEnc != ""
	p.BotTokenMask = tokMask
	p.BotToken = ""
	return nil
}

func (d *DB) UpdateTGProfileStatus(id, status, lastErr string) error {
	_, err := d.SQL.Exec(`UPDATE tg_profiles SET last_status=?, last_error=? WHERE id=?`,
		status, lastErr, id)
	return err
}

func (d *DB) ListTGProfiles() ([]model.TGProfile, error) {
	rows, err := d.SQL.Query(`
		SELECT id, name, enabled, is_default, api_base, bot_token_enc, bot_token_mask,
			chat_id, message_thread_id, local_path_enabled, local_path_maps_json,
			max_segment_mb, transcode_mode, image_dual_send, caption_template,
			dedup_enabled, default_local_action, silent_send,
			last_status, last_error, updated_at
		FROM tg_profiles ORDER BY is_default DESC, updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.TGProfile, 0)
	for rows.Next() {
		sec, err := d.scanTGProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sec.Profile)
	}
	return out, rows.Err()
}

func (d *DB) GetTGProfileSecrets(id string) (*TGProfileSecrets, error) {
	row := d.SQL.QueryRow(`
		SELECT id, name, enabled, is_default, api_base, bot_token_enc, bot_token_mask,
			chat_id, message_thread_id, local_path_enabled, local_path_maps_json,
			max_segment_mb, transcode_mode, image_dual_send, caption_template,
			dedup_enabled, default_local_action, silent_send,
			last_status, last_error, updated_at
		FROM tg_profiles WHERE id=?`, id)
	return d.scanTGProfile(row)
}

func (d *DB) GetDefaultTGProfileSecrets() (*TGProfileSecrets, error) {
	row := d.SQL.QueryRow(`
		SELECT id, name, enabled, is_default, api_base, bot_token_enc, bot_token_mask,
			chat_id, message_thread_id, local_path_enabled, local_path_maps_json,
			max_segment_mb, transcode_mode, image_dual_send, caption_template,
			dedup_enabled, default_local_action, silent_send,
			last_status, last_error, updated_at
		FROM tg_profiles WHERE enabled=1 ORDER BY is_default DESC, updated_at DESC LIMIT 1`)
	return d.scanTGProfile(row)
}

func (d *DB) DeleteTGProfile(id string) error {
	_, err := d.SQL.Exec(`DELETE FROM tg_profiles WHERE id=?`, id)
	return err
}

func (d *DB) scanTGProfile(r scannable) (*TGProfileSecrets, error) {
	var p model.TGProfile
	var tokEnc, mapsJSON string
	var enabled, isDefault, localEnabled, imgDual, dedup, silent int

	err := r.Scan(
		&p.ID, &p.Name, &enabled, &isDefault, &p.APIBase, &tokEnc, &p.BotTokenMask,
		&p.ChatID, &p.MessageThreadID, &localEnabled, &mapsJSON,
		&p.MaxSegmentMB, &p.TranscodeMode, &imgDual, &p.CaptionTemplate,
		&dedup, &p.DefaultLocalAction, &silent,
		&p.LastStatus, &p.LastError, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	p.Enabled = enabled != 0
	p.IsDefault = isDefault != 0
	p.HasBotToken = tokEnc != ""
	p.LocalPathEnabled = localEnabled != 0
	p.ImageDualSend = imgDual != 0
	p.DedupEnabled = dedup != 0
	p.SilentSend = silent != 0
	p.LocalPathMaps = []model.TGPathMapping{}
	if mapsJSON != "" {
		_ = json.Unmarshal([]byte(mapsJSON), &p.LocalPathMaps)
	}
	tok, _ := d.Decrypt(tokEnc)
	return &TGProfileSecrets{
		Profile:  p,
		BotToken: tok,
	}, nil
}

// ---------- Telegram Push Jobs ----------

func (d *DB) CreateTGJob(j *model.TGJob) error {
	now := time.Now().UTC()
	if j.ID == "" {
		j.ID = "tgj_" + RandomHex(10)
	}
	if j.CreatedAt.IsZero() {
		j.CreatedAt = now
	}
	j.UpdatedAt = now
	if j.Status == "" {
		j.Status = model.TGStatusQueued
	}
	if j.LocalAction == "" {
		j.LocalAction = "keep"
	}
	idsJSON, _ := json.Marshal(j.SentMessageIDs)
	if len(idsJSON) == 0 || string(idsJSON) == "null" {
		idsJSON = []byte("[]")
	}

	_, err := d.SQL.Exec(`
		INSERT INTO tg_jobs (
			id, profile_id, chat_id, message_thread_id, source_type, source_ref_id,
			root_id, local_rel_path, source_name, file_size, file_fingerprint,
			caption, local_action, force_push, status, stage_message, progress,
			uploaded_bytes, total_bytes, total_parts, sent_parts, sent_message_ids_json,
			skip_reason, error_message, created_at, updated_at, completed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.ProfileID, j.ChatID, j.MessageThreadID, j.SourceType, j.SourceRefID,
		j.RootID, j.LocalRelPath, j.SourceName, j.FileSize, j.FileFingerprint,
		j.Caption, j.LocalAction, boolToInt(j.ForcePush), string(j.Status), j.StageMessage, j.Progress,
		j.UploadedBytes, j.TotalBytes, j.TotalParts, j.SentParts, string(idsJSON),
		j.SkipReason, j.ErrorMessage, j.CreatedAt, j.UpdatedAt, j.CompletedAt,
	)
	return err
}

func (d *DB) UpdateTGJob(j *model.TGJob) error {
	j.UpdatedAt = time.Now().UTC()
	idsJSON, _ := json.Marshal(j.SentMessageIDs)
	if len(idsJSON) == 0 || string(idsJSON) == "null" {
		idsJSON = []byte("[]")
	}
	_, err := d.SQL.Exec(`
		UPDATE tg_jobs SET
			chat_id=?, message_thread_id=?, file_size=?, file_fingerprint=?,
			status=?, stage_message=?, progress=?, uploaded_bytes=?, total_bytes=?,
			total_parts=?, sent_parts=?, sent_message_ids_json=?,
			skip_reason=?, error_message=?, updated_at=?, completed_at=?
		WHERE id=?`,
		j.ChatID, j.MessageThreadID, j.FileSize, j.FileFingerprint,
		string(j.Status), j.StageMessage, j.Progress, j.UploadedBytes, j.TotalBytes,
		j.TotalParts, j.SentParts, string(idsJSON),
		j.SkipReason, j.ErrorMessage, j.UpdatedAt, j.CompletedAt, j.ID,
	)
	return err
}

func (d *DB) GetTGJob(id string) (*model.TGJob, error) {
	row := d.SQL.QueryRow(`
		SELECT j.id, j.profile_id, COALESCE(p.name, ''), j.chat_id, j.message_thread_id,
			j.source_type, j.source_ref_id, j.root_id, j.local_rel_path, j.source_name,
			j.file_size, j.file_fingerprint, j.caption, j.local_action, j.force_push,
			j.status, j.stage_message, j.progress, j.uploaded_bytes, j.total_bytes,
			j.total_parts, j.sent_parts, j.sent_message_ids_json,
			j.skip_reason, j.error_message, j.created_at, j.updated_at, j.completed_at
		FROM tg_jobs j
		LEFT JOIN tg_profiles p ON p.id = j.profile_id
		WHERE j.id=?`, id)
	return scanTGJob(row)
}

func (d *DB) ListTGJobs(status string, limit int) ([]*model.TGJob, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	base := `
		SELECT j.id, j.profile_id, COALESCE(p.name, ''), j.chat_id, j.message_thread_id,
			j.source_type, j.source_ref_id, j.root_id, j.local_rel_path, j.source_name,
			j.file_size, j.file_fingerprint, j.caption, j.local_action, j.force_push,
			j.status, j.stage_message, j.progress, j.uploaded_bytes, j.total_bytes,
			j.total_parts, j.sent_parts, j.sent_message_ids_json,
			j.skip_reason, j.error_message, j.created_at, j.updated_at, j.completed_at
		FROM tg_jobs j
		LEFT JOIN tg_profiles p ON p.id = j.profile_id`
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

	out := make([]*model.TGJob, 0)
	for rows.Next() {
		j, err := scanTGJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (d *DB) DeleteTGJob(id string) error {
	_, err := d.SQL.Exec(`DELETE FROM tg_jobs WHERE id=?`, id)
	return err
}

func (d *DB) ClearFinishedTGJobs() (int64, error) {
	res, err := d.SQL.Exec(`DELETE FROM tg_jobs WHERE status IN (?, ?, ?)`,
		string(model.TGStatusCompleted), string(model.TGStatusSkipped), string(model.TGStatusCanceled))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (d *DB) RecoverInterruptedTGJobs() error {
	now := time.Now().UTC()
	_, err := d.SQL.Exec(`
		UPDATE tg_jobs SET status=?, stage_message='服务重启，已自动重新排队', updated_at=?
		WHERE status IN (?, ?, ?, ?)`,
		string(model.TGStatusQueued), now,
		string(model.TGStatusProbing), string(model.TGStatusTranscoding),
		string(model.TGStatusSplitting), string(model.TGStatusUploading),
	)
	return err
}

func (d *DB) FindTGPushHistory(profileID, chatID string, threadID int64, fingerprint string) (*TGPushRecord, error) {
	if fingerprint == "" {
		return nil, nil
	}
	var rec TGPushRecord
	var idsJSON string
	err := d.SQL.QueryRow(`
		SELECT file_name, file_size, message_ids_json, pushed_at
		FROM tg_push_history
		WHERE profile_id=? AND chat_id=? AND message_thread_id=? AND file_fingerprint=?
		ORDER BY pushed_at DESC LIMIT 1`,
		profileID, chatID, threadID, fingerprint,
	).Scan(&rec.FileName, &rec.FileSize, &idsJSON, &rec.PushedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if idsJSON != "" {
		_ = json.Unmarshal([]byte(idsJSON), &rec.MessageIDs)
	}
	return &rec, nil
}

func (d *DB) RecordTGPushHistory(profileID, chatID string, threadID int64, fingerprint, fileName string, fileSize int64, msgIDs []int64) error {
	if fingerprint == "" {
		return nil
	}
	idsJSON, _ := json.Marshal(msgIDs)
	if len(idsJSON) == 0 || string(idsJSON) == "null" {
		idsJSON = []byte("[]")
	}
	_, err := d.SQL.Exec(`
		INSERT INTO tg_push_history (
			profile_id, chat_id, message_thread_id, file_fingerprint, file_name, file_size, message_ids_json, pushed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		profileID, chatID, threadID, fingerprint, fileName, fileSize, string(idsJSON), time.Now().UTC(),
	)
	return err
}

func scanTGJob(r scannable) (*model.TGJob, error) {
	var j model.TGJob
	var status, idsJSON string
	var forcePush int
	var completedAt sql.NullTime
	err := r.Scan(
		&j.ID, &j.ProfileID, &j.ProfileName, &j.ChatID, &j.MessageThreadID,
		&j.SourceType, &j.SourceRefID, &j.RootID, &j.LocalRelPath, &j.SourceName,
		&j.FileSize, &j.FileFingerprint, &j.Caption, &j.LocalAction, &forcePush,
		&status, &j.StageMessage, &j.Progress, &j.UploadedBytes, &j.TotalBytes,
		&j.TotalParts, &j.SentParts, &idsJSON,
		&j.SkipReason, &j.ErrorMessage, &j.CreatedAt, &j.UpdatedAt, &completedAt,
	)
	if err != nil {
		return nil, err
	}
	j.ForcePush = forcePush != 0
	j.Status = model.TGJobStatus(status)
	if idsJSON != "" {
		_ = json.Unmarshal([]byte(idsJSON), &j.SentMessageIDs)
	}
	if completedAt.Valid {
		ct := completedAt.Time
		j.CompletedAt = &ct
	}
	return &j, nil
}
