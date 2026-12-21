package sniffer

import (
	"bytes"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

type MagicMatch struct {
	Ext      string // e.g. ".jpg"
	Mime     string // e.g. "image/jpeg"
	Kind     string // direct, hls, dash, html
	Certain  bool   // high confidence signature match
}

// DetectMagic inspects payload prefix bytes (ideally first 4-16 KB) to determine real file format.
// This is the core 1DM+-style capability that turns extensionless `stream` into `stream.jpg`,
// and detects hidden `#EXTM3U` / `<MPD` playlists regardless of URL suffix or server Content-Type.
func DetectMagic(data []byte) MagicMatch {
	if len(data) == 0 {
		return MagicMatch{}
	}

	// Trim UTF-8 BOM & leading whitespace for text-based manifests/HTML
	trimmed := bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	trimmed = bytes.TrimLeft(trimmed, " \t\r\n")

	// 1. HLS playlist (#EXTM3U)
	if bytes.HasPrefix(trimmed, []byte("#EXTM3U")) || bytes.Contains(trimmed[:min(len(trimmed), 256)], []byte("#EXT-X-")) {
		return MagicMatch{Ext: ".m3u8", Mime: "application/vnd.apple.mpegurl", Kind: "hls", Certain: true}
	}

	// 2. DASH MPD manifest
	lowerHead := strings.ToLower(string(trimmed[:min(len(trimmed), 512)]))
	if strings.Contains(lowerHead, "<mpd") && (strings.Contains(lowerHead, "urn:mpeg:dash") || strings.Contains(lowerHead, "<period") || strings.Contains(lowerHead, "mediaPresentationDuration") || strings.Contains(lowerHead, "mediapresentationduration")) {
		return MagicMatch{Ext: ".mpd", Mime: "application/dash+xml", Kind: "dash", Certain: true}
	}

	// 3. Images
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return MagicMatch{Ext: ".jpg", Mime: "image/jpeg", Kind: "direct", Certain: true}
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return MagicMatch{Ext: ".png", Mime: "image/png", Kind: "direct", Certain: true}
	}
	if len(data) >= 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))) {
		return MagicMatch{Ext: ".gif", Mime: "image/gif", Kind: "direct", Certain: true}
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return MagicMatch{Ext: ".webp", Mime: "image/webp", Kind: "direct", Certain: true}
	}
	if len(data) >= 2 && data[0] == 'B' && data[1] == 'M' && len(data) >= 14 {
		// Verify BMP reserved bytes are zero
		if data[6] == 0 && data[7] == 0 && data[8] == 0 && data[9] == 0 {
			return MagicMatch{Ext: ".bmp", Mime: "image/bmp", Kind: "direct", Certain: true}
		}
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x00, 0x00, 0x01, 0x00}) {
		return MagicMatch{Ext: ".ico", Mime: "image/x-icon", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && (bytes.Equal(data[:4], []byte{0x49, 0x49, 0x2A, 0x00}) || bytes.Equal(data[:4], []byte{0x4D, 0x4D, 0x00, 0x2A})) {
		return MagicMatch{Ext: ".tif", Mime: "image/tiff", Kind: "direct", Certain: true}
	}
	if len(data) >= 12 && bytes.HasPrefix(data, []byte{0x00, 0x00, 0x00, 0x0C, 0x6A, 0x50, 0x20, 0x20}) {
		return MagicMatch{Ext: ".jp2", Mime: "image/jp2", Kind: "direct", Certain: true}
	}
	if bytes.HasPrefix(trimmed, []byte("<svg")) || (bytes.HasPrefix(trimmed, []byte("<?xml")) && strings.Contains(lowerHead, "<svg")) {
		return MagicMatch{Ext: ".svg", Mime: "image/svg+xml", Kind: "direct", Certain: true}
	}

	// 4. ISO Base Media File Format (MP4, MOV, M4A, AVIF, HEIC, 3GP)
	if len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) {
		brand := string(data[8:12])
		switch brand {
		case "avif", "avis":
			return MagicMatch{Ext: ".avif", Mime: "image/avif", Kind: "direct", Certain: true}
		case "heic", "heix", "hevc", "hevx", "mif1", "msf1":
			return MagicMatch{Ext: ".heic", Mime: "image/heic", Kind: "direct", Certain: true}
		case "qt  ":
			return MagicMatch{Ext: ".mov", Mime: "video/quicktime", Kind: "direct", Certain: true}
		case "M4A ", "M4B ":
			return MagicMatch{Ext: ".m4a", Mime: "audio/mp4", Kind: "direct", Certain: true}
		case "M4V ":
			return MagicMatch{Ext: ".m4v", Mime: "video/x-m4v", Kind: "direct", Certain: true}
		case "3gp4", "3gp5", "3gp6", "3g2a":
			return MagicMatch{Ext: ".3gp", Mime: "video/3gpp", Kind: "direct", Certain: true}
		default:
			return MagicMatch{Ext: ".mp4", Mime: "video/mp4", Kind: "direct", Certain: true}
		}
	}

	// 5. Video containers
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		if bytes.Contains(data[:min(len(data), 128)], []byte("webm")) {
			return MagicMatch{Ext: ".webm", Mime: "video/webm", Kind: "direct", Certain: true}
		}
		return MagicMatch{Ext: ".mkv", Mime: "video/x-matroska", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && bytes.HasPrefix(data, []byte("FLV\x01")) {
		return MagicMatch{Ext: ".flv", Mime: "video/x-flv", Kind: "direct", Certain: true}
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("AVI ")) {
		return MagicMatch{Ext: ".avi", Mime: "video/x-msvideo", Kind: "direct", Certain: true}
	}
	if len(data) >= 16 && bytes.Equal(data[:8], []byte{0x30, 0x26, 0xB2, 0x75, 0x8E, 0x66, 0xCF, 0x11}) {
		return MagicMatch{Ext: ".wmv", Mime: "video/x-ms-wmv", Kind: "direct", Certain: true}
	}
	if len(data) >= 377 && data[0] == 0x47 && data[188] == 0x47 && data[376] == 0x47 {
		return MagicMatch{Ext: ".ts", Mime: "video/mp2t", Kind: "direct", Certain: true}
	}

	// 6. Audio
	if len(data) >= 3 && bytes.HasPrefix(data, []byte("ID3")) {
		return MagicMatch{Ext: ".mp3", Mime: "audio/mpeg", Kind: "direct", Certain: true}
	}
	if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 && (data[1]&0x18) != 0x08 && (data[1]&0x06) != 0x00 {
		// MPEG audio frame sync (MP3 / AAC ADTS)
		if (data[1] & 0x06) == 0x00 {
			return MagicMatch{Ext: ".aac", Mime: "audio/aac", Kind: "direct", Certain: false}
		}
		return MagicMatch{Ext: ".mp3", Mime: "audio/mpeg", Kind: "direct", Certain: false}
	}
	if len(data) >= 4 && bytes.HasPrefix(data, []byte("fLaC")) {
		return MagicMatch{Ext: ".flac", Mime: "audio/flac", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && bytes.HasPrefix(data, []byte("OggS")) {
		if bytes.Contains(data[:min(len(data), 64)], []byte("OpusHead")) {
			return MagicMatch{Ext: ".opus", Mime: "audio/opus", Kind: "direct", Certain: true}
		}
		return MagicMatch{Ext: ".ogg", Mime: "audio/ogg", Kind: "direct", Certain: true}
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WAVE")) {
		return MagicMatch{Ext: ".wav", Mime: "audio/wav", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && bytes.HasPrefix(data, []byte("MThd")) {
		return MagicMatch{Ext: ".mid", Mime: "audio/midi", Kind: "direct", Certain: true}
	}

	// 7. Documents & Archives
	if len(data) >= 5 && bytes.HasPrefix(data, []byte("%PDF-")) {
		return MagicMatch{Ext: ".pdf", Mime: "application/pdf", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x50, 0x4B, 0x03, 0x04}) {
		// ZIP-based formats: peek for APK / DOCX / XLSX / PPTX / EPUB
		head := data[:min(len(data), 4096)]
		switch {
		case bytes.Contains(head, []byte("AndroidManifest.xml")):
			return MagicMatch{Ext: ".apk", Mime: "application/vnd.android.package-archive", Kind: "direct", Certain: true}
		case bytes.Contains(head, []byte("word/")):
			return MagicMatch{Ext: ".docx", Mime: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Kind: "direct", Certain: true}
		case bytes.Contains(head, []byte("xl/")):
			return MagicMatch{Ext: ".xlsx", Mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Kind: "direct", Certain: true}
		case bytes.Contains(head, []byte("ppt/")):
			return MagicMatch{Ext: ".pptx", Mime: "application/vnd.openxmlformats-officedocument.presentationml.presentation", Kind: "direct", Certain: true}
		case bytes.Contains(head, []byte("application/epub+zip")):
			return MagicMatch{Ext: ".epub", Mime: "application/epub+zip", Kind: "direct", Certain: true}
		default:
			return MagicMatch{Ext: ".zip", Mime: "application/zip", Kind: "direct", Certain: true}
		}
	}
	if len(data) >= 7 && bytes.HasPrefix(data, []byte("Rar!\x1A\x07")) {
		return MagicMatch{Ext: ".rar", Mime: "application/vnd.rar", Kind: "direct", Certain: true}
	}
	if len(data) >= 6 && bytes.Equal(data[:6], []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}) {
		return MagicMatch{Ext: ".7z", Mime: "application/x-7z-compressed", Kind: "direct", Certain: true}
	}
	if len(data) >= 2 && data[0] == 0x1F && data[1] == 0x8B {
		return MagicMatch{Ext: ".gz", Mime: "application/gzip", Kind: "direct", Certain: true}
	}
	if len(data) >= 3 && bytes.HasPrefix(data, []byte("BZh")) {
		return MagicMatch{Ext: ".bz2", Mime: "application/x-bzip2", Kind: "direct", Certain: true}
	}
	if len(data) >= 6 && bytes.Equal(data[:6], []byte{0xFD, 0x37, 0x7A, 0x58, 0x5A, 0x00}) {
		return MagicMatch{Ext: ".xz", Mime: "application/x-xz", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x28, 0xB5, 0x2F, 0xFD}) {
		return MagicMatch{Ext: ".zst", Mime: "application/zstd", Kind: "direct", Certain: true}
	}
	if len(data) >= 265 && bytes.Equal(data[257:262], []byte("ustar")) {
		return MagicMatch{Ext: ".tar", Mime: "application/x-tar", Kind: "direct", Certain: true}
	}

	// 8. Executables / Disk Images / Fonts / DB
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x7F, 'E', 'L', 'F'}) {
		return MagicMatch{Ext: ".bin", Mime: "application/x-executable", Kind: "direct", Certain: true}
	}
	if len(data) >= 2 && data[0] == 'M' && data[1] == 'Z' && len(data) >= 64 {
		return MagicMatch{Ext: ".exe", Mime: "application/vnd.microsoft.portable-executable", Kind: "direct", Certain: false}
	}
	if len(data) >= 16 && bytes.HasPrefix(data, []byte("SQLite format 3\x00")) {
		return MagicMatch{Ext: ".sqlite", Mime: "application/vnd.sqlite3", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && bytes.HasPrefix(data, []byte("wOF2")) {
		return MagicMatch{Ext: ".woff2", Mime: "font/woff2", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && bytes.HasPrefix(data, []byte("wOFF")) {
		return MagicMatch{Ext: ".woff", Mime: "font/woff", Kind: "direct", Certain: true}
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x00, 0x61, 0x73, 0x6D}) {
		return MagicMatch{Ext: ".wasm", Mime: "application/wasm", Kind: "direct", Certain: true}
	}
	if len(data) >= 11 && bytes.HasPrefix(data, []byte("d8:announce")) {
		return MagicMatch{Ext: ".torrent", Mime: "application/x-bittorrent", Kind: "direct", Certain: true}
	}

	// 9. HTML page detection
	if strings.HasPrefix(lowerHead, "<!doctype html") || strings.HasPrefix(lowerHead, "<html") ||
		(strings.Contains(lowerHead, "<head") && strings.Contains(lowerHead, "<body")) ||
		strings.Contains(lowerHead, "<meta ") || strings.Contains(lowerHead, "<title>") {
		return MagicMatch{Ext: ".html", Mime: "text/html", Kind: "html", Certain: true}
	}

	// 10. Fallback to Go stdlib http.DetectContentType
	detected := http.DetectContentType(data[:min(len(data), 512)])
	baseMime := normalizeMime(detected)
	if baseMime != "" && baseMime != "application/octet-stream" && baseMime != "text/plain" {
		if ext := ExtensionFromMime(baseMime); ext != "" {
			kind := "direct"
			if baseMime == "text/html" {
				kind = "html"
			}
			return MagicMatch{Ext: ext, Mime: baseMime, Kind: kind, Certain: false}
		}
	}
	return MagicMatch{}
}

// ParseContentDisposition extracts filename from Content-Disposition header,
// handling RFC 5987 (filename*=UTF-8''...), URL escaping, and non-UTF8 GBK filenames.
func ParseContentDisposition(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(header)
	if err == nil {
		if fn := strings.TrimSpace(params["filename"]); fn != "" {
			return decodePossiblyGarbledName(fn)
		}
	}

	// Manual RFC 5987 filename*= fallback
	reExt := regexp.MustCompile(`(?i)filename\*\s*=\s*([^;]+)`)
	if m := reExt.FindStringSubmatch(header); len(m) == 2 {
		val := strings.Trim(strings.TrimSpace(m[1]), `"'`)
		if parts := strings.SplitN(val, "''", 2); len(parts) == 2 {
			if unesc, err := url.PathUnescape(parts[1]); err == nil && unesc != "" {
				return decodePossiblyGarbledName(unesc)
			}
		}
	}

	// Manual filename= fallback
	reSimple := regexp.MustCompile(`(?i)filename\s*=\s*"([^"]+)"|filename\s*=\s*([^;]+)`)
	if m := reSimple.FindStringSubmatch(header); len(m) >= 2 {
		raw := m[1]
		if raw == "" && len(m) > 2 {
			raw = m[2]
		}
		raw = strings.Trim(strings.TrimSpace(raw), `"'`)
		if raw != "" {
			return decodePossiblyGarbledName(raw)
		}
	}
	return ""
}

func decodePossiblyGarbledName(s string) string {
	if unesc, err := url.QueryUnescape(s); err == nil && unesc != "" && !strings.Contains(unesc, "\x00") {
		s = unesc
	}
	if !utf8.ValidString(s) {
		if dec, err := simplifiedchinese.GB18030.NewDecoder().String(s); err == nil && utf8.ValidString(dec) {
			s = dec
		}
	}
	return SanitizeFilename(path.Base(strings.ReplaceAll(s, "\\", "/")))
}

// FilenameFromURL extracts a clean filename candidate from a URL path or query parameter.
func FilenameFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	// Check common query params that specify filename
	q := u.Query()
	for _, key := range []string{"filename", "file", "name", "attname", "download"} {
		if v := strings.TrimSpace(q.Get(key)); v != "" {
			return decodePossiblyGarbledName(v)
		}
	}
	p := strings.TrimSuffix(u.Path, "/")
	if p == "" || p == "/" {
		return ""
	}
	base := path.Base(p)
	if base == "." || base == "/" {
		return ""
	}
	return decodePossiblyGarbledName(base)
}

var (
	dynamicScriptExts = map[string]bool{
		".php": true, ".aspx": true, ".asp": true, ".jsp": true, ".jspx": true,
		".do": true, ".action": true, ".ashx": true, ".cgi": true, ".cfm": true,
		".bin": true, ".dat": true, ".octet": true, ".download": true, ".tmp": true,
		".stream": true, ".file": true, ".raw": true, ".part": true,
	}
	knownMediaExts = map[string]string{
		".jpg": "image", ".jpeg": "image", ".png": "image", ".gif": "image",
		".webp": "image", ".bmp": "image", ".avif": "image", ".heic": "image",
		".mp4": "video", ".mkv": "video", ".webm": "video", ".mov": "video",
		".flv": "video", ".avi": "video", ".ts": "video", ".m4v": "video",
		".mp3": "audio", ".flac": "audio", ".ogg": "audio", ".wav": "audio", ".m4a": "audio", ".opus": "audio",
	}
	invalidFileChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
)

// ResolveFilename combines Content-Disposition, URL path, Magic Bytes, and Content-Type
// to produce a reliable filename with proper extension (e.g. `stream` -> `stream.jpg`).
func ResolveFilename(rawURL, contentDisposition, contentType string, magic MagicMatch) (filename, original, detectedExt, source string, fixed bool) {
	cdName := ParseContentDisposition(contentDisposition)
	urlName := FilenameFromURL(rawURL)

	baseName := cdName
	nameSource := "content_disposition"
	if baseName == "" {
		baseName = urlName
		nameSource = "url_path"
	}
	if baseName == "" {
		baseName = "download"
		nameSource = "fallback"
	}
	original = baseName

	headerMime := normalizeMime(contentType)
	headerExt := ExtensionFromMime(headerMime)

	// Decide authoritative extension & detection source
	targetExt := ""
	if magic.Ext != "" && magic.Kind != "html" {
		targetExt = magic.Ext
		source = "magic_bytes"
	} else if headerExt != "" && headerMime != "application/octet-stream" && headerMime != "text/plain" && headerMime != "text/html" {
		targetExt = headerExt
		source = "content_type"
	} else {
		source = nameSource
	}

	curExt := strings.ToLower(path.Ext(baseName))
	// Guard against fake "extensions" like `v1.2026` or very long dotted strings
	if len(curExt) > 10 || strings.ContainsAny(curExt, " ()[]") {
		curExt = ""
	}

	if targetExt != "" {
		detectedExt = targetExt
		switch {
		case curExt == "":
			// Classic `stream` -> `stream.jpg`!
			filename = baseName + targetExt
			fixed = true
		case dynamicScriptExts[curExt]:
			// e.g. `download.php` -> `download.jpg`
			stem := strings.TrimSuffix(baseName, path.Ext(baseName))
			if stem == "" {
				stem = "download"
			}
			filename = stem + targetExt
			fixed = true
		case curExt == ".html" || curExt == ".htm":
			// Binary payload served under .html URL
			stem := strings.TrimSuffix(baseName, path.Ext(baseName))
			filename = stem + targetExt
			fixed = true
		case magic.Certain && isDifferentExtension(curExt, targetExt):
			// Keep compound tar archives intact (.tar.gz)
			if targetExt == ".gz" && strings.HasSuffix(strings.ToLower(baseName), ".tar.gz") {
				filename = baseName
			} else if targetExt == ".zip" && (curExt == ".apk" || curExt == ".jar" || curExt == ".docx" || curExt == ".xlsx" || curExt == ".pptx" || curExt == ".epub" || curExt == ".ipa" || curExt == ".xpi") {
				filename = baseName
			} else if curExt != "" && knownMediaExts[curExt] != "" && curExt != targetExt {
				// Mismatched media extension (e.g. .jpg actually contains .webp or .mp4)
				stem := strings.TrimSuffix(baseName, path.Ext(baseName))
				filename = stem + targetExt
				fixed = true
			} else {
				filename = baseName
			}
		default:
			filename = baseName
		}
	} else {
		filename = baseName
		detectedExt = curExt
	}

	filename = SanitizeFilename(filename)
	if filename == "" {
		filename = "download" + detectedExt
	}
	return filename, original, detectedExt, source, fixed
}

func isDifferentExtension(a, b string) bool {
	a = strings.ToLower(a)
	b = strings.ToLower(b)
	if a == b {
		return false
	}
	if (a == ".jpg" && b == ".jpeg") || (a == ".jpeg" && b == ".jpg") {
		return false
	}
	if (a == ".tif" && b == ".tiff") || (a == ".tiff" && b == ".tif") {
		return false
	}
	return true
}

func SanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = invalidFileChars.ReplaceAllString(name, "_")
	name = strings.Trim(name, ". ")
	if len(name) > 200 {
		ext := path.Ext(name)
		if len(ext) < 16 {
			stem := name[:200-len(ext)]
			name = stem + ext
		} else {
			name = name[:200]
		}
	}
	return name
}

func normalizeMime(ct string) string {
	ct = strings.TrimSpace(ct)
	if ct == "" {
		return ""
	}
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = ct[:idx]
	}
	return strings.ToLower(strings.TrimSpace(ct))
}

var mimeToExt = map[string]string{
	"image/jpeg":                     ".jpg",
	"image/jpg":                      ".jpg",
	"image/png":                      ".png",
	"image/gif":                      ".gif",
	"image/webp":                     ".webp",
	"image/bmp":                      ".bmp",
	"image/x-ms-bmp":                 ".bmp",
	"image/svg+xml":                  ".svg",
	"image/x-icon":                   ".ico",
	"image/vnd.microsoft.icon":       ".ico",
	"image/tiff":                     ".tif",
	"image/avif":                     ".avif",
	"image/heic":                     ".heic",
	"image/heif":                     ".heic",
	"video/mp4":                      ".mp4",
	"video/x-m4v":                    ".m4v",
	"video/webm":                     ".webm",
	"video/x-matroska":               ".mkv",
	"video/quicktime":                ".mov",
	"video/x-flv":                    ".flv",
	"video/x-msvideo":                ".avi",
	"video/mp2t":                     ".ts",
	"video/3gpp":                     ".3gp",
	"video/x-ms-wmv":                 ".wmv",
	"audio/mpeg":                     ".mp3",
	"audio/mp3":                      ".mp3",
	"audio/mp4":                      ".m4a",
	"audio/x-m4a":                    ".m4a",
	"audio/flac":                     ".flac",
	"audio/x-flac":                   ".flac",
	"audio/ogg":                      ".ogg",
	"audio/opus":                     ".opus",
	"audio/wav":                      ".wav",
	"audio/x-wav":                    ".wav",
	"audio/aac":                      ".aac",
	"application/pdf":                ".pdf",
	"application/zip":                ".zip",
	"application/x-zip-compressed":   ".zip",
	"application/vnd.rar":            ".rar",
	"application/x-rar-compressed":   ".rar",
	"application/x-7z-compressed":    ".7z",
	"application/gzip":               ".gz",
	"application/x-gzip":             ".gz",
	"application/x-bzip2":            ".bz2",
	"application/x-xz":               ".xz",
	"application/zstd":               ".zst",
	"application/x-tar":              ".tar",
	"application/vnd.android.package-archive": ".apk",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":       ".xlsx",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",
	"application/epub+zip":           ".epub",
	"application/json":               ".json",
	"application/xml":                ".xml",
	"text/csv":                       ".csv",
	"text/markdown":                  ".md",
	"application/x-bittorrent":       ".torrent",
	"application/vnd.apple.mpegurl":  ".m3u8",
	"application/x-mpegurl":          ".m3u8",
	"audio/mpegurl":                  ".m3u8",
	"application/dash+xml":           ".mpd",
}

func ExtensionFromMime(m string) string {
	m = normalizeMime(m)
	if ext, ok := mimeToExt[m]; ok {
		return ext
	}
	if exts, err := mime.ExtensionsByType(m); err == nil && len(exts) > 0 {
		return exts[0]
	}
	return ""
}

func CategoryFromFilename(filename, mimeType string) string {
	ext := strings.ToLower(path.Ext(filename))
	m := normalizeMime(mimeType)
	switch ext {
	case ".mp4", ".mkv", ".webm", ".mov", ".avi", ".flv", ".ts", ".m4v", ".wmv", ".3gp", ".rmvb", ".m3u8", ".mpd":
		return "Videos"
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".svg", ".ico", ".tif", ".tiff", ".avif", ".heic", ".jp2", ".psd":
		return "Images"
	case ".mp3", ".flac", ".wav", ".ogg", ".opus", ".m4a", ".aac", ".wma", ".mid":
		return "Audio"
	case ".zip", ".rar", ".7z", ".tar", ".gz", ".bz2", ".xz", ".zst", ".tgz":
		return "Archives"
	case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".md", ".epub", ".csv", ".json", ".xml":
		return "Documents"
	case ".exe", ".msi", ".dmg", ".pkg", ".apk", ".ipa", ".deb", ".rpm", ".appimage", ".iso", ".img":
		return "Software"
	}
	switch {
	case strings.HasPrefix(m, "video/"):
		return "Videos"
	case strings.HasPrefix(m, "image/"):
		return "Images"
	case strings.HasPrefix(m, "audio/"):
		return "Audio"
	}
	return "Others"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
