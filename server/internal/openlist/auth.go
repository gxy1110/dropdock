package openlist

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const passwordSalt = "-https://github.com/alist-org/alist"

// AuthConfig configures authentication against a single OpenList / AList v3+ server.
type AuthConfig struct {
	BaseURL      string
	AuthMode     string // "password" | "static_token"
	Username     string
	Password     string
	StaticToken  string
	UseHashLogin bool
}

// AuthProvider manages automatic OpenList JWT acquisition, proactive expiry refresh,
// singleflight-coalesced 401 re-login, and transparent request retries (including
// seekable/re-openable streaming uploads).
type AuthProvider struct {
	cfg           AuthConfig
	apiClient     *http.Client
	streamClient  *http.Client
	mu            sync.RWMutex
	cachedToken   string
	expiresAt     time.Time
	refreshGroup  singleflight.Group
	onTokenFailed func(error)
}

func NewAuthProvider(cfg AuthConfig, onTokenFailed func(error)) *AuthProvider {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if cfg.AuthMode == "" {
		if cfg.Username == "" && cfg.StaticToken != "" {
			cfg.AuthMode = "static_token"
		} else {
			cfg.AuthMode = "password"
		}
	}

	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	baseTransport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
	}

	return &AuthProvider{
		cfg: cfg,
		apiClient: &http.Client{
			Timeout:   60 * time.Second,
			Transport: baseTransport,
		},
		// Streaming PUT uploads may take hours for multi-GB files: never set a short total Timeout.
		streamClient: &http.Client{
			Timeout:   0,
			Transport: baseTransport,
		},
		onTokenFailed: onTokenFailed,
	}
}

func (p *AuthProvider) BaseURL() string {
	return p.cfg.BaseURL
}

// GetToken returns a cached valid token, proactively re-logging in 5 minutes before JWT exp.
func (p *AuthProvider) GetToken(ctx context.Context) (string, error) {
	if p.cfg.AuthMode == "static_token" || (p.cfg.Username == "" && p.cfg.StaticToken != "") {
		if strings.TrimSpace(p.cfg.StaticToken) == "" {
			return "", errors.New("openlist static token is empty")
		}
		return strings.TrimSpace(p.cfg.StaticToken), nil
	}

	p.mu.RLock()
	tok := p.cachedToken
	exp := p.expiresAt
	p.mu.RUnlock()

	if tok != "" && (exp.IsZero() || time.Now().Add(5*time.Minute).Before(exp)) {
		return tok, nil
	}
	return p.ForceRefresh(ctx)
}

// ForceRefresh invalidates the cached JWT and performs a singleflight-deduplicated login.
func (p *AuthProvider) ForceRefresh(ctx context.Context) (string, error) {
	if p.cfg.AuthMode == "static_token" || p.cfg.Username == "" || p.cfg.Password == "" {
		err := errors.New("openlist token expired/rejected (static token mode or missing password for auto-refresh)")
		if p.onTokenFailed != nil {
			p.onTokenFailed(err)
		}
		return "", err
	}

	v, err, _ := p.refreshGroup.Do("refresh", func() (any, error) {
		tok, exp, loginErr := p.login(ctx)
		if loginErr != nil {
			if p.onTokenFailed != nil {
				p.onTokenFailed(loginErr)
			}
			return "", loginErr
		}
		p.mu.Lock()
		p.cachedToken = tok
		p.expiresAt = exp
		p.mu.Unlock()
		return tok, nil
	})
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

// DoAuthenticated executes an OpenList JSON/control API call with automatic token injection
// and transparent 1x re-login + retry on HTTP 401 or OpenList JSON {"code":401}.
func (p *AuthProvider) DoAuthenticated(ctx context.Context, buildReq func(token string) (*http.Request, error)) ([]byte, int, error) {
	return p.doWithClient(ctx, p.apiClient, buildReq)
}

// DoAuthenticatedStream executes a long-running streaming upload (PUT /api/fs/put).
// Because buildReq is called fresh on retry, callers open/seek the file cleanly inside buildReq
// so a 401 mid-flight or on initial handshake never retries with a consumed io.Reader.
func (p *AuthProvider) DoAuthenticatedStream(ctx context.Context, buildReq func(token string) (*http.Request, io.Closer, error)) ([]byte, int, error) {
	tok, err := p.GetToken(ctx)
	if err != nil {
		return nil, 0, err
	}

	execStream := func(token string) ([]byte, int, bool, error) {
		req, closer, bErr := buildReq(token)
		if bErr != nil {
			return nil, 0, false, bErr
		}
		if closer != nil {
			defer closer.Close()
		}
		req = req.WithContext(ctx)
		if req.Header.Get("Authorization") == "" {
			req.Header.Set("Authorization", token)
		}
		resp, dErr := p.streamClient.Do(req)
		if dErr != nil {
			return nil, 0, false, dErr
		}
		defer resp.Body.Close()

		body, rErr := io.ReadAll(resp.Body)
		if rErr != nil {
			return nil, resp.StatusCode, false, rErr
		}
		if isAuthRejected(resp.StatusCode, body) {
			return body, resp.StatusCode, true, nil
		}
		return body, resp.StatusCode, false, nil
	}

	body, status, needsRefresh, err := execStream(tok)
	if err != nil {
		return nil, status, err
	}
	if !needsRefresh {
		return body, status, nil
	}

	newTok, rErr := p.ForceRefresh(ctx)
	if rErr != nil {
		return body, status, rErr
	}
	body, status, rejectedAgain, err := execStream(newTok)
	if err != nil {
		return nil, status, err
	}
	if rejectedAgain {
		authErr := errors.New("openlist authentication rejected even after token refresh")
		if p.onTokenFailed != nil {
			p.onTokenFailed(authErr)
		}
		return body, status, authErr
	}
	return body, status, nil
}

func (p *AuthProvider) doWithClient(ctx context.Context, client *http.Client, buildReq func(token string) (*http.Request, error)) ([]byte, int, error) {
	tok, err := p.GetToken(ctx)
	if err != nil {
		return nil, 0, err
	}

	body, status, needsRefresh, err := p.execOnce(ctx, client, buildReq, tok)
	if err != nil {
		return nil, status, err
	}
	if !needsRefresh {
		return body, status, nil
	}

	newTok, rErr := p.ForceRefresh(ctx)
	if rErr != nil {
		return body, status, rErr
	}
	body, status, rejectedAgain, err := p.execOnce(ctx, client, buildReq, newTok)
	if err != nil {
		return nil, status, err
	}
	if rejectedAgain {
		authErr := errors.New("openlist authentication rejected even after token refresh")
		if p.onTokenFailed != nil {
			p.onTokenFailed(authErr)
		}
		return body, status, authErr
	}
	return body, status, nil
}

func (p *AuthProvider) execOnce(ctx context.Context, client *http.Client, buildReq func(token string) (*http.Request, error), tok string) ([]byte, int, bool, error) {
	req, err := buildReq(tok)
	if err != nil {
		return nil, 0, false, err
	}
	req = req.WithContext(ctx)
	if req.Header.Get("Authorization") == "" {
		req.Header.Set("Authorization", tok)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, false, err
	}
	if isAuthRejected(resp.StatusCode, body) {
		return body, resp.StatusCode, true, nil
	}
	return body, resp.StatusCode, false, nil
}

func isAuthRejected(httpStatus int, body []byte) bool {
	if httpStatus == http.StatusUnauthorized {
		return true
	}
	var env struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &env) == nil && env.Code == 401 {
		return true
	}
	return false
}

func (p *AuthProvider) login(ctx context.Context) (string, time.Time, error) {
	tok, exp, err := p.loginAttempt(ctx, p.cfg.UseHashLogin)
	if err == nil {
		return tok, exp, nil
	}
	// Fallback seamlessly between /api/auth/login and /api/auth/login/hash if the server only accepts one.
	if tok2, exp2, err2 := p.loginAttempt(ctx, !p.cfg.UseHashLogin); err2 == nil {
		return tok2, exp2, nil
	}
	return "", time.Time{}, err
}

func (p *AuthProvider) loginAttempt(ctx context.Context, useHash bool) (string, time.Time, error) {
	endpoint := p.cfg.BaseURL + "/api/auth/login"
	pw := p.cfg.Password
	if useHash {
		endpoint = p.cfg.BaseURL + "/api/auth/login/hash"
		sum := sha256.Sum256([]byte(pw + passwordSalt))
		pw = hex.EncodeToString(sum[:])
	}

	payload, _ := json.Marshal(map[string]string{
		"username": p.cfg.Username,
		"password": pw,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.apiClient.Do(req)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("openlist login request failed: %w", err)
	}
	defer resp.Body.Close()

	var res struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", time.Time{}, fmt.Errorf("invalid openlist login response (HTTP %d): %w", resp.StatusCode, err)
	}
	if res.Code != 200 || res.Data.Token == "" {
		return "", time.Time{}, fmt.Errorf("openlist login failed (code=%d): %s", res.Code, res.Message)
	}

	exp := parseJWTExpiry(res.Data.Token)
	if exp.IsZero() {
		exp = time.Now().Add(24 * time.Hour)
	}
	return res.Data.Token, exp, nil
}

func parseJWTExpiry(jwtToken string) time.Time {
	parts := strings.Split(jwtToken, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil || claims.Exp <= 0 {
		return time.Time{}
	}
	return time.Unix(claims.Exp, 0)
}
