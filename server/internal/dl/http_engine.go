package dl

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"dropdock/server/internal/model"
	"dropdock/server/internal/netutil"
	"dropdock/server/internal/sniffer"
	"dropdock/server/internal/storage"
)

const minChunkThreshold = 512 * 1024 // Use single stream below 512KB

type HTTPEngine struct {
	db            *storage.DB
	tempDir       string
	globalLimiter *netutil.BandwidthLimiter
}

func NewHTTPEngine(db *storage.DB, tempDir string, globalLimiter *netutil.BandwidthLimiter) *HTTPEngine {
	return &HTTPEngine{
		db:            db,
		tempDir:       tempDir,
		globalLimiter: globalLimiter,
	}
}

func (e *HTTPEngine) Download(ctx context.Context, task *model.Task, settings model.Settings, onProgress func(*model.Task)) error {
	proxyURL := task.ProxyURL
	if proxyURL == "" {
		proxyURL = settings.ProxyURL
	}
	client, err := netutil.NewHTTPClient(proxyURL, task.InsecureTLS, 0)
	if err != nil {
		return err
	}

	targetURL := task.FinalURL
	if targetURL == "" {
		targetURL = task.URL
	}

	taskTempDir := filepath.Join(e.tempDir, task.ID)
	if err := os.MkdirAll(taskTempDir, 0o755); err != nil {
		return err
	}
	partPath := filepath.Join(taskTempDir, "payload.part")

	var taskLimiter *netutil.BandwidthLimiter
	if task.SpeedLimit > 0 {
		taskLimiter = netutil.NewBandwidthLimiter(task.SpeedLimit)
	}

	threads := task.Threads
	if threads < 1 {
		threads = settings.DefaultThreads
	}
	if threads < 1 {
		threads = 1
	}
	if threads > 32 {
		threads = 32
	}

	maxRetries := settings.MaxRetries
	if task.MaxRetries > 0 {
		maxRetries = task.MaxRetries
	}
	if maxRetries < 1 {
		maxRetries = 1
	}

	if task.SupportsRange && task.TotalSize >= minChunkThreshold && threads > 1 {
		if err := e.downloadChunked(ctx, client, targetURL, partPath, task, settings, threads, taskLimiter, onProgress); err != nil {
			return err
		}
	} else {
		var lastErr error
		for attempt := 0; attempt <= maxRetries; attempt++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(attempt) * 1500 * time.Millisecond):
				}
			}
			lastErr = e.downloadSingle(ctx, client, targetURL, partPath, task, settings, taskLimiter, onProgress)
			if lastErr == nil {
				break
			}
		}
		if lastErr != nil {
			return lastErr
		}
	}

	// Post-download magic-bytes verification if filename still lacks proper extension
	if f, err := os.Open(partPath); err == nil {
		buf := make([]byte, 16*1024)
		n, _ := f.Read(buf)
		_ = f.Close()
		if n > 0 {
			magic := sniffer.DetectMagic(buf[:n])
			if magic.Ext != "" && magic.Kind == "direct" && task.DetectionSource != "magic_bytes" {
				resolved, _, ext, src, fixed := sniffer.ResolveFilename(targetURL, "", task.MimeType, magic)
				if fixed && task.OriginalFilename != "" && task.Filename == task.OriginalFilename {
					task.Filename = resolved
					task.DetectedExt = ext
					task.DetectionSource = src
					if magic.Mime != "" {
						task.MimeType = magic.Mime
					}
					task.Category = sniffer.CategoryFromFilename(task.Filename, task.MimeType)
				}
			}
		}
	}

	return nil
}

func (e *HTTPEngine) PartFilePath(taskID string) string {
	return filepath.Join(e.tempDir, taskID, "payload.part")
}

func (e *HTTPEngine) downloadChunked(
	ctx context.Context,
	client *http.Client,
	targetURL, partPath string,
	task *model.Task,
	settings model.Settings,
	threads int,
	taskLimiter *netutil.BandwidthLimiter,
	onProgress func(*model.Task),
) error {
	chunks, err := e.db.GetDownloadChunks(task.ID)
	if err != nil {
		return err
	}

	needInit := len(chunks) == 0
	if !needInit {
		if _, statErr := os.Stat(partPath); statErr != nil {
			needInit = true
		}
	}
	if needInit {
		chunks = make([]model.ChunkState, threads)
		chunkSize := task.TotalSize / int64(threads)
		for i := 0; i < threads; i++ {
			start := int64(i) * chunkSize
			end := start + chunkSize - 1
			if i == threads-1 {
				end = task.TotalSize - 1
			}
			chunks[i] = model.ChunkState{
				TaskID:     task.ID,
				ChunkIndex: i,
				StartByte:  start,
				EndByte:    end,
			}
		}
		if err := e.db.SaveDownloadChunks(task.ID, chunks); err != nil {
			return err
		}
		f, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		if err := f.Truncate(task.TotalSize); err != nil {
			_ = f.Close()
			return err
		}
		_ = f.Close()
	}

	partFile, err := os.OpenFile(partPath, os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer partFile.Close()

	var totalDownloaded int64
	for _, c := range chunks {
		totalDownloaded += c.Downloaded
	}
	var downloadedAtomic atomic.Int64
	downloadedAtomic.Store(totalDownloaded)

	chunkCtx, cancelChunks := context.WithCancel(ctx)
	defer cancelChunks()

	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		prevBytes := downloadedAtomic.Load()
		prevTime := time.Now()
		for {
			select {
			case <-chunkCtx.Done():
				return
			case <-ticker.C:
				cur := downloadedAtomic.Load()
				now := time.Now()
				dt := now.Sub(prevTime).Seconds()
				speed := int64(0)
				if dt > 0 && cur >= prevBytes {
					speed = int64(float64(cur-prevBytes) / dt)
				}
				prevBytes = cur
				prevTime = now

				task.DownloadedSize = cur
				task.Speed = speed
				if task.TotalSize > 0 {
					task.Progress = float64(cur) / float64(task.TotalSize) * 100
					if task.Progress > 100 {
						task.Progress = 100
					}
					if speed > 0 && task.TotalSize > cur {
						task.ETA = (task.TotalSize - cur) / speed
					} else {
						task.ETA = 0
					}
				}
				onProgress(task)
			}
		}
	}()

	var wg sync.WaitGroup
	var firstErr error
	var errOnce sync.Once
	var dbMu sync.Mutex

	maxRetries := settings.MaxRetries
	if task.MaxRetries > 0 {
		maxRetries = task.MaxRetries
	}
	if maxRetries < 1 {
		maxRetries = 1
	}

	for idx := range chunks {
		c := chunks[idx]
		if c.Completed {
			continue
		}
		wg.Add(1)
		go func(chunk model.ChunkState) {
			defer wg.Done()
			var lastErr error
			for attempt := 0; attempt <= maxRetries; attempt++ {
				if chunkCtx.Err() != nil {
					return
				}
				if attempt > 0 {
					backoff := time.Duration(attempt) * 1500 * time.Millisecond
					select {
					case <-chunkCtx.Done():
						return
					case <-time.After(backoff):
					}
				}
				err := e.fetchChunk(chunkCtx, client, targetURL, partFile, &chunk, task, settings, taskLimiter, &downloadedAtomic, &dbMu)
				if err == nil {
					return
				}
				lastErr = err
			}
			if lastErr != nil && chunkCtx.Err() == nil {
				errOnce.Do(func() {
					firstErr = fmt.Errorf("chunk %d failed: %w", chunk.ChunkIndex, lastErr)
					cancelChunks()
				})
			}
		}(c)
	}

	wg.Wait()
	cancelChunks()
	<-progressDone

	task.DownloadedSize = downloadedAtomic.Load()
	task.Speed = 0
	task.ETA = 0
	if task.TotalSize > 0 {
		task.Progress = float64(task.DownloadedSize) / float64(task.TotalSize) * 100
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}
	if firstErr != nil {
		return firstErr
	}
	_ = e.db.DeleteDownloadChunks(task.ID)
	return nil
}

func (e *HTTPEngine) fetchChunk(
	ctx context.Context,
	client *http.Client,
	targetURL string,
	partFile *os.File,
	chunk *model.ChunkState,
	task *model.Task,
	settings model.Settings,
	taskLimiter *netutil.BandwidthLimiter,
	downloadedAtomic *atomic.Int64,
	dbMu *sync.Mutex,
) error {
	start := chunk.StartByte + chunk.Downloaded
	if start > chunk.EndByte {
		chunk.Completed = true
		dbMu.Lock()
		_ = e.db.UpdateDownloadChunkProgress(task.ID, chunk.ChunkIndex, chunk.Downloaded, true)
		dbMu.Unlock()
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	netutil.ApplyHeaders(req, task.Headers, settings.DefaultUserAgent)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, chunk.EndByte))

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusOK && start > 0 {
		return fmt.Errorf("server ignored Range header (returned 200)")
	}

	reader := netutil.NewRateLimitedReader(ctx, resp.Body, e.globalLimiter, taskLimiter)
	buf := make([]byte, 32*1024)
	writePos := start
	expectedEnd := chunk.EndByte
	lastFlush := time.Now()

	for {
		n, rerr := reader.Read(buf)
		if n > 0 {
			remaining := expectedEnd - writePos + 1
			if int64(n) > remaining {
				n = int(remaining)
			}
			if n > 0 {
				if _, werr := partFile.WriteAt(buf[:n], writePos); werr != nil {
					return werr
				}
				writePos += int64(n)
				chunk.Downloaded += int64(n)
				downloadedAtomic.Add(int64(n))

				if time.Since(lastFlush) > 2*time.Second {
					dbMu.Lock()
					_ = e.db.UpdateDownloadChunkProgress(task.ID, chunk.ChunkIndex, chunk.Downloaded, false)
					dbMu.Unlock()
					lastFlush = time.Now()
				}
			}
			if writePos > expectedEnd {
				break
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			dbMu.Lock()
			_ = e.db.UpdateDownloadChunkProgress(task.ID, chunk.ChunkIndex, chunk.Downloaded, false)
			dbMu.Unlock()
			return rerr
		}
	}

	if writePos <= expectedEnd {
		dbMu.Lock()
		_ = e.db.UpdateDownloadChunkProgress(task.ID, chunk.ChunkIndex, chunk.Downloaded, false)
		dbMu.Unlock()
		return fmt.Errorf("incomplete chunk: got %d of %d bytes", chunk.Downloaded, chunk.EndByte-chunk.StartByte+1)
	}

	chunk.Completed = true
	dbMu.Lock()
	_ = e.db.UpdateDownloadChunkProgress(task.ID, chunk.ChunkIndex, chunk.Downloaded, true)
	dbMu.Unlock()
	return nil
}

func (e *HTTPEngine) downloadSingle(
	ctx context.Context,
	client *http.Client,
	targetURL, partPath string,
	task *model.Task,
	settings model.Settings,
	taskLimiter *netutil.BandwidthLimiter,
	onProgress func(*model.Task),
) error {
	var existing int64
	if st, err := os.Stat(partPath); err == nil && task.SupportsRange {
		existing = st.Size()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	netutil.ApplyHeaders(req, task.Headers, settings.DefaultUserAgent)
	if existing > 0 && task.SupportsRange {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existing))
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}

	flags := os.O_CREATE | os.O_WRONLY
	if resp.StatusCode == http.StatusPartialContent && existing > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
		existing = 0
		if resp.ContentLength > 0 {
			task.TotalSize = resp.ContentLength
		}
	}

	out, err := os.OpenFile(partPath, flags, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()

	reader := netutil.NewRateLimitedReader(ctx, resp.Body, e.globalLimiter, taskLimiter)
	buf := make([]byte, 32*1024)
	downloaded := existing
	prevBytes := downloaded
	prevTime := time.Now()

	for {
		n, rerr := reader.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			downloaded += int64(n)
			if time.Since(prevTime) >= 400*time.Millisecond {
				dt := time.Since(prevTime).Seconds()
				speed := int64(float64(downloaded-prevBytes) / dt)
				prevBytes = downloaded
				prevTime = time.Now()
				task.DownloadedSize = downloaded
				task.Speed = speed
				if task.TotalSize > 0 {
					task.Progress = float64(downloaded) / float64(task.TotalSize) * 100
					if speed > 0 && task.TotalSize > downloaded {
						task.ETA = (task.TotalSize - downloaded) / speed
					}
				}
				onProgress(task)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			task.DownloadedSize = downloaded
			return rerr
		}
	}

	task.DownloadedSize = downloaded
	if task.TotalSize <= 0 {
		task.TotalSize = downloaded
	}
	task.Speed = 0
	task.ETA = 0
	task.Progress = 100
	return nil
}
