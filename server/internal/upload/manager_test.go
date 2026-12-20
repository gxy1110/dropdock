package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"dropdock/server/internal/config"
	"dropdock/server/internal/storage"
)

func shaHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestConcurrentChunkResumeAndFinalize(t *testing.T) {
	dataDir := t.TempDir()
	rootDir := t.TempDir()
	db, err := storage.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.EnsureDefaults("Test"); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		DataDir:        dataDir,
		MaxChunkSizeMB: 16,
		Roots: []config.RootConfig{
			{ID: "main", Name: "Main", Path: rootDir},
		},
	}
	mgr := NewManager(cfg, db)

	// 2.5 MiB payload split into 3 chunks of 1 MiB each
	payload := bytes.Repeat([]byte("DropDock-Resumable-Data-"), 110000) // ~2.64 MB
	const chunkSize int64 = 1 * 1024 * 1024

	initReq := InitRequest{
		RootID:             "main",
		TargetDir:          "nested/folder",
		Filename:           "movie.bin",
		FileSize:           int64(len(payload)),
		Fingerprint:        "fp_test_123",
		ConflictPolicy:     ConflictRename,
		PreferredChunkSize: chunkSize,
	}

	st, resumed, err := mgr.InitSession(initReq)
	if err != nil || resumed {
		t.Fatalf("init failed: resumed=%v err=%v", resumed, err)
	}
	if st.TotalChunks != 3 {
		t.Fatalf("expected 3 chunks, got %d", st.TotalChunks)
	}

	// Upload chunk 2 (out of order) first, then reject corrupted chunk 0
	c2 := payload[2*chunkSize:]
	if _, err := mgr.WriteChunk(context.Background(), st.UploadID, "", 2, shaHex(c2), bytes.NewReader(c2)); err != nil {
		t.Fatalf("chunk 2 failed: %v", err)
	}

	c0 := payload[:chunkSize]
	if _, err := mgr.WriteChunk(context.Background(), st.UploadID, "", 0, shaHex([]byte("wrong")), bytes.NewReader(c0)); !errors.Is(err, ErrChunkHashMismatch) {
		t.Fatalf("expected hash mismatch error, got %v", err)
	}

	// Re-init with same fingerprint -> must resume and show only chunk 2 completed
	st2, resumed2, err := mgr.InitSession(initReq)
	if err != nil || !resumed2 || st2.UploadID != st.UploadID {
		t.Fatalf("expected resume of %s, got id=%s resumed=%v err=%v", st.UploadID, st2.UploadID, resumed2, err)
	}
	if len(st2.UploadedChunks) != 1 || st2.UploadedChunks[0] != 2 {
		t.Fatalf("expected uploaded_chunks=[2], got %v", st2.UploadedChunks)
	}

	// Upload remaining chunks 0 and 1
	c1 := payload[chunkSize : 2*chunkSize]
	if _, err := mgr.WriteChunk(context.Background(), st.UploadID, "", 0, shaHex(c0), bytes.NewReader(c0)); err != nil {
		t.Fatalf("chunk 0 retry failed: %v", err)
	}
	if _, err := mgr.WriteChunk(context.Background(), st.UploadID, "", 1, shaHex(c1), bytes.NewReader(c1)); err != nil {
		t.Fatalf("chunk 1 failed: %v", err)
	}

	res, err := mgr.CompleteSession(st.UploadID, "")
	if err != nil {
		t.Fatalf("complete failed: %v", err)
	}
	if res.FinalPath != "nested/folder/movie.bin" {
		t.Fatalf("unexpected final path: %s", res.FinalPath)
	}

	got, err := os.ReadFile(filepath.Join(rootDir, "nested", "folder", "movie.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("final assembled file bytes do not match original payload")
	}
}
