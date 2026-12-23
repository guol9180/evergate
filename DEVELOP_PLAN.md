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

### 受阻

#### T216: 实测热点优化与架构级收敛

- 目标：基于仓库现有基准和可量化指标优化请求热路径的分配、查询与重复逻辑，并重新审视包边界、依赖方向和超大模块；同步加固上下游渠道的协议兼容、输入校验与故障边界；收敛管理台与桌面托盘的关键交互（主题切换、托盘左右键分工与右键菜单），不改变既有功能，记录改造前后可复现数据
- 验收标准：
  - [x] 建立并记录请求体重写、key stats 入队、channel key summary 与 SQLite 提交基线，基准可重复运行
  - [x] 对选定的热路径减少分配或数据库往返，并用 `go test`、`go vet`、`git diff --check` 验证行为不变
  - [x] 删除重复实现或冗余开销，但不删除测试、历史兼容逻辑或公开功能
  - [x] 复核 `relay`、`admin`、`store`、`router/pool/retry` 的职责和依赖方向，给出保留、拆分、暂不抽离的架构结论
  - [x] 请求体快路径与 `encoding/json` 的语法拒绝边界等价；真实客户端语料、未知字段字节保留、四协议回归全部通过；上下游渠道不新增厂商硬编码或兼容降级
  - [x] 侧栏主题为单击直接循环切换（浅色 → 深色 → 跟随系统），不再弹出菜单，按钮可访问名称同时说明当前值与下一项
  - [ ] 托盘左键与键盘选择直接打开管理台，右键才弹出菜单；菜单固定为「打开管理台 / 打开数据目录 / 打开配置文件 / 重启 / 退出」，Windows 与 macOS 语义一致
  - [x] 报告实际改善倍数与未达到“全局 100 倍 / 总代码减半”的原因，不把局部基准冒充全局结论
- 边界：不修改四协议语义、数据库 schema、API 契约、安装发布行为或测试断言；不通过生成物、注释、测试或功能删除凑指标；不改写已有的用户内容
- 阻塞项：剩余热点复核与最终量化已完成，当前仅剩 macOS 托盘实机验证与发布 CI 的 cgo / race 证据；类型：外部验证；重启条件：发起 v0.19.0 发布并读取 CI / Release 结果；复查日期：2026-12-23
- 状态：blocked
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
  - 2026-12-23 计划 按架构评审建议进入端到端验证：在现有函数级基准之外补真实本地 HTTP 往返、SSE streaming 与 SQLite 并发持久化基线；先复现并量测再决定是否修改生产代码，不把微基准收益外推为全局性能
  - 2026-12-23 执行 新增真实 HTTP 端到端基准与 gzip、SSE 首帧测试；修正测试上游会复制请求体的偏差后，1MB Chat 端到端基准约 4.0–5.7ms/op、约 3.40MB/op、约 522–561 allocs，CPU profile 确认读取、一次顶层扫描与重写各有成本
  - 2026-12-23 执行 试做把新建 rewriter 时的字段扫描并入改写缓存命中：仍会多一次完整扫描且收益不稳定，已版本控制回滚；基准夹具改为不保留请求体，700 次以上稳定样本为约 3.78–3.87ms/op、3.40MB/op、522–531 allocs
  - 2026-12-23 验证 gzip 经真实 HTTP 入口在无上游调用下返回稳定 OpenAI 400 信封；流式首帧在真实 HTTP 边界先于上游 EOF 到达客户端；两项探针均通过
  - 2026-12-23 执行 key stats 100 键批写改为单条显式 SQL 批量 UPDATE 并执行行为回归；同条件 3 次约 3.50–4.49ms/op、206.8KB/op、1285 allocs，较原 GORM CASE 路径约 4.36–5.08ms/op、784.5KB/op、1748 allocs 减少约 74% 分配并稳定降低延迟
  - 2026-12-23 验证 `make gofmt-check`、`go vet ./...`、`go test -p 1 ./... -count=1`、`make build`、`git diff --check` 与 `node scripts/check-project-docs.mjs` 通过；本机 `go test -race` 因未启用 cgo 不可执行，race 门禁仍以 CI 的 ubuntu 运行器为准；T216 保持 in-progress，尚未达成全局 100 倍或代码减半
  - 2026-12-23 验证 新增 48 并发 HTTP 压力探针（含 SSE 与两把 key 同渠道），连续 5 轮全部请求成功、每个请求恰有一条持久日志；该探针用于本机竞态/超时压力检查，不替代 CI `-race`
  - 2026-12-23 计划 按用户确认的整机优化路线推进：T216 收敛运行时与关键交互；后续 UI 慢请求/长列表、四协议契约门禁、安装更新回滚分别建卡排队，保持同一时间只有一张在途卡
  - 2026-12-23 执行 主题切换去掉下拉菜单，改为单击循环 浅色 → 深色 → 跟随系统，并保留 localStorage 持久化与 .dark 同步；可访问名称改为「主题：当前值，点击切换为下一项」
  - 2026-12-23 执行 托盘事件分流：左键 / 键盘选择执行默认动作打开管理台，右键才弹菜单；右键菜单固定为 打开管理台 / 打开数据目录 / 打开配置文件 / 重启 / 退出，Windows 与 macOS 同步
  - 2026-12-23 验证 主题单击循环三态无菜单，UI 测试断言 localStorage 与可访问名称同步变化；Windows 托盘事件映射单测覆盖左键 / NIN_SELECT / NIN_KEYSELECT / 右键 / 未知事件，菜单五个动作分别回调
  - 2026-12-23 执行 移除主题下拉后壳层不再引入 DropdownMenu 原语，入口 chunk 由约 404.97KB（gzip 128.98KB）降到约 375.84KB（gzip 120.69KB）
  - 2026-12-23 验证 `go test -p 1 ./... -count=1`、`go vet ./...`、`make gofmt-check`、`npm --prefix web run lint`、`npm --prefix web run test`（47 文件 / 186 测试）、`npm --prefix web run build` 通过；macOS 托盘改动需 cgo，本机无法编译验证，留待 CI macOS job 或真机
  - 2026-12-23 执行 因同一会话只能持有一张在途卡，将 T216 转为 blocked：已完成的热路径、端到端基准、主题与托盘改动均已提交；剩余全局验收依赖本机不可用的 macOS cgo / race 环境，且尚未达到全局 100 倍与代码减半，不能标记完成
  - 2026-12-23 计划 用户要求先完成 T216 剩余高收益热点复核与最终量化结论，再进入发布；本轮只跑无生产端口依赖的基准/契约/构建门禁
  - 2026-12-23 验证 剩余热点复核完成：固定 `GOMAXPROCS=4` 每项 3 次中位数，1MB body rewrite 0.95ms/1.06MB/16 allocs、cached 27ns/0 allocs，1MB parse 0.74ms/387B/9 allocs，100-key batch 5.63ms/207KB/1285 allocs（较逐 key 6.05 倍、分配少 84.3%），SSE usage 1.13µs/104B/2 allocs，禁用 tracing 4.83ns/0 allocs，1MB 本地 HTTP E2E 9.48ms；详细口径、限制与停止优化理由见 [T216 复核报告](./docs/research/T216-hotspot-review.md)
  - 2026-12-23 验证 `go test ./internal/relay ./internal/affinity ./internal/telemetry ./internal/store ./internal/pool ./internal/router -count=1` 通过；四协议矩阵、超时、首帧后中断与 64 并发 smoke 再次通过；未发现能安全带来数量级端到端收益的剩余热点，不再为微基准增加协议复杂度

### 执行中

#### T220: 发布 v0.19.1

- 目标：把 T216 的实测优化、T217 的管理台体验与性能门禁、T218 的协议契约门禁、T219 的更新恢复闭环，以及按协议绑定官方请求体上限的修复作为 `v0.19.1` 正式版发布
- 验收标准：
  - [x] 按 0.x 规则使用 PATCH bump，CHANGELOG 与 OpenAPI 版本同步为 0.19.1
  - [x] Chat Completions / Responses 512MB、Anthropic 128MB、Gemini 100MB 请求体边界与超限错误测试通过
  - [x] 本地全量门禁通过：Go format / vet / tests / build-all、前端 lint / test / build / performance / layout、脚本测试、覆盖率和 actionlint
  - [x] 提交并推送 main，等待 CI 全绿，取得 race 证据
  - [ ] annotated tag `v0.19.1` 的 Release workflow 全绿，公开资产仅为 Windows/Linux 安装包和 `checksums.txt`；macOS 只通过 npm 分发
  - [ ] npm 五包版本与 `latest` 指向 0.19.1，资产 SHA-256 与 `checksums.txt` 一致
  - [ ] 把 Action URL、资产、npm 与 CI 证据回写任务卡并归档
- 边界：不引入付费签名、公证或 macOS runner；macOS 不发布系统安装产物，只保留 `@heguoliang/evergate-darwin-arm64` npm 产物；不停止、覆盖或探测本机生产实例的 `8787`；不绕过失败门禁移动 tag
- 阻塞项：无；类型：发布；重启条件：不适用；复查日期：2026-12-23
- 状态：in-progress
  - 2026-12-23 计划 发布 `v0.19.0`：完成 T216 最终量化、同步 CHANGELOG / OpenAPI / RISK，并执行发布前门禁
  - 2026-12-23 验证 T219 真实旧版升级演练通过：v0.18.6 → 当前构建 v0.19.0，随机端口 `49335`，exe SHA-256 变化且配置、数据库、单实例与卸载保留数据通过；生产 PID 15088 / 8787 未变
  - 2026-12-23 执行 版本按 0.x 规则定为 MINOR `v0.19.0`（不升 1.0.0：尚未完成全部三平台真实运行稳定性承诺）；CHANGELOG、OpenAPI 与 RISK 复查日期同步
  - 2026-12-23 验证 本地发布门禁通过：`go test -p 1 ./... -count=1`、`go vet ./...`、`make gofmt-check`、`make staticcheck`、`make govulncheck`（No vulnerabilities）、`make coverage-scheduler`（93.1%，门禁 90%）、`make coverage-relay`（86.1%，门禁 81%）、脚本测试 15 项、actionlint；前端 lint、format、45 unit + 50 文件/202 UI、10 列表规模、build、性能预算（入口 JS 118.0KB、总资源 1118.3KB）与真实 Chrome 布局审计通过；`make build`、`make build-all` 与 Windows GUI 校验通过
  - 2026-12-23 变更 用户要求在最终发布前把请求体上限按协议分别设为 OpenAI 512MB / Anthropic 128MB / Gemini 100MB；`v0.19.0` tag 已推送且四个 npm 平台包已发布，按不可移动 tag 规则改发 PATCH `v0.19.1` 收口
  - 2026-12-23 执行 请求体上限改为协议绑定：Chat Completions / Responses 512×1024²、Anthropic Messages / count_tokens 128×1024²、Gemini 100×1024²；恰等于上限可通过、超 1 字节返回 `413 request_too_large` 并报告对应上限，恢复跨协议上限测试
  - 2026-12-23 验证 `go test ./internal/relay -count=1`、`go test -p 1 ./... -count=1`、`make coverage-relay`（85.6%，门禁 81%）、`make staticcheck`、`make govulncheck`（No vulnerabilities）、`go vet ./internal/relay`、`make gofmt-check` 与 Windows/Linux/macOS 三平台当前源码构建通过
  - 2026-12-23 变更 `v0.19.1` 的 `macos-installer` 排队约 15 分钟后被 GitHub 取消，导致 `verify-release` 跳过；用户决定后续不再发布 macOS 系统产物、不再为该系统维护安装器，只保留对应的 npm 平台包
  - 2026-12-23 执行 Release 改为 Windows/Linux 系统资产白名单：删除 `macos-installer`，最终门禁只依赖 release 与 windows-installer；公开 Release 和更新 npm 包均拒绝 macOS 系统包，Darwin 二进制只进入 npm 平台包
  - 2026-12-23 验证 `node --test scripts/*.test.mjs`（16/16）、actionlint（ci.yml + release.yml）与 `node scripts/check-project-docs.mjs` 通过

### 待执行（自上而下即执行顺序）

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
