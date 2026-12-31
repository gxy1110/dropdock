package dl

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dropdock/server/internal/model"
	"dropdock/server/internal/storage"
)

func buildValidTSPackets(count int) []byte {
	out := make([]byte, count*tsPacketSize)
	for i := 0; i < count; i++ {
		out[i*tsPacketSize] = tsSyncByte
		out[i*tsPacketSize+1] = 0x40
		out[i*tsPacketSize+2] = byte(i + 1)
	}
	return out
}

func TestCleanDisguisedTSStripsFakePNGHeader(t *testing.T) {
	fakePNG := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, bytes.Repeat([]byte{0x11}, 95)...)
	realTS := buildValidTSPackets(5)
	disguised := append(fakePNG, realTS...)

	cleaned, wasCleaned := CleanDisguisedTS(disguised)
	if !wasCleaned {
		t.Fatalf("expected disguised PNG+TS segment to be cleaned")
	}
	if !bytes.Equal(cleaned, realTS) {
		t.Fatalf("cleaned bytes mismatch: got len %d, want %d", len(cleaned), len(realTS))
	}

	unchanged, was2 := CleanDisguisedTS(realTS)
	if was2 || !bytes.Equal(unchanged, realTS) {
		t.Fatalf("clean TS should not be altered")
	}

	fmp4 := append([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, make([]byte, 400)...)
	unchangedFMP4, was3 := CleanDisguisedTS(fmp4)
	if was3 || !bytes.Equal(unchangedFMP4, fmp4) {
		t.Fatalf("fMP4 segment should not be altered")
	}
}

func TestDecryptAES128CBC(t *testing.T) {
	key := []byte("0123456789abcdef")
	iv := []byte("abcdef0123456789")
	plain := buildValidTSPackets(3)
	padLen := aes.BlockSize - (len(plain) % aes.BlockSize)
	padded := append(append([]byte(nil), plain...), bytes.Repeat([]byte{byte(padLen)}, padLen)...)

	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	enc := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(enc, padded)

	dec, err := decryptAES128CBC(enc, key, iv)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if !bytes.Equal(dec, plain) {
		t.Fatalf("decrypted content mismatch")
	}
}

func TestHTTPEngineMultiThreadDownload(t *testing.T) {
	payload := make([]byte, 1200*1024)
	if _, err := rand.Read(payload); err != nil {
		t.Fatal(err)
	}
	wantHash := sha256.Sum256(payload)
	modTime := time.Now().UTC()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "big.bin", modTime, bytes.NewReader(payload))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	db, err := storage.OpenWithKey(filepath.Join(tmp, "data"), "test-secret-key-123456")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	task := &model.Task{
		ID:            "task-mt-1",
		URL:           srv.URL + "/big.bin",
		FinalURL:      srv.URL + "/big.bin",
		Engine:        model.EngineHTTP,
		Status:        model.StatusDownloading,
		RootID:        "downloads",
		Filename:      "big.bin",
		TotalSize:     int64(len(payload)),
		SupportsRange: true,
		Threads:       4,
	}
	if err := db.CreateDownloadTask(task); err != nil {
		t.Fatal(err)
	}

	eng := NewHTTPEngine(db, filepath.Join(tmp, "temp"), nil)
	if err := eng.Download(context.Background(), task, model.DefaultSettings(), func(*model.Task) {}); err != nil {
		t.Fatalf("multi-thread download failed: %v", err)
	}

	gotBytes, err := os.ReadFile(eng.PartFilePath(task.ID))
	if err != nil {
		t.Fatal(err)
	}
	gotHash := sha256.Sum256(gotBytes)
	if gotHash != wantHash {
		t.Fatalf("multi-thread downloaded file hash mismatch (got len %d, want %d)", len(gotBytes), len(payload))
	}
}

func TestDownloadTaskCustomAdvancedParamsPersistence(t *testing.T) {
	tmp := t.TempDir()
	db, err := storage.OpenWithKey(filepath.Join(tmp, "data"), "test-secret-key-123456")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	task := &model.Task{
		ID:               "dl_adv_01",
		URL:              "https://example.com/watch?v=123",
		Engine:           model.EngineYTDLP,
		Status:           model.StatusPaused,
		RootID:           "downloads",
		Filename:         "custom-name.mkv",
		OriginalFilename: "",
		Threads:          12,
		SpeedLimit:       5 * 1024 * 1024,
		Headers:          map[string]string{"Referer": "https://example.com/", "Cookie": "sid=abc"},
		ProxyURL:         "http://127.0.0.1:7890",
		InsecureTLS:      true,
		OutputFormat:     "mkv",
		YTDLPFormat:      "bestvideo[height<=1080]+bestaudio/best",
		YTDLPExtraArgs:   `--write-subs --sub-langs "zh-Hans,en"`,
		CookieID:         "ck_demo123",
		DuplicatePolicy:  model.DuplicateOverwrite,
		MaxRetries:       7,
		AllowSkipBadSegs: false,
	}
	if err := db.CreateDownloadTask(task); err != nil {
		t.Fatalf("CreateDownloadTask: %v", err)
	}

	got, err := db.GetDownloadTask(task.ID)
	if err != nil {
		t.Fatalf("GetDownloadTask: %v", err)
	}
	if got.YTDLPExtraArgs != task.YTDLPExtraArgs ||
		got.CookieID != task.CookieID ||
		got.DuplicatePolicy != model.DuplicateOverwrite ||
		got.MaxRetries != 7 ||
		got.SpeedLimit != 5*1024*1024 ||
		got.AllowSkipBadSegs != false ||
		got.Headers["Referer"] != "https://example.com/" ||
		got.Headers["Cookie"] != "sid=abc" {
		t.Fatalf("round-trip advanced fields mismatch: %+v", got)
	}
}
