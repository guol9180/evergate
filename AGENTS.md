# 开发规范

## 通用规范（强制遵守）

1. **复用优先，不过度设计**：同一逻辑或结构出现第二份副本时，立即抽取为公共函数 / 公共样式 / 公共组件；前端表现层优先组件化；不牺牲可读性、可测性与可维护性，不为假想的未来需求预先抽象。
2. **文档同步**：DEVELOP_PLAN.md 逐任务更新（进度只追加、状态如实流转）；AGENTS.md 仅当开发规范变化时更新；README.md 仅当项目定位、结构、用法或环境变化时更新——新增功能默认只记录在 DEVELOP_PLAN.md，不逐条追加进 README，README 不是变更日志。文档与代码不同步视为任务未完成。
3. **计划执行分离**：动手前先在 DEVELOP_PLAN.md 建任务卡（目标、验收标准、边界）并经确认；执行中不得自行扩大任务范围，需求或范围变化先更新任务卡，再改代码。**不建人工复验卡**（`Txv`）：需要用户 / 真机 / 外部环境复验的事项写进对应任务卡的进度行并注明复查日期，代码已发布即关卡，不为复验单独建卡。
4. **诚实终态**：声明完成必须附实际产出文件与验证证据（执行了什么、结果如何）；未运行的测试或验证不得声称通过；受阻时如实标注 blocked 并写明原因与可否绕行。
5. **精准修改**：每一行改动都必须能追溯到当前任务；不顺手改进相邻代码、注释或格式，不重构与当前任务无关的代码，也不动没坏的东西，匹配现有风格；只清理本次改动造成的孤儿代码（本次改动导致失效的导入 / 变量 / 函数）；发现既有死代码提及而不删，除非任务明确要求。注释只写代码装不下的信息（业务约束、非显然决策、坑位规避），不写改动叙事、阶段引用、代码复述。
6. **协议层标准优先（强制）**：网关底座只以四个官方协议为标准——OpenAI Chat Completions、OpenAI Responses、Anthropic Messages、Gemini；上游渠道与下游入口都必须按官方 schema 实现，官方 schema 是唯一事实源。Chat 请求只使用 Chat Completions 原生渠道；Responses 先使用 Responses 原生渠道，只有无原生候选或上游明确不支持当前请求时才允许同请求回退 Chat Completions。**Anthropic Messages 与 Gemini 只做原生直连，不提供与其它协议的双向转换**；无对应原生渠道时返回稳定错误码，禁止 M/G→CC 或 CC→M/G。协议层必须具备前向兼容性：下游客户端或上游供应商新增字段 / 能力不得要求修改协议层代码——未知字段按官方扩展规则处理（无语义影响则跳过，改变语义则用稳定错误码显式拒绝），能力差异只通过显式协议绑定表达，禁止针对单一厂商做硬编码分支。
7. **一渠道一协议、预设能力如实（强制）**：供应商预设可按官方原生协议拆成多个协议 profile；每个渠道实例只绑定一个协议、一个协议根地址和一套对应模型，同一供应商需要多协议时创建多个渠道。预设声明必须以上游官方文档或实测确认的能力为依据，不得把「兼容」写成「原生」，声明前验证最小能力集并如实标注边界；未验证协议不得出现在预设的可创建 profile 中。下游与上游同协议时（C→C / R→R / M→M / G→G）默认原生透传；Responses→Chat 回退只对当前请求 / 当前候选生效，不得做渠道级永久降级，恢复后必须回到原生。

## 工作入口

- 会话开始读本文件与 [当前交接](./docs/ai/HANDOFF.md)，按任务查 [决策账本](./docs/ai/DECISIONS.md) 与 [模块数据地图](./docs/ai/MODULE_DATA_MAP.md)。
- 进度行只追加，阶段为 `计划|执行|验证|交付`；新证据不得改写旧进度。

## 目录约定（压缩版，完整版见 [docs/agents/目录约定.md](./docs/agents/目录约定.md)）

- `cmd/evergate/main.go` 唯一入口；`internal/` 每包一个职责（relay 转发、router/pool/retry/affinity 调度、store/admin/health/settings/usage 数据与管理、desktop/winres/browser 桌面、update/selfupdate/npmregistry 更新发布、metrics/telemetry 可观测、config/appdir/applog/server 基础设施）
- `web/` React 管理台（`web/dist` 随仓库提交，改前端后必须 `make build-web` 并提交）；`web/public/logo.svg` 品牌图标唯一视觉源；shadcn/ui 实现文件放 `web/src/components/ui/<kebab>.tsx`，页面只从 barrel `web/src/components/ui.tsx` 取原语，Radix 一律走统一包 `radix-ui`
- `scripts/` 构建发布脚本；`installer/` 桌面安装器；`npm/` 发布模板；`docs/agents/` 现行领域文档；`docs/archive/` 历史原文；`docs/research/`、`docs/design/`、`docs/adr/` 按需创建
- 业务数据一律存 DB，不进 YAML；配置与数据路径统一由 `internal/appdir` 解析；Go 文件小写、测试同包白盒；React 组件 PascalCase

## 代码风格（跨模块不变量；功能专属约束见 [协议与转发](./docs/agents/约束-协议与转发.md)、[管理台与运维](./docs/agents/约束-管理台与运维.md)）

- Go：提交前 `gofmt` 无 diff、`go vet` 通过；错误必须处理或显式 `//nolint` 注明理由
- 所有时间以 UTC 存储，仅展示层转本地时区；对外错误统一 OpenAI 格式 `{error:{message,type,code}}`，渠道耗尽返回 503；管理台 API 统一 JSON 信封，**任何接口不得回显上游 key 明文**
- 下游令牌治理（停用/过期/IP/模型/额度）在调用上游前由公共中间件强制；扣减额度只用实际 usage，不得猜测
- 用量只记请求数与 Token，不估算金额（费用统计功能已退役，套餐费用以供应商账单为准）；上游未返回 usage 的成功请求必须显式标记，不得用 0 冒充已知值

## 流程要求（分支 / 提交 / 测试 / 验证）

- **并发规则**：一个 AI 会话同一时间只持一张 in-progress 卡；修改 DEVELOP_PLAN.md 前先 `git pull --rebase`；决策落盘先于任何代码改动
- **分支**：从 `main` 切出 `feat/<简述>`、`fix/<简述>` 或 `codex/<简述>`；不在 `main` 上直接开发
- **开发顺序**：严格按 [DEVELOP_PLAN.md · 里程碑](./DEVELOP_PLAN.md#里程碑) 当前阶段顺序执行；依赖项先完成，每步可运行、可验证后再进入下一步
- **提交信息**：`feat:` / `fix:` / `test:` / `docs:` 前缀
- **提交前验证**：`make gofmt-check`、`make staticcheck`、`make govulncheck`、`go test -p 1 ./...`、`go vet ./...`、`make build` 通过；涉及前端时 `npm run lint`、`npm test`、`npm run build`、`make audit-web` 通过；CI（`ci.yml`）另跑 `go test -race`、调度覆盖率 ≥90%、relay 覆盖率 ≥81%、gitleaks、actionlint、macOS cgo 编译。覆盖率报告不得把语句覆盖率表述为分支覆盖率
- **新增依赖**：须有明确理由并在提交说明中记录；先对照禁止清单。本机 Go/Node 环境事实见 [docs/agents/开发环境.md](./docs/agents/开发环境.md)

## 版本与发布规则

- **单一事实源**：版本号以 git tag `vMAJOR.MINOR.PATCH[-pre.N]` 为准，必须打在 main 上；二进制注入、npm 包版本、CHANGELOG 标题全部由 tag 派生
- **bump 语义（0.x）**：修复 → PATCH；新增功能或破坏性变更 → MINOR；**1.0 之后**破坏性变更 → MAJOR。禁止把功能发布塞进 PATCH
- **发布通道**：默认直接发布正式版 `vMAJOR.MINOR.PATCH`；npm `latest` 与 GitHub Latest 随正式版移动，不再把 RC / beta 作为标准发布步骤
- **发布门禁**：tag 必须有精确对应的 `## vX.Y.Z` CHANGELOG 段且在 main 历史上；发版步骤与"真实旧→新升级一次"见 [docs/agents/发版检查清单.md](./docs/agents/发版检查清单.md)；GitHub Release 只能包含 `evergate_<version>_windows_x64.exe`、`evergate_<version>_linux_x64.tar.gz` 与 `checksums.txt`；macOS 只发布 `@heguoliang/evergate-darwin-arm64` npm 产物，不构建、不发布也不维护 macOS 系统安装器
- **开发构建**：`dev`、`-dirty`、`-N-g<sha>` 统一视为开发态，不参与更新比较

## 禁止事项

- **不引入**：Redis、消息队列、微服务拆分、K8s/Helm、ClickHouse、GraphQL、微前端、OAuth2/OIDC、多租户计费、语义缓存、向量库
- **许可证红线**：new-api（AGPL-3.0）任何代码/组件/样式不得复制，只看交互与功能清单；OmniRoute（灰色玩法）严禁参考、严禁引入其依赖。可复制源码范围仅限 gpt-load（MIT，保留版权声明）、bifrost（Apache-2.0，保留 NOTICE）、litellm 核心（MIT，不碰 enterprise/）
- **SSE 红线**：首个 chunk 已写给客户端后禁止重试；禁止整段缓冲上游响应（必须 flush 循环透传）
- **迁移红线**：数据库迁移只用 GORM AutoMigrate，禁止手写 SQL 迁移脚本；升级前自动备份见 `store.MigrateWithBackup`
- **稳定性红线**：每个 HTTP handler 必须有 recovery；上游 panic 不得拖垮进程

## 专题文档

- [目录与模块职责](./docs/agents/目录约定.md) · [协议与转发](./docs/agents/约束-协议与转发.md) · [管理台、可观测性与发布](./docs/agents/约束-管理台与运维.md)
- [运维配置](./docs/agents/运维配置.md) · [FAQ](./docs/agents/FAQ.md) · [HTTPS 与反向代理](./docs/agents/HTTPS与反向代理.md) · [回滚与备份](./docs/agents/回滚与备份.md)
- [发版检查清单](./docs/agents/发版检查清单.md) · [风险登记](./docs/agents/RISK.md) · [文档索引](./docs/agents/README.md)

（项目背景见 [README.md](./README.md)，勿在此重复）
