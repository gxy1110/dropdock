package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"dropdock/server/internal/storage"
)

const (
	RoleAdmin   = "admin"
	RoleCollect = "collect"
	RoleShare   = "share"
)

type Claims struct {
	Role         string `json:"role"`
	LinkID       string `json:"link_id,omitempty"`
	LinkCode     string `json:"link_code,omitempty"`
	BootID       string `json:"bid,omitempty"`
	TokenVersion int    `json:"ver,omitempty"`
	IssuedAt     int64  `json:"iat"`
	ExpiresAt    int64  `json:"exp"`
}

type Service struct {
	db             *storage.DB
	secret         []byte
	bootID         string
	limiter        *RateLimiter
	trustedProxies []*net.IPNet
	trustedIPs     map[string]struct{}
}

func NewService(db *storage.DB, configSecret, initialAdminPassword string, trustedProxies []string, rateLimitPerMin int) (*Service, string, error) {
	secretStr := strings.TrimSpace(configSecret)
	if secretStr == "" {
		val, ok, err := db.GetSetting("jwt_secret")
		if err != nil {
			return nil, "", err
		}
		if ok && val != "" {
			secretStr = val
		} else {
			secretStr = storage.RandomHex(32)
			if err := db.SetSetting("jwt_secret", secretStr); err != nil {
				return nil, "", err
			}
		}
	}

	var generatedPassword string
	if _, ok, err := db.GetSetting("admin_password_hash"); err != nil {
		return nil, "", err
	} else if !ok {
		pw := strings.TrimSpace(initialAdminPassword)
		if pw == "" {
			pw = generatePassword(16)
			generatedPassword = pw
		}
		hash, err := HashPassword(pw)
		if err != nil {
			return nil, "", err
		}
		if err := db.SetSetting("admin_password_hash", hash); err != nil {
			return nil, "", err
		}
	}

	svc := &Service{
		db:         db,
		secret:     []byte(secretStr),
		bootID:     storage.NewUUID(),
		limiter:    NewRateLimiter(rateLimitPerMin, time.Minute),
		trustedIPs: make(map[string]struct{}),
	}
	for _, entry := range trustedProxies {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, cidr, err := net.ParseCIDR(entry); err == nil {
				svc.trustedProxies = append(svc.trustedProxies, cidr)
			}
		} else if ip := net.ParseIP(entry); ip != nil {
			svc.trustedIPs[ip.String()] = struct{}{}
		}
	}
	return svc, generatedPassword, nil
}

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func VerifyPasswordHash(hash, pw string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

func (s *Service) VerifyAdminPassword(pw string) (bool, error) {
	hash, ok, err := s.db.GetSetting("admin_password_hash")
	if err != nil || !ok {
		return false, err
	}
	return VerifyPasswordHash(hash, pw), nil
}

func (s *Service) ChangeAdminPassword(oldPW, newPW string) error {
	ok, err := s.VerifyAdminPassword(oldPW)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("invalid current password")
	}
	if len(strings.TrimSpace(newPW)) < 6 {
		return errors.New("new password must be at least 6 characters")
	}
	hash, err := HashPassword(newPW)
	if err != nil {
		return err
	}
	if err := s.db.SetSetting("admin_password_hash", hash); err != nil {
		return err
	}
	return s.RevokeAllAdminTokens()
}

func (s *Service) TokenVersion() int {
	val, ok, err := s.db.GetSetting("token_version")
	if err != nil || !ok {
		return 1
	}
	n, err := strconv.Atoi(val)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func (s *Service) RevokeAllAdminTokens() error {
	return s.db.SetSetting("token_version", strconv.Itoa(s.TokenVersion()+1))
}

func (s *Service) IssueAdminToken(ttl time.Duration) (string, int64, error) {
	now := time.Now()
	exp := now.Add(ttl).Unix()
	tok, err := s.sign(Claims{
		Role:         RoleAdmin,
		BootID:       s.bootID,
		TokenVersion: s.TokenVersion(),
		IssuedAt:     now.Unix(),
		ExpiresAt:    exp,
	})
	return tok, exp, err
}

func (s *Service) ValidateAdminClaims(claims *Claims) error {
	if claims == nil || claims.Role != RoleAdmin {
		return errors.New("not an admin token")
	}
	if claims.TokenVersion != s.TokenVersion() {
		return errors.New("session has been revoked")
	}
	rt, err := s.db.GetRuntimeSettings()
	if err != nil {
		return err
	}
	if rt.InvalidateOnRestart && claims.BootID != s.bootID {
		return errors.New("session invalidated after server restart")
	}
	return nil
}

func (s *Service) IssueLinkToken(role, linkID, linkCode string, ttl time.Duration) (string, int64, error) {
	now := time.Now()
	exp := now.Add(ttl).Unix()
	tok, err := s.sign(Claims{
		Role:      role,
		LinkID:    linkID,
		LinkCode:  linkCode,
		IssuedAt:  now.Unix(),
		ExpiresAt: exp,
	})
	return tok, exp, err
}

func (s *Service) ParseToken(tokenStr string) (*Claims, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed token")
	}
	signingInput := parts[0] + "." + parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid signature encoding")
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(signingInput))
	expected := mac.Sum(nil)
	if !hmac.Equal(sig, expected) {
		return nil, errors.New("invalid token signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid payload encoding")
	}
	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("invalid claims payload")
	}
	if time.Now().Unix() > claims.ExpiresAt {
		return nil, errors.New("token expired")
	}
	return &claims, nil
}

func (s *Service) sign(claims Claims) (string, error) {
	headerBytes, _ := json.Marshal(map[string]string{
		"alg": "HS256",
		"typ": "JWT",
	})
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	h := base64.RawURLEncoding.EncodeToString(headerBytes)
	p := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := h + "." + p
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig, nil
}

func (s *Service) ExtractBearerToken(r *http.Request) string {
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authz) > 7 && strings.EqualFold(authz[:7], "Bearer ") {
		return strings.TrimSpace(authz[7:])
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return q
	}
	return ""
}

func (s *Service) ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.isTrustedProxy(host) {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			return cf
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
				return first
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	return host
}

func (s *Service) isTrustedProxy(ipStr string) bool {
	if _, ok := s.trustedIPs[ipStr]; ok {
		return true
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	for _, cidr := range s.trustedProxies {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Service) AllowAuthAttempt(r *http.Request) bool {
	return s.limiter.Allow(s.ClientIP(r))
}

func generatePassword(length int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$"
	max := big.NewInt(int64(len(alphabet)))
	var b strings.Builder
	b.Grow(length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			b.WriteByte(alphabet[i%len(alphabet)])
			continue
		}
		b.WriteByte(alphabet[n.Int64()])
	}
	return b.String()
}

type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string][]time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string][]time.Time),
	}
}

func (l *RateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)

	// Periodic pruning when map grows large.
	if len(l.buckets) > 2000 {
		for k, ts := range l.buckets {
			if len(ts) == 0 || ts[len(ts)-1].Before(cutoff) {
				delete(l.buckets, k)
			}
		}
	}

	ts := l.buckets[key]
	kept := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.buckets[key] = kept
		return false
	}
	l.buckets[key] = append(kept, now)
	return true
}

func FormatAuthError(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("authentication failed: %v", err)
}
