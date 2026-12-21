package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// RootConfig defines a locked host directory exposed by DropDock.
// Roots are intentionally defined only in server config / env vars so
// a compromised web session can never mount arbitrary host directories.
type RootConfig struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name" json:"name"`
	Path string `yaml:"path" json:"path"`
}

type TLSConfig struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

type Config struct {
	Listen              string       `yaml:"listen"`
	DataDir             string       `yaml:"data_dir"`
	TempDir             string       `yaml:"temp_dir"`
	ServerName          string       `yaml:"server_name"`
	Roots               []RootConfig `yaml:"roots"`
	AdminPassword       string       `yaml:"admin_password"`
	JWTSecret           string       `yaml:"jwt_secret"`
	EncryptionKey       string       `yaml:"encryption_key"`
	TrustedProxies      []string     `yaml:"trusted_proxies"`
	TLS                 TLSConfig    `yaml:"tls"`
	MaxChunkSizeMB      int          `yaml:"max_chunk_size_mb"`
	RateLimitPerMin     int          `yaml:"rate_limit_per_min"`
	SessionTTLHours     int          `yaml:"session_ttl_hours"`
	InvalidateOnRestart *bool        `yaml:"invalidate_on_restart"`
	FFmpegBin           string       `yaml:"ffmpeg_bin"`
	YTDLPBin            string       `yaml:"ytdlp_bin"`
}

func Default() *Config {
	return &Config{
		Listen:          ":8080",
		DataDir:         "./data",
		ServerName:      "DropDock Server",
		MaxChunkSizeMB:  64,
		RateLimitPerMin: 20,
	}
}

// Load reads config from optional YAML file and applies DROPDOCK_* environment overrides.
func Load(configPath string) (*Config, error) {
	cfg := Default()

	if configPath != "" {
		raw, err := os.ReadFile(configPath)
		if err != nil {
			return nil, fmt.Errorf("read config %q: %w", configPath, err)
		}
		if err := yaml.Unmarshal(raw, cfg); err != nil {
			return nil, fmt.Errorf("parse yaml %q: %w", configPath, err)
		}
	}

	applyEnv(cfg)

	if cfg.Listen == "" {
		cfg.Listen = ":8080"
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "./data"
	}
	if cfg.MaxChunkSizeMB < 4 {
		cfg.MaxChunkSizeMB = 4
	}
	if cfg.MaxChunkSizeMB > 128 {
		cfg.MaxChunkSizeMB = 128
	}
	if cfg.RateLimitPerMin < 5 {
		cfg.RateLimitPerMin = 5
	}

	absData, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve data_dir: %w", err)
	}
	cfg.DataDir = absData
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data_dir %q: %w", cfg.DataDir, err)
	}

	if strings.TrimSpace(cfg.TempDir) == "" {
		cfg.TempDir = filepath.Join(cfg.DataDir, "temp")
	}
	absTemp, err := filepath.Abs(cfg.TempDir)
	if err != nil {
		return nil, fmt.Errorf("resolve temp_dir: %w", err)
	}
	cfg.TempDir = absTemp

	for _, dir := range []string{cfg.TempDir, filepath.Join(cfg.DataDir, "cookies"), filepath.Join(cfg.DataDir, "bin")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create internal dir %q: %w", dir, err)
		}
	}

	// If no roots configured, initialize safe default directories under data_dir.
	if len(cfg.Roots) == 0 {
		uploadsRoot := filepath.Join(cfg.DataDir, "uploads")
		downloadsRoot := filepath.Join(cfg.DataDir, "downloads")
		if err := os.MkdirAll(uploadsRoot, 0o755); err != nil {
			return nil, fmt.Errorf("create default upload root: %w", err)
		}
		if err := os.MkdirAll(downloadsRoot, 0o755); err != nil {
			return nil, fmt.Errorf("create default download root: %w", err)
		}
		cfg.Roots = []RootConfig{
			{
				ID:   "uploads",
				Name: "文件上传",
				Path: uploadsRoot,
			},
			{
				ID:   "downloads",
				Name: "离线下载",
				Path: downloadsRoot,
			},
		}
	}

	seenIDs := make(map[string]struct{}, len(cfg.Roots))
	for i := range cfg.Roots {
		r := &cfg.Roots[i]
		r.ID = strings.TrimSpace(r.ID)
		r.Name = strings.TrimSpace(r.Name)
		r.Path = strings.TrimSpace(r.Path)

		if r.ID == "" || r.Path == "" {
			return nil, fmt.Errorf("root[%d] must have non-empty id and path", i)
		}
		if strings.ContainsAny(r.ID, "/\\.: ") {
			return nil, fmt.Errorf("root id %q contains invalid characters", r.ID)
		}
		if _, dup := seenIDs[r.ID]; dup {
			return nil, fmt.Errorf("duplicate root id %q", r.ID)
		}
		seenIDs[r.ID] = struct{}{}

		if r.Name == "" {
			r.Name = r.ID
		}

		absPath, err := filepath.Abs(r.Path)
		if err != nil {
			return nil, fmt.Errorf("resolve root %q path: %w", r.ID, err)
		}
		// Auto-create root directory if missing (helpful when adding downloads root on upgrade).
		if _, statErr := os.Stat(absPath); os.IsNotExist(statErr) {
			if mkErr := os.MkdirAll(absPath, 0o755); mkErr != nil {
				return nil, fmt.Errorf("create root %q path %q: %w", r.ID, absPath, mkErr)
			}
		}
		info, err := os.Stat(absPath)
		if err != nil {
			return nil, fmt.Errorf("root %q path %q not accessible: %w", r.ID, absPath, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("root %q path %q is not a directory", r.ID, absPath)
		}
		realPath, err := filepath.EvalSymlinks(absPath)
		if err != nil {
			return nil, fmt.Errorf("eval symlinks for root %q: %w", r.ID, err)
		}
		r.Path = realPath
	}

	return cfg, nil
}

func applyEnv(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_LISTEN")); v != "" {
		cfg.Listen = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_DATA_DIR")); v != "" {
		cfg.DataDir = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_TEMP_DIR")); v != "" {
		cfg.TempDir = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_SERVER_NAME")); v != "" {
		cfg.ServerName = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_ADMIN_PASSWORD")); v != "" {
		cfg.AdminPassword = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_JWT_SECRET")); v != "" {
		cfg.JWTSecret = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_ENCRYPTION_KEY")); v != "" {
		cfg.EncryptionKey = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_FFMPEG_BIN")); v != "" {
		cfg.FFmpegBin = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_YTDLP_BIN")); v != "" {
		cfg.YTDLPBin = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_TLS_CERT")); v != "" {
		cfg.TLS.CertFile = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_TLS_KEY")); v != "" {
		cfg.TLS.KeyFile = v
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_MAX_CHUNK_MB")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxChunkSizeMB = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_RATE_LIMIT_PER_MIN")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.RateLimitPerMin = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_SESSION_TTL_HOURS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.SessionTTLHours = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_INVALIDATE_ON_RESTART")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.InvalidateOnRestart = &b
		}
	}
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_TRUSTED_PROXIES")); v != "" {
		parts := strings.Split(v, ",")
		cfg.TrustedProxies = cfg.TrustedProxies[:0]
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				cfg.TrustedProxies = append(cfg.TrustedProxies, s)
			}
		}
	}
	// Format: id:/path,id2:/path2  OR  id=Display Name=/path (supports Windows drive letters cleanly)
	if v := strings.TrimSpace(os.Getenv("DROPDOCK_ROOTS")); v != "" {
		cfg.Roots = parseRootsEnv(v)
	}
}

func parseRootsEnv(raw string) []RootConfig {
	var out []RootConfig
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "=") {
			parts := strings.SplitN(entry, "=", 3)
			if len(parts) == 3 {
				out = append(out, RootConfig{
					ID:   strings.TrimSpace(parts[0]),
					Name: strings.TrimSpace(parts[1]),
					Path: strings.TrimSpace(parts[2]),
				})
				continue
			}
			if len(parts) == 2 {
				out = append(out, RootConfig{
					ID:   strings.TrimSpace(parts[0]),
					Name: strings.TrimSpace(parts[0]),
					Path: strings.TrimSpace(parts[1]),
				})
				continue
			}
		}
		// id:/path (split on first colon so Windows paths like data:C:\foo work)
		idx := strings.IndexByte(entry, ':')
		if idx > 0 && idx < len(entry)-1 {
			id := strings.TrimSpace(entry[:idx])
			p := strings.TrimSpace(entry[idx+1:])
			out = append(out, RootConfig{ID: id, Name: id, Path: p})
		}
	}
	return out
}

func (c *Config) RootByID(id string) (RootConfig, bool) {
	for _, r := range c.Roots {
		if r.ID == id {
			return r, true
		}
	}
	return RootConfig{}, false
}

// DefaultDownloadRoot returns the preferred root for offline downloads ("downloads" if present, else first root).
func (c *Config) DefaultDownloadRoot() (RootConfig, bool) {
	if r, ok := c.RootByID("downloads"); ok {
		return r, true
	}
	if len(c.Roots) > 0 {
		return c.Roots[0], true
	}
	return RootConfig{}, false
}
