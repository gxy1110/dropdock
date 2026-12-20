# DropDock API 与并发分片断点续传协议（v1）

本文档定义 DropDock 服务端与 Web 端、Tauri 桌面端、Android 原生端之间统一的通信协议。

---

## 1. 通用约定

- **基础路径**：`/api`
- **编码与格式**：JSON 请求/响应使用 `application/json; charset=utf-8`；分片上传与文件下载使用二进制流 `application/octet-stream`。
- **统一错误响应**：
  ```json
  {
    "error": {
      "code": "CHUNK_HASH_MISMATCH",
      "message": "chunk sha256 mismatch"
    }
  }
  ```
- **鉴权方式**：
  - 管理员接口：`Authorization: Bearer <admin_jwt>`（下载接口也支持短时 `?token=<admin_jwt>` 供浏览器原生 `<a download>` 使用）。
  - 访客收集/分享接口：`Authorization: Bearer <link_jwt>`（无密码链接亦可通过 `/verify` 换取匿名短期受限 Token，统一校验链）。
- **路径规范**：
  - 所有目录/文件相对路径使用正斜杠 `/`（如 `Movies/2026/demo.mkv`），根目录为空字符串 `""`。
  - 禁止 `..`、空字符、以及访问内部保留目录 `.upload_tmp` 与 `.trash`。

---

## 2. 探活与多端点 LAN/WAN 识别

### `GET /api/ping`（免鉴权）
客户端启动或网络变更时并行探测节点的 `lan_url` 与 `wan_url`（建议超时 `1500ms`）。

响应 `200 OK`：
```json
{
  "server_id": "550e8400-e29b-41d4-a716-446655440000",
  "server_name": "Home iStoreOS",
  "version": "0.1.0",
  "protocol": 1
}
```
> 当 `lan_url` 返回的 `server_id` 与节点已绑定 `server_id` 严格一致时，客户端将 `activeBaseUrl` 切换至 `lan_url`，同一 `upload_id` 的剩余分片立即无感转入内网高速续传。

---

## 3. 并发分片断点续传协议

### 3.1 快速抽样指纹算法（跨会话秒续传）

为避免大文件在浏览器或手机端耗时计算全文件哈希，所有客户端统一使用以下抽样指纹：

- 若 `file_size <= 192 KiB`（`3 * 65536`）：取完整文件字节。
- 若 `file_size > 192 KiB`：依次读取 3 段 `65536` 字节：
  1. 头部：`[0, 65536)`
  2. 中部：`[floor((file_size - 65536) / 2), floor((file_size - 65536) / 2) + 65536)`
  3. 尾部：`[file_size - 65536, file_size)`
- 计算：`SHA256( utf8("{file_size}:{mtime_ms}:") || sample_bytes )`，输出小写 64 位十六进制字符串。

### 3.2 `POST /api/uploads/init`（或访客 `POST /api/public/collect/{code}/uploads/init`）

请求体：
```json
{
  "root_id": "sata1",
  "target_dir": "Movies/2026",
  "filename": "trip.mkv",
  "file_size": 10737418240,
  "fingerprint": "a3f1...9c02",
  "conflict_policy": "rename",
  "preferred_chunk_size": 8388608
}
```

- `conflict_policy`：`rename`（默认，自动生成 `name (1).ext`）| `overwrite` | `skip`。
- `preferred_chunk_size`：客户端根据当前 LAN/WAN 环境建议的分片字节数（服务端会钳制在 `[1MB, max_chunk_size]` 内）。
- **指纹匹配规则**：若存在相同 `(root_id, target_dir, filename, file_size, fingerprint, status='active')` 且未过期的会话（访客收集链接还会校验同一 `source_link_id`），直接复用原会话并返回已上传分片索引，实现毫秒续传。
- **空文件（`file_size == 0`）**：`total_chunks = 0`，客户端直接调用 `/complete` 即可落盘。

响应 `200 OK`（复用）或 `201 Created`（新建）：
```json
{
  "upload_id": "up_01j...",
  "resumed": true,
  "chunk_size": 8388608,
  "total_chunks": 1280,
  "uploaded_chunks": [0, 1, 2, 3, 5],
  "uploaded_bytes": 41943040,
  "expires_at": "2026-12-27T14:00:00Z"
}
```

### 3.3 `GET /api/uploads/{id}/status`
用于断网重连、切网或重启后拉取最新分片位图。响应格式同上。

### 3.4 `PUT /api/uploads/{id}/chunks/{index}`
并发上传第 `index` 片（`0 <= index < total_chunks`）。

- 请求头：
  - `Content-Type: application/octet-stream`
  - `Content-Length: <chunk_bytes>`
  - `X-Chunk-SHA256: <lowercase_hex_sha256>`（必填，64 位小写十六进制）
- 服务端行为：
  1. 校验 `index` 合法与预期字节长度（最后一片可小于 `chunk_size`）。
  2. 以恒定 64KB 缓冲边流式计算 SHA-256 边按 `offset = index * chunk_size` 调用 `WriteAt` 写入 `<root>/.upload_tmp/<id>.part`。
  3. 比对实算 SHA-256 与 `X-Chunk-SHA256`：不一致返回 `400 CHUNK_HASH_MISMATCH` 且不记录完成状态；一致则幂等写入 SQLite `upload_chunks` 并刷新会话 `updated_at`。
- 响应 `200 OK`：
  ```json
  {
    "index": 4,
    "size": 8388608,
    "verified": true
  }
  ```

### 3.5 `POST /api/uploads/{id}/complete`
所有分片上传完毕后调用：
1. 服务端校验 `COUNT(upload_chunks) == total_chunks`，若有缺失返回 `409 INCOMPLETE_UPLOAD` 并附带 `missing_chunks`。
2. 对 `.part` 执行 `fsync`，自动创建 `target_dir` 对应子目录（支持整文件夹递归上传）。
3. 按 `conflict_policy` 解析最终文件名，执行同文件系统原子 `os.Rename` 移入目标路径。
4. 标记会话为 `completed`。

响应 `200 OK`：
```json
{
  "upload_id": "up_01j...",
  "root_id": "sata1",
  "final_path": "Movies/2026/trip.mkv",
  "filename": "trip.mkv",
  "size": 10737418240,
  "skipped": false
}
```

### 3.6 `DELETE /api/uploads/{id}`
取消未完成上传，标记为 `canceled` 并立即删除 `.part` 释放磁盘空间。

---

## 4. 文件管理、回收站与临时链接接口

### 4.1 文件管理
- `GET /api/roots`：返回根目录列表（`id`, `name`, `total_bytes`, `free_bytes`）。
- `GET /api/files?root=<id>&path=<rel>&q=<query>&sort=<name|size|mtime>&order=<asc|desc>`：列目录。
- `POST /api/files/mkdir`：`{ root_id, path }`。
- `POST /api/files/rename`：`{ root_id, path, new_name }`。
- `POST /api/files/move`：`{ root_id, paths: [...], target_dir }`（支持同根批量移动）。
- `DELETE /api/files`：`{ root_id, paths: [...], permanent?: boolean }`（默认遵循全局回收站开关，移入 `.trash`）。
- `GET /api/files/download?root=<id>&path=<rel>`：标准 `Accept-Ranges: bytes` 断点下载。
- `POST /api/files/download-zip`：`{ root_id, paths: [...] }`，流式无压缩（`Store`）输出 ZIP，零临时文件。

### 4.2 回收站
- `GET /api/trash`：列出所有未过期回收站条目。
- `POST /api/trash/restore`：`{ ids: [...] }`（原位置重名时自动重命名还原）。
- `DELETE /api/trash`：`{ ids?: [...], all?: boolean }`（彻底抹除磁盘文件）。

### 4.3 临时收集/分享链接
- `GET /api/links` / `POST /api/links` / `DELETE /api/links/{id}`：
  - 创建体：`{ type: "collect"|"share", root_id, rel_path, password?, allow_list?: bool, max_file_size?: int64, max_total_size?: int64, max_downloads?: int, expires_in_hours?: int }`。
- 访客访问：
  - `GET /api/public/links/{code}`：返回公开元信息（类型、标题/目录名、是否需要提取码、是否过期、收集链接是否允许查看列表与容量上限）。
  - `POST /api/public/links/{code}/verify`：`{ password?: "..." }`，校验通过返回短期受限 `token`。
  - 收集上传：`POST /api/public/collect/{code}/uploads/init`、`PUT /api/public/collect/{code}/uploads/{id}/chunks/{index}`、`POST /api/public/collect/{code}/uploads/{id}/complete`、`DELETE /api/public/collect/{code}/uploads/{id}`；若 `allow_list == true`，额外开放 `GET /api/public/collect/{code}/files`。
  - 分享下载：`GET /api/public/share/{code}/files?path=`、`GET /api/public/share/{code}/download?path=`、`POST /api/public/share/{code}/download-zip`。
