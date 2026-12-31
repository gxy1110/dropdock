package dl

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"dropdock/server/internal/model"
	"dropdock/server/internal/netutil"
	"dropdock/server/internal/sniffer"
	"dropdock/server/internal/storage"
)

type YTDLPEngine struct {
	configuredPath string
	dataDir        string
	tempDir        string
	ffmpeg         *FFmpeg
	db             *storage.DB
}

func NewYTDLPEngine(configuredPath, dataDir, tempDir string, ff *FFmpeg, db *storage.DB) *YTDLPEngine {
	return &YTDLPEngine{
		configuredPath: configuredPath,
		dataDir:        dataDir,
		tempDir:        tempDir,
		ffmpeg:         ff,
		db:             db,
	}
}

func (y *YTDLPEngine) BinPath() string {
	localBin := filepath.Join(y.dataDir, "bin", "yt-dlp")
	if runtime.GOOS == "windows" {
		localBin += ".exe"
	}
	if _, err := os.Stat(localBin); err == nil {
		return localBin
	}
	if y.configuredPath != "" {
		if _, err := os.Stat(y.configuredPath); err == nil {
			return y.configuredPath
		}
	}
	if p, err := exec.LookPath("yt-dlp"); err == nil {
		return p
	}
	return ""
}

func (y *YTDLPEngine) IsAvailable() bool {
	return y.BinPath() != ""
}

func (y *YTDLPEngine) Status(ctx context.Context) model.ToolStatus {
	bin := y.BinPath()
	if bin == "" {
		return model.ToolStatus{Name: "yt-dlp", Available: false}
	}
	out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput()
	if err != nil {
		return model.ToolStatus{Name: "yt-dlp", Available: false, Path: bin}
	}
	return model.ToolStatus{
		Name:      "yt-dlp",
		Available: true,
		Path:      bin,
		Version:   strings.TrimSpace(string(out)),
	}
}

func (y *YTDLPEngine) Update(ctx context.Context, proxyURL string) (string, error) {
	asset := "yt-dlp"
	switch runtime.GOOS {
	case "linux":
		if runtime.GOARCH == "arm64" {
			asset = "yt-dlp_linux_aarch64"
		} else if runtime.GOARCH == "amd64" {
			asset = "yt-dlp_linux"
		}
	case "windows":
		asset = "yt-dlp.exe"
	}
	dlURL := "https://github.com/yt-dlp/yt-dlp/releases/latest/download/" + asset
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "DropDock-Updater")
	client := &http.Client{}
	if proxyURL != "" {
		if pu, pErr := url.Parse(proxyURL); pErr == nil {
			client.Transport = &http.Transport{Proxy: http.ProxyURL(pu)}
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download yt-dlp failed: HTTP %d", resp.StatusCode)
	}

	destDir := filepath.Join(y.dataDir, "bin")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(destDir, "yt-dlp")
	if runtime.GOOS == "windows" {
		dest += ".exe"
	}
	tmp := dest + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	_ = f.Close()
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	_ = os.Chmod(dest, 0o755)
	st := y.Status(ctx)
	return st.Version, nil
}

func (y *YTDLPEngine) findMatchingCookie(targetURL string) string {
	u, err := url.Parse(targetURL)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	cookies, err := y.db.ListSiteCookies()
	if err != nil {
		return ""
	}
	var fallback string
	for _, c := range cookies {
		dom := strings.ToLower(strings.TrimSpace(c.Domain))
		if dom == "" || dom == "*" || dom == "all" {
			if fallback == "" {
				fallback = c.FilePath
			}
			continue
		}
		dom = strings.TrimPrefix(dom, ".")
		if host == dom || strings.HasSuffix(host, "."+dom) {
			if _, err := os.Stat(c.FilePath); err == nil {
				return c.FilePath
			}
		}
	}
	if fallback != "" {
		if _, err := os.Stat(fallback); err == nil {
			return fallback
		}
	}
	return ""
}

type ytdlpJSON struct {
	Title     string        `json:"title"`
	Ext       string        `json:"ext"`
	Duration  float64       `json:"duration"`
	Thumbnail string        `json:"thumbnail"`
	Filesize  int64         `json:"filesize_approx"`
	Formats   []ytdlpFormat `json:"formats"`
}

type ytdlpFormat struct {
	FormatID   string  `json:"format_id"`
	FormatNote string  `json:"format_note"`
	Ext        string  `json:"ext"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	VCodec     string  `json:"vcodec"`
	ACodec     string  `json:"acodec"`
	Filesize   int64   `json:"filesize"`
	ApproxSize int64   `json:"filesize_approx"`
	TBR        float64 `json:"tbr"`
}

func (y *YTDLPEngine) resolveCookieFile(targetURL, cookieID string) string {
	cid := strings.TrimSpace(cookieID)
	if strings.EqualFold(cid, "none") {
		return ""
	}
	if cid != "" {
		if c, err := y.db.GetSiteCookie(cid); err == nil && c.FilePath != "" {
			if _, err := os.Stat(c.FilePath); err == nil {
				return c.FilePath
			}
		}
		return ""
	}
	return y.findMatchingCookie(targetURL)
}

func (y *YTDLPEngine) Probe(ctx context.Context, targetURL string, opts sniffer.YTDLPProbeOptions) (*model.ProbeResult, error) {
	bin := y.BinPath()
	if bin == "" {
		return nil, fmt.Errorf("yt-dlp not available")
	}

	extraArgs, err := netutil.ParseAndValidateYTDLPArgs(opts.YTDLPExtraArgs)
	if err != nil {
		return nil, err
	}

	args := []string{"--dump-single-json", "--no-playlist", "--no-warnings"}
	if opts.ProxyURL != "" {
		args = append(args, "--proxy", opts.ProxyURL)
	}
	if opts.InsecureTLS {
		args = append(args, "--no-check-certificates")
	}
	if cookieFile := y.resolveCookieFile(targetURL, opts.CookieID); cookieFile != "" {
		args = append(args, "--cookies", cookieFile)
	}
	for k, v := range opts.Headers {
		args = append(args, "--add-header", fmt.Sprintf("%s:%s", k, v))
	}
	if len(extraArgs) > 0 {
		args = append(args, extraArgs...)
	}
	args = append(args, targetURL)

	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("yt-dlp probe error: %s", strings.TrimSpace(stderr.String()))
	}

	var info ytdlpJSON
	if err := json.Unmarshal(stdout.Bytes(), &info); err != nil {
		return nil, err
	}

	var variants []model.StreamVariant
	variants = append(variants, model.StreamVariant{
		ID:    "bestvideo+bestaudio/best",
		Label: "最佳画质 + 音质 (自动合并 MP4)",
		Ext:   ".mp4",
	})

	bestByHeight := make(map[int]ytdlpFormat)
	for _, f := range info.Formats {
		if f.Height > 0 && f.VCodec != "none" && f.VCodec != "" {
			prev, ok := bestByHeight[f.Height]
			if !ok || f.TBR > prev.TBR {
				bestByHeight[f.Height] = f
			}
		}
	}
	var heights []int
	for h := range bestByHeight {
		heights = append(heights, h)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(heights)))
	for _, h := range heights {
		f := bestByHeight[h]
		sz := f.Filesize
		if sz == 0 {
			sz = f.ApproxSize
		}
		res := fmt.Sprintf("%dp", h)
		if f.Width > 0 {
			res = fmt.Sprintf("%dx%d (%dp)", f.Width, h, h)
		}
		fmtExpr := fmt.Sprintf("bestvideo[height<=%d]+bestaudio/best[height<=%d]", h, h)
		variants = append(variants, model.StreamVariant{
			ID:         fmtExpr,
			Label:      res,
			Resolution: fmt.Sprintf("%dp", h),
			FileSize:   sz,
			Ext:        ".mp4",
		})
	}
	variants = append(variants, model.StreamVariant{
		ID:      "bestaudio/best",
		Label:   "仅提取音频 (最佳音质)",
		Ext:     ".m4a",
		IsAudio: true,
	})

	title := sniffer.SanitizeFilename(info.Title)
	if title == "" {
		title = "video"
	}

	return &model.ProbeResult{
		URL:             targetURL,
		FinalURL:        targetURL,
		Engine:          model.EngineYTDLP,
		Kind:            "ytdlp",
		Title:           info.Title,
		Filename:        title + ".mp4",
		SuggestedExt:    ".mp4",
		MimeType:        "video/mp4",
		DetectionSource: "ytdlp",
		Category:        "Videos",
		Duration:        info.Duration,
		Thumbnail:       info.Thumbnail,
		TotalSize:       info.Filesize,
		Variants:        variants,
	}, nil
}

var reYTDLPProgress = regexp.MustCompile(`SDPROG\|([^|]*)\|([^|]*)\|([^|]*)\|([^|]*)`)

func (y *YTDLPEngine) Download(ctx context.Context, task *model.Task, settings model.Settings, outputPath string, onProgress func(*model.Task)) error {
	bin := y.BinPath()
	if bin == "" {
		return fmt.Errorf("yt-dlp is not installed")
	}

	workDir := filepath.Join(y.tempDir, task.ID)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return err
	}

	outTemplate := filepath.Join(workDir, "media.%(ext)s")
	outFmt := task.OutputFormat
	if outFmt == "" {
		outFmt = settings.DefaultStreamFormat
	}
	if outFmt == "" {
		outFmt = "mp4"
	}

	fmtSelector := task.YTDLPFormat
	if fmtSelector == "" {
		fmtSelector = task.SelectedVariant
	}
	if fmtSelector == "" {
		fmtSelector = "bestvideo+bestaudio/best"
	}

	extraArgs, err := netutil.ParseAndValidateYTDLPArgs(task.YTDLPExtraArgs)
	if err != nil {
		return err
	}

	args := []string{
		"--no-playlist",
		"--newline",
		"--progress-template", "SDPROG|%(progress.downloaded_bytes)s|%(progress.total_bytes)s|%(progress.total_bytes_estimate)s|%(progress.speed)s",
		"-f", fmtSelector,
		"-o", outTemplate,
	}

	extractAudio := netutil.HasCLIFlag(extraArgs, "-x", "--extract-audio")
	hasMergeFmt := netutil.HasCLIFlag(extraArgs, "--merge-output-format")
	if fmtSelector != "bestaudio/best" && !extractAudio && !hasMergeFmt {
		args = append(args, "--merge-output-format", outFmt)
	}
	if ffBin := y.ffmpeg.BinPath(); ffBin != "" {
		args = append(args, "--ffmpeg-location", filepath.Dir(ffBin))
	}
	proxyURL := task.ProxyURL
	if proxyURL == "" {
		proxyURL = settings.ProxyURL
	}
	if proxyURL != "" {
		args = append(args, "--proxy", proxyURL)
	}
	if task.InsecureTLS {
		args = append(args, "--no-check-certificates")
	}
	if cookieFile := y.resolveCookieFile(task.URL, task.CookieID); cookieFile != "" {
		args = append(args, "--cookies", cookieFile)
	}
	speedLim := task.SpeedLimit
	if speedLim <= 0 {
		speedLim = settings.GlobalSpeedLimit
	}
	if speedLim > 0 {
		args = append(args, "-r", strconv.FormatInt(speedLim, 10))
	}
	threads := task.Threads
	if threads < 1 {
		threads = settings.DefaultThreads
	}
	if threads > 1 {
		args = append(args, "-N", strconv.Itoa(minInt(threads, 16)))
	}
	retries := task.MaxRetries
	if retries <= 0 {
		retries = settings.MaxRetries
	}
	if retries > 0 && !netutil.HasCLIFlag(extraArgs, "-R", "--retries") {
		args = append(args, "--retries", strconv.Itoa(retries), "--fragment-retries", strconv.Itoa(retries))
	}
	for k, v := range task.Headers {
		args = append(args, "--add-header", fmt.Sprintf("%s:%s", k, v))
	}
	if len(extraArgs) > 0 {
		args = append(args, extraArgs...)
	}
	args = append(args, task.URL)

	cmd := exec.CommandContext(ctx, bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return err
	}

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		if m := reYTDLPProgress.FindStringSubmatch(line); len(m) == 5 {
			dl := parseFloatInt(m[1])
			tot := parseFloatInt(m[2])
			if tot <= 0 {
				tot = parseFloatInt(m[3])
			}
			spd := parseFloatInt(m[4])
			if dl > 0 {
				task.DownloadedSize = dl
			}
			if tot > 0 {
				task.TotalSize = tot
				task.Progress = float64(dl) / float64(tot) * 98.0
				if task.Progress > 98 {
					task.Progress = 98
				}
				if spd > 0 && tot > dl {
					task.ETA = (tot - dl) / spd
				}
			}
			task.Speed = spd
			onProgress(task)
		} else if strings.Contains(line, "[Merger]") || strings.Contains(line, "Merging formats") {
			task.Status = model.StatusMerging
			task.Progress = 97
			onProgress(task)
		}
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("yt-dlp failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	entries, err := os.ReadDir(workDir)
	if err != nil {
		return err
	}
	var produced string
	var largest int64
	for _, ent := range entries {
		if ent.IsDir() || strings.HasSuffix(ent.Name(), ".part") || strings.HasSuffix(ent.Name(), ".ytdl") {
			continue
		}
		if fi, err := ent.Info(); err == nil && fi.Size() > largest {
			largest = fi.Size()
			produced = filepath.Join(workDir, ent.Name())
		}
	}
	if produced == "" {
		return fmt.Errorf("yt-dlp finished but no output file was produced")
	}

	prodExt := filepath.Ext(produced)
	if prodExt != "" && !strings.EqualFold(filepath.Ext(outputPath), prodExt) {
		outputPath = strings.TrimSuffix(outputPath, filepath.Ext(outputPath)) + prodExt
		task.Filename = strings.TrimSuffix(task.Filename, filepath.Ext(task.Filename)) + prodExt
		task.OutputPath = outputPath
	}

	if err := MoveOrCopyFile(produced, outputPath); err != nil {
		return err
	}
	if fi, err := os.Stat(outputPath); err == nil {
		task.TotalSize = fi.Size()
		task.DownloadedSize = fi.Size()
	}
	task.Speed = 0
	task.ETA = 0
	task.Progress = 100
	return nil
}

func parseFloatInt(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "NA" || s == "None" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int64(f)
}
