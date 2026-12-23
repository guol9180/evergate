# 开发计划与验收

> 本文件只保存活动任务、最近关闭卡和归档索引。已完成工作的正文与证据保存在 [归档目录](./docs/archive/README.md)；当前交接见 [HANDOFF.md](./docs/ai/HANDOFF.md)。

## 状态枚举

- `planned`：已建卡，未开始。
- `in-progress`：执行中。
- `blocked`：受阻，最新进度行写明原因或绕行。
- `done`：验收满足且有验证证据。
- `canceled`：取消，最新进度行写明原因。

## 里程碑

当前产品版本为 v0.18.6。P0–P19 的里程碑结论和逐任务证据保留在 [历史里程碑](./docs/archive/milestones.md)；它不再作为默认上下文。

进度行格式固定为 `YYYY-MM-DD 计划|执行|验证|交付 结果`；已有进度行不重写，新证据只追加。

## 任务清单

### 执行中

#### T216: 实测热点优化与架构级收敛

- 目标：基于仓库现有基准和可量化指标优化请求热路径的分配、查询与重复逻辑，并重新审视包边界、依赖方向和超大模块；同步加固上下游渠道的协议兼容、输入校验与故障边界，不改变既有功能，记录改造前后可复现数据
- 验收标准：
  - [ ] 建立并记录请求体重写、key stats 入队、channel key summary 与 SQLite 提交基线，基准可重复运行
  - [ ] 对选定的热路径减少分配或数据库往返，并用 `go test`、`go vet`、`git diff --check` 验证行为不变
  - [ ] 删除重复实现或冗余开销，但不删除测试、历史兼容逻辑或公开功能
  - [ ] 复核 `relay`、`admin`、`store`、`router/pool/retry` 的职责和依赖方向，给出保留、拆分、暂不抽离的架构结论
  - [ ] 请求体快路径与 `encoding/json` 的语法拒绝边界等价；真实客户端语料、未知字段字节保留、四协议回归全部通过；上下游渠道不新增厂商硬编码或兼容降级
  - [ ] 报告实际改善倍数与未达到“全局 100 倍 / 总代码减半”的原因，不把局部基准冒充全局结论
- 边界：不修改四协议语义、数据库 schema、API 契约、安装发布行为或测试断言；不通过生成物、注释、测试或功能删除凑指标；不改写已有的用户内容
- 阻塞项：无；类型：技术；重启条件：不适用；复查日期：—
- 状态：in-progress
- 进度：
  - 2026-12-22 计划 用户要求按速度与代码减半目标优化项目；先建立可复现基线，再逐项做不破坏功能的改造
  - 2026-12-22 执行 已测得 `BenchmarkBodyRewrite` 1MB cached 约 31.8ns/op、1MB first-attempt 约 2.04ms/op，`BenchmarkKeyStatsPersistence` async-enqueue 约 16.6ns/op，`BenchmarkChannelKeySummary` grouped 约 4.69ms/op，`BenchmarkInsertCommitSyncModes` normal 约 149µs/op
  - 2026-12-22 执行 将 `rewriteUpstreamBody` 改为仅扫描顶层字段并原位替换 model / stream_options；1MB legacy 约 4.34ms/op、4.74MB/op、55 allocs 降至约 1.60ms/op、1.06MB/op、16 allocs；cached 降至约 19.6ns/op、0 B/op；补未知字段字节保留测试；删除不再使用的 `replaceModel`
  - 2026-12-22 验证 `go test ./internal/relay -count=1` 通过
  - 2026-12-22 执行 评估单分配 copy 方案：分配降到 12 次但 8MB 延迟回退，已回退；保留 append 版本的当前实现
  - 2026-12-22 执行 架构盘点：`relay` 约 1.55 万行，融合协议处理、R→CC 桥接、SSE、usage、playground 与调度编排；`admin` 直接依赖 health/provider/router/pool/selfupdate/usage 等子系统；依赖方向总体单向，当前先收敛高内聚问题，不进行无测试保障的跨包大搬迁
  - 2026-12-22 计划 确认 P20 产品定位：EverGate 定位为本地运行时 LLM 网关，cc-switch 是配置控制面而非直接替代；后续优化优先保运行时可靠性、协议边界和本地数据控制，不把配置切换按钮作为核心竞争点
  - 2026-12-22 执行 `parseChatRequest` 改用共享顶层字段扫描，不再整包解码；1MB 请求由约 1.18ms/op、1.06MB/op、10 allocs 降至约 1.02–1.15ms/op、约 0.4KB/op、7 allocs；8MB 分配由约 8.4MB/op 降至约 0.4KB/op，但延迟仍受 `json.Valid` 扫描决定
  - 2026-12-22 执行 `stream_options` 合并也收敛为顶层字段扫描与补丁，统一请求体解析/替换路径；8MB legacy 最新约 9.57ms/op、8.40MB/op、16 allocs
  - 2026-12-22 执行 `parseChatRequest` 去掉额外 `json.Valid` 全量校验，改为共享单遍顶层字段扫描；8MB 约 7.3–8.6ms/op 降至约 6.67ms/op，分配约 0.4KB/op、7 allocs；`go test ./internal/relay -count=1` 通过
  - 2026-12-22 执行 加固严格 JSON 边界：自实现顶层扫描拒绝尾逗号、非法转义/数字、尾随内容，补充无效 JSON 回归；完整 relay 测试通过，8MB `BenchmarkParseChatRequest` 约 5.46ms/op、456B/op、9 allocs
  - 2026-12-22 执行 将 Gemini dispatch model/stream 注入和 Ktor ZAI thinking 注入收敛到严格顶层字段补丁器，禁止只为少量字段重编码大载荷；修复多字段插入解析边界并补回归
  - 2026-12-22 执行 为长普通 JSON 字符串增加标准库 fast path，避免小字段补丁拖慢大消息；8MB body rewrite 三次中位约 5.36ms/op，8MB parse 三次中位约 4.37ms/op；完整 `go test ./internal/relay` 通过
  - 2026-12-22 执行 为流式每 chunk 的 usage 解析增加 `"usage"` 快速跳过路径；普通内容 chunk 约 38ns/op、0 allocs，usage 帧约 1.15µs/op、104B/op；usage 相关协议回归通过
  - 2026-12-22 执行 为 relay 增加按渠道分组的启用 key 快照；热路径不再逐请求查 `channel_keys`，20 把 key 查询从约 328–365µs/op、30KB/897 allocs 降至约 31–43ns/op、0B/0 allocs；补快照失效与热路径零查询回归
  - 2026-12-22 执行 key stats 批写收敛为单条带 `CASE` 的批量 UPDATE（单 key 保留直接 UPDATE 快路径）；100 key flush 实测约 79–90ms/op 降到约 12.7–15.9ms/op，分配从约 8.2k 降至约 1.75k/op；补多 key 计数、最后错误和使用时间回归
  - 2026-12-22 执行 为 Relay 生命周期缓存 master key 派生的 AES-GCM 解密器；解密从约 1.15–1.30µs/op、1408B/6 allocs 降至约 217–282ns/op、80B/3 allocs，错误密钥语义保持不变
  - 2026-12-22 执行 无代理注册表时按连接超时分桶复用直连 Transport，并补同桶复用/异桶隔离测试；pool 调度把批量 key 状态判定收敛为一次状态机锁，补并发 acquire/report 回归
  - 2026-12-22 执行 别名快照改为锁内单飞加载，避免冷启动并发请求重复读别名/绑定；SSE 行读取增加有界预分配，保持 1MB 行上限与短帧语义
  - 2026-12-22 验证 `go test -p 1 ./... -count=1`、`go vet ./...`、`git diff --check` 与 `node scripts/check-project-docs.mjs` 通过；全局 100 倍/代码减半未达成，T216 保持 in-progress
  - 2026-12-22 计划 继续 T216：为会话亲和指纹、模型路由加权排序和原生 SSE event 读取建立基线，按实测选择下一项优化并补回归
  - 2026-12-22 执行 会话亲和指纹改为定长栈缓冲单次 SHA-256；Lookup 从约 265–346ns/op、216B/6 allocs 降至约 128–225ns/op、0B/0 allocs，Remember 降至约 142–197ns/op、0B/0 allocs；固定向量证明长度前缀编码逐字节不变
  - 2026-12-22 执行 原生 SSE 事件读取改为字节级去换行/前缀解析，保持 raw、CRLF、多行 data 与上限语义；短事件约 10–14µs/op、10 allocs，长事件约 10–15µs/op、9 allocs；补事件帧语义回归
  - 2026-12-22 执行 评估 router 具体类型排序方案：虽减少分配但延迟受噪声影响未稳定下降，已完整回滚，仅保留可复跑基线 `BenchmarkRoute`
  - 2026-12-23 执行 默认关闭 OTLP 时 telemetry `Start` 不再分配 span 句柄；禁用态 nil 句柄的 `SetAttr`/`End` 安全约定与启用态 OTLP 回归均通过，hot path 从约 54–56ns/op、176B/1 alloc 降至约 3–4ns/op、0B/0 allocs
  - 2026-12-23 执行 将 SSE `sseData` 的字节视图下沉到逐帧 consumer（Chat/Responses 桥接流不再临时 string 化 data 行）；补 `sseDataBytes`/字符串形式等价回归与 usage chunk 基准，旧路径约 995–1237ns/op、360B/4 allocs，新路径约 873–1164ns/op、104B/2 allocs；首 token timer 改造无可测差异已回滚
  - 2026-12-22 验证 `make gofmt-check`、`go test -p 1 ./... -count=1`、`go vet ./...`、`make build`、`git diff --check` 与 `node scripts/check-project-docs.mjs` 通过；构建生成的受控 `web/dist` 非本轮改动已还原，T216 仍未达全局指标

### 待执行（自上而下即执行顺序）

### 受阻

### 最近完成 / 已取消（新在上）

> 已关闭卡按批次整卡迁入 [归档目录](./docs/archive/README.md)。

## 归档索引

- [归档说明与已有批次](./docs/archive/README.md)
- [P9–P12 任务卡](./docs/archive/P9-P12.md) · [P13–P16](./docs/archive/P13-P16.md) · [P17–P19](./docs/archive/P17-P19.md) · [P3 人工复验](./docs/archive/P3-retrospectives.md)
- [P0–P19 历史里程碑原文](./docs/archive/milestones.md)
- [T48 原卡](./docs/archive/T48.md)（由 T215 取代）

## 复核入口

- 交接状态：[HANDOFF.md](./docs/ai/HANDOFF.md)
- 决策理由：[DECISIONS.md](./docs/ai/DECISIONS.md)
- 模块与数据：[MODULE_DATA_MAP.md](./docs/ai/MODULE_DATA_MAP.md)
- 工作约定：[AGENTS.md](./AGENTS.md)
