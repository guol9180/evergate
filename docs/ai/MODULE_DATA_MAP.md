# Module and Data Map

## 基线

- 最后核对：2026-12-22（文档重整 T214）
- 更新触发：模块边界、数据写入源、接口契约或跨模块流变化时。

## 模块

| 模块 | 职责 | 依赖 |
|---|---|---|
| `cmd/evergate` | 进程入口：配置、迁移、HTTP、优雅退出 | 全部 `internal/` |
| `internal/server` | Gin 路由、鉴权/recovery/日志中间件 | `relay`、`admin`、`store`、`config` |
| `internal/relay` | 四协议请求路由、透传与受控 R→CC 回退、SSE、usage 归一化、重试/affinity 组合 | `provider`、`router`、`pool`、`affinity`、`retry`、`usage` |
| `internal/admin` | 管理台 API、渠道/令牌/设置 CRUD、请求日志与 Playground 入口 | `store`、`settings`、`health`、`provider` |
| `internal/store` | GORM 模型、AutoMigrate、数据访问与升级备份 | `appdir`、`config` |
| `internal/provider` | 原生模型目录与上游协议公共 HTTP 能力 | 渠道协议 profile，不绑定具体供应商 |
| `web` | React 管理台与嵌入的 `web/dist` | 后端管理 API |

## 数据源

| 数据 | 权威写入源 | 读取方 |
|---|---|---|
| `evergate.yml` 引导配置 | 安装器/用户，`internal/appdir` 发现 | `config`、进程入口 |
| SQLite `evergate.db` | `internal/store`（GORM AutoMigrate） | `admin`、`relay`、`settings`、`health`、`usage` |
| 运行时设置 | `internal/settings`（SQLite `runtime_settings`） | 管理台与 relay 快照 |
| 请求日志与 usage 日聚合 | `internal/relay` 记录、`internal/usage` 重建 | `internal/admin` 查询 API |
| 管理台构建产物 | `npm --prefix web run build` → `web/dist` | Go `embed` |
| 发布/tag 版本 | git tag → 构建注入、npm 包、CHANGELOG 校验 | `scripts/release-gate.mjs` |

## 跨模块流

- 下游协议请求 → `server` 路由/治理 → `relay` 选协议候选 → `router/pool/retry/affinity` → 原生上游；Responses 没有原生候选或上游明确拒绝时才同请求回退 Chat。
- 上游响应 → `relay` 流式 flush → `usage` 按实际 usage 归一化/扣减 → `store` 写请求日志与聚合。
- 管理台 mutation → `admin` 校验与写入 → `settings`/`store` 热更新与查询缓存失效 → 前端 TanStack Query。
- 发布：tag + CHANGELOG → `scripts/release-gate.mjs` → release workflow → npm/GitHub 资产与校验。

## 问题

| ID | 级别 | 状态 | 说明 |
|---|---|---|---|
| D-0011 | 发布边界 | ACTIVE | macOS 只保留 npm 平台包；GitHub Release 与 updates npm 包不包含 macOS 系统产物 |
