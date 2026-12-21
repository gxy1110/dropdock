package sniffer

import (
	"html"
	"net/url"
	"path"
	"regexp"
	"strings"

	"dropdock/server/internal/model"
)

var (
	reTitleTag    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reOGTitle     = regexp.MustCompile(`(?is)<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']+)["']`)
	reOGVideo     = regexp.MustCompile(`(?is)<meta[^>]+property=["']og:video(?::secure_url|:url)?["'][^>]+content=["']([^"']+)["']`)
	reOGImage     = regexp.MustCompile(`(?is)<meta[^>]+property=["']og:image["'][^>]+content=["']([^"']+)["']`)
	reMediaTag    = regexp.MustCompile(`(?is)<(?:video|source|audio)[^>]+(?:src|data-src)=["']([^"']+)["']`)
	reImgTag      = regexp.MustCompile(`(?is)<img[^>]+(?:data-original|data-src|src)=["']([^"']+)["']`)
	reInlineURL   = regexp.MustCompile(`(?i)https?:\\/\\/[^\s"'<>\\]+|https?://[^\s"'<>]+`)
	reRelativeHLS = regexp.MustCompile(`(?i)["']([^"'\s<>]+\.(?:m3u8|mpd|mp4|webm|mkv)(?:\?[^"'\s<>]*)?)["']`)
)

// ExtractHTMLTitle tries og:title then <title>.
func ExtractHTMLTitle(rawHTML string) string {
	if m := reOGTitle.FindStringSubmatch(rawHTML); len(m) == 2 {
		if t := strings.TrimSpace(html.UnescapeString(m[1])); t != "" {
			return t
		}
	}
	if m := reTitleTag.FindStringSubmatch(rawHTML); len(m) == 2 {
		t := strings.TrimSpace(html.UnescapeString(m[1]))
		t = strings.Join(strings.Fields(t), " ")
		if t != "" {
			return t
		}
	}
	return ""
}

// SniffHTMLMedia scans static HTML text for embedded m3u8, mpd, video, audio, and image URLs.
func SniffHTMLMedia(baseURL, rawHTML string) []model.MediaCandidate {
	base, _ := url.Parse(baseURL)
	seen := make(map[string]bool)
	var streams, videos, images []model.MediaCandidate

	add := func(raw, forcedType, tag string) {
		raw = strings.TrimSpace(html.UnescapeString(raw))
		raw = strings.ReplaceAll(raw, `\/`, `/`)
		raw = strings.TrimRight(raw, `\,;.)]}"'`)
		if raw == "" || strings.HasPrefix(raw, "data:") || strings.HasPrefix(raw, "javascript:") || strings.HasPrefix(raw, "blob:") {
			return
		}
		resolved := resolveRelative(base, raw)
		if resolved == "" || seen[resolved] {
			return
		}
		mediaType, ext := classifyMediaURL(resolved, forcedType)
		if mediaType == "" {
			return
		}
		seen[resolved] = true
		label := FilenameFromURL(resolved)
		if label == "" {
			label = resolved
		}
		cand := model.MediaCandidate{
			URL:       resolved,
			Type:      mediaType,
			Label:     label,
			Ext:       ext,
			SourceTag: tag,
		}
		switch mediaType {
		case "hls", "dash":
			streams = append(streams, cand)
		case "video", "audio":
			videos = append(videos, cand)
		case "image":
			// Skip tiny tracking pixels / icons
			low := strings.ToLower(resolved)
			if strings.Contains(low, "favicon") || strings.Contains(low, "sprite") || strings.Contains(low, "1x1") || strings.HasSuffix(low, ".svg") {
				return
			}
			images = append(images, cand)
		}
	}

	// Priority 1: og:video & <video>/<source>
	for _, m := range reOGVideo.FindAllStringSubmatch(rawHTML, 10) {
		add(m[1], "video", "og:video")
	}
	for _, m := range reMediaTag.FindAllStringSubmatch(rawHTML, 30) {
		add(m[1], "video", "media_tag")
	}

	// Priority 2: Inline/JS URLs pointing to m3u8/mpd/mp4/etc.
	for _, m := range reInlineURL.FindAllString(rawHTML, 200) {
		add(m, "", "inline_url")
	}
	for _, m := range reRelativeHLS.FindAllStringSubmatch(rawHTML, 100) {
		add(m[1], "", "relative_url")
	}

	// Priority 3: og:image & <img>
	for _, m := range reOGImage.FindAllStringSubmatch(rawHTML, 10) {
		add(m[1], "image", "og:image")
	}
	for _, m := range reImgTag.FindAllStringSubmatch(rawHTML, 40) {
		add(m[1], "image", "img_tag")
	}

	// Combine with streams first, capped nicely
	var out []model.MediaCandidate
	out = append(out, streams...)
	out = append(out, videos...)
	if len(images) > 20 {
		images = images[:20]
	}
	out = append(out, images...)
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

func resolveRelative(base *url.URL, raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}

func classifyMediaURL(rawURL, forced string) (string, string) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", ""
	}
	p := strings.ToLower(u.Path)
	ext := strings.ToLower(path.Ext(p))
	switch ext {
	case ".m3u8", ".m3u":
		return "hls", ".m3u8"
	case ".mpd":
		return "dash", ".mpd"
	case ".mp4", ".webm", ".mkv", ".mov", ".flv", ".m4v", ".ts":
		return "video", ext
	case ".mp3", ".m4a", ".flac", ".ogg", ".opus", ".wav", ".aac":
		return "audio", ext
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".bmp":
		return "image", ext
	}
	if strings.Contains(strings.ToLower(rawURL), ".m3u8") {
		return "hls", ".m3u8"
	}
	if strings.Contains(strings.ToLower(rawURL), ".mpd") {
		return "dash", ".mpd"
	}
	if forced != "" {
		return forced, ext
	}
	return "", ""
}
