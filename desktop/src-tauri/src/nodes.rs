use serde::{Deserialize, Serialize};
use std::fs;
use std::path::PathBuf;
use std::time::Duration;
use tokio::sync::RwLock;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ServerNode {
    pub id: String,
    pub name: String,
    pub lan_url: String,
    pub wan_url: String,
    #[serde(default)]
    pub server_id: String,
    #[serde(default)]
    pub token: String,
    #[serde(default = "default_true")]
    pub prefer_lan: bool,
    #[serde(default)]
    pub active_channel: String, // "lan" | "wan" | "offline"
    #[serde(default)]
    pub active_url: String,
}

fn default_true() -> bool {
    true
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PingInfo {
    pub server_id: String,
    pub server_name: String,
    pub version: String,
    pub protocol: i32,
    #[serde(default = "default_wan_mb")]
    pub default_wan_chunk_mb: u64,
    #[serde(default = "default_lan_mb")]
    pub default_lan_chunk_mb: u64,
    #[serde(default = "default_ttl")]
    pub session_ttl_hours: i32,
    #[serde(default = "default_true")]
    pub invalidate_on_restart: bool,
}

fn default_wan_mb() -> u64 {
    8
}
fn default_lan_mb() -> u64 {
    16
}
fn default_ttl() -> i32 {
    24
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProbeResult {
    pub node_id: String,
    pub channel: String, // "lan" | "wan" | "offline"
    pub active_url: String,
    pub lan_ok: bool,
    pub wan_ok: bool,
    pub server_id: String,
    pub server_name: String,
    pub version: String,
    pub default_wan_chunk_mb: u64,
    pub default_lan_chunk_mb: u64,
    pub session_ttl_hours: i32,
    pub invalidate_on_restart: bool,
    pub error: Option<String>,
}

pub struct NodeStore {
    path: PathBuf,
    nodes: RwLock<Vec<ServerNode>>,
    probe_client: reqwest::Client,
}

impl NodeStore {
    pub fn load(data_dir: PathBuf) -> Self {
        let _ = fs::create_dir_all(&data_dir);
        let path = data_dir.join("nodes.json");
        let initial: Vec<ServerNode> = fs::read_to_string(&path)
            .ok()
            .and_then(|s| serde_json::from_str(&s).ok())
            .unwrap_or_default();

        let probe_client = reqwest::Client::builder()
            .connect_timeout(Duration::from_millis(1200))
            .timeout(Duration::from_millis(2000))
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());

        Self {
            path,
            nodes: RwLock::new(initial),
            probe_client,
        }
    }

    fn persist_sync(path: &PathBuf, list: &[ServerNode]) {
        if let Ok(json) = serde_json::to_string_pretty(list) {
            let tmp = path.with_extension("json.tmp");
            if fs::write(&tmp, json).is_ok() {
                let _ = fs::rename(&tmp, path);
            }
        }
    }

    pub async fn list(&self) -> Vec<ServerNode> {
        self.nodes.read().await.clone()
    }

    pub async fn get(&self, id: &str) -> Option<ServerNode> {
        self.nodes
            .read()
            .await
            .iter()
            .find(|n| n.id == id)
            .cloned()
    }

    pub async fn upsert(&self, mut node: ServerNode) -> ServerNode {
        node.lan_url = normalize_url(&node.lan_url);
        node.wan_url = normalize_url(&node.wan_url);
        if node.id.trim().is_empty() {
            node.id = format!("node_{}", uuid::Uuid::new_v4().simple());
        }
        if node.name.trim().is_empty() {
            node.name = if !node.lan_url.is_empty() {
                node.lan_url.clone()
            } else {
                node.wan_url.clone()
            };
        }

        let mut guard = self.nodes.write().await;
        if let Some(existing) = guard.iter_mut().find(|n| n.id == node.id) {
            *existing = node.clone();
        } else {
            guard.push(node.clone());
        }
        Self::persist_sync(&self.path, &guard);
        node
    }

    pub async fn update_token(&self, node_id: &str, token: String) -> Option<ServerNode> {
        let mut guard = self.nodes.write().await;
        let found = guard.iter_mut().find(|n| n.id == node_id)?;
        found.token = token;
        let cloned = found.clone();
        Self::persist_sync(&self.path, &guard);
        Some(cloned)
    }

    pub async fn delete(&self, id: &str) -> bool {
        let mut guard = self.nodes.write().await;
        let before = guard.len();
        guard.retain(|n| n.id != id);
        let removed = guard.len() != before;
        if removed {
            Self::persist_sync(&self.path, &guard);
        }
        removed
    }

    pub async fn ping_url(&self, raw_url: &str) -> Result<PingInfo, String> {
        let base = normalize_url(raw_url);
        if base.is_empty() {
            return Err("empty url".into());
        }
        let resp = self
            .probe_client
            .get(format!("{}/api/ping", base))
            .send()
            .await
            .map_err(|e| e.to_string())?;
        if !resp.status().is_success() {
            return Err(format!("HTTP {}", resp.status()));
        }
        resp.json::<PingInfo>().await.map_err(|e| e.to_string())
    }

    /// Probes both LAN and WAN endpoints concurrently, validates server_id identity,
    /// prefers LAN when available & enabled, and updates the stored node channel.
    pub async fn probe_node(&self, node_id: &str) -> Result<ProbeResult, String> {
        let node = self
            .get(node_id)
            .await
            .ok_or_else(|| format!("node {} not found", node_id))?;

        let lan_url = normalize_url(&node.lan_url);
        let wan_url = normalize_url(&node.wan_url);

        let lan_fut = async {
            if lan_url.is_empty() {
                None
            } else {
                Some(self.ping_url(&lan_url).await)
            }
        };
        let wan_fut = async {
            if wan_url.is_empty() {
                None
            } else {
                Some(self.ping_url(&wan_url).await)
            }
        };

        let (lan_res, wan_res) = tokio::join!(lan_fut, wan_fut);

        let expected_id = node.server_id.trim();
        let lan_ping = match lan_res {
            Some(Ok(info)) if expected_id.is_empty() || info.server_id == expected_id => Some(info),
            _ => None,
        };
        let wan_ping = match wan_res {
            Some(Ok(info)) if expected_id.is_empty() || info.server_id == expected_id => Some(info),
            _ => None,
        };

        let lan_ok = lan_ping.is_some();
        let wan_ok = wan_ping.is_some();

        let (channel, active_url, chosen): (String, String, Option<PingInfo>) = if node.prefer_lan {
            if let Some(p) = lan_ping {
                ("lan".into(), lan_url.clone(), Some(p))
            } else if let Some(p) = wan_ping {
                ("wan".into(), wan_url.clone(), Some(p))
            } else {
                ("offline".into(), String::new(), None)
            }
        } else if let Some(p) = wan_ping {
            ("wan".into(), wan_url.clone(), Some(p))
        } else if let Some(p) = lan_ping {
            ("lan".into(), lan_url.clone(), Some(p))
        } else {
            ("offline".into(), String::new(), None)
        };

        let result = if let Some(info) = chosen {
            let mut guard = self.nodes.write().await;
            if let Some(n) = guard.iter_mut().find(|n| n.id == node_id) {
                if n.server_id.is_empty() {
                    n.server_id = info.server_id.clone();
                }
                n.active_channel = channel.clone();
                n.active_url = active_url.clone();
                Self::persist_sync(&self.path, &guard);
            }
            ProbeResult {
                node_id: node.id,
                channel,
                active_url,
                lan_ok,
                wan_ok,
                server_id: info.server_id,
                server_name: info.server_name,
                version: info.version,
                default_wan_chunk_mb: info.default_wan_chunk_mb,
                default_lan_chunk_mb: info.default_lan_chunk_mb,
                session_ttl_hours: info.session_ttl_hours,
                invalidate_on_restart: info.invalidate_on_restart,
                error: None,
            }
        } else {
            let mut guard = self.nodes.write().await;
            if let Some(n) = guard.iter_mut().find(|n| n.id == node_id) {
                n.active_channel = "offline".into();
                Self::persist_sync(&self.path, &guard);
            }
            ProbeResult {
                node_id: node.id,
                channel: "offline".into(),
                active_url: String::new(),
                lan_ok: false,
                wan_ok: false,
                server_id: node.server_id,
                server_name: node.name,
                version: String::new(),
                default_wan_chunk_mb: 8,
                default_lan_chunk_mb: 16,
                session_ttl_hours: 24,
                invalidate_on_restart: true,
                error: Some("无法连接局域网或公网地址（或 server_id 不匹配）".into()),
            }
        };

        Ok(result)
    }
}

pub fn normalize_url(raw: &str) -> String {
    let trimmed = raw.trim().trim_end_matches('/');
    if trimmed.is_empty() {
        return String::new();
    }
    if trimmed.starts_with("http://") || trimmed.starts_with("https://") {
        trimmed.to_string()
    } else {
        format!("http://{}", trimmed)
    }
}
