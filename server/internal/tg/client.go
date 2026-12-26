package tg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dropdock/server/internal/model"
	"dropdock/server/internal/storage"
)

type ProgressCallback func(sentBytes, totalBytes, speedBps int64)
type RateLimitCallback func(waitSeconds int)

type Client struct {
	APIBase          string
	BotToken         string
	LocalPathEnabled bool
	LocalPathMaps    []model.TGPathMapping
	HTTPClient       *http.Client
}

type tgAPIResponse struct {
	OK          bool            `json:"ok"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
	Parameters  *struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters,omitempty"`
}

type TGAPIError struct {
	ErrorCode   int
	Description string
	RetryAfter  int
}

func (e *TGAPIError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("telegram api error %d (retry_after=%ds): %s", e.ErrorCode, e.RetryAfter, e.Description)
	}
	return fmt.Sprintf("telegram api error %d: %s", e.ErrorCode, e.Description)
}

func NewClient(apiBase, botToken string, localEnabled bool, maps []model.TGPathMapping) *Client {
	base := strings.TrimRight(strings.TrimSpace(apiBase), "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   20 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 20 * time.Second,
		// Local Bot API Server hashes & uploads up to 2GB before sending response headers.
		ResponseHeaderTimeout: 60 * time.Minute,
		ExpectContinueTimeout: 2 * time.Second,
	}
	return &Client{
		APIBase:          base,
		BotToken:         strings.TrimSpace(botToken),
		LocalPathEnabled: localEnabled && !storage.IsOfficialTGBotAPI(base),
		LocalPathMaps:    maps,
		HTTPClient:       &http.Client{Transport: tr},
	}
}

func (c *Client) endpoint(method string) string {
	return fmt.Sprintf("%s/bot%s/%s", c.APIBase, c.BotToken, method)
}

// FormatLocalFileURI maps a DropDock absolute file path into a Telegram Local Bot API file:// URI.
func FormatLocalFileURI(absPath string, maps []model.TGPathMapping) (string, bool) {
	if strings.TrimSpace(absPath) == "" {
		return "", false
	}
	norm := filepath.ToSlash(absPath)
	mapped := ""
	if len(maps) == 0 {
		mapped = norm
	} else {
		bestLen := -1
		for _, m := range maps {
			src := strings.TrimRight(filepath.ToSlash(strings.TrimSpace(m.DropDockPrefix)), "/")
			dst := strings.TrimRight(filepath.ToSlash(strings.TrimSpace(m.BotAPIPrefix)), "/")
			if src == "" || dst == "" {
				continue
			}
			if norm == src || strings.HasPrefix(norm, src+"/") {
				if len(src) > bestLen {
					bestLen = len(src)
					mapped = dst + strings.TrimPrefix(norm, src)
				}
			}
		}
	}
	if mapped == "" || !strings.HasPrefix(mapped, "/") {
		return "", false
	}
	// Encode each path segment safely (spaces, #, ?, %, Unicode) while preserving '/'.
	segs := strings.Split(mapped, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return "file://" + strings.Join(segs, "/"), true
}

func (c *Client) TestConnection(ctx context.Context, chatID string) (string, error) {
	var me struct {
		ID        int64  `json:"id"`
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
	}
	if err := c.callJSON(ctx, "getMe", nil, &me); err != nil {
		return "", fmt.Errorf("getMe failed: %w", err)
	}
	botLabel := "@" + me.Username
	if me.Username == "" {
		botLabel = me.FirstName
	}

	if strings.TrimSpace(chatID) == "" {
		return fmt.Sprintf("Bot %s 连通正常", botLabel), nil
	}

	var chat struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
		Type  string `json:"type"`
	}
	if err := c.callJSON(ctx, "getChat", map[string]any{"chat_id": strings.TrimSpace(chatID)}, &chat); err != nil {
		return "", fmt.Errorf("Bot %s 可用，但访问目标群组失败: %w", botLabel, err)
	}
	modeHint := "流式上传"
	if c.LocalPathEnabled {
		modeHint = "本地 --local 零拷贝"
	} else if storage.IsOfficialTGBotAPI(c.APIBase) {
		modeHint = "官方 Bot API (≤50MB)"
	}
	title := chat.Title
	if title == "" {
		title = chatID
	}
	return fmt.Sprintf("Bot %s → 「%s」(%s) 连通正常 · %s", botLabel, title, chat.Type, modeHint), nil
}

func (c *Client) callJSON(ctx context.Context, method string, payload map[string]any, out any) error {
	form := url.Values{}
	for k, v := range payload {
		form.Set(k, fmt.Sprint(v))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(method), strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return err
	}
	var apiResp tgAPIResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if !apiResp.OK {
		ra := 0
		if apiResp.Parameters != nil {
			ra = apiResp.Parameters.RetryAfter
		}
		return &TGAPIError{
			ErrorCode:   apiResp.ErrorCode,
			Description: apiResp.Description,
			RetryAfter:  ra,
		}
	}
	if out != nil && len(apiResp.Result) > 0 {
		return json.Unmarshal(apiResp.Result, out)
	}
	return nil
}

type SendVideoOptions struct {
	ChatID          string
	MessageThreadID int64
	VideoPath       string
	DisplayFilename string
	ThumbPath       string
	Duration        int
	Width           int
	Height          int
	Caption         string
	Silent          bool
}

type SendPhotoOptions struct {
	ChatID          string
	MessageThreadID int64
	PhotoPath       string
	Caption         string
	Silent          bool
}

type SendAudioOptions struct {
	ChatID          string
	MessageThreadID int64
	AudioPath       string
	DisplayFilename string
	ThumbPath       string
	Duration        int
	Title           string
	Performer       string
	Caption         string
	Silent          bool
}

type SendDocumentOptions struct {
	ChatID          string
	MessageThreadID int64
	FilePath        string
	DisplayFilename string
	Caption         string
	Silent          bool
}

type SentMessage struct {
	MessageID int64 `json:"message_id"`
	Video     *struct {
		Duration int `json:"duration"`
		Width    int `json:"width"`
		Height   int `json:"height"`
		Thumb    any `json:"thumbnail"`
	} `json:"video,omitempty"`
}

func (c *Client) SendVideo(ctx context.Context, opt SendVideoOptions, onProgress ProgressCallback, onRateLimit RateLimitCallback) (*SentMessage, error) {
	fields := baseFields(opt.ChatID, opt.MessageThreadID, opt.Caption, opt.Silent)
	fields["supports_streaming"] = "true"
	if opt.Duration > 0 {
		fields["duration"] = strconv.Itoa(opt.Duration)
	}
	if opt.Width > 0 {
		fields["width"] = strconv.Itoa(opt.Width)
	}
	if opt.Height > 0 {
		fields["height"] = strconv.Itoa(opt.Height)
	}
	return c.sendMediaWithFallback(ctx, "sendVideo", "video", opt.VideoPath, opt.DisplayFilename, opt.ThumbPath, fields, onProgress, onRateLimit)
}

func (c *Client) SendPhoto(ctx context.Context, opt SendPhotoOptions, onProgress ProgressCallback, onRateLimit RateLimitCallback) (*SentMessage, error) {
	fields := baseFields(opt.ChatID, opt.MessageThreadID, opt.Caption, opt.Silent)
	return c.sendMediaWithFallback(ctx, "sendPhoto", "photo", opt.PhotoPath, filepath.Base(opt.PhotoPath), "", fields, onProgress, onRateLimit)
}

func (c *Client) SendAudio(ctx context.Context, opt SendAudioOptions, onProgress ProgressCallback, onRateLimit RateLimitCallback) (*SentMessage, error) {
	fields := baseFields(opt.ChatID, opt.MessageThreadID, opt.Caption, opt.Silent)
	if opt.Duration > 0 {
		fields["duration"] = strconv.Itoa(opt.Duration)
	}
	if opt.Title != "" {
		fields["title"] = opt.Title
	}
	if opt.Performer != "" {
		fields["performer"] = opt.Performer
	}
	return c.sendMediaWithFallback(ctx, "sendAudio", "audio", opt.AudioPath, opt.DisplayFilename, opt.ThumbPath, fields, onProgress, onRateLimit)
}

func (c *Client) SendDocument(ctx context.Context, opt SendDocumentOptions, onProgress ProgressCallback, onRateLimit RateLimitCallback) (*SentMessage, error) {
	fields := baseFields(opt.ChatID, opt.MessageThreadID, opt.Caption, opt.Silent)
	return c.sendMediaWithFallback(ctx, "sendDocument", "document", opt.FilePath, opt.DisplayFilename, "", fields, onProgress, onRateLimit)
}

func baseFields(chatID string, threadID int64, caption string, silent bool) map[string]string {
	m := map[string]string{
		"chat_id": strings.TrimSpace(chatID),
	}
	if threadID > 0 {
		m["message_thread_id"] = strconv.FormatInt(threadID, 10)
	}
	if caption != "" {
		m["caption"] = truncateCaption(caption, 1024)
	}
	if silent {
		m["disable_notification"] = "true"
	}
	return m
}

func truncateCaption(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "…"
}

// sendMediaWithFallback tries --local file:// zero-copy first when enabled, always sending
// multipart/form-data so attach://thumb is honored by Telegram Bot API, and falls back to
// streaming multipart upload automatically if --local path isn't accessible to tg-botapi.
func (c *Client) sendMediaWithFallback(
	ctx context.Context,
	method, mediaField, filePath, displayFilename, thumbPath string,
	base map[string]string,
	onProgress ProgressCallback,
	onRateLimit RateLimitCallback,
) (*SentMessage, error) {
	if displayFilename == "" {
		displayFilename = filepath.Base(filePath)
	}

	useLocal := false
	localURI := ""
	if c.LocalPathEnabled {
		if u, ok := FormatLocalFileURI(filePath, c.LocalPathMaps); ok {
			useLocal = true
			localURI = u
		}
	}

	attemptSend := func(asLocal bool) (*SentMessage, error) {
		const maxRateRetries = 5
		const maxNetRetries = 3
		rateAttempts := 0
		netAttempts := 0

		for {
			msg, err := c.doMultipartUpload(ctx, method, mediaField, filePath, displayFilename, thumbPath, base, asLocal, localURI, onProgress)
			if err == nil {
				return msg, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			var apiErr *TGAPIError
			if errors.As(err, &apiErr) {
				if apiErr.ErrorCode == 429 && rateAttempts < maxRateRetries {
					rateAttempts++
					wait := apiErr.RetryAfter
					if wait < 1 {
						wait = 5
					}
					wait++ // safety margin
					if onRateLimit != nil {
						onRateLimit(wait)
					}
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-time.After(time.Duration(wait) * time.Second):
						continue
					}
				}
				return nil, err
			}

			if netAttempts < maxNetRetries {
				netAttempts++
				backoff := time.Duration(1<<uint(netAttempts)) * time.Second
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(backoff):
					continue
				}
			}
			return nil, err
		}
	}

	if useLocal {
		msg, err := attemptSend(true)
		if err == nil {
			return msg, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// If Bot API could not open the local file path, fall back seamlessly to streaming multipart.
		if isLocalPathRejected(err) {
			return attemptSend(false)
		}
		return nil, err
	}
	return attemptSend(false)
}

func isLocalPathRejected(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "failed to get http url content") ||
		strings.Contains(msg, "unsupported url protocol") ||
		strings.Contains(msg, "invalid file http url") ||
		strings.Contains(msg, "wrong file identifier") ||
		strings.Contains(msg, "file not found") ||
		strings.Contains(msg, "no such file") ||
		strings.Contains(msg, "can't open") ||
		strings.Contains(msg, "cannot open") ||
		strings.Contains(msg, "wrong remote file") ||
		strings.Contains(msg, "bad request: wrong")
}

func (c *Client) doMultipartUpload(
	ctx context.Context,
	method, mediaField, filePath, displayFilename, thumbPath string,
	fields map[string]string,
	asLocal bool,
	localURI string,
	onProgress ProgressCallback,
) (*SentMessage, error) {
	fi, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}
	totalBytes := fi.Size()

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	contentType := mw.FormDataContentType()

	writeErrCh := make(chan error, 1)
	go func() {
		var wErr error
		defer func() {
			_ = mw.Close()
			if wErr != nil {
				_ = pw.CloseWithError(wErr)
			} else {
				_ = pw.Close()
			}
			writeErrCh <- wErr
		}()

		for k, v := range fields {
			if wErr = mw.WriteField(k, v); wErr != nil {
				return
			}
		}

		// ALWAYS attach thumbnail as multipart file + attach://thumb so Telegram renders cover properly.
		if thumbPath != "" {
			if tf, openErr := os.Open(thumbPath); openErr == nil {
				func() {
					defer tf.Close()
					if wErr = mw.WriteField("thumbnail", "attach://thumb"); wErr != nil {
						return
					}
					part, pErr := mw.CreateFormFile("thumb", "thumb.jpg")
					if pErr != nil {
						wErr = pErr
						return
					}
					_, wErr = io.Copy(part, tf)
				}()
				if wErr != nil {
					return
				}
			}
		}

		if asLocal {
			if wErr = mw.WriteField(mediaField, localURI); wErr != nil {
				return
			}
			return
		}

		f, openErr := os.Open(filePath)
		if openErr != nil {
			wErr = openErr
			return
		}
		defer f.Close()

		part, pErr := mw.CreateFormFile(mediaField, displayFilename)
		if pErr != nil {
			wErr = pErr
			return
		}
		buf := make([]byte, 256*1024)
		var sent int64
		started := time.Now()
		lastTick := started
		for {
			if ctx.Err() != nil {
				wErr = ctx.Err()
				return
			}
			n, rErr := f.Read(buf)
			if n > 0 {
				if _, err := part.Write(buf[:n]); err != nil {
					wErr = err
					return
				}
				sent += int64(n)
				if onProgress != nil && time.Since(lastTick) >= 250*time.Millisecond {
					elapsed := time.Since(started).Seconds()
					speed := int64(0)
					if elapsed > 0.05 {
						speed = int64(float64(sent) / elapsed)
					}
					onProgress(sent, totalBytes, speed)
					lastTick = time.Now()
				}
			}
			if rErr == io.EOF {
				break
			}
			if rErr != nil {
				wErr = rErr
				return
			}
		}
		if onProgress != nil {
			elapsed := time.Since(started).Seconds()
			speed := int64(0)
			if elapsed > 0.05 {
				speed = int64(float64(sent) / elapsed)
			}
			onProgress(totalBytes, totalBytes, speed)
		}
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(method), pr)
	if err != nil {
		_ = pr.Close()
		<-writeErrCh
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		_ = pr.Close()
		<-writeErrCh
		return nil, err
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	wErr := <-writeErrCh
	if readErr != nil {
		return nil, readErr
	}
	if wErr != nil && resp.StatusCode >= 400 {
		return nil, wErr
	}

	var apiResp tgAPIResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("telegram http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if !apiResp.OK {
		ra := 0
		if apiResp.Parameters != nil {
			ra = apiResp.Parameters.RetryAfter
		}
		return nil, &TGAPIError{
			ErrorCode:   apiResp.ErrorCode,
			Description: apiResp.Description,
			RetryAfter:  ra,
		}
	}
	if asLocal && onProgress != nil {
		onProgress(totalBytes, totalBytes, 0)
	}
	var sentMsg SentMessage
	if len(apiResp.Result) > 0 {
		_ = json.Unmarshal(apiResp.Result, &sentMsg)
	}
	return &sentMsg, nil
}
