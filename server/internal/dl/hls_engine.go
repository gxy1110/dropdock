package dl

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dropdock/server/internal/model"
	"dropdock/server/internal/netutil"
)

type HLSEngine struct {
	tempDir       string
	ffmpeg        *FFmpeg
	globalLimiter *netutil.BandwidthLimiter
}

func NewHLSEngine(tempDir string, ff *FFmpeg, globalLimiter *netutil.BandwidthLimiter) *HLSEngine {
	return &HLSEngine{
		tempDir:       tempDir,
		ffmpeg:        ff,
		globalLimiter: globalLimiter,
	}
}

type hlsKey struct {
	Method string
	URI    string
	IV     []byte
}

type hlsSegment struct {
	Index      int
	Sequence   uint64
	URI        string
	Duration   float64
	Key        *hlsKey
	RangeStart int64
	RangeLen   int64
}

type hlsMediaPlaylist struct {
	InitURI  string
	Segments []hlsSegment
	IsFMP4   bool
}

func (e *HLSEngine) Download(ctx context.Context, task *model.Task, settings model.Settings, outputPath string, onProgress func(*model.Task)) error {
	proxyURL := task.ProxyURL
	if proxyURL == "" {
		proxyURL = settings.ProxyURL
	}
	client, err := netutil.NewHTTPClient(proxyURL, task.InsecureTLS, 60*time.Second)
	if err != nil {
		return err
	}

	var taskLimiter *netutil.BandwidthLimiter
	if task.SpeedLimit > 0 {
		taskLimiter = netutil.NewBandwidthLimiter(task.SpeedLimit)
	}

	playlistURL := task.SelectedVariant
	if playlistURL == "" {
		playlistURL = task.FinalURL
	}
	if playlistURL == "" {
		playlistURL = task.URL
	}

	body, resolvedURL, err := fetchPlaylistBody(ctx, client, playlistURL, task.Headers, settings.DefaultUserAgent)
	if err != nil {
		return fmt.Errorf("failed to fetch m3u8 playlist: %w", err)
	}

	// If Master playlist, pick selected variant (or best bandwidth) and optional audio rendition
	audioPlaylistURL := task.SelectedAudio
	if isMasterPlaylist(body) {
		bestVideo, bestAudio, err := selectMasterVariant(resolvedURL, body, task.SelectedVariant, task.SelectedAudio)
		if err != nil {
			return err
		}
		if audioPlaylistURL == "" {
			audioPlaylistURL = bestAudio
		}
		body, resolvedURL, err = fetchPlaylistBody(ctx, client, bestVideo, task.Headers, settings.DefaultUserAgent)
		if err != nil {
			return fmt.Errorf("failed to fetch selected variant playlist: %w", err)
		}
	}

	videoPL := parseMediaPlaylist(resolvedURL, body)
	if len(videoPL.Segments) == 0 {
		return fmt.Errorf("no segments found in m3u8 playlist")
	}

	var audioPL *hlsMediaPlaylist
	if audioPlaylistURL != "" {
		aBody, aResolved, aErr := fetchPlaylistBody(ctx, client, audioPlaylistURL, task.Headers, settings.DefaultUserAgent)
		if aErr == nil {
			parsed := parseMediaPlaylist(aResolved, aBody)
			if len(parsed.Segments) > 0 {
				audioPL = parsed
			}
		}
	}

	totalSegs := len(videoPL.Segments)
	if audioPL != nil {
		totalSegs += len(audioPL.Segments)
	}
	task.TotalSegments = totalSegs

	workDir := filepath.Join(e.tempDir, task.ID)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return err
	}

	var completedSegs atomic.Int64
	var failedSegs atomic.Int64
	var cleanedSegs atomic.Int64
	var downloadedBytes atomic.Int64

	// Progress ticker
	progressCtx, stopProgress := context.WithCancel(ctx)
	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		prevBytes := int64(0)
		prevTime := time.Now()
		for {
			select {
			case <-progressCtx.Done():
				return
			case <-ticker.C:
				curBytes := downloadedBytes.Load()
				curSegs := int(completedSegs.Load())
				now := time.Now()
				dt := now.Sub(prevTime).Seconds()
				speed := int64(0)
				if dt > 0 && curBytes >= prevBytes {
					speed = int64(float64(curBytes-prevBytes) / dt)
				}
				prevBytes = curBytes
				prevTime = now

				task.DownloadedSize = curBytes
				task.CompletedSegments = curSegs
				task.FailedSegments = int(failedSegs.Load())
				task.CleanedSegments = int(cleanedSegs.Load())
				task.Speed = speed
				if totalSegs > 0 {
					task.Progress = float64(curSegs) / float64(totalSegs) * 95.0 // Reserve 5% for ffmpeg merge
					if curSegs > 0 && speed > 0 {
						avgSegSize := float64(curBytes) / float64(curSegs)
						remBytes := avgSegSize * float64(totalSegs-curSegs)
						task.ETA = int64(remBytes / float64(speed))
					}
				}
				onProgress(task)
			}
		}
	}()

	videoFiles, err := e.downloadPlaylistSegments(
		ctx, client, workDir, "v", videoPL, task, settings, taskLimiter,
		&completedSegs, &failedSegs, &cleanedSegs, &downloadedBytes,
	)
	if err != nil {
		stopProgress()
		<-progressDone
		return err
	}

	var audioFiles []string
	if audioPL != nil {
		audioFiles, err = e.downloadPlaylistSegments(
			ctx, client, workDir, "a", audioPL, task, settings, taskLimiter,
			&completedSegs, &failedSegs, &cleanedSegs, &downloadedBytes,
		)
		if err != nil {
			stopProgress()
			<-progressDone
			return err
		}
	}

	stopProgress()
	<-progressDone

	// Merge & remux phase
	task.Status = model.StatusMerging
	task.Speed = 0
	task.ETA = 0
	task.Progress = 96
	task.CompletedSegments = int(completedSegs.Load())
	task.FailedSegments = int(failedSegs.Load())
	task.CleanedSegments = int(cleanedSegs.Load())
	task.DownloadedSize = downloadedBytes.Load()
	onProgress(task)

	mergedVideoPath := filepath.Join(workDir, "merged_video.bin")
	if err := concatFiles(videoFiles, mergedVideoPath); err != nil {
		return fmt.Errorf("failed to concatenate video segments: %w", err)
	}

	mergedAudioPath := ""
	if len(audioFiles) > 0 {
		mergedAudioPath = filepath.Join(workDir, "merged_audio.bin")
		if err := concatFiles(audioFiles, mergedAudioPath); err != nil {
			return fmt.Errorf("failed to concatenate audio segments: %w", err)
		}
	}

	outFmt := task.OutputFormat
	if outFmt == "" {
		outFmt = settings.DefaultStreamFormat
	}
	if outFmt == "" {
		outFmt = "mp4"
	}

	tempFinalPath := filepath.Join(workDir, "final."+outFmt)
	if err := e.ffmpeg.RemuxToContainer(ctx, mergedVideoPath, mergedAudioPath, tempFinalPath, outFmt, !videoPL.IsFMP4); err != nil {
		return err
	}

	if err := MoveOrCopyFile(tempFinalPath, outputPath); err != nil {
		return fmt.Errorf("failed to move merged video: %w", err)
	}

	if fi, err := os.Stat(outputPath); err == nil {
		task.TotalSize = fi.Size()
		task.DownloadedSize = fi.Size()
	}
	task.Progress = 100
	return nil
}

func (e *HLSEngine) downloadPlaylistSegments(
	ctx context.Context,
	client *http.Client,
	workDir, prefix string,
	pl *hlsMediaPlaylist,
	task *model.Task,
	settings model.Settings,
	taskLimiter *netutil.BandwidthLimiter,
	completedSegs, failedSegs, cleanedSegs, downloadedBytes *atomic.Int64,
) ([]string, error) {
	threads := task.Threads
	if threads < 1 {
		threads = settings.DefaultThreads
	}
	if threads < 1 {
		threads = 8
	}
	if threads > 32 {
		threads = 32
	}

	maxRetries := settings.MaxRetries
	if task.MaxRetries > 0 {
		maxRetries = task.MaxRetries
	}

	var initPath string
	if pl.InitURI != "" {
		initPath = filepath.Join(workDir, prefix+"_init.seg")
		if fi, err := os.Stat(initPath); err != nil || fi.Size() == 0 {
			raw, err := fetchBytesWithRetry(ctx, client, pl.InitURI, task.Headers, settings.DefaultUserAgent, 0, 0, maxRetries, e.globalLimiter, taskLimiter)
			if err != nil {
				return nil, fmt.Errorf("failed to download fMP4 init segment: %w", err)
			}
			if err := os.WriteFile(initPath, raw, 0o644); err != nil {
				return nil, err
			}
			downloadedBytes.Add(int64(len(raw)))
		}
	}

	// Thread-safe AES-128 key cache
	var keyMu sync.Mutex
	keyCache := make(map[string][]byte)
	getKey := func(uri string) ([]byte, error) {
		keyMu.Lock()
		if k, ok := keyCache[uri]; ok {
			keyMu.Unlock()
			return k, nil
		}
		keyMu.Unlock()

		raw, err := fetchBytesWithRetry(ctx, client, uri, task.Headers, settings.DefaultUserAgent, 0, 0, maxRetries, e.globalLimiter, taskLimiter)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch AES key: %w", err)
		}
		if len(raw) != 16 {
			return nil, fmt.Errorf("unexpected AES-128 key length %d", len(raw))
		}
		keyMu.Lock()
		keyCache[uri] = raw
		keyMu.Unlock()
		return raw, nil
	}

	segPaths := make([]string, len(pl.Segments))
	jobs := make(chan hlsSegment, len(pl.Segments))
	for _, seg := range pl.Segments {
		jobs <- seg
	}
	close(jobs)

	var wg sync.WaitGroup
	var firstFatal error
	var fatalOnce sync.Once

	segCtx, cancelSegs := context.WithCancel(ctx)
	defer cancelSegs()

	allowSkip := task.AllowSkipBadSegs
	maxBadRatio := settings.MaxBadSegRatio
	if maxBadRatio <= 0 {
		maxBadRatio = 0.05
	}

	for w := 0; w < threads; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seg := range jobs {
				if segCtx.Err() != nil {
					return
				}
				dest := filepath.Join(workDir, fmt.Sprintf("%s_%06d.seg", prefix, seg.Index))
				if fi, err := os.Stat(dest); err == nil && fi.Size() > 0 {
					segPaths[seg.Index] = dest
					downloadedBytes.Add(fi.Size())
					completedSegs.Add(1)
					continue
				}

				raw, err := fetchBytesWithRetry(segCtx, client, seg.URI, task.Headers, settings.DefaultUserAgent, seg.RangeStart, seg.RangeLen, maxRetries, e.globalLimiter, taskLimiter)
				if err != nil {
					if segCtx.Err() != nil {
						return
					}
					fCount := failedSegs.Add(1)
					if !allowSkip || float64(fCount)/float64(len(pl.Segments)) > maxBadRatio {
						fatalOnce.Do(func() {
							firstFatal = fmt.Errorf("segment #%d failed: %w", seg.Index, err)
							cancelSegs()
						})
						return
					}
					continue
				}

				// Decrypt AES-128 if encrypted
				if seg.Key != nil && strings.EqualFold(seg.Key.Method, "AES-128") && seg.Key.URI != "" {
					keyBytes, kErr := getKey(seg.Key.URI)
					if kErr != nil {
						fatalOnce.Do(func() {
							firstFatal = kErr
							cancelSegs()
						})
						return
					}
					iv := seg.Key.IV
					if len(iv) != 16 {
						iv = make([]byte, 16)
						binary.BigEndian.PutUint64(iv[8:], seg.Sequence)
					}
					decrypted, dErr := decryptAES128CBC(raw, keyBytes, iv)
					if dErr != nil {
						fatalOnce.Do(func() {
							firstFatal = fmt.Errorf("AES-128 decrypt failed on segment #%d: %w", seg.Index, dErr)
							cancelSegs()
						})
						return
					}
					raw = decrypted
				}

				// Strip disguised fake PNG/JPG/GIF/WebP/BMP headers before MPEG-TS sync byte 0x47
				if !pl.IsFMP4 {
					cleaned, wasCleaned := CleanDisguisedTS(raw)
					if wasCleaned {
						cleanedSegs.Add(1)
						raw = cleaned
					}
				}

				if err := os.WriteFile(dest, raw, 0o644); err != nil {
					fatalOnce.Do(func() {
						firstFatal = err
						cancelSegs()
					})
					return
				}

				segPaths[seg.Index] = dest
				downloadedBytes.Add(int64(len(raw)))
				completedSegs.Add(1)
			}
		}()
	}

	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if firstFatal != nil {
		return nil, firstFatal
	}

	var ordered []string
	if initPath != "" {
		ordered = append(ordered, initPath)
	}
	for _, p := range segPaths {
		if p != "" {
			ordered = append(ordered, p)
		}
	}
	if len(ordered) == 0 {
		return nil, fmt.Errorf("all segments failed to download")
	}
	return ordered, nil
}

func fetchPlaylistBody(ctx context.Context, client *http.Client, targetURL string, headers map[string]string, defaultUA string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", "", err
	}
	netutil.ApplyHeaders(req, headers, defaultUA)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("HTTP %d fetching playlist", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return "", "", err
	}
	return string(b), resp.Request.URL.String(), nil
}

func isMasterPlaylist(body string) bool {
	return strings.Contains(body, "#EXT-X-STREAM-INF:")
}

func selectMasterVariant(baseURL, body, preferredVideo, preferredAudio string) (videoURL, audioURL string, err error) {
	base, _ := url.Parse(baseURL)
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	type cand struct {
		url        string
		bandwidth  int64
		audioGroup string
	}
	var cands []cand
	audioGroups := make(map[string]string)

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "#EXT-X-MEDIA:") {
			attrs := parseHLSAttrs(strings.TrimPrefix(line, "#EXT-X-MEDIA:"))
			if strings.EqualFold(attrs["TYPE"], "AUDIO") && attrs["URI"] != "" {
				abs := resolveHLSURL(base, attrs["URI"])
				gid := attrs["GROUP-ID"]
				if _, exists := audioGroups[gid]; !exists || strings.EqualFold(attrs["DEFAULT"], "YES") {
					audioGroups[gid] = abs
				}
			}
		} else if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			attrs := parseHLSAttrs(strings.TrimPrefix(line, "#EXT-X-STREAM-INF:"))
			uri := ""
			for j := i + 1; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if t != "" && !strings.HasPrefix(t, "#") {
					uri = t
					i = j
					break
				}
			}
			if uri == "" {
				continue
			}
			bw, _ := strconv.ParseInt(attrs["BANDWIDTH"], 10, 64)
			cands = append(cands, cand{
				url:        resolveHLSURL(base, uri),
				bandwidth:  bw,
				audioGroup: attrs["AUDIO"],
			})
		}
	}

	if len(cands) == 0 {
		return "", "", fmt.Errorf("master playlist has no streams")
	}

	chosen := cands[0]
	if preferredVideo != "" {
		for _, c := range cands {
			if c.url == preferredVideo {
				chosen = c
				break
			}
		}
	} else {
		sort.Slice(cands, func(i, j int) bool { return cands[i].bandwidth > cands[j].bandwidth })
		chosen = cands[0]
	}

	audioURL = preferredAudio
	if audioURL == "" && chosen.audioGroup != "" {
		audioURL = audioGroups[chosen.audioGroup]
	}
	return chosen.url, audioURL, nil
}

func parseMediaPlaylist(baseURL, body string) *hlsMediaPlaylist {
	base, _ := url.Parse(baseURL)
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	pl := &hlsMediaPlaylist{}
	var mediaSeq uint64
	var curKey *hlsKey
	var nextDur float64
	var nextRangeStart int64
	var nextRangeLen int64
	var lastByteEnd int64

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "#EXT-X-MEDIA-SEQUENCE:"):
			v := strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-MEDIA-SEQUENCE:"))
			if n, err := strconv.ParseUint(v, 10, 64); err == nil {
				mediaSeq = n
			}
		case strings.HasPrefix(line, "#EXT-X-MAP:"):
			attrs := parseHLSAttrs(strings.TrimPrefix(line, "#EXT-X-MAP:"))
			if attrs["URI"] != "" {
				pl.InitURI = resolveHLSURL(base, attrs["URI"])
				pl.IsFMP4 = true
			}
		case strings.HasPrefix(line, "#EXT-X-KEY:"):
			attrs := parseHLSAttrs(strings.TrimPrefix(line, "#EXT-X-KEY:"))
			method := strings.ToUpper(attrs["METHOD"])
			if method == "NONE" || method == "" {
				curKey = nil
			} else {
				k := &hlsKey{
					Method: method,
					URI:    resolveHLSURL(base, attrs["URI"]),
				}
				if ivStr := strings.TrimSpace(attrs["IV"]); ivStr != "" {
					ivHex := strings.TrimPrefix(strings.TrimPrefix(ivStr, "0x"), "0X")
					if len(ivHex)%2 == 1 {
						ivHex = "0" + ivHex
					}
					if b, err := hex.DecodeString(ivHex); err == nil {
						if len(b) < 16 {
							pad := make([]byte, 16)
							copy(pad[16-len(b):], b)
							b = pad
						}
						k.IV = b[:16]
					}
				}
				curKey = k
			}
		case strings.HasPrefix(line, "#EXT-X-BYTERANGE:"):
			val := strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-BYTERANGE:"))
			parts := strings.SplitN(val, "@", 2)
			length, _ := strconv.ParseInt(parts[0], 10, 64)
			offset := lastByteEnd
			if len(parts) == 2 {
				offset, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			nextRangeStart = offset
			nextRangeLen = length
			lastByteEnd = offset + length
		case strings.HasPrefix(line, "#EXTINF:"):
			val := strings.TrimPrefix(line, "#EXTINF:")
			if idx := strings.IndexByte(val, ','); idx >= 0 {
				val = val[:idx]
			}
			nextDur, _ = strconv.ParseFloat(strings.TrimSpace(val), 64)
		case strings.HasPrefix(line, "#"):
			continue
		default:
			segURI := resolveHLSURL(base, line)
			if segURI == "" {
				continue
			}
			idx := len(pl.Segments)
			var keyCopy *hlsKey
			if curKey != nil {
				cp := *curKey
				keyCopy = &cp
			}
			pl.Segments = append(pl.Segments, hlsSegment{
				Index:      idx,
				Sequence:   mediaSeq + uint64(idx),
				URI:        segURI,
				Duration:   nextDur,
				Key:        keyCopy,
				RangeStart: nextRangeStart,
				RangeLen:   nextRangeLen,
			})
			nextDur = 0
			nextRangeStart = 0
			nextRangeLen = 0
		}
	}
	return pl
}

func parseHLSAttrs(s string) map[string]string {
	out := make(map[string]string)
	i, n := 0, len(s)
	for i < n {
		for i < n && (s[i] == ',' || s[i] == ' ') {
			i++
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq < 0 {
			break
		}
		k := strings.ToUpper(strings.TrimSpace(s[i : i+eq]))
		i += eq + 1
		if i >= n {
			break
		}
		var v string
		if s[i] == '"' {
			i++
			st := i
			for i < n && s[i] != '"' {
				i++
			}
			v = s[st:i]
			if i < n {
				i++
			}
		} else {
			st := i
			for i < n && s[i] != ',' {
				i++
			}
			v = strings.TrimSpace(s[st:i])
		}
		out[k] = v
	}
	return out
}

func resolveHLSURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	return u.String()
}

func decryptAES128CBC(ciphertext, key, iv []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return ciphertext, nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	// Truncate trailing garbage if not a multiple of 16 bytes
	rem := len(ciphertext) % aes.BlockSize
	if rem != 0 {
		ciphertext = ciphertext[:len(ciphertext)-rem]
	}
	if len(ciphertext) == 0 {
		return nil, fmt.Errorf("ciphertext shorter than AES block size")
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ciphertext)

	// Tolerant PKCS#7 unpadding
	padLen := int(plain[len(plain)-1])
	if padLen > 0 && padLen <= aes.BlockSize && padLen <= len(plain) {
		validPad := true
		for i := len(plain) - padLen; i < len(plain); i++ {
			if int(plain[i]) != padLen {
				validPad = false
				break
			}
		}
		if validPad {
			plain = plain[:len(plain)-padLen]
		}
	}
	return plain, nil
}

func fetchBytesWithRetry(
	ctx context.Context,
	client *http.Client,
	targetURL string,
	headers map[string]string,
	defaultUA string,
	rangeStart, rangeLen int64,
	maxRetries int,
	limiters ...*netutil.BandwidthLimiter,
) ([]byte, error) {
	if maxRetries < 1 {
		maxRetries = 1
	}
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 800 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return nil, err
		}
		netutil.ApplyHeaders(req, headers, defaultUA)
		if rangeLen > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", rangeStart, rangeStart+rangeLen-1))
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			resp.Body.Close()
			continue
		}
		r := netutil.NewRateLimitedReader(ctx, resp.Body, limiters...)
		var buf bytes.Buffer
		_, err = io.Copy(&buf, r)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		return buf.Bytes(), nil
	}
	return nil, lastErr
}

func concatFiles(inputs []string, output string) error {
	out, err := os.OpenFile(output, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()

	buf := make([]byte, 256*1024)
	for _, p := range inputs {
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		_, cerr := io.CopyBuffer(out, in, buf)
		in.Close()
		if cerr != nil {
			return cerr
		}
	}
	return nil
}

// MoveOrCopyFile moves src to dst, falling back to streaming copy + delete across filesystems.
func MoveOrCopyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		in.Close()
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	in.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	_ = os.Remove(src)
	return nil
}
