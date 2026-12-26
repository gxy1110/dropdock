package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dropdock/server/internal/config"
)

func TestPreviewTextSliceAndSVGSandboxAndRange(t *testing.T) {
	rootDir := t.TempDir()
	txtFile := filepath.Join(rootDir, "big.log")
	content := strings.Repeat("hello-世界-", 500) // > 5KB with multi-byte UTF-8
	if err := os.WriteFile(txtFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	svgFile := filepath.Join(rootDir, "vector.svg")
	if err := os.WriteFile(svgFile, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := &Server{
		cfg: &config.Config{
			Roots: []config.RootConfig{{ID: "uploads", Name: "Uploads", Path: rootDir}},
		},
		previewSem: make(chan struct{}, 2),
	}

	// 1. Bounded UTF-8 text preview slice
	req := httptest.NewRequest(http.MethodGet, "/api/files/preview?root=uploads&path=big.log&max_bytes=100", nil)
	rec := httptest.NewRecorder()
	srv.handlePreviewFile(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Preview-Truncated") != "true" {
		t.Fatalf("expected X-Preview-Truncated=true, got %q", rec.Header().Get("X-Preview-Truncated"))
	}
	if len(rec.Body.Bytes()) > 100 || len(rec.Body.Bytes()) == 0 {
		t.Fatalf("unexpected slice len: %d", len(rec.Body.Bytes()))
	}

	// 2. SVG must carry sandbox CSP header and inline Content-Disposition
	req2 := httptest.NewRequest(http.MethodGet, "/api/files/preview?root=uploads&path=vector.svg", nil)
	rec2 := httptest.NewRecorder()
	srv.handlePreviewFile(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("svg expected 200, got %d", rec2.Code)
	}
	if !strings.Contains(rec2.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("expected sandbox CSP for svg, got %q", rec2.Header().Get("Content-Security-Policy"))
	}
	if !strings.HasPrefix(rec2.Header().Get("Content-Disposition"), "inline;") {
		t.Fatalf("expected inline Content-Disposition, got %q", rec2.Header().Get("Content-Disposition"))
	}

	// 3. HTTP Range 206 support
	req3 := httptest.NewRequest(http.MethodGet, "/api/files/preview?root=uploads&path=big.log", nil)
	req3.Header.Set("Range", "bytes=0-19")
	rec3 := httptest.NewRecorder()
	srv.handlePreviewFile(rec3, req3)
	if rec3.Code != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", rec3.Code)
	}
	if rec3.Body.Len() != 20 {
		t.Fatalf("expected 20 bytes, got %d", rec3.Body.Len())
	}
}
