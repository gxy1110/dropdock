# DropDock

独立自托管的大文件断点续传与轻量文件管理工具，面向 **VPS** 与 **iStoreOS（软路由/NAS）**，同时适配 **局域网（LAN）** 与 **互联网（WAN）** 环境，提供 **Web 端 + 桌面端（Tauri 2）+ Android 原生端（Kotlin / Jetpack Compose）**。

## 核心特性

- **同盘偏移直写零拷贝落盘**：分片直接按字节偏移写入目标所在根目录的 `.upload_tmp/<id>.part`，全部传完后原子 `rename` 移入目标路径——**不占双倍空间、不写爆 iStoreOS 系统盘、50GB 大文件秒合并**。
- **并发分片 + 逐片 SHA-256 强校验**：支持弱网自动重试与多线程并发提速（高延迟 VPS 提速显著）；每片实时 SHA-256 校验，浏览器在非 HTTPS 局域网自动切换 WASM SHA-256，零二次通盘读盘。
- **跨会话秒续传**：浏览器关闭/切后台被杀后重新选同文件，50ms 抽样指纹精准续传；桌面端与 Android 端持久化本地文件引用，重启自动无感续传。
- **基础文件管理与安全兜底**：目录浏览、建目录、重命名、移动、同盘 `.trash` 回收站（可配保留天数与开关）、单文件 HTTP Range 断点下载、文件夹流式 ZIP 下载（零临时文件）。
- **单管理员 + 临时收集/分享链接**：根目录白名单锁定在服务端 `config.yaml` / 环境变量防越权；支持生成限目录、限密码、限过期时间与容量的**盲盒收集链接**（访客同样走断点续传）和**分享下载链接**。
- **多节点与 LAN/WAN 无缝切网**：客户端支持管理多个服务端（如家里 iStoreOS + 公网 VPS），同节点支持局域网/公网双地址自动探测与传输中途无缝切换。

## 仓库结构

```text
.
├── server/                 # Go 服务端（单二进制内嵌 Web + 纯 Go SQLite）
├── web/                    # React + TypeScript + Vite + Tailwind（Web & 桌面端共享 UI）
├── desktop/                # [Phase 2] Tauri 2 桌面端（Rust 原生流式上传 + 托盘保活 + 多节点 LAN/WAN 切网）
├── android/                # [Phase 3] Android 原生客户端（Kotlin + DesignKit + 前台保活）
├── deploy/
│   ├── Dockerfile          # 多架构 (amd64/arm64) 容器构建
│   ├── docker-compose.yml  # Docker Compose 部署配置
│   ├── ecosystem.config.js # PM2 二进制托管与优雅停机配置
│   └── config.example.yaml # 服务端配置示例
├── docs/
│   ├── protocol.md         # 完整 API 与并发分片断点续传协议
│   └── designkit-notes.md  # Android DesignKit 设计与技能优化追踪
└── .github/workflows/      # 全平台 CI 自动构建
```

## 快速部署（Phase 1：服务端 + Web 端）

### 方式一：Docker Compose

```bash
cd deploy
# 编辑 docker-compose.yml 挂载你的宿主机目录并设置 DROPDOCK_ROOTS
docker compose up -d
docker compose logs -f dropdock # 首次启动若未指定密码，将在此打印随机初始密码
```

### 方式二：单文件二进制 + PM2

```bash
# 1. 构建前端并内嵌到 Go 服务端
cd web && pnpm install && pnpm build
# 将 web/dist 拷贝至 server/internal/webembed/dist

# 2. 编译对应平台静态二进制（无需 CGO）
cd ../server
go mod tidy
# Linux x86_64 (VPS / x86 iStoreOS)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o ../deploy/dropdock ./cmd/dropdock
# Linux ARM64 (ARM iStoreOS / NanoPi / RK3588)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o ../deploy/dropdock-arm64 ./cmd/dropdock

# 3. 使用 PM2 启动与管理
cd ../deploy
cp config.example.yaml config.yaml
# 修改 config.yaml 中的 roots 白名单目录
pm2 start ecosystem.config.js
pm2 save
```

常用 PM2 管理命令：

```bash
pm2 status
pm2 logs dropdock
pm2 stop dropdock
pm2 restart dropdock
```

## 本地开发

```bash
# 前端开发服务器（默认代理 /api 至 http://127.0.0.1:8080）
cd web
pnpm install
pnpm dev

# 服务端开发运行（需安装 Go 1.23+）
cd server
go mod tidy
go run ./cmd/dropdock -config ../deploy/config.example.yaml
```

## 文档

- [分片断点续传与 API 协议文档](docs/protocol.md)
- [Android DesignKit 设计与优化建议追踪](docs/designkit-notes.md)
