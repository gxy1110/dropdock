package sniffer

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"dropdock/server/internal/model"
	"dropdock/server/internal/netutil"
)

// YTDLPProbeOptions carries per-task probe options to yt-dlp.
type YTDLPProbeOptions struct {
	Headers        map[string]string
	ProxyURL       string
	InsecureTLS    bool
	CookieID       string
	YTDLPExtraArgs string
}

// YTDLPProber abstracts yt-dlp probing so sniffer does not import engine directly.
type YTDLPProber interface {
	IsAvailable() bool
	Probe(ctx context.Context, targetURL string, opts YTDLPProbeOptions) (*model.ProbeResult, error)
}

type Prober struct {
	defaultUA string
	ytdlp     YTDLPProber
}

func NewProber(defaultUA string, ytdlp YTDLPProber) *Prober {
	return &Prober{
		defaultUA: defaultUA,
		ytdlp:     ytdlp,
	}
}

func (p *Prober) SetDefaultUA(ua string) {
	p.defaultUA = ua
}

// Known video/social sites where yt-dlp should be tried first automatically.
var knownYTDLPHosts = []string{
	"youtube.com", "youtu.be", "music.youtube.com",
	"bilibili.com", "b23.tv",
	"twitter.com", "x.com",
	"tiktok.com", "douyin.com", "iesdouyin.com",
	"instagram.com", "facebook.com", "fb.watch",
	"vimeo.com", "twitch.tv", "dailymotion.com",
	"soundcloud.com", "nicovideo.jp", "pornhub.com",
	"xiaohongshu.com", "xhslink.com", "weibo.com",
	"reddit.com", "v.redd.it", "threads.net",
}

func IsKnownYTDLPURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	// If URL directly points to a media file or manifest, don't force yt-dlp
	ext := strings.ToLower(path.Ext(u.Path))
	switch ext {
	case ".m3u8", ".mpd", ".mp4", ".mkv", ".jpg", ".jpeg", ".png", ".gif", ".webp", ".zip", ".rar", ".7z", ".pdf", ".mp3", ".flac", ".exe", ".apk":
		return false
	}
	for _, h := range knownYTDLPHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// Probe performs a 1DM+-style multi-layer pre-flight inspection on a URL.
func (p *Prober) Probe(ctx context.Context, req model.ProbeRequest, globalProxy string) (*model.ProbeResult, error) {
	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		return nil, fmt.Errorf("url is required")
	}
	parsedURL, err := url.Parse(rawURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		return nil, fmt.Errorf("only http and https URLs are supported")
	}

	proxyURL := strings.TrimSpace(req.ProxyURL)
	if proxyURL == "" {
		proxyURL = strings.TrimSpace(globalProxy)
	}

	ytOpts := YTDLPProbeOptions{
		Headers:        req.Headers,
		ProxyURL:       proxyURL,
		InsecureTLS:    req.InsecureTLS,
		CookieID:       req.CookieID,
		YTDLPExtraArgs: req.YTDLPExtraArgs,
	}

	// Fast path: forced yt-dlp or known video platform
	if p.ytdlp != nil && p.ytdlp.IsAvailable() && (req.ForceEngine == model.EngineYTDLP || (req.ForceEngine == "" || req.ForceEngine == model.EngineAuto) && IsKnownYTDLPURL(rawURL)) {
		if ytRes, err := p.ytdlp.Probe(ctx, rawURL, ytOpts); err == nil && ytRes != nil {
			return ytRes, nil
		} else if req.ForceEngine == model.EngineYTDLP {
			return nil, fmt.Errorf("yt-dlp probe failed: %w", err)
		}
		// If auto-probe on known site failed, fall through to HTTP probe / HTML sniffer
	}

	client, err := netutil.NewHTTPClient(proxyURL, req.InsecureTLS, 35*time.Second)
	if err != nil {
		return nil, err
	}

	resp, usedRange, err := p.fetchProbeResponse(ctx, client, rawURL, req.Headers)
	if err != nil {
		// Last-resort: try yt-dlp if HTTP failed and yt-dlp available
		if p.ytdlp != nil && p.ytdlp.IsAvailable() {
			if ytRes, yErr := p.ytdlp.Probe(ctx, rawURL, ytOpts); yErr == nil && ytRes != nil {
				return ytRes, nil
			}
		}
		return nil, err
	}
	defer resp.Body.Close()

	finalURL := resp.Request.URL.String()
	ct := resp.Header.Get("Content-Type")
	cd := resp.Header.Get("Content-Disposition")
	normCT := normalizeMime(ct)

	totalSize, supportsRange := parseSizeAndRange(resp, usedRange)

	// Read first 16KB for magic-bytes & manifest sniffing
	peekBuf, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	magic := DetectMagic(peekBuf)

	// 1. Check HLS (by magic bytes OR MIME OR URL .m3u8)
	isHLS := magic.Kind == "hls" ||
		normCT == "application/vnd.apple.mpegurl" ||
		normCT == "application/x-mpegurl" ||
		normCT == "audio/mpegurl" ||
		req.ForceEngine == model.EngineHLS ||
		strings.EqualFold(path.Ext(resp.Request.URL.Path), ".m3u8")

	if isHLS {
		// Fetch full playlist text (up to 4MB)
		fullBody := peekBuf
		if !usedRange || resp.StatusCode == http.StatusOK {
			more, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
			fullBody = append(fullBody, more...)
		} else if totalSize > int64(len(peekBuf)) || totalSize <= 0 {
			if body2, err := fetchSmallText(ctx, client, finalURL, req.Headers, p.defaultUA, 4*1024*1024); err == nil {
				fullBody = body2
			}
		}
		if bytesContainsEXTM3U(fullBody) {
			return probeHLSManifest(rawURL, finalURL, cd, string(fullBody)), nil
		}
	}

	// 2. Check DASH MPD
	isDASH := magic.Kind == "dash" ||
		normCT == "application/dash+xml" ||
		req.ForceEngine == model.EngineDASH ||
		strings.EqualFold(path.Ext(resp.Request.URL.Path), ".mpd")

	if isDASH {
		fullBody := peekBuf
		if !usedRange || resp.StatusCode == http.StatusOK {
			more, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
			fullBody = append(fullBody, more...)
		} else {
			if body2, err := fetchSmallText(ctx, client, finalURL, req.Headers, p.defaultUA, 4*1024*1024); err == nil {
				fullBody = body2
			}
		}
		if res := probeDASHManifest(rawURL, finalURL, cd, fullBody); res != nil {
			return res, nil
		}
	}

	// 3. Check HTML webpage -> try yt-dlp first (for unsupported-list sites that yt-dlp knows), then static HTML media sniffer!
	isHTML := magic.Kind == "html" || normCT == "text/html" || normCT == "application/xhtml+xml"
	if isHTML && req.ForceEngine != model.EngineHTTP {
		// Try yt-dlp on non-direct HTML pages when available
		if p.ytdlp != nil && p.ytdlp.IsAvailable() {
			ytCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
			ytRes, yErr := p.ytdlp.Probe(ytCtx, finalURL, ytOpts)
			cancel()
			if yErr == nil && ytRes != nil {
				return ytRes, nil
			}
		}

		// Read up to 512KB of HTML for static media sniffing
		htmlBytes := peekBuf
		if !usedRange || resp.StatusCode == http.StatusOK {
			more, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
			htmlBytes = append(htmlBytes, more...)
		} else {
			if body2, err := fetchSmallText(ctx, client, finalURL, req.Headers, p.defaultUA, 512*1024); err == nil {
				htmlBytes = body2
			}
		}
		htmlStr := string(htmlBytes)
		title := ExtractHTMLTitle(htmlStr)
		cands := SniffHTMLMedia(finalURL, htmlStr)
		if len(cands) > 0 {
			fn := SanitizeFilename(title)
			if fn == "" {
				fn = FilenameFromURL(finalURL)
			}
			return &model.ProbeResult{
				URL:             rawURL,
				FinalURL:        finalURL,
				Engine:          model.EngineAuto,
				Kind:            "html_sniffed",
				Title:           title,
				Filename:        fn,
				MimeType:        "text/html",
				DetectionSource: "html_sniffer",
				Category:        "Videos",
				MediaCandidates: cands,
				Warnings:        []string{fmt.Sprintf("检测到网页，已自动嗅探到 %d 个媒体链接，请选择需要下载的资源", len(cands))},
			}, nil
		}
	}

	// 4. Direct HTTP file with 1DM+-style Magic Bytes + MIME + Content-Disposition resolution
	filename, origName, detectedExt, source, fixed := ResolveFilename(finalURL, cd, ct, magic)
	effectiveMime := magic.Mime
	if effectiveMime == "" {
		effectiveMime = normCT
	}
	if effectiveMime == "" {
		effectiveMime = "application/octet-stream"
	}

	return &model.ProbeResult{
		URL:              rawURL,
		FinalURL:         finalURL,
		Engine:           model.EngineHTTP,
		Kind:             "direct",
		Filename:         filename,
		OriginalFilename: origName,
		SuggestedExt:     detectedExt,
		ExtensionFixed:   fixed,
		MimeType:         effectiveMime,
		DetectionSource:  source,
		Category:         CategoryFromFilename(filename, effectiveMime),
		TotalSize:        totalSize,
		SupportsRange:    supportsRange,
	}, nil
}

func (p *Prober) fetchProbeResponse(ctx context.Context, client *http.Client, rawURL string, headers map[string]string) (*http.Response, bool, error) {
	// First try GET with Range: bytes=0-16383 so we simultaneously check Range support,
	// total size (via Content-Range), headers, AND first 16KB for magic bytes in ONE round-trip!
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	netutil.ApplyHeaders(req, headers, p.defaultUA)
	req.Header.Set("Range", "bytes=0-16383")

	resp, err := client.Do(req)
	if err != nil {
		return nil, false, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, true, nil
	}
	// If server rejects Range (416 / 400 / 405 / 501), fallback to plain GET
	resp.Body.Close()
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable ||
		resp.StatusCode == http.StatusBadRequest ||
		resp.StatusCode == http.StatusMethodNotAllowed ||
		resp.StatusCode == http.StatusNotImplemented {
		req2, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, false, err
		}
		netutil.ApplyHeaders(req2, headers, p.defaultUA)
		resp2, err := client.Do(req2)
		if err != nil {
			return nil, false, err
		}
		if resp2.StatusCode >= 200 && resp2.StatusCode < 300 {
			return resp2, false, nil
		}
		sc := resp2.StatusCode
		resp2.Body.Close()
		return nil, false, fmt.Errorf("server returned HTTP %d", sc)
	}
	return nil, false, fmt.Errorf("server returned HTTP %d", resp.StatusCode)
}

func parseSizeAndRange(resp *http.Response, usedRange bool) (totalSize int64, supportsRange bool) {
	if resp.StatusCode == http.StatusPartialContent {
		supportsRange = true
		// Parse Content-Range: bytes 0-16383/12345678
		cr := resp.Header.Get("Content-Range")
		if idx := strings.LastIndexByte(cr, '/'); idx >= 0 {
			totStr := strings.TrimSpace(cr[idx+1:])
			if totStr != "*" {
				if n, err := strconv.ParseInt(totStr, 10, 64); err == nil && n > 0 {
					totalSize = n
				}
			}
		}
		return totalSize, supportsRange
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Accept-Ranges")), "bytes") {
		supportsRange = true
	}
	if resp.ContentLength > 0 {
		totalSize = resp.ContentLength
	}
	return totalSize, supportsRange
}

func fetchSmallText(ctx context.Context, client *http.Client, targetURL string, headers map[string]string, defaultUA string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	netutil.ApplyHeaders(req, headers, defaultUA)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

func bytesContainsEXTM3U(b []byte) bool {
	s := string(b[:min(len(b), 1024)])
	return strings.Contains(s, "#EXTM3U") || strings.Contains(s, "#EXTINF") || strings.Contains(s, "#EXT-X-STREAM-INF")
}

// probeHLSManifest parses an M3U8 master or media playlist into a ProbeResult.
func probeHLSManifest(rawURL, finalURL, cd, body string) *model.ProbeResult {
	base, _ := url.Parse(finalURL)
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	var variants []model.StreamVariant
	var audioTracks []model.StreamVariant
	var duration float64
	segCount := 0
	encrypted := false
	hasEndlist := false
	isMaster := false

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			isMaster = true
			attrs := parseM3U8Attrs(strings.TrimPrefix(line, "#EXT-X-STREAM-INF:"))
			// Find next non-comment URI line
			uri := ""
			for j := i + 1; j < len(lines); j++ {
				cand := strings.TrimSpace(lines[j])
				if cand != "" && !strings.HasPrefix(cand, "#") {
					uri = cand
					i = j
					break
				}
			}
			if uri == "" {
				continue
			}
			absURI := resolveRelative(base, uri)
			bw, _ := strconv.ParseInt(attrs["BANDWIDTH"], 10, 64)
			res := attrs["RESOLUTION"]
			label := res
			if label == "" {
				label = fmt.Sprintf("流 #%d", len(variants)+1)
			}
			if bw > 0 {
				label += fmt.Sprintf(" (%.1f Mbps)", float64(bw)/1_000_000)
			}
			variants = append(variants, model.StreamVariant{
				ID:         absURI,
				Label:      label,
				URL:        absURI,
				Resolution: res,
				Bandwidth:  bw,
				Codecs:     attrs["CODECS"],
				AudioGroup: attrs["AUDIO"],
				Ext:        ".mp4",
			})
		} else if strings.HasPrefix(line, "#EXT-X-MEDIA:") {
			attrs := parseM3U8Attrs(strings.TrimPrefix(line, "#EXT-X-MEDIA:"))
			if strings.EqualFold(attrs["TYPE"], "AUDIO") && attrs["URI"] != "" {
				absURI := resolveRelative(base, attrs["URI"])
				lbl := attrs["NAME"]
				if lbl == "" {
					lbl = attrs["LANGUAGE"]
				}
				if lbl == "" {
					lbl = fmt.Sprintf("音轨 #%d", len(audioTracks)+1)
				}
				audioTracks = append(audioTracks, model.StreamVariant{
					ID:         absURI,
					Label:      lbl,
					URL:        absURI,
					AudioGroup: attrs["GROUP-ID"],
					IsAudio:    true,
				})
			}
		} else if strings.HasPrefix(line, "#EXTINF:") {
			val := strings.TrimPrefix(line, "#EXTINF:")
			if idx := strings.IndexByte(val, ','); idx >= 0 {
				val = val[:idx]
			}
			if d, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
				duration += d
			}
			segCount++
		} else if strings.HasPrefix(line, "#EXT-X-KEY:") {
			attrs := parseM3U8Attrs(strings.TrimPrefix(line, "#EXT-X-KEY:"))
			if m := strings.ToUpper(attrs["METHOD"]); m != "" && m != "NONE" {
				encrypted = true
			}
		} else if strings.HasPrefix(line, "#EXT-X-ENDLIST") {
			hasEndlist = true
		}
	}

	// Derive clean MP4 output filename
	name := ParseContentDisposition(cd)
	if name == "" {
		name = FilenameFromURL(finalURL)
	}
	stem := strings.TrimSuffix(name, path.Ext(name))
	if stem == "" || strings.EqualFold(stem, "index") || strings.EqualFold(stem, "playlist") || strings.EqualFold(stem, "master") {
		// Try parent path segment for nicer name
		if base != nil {
			parts := strings.Split(strings.Trim(base.Path, "/"), "/")
			if len(parts) >= 2 && parts[len(parts)-2] != "" {
				stem = SanitizeFilename(parts[len(parts)-2])
			}
		}
	}
	if stem == "" {
		stem = fmt.Sprintf("video_%d", time.Now().Unix())
	}
	outFilename := SanitizeFilename(stem) + ".mp4"

	var warnings []string
	isLive := !isMaster && segCount > 0 && !hasEndlist
	if isLive {
		warnings = append(warnings, "该 m3u8 未包含 #EXT-X-ENDLIST，可能是直播流；当前版本仅支持点播片段打包")
	}

	return &model.ProbeResult{
		URL:              rawURL,
		FinalURL:         finalURL,
		Engine:           model.EngineHLS,
		Kind:             "hls",
		Filename:         outFilename,
		OriginalFilename: name,
		SuggestedExt:     ".mp4",
		ExtensionFixed:   !strings.HasSuffix(strings.ToLower(name), ".mp4"),
		MimeType:         "application/vnd.apple.mpegurl",
		DetectionSource:  "hls_manifest",
		Category:         "Videos",
		Duration:         duration,
		Encrypted:        encrypted,
		SegmentCount:     segCount,
		IsLive:           isLive,
		Variants:         variants,
		AudioTracks:      audioTracks,
		Warnings:         warnings,
	}
}

func parseM3U8Attrs(s string) map[string]string {
	out := make(map[string]string)
	i := 0
	n := len(s)
	for i < n {
		for i < n && (s[i] == ',' || s[i] == ' ') {
			i++
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq < 0 {
			break
		}
		key := strings.ToUpper(strings.TrimSpace(s[i : i+eq]))
		i += eq + 1
		if i >= n {
			break
		}
		var val string
		if s[i] == '"' {
			i++
			start := i
			for i < n && s[i] != '"' {
				i++
			}
			val = s[start:i]
			if i < n {
				i++
			}
		} else {
			start := i
			for i < n && s[i] != ',' {
				i++
			}
			val = strings.TrimSpace(s[start:i])
		}
		out[key] = val
	}
	return out
}

type mpdDoc struct {
	XMLName xml.Name    `xml:"MPD"`
	Periods []mpdPeriod `xml:"Period"`
}
type mpdPeriod struct {
	AdaptationSets []mpdAdaptationSet `xml:"AdaptationSet"`
}
type mpdAdaptationSet struct {
	MimeType        string              `xml:"mimeType,attr"`
	ContentType     string              `xml:"contentType,attr"`
	Lang            string              `xml:"lang,attr"`
	Representations []mpdRepresentation `xml:"Representation"`
}
type mpdRepresentation struct {
	ID        string `xml:"id,attr"`
	MimeType  string `xml:"mimeType,attr"`
	Bandwidth int64  `xml:"bandwidth,attr"`
	Width     int    `xml:"width,attr"`
	Height    int    `xml:"height,attr"`
	Codecs    string `xml:"codecs,attr"`
}

func probeDASHManifest(rawURL, finalURL, cd string, body []byte) *model.ProbeResult {
	var doc mpdDoc
	if err := xml.Unmarshal(body, &doc); err != nil || len(doc.Periods) == 0 {
		return nil
	}
	var variants []model.StreamVariant
	var audioTracks []model.StreamVariant

	for _, period := range doc.Periods {
		for _, as := range period.AdaptationSets {
			for _, rep := range as.Representations {
				mt := rep.MimeType
				if mt == "" {
					mt = as.MimeType
				}
				isAudio := strings.HasPrefix(mt, "audio/") || strings.EqualFold(as.ContentType, "audio")
				if isAudio {
					lbl := fmt.Sprintf("Audio %s (%.0f kbps)", as.Lang, float64(rep.Bandwidth)/1000)
					audioTracks = append(audioTracks, model.StreamVariant{
						ID:        rep.ID,
						Label:     strings.TrimSpace(lbl),
						Bandwidth: rep.Bandwidth,
						Codecs:    rep.Codecs,
						IsAudio:   true,
					})
				} else {
					res := ""
					if rep.Width > 0 && rep.Height > 0 {
						res = fmt.Sprintf("%dx%d", rep.Width, rep.Height)
					}
					lbl := res
					if lbl == "" {
						lbl = "Video " + rep.ID
					}
					if rep.Bandwidth > 0 {
						lbl += fmt.Sprintf(" (%.1f Mbps)", float64(rep.Bandwidth)/1_000_000)
					}
					variants = append(variants, model.StreamVariant{
						ID:         rep.ID,
						Label:      lbl,
						Resolution: res,
						Bandwidth:  rep.Bandwidth,
						Codecs:     rep.Codecs,
						Ext:        ".mp4",
					})
				}
			}
		}
	}

	name := ParseContentDisposition(cd)
	if name == "" {
		name = FilenameFromURL(finalURL)
	}
	stem := strings.TrimSuffix(name, path.Ext(name))
	if stem == "" {
		stem = fmt.Sprintf("dash_%d", time.Now().Unix())
	}

	return &model.ProbeResult{
		URL:              rawURL,
		FinalURL:         finalURL,
		Engine:           model.EngineDASH,
		Kind:             "dash",
		Filename:         SanitizeFilename(stem) + ".mp4",
		OriginalFilename: name,
		SuggestedExt:     ".mp4",
		ExtensionFixed:   true,
		MimeType:         "application/dash+xml",
		DetectionSource:  "dash_manifest",
		Category:         "Videos",
		Variants:         variants,
		AudioTracks:      audioTracks,
	}
}
