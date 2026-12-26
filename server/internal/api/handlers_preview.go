package api

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"dropdock/server/internal/fsops"
	"dropdock/server/internal/model"
	"dropdock/server/internal/tg"
)

const (
	defaultTextPreviewMaxBytes = 2 * 1024 * 1024
	hardTextPreviewMaxBytes    = 4 * 1024 * 1024
)

var (
	previewImageExts = map[string]string{
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".gif":  "image/gif",
		".webp": "image/webp",
		".svg":  "image/svg+xml",
		".bmp":  "image/bmp",
		".ico":  "image/x-icon",
		".avif": "image/avif",
	}
	previewVideoExts = map[string]string{
		".mp4":  "video/mp4",
		".m4v":  "video/mp4",
		".webm": "video/webm",
		".mov":  "video/quicktime",
		".mkv":  "video/x-matroska",
		".ts":   "video/mp2t",
		".m2ts": "video/mp2t",
		".avi":  "video/x-msvideo",
		".flv":  "video/x-flv",
		".wmv":  "video/x-ms-wmv",
		".ogv":  "video/ogg",
		".3gp":  "video/3gpp",
	}
	previewAudioExts = map[string]string{
		".mp3":  "audio/mpeg",
		".m4a":  "audio/mp4",
		".aac":  "audio/aac",
		".flac": "audio/flac",
		".ogg":  "audio/ogg",
		".opus": "audio/opus",
		".wav":  "audio/wav",
		".wma":  "audio/x-ms-wma",
	}
	previewMarkdownExts = map[string]bool{
		".md": true, ".markdown": true, ".mdx": true,
	}
	previewTextExts = map[string]bool{
		".txt": true, ".json": true, ".yaml": true, ".yml": true, ".toml": true,
		".xml": true, ".csv": true, ".tsv": true, ".log": true, ".ini": true,
		".conf": true, ".cfg": true, ".env": true, ".sh": true, ".bash": true,
		".zsh": true, ".ps1": true, ".bat": true, ".cmd": true, ".py": true,
		".go": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true,
		".tsx": true, ".jsx": true, ".kt": true, ".kts": true, ".java": true,
		".rs": true, ".c": true, ".h": true, ".cpp": true, ".hpp": true,
		".cs": true, ".php": true, ".rb": true, ".swift": true, ".sql": true,
		".css": true, ".scss": true, ".less": true, ".html": true, ".htm": true,
		".vue": true, ".svelte": true, ".properties": true, ".gradle": true,
		".srt": true, ".vtt": true, ".ass": true, ".nfo": true, ".m3u": true,
		".m3u8": true, ".gitignore": true, ".dockerfile": true,
	}
	previewTextFilenames = map[string]bool{
		"dockerfile": true, "makefile": true, "readme": true, "license": true,
		"changelog": true, ".env": true, ".gitignore": true, ".dockerignore": true,
	}
)

func classifyPreviewFile(name string) (kind string, mimeType string) {
	ext := strings.ToLower(filepath.Ext(name))
	if m, ok := previewImageExts[ext]; ok {
		return "image", m
	}
	if m, ok := previewVideoExts[ext]; ok {
		return "video", m
	}
	if m, ok := previewAudioExts[ext]; ok {
		return "audio", m
	}
	if ext == ".pdf" {
		return "pdf", "application/pdf"
	}
	if previewMarkdownExts[ext] {
		return "markdown", "text/markdown; charset=utf-8"
	}
	if previewTextExts[ext] || previewTextFilenames[strings.ToLower(filepath.Base(name))] {
		return "text", "text/plain; charset=utf-8"
	}
	if m := mime.TypeByExtension(ext); m != "" {
		return "unsupported", m
	}
	return "unsupported", "application/octet-stream"
}

func isBrowserPlayableVideo(ext string, info tg.MediaInfo) bool {
	ext = strings.ToLower(ext)
	if ext != ".mp4" && ext != ".m4v" && ext != ".webm" && ext != ".mov" {
		return false
	}
	if info.VideoCodec != "" {
		switch info.VideoCodec {
		case "h264", "avc1", "vp8", "vp9", "av1":
			if strings.Contains(info.PixFmt, "10") || strings.Contains(info.PixFmt, "12") {
				return false
			}
		default:
			return false
		}
	}
	if info.AudioCodec != "" {
		switch info.AudioCodec {
		case "aac", "mp3", "opus", "vorbis", "flac":
		default:
			return false
		}
	}
	return true
}

func (s *Server) handlePreviewMeta(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	root, ok := s.cfg.RootByID(q.Get("root"))
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	abs, cleanRel, err := fsops.ResolveInRoot(root.Path, q.Get("path"))
	if err != nil || cleanRel == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", "invalid file path")
		return
	}
	fi, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "STAT_FAILED", err.Error())
		return
	}
	if fi.IsDir() {
		writeError(w, http.StatusBadRequest, "IS_DIRECTORY", "cannot preview a directory")
		return
	}

	kind, mimeType := classifyPreviewFile(fi.Name())
	ext := strings.ToLower(filepath.Ext(fi.Name()))
	meta := model.PreviewMeta{
		Kind:            kind,
		Name:            fi.Name(),
		Ext:             ext,
		Mime:            mimeType,
		Size:            fi.Size(),
		BrowserPlayable: kind != "unsupported",
	}

	if kind == "text" || kind == "markdown" {
		meta.TextMaxBytes = defaultTextPreviewMaxBytes
	}

	if kind == "video" {
		ffmpegBin := ""
		ffprobeBin := ""
		if s.downloads != nil && s.downloads.FFmpeg() != nil {
			ffmpegBin = s.downloads.FFmpeg().BinPath()
			ffprobeBin = s.downloads.FFmpeg().ProbePath()
		}
		meta.CanTranscode = ffmpegBin != ""
		if ffprobeBin != "" {
			pctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			info, pErr := tg.ProbeMedia(pctx, ffprobeBin, abs)
			cancel()
			if pErr == nil {
				meta.DurationSec = info.DurationSec
				meta.Width = info.Width
				meta.Height = info.Height
				meta.VideoCodec = info.VideoCodec
				meta.AudioCodec = info.AudioCodec
				playable := isBrowserPlayableVideo(ext, info)
				meta.BrowserPlayable = playable
				meta.NeedsTranscode = !playable
			} else {
				playable := ext == ".mp4" || ext == ".m4v" || ext == ".webm"
				meta.BrowserPlayable = playable
				meta.NeedsTranscode = !playable
			}
		} else {
			playable := ext == ".mp4" || ext == ".m4v" || ext == ".webm"
			meta.BrowserPlayable = playable
			meta.NeedsTranscode = !playable
		}
	} else if kind == "audio" && s.downloads != nil && s.downloads.FFmpeg() != nil {
		if ffprobeBin := s.downloads.FFmpeg().ProbePath(); ffprobeBin != "" {
			pctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			if info, pErr := tg.ProbeMedia(pctx, ffprobeBin, abs); pErr == nil {
				meta.DurationSec = info.DurationSec
				meta.AudioCodec = info.AudioCodec
			}
			cancel()
		}
	}

	writeJSON(w, http.StatusOK, meta)
}

func (s *Server) handlePreviewFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	root, ok := s.cfg.RootByID(q.Get("root"))
	if !ok {
		writeError(w, http.StatusNotFound, "ROOT_NOT_FOUND", "unknown storage root")
		return
	}
	abs, cleanRel, err := fsops.ResolveInRoot(root.Path, q.Get("path"))
	if err != nil || cleanRel == "" {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", "invalid file path")
		return
	}
	fi, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "STAT_FAILED", err.Error())
		return
	}
	if fi.IsDir() {
		writeError(w, http.StatusBadRequest, "IS_DIRECTORY", "cannot preview a directory")
		return
	}

	// Mode 1: On-demand live fragmented-MP4 remux/transcode stream for MKV/TS/HEVC videos.
	if q.Get("transcode") == "1" || q.Get("transcode") == "true" {
		s.serveLiveVideoTranscode(w, r, abs, q.Get("start"))
		return
	}

	// Mode 2: Safe bounded UTF-8 text preview slice (prevents loading giant log files into browser/phone RAM).
	if rawMax := q.Get("max_bytes"); rawMax != "" {
		limit, _ := strconv.ParseInt(rawMax, 10, 64)
		if limit <= 0 {
			limit = defaultTextPreviewMaxBytes
		}
		if limit > hardTextPreviewMaxBytes {
			limit = hardTextPreviewMaxBytes
		}
		serveTextPreviewSlice(w, abs, fi.Size(), limit)
		return
	}

	// Mode 3: Native inline HTTP Range serving (206 Partial Content).
	f, err := os.Open(abs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "OPEN_FAILED", err.Error())
		return
	}
	defer f.Close()

	kind, mimeType := classifyPreviewFile(fi.Name())
	if mimeType != "" && kind != "unsupported" {
		w.Header().Set("Content-Type", mimeType)
	}
	w.Header().Set("Content-Disposition", contentDispositionInline(fi.Name()))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.EqualFold(filepath.Ext(fi.Name()), ".svg") {
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
	}
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

func (s *Server) serveLiveVideoTranscode(w http.ResponseWriter, r *http.Request, absPath, startRaw string) {
	if s.downloads == nil || s.downloads.FFmpeg() == nil {
		writeError(w, http.StatusServiceUnavailable, "FFMPEG_UNAVAILABLE", "ffmpeg is not configured")
		return
	}
	ffmpegBin := s.downloads.FFmpeg().BinPath()
	if ffmpegBin == "" {
		writeError(w, http.StatusServiceUnavailable, "FFMPEG_UNAVAILABLE", "ffmpeg binary not found")
		return
	}

	// Bound concurrent live transcode streams to protect VPS CPU.
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	case <-time.After(2 * time.Second):
		writeError(w, http.StatusTooManyRequests, "PREVIEW_BUSY", "too many concurrent live preview transcodes")
		return
	case <-r.Context().Done():
		return
	}

	startSec := 0.0
	if startRaw != "" {
		if v, err := strconv.ParseFloat(startRaw, 64); err == nil && v > 0 {
			startSec = v
		}
	}

	// Decide fast video-copy vs live H.264 transcode.
	copyVideo := false
	if ffprobeBin := s.downloads.FFmpeg().ProbePath(); ffprobeBin != "" {
		pctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		if info, err := tg.ProbeMedia(pctx, ffprobeBin, absPath); err == nil {
			isH264 := info.VideoCodec == "h264" || info.VideoCodec == "avc1"
			is8Bit := info.PixFmt == "yuv420p" || info.PixFmt == "yuvj420p"
			if isH264 && is8Bit {
				copyVideo = true
			}
		}
		cancel()
	}

	args := []string{"-hide_banner", "-loglevel", "error"}
	if startSec > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", startSec))
	}
	args = append(args, "-i", absPath, "-map", "0:v:0", "-map", "0:a:0?")
	if copyVideo {
		args = append(args, "-c:v", "copy")
	} else {
		args = append(args,
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-crf", "24",
			"-pix_fmt", "yuv420p",
			"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
		)
	}
	args = append(args,
		"-c:a", "aac",
		"-b:a", "160k",
		"-ac", "2",
		"-movflags", "frag_keyframe+empty_moov+default_base_moof",
		"-f", "mp4",
		"pipe:1",
	)

	cmd := exec.CommandContext(r.Context(), ffmpegBin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TRANSCODE_PIPE_FAILED", err.Error())
		return
	}
	if err := cmd.Start(); err != nil {
		writeError(w, http.StatusInternalServerError, "TRANSCODE_START_FAILED", err.Error())
		return
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	_, _ = io.Copy(w, stdout)
}

func serveTextPreviewSlice(w http.ResponseWriter, absPath string, totalSize, limit int64) {
	f, err := os.Open(absPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "OPEN_FAILED", err.Error())
		return
	}
	defer f.Close()

	buf := make([]byte, limit)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		writeError(w, http.StatusInternalServerError, "READ_FAILED", err.Error())
		return
	}
	data := buf[:n]
	truncated := totalSize > int64(n)
	if truncated {
		// Trim trailing incomplete UTF-8 rune sequence safely.
		for len(data) > 0 && !utf8.Valid(data[max(0, len(data)-4):]) {
			data = data[:len(data)-1]
		}
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Preview-Truncated", strconv.FormatBool(truncated))
	w.Header().Set("X-Total-Size", strconv.FormatInt(totalSize, 10))
	w.Header().Set("Access-Control-Expose-Headers", "X-Preview-Truncated, X-Total-Size")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func contentDispositionInline(filename string) string {
	asciiFallback := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' || r == ';' {
			return '_'
		}
		return r
	}, filename)
	if asciiFallback == "" {
		asciiFallback = "preview"
	}
	return fmt.Sprintf(`inline; filename="%s"; filename*=UTF-8''%s`, asciiFallback, url.PathEscape(filename))
}
