package openlist

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"dropdock/server/internal/config"
	"dropdock/server/internal/fsops"
	"dropdock/server/internal/model"
	"dropdock/server/internal/storage"
)

func makeFakeJWT(exp time.Time) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	pay, _ := json.Marshal(map[string]any{"username": "admin", "exp": exp.Unix()})
	return hdr + "." + base64.RawURLEncoding.EncodeToString(pay) + ".sig"
}

func TestAuthProviderRefreshAndStreamPutRetry(t *testing.T) {
	var loginCount atomic.Int32
	var putAttempts atomic.Int32
	var receivedBody []byte
	var receivedFilePath string
	var mu sync.Mutex

	tok1 := makeFakeJWT(time.Now().Add(2 * time.Hour))
	tok2 := makeFakeJWT(time.Now().Add(48 * time.Hour))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login", "/api/auth/login/hash":
			n := loginCount.Add(1)
			tok := tok1
			if n >= 2 {
				tok = tok2
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]string{"token": tok},
			})
		case "/api/fs/put":
			attempt := putAttempts.Add(1)
			body, _ := io.ReadAll(r.Body)
			if r.Header.Get("Authorization") == tok1 && attempt == 1 {
				// Simulate OpenList's quirky HTTP 200 + JSON {"code": 401} after reading body!
				_ = json.NewEncoder(w).Encode(map[string]any{
					"code":    401,
					"message": "token is expired",
				})
				return
			}
			mu.Lock()
			receivedBody = body
			receivedFilePath = r.Header.Get("File-Path")
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{"task": map[string]string{"id": "up-task-99"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	localFile := filepath.Join(tmp, "测试视频.mp4")
	payload := bytes.Repeat([]byte("DropDock-OpenList-Stream-Payload-"), 1024)
	if err := os.WriteFile(localFile, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	ap := NewAuthProvider(AuthConfig{
		BaseURL:  srv.URL,
		AuthMode: "password",
		Username: "admin",
		Password: "secret",
	}, nil)
	cli := NewClient(ap)

	tid, err := cli.PutStream(context.Background(), "/阿里云盘/合集/测试视频.mp4", localFile, true, nil)
	if err != nil {
		t.Fatalf("PutStream failed: %v", err)
	}
	if tid != "up-task-99" {
		t.Fatalf("unexpected tid: %s", tid)
	}
	if loginCount.Load() != 2 {
		t.Fatalf("expected 2 logins (initial + 401 refresh), got %d", loginCount.Load())
	}
	if putAttempts.Load() != 2 {
		t.Fatalf("expected 2 put attempts, got %d", putAttempts.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if !bytes.Equal(receivedBody, payload) {
		t.Fatalf("retried stream PUT body mismatch: got %d bytes, want %d", len(receivedBody), len(payload))
	}
	decodedPath, _ := url.PathUnescape(receivedFilePath)
	if decodedPath != "/阿里云盘/合集/测试视频.mp4" {
		t.Fatalf("File-Path header mismatch: raw=%q decoded=%q", receivedFilePath, decodedPath)
	}
}

func TestDedupSmartTiered(t *testing.T) {
	tmp := t.TempDir()
	filePath := filepath.Join(tmp, "movie.mkv")
	content := []byte("exact-movie-bytes-1234567890")
	if err := os.WriteFile(filePath, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha1.Sum(content)
	sha1Hex := hex.EncodeToString(sum[:])

	// Case 1: Same name + same size + no remote hash -> skip_identical
	d1, err := DecideDuplicate(filePath, int64(len(content)), "movie.mkv", []model.OpenListRemoteEntry{
		{Name: "movie.mkv", Size: int64(len(content))},
	}, "skip")
	if err != nil || d1.Action != ActionSkipIdentical {
		t.Fatalf("case 1 expected skip_identical, got %+v err=%v", d1, err)
	}

	// Case 2: Same name + same size + matching SHA1 -> skip_identical
	d2, err := DecideDuplicate(filePath, int64(len(content)), "movie.mkv", []model.OpenListRemoteEntry{
		{Name: "movie.mkv", Size: int64(len(content)), HashInfo: map[string]string{"sha1": sha1Hex}},
	}, "overwrite")
	if err != nil || d2.Action != ActionSkipIdentical {
		t.Fatalf("case 2 expected skip_identical even when conflict=overwrite, got %+v err=%v", d2, err)
	}

	// Case 3: Same name + same size + MISMATCHED SHA1 -> conflict (overwrite)
	d3, err := DecideDuplicate(filePath, int64(len(content)), "movie.mkv", []model.OpenListRemoteEntry{
		{Name: "movie.mkv", Size: int64(len(content)), HashInfo: map[string]string{"sha1": "0000000000000000000000000000000000000000"}},
	}, "overwrite")
	if err != nil || d3.Action != ActionOverwrite {
		t.Fatalf("case 3 expected overwrite on hash mismatch, got %+v err=%v", d3, err)
	}

	// Case 4: Different size + conflict=rename -> generates "movie (1).mkv"
	d4, err := DecideDuplicate(filePath, int64(len(content)), "movie.mkv", []model.OpenListRemoteEntry{
		{Name: "movie.mkv", Size: 999},
	}, "rename")
	if err != nil || d4.Action != ActionRenameAndUpload || d4.TargetName != "movie (1).mkv" {
		t.Fatalf("case 4 expected rename -> movie (1).mkv, got %+v err=%v", d4, err)
	}
}

func TestCopyFlowSourceRefreshPollingAndSafeCleanup(t *testing.T) {
	var mu sync.Mutex
	srcRefreshed := false
	mkdirPaths := []string{}
	copyCalled := false
	pollCount := 0
	remoteFiles := map[string][]model.OpenListRemoteEntry{
		"/cloud": {},
	}
	failTask := false

	tok := makeFakeJWT(time.Now().Add(24 * time.Hour))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]string{"token": tok}})
		case "/api/fs/get":
			var req struct{ Path string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			_, exists := remoteFiles[req.Path]
			mu.Unlock()
			if exists {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]any{"name": filepath.Base(req.Path), "is_dir": true}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 500, "message": "object not found"})
		case "/api/fs/mkdir":
			var req struct{ Path string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			mkdirPaths = append(mkdirPaths, req.Path)
			remoteFiles[req.Path] = []model.OpenListRemoteEntry{}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 200})
		case "/api/fs/list":
			var req struct {
				Path    string `json:"path"`
				Refresh bool   `json:"refresh"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			if req.Path == "/local/uploads/sub" && req.Refresh {
				srcRefreshed = true
			}
			items := remoteFiles[req.Path]
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{"content": items},
			})
		case "/api/fs/copy":
			mu.Lock()
			copyCalled = true
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{"tasks": []map[string]string{{"id": "copy-tid-1"}}},
			})
		case "/api/task/copy/info":
			mu.Lock()
			pollCount++
			st := TaskStateRunning
			pct := 50.0
			errMsg := ""
			if failTask {
				st = TaskStateFailed
				errMsg = "cloud quota full"
			} else if pollCount >= 2 {
				st = TaskStateSucceeded
				pct = 100
				remoteFiles["/cloud/target"] = append(remoteFiles["/cloud/target"], model.OpenListRemoteEntry{
					Name: "demo.bin", Size: 12,
				})
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": RemoteTaskInfo{ID: "copy-tid-1", State: st, Progress: pct, Error: errMsg},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	uploadRoot := filepath.Join(tmp, "uploads")
	_ = os.MkdirAll(filepath.Join(uploadRoot, "sub"), 0o755)
	localFile := filepath.Join(uploadRoot, "sub", "demo.bin")
	_ = os.WriteFile(localFile, []byte("hello-world!"), 0o644)

	cfg := &config.Config{
		DataDir: filepath.Join(tmp, "data"),
		Roots:   []config.RootConfig{{ID: "uploads", Name: "Uploads", Path: uploadRoot}},
	}
	db, err := storage.Open(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_ = db.EnsureDefaults("Test")

	prof := &model.OpenListProfile{
		Name:                  "Local OL",
		BaseURL:               srv.URL,
		AuthMode:              "password",
		Username:              "admin",
		Password:              "pass",
		DefaultTargetDir:      "/cloud/target",
		DefaultTransferMode:   "auto",
		DefaultConflictPolicy: "skip",
		DefaultLocalAction:    "delete",
		PathMappings: []model.OpenListPathMapping{
			{RootID: "uploads", OpenListMountPath: "/local/uploads"},
		},
		Enabled: true,
	}
	if err := db.SaveOpenListProfile(prof, true, false); err != nil {
		t.Fatal(err)
	}

	trash := fsops.NewTrashService(cfg, db)
	mgr := NewManager(cfg, db, trash, nil, nil)
	defer mgr.Stop()

	jobs, err := mgr.EnqueueManual(model.CreateOpenListJobRequest{
		ProfileID: prof.ID,
		RootID:    "uploads",
		Paths:     []string{"sub/demo.bin"},
		RemoteDir: "/cloud/target",
	})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("EnqueueManual failed: jobs=%d err=%v", len(jobs), err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := db.GetOpenListJob(jobs[0].ID)
		if j != nil && j.Status == model.CloudStatusCompleted {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	jFinal, _ := db.GetOpenListJob(jobs[0].ID)
	if jFinal.Status != model.CloudStatusCompleted || jFinal.TransferMode != "copy" {
		t.Fatalf("expected completed copy job, got status=%s mode=%s err=%s", jFinal.Status, jFinal.TransferMode, jFinal.ErrorMessage)
	}

	mu.Lock()
	okRefresh := srcRefreshed
	okCopy := copyCalled
	mu.Unlock()
	if !okRefresh || !okCopy {
		t.Fatalf("expected source refresh (%v) and copy (%v) both true", okRefresh, okCopy)
	}
	if _, statErr := os.Stat(localFile); !os.IsNotExist(statErr) {
		t.Fatalf("expected local file deleted AFTER OpenList confirmed Succeeded")
	}

	// Second run: recreate exact same file -> MUST be skipped as identical without calling /api/fs/copy again!
	_ = os.WriteFile(localFile, []byte("hello-world!"), 0o644)
	mu.Lock()
	copyCalled = false
	mu.Unlock()

	jobs2, err := mgr.EnqueueManual(model.CreateOpenListJobRequest{
		ProfileID:   prof.ID,
		RootID:      "uploads",
		Paths:       []string{"sub/demo.bin"},
		RemoteDir:   "/cloud/target",
		LocalAction: "keep",
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := db.GetOpenListJob(jobs2[0].ID)
		if j != nil && (j.Status == model.CloudStatusSkipped || j.Status == model.CloudStatusCompleted || j.Status == model.CloudStatusFailed) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	j2, _ := db.GetOpenListJob(jobs2[0].ID)
	if j2.Status != model.CloudStatusSkipped {
		t.Fatalf("expected second identical transfer to be skipped, got %s (%s)", j2.Status, j2.ErrorMessage)
	}
	mu.Lock()
	calledAgain := copyCalled
	mu.Unlock()
	if calledAgain {
		t.Fatalf("expected /api/fs/copy NOT to be called when identical file exists")
	}

	// Third run: OpenList task fails -> local file MUST NOT be deleted even with local_action="delete"!
	otherFile := filepath.Join(uploadRoot, "sub", "fail.bin")
	_ = os.WriteFile(otherFile, []byte("must-survive"), 0o644)
	mu.Lock()
	failTask = true
	pollCount = 0
	mu.Unlock()

	jobs3, err := mgr.EnqueueManual(model.CreateOpenListJobRequest{
		ProfileID:   prof.ID,
		RootID:      "uploads",
		Paths:       []string{"sub/fail.bin"},
		RemoteDir:   "/cloud/target",
		LocalAction: "delete",
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := db.GetOpenListJob(jobs3[0].ID)
		if j != nil && j.Status == model.CloudStatusFailed {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	j3, _ := db.GetOpenListJob(jobs3[0].ID)
	if j3.Status != model.CloudStatusFailed {
		t.Fatalf("expected failed status, got %s", j3.Status)
	}
	if _, statErr := os.Stat(otherFile); statErr != nil {
		t.Fatalf("CRITICAL: local file was deleted despite OpenList task failure! %v", statErr)
	}
	_ = fmt.Sprintf("verified %d mkdir calls", len(mkdirPaths))
}
