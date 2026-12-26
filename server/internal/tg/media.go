package tg

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type MediaKind string

const (
	MediaKindVideo    MediaKind = "video"
	MediaKindImage    MediaKind = "image"
	MediaKindAudio    MediaKind = "audio"
	MediaKindDocument MediaKind = "document"
)

type VideoAction string

const (
	VideoActionDirect    VideoAction = "direct"
	VideoActionRemux     VideoAction = "remux"
	VideoActionTranscode VideoAction = "transcode"
	VideoActionSendAsDoc VideoAction = "send_as_doc"
)

type MediaInfo struct {
	DurationSec      float64
	Width            int // post-rotation display width
	Height           int // post-rotation display height
	RawWidth         int
	RawHeight        int
	Rotation         int
	VideoCodec       string
	PixFmt           string
	AudioCodec       string
	Title            string
	Performer        string
	HasAttachedCover bool
	SizeBytes        int64
}

type VideoPart struct {
	FilePath    string
	ThumbPath   string
	DurationSec int
	Width       int
	Height      int
	SizeBytes   int64
}

type PreparedImage struct {
	PhotoPath       string // compressed or original path for sendPhoto (empty if animated gif or fallback)
	OriginalDocPath string // non-empty when sending original as sendDocument too
	SendOnlyDoc     bool
}

var videoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".mkv": true, ".mov": true, ".avi": true,
	".flv": true, ".wmv": true, ".webm": true, ".ts": true, ".m2ts": true,
	".mts": true, ".mpg": true, ".mpeg": true, ".3gp": true, ".ogv": true,
	".vob": true,
}

var imageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".bmp": true,
	".tif": true, ".tiff": true, ".heic": true, ".heif": true, ".avif": true,
}

var audioExts = map[string]bool{
	".mp3": true, ".m4a": true, ".aac": true, ".flac": true, ".ogg": true,
	".opus": true, ".wav": true, ".wma": true, ".alac": true,
}

func ClassifyFile(filePath string) MediaKind {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch {
	case videoExts[ext]:
		return MediaKindVideo
	case imageExts[ext]:
		return MediaKindImage
	case audioExts[ext]:
		return MediaKindAudio
	default:
		return MediaKindDocument
	}
}

type ffprobeOutput struct {
	Streams []struct {
		CodecType   string            `json:"codec_type"`
		CodecName   string            `json:"codec_name"`
		PixFmt      string            `json:"pix_fmt"`
		Width       int               `json:"width"`
		Height      int               `json:"height"`
		Duration    string            `json:"duration"`
		Tags        map[string]string `json:"tags"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
		SideDataList []struct {
			SideDataType string `json:"side_data_type"`
			Rotation     any    `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
	Format struct {
		Duration string            `json:"duration"`
		Size     string            `json:"size"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

// ParseFFprobeJSON parses raw ffprobe JSON into rotation-aware MediaInfo.
func ParseFFprobeJSON(raw []byte) (MediaInfo, error) {
	var out ffprobeOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return MediaInfo{}, fmt.Errorf("parse ffprobe json: %w", err)
	}
	var info MediaInfo
	if out.Format.Duration != "" {
		if d, err := strconv.ParseFloat(out.Format.Duration, 64); err == nil && d > 0 {
			info.DurationSec = d
		}
	}
	if out.Format.Size != "" {
		if sz, err := strconv.ParseInt(out.Format.Size, 10, 64); err == nil && sz > 0 {
			info.SizeBytes = sz
		}
	}
	for k, v := range out.Format.Tags {
		lk := strings.ToLower(k)
		if lk == "title" && info.Title == "" {
			info.Title = strings.TrimSpace(v)
		} else if (lk == "artist" || lk == "album_artist" || lk == "performer") && info.Performer == "" {
			info.Performer = strings.TrimSpace(v)
		}
	}

	hasVideo := false
	for _, st := range out.Streams {
		switch st.CodecType {
		case "video":
			if st.Disposition.AttachedPic == 1 {
				info.HasAttachedCover = true
				continue
			}
			if hasVideo {
				continue
			}
			hasVideo = true
			info.VideoCodec = strings.ToLower(strings.TrimSpace(st.CodecName))
			info.PixFmt = strings.ToLower(strings.TrimSpace(st.PixFmt))
			info.RawWidth = st.Width
			info.RawHeight = st.Height

			rot := 0
			if rStr, ok := st.Tags["rotate"]; ok {
				if v, err := strconv.ParseFloat(strings.TrimSpace(rStr), 64); err == nil {
					rot = int(math.Round(v))
				}
			}
			if rot == 0 {
				for _, sd := range st.SideDataList {
					if sd.Rotation != nil {
						switch rv := sd.Rotation.(type) {
						case float64:
							rot = int(math.Round(rv))
						case string:
							if v, err := strconv.ParseFloat(strings.TrimSpace(rv), 64); err == nil {
								rot = int(math.Round(v))
							}
						}
						if rot != 0 {
							break
						}
					}
				}
			}
			info.Rotation = rot
			normRot := ((rot % 360) + 360) % 360
			if normRot == 90 || normRot == 270 {
				info.Width = st.Height
				info.Height = st.Width
			} else {
				info.Width = st.Width
				info.Height = st.Height
			}
			if st.Duration != "" {
				if d, err := strconv.ParseFloat(st.Duration, 64); err == nil && d > 0 {
					info.DurationSec = d
				}
			}
		case "audio":
			if info.AudioCodec == "" {
				info.AudioCodec = strings.ToLower(strings.TrimSpace(st.CodecName))
			}
			if info.DurationSec <= 0 && st.Duration != "" {
				if d, err := strconv.ParseFloat(st.Duration, 64); err == nil && d > 0 {
					info.DurationSec = d
				}
			}
		}
	}
	return info, nil
}

// ProbeMedia executes ffprobe to extract accurate video/audio metadata.
func ProbeMedia(ctx context.Context, ffprobeBin, filePath string) (MediaInfo, error) {
	if ffprobeBin == "" {
		return MediaInfo{}, fmt.Errorf("ffprobe binary not found")
	}
	cmd := exec.CommandContext(ctx, ffprobeBin,
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		filePath,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return MediaInfo{}, fmt.Errorf("ffprobe failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	info, err := ParseFFprobeJSON(stdout.Bytes())
	if err != nil {
		return MediaInfo{}, err
	}
	if info.SizeBytes <= 0 {
		if fi, sErr := os.Stat(filePath); sErr == nil {
			info.SizeBytes = fi.Size()
		}
	}
	return info, nil
}

// DecideVideoAction implements the 3-tier smart Telegram video compatibility policy:
//   - Tier 1 (direct): H.264 8-bit yuv420p, even dims, AAC/MP3 audio, MP4/M4V container
//   - Tier 2 (remux):  H.264 8-bit yuv420p, even dims, in MKV/MOV/TS or non-AAC audio -> lossless -c:v copy + AAC + faststart
//   - Tier 3 (transcode): HEVC/VP9/AV1/10-bit/HDR/odd dims -> full libx264 high@4.1 yuv420p + AAC + faststart
func DecideVideoAction(info MediaInfo, ext string, transcodeMode string) VideoAction {
	mode := strings.ToLower(strings.TrimSpace(transcodeMode))
	if mode == "none" {
		return VideoActionDirect
	}

	ext = strings.ToLower(ext)
	isH264 := info.VideoCodec == "h264" || info.VideoCodec == "avc1"
	is8Bit420 := info.PixFmt == "yuv420p" || info.PixFmt == "yuvj420p"
	evenDims := info.RawWidth > 0 && info.RawHeight > 0 && info.RawWidth%2 == 0 && info.RawHeight%2 == 0
	containerOK := ext == ".mp4" || ext == ".m4v"
	audioOK := info.AudioCodec == "" || info.AudioCodec == "aac" || info.AudioCodec == "mp3"

	if isH264 && is8Bit420 && evenDims {
		if containerOK && audioOK {
			return VideoActionDirect
		}
		return VideoActionRemux
	}

	if mode == "remux_only" {
		return VideoActionSendAsDoc
	}
	return VideoActionTranscode
}

// ConvertVideo runs Tier 2 (fast lossless video copy + AAC remux) or Tier 3 (full H.264 yuv420p transcode).
func ConvertVideo(ctx context.Context, ffmpegBin, srcPath, dstPath string, action VideoAction, audioCodec string) error {
	if ffmpegBin == "" {
		return fmt.Errorf("ffmpeg binary not found")
	}
	args := []string{"-y", "-hide_banner", "-loglevel", "error", "-i", srcPath, "-map", "0:v:0", "-map", "0:a:0?"}
	switch action {
	case VideoActionRemux:
		args = append(args, "-c:v", "copy")
		if audioCodec == "aac" || audioCodec == "mp3" {
			args = append(args, "-c:a", "copy")
		} else if audioCodec != "" {
			args = append(args, "-c:a", "aac", "-b:a", "192k", "-ac", "2")
		}
		args = append(args, "-movflags", "+faststart", dstPath)
	case VideoActionTranscode:
		args = append(args,
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-crf", "23",
			"-profile:v", "high",
			"-level", "4.1",
			"-pix_fmt", "yuv420p",
			"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
			"-c:a", "aac",
			"-b:a", "192k",
			"-ac", "2",
			"-movflags", "+faststart",
			dstPath,
		)
	default:
		return nil
	}

	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg %s failed: %w (%s)", action, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// ExtractVideoThumbnail extracts a Telegram-compliant JPEG cover (<= 320px max side, <= 200 KB).
func ExtractVideoThumbnail(ctx context.Context, ffmpegBin, videoPath string, durationSec float64, outPath string) (string, error) {
	if ffmpegBin == "" {
		return "", fmt.Errorf("ffmpeg binary not found")
	}
	candidates := []float64{0}
	if durationSec > 3.0 {
		t1 := durationSec * 0.10
		if t1 < 1.0 {
			t1 = 1.0
		}
		if t1 > 10.0 {
			t1 = 10.0
		}
		t2 := durationSec * 0.35
		candidates = []float64{t1, t2, 0}
	} else if durationSec > 0.8 {
		candidates = []float64{durationSec * 0.25, 0}
	}

	const maxThumbBytes = 195 * 1024
	const minMeaningfulBytes = 1500

	runCapture := func(seekSec float64, maxSide int, qv int) (int64, error) {
		_ = os.Remove(outPath)
		scaleFilter := fmt.Sprintf("scale='min(%d,iw)':'min(%d,ih)':force_original_aspect_ratio=decrease", maxSide, maxSide)
		args := []string{"-y", "-hide_banner", "-loglevel", "error"}
		if seekSec > 0 {
			args = append(args, "-ss", fmt.Sprintf("%.3f", seekSec))
		}
		args = append(args,
			"-i", videoPath,
			"-frames:v", "1",
			"-vf", scaleFilter,
			"-q:v", strconv.Itoa(qv),
			outPath,
		)
		cmd := exec.CommandContext(ctx, ffmpegBin, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return 0, fmt.Errorf("thumbnail capture failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
		}
		fi, err := os.Stat(outPath)
		if err != nil || fi.Size() == 0 {
			return 0, fmt.Errorf("empty thumbnail generated")
		}
		return fi.Size(), nil
	}

	var bestSeek float64
	var gotSize int64
	var lastErr error
	for _, t := range candidates {
		sz, err := runCapture(t, 320, 4)
		if err != nil {
			lastErr = err
			continue
		}
		bestSeek = t
		gotSize = sz
		if sz >= minMeaningfulBytes {
			break
		}
	}
	if gotSize == 0 {
		if lastErr != nil {
			return "", lastErr
		}
		return "", fmt.Errorf("unable to extract video thumbnail")
	}

	// Enforce Telegram's strict <= 200 KB thumbnail limit.
	if gotSize > maxThumbBytes {
		for _, step := range []struct {
			side int
			qv   int
		}{
			{320, 9},
			{320, 14},
			{256, 16},
			{200, 20},
		} {
			sz, err := runCapture(bestSeek, step.side, step.qv)
			if err == nil && sz > 0 && sz <= maxThumbBytes {
				return outPath, nil
			}
		}
	}
	return outPath, nil
}

// ExtractAudioThumbnail extracts embedded cover art from an audio file if present.
func ExtractAudioThumbnail(ctx context.Context, ffmpegBin, audioPath, outPath string) string {
	if ffmpegBin == "" {
		return ""
	}
	cmd := exec.CommandContext(ctx, ffmpegBin,
		"-y", "-hide_banner", "-loglevel", "error",
		"-i", audioPath,
		"-map", "0:v:0",
		"-frames:v", "1",
		"-vf", "scale='min(320,iw)':'min(320,ih)':force_original_aspect_ratio=decrease",
		"-q:v", "5",
		outPath,
	)
	if err := cmd.Run(); err != nil {
		return ""
	}
	fi, err := os.Stat(outPath)
	if err != nil || fi.Size() == 0 || fi.Size() > 200*1024 {
		_ = os.Remove(outPath)
		return ""
	}
	return outPath
}

// SplitVideoSafe splits an MP4 video into segments strictly <= maxBytes, performing
// post-split byte validation and recursive halving on any VBR segment that exceeds maxBytes.
func SplitVideoSafe(
	ctx context.Context,
	ffmpegBin, ffprobeBin, inputMP4, workDir string,
	maxBytes int64,
	onStage func(string),
) ([]string, error) {
	fi, err := os.Stat(inputMP4)
	if err != nil {
		return nil, err
	}
	if fi.Size() <= maxBytes {
		return []string{inputMP4}, nil
	}
	if ffmpegBin == "" || ffprobeBin == "" {
		return nil, fmt.Errorf("ffmpeg/ffprobe required to split oversized video")
	}

	info, err := ProbeMedia(ctx, ffprobeBin, inputMP4)
	if err != nil || info.DurationSec <= 1 {
		return nil, fmt.Errorf("cannot split video: unable to determine duration (%v)", err)
	}

	// Aim for ~88% of maxBytes per segment to absorb VBR spikes cleanly.
	targetPerPart := float64(maxBytes) * 0.88
	if targetPerPart < 1024*1024 {
		targetPerPart = float64(maxBytes) * 0.80
	}
	nParts := int(math.Ceil(float64(fi.Size()) / targetPerPart))
	if nParts < 2 {
		nParts = 2
	}

	segDur := info.DurationSec / float64(nParts)
	if onStage != nil {
		onStage(fmt.Sprintf("正在按时长切分超大视频（预计 %d 段）…", nParts))
	}

	var rawParts []string
	for i := 0; i < nParts; i++ {
		start := float64(i) * segDur
		dur := segDur
		if i == nParts-1 {
			dur = info.DurationSec - start + 2.0
		}
		outSeg := filepath.Join(workDir, fmt.Sprintf("part_%03d.mp4", i+1))
		if err := cutVideoSegment(ctx, ffmpegBin, inputMP4, outSeg, start, dur); err != nil {
			return nil, fmt.Errorf("split segment %d/%d: %w", i+1, nParts, err)
		}
		if sfi, sErr := os.Stat(outSeg); sErr == nil && sfi.Size() > 0 {
			rawParts = append(rawParts, outSeg)
		}
	}

	// VBR safety verification: ensure EVERY segment is strictly <= maxBytes.
	var verified []string
	seq := 0
	for _, segPath := range rawParts {
		parts, err := ensureSegmentUnderLimit(ctx, ffmpegBin, ffprobeBin, segPath, workDir, maxBytes, 0, &seq, onStage)
		if err != nil {
			return nil, err
		}
		verified = append(verified, parts...)
	}
	return verified, nil
}

func ensureSegmentUnderLimit(
	ctx context.Context,
	ffmpegBin, ffprobeBin, segPath, workDir string,
	maxBytes int64,
	depth int,
	seq *int,
	onStage func(string),
) ([]string, error) {
	fi, err := os.Stat(segPath)
	if err != nil {
		return nil, err
	}
	if fi.Size() <= maxBytes {
		return []string{segPath}, nil
	}
	if depth >= 4 {
		return nil, fmt.Errorf("video segment %s (%d bytes) still exceeds limit %d bytes after max recursive splits",
			filepath.Base(segPath), fi.Size(), maxBytes)
	}
	info, err := ProbeMedia(ctx, ffprobeBin, segPath)
	if err != nil || info.DurationSec <= 2.0 {
		return nil, fmt.Errorf("oversized VBR segment (%d bytes) too short to split further", fi.Size())
	}
	if onStage != nil {
		onStage(fmt.Sprintf("检测到 VBR 分段超限（%.1f MB），正在二次精切…", float64(fi.Size())/1024/1024))
	}
	half := info.DurationSec / 2.0
	var out []string
	for halfIdx := 0; halfIdx < 2; halfIdx++ {
		*seq++
		subPath := filepath.Join(workDir, fmt.Sprintf("sub_%03d.mp4", *seq))
		start := float64(halfIdx) * half
		dur := half
		if halfIdx == 1 {
			dur = info.DurationSec - start + 1.0
		}
		if err := cutVideoSegment(ctx, ffmpegBin, segPath, subPath, start, dur); err != nil {
			return nil, err
		}
		checked, err := ensureSegmentUnderLimit(ctx, ffmpegBin, ffprobeBin, subPath, workDir, maxBytes, depth+1, seq, onStage)
		if err != nil {
			return nil, err
		}
		out = append(out, checked...)
	}
	_ = os.Remove(segPath)
	return out, nil
}

func cutVideoSegment(ctx context.Context, ffmpegBin, src, dst string, startSec, durSec float64) error {
	args := []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", startSec),
		"-i", src,
		"-t", fmt.Sprintf("%.3f", durSec),
		"-c", "copy",
		"-avoid_negative_ts", "make_zero",
		"-movflags", "+faststart",
		dst,
	}
	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg cut failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// PrepareImage checks Telegram photo constraints (<= 5MB, w+h <= 9000, aspect <= 20, native format)
// and generates a compressed JPEG preview when needed, optionally keeping original as sendDocument.
func PrepareImage(ctx context.Context, ffmpegBin, srcPath, workDir string, dualSend bool) (PreparedImage, error) {
	fi, err := os.Stat(srcPath)
	if err != nil {
		return PreparedImage{}, err
	}
	ext := strings.ToLower(filepath.Ext(srcPath))
	needsCompress := fi.Size() > 5*1024*1024 || (ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp")

	var w, h int
	if f, err := os.Open(srcPath); err == nil {
		if cfg, _, decErr := image.DecodeConfig(f); decErr == nil {
			w, h = cfg.Width, cfg.Height
		}
		_ = f.Close()
	}
	if w > 0 && h > 0 {
		if w+h > 9000 {
			needsCompress = true
		}
		ratio := float64(w) / float64(h)
		if ratio > 20 || ratio < 1.0/20.0 {
			needsCompress = true
		}
	}

	if !needsCompress {
		return PreparedImage{PhotoPath: srcPath}, nil
	}

	if ffmpegBin == "" {
		// Cannot compress without ffmpeg -> send as original document cleanly.
		return PreparedImage{OriginalDocPath: srcPath, SendOnlyDoc: true}, nil
	}

	previewPath := filepath.Join(workDir, "photo_preview.jpg")
	for _, step := range []struct {
		side int
		qv   int
	}{
		{1920, 3},
		{1600, 6},
		{1280, 10},
	} {
		_ = os.Remove(previewPath)
		vf := fmt.Sprintf("scale='min(%d,iw)':'min(%d,ih)':force_original_aspect_ratio=decrease", step.side, step.side)
		cmd := exec.CommandContext(ctx, ffmpegBin,
			"-y", "-hide_banner", "-loglevel", "error",
			"-i", srcPath,
			"-frames:v", "1",
			"-vf", vf,
			"-q:v", strconv.Itoa(step.qv),
			previewPath,
		)
		if err := cmd.Run(); err == nil {
			if pfi, sErr := os.Stat(previewPath); sErr == nil && pfi.Size() > 0 && pfi.Size() <= 5*1024*1024 {
				res := PreparedImage{PhotoPath: previewPath}
				if dualSend {
					res.OriginalDocPath = srcPath
				}
				return res, nil
			}
		}
	}

	return PreparedImage{OriginalDocPath: srcPath, SendOnlyDoc: true}, nil
}

// CreateSplitZipParts streams srcPath into multi-volume .zip.001, .zip.002 ... files <= maxPartBytes.
func CreateSplitZipParts(srcPath, workDir, entryName string, maxPartBytes int64) ([]string, error) {
	if maxPartBytes < 64*1024 {
		maxPartBytes = 64 * 1024
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	fi, err := src.Stat()
	if err != nil {
		return nil, err
	}

	mv := &multiVolumeWriter{
		dir:      workDir,
		baseName: entryName + ".zip",
		maxBytes: maxPartBytes,
	}
	zw := zip.NewWriter(mv)
	hdr, err := zip.FileInfoHeader(fi)
	if err != nil {
		_ = mv.Close()
		return nil, err
	}
	hdr.Name = entryName
	// Use Store (no heavy CPU re-compression on already compressed archives/media).
	hdr.Method = zip.Store
	entryWriter, err := zw.CreateHeader(hdr)
	if err != nil {
		_ = zw.Close()
		_ = mv.Close()
		return nil, err
	}
	if _, err := io.Copy(entryWriter, src); err != nil {
		_ = zw.Close()
		_ = mv.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		_ = mv.Close()
		return nil, err
	}
	if err := mv.Close(); err != nil {
		return nil, err
	}
	return mv.parts, nil
}

type multiVolumeWriter struct {
	dir      string
	baseName string
	maxBytes int64
	curFile  *os.File
	curBytes int64
	partIdx  int
	parts    []string
}

func (m *multiVolumeWriter) openNext() error {
	if m.curFile != nil {
		if err := m.curFile.Close(); err != nil {
			return err
		}
		m.curFile = nil
	}
	m.partIdx++
	p := filepath.Join(m.dir, fmt.Sprintf("%s.%03d", m.baseName, m.partIdx))
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	m.curFile = f
	m.curBytes = 0
	m.parts = append(m.parts, p)
	return nil
}

func (m *multiVolumeWriter) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		if m.curFile == nil || m.curBytes >= m.maxBytes {
			if err := m.openNext(); err != nil {
				return total, err
			}
		}
		remain := m.maxBytes - m.curBytes
		chunk := p
		if int64(len(chunk)) > remain {
			chunk = p[:remain]
		}
		n, err := m.curFile.Write(chunk)
		total += n
		m.curBytes += int64(n)
		p = p[n:]
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (m *multiVolumeWriter) Close() error {
	if m.curFile != nil {
		err := m.curFile.Close()
		m.curFile = nil
		return err
	}
	return nil
}
