package links

import (
	"os"
	"path/filepath"
	"testing"

	"dropdock/server/internal/config"
	"dropdock/server/internal/storage"
)

func TestLinkSyncOnRenameMoveDeleteAndExternalPrune(t *testing.T) {
	dataDir := t.TempDir()
	rootDir := t.TempDir()
	db, err := storage.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cfg := &config.Config{
		DataDir: dataDir,
		Roots:   []config.RootConfig{{ID: "uploads", Name: "Uploads", Path: rootDir}},
	}
	svc := NewService(cfg, db)

	if err := os.MkdirAll(filepath.Join(rootDir, "docs", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	fileA := filepath.Join(rootDir, "docs", "sub", "report.xlsx")
	if err := os.WriteFile(fileA, []byte("excel-content"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create share link on nested file + collect link on parent folder
	fileLink, err := svc.Create(CreateRequest{Type: TypeShare, RootID: "uploads", RelPath: "docs/sub/report.xlsx"})
	if err != nil {
		t.Fatal(err)
	}
	dirLink, err := svc.Create(CreateRequest{Type: TypeCollect, RootID: "uploads", RelPath: "docs"})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Rename file -> link must follow new filename
	fileB := filepath.Join(rootDir, "docs", "sub", "report-v2.xlsx")
	if err := os.Rename(fileA, fileB); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.SyncMovedPath("uploads", "docs/sub/report.xlsx", "docs/sub/report-v2.xlsx"); err != nil || n != 1 {
		t.Fatalf("expected 1 updated link on file rename, got n=%d err=%v", n, err)
	}
	gotFile, err := svc.GetByCode(fileLink.Code)
	if err != nil || gotFile.RelPath != "docs/sub/report-v2.xlsx" || !gotFile.TargetExists {
		t.Fatalf("expected link to follow renamed file, got %+v err=%v", gotFile, err)
	}

	// 2. Move parent folder docs -> archive/docs -> BOTH dir link and nested file link must follow!
	if err := os.MkdirAll(filepath.Join(rootDir, "archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(rootDir, "docs"), filepath.Join(rootDir, "archive", "docs")); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.SyncMovedPath("uploads", "docs", "archive/docs"); err != nil || n != 2 {
		t.Fatalf("expected 2 updated links on folder move, got n=%d err=%v", n, err)
	}
	gotFile, _ = svc.GetByCode(fileLink.Code)
	gotDir, _ := svc.GetByCode(dirLink.Code)
	if gotFile.RelPath != "archive/docs/sub/report-v2.xlsx" || !gotFile.TargetExists {
		t.Fatalf("nested file link did not follow folder move: %+v", gotFile)
	}
	if gotDir.RelPath != "archive/docs" || !gotDir.TargetExists {
		t.Fatalf("folder link did not follow folder move: %+v", gotDir)
	}

	// 3. Delete file -> file link removed, folder link kept
	if err := os.Remove(filepath.Join(rootDir, "archive", "docs", "sub", "report-v2.xlsx")); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.DeleteByPathPrefix("uploads", "archive/docs/sub/report-v2.xlsx"); err != nil || n != 1 {
		t.Fatalf("expected 1 deleted link, got n=%d err=%v", n, err)
	}
	if _, err := svc.GetByCode(fileLink.Code); err == nil {
		t.Fatal("deleted file link should no longer exist")
	}

	// 4. External deletion of folder -> List() auto-prunes orphaned link
	if err := os.RemoveAll(filepath.Join(rootDir, "archive", "docs")); err != nil {
		t.Fatal(err)
	}
	remaining, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected orphaned link to be pruned automatically, got %d remaining", len(remaining))
	}
}
