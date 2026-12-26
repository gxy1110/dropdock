package tg

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"dropdock/server/internal/model"
	"dropdock/server/internal/storage"
)

func TestParseFFprobeJSONRotation(t *testing.T) {
	raw := `{
		"streams": [
			{
				"codec_type": "video",
				"codec_name": "hevc",
				"pix_fmt": "yuv420p10le",
				"width": 1920,
				"height": 1080,
				"duration": "42.6",
				"side_data_list": [
					{"side_data_type": "Display Matrix", "rotation": -90}
				]
			},
			{
				"codec_type": "audio",
				"codec_name": "aac"
			}
		],
		"format": {"duration": "42.6", "size": "123456"}
	}`
	info, err := ParseFFprobeJSON([]byte(raw))
	if err != nil {
		t.Fatalf("ParseFFprobeJSON failed: %v", err)
	}
	if info.Width != 1080 || info.Height != 1920 {
		t.Fatalf("expected rotated 1080x1920, got %dx%d", info.Width, info.Height)
	}
	if info.RawWidth != 1920 || info.RawHeight != 1080 {
		t.Fatalf("expected raw 1920x1080, got %dx%d", info.RawWidth, info.RawHeight)
	}
	if info.VideoCodec != "hevc" || info.PixFmt != "yuv420p10le" {
		t.Fatalf("unexpected codec/pixfmt: %+v", info)
	}
	if info.DurationSec < 42.5 || info.DurationSec > 42.7 {
		t.Fatalf("unexpected duration: %v", info.DurationSec)
	}
}

func TestDecideVideoAction3Tier(t *testing.T) {
	cases := []struct {
		name   string
		info   MediaInfo
		ext    string
		mode   string
		expect VideoAction
	}{
		{
			name:   "H264 8-bit MP4 AAC direct",
			info:   MediaInfo{VideoCodec: "h264", PixFmt: "yuv420p", RawWidth: 1920, RawHeight: 1080, AudioCodec: "aac"},
			ext:    ".mp4",
			mode:   "smart",
			expect: VideoActionDirect,
		},
		{
			name:   "H264 8-bit MKV Opus fast remux",
			info:   MediaInfo{VideoCodec: "h264", PixFmt: "yuv420p", RawWidth: 1920, RawHeight: 1080, AudioCodec: "opus"},
			ext:    ".mkv",
			mode:   "smart",
			expect: VideoActionRemux,
		},
		{
			name:   "HEVC 10-bit smart transcode",
			info:   MediaInfo{VideoCodec: "hevc", PixFmt: "yuv420p10le", RawWidth: 1920, RawHeight: 1080, AudioCodec: "aac"},
			ext:    ".mp4",
			mode:   "smart",
			expect: VideoActionTranscode,
		},
		{
			name:   "H264 odd width forces transcode",
			info:   MediaInfo{VideoCodec: "h264", PixFmt: "yuv420p", RawWidth: 1919, RawHeight: 1080, AudioCodec: "aac"},
			ext:    ".mp4",
			mode:   "smart",
			expect: VideoActionTranscode,
		},
		{
			name:   "HEVC in remux_only falls back to document",
			info:   MediaInfo{VideoCodec: "hevc", PixFmt: "yuv420p", RawWidth: 1920, RawHeight: 1080, AudioCodec: "aac"},
			ext:    ".mkv",
			mode:   "remux_only",
			expect: VideoActionSendAsDoc,
		},
		{
			name:   "none mode keeps direct",
			info:   MediaInfo{VideoCodec: "hevc", PixFmt: "yuv420p10le", RawWidth: 1920, RawHeight: 1080},
			ext:    ".mkv",
			mode:   "none",
			expect: VideoActionDirect,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecideVideoAction(tc.info, tc.ext, tc.mode)
			if got != tc.expect {
				t.Fatalf("got %s, want %s", got, tc.expect)
			}
		})
	}
}

func TestFormatLocalFileURI(t *testing.T) {
	maps := []model.TGPathMapping{
		{DropDockPrefix: "/data/uploads", BotAPIPrefix: "/shared/uploads"},
		{DropDockPrefix: "/data", BotAPIPrefix: "/shared"},
	}
	uri, ok := FormatLocalFileURI("/data/uploads/my #1 video (test).mp4", maps)
	if !ok {
		t.Fatalf("expected mapping match")
	}
	want := "file:///shared/uploads/my%20%231%20video%20%28test%29.mp4"
	if uri != want {
		t.Fatalf("got %q, want %q", uri, want)
	}
	if _, ok := FormatLocalFileURI("/other/file.mp4", maps); ok {
		t.Fatalf("expected unmatched prefix to return false")
	}
}

func TestSendVideoMultipartIncludesAttachThumbAnd429Retry(t *testing.T) {
	tmp := t.TempDir()
	vidPath := filepath.Join(tmp, "sample.mp4")
	thumbPath := filepath.Join(tmp, "thumb.jpg")
	_ = os.WriteFile(vidPath, []byte("fake-mp4-bytes"), 0o644)
	_ = os.WriteFile(thumbPath, []byte("fake-jpeg-thumb"), 0o644)

	var attempts atomic.Int32
	var gotThumbField, gotThumbBytes, gotDuration, gotWidth, gotHeight, gotStreaming string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Errorf("ParseMultipartForm failed: %v", err)
			w.WriteHeader(500)
			return
		}
		gotThumbField = r.FormValue("thumbnail")
		gotDuration = r.FormValue("duration")
		gotWidth = r.FormValue("width")
		gotHeight = r.FormValue("height")
		gotStreaming = r.FormValue("supports_streaming")
		if f, _, err := r.FormFile("thumb"); err == nil {
			raw, _ := io.ReadAll(f)
			gotThumbBytes = string(raw)
			_ = f.Close()
		}

		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			// Simulate Telegram 429 rate limit on first try
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":          false,
				"error_code":  429,
				"description": "Too Many Requests: retry after 1",
				"parameters":  map[string]any{"retry_after": 1},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"result": map[string]any{"message_id": 999},
		})
	}))
	defer srv.Close()

	cli := NewClient(srv.URL, "12345:SECRETTOKEN", true, []model.TGPathMapping{
		{DropDockPrefix: filepath.ToSlash(tmp), BotAPIPrefix: "/mounted"},
	})
	var rateLimited int
	msg, err := cli.SendVideo(context.Background(), SendVideoOptions{
		ChatID:          "-10012345",
		MessageThreadID: 77,
		VideoPath:       vidPath,
		DisplayFilename: "sample.mp4",
		ThumbPath:       thumbPath,
		Duration:        65,
		Width:           1080,
		Height:          1920,
		Caption:         "test cap",
	}, nil, func(waitSec int) {
		rateLimited = waitSec
	})
	if err != nil {
		t.Fatalf("SendVideo failed: %v", err)
	}
	if msg.MessageID != 999 {
		t.Fatalf("unexpected message id: %d", msg.MessageID)
	}
	if attempts.Load() != 2 || rateLimited == 0 {
		t.Fatalf("expected 429 retry (attempts=%d, wait=%d)", attempts.Load(), rateLimited)
	}
	if gotThumbField != "attach://thumb" || gotThumbBytes != "fake-jpeg-thumb" {
		t.Fatalf("thumbnail not sent properly: field=%q bytes=%q", gotThumbField, gotThumbBytes)
	}
	if gotDuration != "65" || gotWidth != "1080" || gotHeight != "1920" || gotStreaming != "true" {
		t.Fatalf("metadata mismatch: dur=%s %sx%s stream=%s", gotDuration, gotWidth, gotHeight, gotStreaming)
	}
}

func TestSplitZipPartsReassemble(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "payload.bin")
	payload := bytes.Repeat([]byte("DropDockSplitZipTest!"), 10000) // ~210 KB
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(tmp, "work")
	_ = os.MkdirAll(work, 0o755)
	parts, err := CreateSplitZipParts(src, work, "payload.bin", 70*1024)
	if err != nil {
		t.Fatalf("CreateSplitZipParts failed: %v", err)
	}
	if len(parts) < 3 {
		t.Fatalf("expected >= 3 split parts, got %d", len(parts))
	}
	var merged bytes.Buffer
	for _, p := range parts {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Size() > 70*1024 {
			t.Fatalf("part %s exceeded limit: %d", p, fi.Size())
		}
		b, _ := os.ReadFile(p)
		merged.Write(b)
	}
	zr, err := zip.NewReader(bytes.NewReader(merged.Bytes()), int64(merged.Len()))
	if err != nil {
		t.Fatalf("reassembled zip invalid: %v", err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "payload.bin" {
		t.Fatalf("unexpected zip entries: %+v", zr.File)
	}
	rc, _ := zr.File[0].Open()
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, payload) {
		t.Fatalf("reassembled content mismatch")
	}
}

func TestTGProfileStorageAndDedup(t *testing.T) {
	db, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	p := model.TGProfile{
		Name:             "My Group",
		Enabled:          true,
		IsDefault:        true,
		APIBase:          "http://127.0.0.1:8081",
		BotToken:         "8344061509:AAHSecretTokenValue1234",
		ChatID:           "-1003906757195",
		MessageThreadID:  12,
		LocalPathEnabled: true,
		DedupEnabled:     true,
	}
	if err := db.SaveTGProfile(&p, true); err != nil {
		t.Fatal(err)
	}
	if p.BotToken != "" || !p.HasBotToken || !strings.Contains(p.BotTokenMask, "****") {
		t.Fatalf("expected token redacted in response: %+v", p)
	}
	if p.MaxSegmentMB != 1800 {
		t.Fatalf("expected local bot api default 1800MB, got %d", p.MaxSegmentMB)
	}

	sec, err := db.GetTGProfileSecrets(p.ID)
	if err != nil || sec.BotToken != "8344061509:AAHSecretTokenValue1234" {
		t.Fatalf("decrypted token mismatch: %v", err)
	}

	if err := db.RecordTGPushHistory(p.ID, p.ChatID, 12, "fp_abc", "video.mp4", 1024, []int64{42}); err != nil {
		t.Fatal(err)
	}
	rec, err := db.FindTGPushHistory(p.ID, p.ChatID, 12, "fp_abc")
	if err != nil || rec == nil || len(rec.MessageIDs) != 1 || rec.MessageIDs[0] != 42 {
		t.Fatalf("dedup lookup failed: %+v, err=%v", rec, err)
	}
	// Different thread ID must NOT match dedup
	recOther, err := db.FindTGPushHistory(p.ID, p.ChatID, 99, "fp_abc")
	if err != nil || recOther != nil {
		t.Fatalf("expected nil for different thread id, got %+v", recOther)
	}
}
