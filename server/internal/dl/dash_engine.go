package dl

import (
	"context"
	"encoding/xml"
	"fmt"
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

type DASHEngine struct {
	tempDir       string
	ffmpeg        *FFmpeg
	ytdlp         *YTDLPEngine
	globalLimiter *netutil.BandwidthLimiter
}

func NewDASHEngine(tempDir string, ff *FFmpeg, yt *YTDLPEngine, globalLimiter *netutil.BandwidthLimiter) *DASHEngine {
	return &DASHEngine{
		tempDir:       tempDir,
		ffmpeg:        ff,
		ytdlp:         yt,
		globalLimiter: globalLimiter,
	}
}

type dashMPD struct {
	XMLName                   xml.Name     `xml:"MPD"`
	MediaPresentationDuration string       `xml:"mediaPresentationDuration,attr"`
	BaseURLs                  []string     `xml:"BaseURL"`
	Periods                   []dashPeriod `xml:"Period"`
}

type dashPeriod struct {
	Duration       string               `xml:"duration,attr"`
	BaseURLs       []string             `xml:"BaseURL"`
	AdaptationSets []dashAdaptationSet  `xml:"AdaptationSet"`
}

type dashAdaptationSet struct {
	MimeType        string               `xml:"mimeType,attr"`
	ContentType     string               `xml:"contentType,attr"`
	BaseURLs        []string             `xml:"BaseURL"`
	SegmentTemplate *dashSegmentTemplate `xml:"SegmentTemplate"`
	Representations []dashRepresentation `xml:"Representation"`
}

type dashRepresentation struct {
	ID              string               `xml:"id,attr"`
	MimeType        string               `xml:"mimeType,attr"`
	Bandwidth       int64                `xml:"bandwidth,attr"`
	BaseURLs        []string             `xml:"BaseURL"`
	SegmentTemplate *dashSegmentTemplate `xml:"SegmentTemplate"`
	SegmentList     *dashSegmentList     `xml:"SegmentList"`
}

type dashSegmentTemplate struct {
	Initialization  string               `xml:"initialization,attr"`
	Media           string               `xml:"media,attr"`
	StartNumber     int64                `xml:"startNumber,attr"`
	Duration        int64                `xml:"duration,attr"`
	Timescale       int64                `xml:"timescale,attr"`
	SegmentTimeline *dashSegmentTimeline `xml:"SegmentTimeline"`
}

type dashSegmentTimeline struct {
	Items []dashTimelineS `xml:"S"`
}

type dashTimelineS struct {
	T int64 `xml:"t,attr"`
	D int64 `xml:"d,attr"`
	R int64 `xml:"r,attr"`
}

type dashSegmentList struct {
	Initialization *struct {
		SourceURL string `xml:"sourceURL,attr"`
	} `xml:"Initialization"`
	SegmentURLs []struct {
		Media string `xml:"media,attr"`
	} `xml:"SegmentURL"`
}

func (e *DASHEngine) Download(ctx context.Context, task *model.Task, settings model.Settings, outputPath string, onProgress func(*model.Task)) error {
	proxyURL := task.ProxyURL
	if proxyURL == "" {
		proxyURL = settings.ProxyURL
	}
	client, err := netutil.NewHTTPClient(proxyURL, task.InsecureTLS, 60*time.Second)
	if err != nil {
		return err
	}

	targetURL := task.FinalURL
	if targetURL == "" {
		targetURL = task.URL
	}
	body, resolvedURL, err := fetchPlaylistBody(ctx, client, targetURL, task.Headers, settings.DefaultUserAgent)
	if err != nil {
		return err
	}

	var mpd dashMPD
	if err := xml.Unmarshal([]byte(body), &mpd); err != nil || len(mpd.Periods) == 0 {
		if e.ytdlp != nil && e.ytdlp.IsAvailable() {
			return e.ytdlp.Download(ctx, task, settings, outputPath, onProgress)
		}
		return fmt.Errorf("failed to parse DASH MPD manifest")
	}

	videoTrack, audioTrack := selectDASHTracks(&mpd, resolvedURL, task.SelectedVariant, task.SelectedAudio)
	if len(videoTrack.urls) == 0 {
		// Complex/unsupported DASH structure -> gracefully fallback to yt-dlp
		if e.ytdlp != nil && e.ytdlp.IsAvailable() {
			return e.ytdlp.Download(ctx, task, settings, outputPath, onProgress)
		}
		return fmt.Errorf("could not resolve segment URLs from DASH MPD (install yt-dlp for complex manifests)")
	}

	var taskLimiter *netutil.BandwidthLimiter
	if task.SpeedLimit > 0 {
		taskLimiter = netutil.NewBandwidthLimiter(task.SpeedLimit)
	}

	workDir := filepath.Join(e.tempDir, task.ID)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return err
	}

	totalSegs := len(videoTrack.urls) + len(audioTrack.urls)
	task.TotalSegments = totalSegs

	var completed atomic.Int64
	var downloaded atomic.Int64

	videoFiles, err := e.downloadURLList(ctx, client, workDir, "dv", videoTrack.urls, task, settings, taskLimiter, &completed, &downloaded, totalSegs, onProgress)
	if err != nil {
		return err
	}

	var audioFiles []string
	if len(audioTrack.urls) > 0 {
		audioFiles, err = e.downloadURLList(ctx, client, workDir, "da", audioTrack.urls, task, settings, taskLimiter, &completed, &downloaded, totalSegs, onProgress)
		if err != nil {
			return err
		}
	}

	task.Status = model.StatusMerging
	task.Progress = 96
	onProgress(task)

	mergedVideo := filepath.Join(workDir, "dash_video.m4s")
	if err := concatFiles(videoFiles, mergedVideo); err != nil {
		return err
	}
	mergedAudio := ""
	if len(audioFiles) > 0 {
		mergedAudio = filepath.Join(workDir, "dash_audio.m4s")
		if err := concatFiles(audioFiles, mergedAudio); err != nil {
			return err
		}
	}

	outFmt := task.OutputFormat
	if outFmt == "" {
		outFmt = settings.DefaultStreamFormat
	}
	if outFmt == "" {
		outFmt = "mp4"
	}
	tempFinal := filepath.Join(workDir, "final."+outFmt)
	if err := e.ffmpeg.RemuxToContainer(ctx, mergedVideo, mergedAudio, tempFinal, outFmt, false); err != nil {
		return err
	}
	if err := MoveOrCopyFile(tempFinal, outputPath); err != nil {
		return err
	}
	if fi, err := os.Stat(outputPath); err == nil {
		task.TotalSize = fi.Size()
		task.DownloadedSize = fi.Size()
	}
	task.Progress = 100
	return nil
}

type dashTrackURLs struct {
	urls []string
}

func selectDASHTracks(mpd *dashMPD, mpdURL, preferredVideo, preferredAudio string) (video dashTrackURLs, audio dashTrackURLs) {
	base, _ := url.Parse(mpdURL)
	if len(mpd.BaseURLs) > 0 && strings.TrimSpace(mpd.BaseURLs[0]) != "" {
		if b, err := url.Parse(strings.TrimSpace(mpd.BaseURLs[0])); err == nil && base != nil {
			base = base.ResolveReference(b)
		}
	}
	period := mpd.Periods[0]
	totalDurSec := parseISODuration(period.Duration)
	if totalDurSec <= 0 {
		totalDurSec = parseISODuration(mpd.MediaPresentationDuration)
	}

	type repEntry struct {
		as  dashAdaptationSet
		rep dashRepresentation
	}
	var videos, audios []repEntry
	for _, as := range period.AdaptationSets {
		for _, rep := range as.Representations {
			mt := rep.MimeType
			if mt == "" {
				mt = as.MimeType
			}
			if strings.HasPrefix(mt, "audio/") || strings.EqualFold(as.ContentType, "audio") {
				audios = append(audios, repEntry{as: as, rep: rep})
			} else {
				videos = append(videos, repEntry{as: as, rep: rep})
			}
		}
	}

	sort.Slice(videos, func(i, j int) bool { return videos[i].rep.Bandwidth > videos[j].rep.Bandwidth })
	sort.Slice(audios, func(i, j int) bool { return audios[i].rep.Bandwidth > audios[j].rep.Bandwidth })

	pick := func(list []repEntry, pref string) *repEntry {
		if len(list) == 0 {
			return nil
		}
		if pref != "" {
			for i := range list {
				if list[i].rep.ID == pref {
					return &list[i]
				}
			}
		}
		return &list[0]
	}

	if v := pick(videos, preferredVideo); v != nil {
		video.urls = buildDASHURLs(base, v.as, v.rep, totalDurSec)
	}
	if a := pick(audios, preferredAudio); a != nil {
		audio.urls = buildDASHURLs(base, a.as, a.rep, totalDurSec)
	}
	return video, audio
}

func buildDASHURLs(base *url.URL, as dashAdaptationSet, rep dashRepresentation, totalDurSec float64) []string {
	curBase := base
	for _, list := range [][]string{as.BaseURLs, rep.BaseURLs} {
		if len(list) > 0 && strings.TrimSpace(list[0]) != "" {
			if u, err := url.Parse(strings.TrimSpace(list[0])); err == nil && curBase != nil {
				curBase = curBase.ResolveReference(u)
			}
		}
	}

	// Case 1: Single direct BaseURL file (no template/list)
	tmpl := rep.SegmentTemplate
	if tmpl == nil {
		tmpl = as.SegmentTemplate
	}
	if tmpl == nil && rep.SegmentList == nil {
		if len(rep.BaseURLs) > 0 {
			return []string{curBase.String()}
		}
		return nil
	}

	var urls []string
	// Case 2: SegmentList
	if rep.SegmentList != nil {
		if rep.SegmentList.Initialization != nil && rep.SegmentList.Initialization.SourceURL != "" {
			urls = append(urls, resolveHLSURL(curBase, rep.SegmentList.Initialization.SourceURL))
		}
		for _, su := range rep.SegmentList.SegmentURLs {
			if su.Media != "" {
				urls = append(urls, resolveHLSURL(curBase, su.Media))
			}
		}
		return urls
	}

	// Case 3: SegmentTemplate
	replaceTokens := func(pattern string, num, tm int64) string {
		s := strings.ReplaceAll(pattern, "$RepresentationID$", rep.ID)
		s = strings.ReplaceAll(s, "$Bandwidth$", strconv.FormatInt(rep.Bandwidth, 10))
		s = strings.ReplaceAll(s, "$Number$", strconv.FormatInt(num, 10))
		s = strings.ReplaceAll(s, "$Time$", strconv.FormatInt(tm, 10))
		return s
	}

	if tmpl.Initialization != "" {
		urls = append(urls, resolveHLSURL(curBase, replaceTokens(tmpl.Initialization, 0, 0)))
	}

	startNum := tmpl.StartNumber
	if startNum <= 0 {
		startNum = 1
	}

	if tmpl.SegmentTimeline != nil && len(tmpl.SegmentTimeline.Items) > 0 {
		var curTime int64
		num := startNum
		for _, item := range tmpl.SegmentTimeline.Items {
			if item.T > 0 {
				curTime = item.T
			}
			repeat := item.R
			if repeat < 0 {
				repeat = 0
			}
			for r := int64(0); r <= repeat; r++ {
				urls = append(urls, resolveHLSURL(curBase, replaceTokens(tmpl.Media, num, curTime)))
				curTime += item.D
				num++
			}
		}
		return urls
	}

	if tmpl.Duration > 0 && tmpl.Timescale > 0 && totalDurSec > 0 {
		segDur := float64(tmpl.Duration) / float64(tmpl.Timescale)
		count := int64(totalDurSec/segDur + 0.999)
		if count > 20000 {
			count = 20000
		}
		for i := int64(0); i < count; i++ {
			urls = append(urls, resolveHLSURL(curBase, replaceTokens(tmpl.Media, startNum+i, i*tmpl.Duration)))
		}
	}
	return urls
}

func (e *DASHEngine) downloadURLList(
	ctx context.Context,
	client *http.Client,
	workDir, prefix string,
	urls []string,
	task *model.Task,
	settings model.Settings,
	taskLimiter *netutil.BandwidthLimiter,
	completed, downloaded *atomic.Int64,
	totalSegs int,
	onProgress func(*model.Task),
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

	paths := make([]string, len(urls))
	type job struct {
		idx int
		url string
	}
	ch := make(chan job, len(urls))
	for i, u := range urls {
		ch <- job{idx: i, url: u}
	}
	close(ch)

	maxRetries := settings.MaxRetries
	if task.MaxRetries > 0 {
		maxRetries = task.MaxRetries
	}

	var wg sync.WaitGroup
	var firstErr error
	var once sync.Once
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	for w := 0; w < threads; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				if subCtx.Err() != nil {
					return
				}
				dest := filepath.Join(workDir, fmt.Sprintf("%s_%06d.seg", prefix, j.idx))
				if fi, err := os.Stat(dest); err == nil && fi.Size() > 0 {
					paths[j.idx] = dest
					downloaded.Add(fi.Size())
					c := completed.Add(1)
					task.CompletedSegments = int(c)
					task.DownloadedSize = downloaded.Load()
					if totalSegs > 0 {
						task.Progress = float64(c) / float64(totalSegs) * 95.0
					}
					onProgress(task)
					continue
				}
				raw, err := fetchBytesWithRetry(subCtx, client, j.url, task.Headers, settings.DefaultUserAgent, 0, 0, maxRetries, e.globalLimiter, taskLimiter)
				if err != nil {
					once.Do(func() {
						firstErr = fmt.Errorf("DASH segment #%d failed: %w", j.idx, err)
						cancel()
					})
					return
				}
				if err := os.WriteFile(dest, raw, 0o644); err != nil {
					once.Do(func() {
						firstErr = err
						cancel()
					})
					return
				}
				paths[j.idx] = dest
				downloaded.Add(int64(len(raw)))
				c := completed.Add(1)
				task.CompletedSegments = int(c)
				task.DownloadedSize = downloaded.Load()
				if totalSegs > 0 {
					task.Progress = float64(c) / float64(totalSegs) * 95.0
				}
				onProgress(task)
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return paths, nil
}

// parseISODuration parses basic ISO-8601 durations like "PT1H2M34.5S".
func parseISODuration(s string) float64 {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "PT") {
		return 0
	}
	s = strings.TrimPrefix(s, "PT")
	var total float64
	var numBuf strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= '0' && c <= '9') || c == '.' {
			numBuf.WriteByte(c)
			continue
		}
		v, _ := strconv.ParseFloat(numBuf.String(), 64)
		numBuf.Reset()
		switch c {
		case 'H':
			total += v * 3600
		case 'M':
			total += v * 60
		case 'S':
			total += v
		}
	}
	return total
}
