package fsops

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveInRootBlocksTraversalAndReserved(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "movies"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, rel, err := ResolveInRoot(root, "movies/demo.mkv"); err != nil || rel != "movies/demo.mkv" {
		t.Fatalf("expected valid path, got rel=%q err=%v", rel, err)
	}

	bad := []string{
		"../etc/passwd",
		"movies/../../outside",
		".upload_tmp/secret.part",
		".trash/item",
		"a/\x00/b",
	}
	for _, p := range bad {
		if _, _, err := ResolveInRoot(root, p); err == nil {
			t.Fatalf("expected error for bad path %q, got nil", p)
		}
	}
}

func TestUniqueFilename(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "archive.tar.gz"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	name, _ := UniqueFilename(dir, "archive.tar.gz")
	if name != "archive (1).tar.gz" {
		t.Fatalf("expected 'archive (1).tar.gz', got %q", name)
	}
}
