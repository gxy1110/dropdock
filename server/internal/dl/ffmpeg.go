package dl

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"dropdock/server/internal/model"
)

type FFmpeg struct {
	configuredPath string
	dataDir        string
}

func NewFFmpeg(configuredPath, dataDir string) *FFmpeg {
	return &FFmpeg{
		configuredPath: configuredPath,
		dataDir:        dataDir,
	}
}

func (f *FFmpeg) BinPath() string {
	if f.configuredPath != "" {
		if _, err := os.Stat(f.configuredPath); err == nil {
			return f.configuredPath
		}
	}
	localBin := filepath.Join(f.dataDir, "bin", "ffmpeg")
	if _, err := os.Stat(localBin); err == nil {
		return localBin
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return ""
}

func (f *FFmpeg) ProbePath() string {
	if bin := f.BinPath(); bin != "" {
		dir := filepath.Dir(bin)
		for _, name := range []string{"ffprobe", "ffprobe.exe"} {
			cand := filepath.Join(dir, name)
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	for _, name := range []string{"ffprobe", "ffprobe.exe"} {
		localBin := filepath.Join(f.dataDir, "bin", name)
		if _, err := os.Stat(localBin); err == nil {
			return localBin
		}
	}
	if p, err := exec.LookPath("ffprobe"); err == nil {
		return p
	}
	return ""
}

func (f *FFmpeg) Status(ctx context.Context) model.ToolStatus {
	bin := f.BinPath()
	if bin == "" {
		return model.ToolStatus{Name: "ffmpeg", Available: false}
	}
	out, err := exec.CommandContext(ctx, bin, "-version").CombinedOutput()
	if err != nil {
		return model.ToolStatus{Name: "ffmpeg", Available: false, Path: bin}
	}
	firstLine := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
	return model.ToolStatus{
		Name:      "ffmpeg",
		Available: true,
		Path:      bin,
		Version:   strings.TrimSpace(firstLine),
	}
}

// RemuxToContainer losslessly packages concatenated video (and optional separate audio)
// into MP4, MKV, or TS without re-encoding.
func (f *FFmpeg) RemuxToContainer(ctx context.Context, videoInput, audioInput, outputPath, format string, isTS bool) error {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "mp4"
	}

	// If user requested raw .ts and input is already a single TS without separate audio, copy directly
	if format == "ts" && isTS && audioInput == "" {
		return MoveOrCopyFile(videoInput, outputPath)
	}

	bin := f.BinPath()
	if bin == "" {
		return fmt.Errorf("ffmpeg not found: install ffmpeg to remux streams to %s", format)
	}

	run := func(extraArgs []string) error {
		args := []string{"-y", "-hide_banner", "-loglevel", "error"}
		if isTS {
			args = append(args, "-fflags", "+genpts+discardcorrupt")
		}
		args = append(args, "-i", videoInput)
		if audioInput != "" {
			args = append(args, "-i", audioInput)
			args = append(args, "-map", "0:v:0", "-map", "1:a:0")
		}
		args = append(args, "-c", "copy")
		args = append(args, extraArgs...)
		args = append(args, outputPath)

		cmd := exec.CommandContext(ctx, bin, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("ffmpeg failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
		}
		return nil
	}

	switch format {
	case "mp4":
		if isTS && audioInput == "" {
			// Try with aac_adtstoasc first (standard for MPEG-TS -> MP4), fallback without if audio is not ADTS AAC
			if err := run([]string{"-bsf:a", "aac_adtstoasc", "-movflags", "+faststart"}); err != nil {
				return run([]string{"-movflags", "+faststart"})
			}
			return nil
		}
		return run([]string{"-movflags", "+faststart"})
	case "mkv":
		return run(nil)
	default:
		return run(nil)
	}
}
