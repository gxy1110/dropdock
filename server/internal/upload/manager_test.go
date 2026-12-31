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

func TestClearAndDeleteCompletedUploadHistory(t *testing.T) {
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

	completeFile := func(name string, body []byte) string {
		t.Helper()
		st, _, err := mgr.InitSession(InitRequest{
			RootID:             "main",
			TargetDir:          "",
			Filename:           name,
			FileSize:           int64(len(body)),
			Fingerprint:        "fp_" + name,
			ConflictPolicy:     ConflictOverwrite,
			PreferredChunkSize: 1024 * 1024,
		})
		if err != nil {
			t.Fatalf("init %s: %v", name, err)
		}
		if _, err := mgr.WriteChunk(context.Background(), st.UploadID, "", 0, shaHex(body), bytes.NewReader(body)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		if _, err := mgr.CompleteSession(st.UploadID, ""); err != nil {
			t.Fatalf("complete %s: %v", name, err)
		}
		return st.UploadID
	}

	id1 := completeFile("one.txt", []byte("hello one"))
	id2 := completeFile("two.txt", []byte("hello two"))

	// Keep one active session that must survive ClearFinishedSessions
	active, _, err := mgr.InitSession(InitRequest{
		RootID:             "main",
		Filename:           "still-active.bin",
		FileSize:           1024,
		Fingerprint:        "fp_active",
		PreferredChunkSize: 1024 * 1024,
	})
	if err != nil {
		t.Fatalf("init active: %v", err)
	}

	// Single-item delete of a completed history record
	if err := mgr.CancelSession(id1, ""); err != nil {
		t.Fatalf("delete completed session %s: %v", id1, err)
	}
	if _, err := mgr.GetSessionStatus(id1, ""); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected deleted completed session to be gone, got %v", err)
	}
	// Disk file for id1 must remain untouched
	if got, err := os.ReadFile(filepath.Join(rootDir, "one.txt")); err != nil || string(got) != "hello one" {
		t.Fatalf("expected one.txt intact on disk, got %q err=%v", string(got), err)
	}

	// Bulk clear finished records
	cleared, err := mgr.ClearFinishedSessions()
	if err != nil {
		t.Fatalf("ClearFinishedSessions: %v", err)
	}
	if cleared != 1 {
		t.Fatalf("expected 1 cleared finished session (id2), got %d", cleared)
	}
	if _, err := mgr.GetSessionStatus(id2, ""); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected cleared completed session %s to be gone, got %v", id2, err)
	}
	// Disk file for id2 must remain untouched
	if got, err := os.ReadFile(filepath.Join(rootDir, "two.txt")); err != nil || string(got) != "hello two" {
		t.Fatalf("expected two.txt intact on disk, got %q err=%v", string(got), err)
	}

	// Active session must still exist
	sessions, err := mgr.ListSessions(50)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].UploadID != active.UploadID || sessions[0].Status != StatusActive {
		t.Fatalf("expected only active session %s to remain, got %+v", active.UploadID, sessions)
	}
}
