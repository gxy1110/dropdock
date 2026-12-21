package sniffer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"dropdock/server/internal/model"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestMagicBytesStreamToJPG(t *testing.T) {
	jpegBytes := append([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}, make([]byte, 128)...)
	magic := DetectMagic(jpegBytes)
	if magic.Ext != ".jpg" || magic.Mime != "image/jpeg" || !magic.Certain {
		t.Fatalf("expected JPEG magic match, got %+v", magic)
	}

	name, orig, ext, src, fixed := ResolveFilename("https://cdn.example.com/media/stream?token=123", "", "application/octet-stream", magic)
	if name != "stream.jpg" || orig != "stream" || ext != ".jpg" || src != "magic_bytes" || !fixed {
		t.Fatalf("unexpected filename resolution: name=%q orig=%q ext=%q src=%q fixed=%v", name, orig, ext, src, fixed)
	}
	if cat := CategoryFromFilename(name, magic.Mime); cat != "Images" {
		t.Fatalf("expected Images category, got %q", cat)
	}
}

func TestMagicBytesDynamicPHPFallback(t *testing.T) {
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	magic := DetectMagic(pngBytes)
	name, _, _, _, fixed := ResolveFilename("https://site.test/download.php?id=99", "", "application/octet-stream", magic)
	if name != "download.png" || !fixed {
		t.Fatalf("expected download.png, got %q (fixed=%v)", name, fixed)
	}
}

func TestContentDispositionUTF8AndGBK(t *testing.T) {
	n1 := ParseContentDisposition(`attachment; filename*=UTF-8''%E6%B5%8B%E8%AF%95%E8%A7%86%E9%A2%91.mp4`)
	if n1 != "测试视频.mp4" {
		t.Fatalf("RFC5987 decode failed: got %q", n1)
	}
	gbkRaw, err := simplifiedchinese.GB18030.NewEncoder().String("中文图片.jpg")
	if err != nil {
		t.Fatal(err)
	}
	n2 := ParseContentDisposition(`attachment; filename="` + gbkRaw + `"`)
	if n2 != "中文图片.jpg" {
		t.Fatalf("GBK decode failed: got %q", n2)
	}
}

func TestSniffHTMLMedia(t *testing.T) {
	htmlDoc := `<html><head><title>测试番剧第1集</title>
		<meta property="og:image" content="https://img.example.com/cover.jpg" />
	</head><body>
		<script>var playUrl = "https:\/\/cdn.example.com\/live\/index.m3u8?auth=abc";</script>
		<video src="/videos/clip.mp4"></video>
	</body></html>`
	cands := SniffHTMLMedia("https://video.example.com/watch/1", htmlDoc)
	if len(cands) < 3 {
		t.Fatalf("expected at least 3 media candidates, got %d: %+v", len(cands), cands)
	}
	if cands[0].Type != "hls" || cands[0].URL != "https://cdn.example.com/live/index.m3u8?auth=abc" {
		t.Fatalf("expected HLS candidate first, got %+v", cands[0])
	}
}

func TestProberEndToEndStreamAndDisguisedM3U8(t *testing.T) {
	jpegPayload := append([]byte{0xFF, 0xD8, 0xFF, 0xE1}, make([]byte, 2048)...)
	masterM3U8 := `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=1200000,RESOLUTION=1280x720
720p/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=4500000,RESOLUTION=1920x1080
1080p/index.m3u8
`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/stream":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Accept-Ranges", "bytes")
			if r.Header.Get("Range") != "" {
				w.Header().Set("Content-Range", "bytes 0-2051/2052")
				w.WriteHeader(http.StatusPartialContent)
			}
			_, _ = w.Write(jpegPayload)
		case "/play/thumb.jpg":
			// Disguised .jpg URL serving an HLS manifest!
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(masterM3U8))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prober := NewProber("StreamDock-Test/1.0", nil)

	// Case 1: extensionless stream -> stream.jpg
	res1, err := prober.Probe(context.Background(), model.ProbeRequest{URL: srv.URL + "/api/stream"}, "")
	if err != nil {
		t.Fatalf("probe stream failed: %v", err)
	}
	if res1.Filename != "stream.jpg" || !res1.ExtensionFixed || res1.Engine != model.EngineHTTP || !res1.SupportsRange {
		t.Fatalf("unexpected stream probe result: %+v", res1)
	}

	// Case 2: disguised .jpg URL containing #EXTM3U -> detected as HLS with 2 variants and .mp4 output!
	res2, err := prober.Probe(context.Background(), model.ProbeRequest{URL: srv.URL + "/play/thumb.jpg"}, "")
	if err != nil {
		t.Fatalf("probe m3u8 failed: %v", err)
	}
	if res2.Engine != model.EngineHLS || len(res2.Variants) != 2 || res2.Filename != "thumb.mp4" {
		t.Fatalf("unexpected HLS probe result: %+v", res2)
	}
}
