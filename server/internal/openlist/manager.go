package openlist

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dropdock/server/internal/config"
	"dropdock/server/internal/fsops"
	"dropdock/server/internal/model"
	"dropdock/server/internal/notify"
	"dropdock/server/internal/storage"
	"dropdock/server/internal/upload"
)

type BroadcastFunc func(evt model.WSEvent)

type Manager struct {
	cfg       *config.Config
	db        *storage.DB
	trash     *fsops.TrashService
	notifier  *notify.Notifier
	broadcast BroadcastFunc

	clientMu sync.Mutex
	clients  map[string]*cachedClient // profileID -> cached Client with token cache

	mu      sync.Mutex
	running map[string]context.CancelFunc
	active  int
	wakeCh  chan struct{}
	stopCh  chan struct{}
}

type cachedClient struct {
	updatedAt time.Time
	client    *Client
}

func NewManager(
	cfg *config.Config,
	db *storage.DB,
	trash *fsops.TrashService,
	notifier *notify.Notifier,
	broadcast BroadcastFunc,
) *Manager {
	m := &Manager{
		cfg:       cfg,
		db:        db,
		trash:     trash,
		notifier:  notifier,
		broadcast: broadcast,
		clients:   make(map[string]*cachedClient),
		running:   make(map[string]context.CancelFunc),
		wakeCh:    make(chan struct{}, 32),
		stopCh:    make(chan struct{}),
	}

	_ = db.RecoverInterruptedOpenListJobs()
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

func (m *Manager) InvalidateProfileClient(profileID string) {
	m.clientMu.Lock()
	delete(m.clients, profileID)
	m.clientMu.Unlock()
}

func (m *Manager) getClient(profileID string) (*Client, *model.OpenListProfile, error) {
	sec, err := m.db.GetOpenListProfileSecrets(profileID)
	if err != nil {
		return nil, nil, fmt.Errorf("openlist profile %q not found: %w", profileID, err)
	}

	m.clientMu.Lock()
	defer m.clientMu.Unlock()

	if cc, ok := m.clients[profileID]; ok && cc.updatedAt.Equal(sec.Profile.UpdatedAt) {
		return cc.client, &sec.Profile, nil
	}

	profName := sec.Profile.Name
	profID := sec.Profile.ID
	authProvider := NewAuthProvider(AuthConfig{
		BaseURL:      sec.Profile.BaseURL,
		AuthMode:     sec.Profile.AuthMode,
		Username:     sec.Profile.Username,
		Password:     sec.Password,
		StaticToken:  sec.StaticToken,
		UseHashLogin: sec.Profile.UseHashLogin,
	}, func(authErr error) {
		_ = m.db.UpdateOpenListProfileStatus(profID, "auth_error", authErr.Error())
		if m.notifier != nil {
			if st, sErr := m.db.GetDownloadSettings(); sErr == nil {
				go m.notifier.NotifyOpenListAuthError(context.Background(), st, profName, authErr)
			}
		}
	})

	cli := NewClient(authProvider)
	m.clients[profileID] = &cachedClient{
		updatedAt: sec.Profile.UpdatedAt,
		client:    cli,
	}
	return cli, &sec.Profile, nil
}

// TestProfile tests connectivity + authentication for a saved OpenList profile.
func (m *Manager) TestProfile(ctx context.Context, profileID string) (string, error) {
	m.InvalidateProfileClient(profileID)
	cli, _, err := m.getClient(profileID)
	if err != nil {
		return "", err
	}
	msg, err := cli.TestConnection(ctx)
	if err != nil {
		status := "error"
		if strings.Contains(strings.ToLower(err.Error()), "token") || strings.Contains(strings.ToLower(err.Error()), "login") || strings.Contains(strings.ToLower(err.Error()), "401") {
			status = "auth_error"
		}
		_ = m.db.UpdateOpenListProfileStatus(profileID, status, err.Error())
		return "", err
	}
	_ = m.db.UpdateOpenListProfileStatus(profileID, "ok", "")
	return msg, nil
}

// BrowseRemote proxies POST /api/fs/list so users can browse cloud folders directly inside DropDock UI.
func (m *Manager) BrowseRemote(ctx context.Context, profileID, remotePath string, refresh bool) ([]model.OpenListRemoteEntry, error) {
	cli, _, err := m.getClient(profileID)
	if err != nil {
		return nil, err
	}
	return cli.ListDir(ctx, remotePath, refresh)
}

// EnqueueManual creates transfer jobs for one or more local files/folders selected in the file manager.
// Directories are recursively expanded into individual file jobs preserving their folder hierarchy!
func (m *Manager) EnqueueManual(req model.CreateOpenListJobRequest) ([]*model.OpenListJob, error) {
	if strings.TrimSpace(req.ProfileID) == "" {
		return nil, errors.New("profile_id is required")
	}
	sec, err := m.db.GetOpenListProfileSecrets(req.ProfileID)
	if err != nil {
		return nil, fmt.Errorf("openlist profile not found: %w", err)
	}
	root, ok := m.cfg.RootByID(req.RootID)
	if !ok {
		return nil, fmt.Errorf("unknown storage root %q", req.RootID)
	}
	if len(req.Paths) == 0 {
		return nil, errors.New("paths must not be empty")
	}

	baseRemoteDir := strings.TrimSpace(req.RemoteDir)
	if baseRemoteDir == "" {
		baseRemoteDir = sec.Profile.DefaultTargetDir
	}
	baseRemoteDir = NormalizeRemotePath(baseRemoteDir)

	mode := pickNonEmpty(req.TransferMode, sec.Profile.DefaultTransferMode, "auto")
	conflict := pickNonEmpty(req.ConflictPolicy, sec.Profile.DefaultConflictPolicy, "skip")
	localAction := pickNonEmpty(req.LocalAction, sec.Profile.DefaultLocalAction, "keep")

	var created []*model.OpenListJob
	for _, rawP := range req.Paths {
		abs, cleanRel, err := fsops.ResolveInRoot(root.Path, rawP)
		if err != nil || cleanRel == "" {
			return created, fmt.Errorf("invalid path %q: %w", rawP, err)
		}
		fi, err := os.Stat(abs)
		if err != nil {
			return created, fmt.Errorf("stat %q: %w", cleanRel, err)
		}
		if !fi.IsDir() {
			remoteDir := baseRemoteDir
			if req.PreserveSubdir {
				if parent := path.Dir(cleanRel); parent != "." && parent != "" {
					remoteDir = NormalizeRemotePath(path.Join(baseRemoteDir, parent))
				}
			}
			j, err := m.createSingleJob(sec.Profile, "manual", "", root.ID, cleanRel, fi.Size(), remoteDir, filepath.Base(abs), mode, conflict, localAction)
			if err != nil {
				return created, err
			}
			created = append(created, j)
			continue
		}

		// Recursively expand directory into file jobs preserving folder structure.
		dirBaseName := path.Base(cleanRel)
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
			info, iErr := d.Info()
			if iErr != nil {
				return nil
			}
			relFromRoot, rErr := filepath.Rel(root.Path, p)
			if rErr != nil {
				return nil
			}
			relFromRoot = filepath.ToSlash(relFromRoot)

			relInsideDir, _ := filepath.Rel(abs, p)
			relInsideDir = filepath.ToSlash(relInsideDir)
			subDir := path.Dir(relInsideDir)
			var dstDir string
			if subDir == "." || subDir == "" {
				dstDir = NormalizeRemotePath(path.Join(baseRemoteDir, dirBaseName))
			} else {
				dstDir = NormalizeRemotePath(path.Join(baseRemoteDir, dirBaseName, subDir))
			}

			j, cErr := m.createSingleJob(sec.Profile, "manual", "", root.ID, relFromRoot, info.Size(), dstDir, d.Name(), mode, conflict, localAction)
			if cErr != nil {
				return cErr
			}
			created = append(created, j)
			return nil
		})
		if walkErr != nil {
			return created, walkErr
		}
	}

	if len(created) > 0 {
		m.signalScheduler()
	}
	return created, nil
}

// EnqueueFromUpload evaluates global & per-upload auto-transfer rules when a chunked upload completes.
func (m *Manager) EnqueueFromUpload(res *upload.CompleteResult) {
	if res == nil || res.Skipped || res.FinalPath == "" {
		return
	}
	settings, err := m.db.GetDownloadSettings()
	if err != nil {
		return
	}

	enabled := settings.AutoCloudUpload
	if res.AutoCloudMode == "enabled" {
		enabled = true
	} else if res.AutoCloudMode == "disabled" {
		enabled = false
	}
	if !enabled {
		return
	}

	profID := pickNonEmpty(res.CloudProfileID, settings.AutoCloudUploadProf, "")
	if profID == "" {
		return
	}
	sec, err := m.db.GetOpenListProfileSecrets(profID)
	if err != nil || !sec.Profile.Enabled {
		return
	}

	baseDir := pickNonEmpty(res.CloudTargetDir, settings.AutoCloudUploadDir, sec.Profile.DefaultTargetDir)
	remoteDir := NormalizeRemotePath(baseDir)
	if settings.AutoCloudUploadKeepSub {
		if parent := path.Dir(res.FinalPath); parent != "." && parent != "" {
			remoteDir = NormalizeRemotePath(path.Join(remoteDir, parent))
		}
	}

	mode := pickNonEmpty(sec.Profile.DefaultTransferMode, "auto", "auto")
	conflict := pickNonEmpty(settings.AutoCloudUploadConf, sec.Profile.DefaultConflictPolicy, "skip")
	localAction := pickNonEmpty(settings.AutoCloudUploadAction, sec.Profile.DefaultLocalAction, "keep")

	if _, err := m.createSingleJob(sec.Profile, "upload", res.UploadID, res.RootID, res.FinalPath, res.Size, remoteDir, res.Filename, mode, conflict, localAction); err == nil {
		m.signalScheduler()
	}
}

// EnqueueFromDownload evaluates global & per-download auto-transfer rules when an offline download completes.
func (m *Manager) EnqueueFromDownload(task *model.Task) {
	if task == nil || task.RelativePath == "" || task.RootID == "" {
		return
	}
	settings, err := m.db.GetDownloadSettings()
	if err != nil {
		return
	}

	enabled := settings.AutoCloudDownload
	if task.AutoCloudMode == "enabled" {
		enabled = true
	} else if task.AutoCloudMode == "disabled" {
		enabled = false
	}
	if !enabled {
		return
	}

	profID := pickNonEmpty(task.CloudProfileID, settings.AutoCloudDownloadProf, "")
	if profID == "" {
		return
	}
	sec, err := m.db.GetOpenListProfileSecrets(profID)
	if err != nil || !sec.Profile.Enabled {
		return
	}

	baseDir := pickNonEmpty(task.CloudTargetDir, settings.AutoCloudDownloadDir, sec.Profile.DefaultTargetDir)
	remoteDir := NormalizeRemotePath(baseDir)
	if settings.AutoCloudDownloadKeepSub {
		if parent := path.Dir(task.RelativePath); parent != "." && parent != "" {
			remoteDir = NormalizeRemotePath(path.Join(remoteDir, parent))
		}
	}

	mode := pickNonEmpty(sec.Profile.DefaultTransferMode, "auto", "auto")
	conflict := pickNonEmpty(settings.AutoCloudDownloadConf, sec.Profile.DefaultConflictPolicy, "skip")
	localAction := pickNonEmpty(settings.AutoCloudDownloadAction, sec.Profile.DefaultLocalAction, "keep")

	if _, err := m.createSingleJob(sec.Profile, "download", task.ID, task.RootID, task.RelativePath, task.TotalSize, remoteDir, task.Filename, mode, conflict, localAction); err == nil {
		m.signalScheduler()
	}
}

func (m *Manager) createSingleJob(
	prof model.OpenListProfile,
	sourceType, sourceRefID, rootID, localRel string,
	size int64,
	remoteDir, remoteName, mode, conflict, localAction string,
) (*model.OpenListJob, error) {
	job := &model.OpenListJob{
		ID:             "olj_" + storage.RandomHex(10),
		ProfileID:      prof.ID,
		ProfileName:    prof.Name,
		SourceType:     sourceType,
		SourceRefID:    sourceRefID,
		RootID:         rootID,
		LocalRelPath:   localRel,
		IsDir:          false,
		FileSize:       size,
		RemoteDir:      NormalizeRemotePath(remoteDir),
		RemoteName:     remoteName,
		TransferMode:   mode,
		ConflictPolicy: conflict,
		LocalAction:    localAction,
		Status:         model.CloudStatusQueued,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}
	if err := m.db.CreateOpenListJob(job); err != nil {
		return nil, err
	}
	m.emitWS("cloud.created", job)
	return job, nil
}

func (m *Manager) RetryJob(id string) (*model.OpenListJob, error) {
	job, err := m.db.GetOpenListJob(id)
	if err != nil {
		return nil, err
	}
	m.CancelJob(id)
	job.Status = model.CloudStatusQueued
	job.ErrorMessage = ""
	job.SkipReason = ""
	job.RemoteTaskID = ""
	job.Progress = 0
	job.BytesSent = 0
	job.StatusMessage = "重新排队"
	if err := m.db.UpdateOpenListJob(job); err != nil {
		return nil, err
	}
	m.emitWS("cloud.update", job)
	m.signalScheduler()
	return job, nil
}

func (m *Manager) CancelJob(id string) error {
	m.mu.Lock()
	if cancel, ok := m.running[id]; ok {
		cancel()
	}
	m.mu.Unlock()

	job, err := m.db.GetOpenListJob(id)
	if err != nil {
		return err
	}
	if job.Status == model.CloudStatusQueued || job.Status == model.CloudStatusChecking || job.Status == model.CloudStatusUploading || job.Status == model.CloudStatusPolling {
		job.Status = model.CloudStatusCanceled
		job.Speed = 0
		job.StatusMessage = "已取消"
		_ = m.db.UpdateOpenListJob(job)
		m.emitWS("cloud.update", job)
	}
	return nil
}

func (m *Manager) DeleteJob(id string) error {
	_ = m.CancelJob(id)
	if err := m.db.DeleteOpenListJob(id); err != nil {
		return err
	}
	m.emitWS("cloud.deleted", map[string]string{"id": id})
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

	// Kick immediately on startup to resume recovered polling/queued jobs
	m.dispatchPending()

	for {
		select {
		case <-m.stopCh:
			return
		case <-m.wakeCh:
			m.dispatchPending()
		case <-ticker.C:
			m.dispatchPending()
		}
	}
}

func (m *Manager) dispatchPending() {
	settings, err := m.db.GetDownloadSettings()
	if err != nil {
		return
	}
	maxConc := settings.OpenListMaxConcurrent
	if maxConc < 1 {
		maxConc = 2
	}

	m.mu.Lock()
	slots := maxConc - m.active
	m.mu.Unlock()
	if slots <= 0 {
		return
	}

	// First resume any recovered polling jobs that already hold a remote_task_id
	polling, _ := m.db.ListOpenListJobs(string(model.CloudStatusPolling), 50)
	queued, _ := m.db.ListOpenListJobs(string(model.CloudStatusQueued), 100)

	candidates := make([]*model.OpenListJob, 0, len(polling)+len(queued))
	for i := len(polling) - 1; i >= 0; i-- {
		candidates = append(candidates, polling[i])
	}
	for i := len(queued) - 1; i >= 0; i-- {
		candidates = append(candidates, queued[i])
	}

	for _, job := range candidates {
		if slots <= 0 {
			break
		}
		m.mu.Lock()
		if _, exists := m.running[job.ID]; exists {
			m.mu.Unlock()
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.running[job.ID] = cancel
		m.active++
		m.mu.Unlock()
		slots--

		go m.executeJob(ctx, job)
	}
}

func (m *Manager) executeJob(ctx context.Context, job *model.OpenListJob) {
	defer func() {
		m.mu.Lock()
		delete(m.running, job.ID)
		m.active--
		m.mu.Unlock()
		m.signalScheduler()
	}()

	settings, _ := m.db.GetDownloadSettings()
	cli, prof, err := m.getClient(job.ProfileID)
	if err != nil {
		m.failJob(job, settings, err)
		return
	}
	job.ProfileName = prof.Name

	root, ok := m.cfg.RootByID(job.RootID)
	if !ok {
		m.failJob(job, settings, fmt.Errorf("storage root %q unavailable", job.RootID))
		return
	}
	localAbs, cleanRel, err := fsops.ResolveInRoot(root.Path, job.LocalRelPath)
	if err != nil {
		m.failJob(job, settings, err)
		return
	}

	// If recovering an already-submitted OpenList async task, jump straight into polling!
	if job.Status == model.CloudStatusPolling && job.RemoteTaskID != "" {
		kind := "copy"
		if job.TransferMode == "put" {
			kind = "upload"
		}
		m.pollAndFinish(ctx, cli, job, root, cleanRel, kind, settings)
		return
	}

	fi, err := os.Stat(localAbs)
	if err != nil {
		m.failJob(job, settings, fmt.Errorf("local source missing: %w", err))
		return
	}
	job.FileSize = fi.Size()

	// Step 1: Ensure remote target directory exists & check duplicate
	job.Status = model.CloudStatusChecking
	job.StatusMessage = "检查目标目录与同文件判重..."
	_ = m.db.UpdateOpenListJob(job)
	m.emitWS("cloud.update", job)

	if err := cli.EnsureDir(ctx, job.RemoteDir, nil); err != nil {
		m.failOrCancel(ctx, job, settings, fmt.Errorf("ensure remote dir %q: %w", job.RemoteDir, err))
		return
	}

	remoteList, err := cli.ListDir(ctx, job.RemoteDir, true)
	if err != nil {
		m.failOrCancel(ctx, job, settings, fmt.Errorf("list remote dir %q for dedup: %w", job.RemoteDir, err))
		return
	}

	decision, err := DecideDuplicate(localAbs, job.FileSize, job.RemoteName, remoteList, job.ConflictPolicy)
	if err != nil {
		m.failOrCancel(ctx, job, settings, err)
		return
	}

	switch decision.Action {
	case ActionSkipIdentical:
		job.Status = model.CloudStatusSkipped
		job.SkipReason = decision.Reason
		job.StatusMessage = decision.Reason
		job.Progress = 100
		now := time.Now().UTC()
		job.CompletedAt = &now
		_ = m.db.UpdateOpenListJob(job)
		m.emitWS("cloud.update", job)
		// Verified identical file already exists in cloud -> honor local cleanup safely
		m.applyLocalCleanup(root, cleanRel, job.LocalAction)
		if m.notifier != nil {
			go m.notifier.NotifyOpenListJob(context.Background(), settings, job)
		}
		return

	case ActionSkipConflict:
		job.Status = model.CloudStatusSkipped
		job.SkipReason = decision.Reason
		job.StatusMessage = decision.Reason
		job.Progress = 100
		now := time.Now().UTC()
		job.CompletedAt = &now
		_ = m.db.UpdateOpenListJob(job)
		m.emitWS("cloud.update", job)
		// Conflict skip does NOT delete local source because cloud file differs!
		if m.notifier != nil {
			go m.notifier.NotifyOpenListJob(context.Background(), settings, job)
		}
		return

	case ActionRenameAndUpload:
		job.RemoteName = decision.TargetName
		job.StatusMessage = decision.Reason
	}

	// Step 2: Select transport mode (copy vs put)
	mappedMount := findMountMapping(prof.PathMappings, job.RootID)
	useCopy := false
	if decision.Action != ActionRenameAndUpload { // rename needs custom destination filename -> PUT directly
		switch job.TransferMode {
		case "copy":
			if mappedMount == "" {
				m.failJob(job, settings, fmt.Errorf("实例 %q 未配置根目录 [%s] 的 OpenList 本地挂载映射，无法使用复制上传", prof.Name, job.RootID))
				return
			}
			useCopy = true
		case "put":
			useCopy = false
		default: // "auto"
			useCopy = mappedMount != ""
		}
	}

	if useCopy {
		job.TransferMode = "copy"
		m.executeCopy(ctx, cli, job, root, cleanRel, mappedMount, decision.Action == ActionOverwrite, settings)
	} else {
		job.TransferMode = "put"
		m.executePut(ctx, cli, job, root, cleanRel, localAbs, decision.Action == ActionOverwrite, settings)
	}
}

func (m *Manager) executeCopy(
	ctx context.Context,
	cli *Client,
	job *model.OpenListJob,
	root config.RootConfig,
	cleanRel string,
	openListMountPath string,
	overwrite bool,
	settings model.Settings,
) {
	// If overwriting via /api/fs/copy, remove existing target file first to prevent duplicate cloud items.
	if overwrite {
		job.StatusMessage = "清理云端旧文件以覆盖..."
		_ = m.db.UpdateOpenListJob(job)
		m.emitWS("cloud.update", job)
		if err := cli.Remove(ctx, job.RemoteDir, []string{job.RemoteName}); err != nil {
			m.failOrCancel(ctx, job, settings, fmt.Errorf("remove existing remote file before copy: %w", err))
			return
		}
	}

	// Compute OpenList source directory from root mapping + relative parent dir
	srcParent := path.Dir(cleanRel)
	srcDir := NormalizeRemotePath(openListMountPath)
	if srcParent != "." && srcParent != "" {
		srcDir = NormalizeRemotePath(path.Join(srcDir, srcParent))
	}
	srcName := path.Base(cleanRel)

	// CRITICAL OpenList fix #1: Force refresh source local storage cache so newly uploaded/downloaded files are visible!
	job.Status = model.CloudStatusUploading
	job.StatusMessage = "刷新 OpenList 本地挂载缓存..."
	_ = m.db.UpdateOpenListJob(job)
	m.emitWS("cloud.update", job)

	if _, err := cli.ListDir(ctx, srcDir, true); err != nil {
		m.failOrCancel(ctx, job, settings, fmt.Errorf("refresh openlist local mount %q failed: %w", srcDir, err))
		return
	}

	job.StatusMessage = "提交 OpenList 复制上传任务..."
	_ = m.db.UpdateOpenListJob(job)
	m.emitWS("cloud.update", job)

	taskIDs, err := cli.Copy(ctx, srcDir, job.RemoteDir, []string{srcName})
	if err != nil {
		m.failOrCancel(ctx, job, settings, err)
		return
	}
	if len(taskIDs) > 0 {
		job.RemoteTaskID = taskIDs[0]
	}

	job.Status = model.CloudStatusPolling
	job.StatusMessage = "等待 OpenList 后台复制完成..."
	_ = m.db.UpdateOpenListJob(job)
	m.emitWS("cloud.update", job)

	m.pollAndFinish(ctx, cli, job, root, cleanRel, "copy", settings)
}

func (m *Manager) executePut(
	ctx context.Context,
	cli *Client,
	job *model.OpenListJob,
	root config.RootConfig,
	cleanRel string,
	localAbs string,
	overwrite bool,
	settings model.Settings,
) {
	job.Status = model.CloudStatusUploading
	job.StatusMessage = "正在通过 OpenList 流式上传..."
	_ = m.db.UpdateOpenListJob(job)
	m.emitWS("cloud.update", job)

	remotePath := NormalizeRemotePath(path.Join(job.RemoteDir, job.RemoteName))
	lastPersist := time.Now()
	taskID, err := cli.PutStream(ctx, remotePath, localAbs, overwrite, func(sent, total, speed int64) {
		job.BytesSent = sent
		job.Speed = speed
		if total > 0 {
			// Reserve 85% for HTTP stream to OpenList, 15% for OpenList -> cloud upload task
			job.Progress = float64(sent) / float64(total) * 85.0
		}
		m.emitWS("cloud.update", job)
		if time.Since(lastPersist) >= 2*time.Second {
			_ = m.db.UpdateOpenListJob(job)
			lastPersist = time.Now()
		}
	})
	if err != nil {
		m.failOrCancel(ctx, job, settings, err)
		return
	}

	job.Speed = 0
	job.BytesSent = job.FileSize
	job.RemoteTaskID = taskID

	if taskID == "" {
		// Synchronous put completed directly
		m.completeJob(job, root, cleanRel, settings)
		return
	}

	job.Status = model.CloudStatusPolling
	job.Progress = 85
	job.StatusMessage = "已送达 OpenList，等待转存云盘完成..."
	_ = m.db.UpdateOpenListJob(job)
	m.emitWS("cloud.update", job)

	m.pollAndFinish(ctx, cli, job, root, cleanRel, "upload", settings)
}

func (m *Manager) pollAndFinish(
	ctx context.Context,
	cli *Client,
	job *model.OpenListJob,
	root config.RootConfig,
	cleanRel string,
	kind string,
	settings model.Settings,
) {
	lastPersist := time.Now()
	err := cli.PollTask(ctx, kind, job.RemoteTaskID, job.RemoteName, job.RemoteDir, job.FileSize, func(pct float64, statusText string) {
		if kind == "upload" {
			job.Progress = 85.0 + pct*0.15
		} else {
			job.Progress = pct
		}
		if job.Progress > 99 && pct < 100 {
			job.Progress = 99
		}
		if statusText != "" {
			job.StatusMessage = statusText
		}
		m.emitWS("cloud.update", job)
		if time.Since(lastPersist) >= 2*time.Second {
			_ = m.db.UpdateOpenListJob(job)
			lastPersist = time.Now()
		}
	})
	if err != nil {
		m.failOrCancel(ctx, job, settings, err)
		return
	}

	m.completeJob(job, root, cleanRel, settings)
}

func (m *Manager) completeJob(job *model.OpenListJob, root config.RootConfig, cleanRel string, settings model.Settings) {
	job.Status = model.CloudStatusCompleted
	job.Progress = 100
	job.Speed = 0
	job.StatusMessage = "已成功转存至 OpenList 云盘"
	job.ErrorMessage = ""
	now := time.Now().UTC()
	job.CompletedAt = &now
	_ = m.db.UpdateOpenListJob(job)
	m.emitWS("cloud.update", job)

	// Only AFTER OpenList confirms Succeeded do we clean up local file if configured.
	m.applyLocalCleanup(root, cleanRel, job.LocalAction)

	_ = m.db.UpdateOpenListProfileStatus(job.ProfileID, "ok", "")
	if m.notifier != nil {
		go m.notifier.NotifyOpenListJob(context.Background(), settings, job)
	}
}

func (m *Manager) applyLocalCleanup(root config.RootConfig, cleanRel, action string) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "trash":
		if m.trash != nil {
			if err := m.trash.DeletePath(root, cleanRel, false); err != nil {
				log.Printf("[openlist] move local %s/%s to trash failed: %v", root.ID, cleanRel, err)
			}
		}
	case "delete":
		if m.trash != nil {
			if err := m.trash.DeletePath(root, cleanRel, true); err != nil {
				log.Printf("[openlist] delete local %s/%s failed: %v", root.ID, cleanRel, err)
			}
		} else if abs, _, err := fsops.ResolveInRoot(root.Path, cleanRel); err == nil {
			_ = os.Remove(abs)
		}
	}
}

func (m *Manager) failOrCancel(ctx context.Context, job *model.OpenListJob, settings model.Settings, err error) {
	if ctx.Err() != nil {
		job.Status = model.CloudStatusCanceled
		job.Speed = 0
		job.StatusMessage = "已取消"
		_ = m.db.UpdateOpenListJob(job)
		m.emitWS("cloud.update", job)
		return
	}
	m.failJob(job, settings, err)
}

func (m *Manager) failJob(job *model.OpenListJob, settings model.Settings, err error) {
	job.Status = model.CloudStatusFailed
	job.Speed = 0
	job.ErrorMessage = err.Error()
	job.StatusMessage = "转存失败"
	_ = m.db.UpdateOpenListJob(job)
	m.emitWS("cloud.update", job)

	if m.notifier != nil {
		go m.notifier.NotifyOpenListJob(context.Background(), settings, job)
	}
}

func (m *Manager) emitWS(evtType string, payload any) {
	if m.broadcast != nil {
		m.broadcast(model.WSEvent{Type: evtType, Payload: payload})
	}
}

func findMountMapping(mappings []model.OpenListPathMapping, rootID string) string {
	for _, mp := range mappings {
		if strings.TrimSpace(mp.RootID) == rootID && strings.TrimSpace(mp.OpenListMountPath) != "" {
			return NormalizeRemotePath(mp.OpenListMountPath)
		}
	}
	return ""
}

func pickNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
