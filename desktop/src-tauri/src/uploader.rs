use crate::nodes::NodeStore;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use std::collections::{HashMap, HashSet};
use std::fs;
use std::io::{Read, Seek, SeekFrom};
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::Arc;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};
use tauri::{AppHandle, Emitter};
use tauri_plugin_notification::NotificationExt;
use tokio::io::{AsyncReadExt, AsyncSeekExt};
use tokio::sync::{Mutex, RwLock};
use walkdir::WalkDir;

const SAMPLE_SIZE: u64 = 65536;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DesktopTransferConfig {
    pub concurrency: usize,
    pub wan_chunk_mb: u64,
    pub lan_chunk_mb: u64,
    pub speed_limit_mbps: f64,
    pub conflict_policy: String,
    pub auto_resume_on_start: bool,
}

impl Default for DesktopTransferConfig {
    fn default() -> Self {
        Self {
            concurrency: 3,
            wan_chunk_mb: 8,
            lan_chunk_mb: 16,
            speed_limit_mbps: 0.0,
            conflict_policy: "rename".into(),
            auto_resume_on_start: true,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DesktopTask {
    pub local_id: String,
    pub node_id: String,
    pub root_id: String,
    pub target_dir: String,
    pub local_path: String,
    pub filename: String,
    pub file_size: u64,
    pub mtime_ms: i64,
    pub conflict_policy: String,
    pub upload_id: Option<String>,
    pub chunk_size: u64,
    pub total_chunks: usize,
    pub uploaded_chunks_count: usize,
    pub uploaded_bytes: u64,
    pub speed_bps: f64,
    pub eta_sec: f64,
    pub status: String, // queued|hashing|uploading|paused|waiting_network|finalizing|completed|error
    pub channel: String, // lan|wan|""
    pub resumed: bool,
    pub final_path: Option<String>,
    pub skipped: bool,
    pub error: Option<String>,
    pub created_at: i64,
}

#[derive(Debug, Deserialize)]
struct InitResponse {
    upload_id: String,
    chunk_size: u64,
    total_chunks: usize,
    uploaded_chunks: Vec<usize>,
    uploaded_bytes: u64,
    #[serde(default)]
    resumed: bool,
}

#[derive(Debug, Deserialize)]
struct CompleteResponse {
    final_path: String,
    #[serde(default)]
    skipped: bool,
}

#[derive(Debug, Clone, Serialize)]
pub struct ChannelSwitchedEvent {
    pub node_id: String,
    pub channel: String,
    pub active_url: String,
}

struct SpeedLimiter {
    next_allowed: Mutex<Instant>,
}

impl SpeedLimiter {
    fn new() -> Self {
        Self {
            next_allowed: Mutex::new(Instant::now()),
        }
    }

    async fn consume(&self, bytes: u64, limit_mbps: f64, cancel: &AtomicBool) {
        if limit_mbps <= 0.0 {
            return;
        }
        let limit_bps = limit_mbps * 1024.0 * 1024.0;
        let cost = Duration::from_secs_f64(bytes as f64 / limit_bps);
        let wait = {
            let mut next = self.next_allowed.lock().await;
            let now = Instant::now();
            let sleep_dur = if *next > now { *next - now } else { Duration::ZERO };
            *next = std::cmp::max(now, *next) + cost;
            sleep_dur
        };
        if wait > Duration::from_millis(5) {
            let deadline = Instant::now() + wait;
            while Instant::now() < deadline {
                if cancel.load(Ordering::Relaxed) {
                    return;
                }
                tokio::time::sleep(Duration::from_millis(50).min(deadline - Instant::now())).await;
            }
        }
    }
}

/// Protocol v1 exact fast sampled fingerprint (<50ms even for 50GB files).
pub fn compute_fast_fingerprint(path: &Path, file_size: u64, mtime_ms: i64) -> Result<String, String> {
    let mut f = fs::File::open(path).map_err(|e| format!("无法打开本地文件: {}", e))?;
    let mut hasher = Sha256::new();
    hasher.update(format!("{}:{}:", file_size, mtime_ms).as_bytes());

    if file_size <= SAMPLE_SIZE * 3 {
        let mut buf = vec![0u8; file_size as usize];
        f.read_exact(&mut buf).map_err(|e| e.to_string())?;
        hasher.update(&buf);
    } else {
        let mut buf = vec![0u8; SAMPLE_SIZE as usize];
        // Head
        f.seek(SeekFrom::Start(0)).map_err(|e| e.to_string())?;
        f.read_exact(&mut buf).map_err(|e| e.to_string())?;
        hasher.update(&buf);

        // Mid
        let mid = (file_size - SAMPLE_SIZE) / 2;
        f.seek(SeekFrom::Start(mid)).map_err(|e| e.to_string())?;
        f.read_exact(&mut buf).map_err(|e| e.to_string())?;
        hasher.update(&buf);

        // Tail
        let tail = file_size - SAMPLE_SIZE;
        f.seek(SeekFrom::Start(tail)).map_err(|e| e.to_string())?;
        f.read_exact(&mut buf).map_err(|e| e.to_string())?;
        hasher.update(&buf);
    }

    Ok(hex::encode(hasher.finalize()))
}

pub struct TransferEngine {
    tasks_path: PathBuf,
    config_path: PathBuf,
    nodes: Arc<NodeStore>,
    http: reqwest::Client,
    tasks: RwLock<Vec<DesktopTask>>,
    config: RwLock<DesktopTransferConfig>,
    active_flags: Mutex<HashMap<String, Arc<AtomicBool>>>,
    app: RwLock<Option<AppHandle>>,
}

impl TransferEngine {
    pub fn load(data_dir: PathBuf, nodes: Arc<NodeStore>) -> Arc<Self> {
        let _ = fs::create_dir_all(&data_dir);
        let tasks_path = data_dir.join("tasks.json");
        let config_path = data_dir.join("transfer_config.json");

        let config: DesktopTransferConfig = fs::read_to_string(&config_path)
            .ok()
            .and_then(|s| serde_json::from_str(&s).ok())
            .unwrap_or_default();

        let mut tasks: Vec<DesktopTask> = fs::read_to_string(&tasks_path)
            .ok()
            .and_then(|s| serde_json::from_str(&s).ok())
            .unwrap_or_default();

        // Recover unfinished tasks after desktop restart / reboot.
        for t in &mut tasks {
            if matches!(
                t.status.as_str(),
                "uploading" | "hashing" | "finalizing" | "waiting_network" | "queued"
            ) {
                t.speed_bps = 0.0;
                t.eta_sec = 0.0;
                t.status = if config.auto_resume_on_start {
                    "queued".into()
                } else {
                    "paused".into()
                };
            }
        }

        let http = reqwest::Client::builder()
            .connect_timeout(Duration::from_secs(10))
            .timeout(Duration::from_secs(180))
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());

        Arc::new(Self {
            tasks_path,
            config_path,
            nodes,
            http,
            tasks: RwLock::new(tasks),
            config: RwLock::new(config),
            active_flags: Mutex::new(HashMap::new()),
            app: RwLock::new(None),
        })
    }

    pub async fn attach_app(self: &Arc<Self>, handle: AppHandle) {
        *self.app.write().await = Some(handle);
        self.kick().await;
    }

    fn persist_tasks_sync(path: &PathBuf, list: &[DesktopTask]) {
        if let Ok(json) = serde_json::to_string_pretty(list) {
            let tmp = path.with_extension("json.tmp");
            if fs::write(&tmp, json).is_ok() {
                let _ = fs::rename(&tmp, path);
            }
        }
    }

    async fn emit_snapshot(&self, persist: bool) {
        let list = self.tasks.read().await.clone();
        if persist {
            Self::persist_tasks_sync(&self.tasks_path, &list);
        }
        if let Some(app) = self.app.read().await.as_ref() {
            let _ = app.emit("desktop-transfers-updated", &list);
        }
    }

    pub async fn list_tasks(&self) -> Vec<DesktopTask> {
        self.tasks.read().await.clone()
    }

    pub async fn get_config(&self) -> DesktopTransferConfig {
        self.config.read().await.clone()
    }

    pub async fn update_config(&self, mut next: DesktopTransferConfig) -> DesktopTransferConfig {
        next.concurrency = next.concurrency.clamp(1, 6);
        next.wan_chunk_mb = next.wan_chunk_mb.clamp(1, 64);
        next.lan_chunk_mb = next.lan_chunk_mb.clamp(2, 64);
        if next.speed_limit_mbps < 0.0 {
            next.speed_limit_mbps = 0.0;
        }
        *self.config.write().await = next.clone();
        if let Ok(json) = serde_json::to_string_pretty(&next) {
            let _ = fs::write(&self.config_path, json);
        }
        next
    }

    pub async fn enqueue_paths(
        self: &Arc<Self>,
        paths: Vec<String>,
        node_id: String,
        root_id: String,
        target_dir: String,
    ) -> Result<Vec<DesktopTask>, String> {
        let cfg = self.config.read().await.clone();
        let now_ms = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map(|d| d.as_millis() as i64)
            .unwrap_or(0);

        let mut discovered: Vec<(PathBuf, String)> = Vec::new();
        for raw in paths {
            let p = PathBuf::from(&raw);
            let meta = fs::metadata(&p).map_err(|e| format!("无法读取 {:?}: {}", raw, e))?;
            if meta.is_file() {
                discovered.push((p, target_dir.clone()));
            } else if meta.is_dir() {
                let root_folder_name = p
                    .file_name()
                    .and_then(|s| s.to_str())
                    .unwrap_or("folder")
                    .to_string();
                for entry in WalkDir::new(&p).into_iter().filter_map(|e| e.ok()) {
                    if !entry.file_type().is_file() {
                        continue;
                    }
                    let rel = entry.path().strip_prefix(&p).unwrap_or(entry.path());
                    let parent_rel = rel
                        .parent()
                        .map(|pp| pp.to_string_lossy().replace('\\', "/"))
                        .unwrap_or_default();
                    let sub_dir = [target_dir.as_str(), root_folder_name.as_str(), parent_rel.as_str()]
                        .into_iter()
                        .filter(|s| !s.is_empty())
                        .collect::<Vec<_>>()
                        .join("/");
                    discovered.push((entry.into_path(), sub_dir));
                }
            }
        }

        let mut added = Vec::with_capacity(discovered.len());
        for (idx, (file_path, dir)) in discovered.into_iter().enumerate() {
            let meta = fs::metadata(&file_path).map_err(|e| e.to_string())?;
            let file_size = meta.len();
            let mtime_ms = meta
                .modified()
                .ok()
                .and_then(|t| t.duration_since(UNIX_EPOCH).ok())
                .map(|d| d.as_millis() as i64)
                .unwrap_or(0);
            let filename = file_path
                .file_name()
                .and_then(|s| s.to_str())
                .unwrap_or("file")
                .to_string();
            let chunk_size = cfg.wan_chunk_mb * 1024 * 1024;
            let total_chunks = if file_size == 0 {
                0
            } else {
                file_size.div_ceil(chunk_size) as usize
            };

            added.push(DesktopTask {
                local_id: format!("dt_{}_{}", now_ms, uuid::Uuid::new_v4().simple()),
                node_id: node_id.clone(),
                root_id: root_id.clone(),
                target_dir: dir,
                local_path: file_path.to_string_lossy().to_string(),
                filename,
                file_size,
                mtime_ms,
                conflict_policy: cfg.conflict_policy.clone(),
                upload_id: None,
                chunk_size,
                total_chunks,
                uploaded_chunks_count: 0,
                uploaded_bytes: 0,
                speed_bps: 0.0,
                eta_sec: 0.0,
                status: "queued".into(),
                channel: String::new(),
                resumed: false,
                final_path: None,
                skipped: false,
                error: None,
                created_at: now_ms + idx as i64,
            });
        }

        {
            let mut guard = self.tasks.write().await;
            for item in added.iter().rev() {
                guard.insert(0, item.clone());
            }
        }
        self.emit_snapshot(true).await;
        self.kick().await;
        Ok(added)
    }

    pub async fn pause_task(&self, local_id: &str) {
        if let Some(flag) = self.active_flags.lock().await.get(local_id) {
            flag.store(true, Ordering::Relaxed);
        }
        {
            let mut guard = self.tasks.write().await;
            if let Some(t) = guard.iter_mut().find(|t| t.local_id == local_id) {
                if !matches!(t.status.as_str(), "completed") {
                    t.status = "paused".into();
                    t.speed_bps = 0.0;
                    t.eta_sec = 0.0;
                }
            }
        }
        self.emit_snapshot(true).await;
    }

    pub async fn resume_task(self: &Arc<Self>, local_id: &str) {
        {
            let mut guard = self.tasks.write().await;
            if let Some(t) = guard.iter_mut().find(|t| t.local_id == local_id) {
                if matches!(t.status.as_str(), "paused" | "error") {
                    t.status = "queued".into();
                    t.error = None;
                }
            }
        }
        self.emit_snapshot(true).await;
        self.kick().await;
    }

    pub async fn pause_all(&self) {
        {
            let flags = self.active_flags.lock().await;
            for flag in flags.values() {
                flag.store(true, Ordering::Relaxed);
            }
        }
        {
            let mut guard = self.tasks.write().await;
            for t in guard.iter_mut() {
                if matches!(
                    t.status.as_str(),
                    "queued" | "hashing" | "uploading" | "waiting_network"
                ) {
                    t.status = "paused".into();
                    t.speed_bps = 0.0;
                    t.eta_sec = 0.0;
                }
            }
        }
        self.emit_snapshot(true).await;
    }

    pub async fn resume_all(self: &Arc<Self>) {
        {
            let mut guard = self.tasks.write().await;
            for t in guard.iter_mut() {
                if matches!(t.status.as_str(), "paused" | "error") {
                    t.status = "queued".into();
                    t.error = None;
                }
            }
        }
        self.emit_snapshot(true).await;
        self.kick().await;
    }

    pub async fn cancel_task(&self, local_id: &str, delete_server_session: bool) {
        if let Some(flag) = self.active_flags.lock().await.get(local_id) {
            flag.store(true, Ordering::Relaxed);
        }
        let removed = {
            let mut guard = self.tasks.write().await;
            let pos = guard.iter().position(|t| t.local_id == local_id);
            pos.map(|i| guard.remove(i))
        };
        if delete_server_session {
            if let Some(t) = removed {
                if let (Some(up_id), Some(node)) = (t.upload_id, self.nodes.get(&t.node_id).await) {
                    if !node.active_url.is_empty() && t.status != "completed" {
                        let _ = self
                            .http
                            .delete(format!("{}/api/uploads/{}", node.active_url, up_id))
                            .bearer_auth(&node.token)
                            .send()
                            .await;
                    }
                }
            }
        }
        self.emit_snapshot(true).await;
    }

    pub async fn clear_completed(&self) {
        {
            let mut guard = self.tasks.write().await;
            guard.retain(|t| t.status != "completed");
        }
        self.emit_snapshot(true).await;
    }

    pub fn kick(
        self: &Arc<Self>,
    ) -> std::pin::Pin<Box<dyn std::future::Future<Output = ()> + Send + '_>> {
        Box::pin(async move {
            const MAX_PARALLEL_FILES: usize = 2;

            let mut to_start = Vec::new();
            {
                let mut flags = self.active_flags.lock().await;
                let guard = self.tasks.read().await;
                for t in guard.iter() {
                    if flags.len() >= MAX_PARALLEL_FILES {
                        break;
                    }
                    if t.status != "queued" || flags.contains_key(&t.local_id) {
                        continue;
                    }
                    let cancel = Arc::new(AtomicBool::new(false));
                    flags.insert(t.local_id.clone(), cancel.clone());
                    to_start.push((t.local_id.clone(), cancel));
                }
            }

            for (local_id, cancel) in to_start {
                let engine = Arc::clone(self);
                tokio::spawn(async move {
                    let res = engine.run_single_task(&local_id, cancel.clone()).await;
                    {
                        engine.active_flags.lock().await.remove(&local_id);
                    }
                    if let Err(err_msg) = res {
                        if !cancel.load(Ordering::Relaxed) {
                            engine
                                .patch_task(&local_id, true, |t| {
                                    t.status = "error".into();
                                    t.speed_bps = 0.0;
                                    t.eta_sec = 0.0;
                                    t.error = Some(err_msg.clone());
                                })
                                .await;
                        }
                    }
                    engine.kick().await;
                });
            }
        })
    }

    async fn patch_task<F>(&self, local_id: &str, persist: bool, f: F)
    where
        F: FnOnce(&mut DesktopTask),
    {
        {
            let mut guard = self.tasks.write().await;
            if let Some(t) = guard.iter_mut().find(|t| t.local_id == local_id) {
                f(t);
            }
        }
        self.emit_snapshot(persist).await;
    }

    async fn run_single_task(
        self: &Arc<Self>,
        local_id: &str,
        cancel: Arc<AtomicBool>,
    ) -> Result<(), String> {
        let task = self
            .tasks
            .read()
            .await
            .iter()
            .find(|t| t.local_id == local_id)
            .cloned()
            .ok_or_else(|| "task missing".to_string())?;

        let node = self
            .nodes
            .get(&task.node_id)
            .await
            .ok_or_else(|| "目标服务端节点不存在".to_string())?;
        if node.token.is_empty() {
            return Err("当前节点未登录，请先重新登录".into());
        }

        // Probe best LAN/WAN endpoint before starting
        let probe = self.nodes.probe_node(&node.id).await?;
        if probe.active_url.is_empty() {
            return Err(probe.error.unwrap_or_else(|| "服务端当前不可达".into()));
        }

        let active_url = Arc::new(RwLock::new(probe.active_url.clone()));
        let active_channel = Arc::new(RwLock::new(probe.channel.clone()));
        let token = node.token.clone();

        self.patch_task(local_id, false, |t| {
            t.status = "hashing".into();
            t.channel = probe.channel.clone();
            t.error = None;
        })
        .await;

        let path_clone = PathBuf::from(&task.local_path);
        let fsize = task.file_size;
        let mtime = task.mtime_ms;
        let fingerprint = tokio::task::spawn_blocking(move || {
            compute_fast_fingerprint(&path_clone, fsize, mtime)
        })
        .await
        .map_err(|e| e.to_string())??;

        if cancel.load(Ordering::Relaxed) {
            return Ok(());
        }

        let cfg = self.config.read().await.clone();
        let preferred_chunk = if probe.channel == "lan" {
            cfg.lan_chunk_mb * 1024 * 1024
        } else {
            cfg.wan_chunk_mb * 1024 * 1024
        };

        let init_url = format!("{}/api/uploads/init", active_url.read().await);
        let init_resp = self
            .http
            .post(&init_url)
            .bearer_auth(&token)
            .json(&serde_json::json!({
                "root_id": task.root_id,
                "target_dir": task.target_dir,
                "filename": task.filename,
                "file_size": task.file_size,
                "fingerprint": fingerprint,
                "conflict_policy": task.conflict_policy,
                "preferred_chunk_size": preferred_chunk,
            }))
            .send()
            .await
            .map_err(|e| format!("初始化上传失败: {}", e))?;

        if init_resp.status().as_u16() == 401 {
            return Err("登录会话已过期或服务端已重启，请重新登录该节点".into());
        }
        if !init_resp.status().is_success() {
            let text = init_resp.text().await.unwrap_or_default();
            return Err(format!("初始化上传被拒绝: {}", text));
        }

        let session: InitResponse = init_resp
            .json()
            .await
            .map_err(|e| format!("解析上传会话失败: {}", e))?;

        let done_set: HashSet<usize> = session.uploaded_chunks.iter().copied().collect();
        let pending: Vec<usize> = (0..session.total_chunks)
            .filter(|i| !done_set.contains(i))
            .collect();

        let confirmed_bytes = Arc::new(AtomicU64::new(session.uploaded_bytes));
        let done_count = Arc::new(AtomicU64::new(done_set.len() as u64));

        self.patch_task(local_id, true, |t| {
            t.status = "uploading".into();
            t.upload_id = Some(session.upload_id.clone());
            t.chunk_size = session.chunk_size;
            t.total_chunks = session.total_chunks;
            t.uploaded_chunks_count = done_set.len();
            t.uploaded_bytes = session.uploaded_bytes;
            t.resumed = session.resumed && !done_set.is_empty();
        })
        .await;

        // Background LAN upgrade watcher when currently on WAN & node has lan_url
        let lan_watch_stop = Arc::new(AtomicBool::new(false));
        if !node.lan_url.is_empty() && node.prefer_lan {
            let nodes_ref = Arc::clone(&self.nodes);
            let node_id_clone = node.id.clone();
            let active_url_ref = Arc::clone(&active_url);
            let active_ch_ref = Arc::clone(&active_channel);
            let stop_ref = Arc::clone(&lan_watch_stop);
            let cancel_ref = Arc::clone(&cancel);
            let app_ref = self.app.read().await.clone();
            tokio::spawn(async move {
                loop {
                    tokio::time::sleep(Duration::from_secs(20)).await;
                    if stop_ref.load(Ordering::Relaxed) || cancel_ref.load(Ordering::Relaxed) {
                        break;
                    }
                    if *active_ch_ref.read().await == "wan" {
                        if let Ok(p) = nodes_ref.probe_node(&node_id_clone).await {
                            if p.channel == "lan" && !p.active_url.is_empty() {
                                *active_url_ref.write().await = p.active_url.clone();
                                *active_ch_ref.write().await = "lan".into();
                                if let Some(app) = app_ref.as_ref() {
                                    let _ = app.emit(
                                        "desktop-node-channel",
                                        ChannelSwitchedEvent {
                                            node_id: node_id_clone.clone(),
                                            channel: "lan".into(),
                                            active_url: p.active_url,
                                        },
                                    );
                                }
                            }
                        }
                    }
                }
            });
        }

        // Speed reporter loop
        let reporter_stop = Arc::new(AtomicBool::new(false));
        {
            let engine = Arc::clone(self);
            let lid = local_id.to_string();
            let bytes_ref = Arc::clone(&confirmed_bytes);
            let count_ref = Arc::clone(&done_count);
            let ch_ref = Arc::clone(&active_channel);
            let stop_ref = Arc::clone(&reporter_stop);
            let cancel_ref = Arc::clone(&cancel);
            let total_size = task.file_size;
            tokio::spawn(async move {
                let mut last_bytes = bytes_ref.load(Ordering::Relaxed);
                let mut last_time = Instant::now();
                let mut ema = 0.0f64;
                loop {
                    tokio::time::sleep(Duration::from_millis(450)).await;
                    if stop_ref.load(Ordering::Relaxed) || cancel_ref.load(Ordering::Relaxed) {
                        break;
                    }
                    let cur = bytes_ref.load(Ordering::Relaxed);
                    let dt = last_time.elapsed().as_secs_f64();
                    if dt > 0.1 {
                        let inst = (cur.saturating_sub(last_bytes) as f64) / dt;
                        ema = if ema == 0.0 { inst } else { ema * 0.65 + inst * 0.35 };
                        last_bytes = cur;
                        last_time = Instant::now();
                    }
                    let rem = total_size.saturating_sub(cur) as f64;
                    let eta = if ema > 0.0 { rem / ema } else { 0.0 };
                    let ch = ch_ref.read().await.clone();
                    let cnt = count_ref.load(Ordering::Relaxed) as usize;
                    engine
                        .patch_task(&lid, false, |t| {
                            if t.status == "uploading" {
                                t.uploaded_bytes = cur;
                                t.uploaded_chunks_count = cnt;
                                t.speed_bps = ema;
                                t.eta_sec = eta;
                                t.channel = ch.clone();
                            }
                        })
                        .await;
                }
            });
        }

        // Concurrent chunk workers
        let limiter = Arc::new(SpeedLimiter::new());
        let cursor = Arc::new(AtomicU64::new(0));
        let pending_arc = Arc::new(pending);
        let worker_count = cfg.concurrency.clamp(1, 6).min(pending_arc.len().max(1));

        let mut handles: Vec<tokio::task::JoinHandle<Result<(), String>>> = Vec::new();
        if !pending_arc.is_empty() {
            for _ in 0..worker_count {
                let engine = Arc::clone(self);
                let pending_ref = Arc::clone(&pending_arc);
                let cursor_ref = Arc::clone(&cursor);
                let cancel_ref = Arc::clone(&cancel);
                let limiter_ref = Arc::clone(&limiter);
                let bytes_ref = Arc::clone(&confirmed_bytes);
                let count_ref = Arc::clone(&done_count);
                let active_url_ref = Arc::clone(&active_url);
                let active_ch_ref = Arc::clone(&active_channel);
                let local_path = task.local_path.clone();
                let upload_id = session.upload_id.clone();
                let chunk_size = session.chunk_size;
                let file_size = task.file_size;
                let token_clone = token.clone();
                let node_id_clone = node.id.clone();
                let lid = local_id.to_string();

                handles.push(tokio::spawn(async move {
                    loop {
                        if cancel_ref.load(Ordering::Relaxed) {
                            return Ok(());
                        }
                        let pos = cursor_ref.fetch_add(1, Ordering::Relaxed) as usize;
                        if pos >= pending_ref.len() {
                            return Ok(());
                        }
                        let chunk_idx = pending_ref[pos];
                        let offset = (chunk_idx as u64) * chunk_size;
                        let chunk_len = std::cmp::min(chunk_size, file_size - offset);

                        // Read exact chunk bytes from disk & compute native SHA-256
                        let mut f = tokio::fs::File::open(&local_path)
                            .await
                            .map_err(|e| format!("读取本地文件失败: {}", e))?;
                        f.seek(SeekFrom::Start(offset))
                            .await
                            .map_err(|e| e.to_string())?;
                        let mut buf = vec![0u8; chunk_len as usize];
                        f.read_exact(&mut buf).await.map_err(|e| e.to_string())?;
                        let hash_hex = hex::encode(Sha256::digest(&buf));

                        let mut attempt = 0u32;
                        loop {
                            if cancel_ref.load(Ordering::Relaxed) {
                                return Ok(());
                            }
                            let limit = engine.config.read().await.speed_limit_mbps;
                            limiter_ref.consume(chunk_len, limit, &cancel_ref).await;
                            if cancel_ref.load(Ordering::Relaxed) {
                                return Ok(());
                            }

                            let base = active_url_ref.read().await.clone();
                            let url = format!("{}/api/uploads/{}/chunks/{}", base, upload_id, chunk_idx);
                            let send_res = engine
                                .http
                                .put(&url)
                                .bearer_auth(&token_clone)
                                .header("Content-Type", "application/octet-stream")
                                .header("X-Chunk-SHA256", &hash_hex)
                                .body(buf.clone())
                                .send()
                                .await;

                            match send_res {
                                Ok(resp) if resp.status().is_success() => {
                                    bytes_ref.fetch_add(chunk_len, Ordering::Relaxed);
                                    count_ref.fetch_add(1, Ordering::Relaxed);
                                    break;
                                }
                                Ok(resp) if matches!(resp.status().as_u16(), 401 | 404 | 410 | 413) => {
                                    let status = resp.status().as_u16();
                                    let txt = resp.text().await.unwrap_or_default();
                                    return Err(format!("上传中止 ({}): {}", status, txt));
                                }
                                _ => {
                                    attempt += 1;
                                    // On network error, re-probe LAN/WAN seamlessly mid-upload!
                                    if let Ok(p) = engine.nodes.probe_node(&node_id_clone).await {
                                        if !p.active_url.is_empty() {
                                            *active_url_ref.write().await = p.active_url.clone();
                                            *active_ch_ref.write().await = p.channel.clone();
                                        } else {
                                            engine
                                                .patch_task(&lid, false, |t| {
                                                    t.status = "waiting_network".into();
                                                    t.speed_bps = 0.0;
                                                })
                                                .await;
                                        }
                                    }
                                    if attempt > 12 {
                                        return Err("多次重试分片失败，请检查网络连接".into());
                                    }
                                    let wait_ms = (1000u64 << (attempt - 1).min(4)).min(15000);
                                    tokio::time::sleep(Duration::from_millis(wait_ms)).await;
                                    engine
                                        .patch_task(&lid, false, |t| {
                                            if t.status == "waiting_network" {
                                                t.status = "uploading".into();
                                            }
                                        })
                                        .await;
                                }
                            }
                        }
                    }
                }));
            }
        }

        let mut worker_err: Option<String> = None;
        for h in handles {
            match h.await {
                Ok(Ok(())) => {}
                Ok(Err(e)) => {
                    cancel.store(true, Ordering::Relaxed);
                    if worker_err.is_none() {
                        worker_err = Some(e);
                    }
                }
                Err(e) => {
                    cancel.store(true, Ordering::Relaxed);
                    if worker_err.is_none() {
                        worker_err = Some(e.to_string());
                    }
                }
            }
        }

        lan_watch_stop.store(true, Ordering::Relaxed);
        reporter_stop.store(true, Ordering::Relaxed);

        if let Some(e) = worker_err {
            return Err(e);
        }
        if cancel.load(Ordering::Relaxed) {
            return Ok(());
        }

        // Complete & atomic rename on server
        self.patch_task(local_id, false, |t| {
            t.status = "finalizing".into();
            t.speed_bps = 0.0;
            t.eta_sec = 0.0;
            t.uploaded_bytes = t.file_size;
        })
        .await;

        let comp_url = format!("{}/api/uploads/{}/complete", active_url.read().await, session.upload_id);
        let comp_resp = self
            .http
            .post(&comp_url)
            .bearer_auth(&token)
            .send()
            .await
            .map_err(|e| format!("合并落盘请求失败: {}", e))?;

        if !comp_resp.status().is_success() {
            let txt = comp_resp.text().await.unwrap_or_default();
            return Err(format!("合并落盘失败: {}", txt));
        }

        let done: CompleteResponse = comp_resp
            .json()
            .await
            .map_err(|e| format!("解析完成响应失败: {}", e))?;

        self.patch_task(local_id, true, |t| {
            t.status = "completed".into();
            t.uploaded_bytes = t.file_size;
            t.uploaded_chunks_count = t.total_chunks;
            t.speed_bps = 0.0;
            t.eta_sec = 0.0;
            t.final_path = Some(done.final_path.clone());
            t.skipped = done.skipped;
        })
        .await;

        if let Some(app) = self.app.read().await.as_ref() {
            let _ = app
                .notification()
                .builder()
                .title("DropDock 上传完成")
                .body(format!("{} 已安全落盘", task.filename))
                .show();
        }

        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn fast_fingerprint_matches_protocol_v1_small_and_large() {
        let dir = std::env::temp_dir().join(format!("dropdock_fp_test_{}", uuid::Uuid::new_v4().simple()));
        fs::create_dir_all(&dir).unwrap();

        // Small file (<= 192 KiB)
        let small_path = dir.join("small.bin");
        let small_data = b"hello dropdock protocol v1";
        fs::write(&small_path, small_data).unwrap();
        let fp = compute_fast_fingerprint(&small_path, small_data.len() as u64, 1700000000000).unwrap();
        let mut h = Sha256::new();
        h.update(format!("{}:{}:", small_data.len(), 1700000000000i64).as_bytes());
        h.update(small_data);
        assert_eq!(fp, hex::encode(h.finalize()));

        // Large file (> 192 KiB)
        let large_path = dir.join("large.bin");
        let large_data: Vec<u8> = (0..300_000u32).map(|i| (i % 251) as u8).collect();
        fs::write(&large_path, &large_data).unwrap();
        let fp2 = compute_fast_fingerprint(&large_path, large_data.len() as u64, 1700000000000).unwrap();
        let mid = (large_data.len() - SAMPLE_SIZE as usize) / 2;
        let tail = large_data.len() - SAMPLE_SIZE as usize;
        let mut h2 = Sha256::new();
        h2.update(format!("{}:{}:", large_data.len(), 1700000000000i64).as_bytes());
        h2.update(&large_data[..SAMPLE_SIZE as usize]);
        h2.update(&large_data[mid..mid + SAMPLE_SIZE as usize]);
        h2.update(&large_data[tail..]);
        assert_eq!(fp2, hex::encode(h2.finalize()));

        let _ = fs::remove_dir_all(&dir);
    }
}
