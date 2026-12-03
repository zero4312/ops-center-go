# ops-center-go

运维中台 Go 重构版：Go 后端 + Vue 3 前端，单进程提供 API 与静态页面。

## 技术栈

- 后端：Go 1.18、`net/http`、`database/sql`、MySQL、robfig/cron v3
- 前端：Vue 3、TypeScript、Vite、Ant Design Vue、Pinia、vue-router
- 云厂商：阿里云（RPC 签名）、火山引擎（SigV4 签名），统一 5 次/秒调用限流

## 本地运行

1. 准备 MySQL 数据库 `ops_center`，并复制 `.env.example` 为 `.env`（或参考原项目 `.env` 配置连接串、JWT 密钥与管理员账号）。
2. 将 Fernet 密钥放到 `data/secret.key`（权限 600），用于解密云账号 SK。
3. 构建前端：

   ```bash
   cd web && npm install && npm run build
   ```

4. 启动服务：

   ```bash
   go run ./cmd/server
   # 或
   go build -o bin/ops-center ./cmd/server && ./bin/ops-center
   ```

服务默认监听 `0.0.0.0:8000`，健康检查：`GET /api/health`。

## 目录

- `cmd/server`：服务入口
- `internal/server`：API、数据模型、认证、调度、云适配与执行引擎
- `web`：Vue 3 前端源码
- `data`：Fernet 密钥（已忽略，需本地放置）
