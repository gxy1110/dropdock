package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dropdock/server/internal/model"
	"dropdock/server/internal/storage"
)

// ---------- Download / Notify / Auto-Cloud Settings ----------

func (s *Server) handleGetAdvancedSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.db.GetDownloadSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SETTINGS_ERROR", err.Error())
		return
	}
	// Never return raw bot token over GET
	st.TelegramHasToken = st.TelegramBotToken != ""
	st.TelegramBotToken = ""
	writeJSON(w, http.StatusOK, map[string]any{"settings": st})
}

func (s *Server) handleUpdateAdvancedSettings(w http.ResponseWriter, r *http.Request) {
	cur, err := s.db.GetDownloadSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SETTINGS_ERROR", err.Error())
		return
	}

	var req model.Settings
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	// Preserve stored Telegram token if left blank on update
	if strings.TrimSpace(req.TelegramBotToken) == "" {
		req.TelegramBotToken = cur.TelegramBotToken
	}
	if err := s.db.SaveDownloadSettings(req); err != nil {
		writeError(w, http.StatusInternalServerError, "SAVE_FAILED", err.Error())
		return
	}
	s.downloads.ApplySettings(req)
	req.TelegramHasToken = req.TelegramBotToken != ""
	req.TelegramBotToken = ""
	writeJSON(w, http.StatusOK, map[string]any{"settings": req})
}

func (s *Server) handleTestNotify(w http.ResponseWriter, r *http.Request) {
	st, err := s.db.GetDownloadSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SETTINGS_ERROR", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := s.notifier.Send(ctx, st, "DropDock 测试通知", "如果你收到此消息，说明通知渠道（Bark / Telegram / Webhook）配置成功。", nil); err != nil {
		writeError(w, http.StatusBadRequest, "NOTIFY_TEST_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- API Keys ----------

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.db.ListAPIKeys()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_KEYS_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "API Key"
	}
	rawKey := "ddk_" + storage.RandomHex(20)
	prefix := rawKey[:12]
	id := "ak_" + storage.RandomHex(8)
	if err := s.db.CreateAPIKey(id, name, prefix, hashAPIKey(rawKey)); err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_KEY_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":      id,
		"name":    name,
		"prefix":  prefix,
		"api_key": rawKey, // shown once
	})
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	if err := s.db.DeleteAPIKey(r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_KEY_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// ---------- Site Cookies (cookies.txt for yt-dlp) ----------

func (s *Server) handleListCookies(w http.ResponseWriter, r *http.Request) {
	list, err := s.db.ListSiteCookies()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_COOKIES_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cookies": list})
}

func (s *Server) handleSaveCookie(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Domain  string `json:"domain"`
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		writeError(w, http.StatusBadRequest, "INVALID_COOKIE", "cookies.txt content is required")
		return
	}
	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	if domain == "" {
		domain = "*"
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = domain
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = "ck_" + storage.RandomHex(8)
	}
	cookiesDir := filepath.Join(s.cfg.DataDir, "cookies")
	_ = os.MkdirAll(cookiesDir, 0o755)
	filePath := filepath.Join(cookiesDir, id+".txt")
	if err := os.WriteFile(filePath, []byte(content+"\n"), 0o600); err != nil {
		writeError(w, http.StatusInternalServerError, "SAVE_COOKIE_FAILED", err.Error())
		return
	}

	lineCount := 0
	for _, ln := range strings.Split(content, "\n") {
		ln = strings.TrimSpace(ln)
		if ln != "" && !strings.HasPrefix(ln, "#") {
			lineCount++
		}
	}
	entry := model.SiteCookie{
		ID:        id,
		Name:      name,
		Domain:    domain,
		FilePath:  filePath,
		LineCount: lineCount,
		UpdatedAt: time.Now().UTC(),
	}
	if err := s.db.SaveSiteCookie(entry); err != nil {
		writeError(w, http.StatusInternalServerError, "SAVE_COOKIE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleDeleteCookie(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if c, err := s.db.GetSiteCookie(id); err == nil && c.FilePath != "" {
		_ = os.Remove(c.FilePath)
	}
	if err := s.db.DeleteSiteCookie(id); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_COOKIE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
