package openlist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dropdock/server/internal/model"
)

// OpenList async task states (AList / OpenList v3 & v4 standard enum).
const (
	TaskStatePending      = 0
	TaskStateRunning      = 1
	TaskStateSucceeded    = 2
	TaskStateCanceling    = 3
	TaskStateCanceled     = 4
	TaskStateErrored      = 5
	TaskStateFailing      = 6
	TaskStateFailed       = 7
	TaskStateWaitingRetry = 8
	TaskStateBeforeRetry  = 9
)

type RemoteTaskInfo struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Creator  string  `json:"creator"`
	State    int     `json:"state"`
	Status   string  `json:"status"`
	Progress float64 `json:"progress"`
	Error    string  `json:"error"`
}

type Client struct {
	auth *AuthProvider
}

func NewClient(auth *AuthProvider) *Client {
	return &Client{auth: auth}
}

func (c *Client) Auth() *AuthProvider {
	return c.auth
}

type apiEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (c *Client) postJSON(ctx context.Context, apiPath string, payload any) (*apiEnvelope, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	raw, httpStatus, err := c.auth.DoAuthenticated(ctx, func(token string) (*http.Request, error) {
		req, rErr := http.NewRequest(http.MethodPost, c.auth.BaseURL()+apiPath, bytes.NewReader(bodyBytes))
		if rErr != nil {
			return nil, rErr
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", token)
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("openlist %s returned invalid JSON (HTTP %d): %w", apiPath, httpStatus, err)
	}
	return &env, nil
}

func (c *Client) getJSON(ctx context.Context, apiPath string) (*apiEnvelope, error) {
	raw, httpStatus, err := c.auth.DoAuthenticated(ctx, func(token string) (*http.Request, error) {
		req, rErr := http.NewRequest(http.MethodGet, c.auth.BaseURL()+apiPath, nil)
		if rErr != nil {
			return nil, rErr
		}
		req.Header.Set("Authorization", token)
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("openlist %s returned invalid JSON (HTTP %d): %w", apiPath, httpStatus, err)
	}
	return &env, nil
}

// TestConnection verifies credentials by authenticating and querying /api/me (and listing root).
func (c *Client) TestConnection(ctx context.Context) (string, error) {
	env, err := c.getJSON(ctx, "/api/me")
	if err != nil {
		return "", err
	}
	if env.Code != 200 {
		return "", fmt.Errorf("openlist /api/me failed (code=%d): %s", env.Code, env.Message)
	}
	var me struct {
		Username string `json:"username"`
		BasePath string `json:"base_path"`
	}
	_ = json.Unmarshal(env.Data, &me)
	if me.Username == "" {
		return "连接成功", nil
	}
	return fmt.Sprintf("连接成功（账号：%s，根路径：%s）", me.Username, me.BasePath), nil
}

// NormalizeRemotePath cleans an OpenList virtual path so it always starts with "/".
func NormalizeRemotePath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if p == "" {
		return "/"
	}
	cleaned := path.Clean("/" + p)
	if cleaned == "." || cleaned == "" {
		return "/"
	}
	return cleaned
}

// EncodeFilePathHeader URL-encodes each path segment for OpenList's File-Path HTTP header,
// preserving "/" separators while safely encoding Chinese/spaces/special characters.
func EncodeFilePathHeader(remotePath string) string {
	norm := NormalizeRemotePath(remotePath)
	parts := strings.Split(strings.TrimPrefix(norm, "/"), "/")
	for i, seg := range parts {
		parts[i] = url.PathEscape(seg)
	}
	return "/" + strings.Join(parts, "/")
}

type rawRemoteItem struct {
	Name      string          `json:"name"`
	Size      int64           `json:"size"`
	IsDir     bool            `json:"is_dir"`
	Modified  string          `json:"modified"`
	Sign      string          `json:"sign"`
	HashInfo  json.RawMessage `json:"hash_info"`
	HashInfo2 json.RawMessage `json:"hashinfo"`
}

func parseHashInfo(raw json.RawMessage) map[string]string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	// Case 1: JSON object {"sha1": "...", "md5": "..."}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err == nil && len(m) > 0 {
		clean := make(map[string]string, len(m))
		for k, v := range m {
			if tv := strings.TrimSpace(v); tv != "" {
				clean[strings.ToLower(strings.TrimSpace(k))] = tv
			}
		}
		if len(clean) > 0 {
			return clean
		}
	}
	// Case 2: Stringified JSON "{\"sha1\":\"...\"}" (some AList/OpenList builds return a JSON string)
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && strings.TrimSpace(s) != "" && s != "null" {
		var m2 map[string]string
		if err := json.Unmarshal([]byte(s), &m2); err == nil && len(m2) > 0 {
			clean := make(map[string]string, len(m2))
			for k, v := range m2 {
				if tv := strings.TrimSpace(v); tv != "" {
					clean[strings.ToLower(strings.TrimSpace(k))] = tv
				}
			}
			if len(clean) > 0 {
				return clean
			}
		}
	}
	return nil
}

func convertRawItem(it rawRemoteItem) model.OpenListRemoteEntry {
	hi := parseHashInfo(it.HashInfo)
	if len(hi) == 0 {
		hi = parseHashInfo(it.HashInfo2)
	}
	return model.OpenListRemoteEntry{
		Name:     it.Name,
		Size:     it.Size,
		IsDir:    it.IsDir,
		Modified: it.Modified,
		Sign:     it.Sign,
		HashInfo: hi,
	}
}

// ListDir queries POST /api/fs/list. When refresh=true, OpenList bypasses its directory cache
// and rescans the underlying local disk or cloud drive.
func (c *Client) ListDir(ctx context.Context, remotePath string, refresh bool) ([]model.OpenListRemoteEntry, error) {
	norm := NormalizeRemotePath(remotePath)
	env, err := c.postJSON(ctx, "/api/fs/list", map[string]any{
		"path":     norm,
		"password": "",
		"page":     1,
		"per_page": 0, // 0 returns all items in OpenList
		"refresh":  refresh,
	})
	if err != nil {
		return nil, err
	}
	if env.Code != 200 {
		return nil, fmt.Errorf("openlist fs/list %q failed (code=%d): %s", norm, env.Code, env.Message)
	}
	var data struct {
		Content []rawRemoteItem `json:"content"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return nil, fmt.Errorf("decode fs/list data: %w", err)
	}
	out := make([]model.OpenListRemoteEntry, 0, len(data.Content))
	for _, it := range data.Content {
		out = append(out, convertRawItem(it))
	}
	return out, nil
}

// GetFile queries POST /api/fs/get for a single path. Returns (nil, nil) if object does not exist.
func (c *Client) GetFile(ctx context.Context, remotePath string) (*model.OpenListRemoteEntry, error) {
	norm := NormalizeRemotePath(remotePath)
	env, err := c.postJSON(ctx, "/api/fs/get", map[string]any{
		"path":     norm,
		"password": "",
	})
	if err != nil {
		return nil, err
	}
	if env.Code != 200 {
		low := strings.ToLower(env.Message)
		if strings.Contains(low, "not found") || strings.Contains(low, "not exist") || env.Code == 404 {
			return nil, nil
		}
		return nil, fmt.Errorf("openlist fs/get %q failed (code=%d): %s", norm, env.Code, env.Message)
	}
	var item rawRemoteItem
	if err := json.Unmarshal(env.Data, &item); err != nil {
		return nil, err
	}
	res := convertRawItem(item)
	return &res, nil
}

// Mkdir calls POST /api/fs/mkdir for a single directory path.
func (c *Client) Mkdir(ctx context.Context, remotePath string) error {
	norm := NormalizeRemotePath(remotePath)
	if norm == "/" {
		return nil
	}
	env, err := c.postJSON(ctx, "/api/fs/mkdir", map[string]any{
		"path": norm,
	})
	if err != nil {
		return err
	}
	if env.Code != 200 {
		low := strings.ToLower(env.Message)
		if strings.Contains(low, "exist") || strings.Contains(low, "already") {
			return nil
		}
		return fmt.Errorf("openlist fs/mkdir %q failed (code=%d): %s", norm, env.Code, env.Message)
	}
	return nil
}

// EnsureDir recursively creates missing subdirectories along remoteDir.
// An optional verifiedCache avoids redundant API round-trips within a batch.
func (c *Client) EnsureDir(ctx context.Context, remoteDir string, verifiedCache *sync.Map) error {
	norm := NormalizeRemotePath(remoteDir)
	if norm == "/" {
		return nil
	}
	if verifiedCache != nil {
		if _, ok := verifiedCache.Load(norm); ok {
			return nil
		}
	}
	// Fast check: if target directory already exists, skip segment creation.
	if ent, err := c.GetFile(ctx, norm); err == nil && ent != nil && ent.IsDir {
		if verifiedCache != nil {
			verifiedCache.Store(norm, true)
		}
		return nil
	}

	parts := strings.Split(strings.TrimPrefix(norm, "/"), "/")
	cur := ""
	for _, seg := range parts {
		if seg == "" {
			continue
		}
		cur += "/" + seg
		if verifiedCache != nil {
			if _, ok := verifiedCache.Load(cur); ok {
				continue
			}
		}
		// Never attempt to mkdir top-level mount root blindly; check existence first.
		if ent, err := c.GetFile(ctx, cur); err == nil && ent != nil && ent.IsDir {
			if verifiedCache != nil {
				verifiedCache.Store(cur, true)
			}
			continue
		}
		if err := c.Mkdir(ctx, cur); err != nil {
			// Re-verify in case a concurrent worker created the directory simultaneously.
			if ent, gErr := c.GetFile(ctx, cur); gErr == nil && ent != nil && ent.IsDir {
				if verifiedCache != nil {
					verifiedCache.Store(cur, true)
				}
				continue
			}
			return err
		}
		if verifiedCache != nil {
			verifiedCache.Store(cur, true)
		}
	}
	return nil
}

// Remove deletes one or more entries inside dir via POST /api/fs/remove.
func (c *Client) Remove(ctx context.Context, dir string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	norm := NormalizeRemotePath(dir)
	env, err := c.postJSON(ctx, "/api/fs/remove", map[string]any{
		"dir":   norm,
		"names": names,
	})
	if err != nil {
		return err
	}
	if env.Code != 200 {
		return fmt.Errorf("openlist fs/remove failed (code=%d): %s", env.Code, env.Message)
	}
	return nil
}

// Copy invokes POST /api/fs/copy and returns any async task IDs returned by OpenList.
// Callers MUST refresh srcDir cache before calling Copy and poll returned tasks until Succeeded.
func (c *Client) Copy(ctx context.Context, srcDir, dstDir string, names []string) ([]string, error) {
	srcNorm := NormalizeRemotePath(srcDir)
	dstNorm := NormalizeRemotePath(dstDir)
	env, err := c.postJSON(ctx, "/api/fs/copy", map[string]any{
		"src_dir": srcNorm,
		"dst_dir": dstNorm,
		"names":   names,
	})
	if err != nil {
		return nil, err
	}
	if env.Code != 200 {
		return nil, fmt.Errorf("openlist fs/copy failed (code=%d): %s", env.Code, env.Message)
	}

	var taskIDs []string
	if len(env.Data) > 0 && string(env.Data) != "null" {
		var respData struct {
			Tasks []struct {
				ID string `json:"id"`
			} `json:"tasks"`
			Task struct {
				ID string `json:"id"`
			} `json:"task"`
		}
		if json.Unmarshal(env.Data, &respData) == nil {
			for _, t := range respData.Tasks {
				if t.ID != "" {
					taskIDs = append(taskIDs, t.ID)
				}
			}
			if respData.Task.ID != "" {
				taskIDs = append(taskIDs, respData.Task.ID)
			}
		}
	}
	return taskIDs, nil
}

// PutStream streams a local file directly to OpenList via PUT /api/fs/put with As-Task: true.
// Automatically re-opens the file handle on 401 token refresh retry so streaming never fails with EOF.
func (c *Client) PutStream(
	ctx context.Context,
	remotePath string,
	localFilePath string,
	overwrite bool,
	onUploadProgress func(bytesSent, totalBytes, speed int64),
) (string, error) {
	fi, err := os.Stat(localFilePath)
	if err != nil {
		return "", err
	}
	totalSize := fi.Size()
	encodedPath := EncodeFilePathHeader(remotePath)

	raw, httpStatus, err := c.auth.DoAuthenticatedStream(ctx, func(token string) (*http.Request, io.Closer, error) {
		f, oErr := os.Open(localFilePath)
		if oErr != nil {
			return nil, nil, oErr
		}
		pr := &progressReader{
			r:          f,
			total:      totalSize,
			onProgress: onUploadProgress,
			lastReport: time.Now(),
		}
		req, rErr := http.NewRequest(http.MethodPut, c.auth.BaseURL()+"/api/fs/put", pr)
		if rErr != nil {
			_ = f.Close()
			return nil, nil, rErr
		}
		req.ContentLength = totalSize
		req.Header.Set("Authorization", token)
		req.Header.Set("File-Path", encodedPath)
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("As-Task", "true")
		if overwrite {
			req.Header.Set("Overwrite", "true")
		}
		return req, f, nil
	})
	if err != nil {
		return "", err
	}

	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", fmt.Errorf("openlist fs/put returned invalid JSON (HTTP %d): %w", httpStatus, err)
	}
	if env.Code != 200 {
		return "", fmt.Errorf("openlist fs/put failed (code=%d): %s", env.Code, env.Message)
	}

	var data struct {
		Task struct {
			ID string `json:"id"`
		} `json:"task"`
	}
	_ = json.Unmarshal(env.Data, &data)
	return data.Task.ID, nil
}

// GetTaskInfo queries POST /api/task/{kind}/info?tid=<id> (kind is "copy" or "upload").
func (c *Client) GetTaskInfo(ctx context.Context, kind, tid string) (*RemoteTaskInfo, error) {
	if tid == "" {
		return nil, errors.New("empty task id")
	}
	endpoint := fmt.Sprintf("/api/task/%s/info?tid=%s", kind, url.QueryEscape(tid))
	env, err := c.postJSON(ctx, endpoint, map[string]any{})
	if err != nil {
		return nil, err
	}
	if env.Code != 200 {
		return nil, fmt.Errorf("task info %s failed (code=%d): %s", tid, env.Code, env.Message)
	}
	var info RemoteTaskInfo
	if err := json.Unmarshal(env.Data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// ListTasks queries GET /api/task/{kind}/{bucket} where bucket is "undone" or "done".
func (c *Client) ListTasks(ctx context.Context, kind, bucket string) ([]RemoteTaskInfo, error) {
	endpoint := fmt.Sprintf("/api/task/%s/%s", kind, bucket)
	env, err := c.getJSON(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	if env.Code != 200 {
		return nil, fmt.Errorf("list tasks %s/%s failed (code=%d): %s", kind, bucket, env.Code, env.Message)
	}
	var list []RemoteTaskInfo
	if len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, &list); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// PollTask waits until OpenList's asynchronous copy/upload task reaches Succeeded or terminal failure.
// Supports both explicit task IDs (/api/task/{kind}/info) and fallback matching by filename & destination
// in /undone + /done for older AList/OpenList versions that omit tid in /api/fs/copy response.
func (c *Client) PollTask(
	ctx context.Context,
	kind string, // "copy" | "upload"
	taskID string,
	filename string,
	dstDir string,
	expectedSize int64,
	onProgress func(progress float64, statusText string),
) error {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	dstPath := NormalizeRemotePath(path.Join(NormalizeRemotePath(dstDir), filename))
	consecutiveNotFound := 0

	checkOnce := func() (done bool, err error) {
		var info *RemoteTaskInfo

		if taskID != "" {
			if ti, tErr := c.GetTaskInfo(ctx, kind, taskID); tErr == nil && ti != nil {
				info = ti
			}
		}

		// Fallback: scan undone then done lists
		if info == nil {
			if undone, uErr := c.ListTasks(ctx, kind, "undone"); uErr == nil {
				info = matchRemoteTask(undone, taskID, filename, dstDir)
			}
		}
		if info == nil {
			if doneList, dErr := c.ListTasks(ctx, kind, "done"); dErr == nil {
				info = matchRemoteTask(doneList, taskID, filename, dstDir)
			}
		}

		if info == nil {
			consecutiveNotFound++
			// If OpenList cleared/omitted the task entry, verify final file presence & exact size directly on cloud drive!
			if consecutiveNotFound >= 2 {
				if ent, gErr := c.GetFile(ctx, dstPath); gErr == nil && ent != nil && !ent.IsDir && (expectedSize <= 0 || ent.Size == expectedSize) {
					if onProgress != nil {
						onProgress(100, "远端校验已就绪")
					}
					return true, nil
				}
			}
			if consecutiveNotFound >= 15 {
				return true, fmt.Errorf("openlist %s task vanished before remote file appeared at %s", kind, dstPath)
			}
			return false, nil
		}

		consecutiveNotFound = 0
		if onProgress != nil {
			onProgress(info.Progress, info.Status)
		}

		switch info.State {
		case TaskStateSucceeded:
			if onProgress != nil {
				onProgress(100, info.Status)
			}
			return true, nil
		case TaskStateCanceled, TaskStateCanceling:
			return true, errors.New("openlist task was canceled")
		case TaskStateErrored, TaskStateFailed, TaskStateFailing:
			msg := strings.TrimSpace(info.Error)
			if msg == "" {
				msg = info.Status
			}
			if msg == "" {
				msg = fmt.Sprintf("openlist task failed (state=%d)", info.State)
			}
			return true, errors.New(msg)
		default:
			// Pending, Running, WaitingRetry, BeforeRetry -> continue polling
			return false, nil
		}
	}

	// Check quickly once before waiting full tick (fast copy/instant-transfer often finishes in <1s)
	if done, err := checkOnce(); done {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if done, err := checkOnce(); done {
				return err
			}
		}
	}
}

func matchRemoteTask(list []RemoteTaskInfo, taskID, filename, dstDir string) *RemoteTaskInfo {
	if taskID != "" {
		for i := range list {
			if list[i].ID == taskID {
				return &list[i]
			}
		}
	}
	normDst := NormalizeRemotePath(dstDir)
	// Match most recent task whose name contains both filename and destination directory.
	for i := len(list) - 1; i >= 0; i-- {
		t := list[i]
		if filename != "" && strings.Contains(t.Name, filename) && (normDst == "/" || strings.Contains(t.Name, normDst)) {
			return &list[i]
		}
	}
	return nil
}

type progressReader struct {
	r          io.Reader
	total      int64
	sent       atomic.Int64
	onProgress func(bytesSent, totalBytes, speed int64)
	lastReport time.Time
	lastSent   int64
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	if n > 0 {
		cur := p.sent.Add(int64(n))
		if p.onProgress != nil && (time.Since(p.lastReport) >= 400*time.Millisecond || cur >= p.total) {
			dt := time.Since(p.lastReport).Seconds()
			var speed int64
			if dt > 0 {
				speed = int64(float64(cur-p.lastSent) / dt)
			}
			p.lastSent = cur
			p.lastReport = time.Now()
			p.onProgress(cur, p.total, speed)
		}
	}
	return n, err
}
