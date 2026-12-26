package tg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dropdock/server/internal/config"
	"dropdock/server/internal/dl"
	"dropdock/server/internal/fsops"
	"dropdock/server/internal/model"
	"dropdock/server/internal/storage"
	"dropdock/server/internal/upload"
)

type BroadcastFunc func(evt model.WSEvent)

type Manager struct {
	cfg       *config.Config
	db        *storage.DB
	trash     *fsops.TrashService
	ffmpeg    *dl.FFmpeg
	broadcast BroadcastFunc

	mu             sync.Mutex
	running        map[string]context.CancelFunc
	profileBusy    map[string]bool // serialize sends per profile/group to prevent TG flood limits
	activeJobs     int
	transcodeSlots int
	wakeCh         chan struct{}
	stopCh         chan struct{}
}

func NewManager(
	cfg *config.Config,
	db *storage.DB,
	trash *fsops.TrashService,
	ffmpeg *dl.FFmpeg,
	broadcast BroadcastFunc,
) *Manager {
	m := &Manager{
		cfg:         cfg,
		db:          db,
		trash:       trash,
		ffmpeg:      ffmpeg,
		broadcast:   broadcast,
		running:     make(map[string]context.CancelFunc),
		profileBusy: make(map[string]bool),
		wakeCh:      make(chan struct{}, 32),
		stopCh:      make(chan struct{}),
	}
	_ = db.RecoverInterruptedTGJobs()
	go m.schedulerLoop()
	return m
}

func (m *Manager) Stop() {
	close(m.stopCh)
	m.mu.Lock()
	for _, cancel := range m.running {
		cancel()
	}
	m.mu.Unlock()
}

func (m *Manager) TestProfile(ctx context.Context, profileID string) (string, error) {
	sec, err := m.db.GetTGProfileSecrets(profileID)
	if err != nil {
		return "", fmt.Errorf("tg profile not found: %w", err)
	}
	if sec.BotToken == "" {
		return "", errors.New("bot_token is not configured")
	}
	cli := NewClient(sec.Profile.APIBase, sec.BotToken, sec.Profile.LocalPathEnabled, sec.Profile.LocalPathMaps)
	msg, err := cli.TestConnection(ctx, sec.Profile.ChatID)
	if err != nil {
		_ = m.db.UpdateTGProfileStatus(profileID, "error", err.Error())
		return "", err
	}
	_ = m.db.UpdateTGProfileStatus(profileID, "ok", "")
	return msg, nil
}

// EnqueueManual creates Telegram push jobs for selected files or directories (directories recursively expanded).
func (m *Manager) EnqueueManual(req model.CreateTGJobRequest) ([]*model.TGJob, error) {
	var sec *storage.TGProfileSecrets
	var err error
	if strings.TrimSpace(req.ProfileID) != "" {
		sec, err = m.db.GetTGProfileSecrets(req.ProfileID)
	} else {
		sec, err = m.db.GetDefaultTGProfileSecrets()
	}
	if err != nil {
		return nil, fmt.Errorf("telegram profile not found: %w", err)
	}
	if sec.BotToken == "" {
		return nil, errors.New("telegram profile is missing bot_token")
	}
	if strings.TrimSpace(sec.Profile.ChatID) == "" {
		return nil, errors.New("telegram profile is missing chat_id")
	}

	root, ok := m.cfg.RootByID(req.RootID)
	if !ok {
		return nil, fmt.Errorf("unknown storage root %q", req.RootID)
	}
	if len(req.Paths) == 0 {
		return nil, errors.New("paths must not be empty")
	}

	threadID := sec.Profile.MessageThreadID
	if req.MessageThreadID != nil {
		threadID = *req.MessageThreadID
	}
	localAction := strings.TrimSpace(req.LocalAction)
	if localAction == "" {
		localAction = sec.Profile.DefaultLocalAction
	}
	if localAction != "trash" && localAction != "delete" {
		localAction = "keep"
	}

	var created []*model.TGJob
	for _, rawP := range req.Paths {
		abs, cleanRel, err := fsops.ResolveInRoot(root.Path, rawP)
		if err != nil || cleanRel == "" {
			return created, fmt.Errorf("invalid path %q", rawP)
		}
		fi, err := os.Stat(abs)
		if err != nil {
			return created, fmt.Errorf("stat %q: %w", cleanRel, err)
		}
		if !fi.IsDir() {
			j, err := m.createJob(sec.Profile, threadID, "manual", "", root.ID, cleanRel, filepath.Base(abs), fi.Size(), req.Caption, localAction, req.ForcePush)
			if err != nil {
				return created, err
			}
			created = append(created, j)
			continue
		}

		walkErr := filepath.WalkDir(abs, func(p string, d fs.DirEntry, wErr error) error {
			if wErr != nil {
				return wErr
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") && p != abs {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			relFromRoot, rErr := filepath.Rel(root.Path, p)
			if rErr != nil {
				return rErr
			}
			info, iErr := d.Info()
			if iErr != nil {
				return iErr
			}
			j, err := m.createJob(sec.Profile, threadID, "manual", "", root.ID, filepath.ToSlash(relFromRoot), d.Name(), info.Size(), req.Caption, localAction, req.ForcePush)
			if err != nil {
				return err
			}
			created = append(created, j)
			return nil
		})
		if walkErr != nil {
			return created, walkErr
		}
	}

	if len(created) == 0 {
		return nil, errors.New("no files found to push")
	}
	m.signalScheduler()
	return created, nil
}

// EnqueueFromUpload triggers Telegram auto-push after a chunked upload completes.
func (m *Manager) EnqueueFromUpload(res *upload.CompleteResult) {
	if res == nil || res.Skipped || res.FinalPath == "" {
		return
	}
	settings, err := m.db.GetDownloadSettings()
	if err != nil {
		return
	}
	mode := strings.TrimSpace(res.AutoTGMode)
	if mode == "disabled" {
		return
	}
	if mode != "enabled" && !settings.AutoTGUpload {
		return
	}
	profID := strings.TrimSpace(res.TGProfileID)
	if profID == "" {
		profID = settings.AutoTGUploadProf
	}
	var sec *storage.TGProfileSecrets
	if profID != "" {
		sec, err = m.db.GetTGProfileSecrets(profID)
	} else {
		sec, err = m.db.GetDefaultTGProfileSecrets()
	}
	if err != nil || !sec.Profile.Enabled || sec.BotToken == "" {
		return
	}

	action := settings.AutoTGUploadAction
	if action == "" {
		action = sec.Profile.DefaultLocalAction
	}
	// Safety: if OpenList auto-transfer is ALSO active for uploads, keep the local file so both pipelines succeed.
	if settings.AutoCloudUpload && res.AutoCloudMode != "disabled" {
		action = "keep"
	}

	if _, err := m.createJob(sec.Profile, sec.Profile.MessageThreadID, "auto_upload", res.UploadID, res.RootID, res.FinalPath, res.Filename, res.Size, "", action, false); err != nil {
		log.Printf("[tg] auto-push upload %s enqueue failed: %v", res.UploadID, err)
		return
	}
	m.signalScheduler()
}

// EnqueueFromDownload triggers Telegram auto-push after an offline download completes.
func (m *Manager) EnqueueFromDownload(task *model.Task) {
	if task == nil || task.Status != model.StatusCompleted || task.RelativePath == "" {
		return
	}
	settings, err := m.db.GetDownloadSettings()
	if err != nil {
		return
	}
	mode := strings.TrimSpace(task.AutoTGMode)
	if mode == "disabled" {
		return
	}
	if mode != "enabled" && !settings.AutoTGDownload {
		return
	}
	profID := strings.TrimSpace(task.TGProfileID)
	if profID == "" {
		profID = settings.AutoTGDownloadProf
	}
	var sec *storage.TGProfileSecrets
	if profID != "" {
		sec, err = m.db.GetTGProfileSecrets(profID)
	} else {
		sec, err = m.db.GetDefaultTGProfileSecrets()
	}
	if err != nil || !sec.Profile.Enabled || sec.BotToken == "" {
		return
	}

	action := settings.AutoTGDownloadAction
	if action == "" {
		action = sec.Profile.DefaultLocalAction
	}
	// Safety: if OpenList auto-transfer is ALSO active for this download, keep local file.
	if (settings.AutoCloudDownload && task.AutoCloudMode != "disabled") || task.AutoCloudMode == "enabled" {
		action = "keep"
	}

	if _, err := m.createJob(sec.Profile, sec.Profile.MessageThreadID, "auto_download", task.ID, task.RootID, task.RelativePath, task.Filename, task.TotalSize, "", action, false); err != nil {
		log.Printf("[tg] auto-push download %s enqueue failed: %v", task.ID, err)
		return
	}
	m.signalScheduler()
}

func (m *Manager) createJob(
	prof model.TGProfile,
	threadID int64,
	sourceType, sourceRefID, rootID, relPath, sourceName string,
	fileSize int64,
	caption, localAction string,
	forcePush bool,
) (*model.TGJob, error) {
	j := &model.TGJob{
		ID:              "tgj_" + storage.RandomHex(10),
		ProfileID:       prof.ID,
		ProfileName:     prof.Name,
		ChatID:          prof.ChatID,
		MessageThreadID: threadID,
		SourceType:      sourceType,
		SourceRefID:     sourceRefID,
		RootID:          rootID,
		LocalRelPath:    relPath,
		SourceName:      sourceName,
		FileSize:        fileSize,
		Caption:         caption,
		LocalAction:     localAction,
		ForcePush:       forcePush,
		Status:          model.TGStatusQueued,
		StageMessage:    "排队等待推送",
		TotalBytes:      fileSize,
	}
	if err := m.db.CreateTGJob(j); err != nil {
		return nil, err
	}
	m.emitWS("tg.job.created", j)
	return j, nil
}

func (m *Manager) RetryJob(id string) (*model.TGJob, error) {
	j, err := m.db.GetTGJob(id)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if cancel, ok := m.running[id]; ok {
		cancel()
	}
	m.mu.Unlock()

	j.Status = model.TGStatusQueued
	j.StageMessage = "已重新排队"
	j.ErrorMessage = ""
	j.SkipReason = ""
	j.Progress = 0
	j.UploadedBytes = 0
	j.SentParts = 0
	j.CompletedAt = nil
	if err := m.db.UpdateTGJob(j); err != nil {
		return nil, err
	}
	m.emitWS("tg.job.updated", j)
	m.signalScheduler()
	return j, nil
}

func (m *Manager) CancelJob(id string) error {
	j, err := m.db.GetTGJob(id)
	if err != nil {
		return err
	}
	m.mu.Lock()
	if cancel, ok := m.running[id]; ok {
		cancel()
	}
	m.mu.Unlock()

	if j.Status != model.TGStatusCompleted && j.Status != model.TGStatusSkipped {
		j.Status = model.TGStatusCanceled
		j.StageMessage = "已取消"
		j.SpeedBps = 0
		_ = m.db.UpdateTGJob(j)
		m.emitWS("tg.job.updated", j)
	}
	return nil
}

func (m *Manager) DeleteJob(id string) error {
	_ = m.CancelJob(id)
	if err := m.db.DeleteTGJob(id); err != nil {
		return err
	}
	m.emitWS("tg.job.deleted", map[string]string{"id": id})
	return nil
}

func (m *Manager) signalScheduler() {
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

func (m *Manager) schedulerLoop() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		m.dispatchQueued()
		select {
		case <-m.stopCh:
			return
		case <-m.wakeCh:
		case <-ticker.C:
		}
	}
}

func (m *Manager) dispatchQueued() {
	jobs, err := m.db.ListTGJobs(string(model.TGStatusQueued), 50)
	if err != nil || len(jobs) == 0 {
		return
	}
	// Process FIFO (ListTGJobs returns DESC).
	for i := len(jobs) - 1; i >= 0; i-- {
		j := jobs[i]
		m.mu.Lock()
		if _, already := m.running[j.ID]; already {
			m.mu.Unlock()
			continue
		}
		if m.profileBusy[j.ProfileID] {
			m.mu.Unlock()
			continue
		}
		if m.activeJobs >= 3 {
			m.mu.Unlock()
			break
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.running[j.ID] = cancel
		m.profileBusy[j.ProfileID] = true
		m.activeJobs++
		m.mu.Unlock()

		go m.runJob(ctx, j)
	}
}

func (m *Manager) acquireTranscodeSlot(ctx context.Context) error {
	for {
		settings, _ := m.db.GetDownloadSettings()
		limit := settings.TGMaxTranscode
		if limit < 1 {
			limit = 1
		}
		m.mu.Lock()
		if m.transcodeSlots < limit {
			m.transcodeSlots++
			m.mu.Unlock()
			return nil
		}
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (m *Manager) releaseTranscodeSlot() {
	m.mu.Lock()
	if m.transcodeSlots > 0 {
		m.transcodeSlots--
	}
	m.mu.Unlock()
}

func (m *Manager) runJob(ctx context.Context, j *model.TGJob) {
	workDir := filepath.Join(m.cfg.TempDir, "tg_work", j.ID)
	defer func() {
		_ = os.RemoveAll(workDir)
		m.mu.Lock()
		delete(m.running, j.ID)
		delete(m.profileBusy, j.ProfileID)
		m.activeJobs--
		m.mu.Unlock()
		m.signalScheduler()
	}()

	update := func(status model.TGJobStatus, stage string, progress float64) {
		j.Status = status
		j.StageMessage = stage
		if progress >= 0 {
			j.Progress = progress
		}
		_ = m.db.UpdateTGJob(j)
		m.emitWS("tg.job.updated", j)
	}

	fail := func(err error) {
		if ctx.Err() != nil {
			j.Status = model.TGStatusCanceled
			j.StageMessage = "已取消"
			j.SpeedBps = 0
			_ = m.db.UpdateTGJob(j)
			m.emitWS("tg.job.updated", j)
			return
		}
		j.Status = model.TGStatusFailed
		j.StageMessage = "推送失败"
		j.ErrorMessage = err.Error()
		j.SpeedBps = 0
		_ = m.db.UpdateTGJob(j)
		m.emitWS("tg.job.failed", j)
	}

	sec, err := m.db.GetTGProfileSecrets(j.ProfileID)
	if err != nil {
		fail(fmt.Errorf("load telegram profile: %w", err))
		return
	}
	if sec.BotToken == "" {
		fail(errors.New("bot_token is empty"))
		return
	}
	prof := sec.Profile
	if j.ChatID == "" {
		j.ChatID = prof.ChatID
	}

	root, ok := m.cfg.RootByID(j.RootID)
	if !ok {
		fail(fmt.Errorf("storage root %q not found", j.RootID))
		return
	}
	srcAbs, _, err := fsops.ResolveInRoot(root.Path, j.LocalRelPath)
	if err != nil {
		fail(err)
		return
	}
	fi, err := os.Stat(srcAbs)
	if err != nil {
		fail(fmt.Errorf("source file missing: %w", err))
		return
	}
	j.FileSize = fi.Size()
	j.TotalBytes = fi.Size()

	update(model.TGStatusProbing, "计算文件指纹与检查去重…", 2)
	fp, err := FastFileFingerprint(srcAbs)
	if err == nil {
		j.FileFingerprint = fp
	}

	if prof.DedupEnabled && !j.ForcePush && fp != "" {
		if rec, err := m.db.FindTGPushHistory(prof.ID, j.ChatID, j.MessageThreadID, fp); err == nil && rec != nil {
			now := time.Now().UTC()
			j.Status = model.TGStatusSkipped
			j.Progress = 100
			j.StageMessage = "同群已推送过相同文件，已跳过"
			j.SkipReason = fmt.Sprintf("已在 %s 推送过相同文件「%s」", rec.PushedAt.Local().Format("2006-01-02 15:04"), rec.FileName)
			j.SentMessageIDs = rec.MessageIDs
			j.CompletedAt = &now
			_ = m.db.UpdateTGJob(j)
			m.emitWS("tg.job.completed", j)
			return
		}
	}

	if err := os.MkdirAll(workDir, 0o755); err != nil {
		fail(fmt.Errorf("create tg work dir: %w", err))
		return
	}

	maxMB := prof.MaxSegmentMB
	if maxMB <= 0 {
		if storage.IsOfficialTGBotAPI(prof.APIBase) {
			maxMB = 45
		} else {
			maxMB = 1800
		}
	}
	if storage.IsOfficialTGBotAPI(prof.APIBase) && maxMB > 48 {
		maxMB = 48
	}
	maxPartBytes := int64(maxMB) * 1024 * 1024

	cli := NewClient(prof.APIBase, sec.BotToken, prof.LocalPathEnabled, prof.LocalPathMaps)
	ffmpegBin := m.ffmpeg.BinPath()
	ffprobeBin := m.ffmpeg.ProbePath()

	kind := ClassifyFile(srcAbs)
	var sentIDs []int64

	onRateLimit := func(waitSec int) {
		j.StageMessage = fmt.Sprintf("触发 Telegram 限流，等待 %d 秒后自动重试…", waitSec)
		j.SpeedBps = 0
		_ = m.db.UpdateTGJob(j)
		m.emitWS("tg.job.updated", j)
	}

	var lastProgressEmit time.Time
	makePartProgress := func(partIdx, totalParts int) ProgressCallback {
		return func(sent, total, speed int64) {
			partFrac := 0.0
			if total > 0 {
				partFrac = float64(sent) / float64(total)
			}
			// Uploading occupies progress 25..98%
			overall := 25.0 + ((float64(partIdx)+partFrac)/float64(maxInt(totalParts, 1)))*73.0
			j.UploadedBytes = sent
			j.TotalBytes = total
			j.SpeedBps = speed
			j.Progress = math.Min(overall, 98.0)
			if time.Since(lastProgressEmit) >= 600*time.Millisecond {
				lastProgressEmit = time.Now()
				m.emitWS("tg.job.updated", j)
			}
		}
	}

	switch kind {
	case MediaKindVideo:
		sentIDs, err = m.pushVideo(ctx, cli, prof, j, srcAbs, workDir, ffmpegBin, ffprobeBin, maxPartBytes, update, makePartProgress, onRateLimit)
	case MediaKindImage:
		sentIDs, err = m.pushImage(ctx, cli, prof, j, srcAbs, workDir, ffmpegBin, maxPartBytes, update, makePartProgress, onRateLimit)
	case MediaKindAudio:
		sentIDs, err = m.pushAudio(ctx, cli, prof, j, srcAbs, workDir, ffmpegBin, ffprobeBin, maxPartBytes, update, makePartProgress, onRateLimit)
	default:
		sentIDs, err = m.pushDocument(ctx, cli, prof, j, srcAbs, workDir, maxPartBytes, update, makePartProgress, onRateLimit)
	}

	if err != nil {
		fail(err)
		return
	}

	// Record push history for future dedup.
	if fp != "" {
		_ = m.db.RecordTGPushHistory(prof.ID, j.ChatID, j.MessageThreadID, fp, j.SourceName, j.FileSize, sentIDs)
	}

	// Execute post-push local cleanup ONLY AFTER all parts are confirmed delivered!
	if j.LocalAction == "trash" || j.LocalAction == "delete" {
		perm := j.LocalAction == "delete"
		if cleanErr := m.trash.DeletePath(root, j.LocalRelPath, perm); cleanErr != nil && !os.IsNotExist(cleanErr) {
			log.Printf("[tg] post-push local cleanup (%s) failed for %s: %v", j.LocalAction, j.LocalRelPath, cleanErr)
		}
	}

	now := time.Now().UTC()
	j.Status = model.TGStatusCompleted
	j.Progress = 100
	j.SpeedBps = 0
	j.SentMessageIDs = sentIDs
	if j.StageMessage == "" || strings.HasPrefix(j.StageMessage, "正在") || strings.HasPrefix(j.StageMessage, "准备") {
		j.StageMessage = fmt.Sprintf("推送完成（共 %d 条消息）", len(sentIDs))
	}
	j.CompletedAt = &now
	_ = m.db.UpdateTGJob(j)
	m.emitWS("tg.job.completed", j)
}

func (m *Manager) pushVideo(
	ctx context.Context,
	cli *Client,
	prof model.TGProfile,
	j *model.TGJob,
	srcAbs, workDir, ffmpegBin, ffprobeBin string,
	maxPartBytes int64,
	update func(model.TGJobStatus, string, float64),
	makePartProgress func(int, int) ProgressCallback,
	onRateLimit RateLimitCallback,
) ([]int64, error) {
	update(model.TGStatusProbing, "正在使用 ffprobe 探测视频编码与时长…", 5)
	info, probeErr := ProbeMedia(ctx, ffprobeBin, srcAbs)

	ext := strings.ToLower(filepath.Ext(srcAbs))
	action := VideoActionDirect
	if probeErr == nil {
		action = DecideVideoAction(info, ext, prof.TranscodeMode)
	} else if ext != ".mp4" && prof.TranscodeMode != "none" {
		if prof.TranscodeMode == "remux_only" {
			action = VideoActionSendAsDoc
		} else {
			action = VideoActionTranscode
		}
	}

	if action == VideoActionSendAsDoc {
		return m.pushDocument(ctx, cli, prof, j, srcAbs, workDir, maxPartBytes, update, makePartProgress, onRateLimit)
	}

	readyPath := srcAbs
	if action == VideoActionRemux || action == VideoActionTranscode {
		if ffmpegBin == "" {
			return nil, errors.New("ffmpeg not installed on server: cannot remux/transcode video")
		}
		if action == VideoActionTranscode {
			update(model.TGStatusTranscoding, "等待转码并发槽位…", 8)
			if err := m.acquireTranscodeSlot(ctx); err != nil {
				return nil, err
			}
			defer m.releaseTranscodeSlot()
			update(model.TGStatusTranscoding, fmt.Sprintf("正在转码为 TG 兼容 H.264 8-bit (%s/%s → h264 yuv420p)…", info.VideoCodec, info.PixFmt), 12)
		} else {
			update(model.TGStatusTranscoding, "正在无损重封装为 MP4 (faststart)…", 12)
		}
		converted := filepath.Join(workDir, "converted.mp4")
		if err := ConvertVideo(ctx, ffmpegBin, srcAbs, converted, action, info.AudioCodec); err != nil {
			return nil, err
		}
		readyPath = converted
	}

	// Split safely if output exceeds maxPartBytes (including VBR post-split size check).
	partFiles, err := SplitVideoSafe(ctx, ffmpegBin, ffprobeBin, readyPath, workDir, maxPartBytes, func(msg string) {
		update(model.TGStatusSplitting, msg, 18)
	})
	if err != nil {
		return nil, err
	}

	j.TotalParts = len(partFiles)
	j.SentParts = 0

	baseStem := strings.TrimSuffix(j.SourceName, filepath.Ext(j.SourceName))
	var sentIDs []int64

	for idx, segPath := range partFiles {
		update(model.TGStatusUploading, fmt.Sprintf("准备第 %d/%d 段元数据与封面图…", idx+1, len(partFiles)), 22)

		segInfo, pErr := ProbeMedia(ctx, ffprobeBin, segPath)
		durSec := 0
		w, h := 0, 0
		if pErr == nil {
			if segInfo.DurationSec > 0 {
				durSec = int(math.Round(segInfo.DurationSec))
				if durSec < 1 {
					durSec = 1
				}
			}
			w = segInfo.Width
			h = segInfo.Height
		}

		thumbOut := filepath.Join(workDir, fmt.Sprintf("thumb_%03d.jpg", idx+1))
		thumbPath := ""
		if ffmpegBin != "" {
			if tp, tErr := ExtractVideoThumbnail(ctx, ffmpegBin, segPath, segInfo.DurationSec, thumbOut); tErr == nil {
				thumbPath = tp
			} else {
				log.Printf("[tg] thumbnail extract warning for %s: %v", j.ID, tErr)
			}
		}

		displayName := baseStem + ".mp4"
		if len(partFiles) > 1 {
			displayName = fmt.Sprintf("%s_part%d.mp4", baseStem, idx+1)
		}
		caption := RenderCaption(j.Caption, prof.CaptionTemplate, j.SourceName, j.LocalRelPath, j.FileSize, idx+1, len(partFiles))

		update(model.TGStatusUploading, fmt.Sprintf("正在推送视频 %d/%d…", idx+1, len(partFiles)), -1)
		msg, err := cli.SendVideo(ctx, SendVideoOptions{
			ChatID:          j.ChatID,
			MessageThreadID: j.MessageThreadID,
			VideoPath:       segPath,
			DisplayFilename: displayName,
			ThumbPath:       thumbPath,
			Duration:        durSec,
			Width:           w,
			Height:          h,
			Caption:         caption,
			Silent:          prof.SilentSend,
		}, makePartProgress(idx, len(partFiles)), onRateLimit)
		if err != nil {
			return sentIDs, fmt.Errorf("send video part %d/%d: %w", idx+1, len(partFiles), err)
		}
		sentIDs = append(sentIDs, msg.MessageID)
		j.SentParts = idx + 1
		if idx == len(partFiles)-1 && msg.Video != nil {
			thumbNote := "无封面"
			if msg.Video.Thumb != nil {
				thumbNote = "含封面"
			}
			j.StageMessage = fmt.Sprintf("推送完成（共 %d 段 · %ds %dx%d %s）", len(partFiles), msg.Video.Duration, msg.Video.Width, msg.Video.Height, thumbNote)
		}
		_ = m.db.UpdateTGJob(j)
		m.emitWS("tg.job.updated", j)
	}
	return sentIDs, nil
}

func (m *Manager) pushImage(
	ctx context.Context,
	cli *Client,
	prof model.TGProfile,
	j *model.TGJob,
	srcAbs, workDir, ffmpegBin string,
	maxPartBytes int64,
	update func(model.TGJobStatus, string, float64),
	makePartProgress func(int, int) ProgressCallback,
	onRateLimit RateLimitCallback,
) ([]int64, error) {
	update(model.TGStatusProbing, "检查图片尺寸与预览压缩…", 10)
	prep, err := PrepareImage(ctx, ffmpegBin, srcAbs, workDir, prof.ImageDualSend)
	if err != nil {
		return nil, err
	}
	if prep.SendOnlyDoc {
		return m.pushDocument(ctx, cli, prof, j, srcAbs, workDir, maxPartBytes, update, makePartProgress, onRateLimit)
	}

	totalParts := 1
	if prep.OriginalDocPath != "" {
		totalParts = 2
	}
	j.TotalParts = totalParts
	j.SentParts = 0
	var sentIDs []int64

	caption := RenderCaption(j.Caption, prof.CaptionTemplate, j.SourceName, j.LocalRelPath, j.FileSize, 1, 1)
	update(model.TGStatusUploading, "正在发送图片预览…", 30)
	msg, err := cli.SendPhoto(ctx, SendPhotoOptions{
		ChatID:          j.ChatID,
		MessageThreadID: j.MessageThreadID,
		PhotoPath:       prep.PhotoPath,
		Caption:         caption,
		Silent:          prof.SilentSend,
	}, makePartProgress(0, totalParts), onRateLimit)
	if err != nil {
		return nil, fmt.Errorf("send photo: %w", err)
	}
	sentIDs = append(sentIDs, msg.MessageID)
	j.SentParts = 1
	_ = m.db.UpdateTGJob(j)

	if prep.OriginalDocPath != "" {
		if fi, sErr := os.Stat(prep.OriginalDocPath); sErr == nil && fi.Size() <= maxPartBytes {
			update(model.TGStatusUploading, "正在发送无损原图文档…", 65)
			docMsg, docErr := cli.SendDocument(ctx, SendDocumentOptions{
				ChatID:          j.ChatID,
				MessageThreadID: j.MessageThreadID,
				FilePath:        prep.OriginalDocPath,
				DisplayFilename: j.SourceName,
				Caption:         caption + " (原图)",
				Silent:          prof.SilentSend,
			}, makePartProgress(1, totalParts), onRateLimit)
			if docErr != nil {
				return sentIDs, fmt.Errorf("send original image document: %w", docErr)
			}
			sentIDs = append(sentIDs, docMsg.MessageID)
			j.SentParts = 2
		}
	}
	return sentIDs, nil
}

func (m *Manager) pushAudio(
	ctx context.Context,
	cli *Client,
	prof model.TGProfile,
	j *model.TGJob,
	srcAbs, workDir, ffmpegBin, ffprobeBin string,
	maxPartBytes int64,
	update func(model.TGJobStatus, string, float64),
	makePartProgress func(int, int) ProgressCallback,
	onRateLimit RateLimitCallback,
) ([]int64, error) {
	if j.FileSize > maxPartBytes {
		return m.pushDocument(ctx, cli, prof, j, srcAbs, workDir, maxPartBytes, update, makePartProgress, onRateLimit)
	}
	update(model.TGStatusProbing, "读取音频元数据与封面…", 10)
	info, _ := ProbeMedia(ctx, ffprobeBin, srcAbs)
	durSec := int(math.Round(info.DurationSec))
	thumbPath := ""
	if info.HasAttachedCover && ffmpegBin != "" {
		thumbPath = ExtractAudioThumbnail(ctx, ffmpegBin, srcAbs, filepath.Join(workDir, "audio_cover.jpg"))
	}
	j.TotalParts = 1
	j.SentParts = 0
	caption := RenderCaption(j.Caption, prof.CaptionTemplate, j.SourceName, j.LocalRelPath, j.FileSize, 1, 1)
	update(model.TGStatusUploading, "正在推送音频…", 30)
	msg, err := cli.SendAudio(ctx, SendAudioOptions{
		ChatID:          j.ChatID,
		MessageThreadID: j.MessageThreadID,
		AudioPath:       srcAbs,
		DisplayFilename: j.SourceName,
		ThumbPath:       thumbPath,
		Duration:        durSec,
		Title:           info.Title,
		Performer:       info.Performer,
		Caption:         caption,
		Silent:          prof.SilentSend,
	}, makePartProgress(0, 1), onRateLimit)
	if err != nil {
		return nil, fmt.Errorf("send audio: %w", err)
	}
	j.SentParts = 1
	return []int64{msg.MessageID}, nil
}

func (m *Manager) pushDocument(
	ctx context.Context,
	cli *Client,
	prof model.TGProfile,
	j *model.TGJob,
	srcAbs, workDir string,
	maxPartBytes int64,
	update func(model.TGJobStatus, string, float64),
	makePartProgress func(int, int) ProgressCallback,
	onRateLimit RateLimitCallback,
) ([]int64, error) {
	filesToSend := []string{srcAbs}
	displayNames := []string{j.SourceName}

	if j.FileSize > maxPartBytes {
		update(model.TGStatusSplitting, "文件超过单段上限，正在创建分卷 ZIP…", 15)
		parts, err := CreateSplitZipParts(srcAbs, workDir, j.SourceName, maxPartBytes)
		if err != nil {
			return nil, fmt.Errorf("create split zip: %w", err)
		}
		filesToSend = parts
		displayNames = make([]string, len(parts))
		for i, p := range parts {
			displayNames[i] = filepath.Base(p)
		}
	}

	j.TotalParts = len(filesToSend)
	j.SentParts = 0
	var sentIDs []int64

	for idx, fp := range filesToSend {
		caption := RenderCaption(j.Caption, prof.CaptionTemplate, j.SourceName, j.LocalRelPath, j.FileSize, idx+1, len(filesToSend))
		update(model.TGStatusUploading, fmt.Sprintf("正在发送文档 %d/%d…", idx+1, len(filesToSend)), -1)
		msg, err := cli.SendDocument(ctx, SendDocumentOptions{
			ChatID:          j.ChatID,
			MessageThreadID: j.MessageThreadID,
			FilePath:        fp,
			DisplayFilename: displayNames[idx],
			Caption:         caption,
			Silent:          prof.SilentSend,
		}, makePartProgress(idx, len(filesToSend)), onRateLimit)
		if err != nil {
			return sentIDs, fmt.Errorf("send document part %d/%d: %w", idx+1, len(filesToSend), err)
		}
		sentIDs = append(sentIDs, msg.MessageID)
		j.SentParts = idx + 1
		if idx == len(partFiles)-1 && msg.Video != nil {
			thumbNote := "无封面"
			if msg.Video.Thumb != nil {
				thumbNote = "含封面"
			}
			j.StageMessage = fmt.Sprintf("推送完成（共 %d 段 · %ds %dx%d %s）", len(partFiles), msg.Video.Duration, msg.Video.Width, msg.Video.Height, thumbNote)
		}
		_ = m.db.UpdateTGJob(j)
		m.emitWS("tg.job.updated", j)
	}
	return sentIDs, nil
}

// FastFileFingerprint computes a <5ms deterministic fingerprint (size + first 64KB + last 64KB sha256).
func FastFileFingerprint(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := fi.Size()
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "sz:%d:", size)

	const sampleSize = 64 * 1024
	if size <= sampleSize*2 {
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
	} else {
		buf := make([]byte, sampleSize)
		n, err := io.ReadFull(f, buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return "", err
		}
		_, _ = h.Write(buf[:n])
		if _, err := f.Seek(size-sampleSize, io.SeekStart); err != nil {
			return "", err
		}
		n2, err := io.ReadFull(f, buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return "", err
		}
		_, _ = h.Write(buf[:n2])
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// RenderCaption formats the message caption using override or profile template.
func RenderCaption(override, tmpl, name, relPath string, size int64, partIdx, totalParts int) string {
	base := strings.TrimSpace(override)
	if base == "" {
		base = strings.TrimSpace(tmpl)
	}
	if base == "" {
		base = "{name}"
	}
	partStr := ""
	if totalParts > 1 {
		partStr = fmt.Sprintf("(%d/%d)", partIdx, totalParts)
	}
	rep := strings.NewReplacer(
		"{name}", name,
		"{stem}", strings.TrimSuffix(name, path.Ext(name)),
		"{rel_path}", relPath,
		"{size}", formatHumanBytes(size),
		"{part}", partStr,
	)
	out := strings.TrimSpace(rep.Replace(base))
	if totalParts > 1 && !strings.Contains(base, "{part}") {
		out = fmt.Sprintf("%s [%d/%d]", out, partIdx, totalParts)
	}
	return truncateCaption(out, 1024)
}

func formatHumanBytes(b int64) string {
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(b)
	for _, u := range units {
		v /= 1024.0
		if v < 1024.0 {
			return fmt.Sprintf("%.2f %s", v, u)
		}
	}
	return fmt.Sprintf("%.2f PB", v/1024.0)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (m *Manager) emitWS(evtType string, payload any) {
	if m.broadcast != nil {
		m.broadcast(model.WSEvent{Type: evtType, Payload: payload})
	}
}
