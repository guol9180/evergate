# 开发计划与验收

> 本文件只保存活动任务、最近关闭卡和归档索引。已完成工作的正文与证据保存在 [归档目录](./docs/archive/README.md)；当前交接见 [HANDOFF.md](./docs/ai/HANDOFF.md)。

## 状态枚举

- `planned`：已建卡，未开始。
- `in-progress`：执行中。
- `blocked`：受阻，最新进度行写明原因或绕行。
- `done`：验收满足且有验证证据。
- `canceled`：取消，最新进度行写明原因。

## 里程碑

当前产品版本为 v0.19.2。P0–P19 的里程碑结论和逐任务证据保留在 [历史里程碑](./docs/archive/milestones.md)；它不再作为默认上下文。

进度行格式固定为 `YYYY-MM-DD 计划|执行|验证|交付 结果`；已有进度行不重写，新证据只追加。

## 任务清单

### 执行中

#### T222: 发布 v0.19.2

- 目标：把 T221 的 CommandCode 会话头修复与 Responses 兼容性核对作为 PATCH 正式版发布
- 验收标准：
  - [ ] 按 0.x 修复规则使用 PATCH bump，CHANGELOG 与 OpenAPI 版本同步为 0.19.2
  - [ ] main CI 全绿，annotated tag `v0.19.2` 指向 main，Release workflow 全绿且不等待 macOS runner
  - [ ] GitHub Release 只含 Windows/Linux 安装资产与 `checksums.txt`，下载重算 SHA-256 一致
  - [ ] npm 五包版本与 `latest` 均为 0.19.2，更新包不包含 macOS 系统产物
  - [ ] Action、资产、npm 与兼容性证据回写任务卡并归档
- 边界：不移动既有 tag；不访问生产实例、生产数据或 `8787`；不读取真实 CommandCode key 做在线调用；不发布 macOS 系统包
- 阻塞项：无；类型：发布；重启条件：不适用；复查日期：2026-12-24
- 状态：in-progress
- 进度：
  - 2026-12-24 计划 用户确认直接发布；按 PATCH 规则收口 T221，先同步版本与发布说明，再执行完整门禁和 tag 发布
  - 2026-12-24 执行 版本定为 PATCH `v0.19.2`；CHANGELOG 新增精确 `## v0.19.2` 段，OpenAPI 同步 0.19.2，RISK 复查日期更新为 2026-12-24
  - 2026-12-24 验证 发布前门禁通过：脚本测试 16/16、actionlint、release-gate `v0.19.2`、`make gofmt-check`、`go vet ./...`、调度语句覆盖率 93.1%、relay 语句覆盖率 85.6%、`make build`、`make build-all`；完整 Go 测试、前端 lint/45 unit/202 UI、format、build 与 `make audit-web` 已在同一代码的 T221 通过

### 待执行（自上而下即执行顺序）

### 最近完成 / 已取消（新在上）

> 已关闭卡按批次整卡迁入 [归档目录](./docs/archive/README.md)。

## 归档索引

- [归档说明与已有批次](./docs/archive/README.md)
- [P9–P12 任务卡](./docs/archive/P9-P12.md) · [P13–P16](./docs/archive/P13-P16.md) · [P17–P19](./docs/archive/P17-P19.md) · [P3 人工复验](./docs/archive/P3-retrospectives.md)
- [P0–P19 历史里程碑原文](./docs/archive/milestones.md)
- [T48 原卡](./docs/archive/T48.md)（由 T215 取代）
- [T216 关闭卡](./docs/archive/T216.md) · [T220 发布关闭卡](./docs/archive/T220.md)
- [T221 CommandCode 会话头与 Responses 兼容关闭卡](./docs/archive/T221.md)

## 复核入口

- 交接状态：[HANDOFF.md](./docs/ai/HANDOFF.md)
- 决策理由：[DECISIONS.md](./docs/ai/DECISIONS.md)
- 模块与数据：[MODULE_DATA_MAP.md](./docs/ai/MODULE_DATA_MAP.md)
- 工作约定：[AGENTS.md](./AGENTS.md)
