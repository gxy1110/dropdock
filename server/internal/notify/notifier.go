package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"dropdock/server/internal/model"
)

type Notifier struct {
	client *http.Client
}

func NewNotifier() *Notifier {
	return &Notifier{
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

func (n *Notifier) NotifyDownloadTask(ctx context.Context, settings model.Settings, task *model.Task) {
	if task.Status == model.StatusCompleted && !settings.NotifyOnComplete {
		return
	}
	if task.Status == model.StatusFailed && !settings.NotifyOnFail {
		return
	}

	title := "DropDock 离线下载完成"
	body := fmt.Sprintf("文件: %s\n大小: %s\n路径: [%s]/%s", task.Filename, humanSize(task.TotalSize), task.RootID, task.RelativePath)
	if task.Status == model.StatusFailed {
		title = "DropDock 离线下载失败"
		body = fmt.Sprintf("文件: %s\n错误: %s", task.Filename, task.ErrorMessage)
	}

	_ = n.Send(ctx, settings, title, body, task)
}

func (n *Notifier) NotifyOpenListJob(ctx context.Context, settings model.Settings, job *model.OpenListJob) {
	if (job.Status == model.CloudStatusCompleted || job.Status == model.CloudStatusSkipped) && !settings.NotifyOnCloudComplete {
		return
	}
	if job.Status == model.CloudStatusFailed && !settings.NotifyOnCloudFail {
		return
	}

	title := "DropDock 云盘转存完成"
	body := fmt.Sprintf("文件: %s (%s)\n目标: %s/%s\n方式: %s",
		job.RemoteName, humanSize(job.FileSize), strings.TrimRight(job.RemoteDir, "/"), job.RemoteName, job.TransferMode)
	if job.Status == model.CloudStatusSkipped {
		title = "DropDock 云盘转存已跳过（同文件）"
		body = fmt.Sprintf("文件: %s\n目标: %s/%s\n原因: %s",
			job.RemoteName, strings.TrimRight(job.RemoteDir, "/"), job.RemoteName, job.SkipReason)
	} else if job.Status == model.CloudStatusFailed {
		title = "DropDock 云盘转存失败"
		body = fmt.Sprintf("文件: %s\n目标: %s\n错误: %s", job.RemoteName, job.RemoteDir, job.ErrorMessage)
	}

	_ = n.Send(ctx, settings, title, body, job)
}

func (n *Notifier) NotifyOpenListAuthError(ctx context.Context, settings model.Settings, profileName string, err error) {
	if !settings.NotifyOnCloudFail {
		return
	}
	title := "DropDock OpenList 令牌失效告警"
	body := fmt.Sprintf("实例: %s\n原因: %v\n请检查账号密码或更新静态令牌。", profileName, err)
	_ = n.Send(ctx, settings, title, body, map[string]any{"profile": profileName, "error": err.Error()})
}

func (n *Notifier) Send(ctx context.Context, settings model.Settings, title, body string, extra any) error {
	var errs []string

	if u := strings.TrimSpace(settings.WebhookURL); u != "" {
		if err := n.sendWebhook(ctx, u, title, body, extra); err != nil {
			errs = append(errs, "webhook: "+err.Error())
		}
	}
	if u := strings.TrimSpace(settings.BarkURL); u != "" {
		if err := n.sendBark(ctx, u, title, body); err != nil {
			errs = append(errs, "bark: "+err.Error())
		}
	}
	if strings.TrimSpace(settings.TelegramBotToken) != "" && strings.TrimSpace(settings.TelegramChatID) != "" {
		if err := n.sendTelegram(ctx, settings.TelegramBotToken, settings.TelegramChatID, title, body); err != nil {
			errs = append(errs, "telegram: "+err.Error())
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func (n *Notifier) sendWebhook(ctx context.Context, endpoint, title, body string, extra any) error {
	payload := map[string]any{
		"source":    "DropDock",
		"title":     title,
		"message":   body,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	if extra != nil {
		payload["data"] = extra
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func (n *Notifier) sendBark(ctx context.Context, barkBase, title, body string) error {
	base := strings.TrimRight(barkBase, "/")
	payload, _ := json.Marshal(map[string]any{
		"title": title,
		"body":  body,
		"group": "DropDock",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		getURL := fmt.Sprintf("%s/%s/%s", base, url.PathEscape(title), url.PathEscape(body))
		req2, err2 := http.NewRequestWithContext(ctx, http.MethodGet, getURL, nil)
		if err2 != nil {
			return err2
		}
		resp2, err2 := n.client.Do(req2)
		if err2 != nil {
			return err2
		}
		defer resp2.Body.Close()
		if resp2.StatusCode >= 300 {
			return fmt.Errorf("HTTP %d", resp2.StatusCode)
		}
	}
	return nil
}

func (n *Notifier) sendTelegram(ctx context.Context, botToken, chatID, title, body string) error {
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", strings.TrimSpace(botToken))
	payload, _ := json.Marshal(map[string]any{
		"chat_id": strings.TrimSpace(chatID),
		"text":    title + "\n\n" + body,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func humanSize(b int64) string {
	if b <= 0 {
		return "未知"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(b)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.2f %s", v, units[i])
}
