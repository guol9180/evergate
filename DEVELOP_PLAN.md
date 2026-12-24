# 开发计划与验收

> 本文件只保存活动任务、最近关闭卡和归档索引。已完成工作的正文与证据保存在 [归档目录](./docs/archive/README.md)；当前交接见 [HANDOFF.md](./docs/ai/HANDOFF.md)。

## 状态枚举

- `planned`：已建卡，未开始。
- `in-progress`：执行中。
- `blocked`：受阻，最新进度行写明原因或绕行。
- `done`：验收满足且有验证证据。
- `canceled`：取消，最新进度行写明原因。

## 里程碑

当前产品版本为 v0.19.1。P0–P19 的里程碑结论和逐任务证据保留在 [历史里程碑](./docs/archive/milestones.md)；它不再作为默认上下文。

进度行格式固定为 `YYYY-MM-DD 计划|执行|验证|交付 结果`；已有进度行不重写，新证据只追加。

## 任务清单

### 执行中

#### T221: CommandCode 会话头与 Responses 兼容收口

- 目标：修复 CommandCode Provider API 因缺少 `CommandCode-Session-Id` 拒绝请求的问题，并按官方当前文档核对、验证 OpenAI Responses 原生与回退边界
- 验收标准：
  - [x] CommandCode 预设的 Chat Completions / Responses / Anthropic Messages 推理请求均携带 `CommandCode-Session-Id`；优先复用官方接受的会话头，缺失时生成请求内稳定回退值，值只含可打印 ASCII 且不超过 256 字节
  - [x] 同一下游请求在换 key、换渠道或 Responses→Chat 同请求回退时复用同一会话值；非 CommandCode 渠道不收到该头，原始会话值不写入日志
  - [x] Responses 兼容边界与官方文档一致：OpenAI/开放模型原生支持，Claude 模型只走 Messages；无状态请求遇 `unsupported_input_item` 才回退 Chat，有状态请求保留上游错误；远程 MCP 工具由上游显式拒绝；客户端显式 `x-cmd-zdr: 1` 原样转发
  - [ ] 契约测试覆盖三种协议、会话头来源优先级、回退稳定性和非 CommandCode 隔离；本地与 CI 门禁通过，文档同步
- 边界：不访问本机生产实例、生产数据或 `8787`；不读取真实 CommandCode key 做在线请求；不新增 M/G 协议转换；不改变现有渠道级永久降级规则
- 阻塞项：无；类型：修复；重启条件：不适用；复查日期：2026-12-23
- 状态：in-progress
- 进度：
  - 2026-12-23 计划 复用现有 OpenCode 会话头基础设施，以共享会话解析器避免复制第二套逻辑；先补失败测试，再改生产代码
  - 2026-12-23 执行 将 `opencode.go` 收敛为公共 `provider_session.go`：OpenCode 与 Command Code 共用请求内稳定会话解析；Command Code 按官方顺序读取 `CommandCode-Session-Id` / Claude Code / Codex / `session_id` / x-session-affinity / DeepSeek Harness / Goose / OpenCode 会话头，缺失时生成 `evergate-<32hex>`，只允许可打印 ASCII 且 ≤256B
  - 2026-12-23 验证 Command Code 契约测试覆盖三个协议 profile、官方会话头优先级、256B 边界、非 ASCII/超长替换、跨渠道与 Responses→Chat 回退稳定、非 Command Code 隔离及会话值不进入请求日志；`go test ./internal/relay -run TestCommandCode -count=1` 通过
  - 2026-12-23 验证 官方 Responses 边界：OpenAI 与开放模型走原生 `/responses`，Claude 模型必须走 `/messages`；远程 `mcp` 工具上游拒绝，`x-cmd-zdr: 1` 时只允许客户端执行的 function/custom/local_shell；仓库现有测试继续保证无状态 `unsupported_input_item` 才同请求回退 Chat，有状态请求不回退
  - 2026-12-23 验证 `npm --prefix web run lint`、45 unit + 50 文件/202 UI、`format:check`、`build`、`make audit-web`（0 vulnerabilities）、`go test -p 1 ./... -count=1`、`go vet ./...`、`make gofmt-check`、`make staticcheck`、`make govulncheck`（No vulnerabilities）、调度语句覆盖率 93.1%、relay 语句覆盖率 85.7%、`make build` 通过
  - 2026-12-23 执行 Responses 请求仅在客户端显式发送 `x-cmd-zdr: 1` 时原样转发，默认不注入；新增真实 relay 契约测试验证开启与默认关闭两种状态
  - 2026-12-23 验证 最终顺序门禁通过：`make gofmt-check`、`go vet ./...`、`go test -p 1 ./... -count=1`、`make staticcheck`、`make govulncheck`（No vulnerabilities）、`make build`

### 待执行（自上而下即执行顺序）

### 最近完成 / 已取消（新在上）

> 已关闭卡按批次整卡迁入 [归档目录](./docs/archive/README.md)。

## 归档索引

- [归档说明与已有批次](./docs/archive/README.md)
- [P9–P12 任务卡](./docs/archive/P9-P12.md) · [P13–P16](./docs/archive/P13-P16.md) · [P17–P19](./docs/archive/P17-P19.md) · [P3 人工复验](./docs/archive/P3-retrospectives.md)
- [P0–P19 历史里程碑原文](./docs/archive/milestones.md)
- [T48 原卡](./docs/archive/T48.md)（由 T215 取代）
- [T216 关闭卡](./docs/archive/T216.md) · [T220 发布关闭卡](./docs/archive/T220.md)

## 复核入口

- 交接状态：[HANDOFF.md](./docs/ai/HANDOFF.md)
- 决策理由：[DECISIONS.md](./docs/ai/DECISIONS.md)
- 模块与数据：[MODULE_DATA_MAP.md](./docs/ai/MODULE_DATA_MAP.md)
- 工作约定：[AGENTS.md](./AGENTS.md)
