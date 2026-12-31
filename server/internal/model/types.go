package model

import "time"

type TaskStatus string

const (
	StatusQueued      TaskStatus = "queued"
	StatusProbing     TaskStatus = "probing"
	StatusDownloading TaskStatus = "downloading"
	StatusMerging     TaskStatus = "merging"
	StatusPaused      TaskStatus = "paused"
	StatusCompleted   TaskStatus = "completed"
	StatusFailed      TaskStatus = "failed"
	StatusCanceled    TaskStatus = "canceled"
)

type TaskEngine string

const (
	EngineAuto  TaskEngine = "auto"
	EngineHTTP  TaskEngine = "http"
	EngineHLS   TaskEngine = "hls"
	EngineDASH  TaskEngine = "dash"
	EngineYTDLP TaskEngine = "ytdlp"
)

type DuplicatePolicy string

const (
	DuplicateRename    DuplicatePolicy = "rename"
	DuplicateOverwrite DuplicatePolicy = "overwrite"
	DuplicateSkip      DuplicatePolicy = "skip"
)

type Task struct {
	ID                string            `json:"id"`
	URL               string            `json:"url"`
	FinalURL          string            `json:"final_url"`
	Engine            TaskEngine        `json:"engine"`
	Status            TaskStatus        `json:"status"`
	RootID            string            `json:"root_id"`
	Filename          string            `json:"filename"`
	OriginalFilename  string            `json:"original_filename,omitempty"`
	SaveDir           string            `json:"save_dir"`
	OutputPath        string            `json:"output_path"`
	RelativePath      string            `json:"relative_path"`
	Category          string            `json:"category"`
	MimeType          string            `json:"mime_type"`
	DetectedExt       string            `json:"detected_ext"`
	DetectionSource   string            `json:"detection_source"`
	TotalSize         int64             `json:"total_size"`
	DownloadedSize    int64             `json:"downloaded_size"`
	Speed             int64             `json:"speed"`
	ETA               int64             `json:"eta"`
	Progress          float64           `json:"progress"`
	SupportsRange     bool              `json:"supports_range"`
	Threads           int               `json:"threads"`
	SpeedLimit        int64             `json:"speed_limit"`
	Headers           map[string]string `json:"headers,omitempty"`
	ProxyURL          string            `json:"proxy_url,omitempty"`
	InsecureTLS       bool              `json:"insecure_tls,omitempty"`
	OutputFormat      string            `json:"output_format,omitempty"` // mp4, mkv, ts
	SelectedVariant   string            `json:"selected_variant,omitempty"`
	SelectedAudio     string            `json:"selected_audio,omitempty"`
	YTDLPFormat       string            `json:"ytdlp_format,omitempty"`
	YTDLPExtraArgs    string            `json:"ytdlp_extra_args,omitempty"`
	CookieID          string            `json:"cookie_id,omitempty"`
	DuplicatePolicy   DuplicatePolicy   `json:"duplicate_policy,omitempty"`
	MaxRetries        int               `json:"max_retries,omitempty"`
	AllowSkipBadSegs  bool              `json:"allow_skip_bad_segs,omitempty"`
	TotalSegments     int               `json:"total_segments,omitempty"`
	CompletedSegments int               `json:"completed_segments,omitempty"`
	FailedSegments    int               `json:"failed_segments,omitempty"`
	CleanedSegments   int               `json:"cleaned_segments,omitempty"`
	AutoCloudMode     string            `json:"auto_cloud_mode,omitempty"` // default, enabled, disabled
	CloudProfileID    string            `json:"cloud_profile_id,omitempty"`
	CloudTargetDir    string            `json:"cloud_target_dir,omitempty"`
	AutoTGMode        string            `json:"auto_tg_mode,omitempty"` // default, enabled, disabled
	TGProfileID       string            `json:"tg_profile_id,omitempty"`
	ErrorMessage      string            `json:"error_message,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
	CompletedAt       *time.Time        `json:"completed_at,omitempty"`
}

type ChunkState struct {
	TaskID     string `json:"task_id"`
	ChunkIndex int    `json:"chunk_index"`
	StartByte  int64  `json:"start_byte"`
	EndByte    int64  `json:"end_byte"`
	Downloaded int64  `json:"downloaded"`
	Completed  bool   `json:"completed"`
}

type StreamVariant struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	URL        string `json:"url"`
	Resolution string `json:"resolution,omitempty"`
	Bandwidth  int64  `json:"bandwidth,omitempty"`
	Codecs     string `json:"codecs,omitempty"`
	Ext        string `json:"ext,omitempty"`
	FileSize   int64  `json:"file_size,omitempty"`
	AudioGroup string `json:"audio_group,omitempty"`
	IsAudio    bool   `json:"is_audio,omitempty"`
}

type MediaCandidate struct {
	URL       string `json:"url"`
	Type      string `json:"type"` // hls, dash, video, audio, image
	Label     string `json:"label"`
	Ext       string `json:"ext,omitempty"`
	SourceTag string `json:"source_tag,omitempty"`
}

type ProbeRequest struct {
	URL            string            `json:"url"`
	Headers        map[string]string `json:"headers,omitempty"`
	ProxyURL       string            `json:"proxy_url,omitempty"`
	InsecureTLS    bool              `json:"insecure_tls,omitempty"`
	ForceEngine    TaskEngine        `json:"force_engine,omitempty"`
	CookieID       string            `json:"cookie_id,omitempty"`
	YTDLPExtraArgs string            `json:"ytdlp_extra_args,omitempty"`
}

type ProbeResult struct {
	URL              string           `json:"url"`
	FinalURL         string           `json:"final_url"`
	Engine           TaskEngine       `json:"engine"`
	Kind             string           `json:"kind"` // direct, hls, dash, ytdlp, html_sniffed
	Filename         string           `json:"filename"`
	OriginalFilename string           `json:"original_filename,omitempty"`
	SuggestedExt     string           `json:"suggested_ext,omitempty"`
	ExtensionFixed   bool             `json:"extension_fixed,omitempty"`
	MimeType         string           `json:"mime_type"`
	DetectionSource  string           `json:"detection_source"`
	Category         string           `json:"category"`
	TotalSize        int64            `json:"total_size"`
	SupportsRange    bool             `json:"supports_range"`
	Duration         float64          `json:"duration,omitempty"`
	Title            string           `json:"title,omitempty"`
	Thumbnail        string           `json:"thumbnail,omitempty"`
	Encrypted        bool             `json:"encrypted,omitempty"`
	SegmentCount     int              `json:"segment_count,omitempty"`
	IsLive           bool             `json:"is_live,omitempty"`
	Variants         []StreamVariant  `json:"variants,omitempty"`
	AudioTracks      []StreamVariant  `json:"audio_tracks,omitempty"`
	MediaCandidates  []MediaCandidate `json:"media_candidates,omitempty"`
	Warnings         []string         `json:"warnings,omitempty"`
}

type CreateTaskRequest struct {
	URL              string            `json:"url"`
	Engine           TaskEngine        `json:"engine,omitempty"`
	RootID           string            `json:"root_id,omitempty"`
	Filename         string            `json:"filename,omitempty"`
	SaveSubdir       string            `json:"save_subdir,omitempty"`
	UseSmartCategory *bool             `json:"use_smart_category,omitempty"`
	Threads          int               `json:"threads,omitempty"`
	SpeedLimit       int64             `json:"speed_limit,omitempty"`
	Headers          map[string]string `json:"headers,omitempty"`
	ProxyURL         string            `json:"proxy_url,omitempty"`
	InsecureTLS      bool              `json:"insecure_tls,omitempty"`
	OutputFormat     string            `json:"output_format,omitempty"` // mp4, mkv, ts
	SelectedVariant  string            `json:"selected_variant,omitempty"`
	SelectedAudio    string            `json:"selected_audio,omitempty"`
	YTDLPFormat      string            `json:"ytdlp_format,omitempty"`
	YTDLPExtraArgs   string            `json:"ytdlp_extra_args,omitempty"`
	CookieID         string            `json:"cookie_id,omitempty"`
	DuplicatePolicy  DuplicatePolicy   `json:"duplicate_policy,omitempty"`
	MaxRetries       int               `json:"max_retries,omitempty"`
	AllowSkipBadSegs *bool             `json:"allow_skip_bad_segs,omitempty"`
	AutoStart        *bool             `json:"auto_start,omitempty"`
	AutoCloudMode    string            `json:"auto_cloud_mode,omitempty"` // default, enabled, disabled
	CloudProfileID   string            `json:"cloud_profile_id,omitempty"`
	CloudTargetDir   string            `json:"cloud_target_dir,omitempty"`
	AutoTGMode       string            `json:"auto_tg_mode,omitempty"` // default, enabled, disabled
	TGProfileID      string            `json:"tg_profile_id,omitempty"`
}

type BatchCreateRequest struct {
	URLs             []string          `json:"urls"`
	Engine           TaskEngine        `json:"engine,omitempty"`
	RootID           string            `json:"root_id,omitempty"`
	SaveSubdir       string            `json:"save_subdir,omitempty"`
	UseSmartCategory *bool             `json:"use_smart_category,omitempty"`
	Threads          int               `json:"threads,omitempty"`
	SpeedLimit       int64             `json:"speed_limit,omitempty"`
	Headers          map[string]string `json:"headers,omitempty"`
	ProxyURL         string            `json:"proxy_url,omitempty"`
	InsecureTLS      bool              `json:"insecure_tls,omitempty"`
	OutputFormat     string            `json:"output_format,omitempty"`
	YTDLPFormat      string            `json:"ytdlp_format,omitempty"`
	YTDLPExtraArgs   string            `json:"ytdlp_extra_args,omitempty"`
	CookieID         string            `json:"cookie_id,omitempty"`
	DuplicatePolicy  DuplicatePolicy   `json:"duplicate_policy,omitempty"`
	MaxRetries       int               `json:"max_retries,omitempty"`
	AllowSkipBadSegs *bool             `json:"allow_skip_bad_segs,omitempty"`
	AutoStart        *bool             `json:"auto_start,omitempty"`
	AutoCloudMode    string            `json:"auto_cloud_mode,omitempty"`
	CloudProfileID   string            `json:"cloud_profile_id,omitempty"`
	CloudTargetDir   string            `json:"cloud_target_dir,omitempty"`
	AutoTGMode       string            `json:"auto_tg_mode,omitempty"`
	TGProfileID      string            `json:"tg_profile_id,omitempty"`
}

// Settings holds offline download, notification, and OpenList auto-transfer global preferences.
type Settings struct {
	// Offline download engine settings
	DefaultDownloadRoot string          `json:"default_download_root"`
	MaxConcurrentTasks  int             `json:"max_concurrent_tasks"`
	DefaultThreads      int             `json:"default_threads"`
	GlobalSpeedLimit    int64           `json:"global_speed_limit"` // bytes/sec, 0 = unlimited
	ProxyURL            string          `json:"proxy_url"`
	DefaultUserAgent    string          `json:"default_user_agent"`
	SmartCategorize     bool            `json:"smart_categorize"`
	DuplicatePolicy     DuplicatePolicy `json:"duplicate_policy"`
	DefaultStreamFormat string          `json:"default_stream_format"` // mp4, mkv, ts
	AllowSkipBadSegs    bool            `json:"allow_skip_bad_segs"`
	MaxBadSegRatio      float64         `json:"max_bad_seg_ratio"` // e.g. 0.05 = 5%
	MaxRetries          int             `json:"max_retries"`
	MinFreeSpaceMB      int64           `json:"min_free_space_mb"`

	// Notifications
	NotifyOnComplete      bool   `json:"notify_on_complete"`
	NotifyOnFail          bool   `json:"notify_on_fail"`
	NotifyOnCloudComplete bool   `json:"notify_on_cloud_complete"`
	NotifyOnCloudFail     bool   `json:"notify_on_cloud_fail"`
	WebhookURL            string `json:"webhook_url"`
	BarkURL               string `json:"bark_url"`
	TelegramBotToken      string `json:"telegram_bot_token"`
	TelegramHasToken      bool   `json:"telegram_has_token"`
	TelegramChatID        string `json:"telegram_chat_id"`

	// OpenList global auto-transfer rules
	OpenListMaxConcurrent int    `json:"openlist_max_concurrent"` // 1..8, default 2
	AutoCloudUpload       bool   `json:"auto_cloud_upload"`       // auto transfer after chunked upload completes
	AutoCloudUploadProf   string `json:"auto_cloud_upload_profile_id"`
	AutoCloudUploadDir    string `json:"auto_cloud_upload_dir"`
	AutoCloudUploadKeepSub bool  `json:"auto_cloud_upload_keep_subdir"`
	AutoCloudUploadAction string `json:"auto_cloud_upload_local_action"` // keep, trash, delete
	AutoCloudUploadConf   string `json:"auto_cloud_upload_conflict"`     // skip, overwrite, rename

	AutoCloudDownload       bool   `json:"auto_cloud_download"` // auto transfer after offline download completes
	AutoCloudDownloadProf   string `json:"auto_cloud_download_profile_id"`
	AutoCloudDownloadDir    string `json:"auto_cloud_download_dir"`
	AutoCloudDownloadKeepSub bool  `json:"auto_cloud_download_keep_subdir"`
	AutoCloudDownloadAction string `json:"auto_cloud_download_local_action"` // keep, trash, delete
	AutoCloudDownloadConf   string `json:"auto_cloud_download_conflict"`     // skip, overwrite, rename

	// Telegram global auto-push & concurrency rules
	TGMaxTranscode       int    `json:"tg_max_transcode"` // 1..4, default 1
	AutoTGUpload         bool   `json:"auto_tg_upload"`
	AutoTGUploadProf     string `json:"auto_tg_upload_profile_id"`
	AutoTGUploadAction   string `json:"auto_tg_upload_local_action"` // keep, trash, delete
	AutoTGDownload       bool   `json:"auto_tg_download"`
	AutoTGDownloadProf   string `json:"auto_tg_download_profile_id"`
	AutoTGDownloadAction string `json:"auto_tg_download_local_action"` // keep, trash, delete
}

func DefaultSettings() Settings {
	return Settings{
		DefaultDownloadRoot:      "downloads",
		MaxConcurrentTasks:       3,
		DefaultThreads:           8,
		GlobalSpeedLimit:         0,
		ProxyURL:                 "",
		DefaultUserAgent:         "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36",
		SmartCategorize:          true,
		DuplicatePolicy:          DuplicateRename,
		DefaultStreamFormat:      "mp4",
		AllowSkipBadSegs:         true,
		MaxBadSegRatio:           0.05,
		MaxRetries:               4,
		MinFreeSpaceMB:           256,
		NotifyOnComplete:         true,
		NotifyOnFail:             true,
		NotifyOnCloudComplete:    true,
		NotifyOnCloudFail:        true,
		OpenListMaxConcurrent:    2,
		AutoCloudUploadKeepSub:   true,
		AutoCloudUploadAction:    "keep",
		AutoCloudUploadConf:      "skip",
		AutoCloudDownloadKeepSub: true,
		AutoCloudDownloadAction:  "keep",
		AutoCloudDownloadConf:    "skip",
		TGMaxTranscode:           1,
		AutoTGUploadAction:       "keep",
		AutoTGDownloadAction:     "keep",
	}
}

type SiteCookie struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Domain    string    `json:"domain"`
	FilePath  string    `json:"-"`
	LineCount int       `json:"line_count"`
	UpdatedAt time.Time `json:"updated_at"`
}

type APIKey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

type ToolStatus struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Path      string `json:"path"`
	Version   string `json:"version"`
}

type WSEvent struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

// ---------- OpenList Multi-Instance & Transfer Models ----------

type OpenListPathMapping struct {
	RootID            string `json:"root_id"`
	OpenListMountPath string `json:"openlist_mount_path"`
}

type OpenListTargetPreset struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type OpenListProfile struct {
	ID                    string                 `json:"id"`
	Name                  string                 `json:"name"`
	BaseURL               string                 `json:"base_url"`
	AuthMode              string                 `json:"auth_mode"` // password | static_token
	Username              string                 `json:"username"`
	Password              string                 `json:"password,omitempty"`     // write-only on create/update
	StaticToken           string                 `json:"static_token,omitempty"` // write-only on create/update
	HasPassword           bool                   `json:"has_password"`
	HasStaticToken        bool                   `json:"has_static_token"`
	UseHashLogin          bool                   `json:"use_hash_login"`
	DefaultTargetDir      string                 `json:"default_target_dir"`
	DefaultTransferMode   string                 `json:"default_transfer_mode"`   // auto | copy | put
	DefaultConflictPolicy string                 `json:"default_conflict_policy"` // skip | overwrite | rename
	DefaultLocalAction    string                 `json:"default_local_action"`    // keep | trash | delete
	PathMappings          []OpenListPathMapping  `json:"path_mappings"`
	TargetPresets         []OpenListTargetPreset `json:"target_presets"`
	Enabled               bool                   `json:"enabled"`
	LastStatus            string                 `json:"last_status"` // untested | ok | auth_error | error
	LastError             string                 `json:"last_error,omitempty"`
	UpdatedAt             time.Time              `json:"updated_at"`
}

type OpenListJobStatus string

const (
	CloudStatusQueued    OpenListJobStatus = "queued"
	CloudStatusChecking  OpenListJobStatus = "checking"
	CloudStatusUploading OpenListJobStatus = "uploading"
	CloudStatusPolling   OpenListJobStatus = "polling"
	CloudStatusCompleted OpenListJobStatus = "completed"
	CloudStatusSkipped   OpenListJobStatus = "skipped"
	CloudStatusFailed    OpenListJobStatus = "failed"
	CloudStatusCanceled  OpenListJobStatus = "canceled"
)

type OpenListJob struct {
	ID             string            `json:"id"`
	ProfileID      string            `json:"profile_id"`
	ProfileName    string            `json:"profile_name,omitempty"`
	SourceType     string            `json:"source_type"` // upload | download | manual
	SourceRefID    string            `json:"source_ref_id,omitempty"`
	RootID         string            `json:"root_id"`
	LocalRelPath   string            `json:"local_rel_path"`
	IsDir          bool              `json:"is_dir"`
	FileSize       int64             `json:"file_size"`
	RemoteDir      string            `json:"remote_dir"`
	RemoteName     string            `json:"remote_name"`
	TransferMode   string            `json:"transfer_mode"`   // auto | copy | put (resolved to copy or put at runtime)
	ConflictPolicy string            `json:"conflict_policy"` // skip | overwrite | rename
	LocalAction    string            `json:"local_action"`    // keep | trash | delete
	Status         OpenListJobStatus `json:"status"`
	SkipReason     string            `json:"skip_reason,omitempty"`
	RemoteTaskID   string            `json:"remote_task_id,omitempty"`
	Progress       float64           `json:"progress"`
	BytesSent      int64             `json:"bytes_sent"`
	Speed          int64             `json:"speed"`
	StatusMessage  string            `json:"status_message,omitempty"`
	ErrorMessage   string            `json:"error_message,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
	CompletedAt    *time.Time        `json:"completed_at,omitempty"`
}

type OpenListRemoteEntry struct {
	Name     string            `json:"name"`
	Size     int64             `json:"size"`
	IsDir    bool              `json:"is_dir"`
	Modified string            `json:"modified"`
	Sign     string            `json:"sign,omitempty"`
	HashInfo map[string]string `json:"hash_info,omitempty"`
}

type CreateOpenListJobRequest struct {
	ProfileID      string   `json:"profile_id"`
	RootID         string   `json:"root_id"`
	Paths          []string `json:"paths"`
	RemoteDir      string   `json:"remote_dir"`
	PreserveSubdir bool     `json:"preserve_subdir"`
	TransferMode   string   `json:"transfer_mode,omitempty"`   // auto | copy | put
	ConflictPolicy string   `json:"conflict_policy,omitempty"` // skip | overwrite | rename
	LocalAction    string   `json:"local_action,omitempty"`    // keep | trash | delete
}

// ---------- Telegram Push Engine Models ----------

type TGPathMapping struct {
	DropDockPrefix string `json:"dropdock_prefix"`
	BotAPIPrefix   string `json:"botapi_prefix"`
}

type TGProfile struct {
	ID                 string          `json:"id"`
	Name               string          `json:"name"`
	Enabled            bool            `json:"enabled"`
	IsDefault          bool            `json:"is_default"`
	APIBase            string          `json:"api_base"`
	BotToken           string          `json:"bot_token,omitempty"` // write-only on create/update
	HasBotToken        bool            `json:"has_bot_token"`
	BotTokenMask       string          `json:"bot_token_mask,omitempty"`
	ChatID             string          `json:"chat_id"`
	MessageThreadID    int64           `json:"message_thread_id"`
	LocalPathEnabled   bool            `json:"local_path_enabled"`
	LocalPathMaps      []TGPathMapping `json:"local_path_maps"`
	MaxSegmentMB       int             `json:"max_segment_mb"`
	TranscodeMode      string          `json:"transcode_mode"` // smart | remux_only | none
	ImageDualSend      bool            `json:"image_dual_send"`
	CaptionTemplate    string          `json:"caption_template"`
	DedupEnabled       bool            `json:"dedup_enabled"`
	DefaultLocalAction string          `json:"default_local_action"` // keep | trash | delete
	SilentSend         bool            `json:"silent_send"`
	LastStatus         string          `json:"last_status"` // untested | ok | error
	LastError          string          `json:"last_error,omitempty"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

type TGJobStatus string

const (
	TGStatusQueued      TGJobStatus = "queued"
	TGStatusProbing     TGJobStatus = "probing"
	TGStatusTranscoding TGJobStatus = "transcoding"
	TGStatusSplitting   TGJobStatus = "splitting"
	TGStatusUploading   TGJobStatus = "uploading"
	TGStatusCompleted   TGJobStatus = "completed"
	TGStatusSkipped     TGJobStatus = "skipped"
	TGStatusFailed      TGJobStatus = "failed"
	TGStatusCanceled    TGJobStatus = "canceled"
)

type TGJob struct {
	ID              string      `json:"id"`
	ProfileID       string      `json:"profile_id"`
	ProfileName     string      `json:"profile_name,omitempty"`
	ChatID          string      `json:"chat_id,omitempty"`
	MessageThreadID int64       `json:"message_thread_id,omitempty"`
	SourceType      string      `json:"source_type"` // manual | auto_upload | auto_download
	SourceRefID     string      `json:"source_ref_id,omitempty"`
	RootID          string      `json:"root_id"`
	LocalRelPath    string      `json:"local_rel_path"`
	SourceName      string      `json:"source_name"`
	FileSize        int64       `json:"file_size"`
	FileFingerprint string      `json:"file_fingerprint,omitempty"`
	Caption         string      `json:"caption,omitempty"`
	LocalAction     string      `json:"local_action"` // keep | trash | delete
	ForcePush       bool        `json:"force_push,omitempty"`
	Status          TGJobStatus `json:"status"`
	StageMessage    string      `json:"stage_message,omitempty"`
	Progress        float64     `json:"progress"`
	UploadedBytes   int64       `json:"uploaded_bytes"`
	TotalBytes      int64       `json:"total_bytes"`
	SpeedBps        int64       `json:"speed_bps"`
	TotalParts      int         `json:"total_parts"`
	SentParts       int         `json:"sent_parts"`
	SentMessageIDs  []int64     `json:"sent_message_ids,omitempty"`
	SkipReason      string      `json:"skip_reason,omitempty"`
	ErrorMessage    string      `json:"error_message,omitempty"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	CompletedAt     *time.Time  `json:"completed_at,omitempty"`
}

type CreateTGJobRequest struct {
	ProfileID       string   `json:"profile_id"`
	RootID          string   `json:"root_id"`
	Paths           []string `json:"paths"`
	MessageThreadID *int64   `json:"message_thread_id,omitempty"`
	Caption         string   `json:"caption,omitempty"`
	LocalAction     string   `json:"local_action,omitempty"` // keep | trash | delete
	ForcePush       bool     `json:"force_push,omitempty"`
}

// ---------- File Preview Metadata ----------

type PreviewMeta struct {
	Kind            string  `json:"kind"` // image | video | audio | pdf | markdown | text | unsupported
	Name            string  `json:"name"`
	Ext             string  `json:"ext"`
	Mime            string  `json:"mime"`
	Size            int64   `json:"size"`
	BrowserPlayable bool    `json:"browser_playable"`
	NeedsTranscode  bool    `json:"needs_transcode"`
	CanTranscode    bool    `json:"can_transcode"`
	DurationSec     float64 `json:"duration_sec,omitempty"`
	Width           int     `json:"width,omitempty"`
	Height          int     `json:"height,omitempty"`
	VideoCodec      string  `json:"video_codec,omitempty"`
	AudioCodec      string  `json:"audio_codec,omitempty"`
	TextMaxBytes    int64   `json:"text_max_bytes,omitempty"`
}
