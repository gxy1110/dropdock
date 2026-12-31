package dl

import (
	"context"
	"errors"
	"fmt"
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
	"dropdock/server/internal/netutil"
	"dropdock/server/internal/notify"
	"dropdock/server/internal/sniffer"
	"dropdock/server/internal/storage"
)

type BroadcastFunc func(evt model.WSEvent)
type CompletedCallback func(task *model.Task)

type Manager struct {
	cfg           *config.Config
	db            *storage.DB
	tempDir       string
	prober        *sniffer.Prober
	httpEngine    *HTTPEngine
	hlsEngine     *HLSEngine
	dashEngine    *DASHEngine
	ytdlpEngine   *YTDLPEngine
	ffmpeg        *FFmpeg
	globalLimiter *netutil.BandwidthLimiter
	notifier      *notify.Notifier
	broadcast     BroadcastFunc
	onCompleted   CompletedCallback

	mu      sync.Mutex
	running map[string]context.CancelFunc
	paused  map[string]bool
	active  int
	wakeCh  chan struct{}
	stopCh  chan struct{}
}

func NewManager(
	cfg *config.Config,
	db *storage.DB,
	nt *notify.Notifier,
	broadcast BroadcastFunc,
) *Manager {
	settings, _ := db.GetDownloadSettings()
	gl := netutil.NewBandwidthLimiter(settings.GlobalSpeedLimit)
	ff := NewFFmpeg(cfg.FFmpegBin, cfg.DataDir)
	yt := NewYTDLPEngine(cfg.YTDLPBin, cfg.DataDir, cfg.TempDir, ff, db)
	prober := sniffer.NewProber(settings.DefaultUserAgent, yt)

	m := &Manager{
		cfg:           cfg,
		db:            db,
		tempDir:       cfg.TempDir,
		prober:        prober,
		httpEngine:    NewHTTPEngine(db, cfg.TempDir, gl),
		hlsEngine:     NewHLSEngine(cfg.TempDir, ff, gl),
		dashEngine:    NewDASHEngine(cfg.TempDir, ff, yt, gl),
		ytdlpEngine:   yt,
		ffmpeg:        ff,
		globalLimiter: gl,
		notifier:      nt,
		broadcast:     broadcast,
		running:       make(map[string]context.CancelFunc),
		paused:        make(map[string]bool),
		wakeCh:        make(chan struct{}, 16),
		stopCh:        make(chan struct{}),
	}

	_ = db.ResetInterruptedDownloadTasks()
	go m.schedulerLoop()
	return m
}

func (m *Manager) SetCompletedCallback(fn CompletedCallback) {
	m.mu.Lock()
	m.onCompleted = fn
	m.mu.Unlock()
}

func (m *Manager) Stop() {
	close(m.stopCh)
	m.mu.Lock()
	for id, cancel := range m.running {
		m.paused[id] = true
		cancel()
	}
	m.mu.Unlock()
}

func (m *Manager) ApplySettings(st model.Settings) {
	m.globalLimiter.SetLimit(st.GlobalSpeedLimit)
	m.prober.SetDefaultUA(st.DefaultUserAgent)
	m.signalScheduler()
}

func (m *Manager) FFmpeg() *FFmpeg {
	return m.ffmpeg
}

func (m *Manager) YTDLP() *YTDLPEngine {
	return m.ytdlpEngine
}

func (m *Manager) Probe(ctx context.Context, req model.ProbeRequest) (*model.ProbeResult, error) {
	if _, err := netutil.ParseAndValidateYTDLPArgs(req.YTDLPExtraArgs); err != nil {
		return nil, err
	}
	settings, _ := m.db.GetDownloadSettings()
	return m.prober.Probe(ctx, req, settings.ProxyURL)
}

func (m *Manager) resolveRoot(requestedRootID string, settings model.Settings) (config.RootConfig, error) {
	if rid := strings.TrimSpace(requestedRootID); rid != "" {
		if r, ok := m.cfg.RootByID(rid); ok {
			return r, nil
		}
		return config.RootConfig{}, fmt.Errorf("unknown storage root %q", rid)
	}
	if settings.DefaultDownloadRoot != "" {
		if r, ok := m.cfg.RootByID(settings.DefaultDownloadRoot); ok {
			return r, nil
		}
	}
	if r, ok := m.cfg.DefaultDownloadRoot(); ok {
		return r, nil
	}
	return config.RootConfig{}, errors.New("no storage root configured")
}

func (m *Manager) resolveOutputTarget(root config.RootConfig, filename, category, customSubdir string, smartCategorize bool, policy model.DuplicatePolicy) (absPath, relPath string, skip bool, err error) {
	safeName := sniffer.SanitizeFilename(filename)
	if safeName == "" {
		safeName = "download"
	}

	sub := strings.TrimSpace(customSubdir)
	if sub == "" && smartCategorize && category != "" {
		sub = category
	}

	targetDir, cleanSub, err := fsops.ResolveInRoot(root.Path, sub)
	if err != nil {
		return "", "", false, err
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", "", false, err
	}

	cand := filepath.Join(targetDir, safeName)
	joinRel := func(name string) string {
		if cleanSub == "" {
			return name
		}
		return path.Join(cleanSub, name)
	}

	if _, statErr := os.Stat(cand); statErr == nil {
		switch policy {
		case model.DuplicateSkip:
			return cand, joinRel(safeName), true, nil
		case model.DuplicateOverwrite:
			return cand, joinRel(safeName), false, nil
		default:
			altName, altAbs := fsops.UniqueFilename(targetDir, safeName)
			return altAbs, joinRel(altName), false, nil
		}
	}

	return cand, joinRel(safeName), false, nil
}

func (m *Manager) CreateTask(req model.CreateTaskRequest) (*model.Task, error) {
	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		return nil, errors.New("url is required")
	}
	extraArgsRaw := strings.TrimSpace(req.YTDLPExtraArgs)
	if _, err := netutil.ParseAndValidateYTDLPArgs(extraArgsRaw); err != nil {
		return nil, err
	}
	settings, err := m.db.GetDownloadSettings()
	if err != nil {
		return nil, err
	}
	root, err := m.resolveRoot(req.RootID, settings)
	if err != nil {
		return nil, err
	}

	threads := req.Threads
	if threads <= 0 {
		threads = settings.DefaultThreads
	}
	if threads < 1 {
		threads = 1
	}
	if threads > 32 {
		threads = 32
	}

	outFmt := strings.TrimSpace(req.OutputFormat)
	if outFmt == "" {
		outFmt = settings.DefaultStreamFormat
	}
	if outFmt == "" {
		outFmt = "mp4"
	}

	allowSkip := settings.AllowSkipBadSegs
	if req.AllowSkipBadSegs != nil {
		allowSkip = *req.AllowSkipBadSegs
	}

	engineType := req.Engine
	if engineType == "" {
		engineType = model.EngineAuto
	}

	status := model.StatusQueued
	if req.AutoStart != nil && !*req.AutoStart {
		status = model.StatusPaused
	}

	customFilename := sniffer.SanitizeFilename(req.Filename)
	filename := customFilename
	origFilename := ""
	if filename == "" {
		filename = sniffer.FilenameFromURL(rawURL)
		if filename == "" {
			filename = "download"
		}
		origFilename = filename
	}

	dupPolicy := model.DuplicatePolicy(strings.ToLower(strings.TrimSpace(string(req.DuplicatePolicy))))
	switch dupPolicy {
	case model.DuplicateRename, model.DuplicateOverwrite, model.DuplicateSkip:
	default:
		dupPolicy = ""
	}

	maxRetries := req.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	if maxRetries > 20 {
		maxRetries = 20
	}

	speedLimit := req.SpeedLimit
	if speedLimit < 0 {
		speedLimit = 0
	}

	autoCloud := strings.TrimSpace(req.AutoCloudMode)
	if autoCloud != "enabled" && autoCloud != "disabled" {
		autoCloud = "default"
	}
	autoTG := strings.TrimSpace(req.AutoTGMode)
	if autoTG != "enabled" && autoTG != "disabled" {
		autoTG = "default"
	}

	task := &model.Task{
		ID:               "dl_" + storage.RandomHex(10),
		URL:              rawURL,
		Engine:           engineType,
		Status:           status,
		RootID:           root.ID,
		Filename:         filename,
		OriginalFilename: origFilename,
		SaveDir:          strings.TrimSpace(req.SaveSubdir),
		Category:         sniffer.CategoryFromFilename(filename, ""),
		Threads:          threads,
		SpeedLimit:       speedLimit,
		Headers:          req.Headers,
		ProxyURL:         strings.TrimSpace(req.ProxyURL),
		InsecureTLS:      req.InsecureTLS,
		OutputFormat:     outFmt,
		SelectedVariant:  strings.TrimSpace(req.SelectedVariant),
		SelectedAudio:    strings.TrimSpace(req.SelectedAudio),
		YTDLPFormat:      strings.TrimSpace(req.YTDLPFormat),
		YTDLPExtraArgs:   extraArgsRaw,
		CookieID:         strings.TrimSpace(req.CookieID),
		DuplicatePolicy:  dupPolicy,
		MaxRetries:       maxRetries,
		AllowSkipBadSegs: allowSkip,
		AutoCloudMode:    autoCloud,
		CloudProfileID:   strings.TrimSpace(req.CloudProfileID),
		CloudTargetDir:   strings.TrimSpace(req.CloudTargetDir),
		AutoTGMode:       autoTG,
		TGProfileID:      strings.TrimSpace(req.TGProfileID),
		CreatedAt:        time.Now().UTC(),
		UpdatedAt:        time.Now().UTC(),
	}

	if req.UseSmartCategory != nil && !*req.UseSmartCategory && task.SaveDir == "" {
		task.SaveDir = "."
	}

	if err := m.db.CreateDownloadTask(task); err != nil {
		return nil, err
	}
	m.emitWS("download.created", task)
	if status == model.StatusQueued {
		m.signalScheduler()
	}
	return task, nil
}

func (m *Manager) PauseTask(id string) (*model.Task, error) {
	task, err := m.db.GetDownloadTask(id)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if cancel, ok := m.running[id]; ok {
		m.paused[id] = true
		cancel()
	}
	m.mu.Unlock()

	if task.Status == model.StatusQueued || task.Status == model.StatusDownloading || task.Status == model.StatusProbing {
		task.Status = model.StatusPaused
		task.Speed = 0
		task.ETA = 0
		_ = m.db.UpdateDownloadTask(task)
		m.emitWS("download.update", task)
	}
	return task, nil
}

func (m *Manager) ResumeTask(id string) (*model.Task, error) {
	task, err := m.db.GetDownloadTask(id)
	if err != nil {
		return nil, err
	}
	if task.Status == model.StatusCompleted {
		return task, nil
	}
	task.Status = model.StatusQueued
	task.ErrorMessage = ""
	if err := m.db.UpdateDownloadTask(task); err != nil {
		return nil, err
	}
	m.emitWS("download.update", task)
	m.signalScheduler()
	return task, nil
}

func (m *Manager) RetryTask(id string) (*model.Task, error) {
	task, err := m.db.GetDownloadTask(id)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if cancel, ok := m.running[id]; ok {
		cancel()
	}
	m.mu.Unlock()

	task.Status = model.StatusQueued
	task.ErrorMessage = ""
	task.FailedSegments = 0
	if err := m.db.UpdateDownloadTask(task); err != nil {
		return nil, err
	}
	m.emitWS("download.update", task)
	m.signalScheduler()
	return task, nil
}

func (m *Manager) DeleteTask(id string, deleteFile bool) error {
	task, err := m.db.GetDownloadTask(id)
	if err != nil {
		return err
	}
	m.mu.Lock()
	if cancel, ok := m.running[id]; ok {
		delete(m.paused, id)
		cancel()
	}
	m.mu.Unlock()

	_ = os.RemoveAll(filepath.Join(m.tempDir, id))
	if deleteFile && task.OutputPath != "" {
		_ = os.Remove(task.OutputPath)
	}
	if err := m.db.DeleteDownloadTask(id); err != nil {
		return err
	}
	m.emitWS("download.deleted", map[string]string{"id": id})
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
	maxConc := settings.MaxConcurrentTasks
	if maxConc < 1 {
		maxConc = 1
	}

	m.mu.Lock()
	slots := maxConc - m.active
	m.mu.Unlock()
	if slots <= 0 {
		return
	}

	queued, err := m.db.ListDownloadTasks(string(model.StatusQueued))
	if err != nil || len(queued) == 0 {
		return
	}

	for i := len(queued) - 1; i >= 0 && slots > 0; i-- {
		task := queued[i]
		m.mu.Lock()
		if _, already := m.running[task.ID]; already {
			m.mu.Unlock()
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.running[task.ID] = cancel
		delete(m.paused, task.ID)
		m.active++
		m.mu.Unlock()
		slots--

		go m.executeTask(ctx, task)
	}
}

func (m *Manager) executeTask(ctx context.Context, task *model.Task) {
	defer func() {
		m.mu.Lock()
		delete(m.running, task.ID)
		m.active--
		m.mu.Unlock()
		m.signalScheduler()
	}()

	settings, err := m.db.GetDownloadSettings()
	if err != nil {
		m.failTask(task, settings, err)
		return
	}

	root, err := m.resolveRoot(task.RootID, settings)
	if err != nil {
		m.failTask(task, settings, err)
		return
	}
	task.RootID = root.ID

	if settings.MinFreeSpaceMB > 0 {
		usage := fsops.StatDisk(root.Path)
		if usage.TotalBytes > 0 {
			minBytes := uint64(settings.MinFreeSpaceMB) * 1024 * 1024
			if usage.FreeBytes < minBytes {
				m.failTask(task, settings, fmt.Errorf("insufficient disk space on [%s]: %.1f MB free (min %d MB)", root.ID, float64(usage.FreeBytes)/(1024*1024), settings.MinFreeSpaceMB))
				return
			}
		}
	}

	// Step 1: Probe if engine is Auto or FinalURL not yet resolved
	if task.Engine == model.EngineAuto || task.FinalURL == "" {
		task.Status = model.StatusProbing
		_ = m.db.UpdateDownloadTask(task)
		m.emitWS("download.update", task)

		probeRes, err := m.prober.Probe(ctx, model.ProbeRequest{
			URL:            task.URL,
			Headers:        task.Headers,
			ProxyURL:       task.ProxyURL,
			InsecureTLS:    task.InsecureTLS,
			ForceEngine:    task.Engine,
			CookieID:       task.CookieID,
			YTDLPExtraArgs: task.YTDLPExtraArgs,
		}, settings.ProxyURL)
		if err != nil {
			if m.handleCancelOrPause(ctx, task) {
				return
			}
			m.failTask(task, settings, fmt.Errorf("probe failed: %w", err))
			return
		}

		if probeRes.Kind == "html_sniffed" && len(probeRes.MediaCandidates) > 0 {
			picked := probeRes.MediaCandidates[0]
			probeRes, err = m.prober.Probe(ctx, model.ProbeRequest{
				URL:            picked.URL,
				Headers:        task.Headers,
				ProxyURL:       task.ProxyURL,
				InsecureTLS:    task.InsecureTLS,
				CookieID:       task.CookieID,
				YTDLPExtraArgs: task.YTDLPExtraArgs,
			}, settings.ProxyURL)
			if err != nil {
				m.failTask(task, settings, fmt.Errorf("sniffed media probe failed: %w", err))
				return
			}
		}

		task.FinalURL = probeRes.FinalURL
		if task.Engine == model.EngineAuto {
			task.Engine = probeRes.Engine
		}
		if task.Engine == model.EngineAuto {
			task.Engine = model.EngineHTTP
		}
		task.MimeType = probeRes.MimeType
		task.DetectedExt = probeRes.SuggestedExt
		task.DetectionSource = probeRes.DetectionSource
		task.SupportsRange = probeRes.SupportsRange
		if probeRes.TotalSize > 0 {
			task.TotalSize = probeRes.TotalSize
		}

		userKeptDefault := (task.OriginalFilename != "" && task.Filename == task.OriginalFilename) || task.Filename == "download"
		if userKeptDefault && probeRes.Filename != "" {
			task.Filename = probeRes.Filename
		} else if probeRes.ExtensionFixed && filepath.Ext(task.Filename) == "" && probeRes.SuggestedExt != "" {
			task.Filename += probeRes.SuggestedExt
		}

		if task.Engine == model.EngineHLS || task.Engine == model.EngineDASH {
			desiredExt := "." + strings.ToLower(task.OutputFormat)
			if desiredExt == "." {
				desiredExt = ".mp4"
			}
			if !strings.EqualFold(filepath.Ext(task.Filename), desiredExt) {
				stem := strings.TrimSuffix(task.Filename, filepath.Ext(task.Filename))
				if stem == "" {
					stem = "video"
				}
				task.Filename = stem + desiredExt
			}
		}

		task.Category = sniffer.CategoryFromFilename(task.Filename, task.MimeType)
	}

	// Step 2: Resolve output target inside chosen DropDock root
	smartCat := settings.SmartCategorize
	customSub := task.SaveDir
	if customSub == "." {
		smartCat = false
		customSub = ""
	}
	dupPolicy := settings.DuplicatePolicy
	if task.DuplicatePolicy != "" {
		dupPolicy = task.DuplicatePolicy
	}
	absOut, relOut, shouldSkip, err := m.resolveOutputTarget(root, task.Filename, task.Category, customSub, smartCat, dupPolicy)
	if err != nil {
		m.failTask(task, settings, err)
		return
	}
	if shouldSkip {
		task.OutputPath = absOut
		task.RelativePath = relOut
		task.Filename = filepath.Base(absOut)
		if fi, sErr := os.Stat(absOut); sErr == nil {
			task.TotalSize = fi.Size()
			task.DownloadedSize = fi.Size()
		}
		task.Status = model.StatusCompleted
		task.Progress = 100
		now := time.Now().UTC()
		task.CompletedAt = &now
		_ = m.db.UpdateDownloadTask(task)
		m.emitWS("download.update", task)
		m.fireCompleted(task)
		return
	}
	task.OutputPath = absOut
	task.RelativePath = relOut
	task.Filename = filepath.Base(absOut)

	// Step 3: Execute chosen engine
	task.Status = model.StatusDownloading
	task.ErrorMessage = ""
	_ = m.db.UpdateDownloadTask(task)
	m.emitWS("download.update", task)

	lastPersist := time.Now()
	onProgress := func(t *model.Task) {
		m.emitWS("download.update", t)
		if time.Since(lastPersist) >= 2*time.Second {
			_ = m.db.UpdateDownloadTask(t)
			lastPersist = time.Now()
		}
	}

	var runErr error
	switch task.Engine {
	case model.EngineHLS:
		runErr = m.hlsEngine.Download(ctx, task, settings, absOut, onProgress)
	case model.EngineDASH:
		runErr = m.dashEngine.Download(ctx, task, settings, absOut, onProgress)
	case model.EngineYTDLP:
		runErr = m.ytdlpEngine.Download(ctx, task, settings, absOut, onProgress)
	default:
		runErr = m.httpEngine.Download(ctx, task, settings, onProgress)
		if runErr == nil {
			absOut2, relOut2, _, rErr := m.resolveOutputTarget(root, task.Filename, task.Category, customSub, smartCat, dupPolicy)
			if rErr == nil {
				absOut = absOut2
				relOut = relOut2
				task.OutputPath = absOut
				task.RelativePath = relOut
				task.Filename = filepath.Base(absOut)
			}
			runErr = MoveOrCopyFile(m.httpEngine.PartFilePath(task.ID), absOut)
		}
	}

	if runErr != nil {
		if m.handleCancelOrPause(ctx, task) {
			return
		}
		m.failTask(task, settings, runErr)
		return
	}

	_ = os.RemoveAll(filepath.Join(m.tempDir, task.ID))

	if rel, err := filepath.Rel(root.Path, task.OutputPath); err == nil {
		task.RelativePath = filepath.ToSlash(rel)
	}
	if fi, err := os.Stat(task.OutputPath); err == nil {
		task.TotalSize = fi.Size()
		task.DownloadedSize = fi.Size()
	}
	task.Category = sniffer.CategoryFromFilename(task.Filename, task.MimeType)
	task.Status = model.StatusCompleted
	task.Speed = 0
	task.ETA = 0
	task.Progress = 100
	now := time.Now().UTC()
	task.CompletedAt = &now
	if err := m.db.UpdateDownloadTask(task); err != nil {
		log.Printf("[dl] update completed task %s failed: %v", task.ID, err)
	}
	m.emitWS("download.update", task)

	m.fireCompleted(task)
	if m.notifier != nil {
		go m.notifier.NotifyDownloadTask(context.Background(), settings, task)
	}
}

func (m *Manager) fireCompleted(task *model.Task) {
	m.mu.Lock()
	cb := m.onCompleted
	m.mu.Unlock()
	if cb != nil {
		go cb(task)
	}
}

func (m *Manager) handleCancelOrPause(ctx context.Context, task *model.Task) bool {
	if ctx.Err() == nil {
		return false
	}
	m.mu.Lock()
	wasPaused := m.paused[task.ID]
	m.mu.Unlock()

	if wasPaused {
		task.Status = model.StatusPaused
	} else {
		task.Status = model.StatusCanceled
	}
	task.Speed = 0
	task.ETA = 0
	_ = m.db.UpdateDownloadTask(task)
	m.emitWS("download.update", task)
	return true
}

func (m *Manager) failTask(task *model.Task, settings model.Settings, err error) {
	task.Status = model.StatusFailed
	task.Speed = 0
	task.ETA = 0
	task.ErrorMessage = err.Error()
	_ = m.db.UpdateDownloadTask(task)
	m.emitWS("download.update", task)

	if m.notifier != nil {
		go m.notifier.NotifyDownloadTask(context.Background(), settings, task)
	}
}

func (m *Manager) emitWS(evtType string, payload any) {
	if m.broadcast != nil {
		m.broadcast(model.WSEvent{Type: evtType, Payload: payload})
	}
}
