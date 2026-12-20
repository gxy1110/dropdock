// PM2 托管单文件可执行二进制配置（适用于 VPS 与 iStoreOS 裸机运行）
// 用法：
//   pm2 start ecosystem.config.js
//   pm2 stop dropdock
//   pm2 restart dropdock
//   pm2 logs dropdock
//   pm2 save
module.exports = {
  apps: [
    {
      name: "dropdock",
      script: "./dropdock",
      args: "-config ./config.yaml",
      interpreter: "none",
      exec_mode: "fork",
      instances: 1,
      autorestart: true,
      watch: false,
      max_restarts: 10,
      restart_delay: 3000,
      // 预留 15 秒优雅停机窗口，确保正在落盘的分片完成写入与 SQLite 提交
      kill_timeout: 15000,
      env: {
        TZ: "Asia/Shanghai",
      },
    },
  ],
};
