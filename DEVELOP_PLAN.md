# 开发计划与验收

> 已完成的历史需求原文见 [归档任务书](./docs/archive/historical-AI网关项目-开发任务书.md)，仅用于追溯。本文件只管任务、状态与验收，当前定位与技术选型见 [README.md](./README.md)，改码规则见 [AGENTS.md](./AGENTS.md)。

## 状态枚举

| 状态 | 含义 |
|---|---|
| planned | 已建卡确认，未动手 |
| in-progress | 执行中 |
| done | 验收标准全部满足且有验证证据 |
| blocked | 受阻；最新进度行注明原因与可否绕行 |
| canceled | 放弃；最新进度行注明原因 |
| deferred | 延后；最新进度行注明重启条件 |

## 卡面约定

- **WHEN/THEN 场景写法**（接口 / 交互类任务可选）：
  - WHEN <操作或输入>
  - THEN <可观察的预期结果>
  - 例：WHEN 查询 32 天范围 THEN 返回 400 并提示超出
- **done 卡不删**：完成的任务保留在归档中——进度即项目史；**归档规则**：主文件只保留非 done 卡，done 卡按阶段原样迁入 `docs/archive/`，"只追加"在归档内继续生效
- **非 done 卡必填治理四字段**：`阻塞项 | 类型(外部|待复验|技术) | 重启条件 | 复查日期`；代码已发布仅差人工复验的 blocked 卡应转 done 并拆出 `verify` 卡，而不是长期挂 blocked
- **并发与流程规则**：见 [AGENTS.md · 流程要求](./AGENTS.md)

## 里程碑

| 里程碑 | 内容 | 完成判据 |
|---|---|---|
| P0（功能完成，1 项性能待实测） | T0–T7 功能项全部 done | 「验收清单」1–10 全部通过；体积、内存、冷启动、三平台编译与优雅停机已有实测证据；`首 token 额外延迟 <5ms` 尚待真实上游环境实测，因此 P0 不宣称全部非功能项完成 |
| P1（已完成） | T10 Codex 接入；T11 启动打开管理台；T12 管理 UI 与更新检查；T18 Responses 原生上游透传与渠道协议能力；T19 系统设置；T20 健康探测；T21 令牌治理强制；T22 用量成本报表；T23 会话亲和；T24 请求级配置覆盖；T25 Playground；T26 Prometheus + OTel；T29 npm 平台包发布流水线；T30 一键自动更新；T32 全页面排版审计；T33 用量图表组件化 | T10–T12、T18–T26、T29–T30、T32–T33 全部按任务卡验收通过；T13 canceled 并已由 T37 吸收 |
| P1+（已完成增量） | T35a 自更新下载链 npmmirror 优先（done）；T35b 版本检查改用 npm dist-tags 优先（done） | 两张卡均已验收，随 v0.1.27 发布 |
| P2（已完成） | T28 渠道预设供应商模板（done）；T36 按预算自动模型降级（done）；T37 Anthropic 原生协议打通（吸收 T13，done）；T38 Gemini 原生协议打通（done）；插件钩子（暂定，有需要再建卡） | 已建卡项按任务卡验收；多用户与语义缓存已移除出计划（2026-11-16 用户决策）；T36 → T37 → T38 已全部交付 |
| P3（已完成，3 卡待复验/延后） | 已交付：T42 渠道探测协议化、T43 渠道模型目录发现与令牌模型选择器、T40 Windows 安装器、T44 Windows 无控制台启动与系统托盘、T41 Playground 四协议调试、T39 全弹性布局与间距系统重构、T46 版本发布门禁与预发布通道、T47 发布 v0.2.0、T51 发布 v0.3.0 Windows/Linux、T53 发布 v0.3.1 Windows/Linux、T54 更新网络容错、T55 npm 镜像更新资产包、T56 发布 v0.4.0 Windows/Linux、T57 JetBrains AI Assistant 流式等待/日志刷新/OpenCode 预设与 v0.5.0 发布、T58 OpenCode Go 会话头/模型目录/日志刷新稳定性与 v0.5.1 发布、T60 JetBrains 空增量保活修复与 v0.5.2 发布、T62 JetBrains + ZAI reasoning 流兼容修复与 v0.5.3 发布、T63–T68 质量审查修复批次、T70–T72 成本统计修复与 v0.5.4/v0.5.5；实现完成待人工复验：T49 Windows 托盘 DPI 截图矩阵、T52 托盘 Logo 多 DPI 截图矩阵；延后：T48 macOS 安装器（需 Apple Developer Program） | 按任务卡验收；macOS 安装器需 Developer ID/notarization，后续通过 `ENABLE_MACOS_INSTALLER=true` 启用；Windows 固定路径安装、镜像保留数据、自启动、单实例、日志定位、Linux 归档、npm 五包与托盘 Logo 资源均已验证 |
| P4（已完成） | 三视角审视改进批次：T73 流程治理与文档体系、T74 CI 门禁补齐、T75 后端补齐、T76 前端设计系统、T77 前端页面体验、T78 README 与用户文档、T79 i18n | 排除有支出项（Windows 代码签名、Apple 签名公证）；各卡按验收标准通过并整卡归档至 [P4](./docs/archive/P4.md)；`go test -race ./...`、`npm test`、`npm run build`、`make build` 证据已入卡 |
| P5（已完成） | 内置浏览器体验审查修复与预设/价格/目录/首启：T96 单实例互斥按数据目录隔离、T88 全局布局与导航修复、T89 表单反馈与信息表达修复、T90 i18n 字典补全、T91 渠道预设/自定义分离与四协议、T92 预设模型价格、T98 全局控件尺寸与对齐统一、T93 下游模型目录接口、T94 首启管理员设置向导、T97 全页面 UI/UX 逐项验收、T99 统一反馈体系与三方原语替换、T100 登录空表单校验与提示文案、T101 概览事实条与侧栏底栏重排、T102 分段控件与下拉选择重做、T95 发布 v0.7.0 | 各卡按验收标准通过并附验证证据；`go test -p 1 ./...`、`go vet ./...`、`make build`、前端 lint/test/build 通过；T97 矩阵全绿后才进入发版；v0.7.0 按发版检查清单发布 |
| P6（已完成） | 2026-11-26 代码质量审查整改与交互打磨：T103 缓存 token 计价、T104 key 导入修复、T105 接口加固与信封统一、T106 工程门禁补齐、T107 全局交互动效体系、T108 请求日志详情信息表达、T109 会话 / 错误处理 / 国际化收口、T110 表单体系与 UI 细节、T111 可维护性重构、T112 转发热路径与服务生命周期、T113 令牌限流与事件告警、T114 一键备份与恢复、T115 调试台增强与观测补充 | T103–T116 全部按验收标准通过并附验证证据；`go test -p 1 ./...`、`go vet ./...`、`make build`、前端 lint / test / build 通过；UI 类卡在 18787 内置浏览器逐页复验且 `audit:layout` 全绿；整卡归档至 [P6](./docs/archive/P6.md) |
| P7（已完成） | 2026-11-27 第二次全量代码质量审查整改批次：T117–T128、T130–T133、T137 已 done（T121 / T125 随 T132 / T133 收口）；T130–T133 组件化基座与迁移（shadcn/ui Radix 变体、TanStack Table、cmdk、React Aria、react-day-picker、vaul、streamdown）；T129 性能与 T138 / T139 实测缺陷修复已 done；T134 抽屉 / Markdown / 侧栏 / 动效已 done（二进制超 30MB 线经用户确认放行）；T135 可选增强与工程基建已 done；T136 i18n 已 done；T140 发布 v0.8.0 已 done（2026-12-01，真实升级验收通过） | 按任务卡验收；done 卡归档至 `docs/archive/P7.md` |
| P8（发版中） | 2026-12-01 v0.8.0 发版后产品调整：T143 设置页升级后渲染崩溃修复、T141 供应商预设去重 + Kimi 国际站 + Command Code GOAT（含 `messages_path`）、T142 渠道计费模式（订阅套餐不记金额只记用量）、T144 UI 测试并行 flaky 根治（10/10）；T145 gitleaks PR 扫描 token 修复、T146 远程分支清理与 dependabot 大版本压制——均已 done；T147 发布 v0.9.0（done，T147v 待人工复验）；T148 智谱 Coding 警告移除 + 预设价格目录下线 + 跨协议图片桥接（done）；T149 发布 v0.10.0 | 按任务卡验收；done 卡归档至 `docs/archive/P8.md` |

P0 功能完成定义（1–10 全部通过）：

1. `make build` 产出单二进制；`./evergate` 启动后 `:8787/v1/*`（端口经 evergate.yml 可配）与管理台同时可用
2. 故障切换（非流式）：配置双渠道，mock 主渠道返回 500 → 请求自动落到次渠道，客户端收到正常响应且无感知
3. 故障切换（流式，首 token 前）：主渠道建连后挂起不返回 → 首 token 超时 → 自动切换次渠道，客户端正常收到完整流式输出
4. 首 token 后失败：上游流中途断开 → 客户端收到明确 SSE 错误，不出现重复内容
5. 429 处理：mock 上游 429 + `Retry-After: 60` → 该 key cooldown_until = now+60s，期间请求自动用其他 key
6. 401 处理：某 key 返回 401 → 该 key 自动 disabled，其余 key 正常服务
7. 全部渠道耗尽：返回 503 + OpenAI 格式错误体，管理台渠道状态显示 down
8. 重启进程：渠道/密钥/令牌/日志完整保留，cooldown 状态从 DB 恢复
9. 上游 key 在 DB 中为密文；管理台任何接口不回显明文
10. 调度器（状态机+错误分类）关键状态/分支场景均有表驱动断言，标准 Go 语句覆盖率 ≥ 90%；提供基于 httptest mock 上游的集成测试。覆盖率报告必须标注为语句覆盖率，不得冒充分支覆盖率

非功能验收项：二进制体积 < 30MB；空闲内存 < 50MB；冷启动 < 1s（到 /healthz 200）；网关自身首 token 额外延迟 < 5ms（与直连对比）；三平台交叉编译通过；优雅停机（SIGINT/SIGTERM 后停止接新请求，在途请求最长 30s 排空）。

（技术背景见 [README.md](./README.md)，改码规则见 [AGENTS.md](./AGENTS.md)，勿在此重复）

## 任务清单

### 待执行（自上而下即执行顺序）

> 来源：2026-11-26 全量代码质量审查（规范 / 可维护性 / 性能 / 安全 / 产品 / 工程化六维，结论已向用户汇报）与用户补充的两项优化（请求日志详情信息表达、全局交互动效与按钮反馈）。用户指令：审查项全部排期修复。
> 用户约束不变：测试与验证不得使用真实环境（已安装实例 8787）；有成熟三方组件不手搓；新增依赖须先告知。

> 来源：2026-11-27 第二次全量代码质量审查（用户报告「获取上游模型报错时弹出两个重叠窗口」触发），结论见 [审查报告](./docs/research/2026-11-27-全量代码质量审查.md)。T117 已 done 并归档；用户指令：审查发现全部排期修复 → T118–T129（批次一至五，不依赖新增依赖）；用户 2026-11-27 确认候选清单（除第 21 项外全部采纳）→ T130–T136；与组件迁移重叠的 UI 缺陷卡（T121 / T125–T127）排到迁移卡之后，避免在同一份手搓实现上修两遍。

#### 批次一 · 后端与接口加固

#### 批次二 · 组件化基座（shadcn/ui · Radix 变体）

#### 批次三 · 组件迁移

#### 批次四 · 体验收口（已全部 done 并归档：T121 / T125 / T126 / T127）

#### 批次六 · 组件增强与工程基建（已全部 done 并归档：T134 / T135 / T136）

> 来源：2026-11-27 用户确认候选组件清单（[审查报告 G 节](./docs/research/2026-11-27-全量代码质量审查.md#g-候选组件清单待用户确认)）：除第 21 项外全部采纳；设计见 [组件化替换方案](./docs/design/P7-组件化替换方案.md)。

> 来源：P3 待复验任务（由 T73 拆分）。

### P8 批次：v0.8.0 发版后产品调整（2026-12-01 用户反馈触发）

#### T143: 设置页升级后「先正常显示再闪成渲染出错」修复（P1，用户报告缺陷）

- 目标：修复真实环境从 v0.7.0 升级到 v0.8.0 后，点击设置页先正常渲染（Spinner）再被路由级错误边界替换为「这个页面渲染出错」的缺陷；定位真实异常并修复根因，而非绕过
- 验收标准：① 在含降级链数据（`model_fallbacks` 表非空，含 ≥2 条候选的规则）的数据库上打开设置页，稳定渲染不触发错误边界；② 浏览器控制台无 `evergate ui crashed` 记录；③ 18787 开发实例构造同等数据复现后修复，UI 测试覆盖「数据后到 → RuleCard 挂载」路径；④ `npm run lint` / `npm test` / `npm run build` 通过
- 边界：只修设置页崩溃根因；不顺带重构设置页其他卡片；不碰 8787 真实实例（只读取其现象描述与用户提供的控制台堆栈）
- 阻塞项：无；类型：—；重启条件：—；复查日期：—
- 状态：done
- 进度（只追加新行，不修改旧行）：
  - 2026-12-01 计划 建卡：只读定位——`Settings.tsx` 本身无 effect，`isPending` 期间渲染 Spinner（对应「先正常显示」），数据到达后 `ModelFallbackCard` 经 `useFieldArray` 挂载 `RuleCard`（对应「闪错」）；嫌疑点 `ModelFallbackCard.tsx:128` 在渲染期直接修改 `ids` state 数组（`ids[i] = crypto.randomUUID()`），由 T135（fe04827）引入、v0.8.0 首次带上；开发库无降级链数据故此前验收未暴露。实施前先在 18787 构造数据复现拿到真实堆栈定罪，再改
  - 2026-12-01 执行 在 18787 构造降级链数据（1 条规则 / 2 个候选，`model_fallbacks` id=3）→ 内置浏览器登录后打开 `/settings` 并刷新：页面完整渲染（系统设置 / 模型降级含 2 个候选 / 配置导出 / 整库备份），控制台 0 条日志、无错误边界；逐卡静态排查 `Settings.tsx` 守卫、`ModelFallbackCard` 数据流、`AlertCard` effect、`AuditLogCard` 排序、各 API 原始响应形状均无异常。开发实例复现失败，真实环境触发因素在其历史数据（v0.5.x 写入经多次迁移）中，无法在不触碰 8787 的前提下获取。不盲修，转 blocked 等用户提供控制台堆栈；期间转做 T141
  - 2026-12-01 定罪 用户提供真实环境堆栈：`TypeError: Cannot read properties of null (reading 'length') at jt (Settings-CpcKNn3e.js:1:16219)`。按 v0.8.0 tag 的发布产物反查：`jt` = `sameEventSet(a,b)`，调用方 `ft` = `AlertCard` 的 `dirty` 计算 `!sameEventSet(draft.events, saved.events)`。根因：`store.AlertSetting.Events []string` + `serializer:json`，旧版本在未订阅任何事件时把 nil 切片持久化为 JSON `null`；`alert.Setting()` 原样读出 → API 返回 `"events":null` → 前端 `null.length` 抛错。开发库的告警由新版写入（`validate` 已归一为 `[]`），故复现不出。**此前嫌疑 `ModelFallbackCard.tsx:128` 不是本缺陷根因**（渲染期改 state 是另一类问题，未在本缺陷中触发）
  - 2026-12-01 执行 后端根治：`alert.Setting()` 读出 `Events == nil` 时归一为 `[]string{}`，API 契约（events 恒为数组）对历史数据同样成立。前端防御：`AlertSetting.events` 类型改为 `string[] | null`（如实反映服务端可能返回 null），`sameEventSet` 入参可 null、`payloadOf` 保存时 `?? []`、`draftEvents` 归一后供 `includes` / 草稿更新使用。测试：`internal/alert/t143_setting_null_events_test.go`（种 `Events: nil` 行 → `Setting()` 返回非 nil 空切片、JSON 含 `"events":[]`）；`tests/ui/alertCard.test.tsx` +1（服务端 `events: null` 时稳定渲染、全部事件按未订阅呈现、勾选后 payload 不残留 null、数据刷新不崩）。**红绿验证**：stash 掉 `AlertCard.tsx` 修复仅保留测试 → 失败信息 `TypeError: Cannot read properties of null (reading 'length')` 与真实堆栈一致；恢复修复 → 5/5 通过
  - 2026-12-01 验证 门禁：gofmt / `go vet` / `go test -p 1 ./... -count=1` 全过；web `tsc -b` 0 错、eslint 0 告警、prettier ✓、unit 29 + UI 148 通过（`logsPage` 日志筛选 URL 用例全量并行时偶发 1 次失败，单跑 12/12 通过——与上一卡 `channelsAndLogsBehavior` 同类 flaky，另立卡跟进）；`make build-web` 通过。端到端：开发库 `alert_settings.events` 改为 `NULL`（真实环境同款）→ 内置浏览器打开 `/settings` 完整渲染、0 条错误日志、无崩溃兜底，「事件告警」卡片 6 个订阅事件按未订阅呈现；`GET /admin/api/alerts` 返回 `"events":[]`（非 null）；验证后开发库数据已恢复。`fe1be54`

#### T141: 供应商预设去重 + 接入 Command Code Goat（P2，用户需求）

- 目标：落实「一个供应商一条标准协议预设」——删除 DeepSeek / Kimi 的 Anthropic 兼容重复项，补齐 Kimi 国际站，新增 Command Code Goat；为 Goat 的 Messages 端点路径差异给渠道增加可配置 `messages_path` 与双鉴权头
- 验收标准：① 预设下拉 11 条（含 Goat），无 `deepseek-anthropic` / `kimi-anthropic`，全仓搜索两 id 零命中（归档文档除外）；② Goat 真实验证（18787 开发实例 + 用户提供 key）：「从上游拉取」列出带厂商前缀的模型；下游 `POST /v1/chat/completions` 200；下游 `POST /v1/messages` 200 且上游 URL 为 `/provider/v1/messages`、请求头同时含 `x-api-key` 与 `Authorization: Bearer`；③ 回归：Anthropic 官方渠道 `/v1/messages` 仍走 `/v1/messages`；单测覆盖 `messagesPathOf` 空 / 自定义两分支；④ 自定义渠道勾选 Anthropic 时显示「Messages 路径」输入，非法值（不以 `/` 开头、含 `?`）400；⑤ 配置导出 / 导入含 `messages_path` 往返一致；⑥ `go test -p 1 ./...`、`go vet`、`make coverage-relay` ≥81%、web lint / test / build、`prettier --check` 通过，`make build-web` 后提交 `web/dist`
- 边界：不调整现有预设的 Base URL / 协议 / 价格；不动 `bigmodel-coding` / `zai-coding` / `opencode-go`；不为 Goat / Kimi-intl 内置价格（订阅套餐口径归 T142）；存量 `deepseek-anthropic` / `kimi-anthropic` 渠道表单落到「自定义」、`preset_id` 保存时清空、价格走全局默认 / unpriced（用户已确认不迁移）；不发布版本
- 阻塞项：无；类型：—；重启条件：—；复查日期：—
- 状态：done
- 进度（只追加新行，不修改旧行）：
  - 2026-12-01 计划 建卡：预设最终列表 11 条 + 自定义——OpenAI / DeepSeek / Kimi（`api.moonshot.cn/v1`）/ Kimi 国际站（新增，`api.moonshot.ai/v1`）/ 智谱 BigModel / 智谱 Coding Plan / Z.ai Coding Plan / Anthropic / Gemini / OpenCode Go / Command Code Goat（新增，`api.commandcode.ai/provider/v1`，`messagesPath: '/messages'`，Responses + Messages 全开）。技术点：转发层原生 Messages 固定拼 `base + /v1/messages` 且用 `x-api-key`，Goat 为 `/provider/v1/messages` + Bearer，故新增 `Channel.MessagesPath`（空值维持原行为）并在原生 Messages 分支同时发 Bearer。价格目录删 `deepseek-anthropic` 2 条
  - 2026-12-01 执行 后端：`store.Channel.MessagesPath`（AutoMigrate 加列）、`relay.messagesUpstreamPath`（空 / 非法 → `/v1/messages`）、`channelReq.MessagesPath` + `normalize` 校验（以 `/` 开头、无 `?` `#`、≤128）、DTO / 列级更新 / 配置导入导出同步。鉴权策略修正：计划写「原生 Messages 分支双发 Bearer」，但现有契约测试 `TestMessagesNativePassthroughNonStream` 显式断言官方路径不发 Authorization（T37 有意为之），改为**仅 `messages_path` 非官方路径时双发**，官方路径行为零变化。测试：`internal/relay/t141_messages_path_test.go`（路径回退 7 例 + 自定义路径集成：上游收到 `/provider/v1/messages` 且同时带 `x-api-key` 与 `Bearer`）、`internal/admin/t141_messages_path_test.go`（3 种非法值 400、创建落库、PUT 不带保留 / 带空清空、导出含字段、导入往返一致）
  - 2026-12-01 执行 前端：预设表删 2 增 2（`kimi-intl`、`command-code-goat`）；`ChannelPreset.messagesPath` 可选字段经 `applyPreset` 写入表单；schema `messagesPath` 正则校验；「Messages 路径」输入仅在自定义模式且 Messages 开启时显示，Base URL 提示同步显示实际拼接路径；i18n zh / en 各 +6 键 −4 键；`catalog.json` 删 `deepseek-anthropic` 2 条。单测 `tests/channelPresets.test.ts` +4（无 Anthropic 兼容重复项、Kimi 双域名、GOAT 三协议 + 路径、仅 GOAT 覆盖路径）7/7 通过
  - 2026-12-01 验证 门禁：tsc 0 错、eslint 0 告警、`prettier --check` 通过、unit 29 + UI 147 通过（`channelsAndLogsBehavior` 日志区间日历用例全量并行时偶发 1 次失败，单跑 / 整文件重跑均通过，与本题改动无关）、`go test -p 1 ./... -count=1` 全过、`make coverage-relay` 82.2%、`coverage-scheduler` 95.3%、`make build-web` 通过；全仓搜索 `deepseek-anthropic` / `kimi-anthropic` 零命中（归档除外），dist 含新预设。18787 内置浏览器实测：预设下拉 12 项（11 + 自定义）；选 GOAT 后 Base URL / 描述 / 三协议徽标（Chat Completions / Responses / Messages）/ 占位符全部跟随，Base URL 提示显示 `/messages, /responses, /chat/completions`；切换自定义后「Messages 路径」字段出现并保留 `/messages`，非法值 `messages?x=1` 触发字段级错误文案，关闭 Messages 开关字段消失；取消触发未保存保护确认。**待用户提供 GOAT key 做真实验证**（拉取模型 / chat 200 / messages 200 + 上游路径与双头）
  - 2026-12-01 执行 真实验证暴露第二处路径问题：`provider.ModelListEndpointFor` 按「Anthropic 优先」选端点，GOAT 渠道开了 `supports_anthropic` 后模型目录被拼成 `base + /v1/models` + `x-api-key` → 上游 404 `GET /provider/v1/v1/models is not a registered API route`。修复：`MessagesPath != ""` 的渠道优先走 OpenAI 兼容分支（`base + /models` + Bearer）——多协议网关的目录统一在 OpenAI 风格路径；Anthropic 官方（`messages_path` 空）行为不变。测试 `TestListModelsCustomMessagesPathUsesOpenAICatalog`（断言路径 / Bearer / 不发 x-api-key / protocol）、`TestListModelsOfficialAnthropicKeepsAnthropicCatalog`
  - 2026-12-01 验证 **GOAT 真实上游**（用户提供 GOAT 套餐 key，仅在 18787 开发实例）：按预设建渠道 → `preset_id=command-code-goat` / `messages_path=/messages` / `supports_anthropic=true` 落库正确 → 导入 key → 「从上游拉取」**105 个模型**（含厂商前缀：`deepseek/deepseek-v4-flash`、`moonshotai/Kimi-K3.1-Pro`、`z-ai/glm-5.3-flash`、`Qwen/Qwen3.8-Max` 等）→ 写入 2 个模型 → 建下游令牌 → `GET /v1/models` 列出 → `POST /v1/chat/completions` **200**（content `pong`，usage 36/12，首 token 1515ms）→ `POST /v1/messages` **200**（type `message`，content `pong`，usage 36/4，首 token 2564ms）→ 两条日志 status 200、单次尝试命中 goat 渠道、`cost_status=unpriced` 如实。**验证后已删除该渠道（含 key）与验证令牌**，key 未留存。`c2faa6e`

#### T144: UI 测试套件全量并行时偶发失败（P2，T141 / T143 实测发现）

- 目标：`npm test` 全量并行时 UI 套件偶发单例失败（两次实测：`channelsAndLogsBehavior` 日志区间日历用例、`logsPage` 日志筛选 URL 用例），单跑 / 整文件重跑均通过；定位时序根因（日期 / 时区敏感、`waitFor` 超时阈值、共享状态）并修复，使 CI 与本地全量运行稳定
- 验收标准：① `npm test` 连续 10 次全量运行 0 失败；② 根因有书面定位（非单纯加大超时）；③ 相关用例保留原有断言强度
- 边界：只处理 flaky，不改业务代码；不删除用例
- 阻塞项：无；类型：—；重启条件：—；复查日期：—
- 状态：done
- 进度（只追加新行，不修改旧行）：
  - 2026-12-01 计划 建卡：两次均在 P8 批次卡的全量测试中出现，与当次改动无关（涉及日志页日期 / URL 同步），单跑均通过。待 P8 功能卡收口后处理
  - 2026-12-01 定位 全量跑 3 次取失败信息：`TestTimeoutError: Test timed out in 5000ms`——不是断言失败，是**用例超时**。三个用例（`logsPage` 状态筛选 / 筛选 URL、`channelsAndLogsBehavior` 区间日历）每步走 `user.keyboard` → Radix 弹层 → `findByRole` → nuqs 经 `window.location` 回流 → 日历重挂，几十个串行异步往返；单跑 2–3s，全量并行 CPU 争用后越过 5s 默认预算。叠加两个结构问题放大了时序敏感性：① 筛选 URL 用例 `renderLogs()` 三次而第一个实例从未卸载，三个 `<Logs />` 同时订阅 `popstate`、互相改写地址栏，原用例靠 `findAllByRole(...).at(-1)` 凑过；② 多处 `expect(state.lastFilters)` 同步断言紧跟在 `waitFor(URL)` 之后，`lastFilters` 在 React 重渲染后才更新，并行时差一个 tick
  - 2026-12-01 执行 ① 筛选 URL 用例每段 `unmount()` 上一实例再渲染下一个，`.at(-1)` 改回 `findByRole`（页面只剩一个实例）；② 三个用例里所有 `lastFilters` / URL / `disabled` 断言改进 `waitFor`，`getByRole('option')` 改 `findByRole`，区间日历用例 `start` / `end` 合并为一次 `toMatchObject` 等待；③ 三个用例单独 `{ timeout: 20_000 }`（根因是异步往返数量，不是逻辑；断言强度不变、未加 sleep）
  - 2026-12-01 验证 `npm test` 全量连续 **10 次 148/148 通过**（修前同机 3 次：1 过 2 败，失败均为 5000ms 超时）；`eslint tests` 0 告警。`ef75cbb`
  - 2026-12-01 复发与根治 发版前对最终 HEAD 重跑：冷缓存 + 后台有 CI 时 11 例 / 2 例 / 0 例交替失败，全为 `Test timed out in 5000ms`，失败集合每次不同——T144 的逐用例 20s 只覆盖了 3 个，根因是**机器级并行度**：12 核默认满核并行 35 个文件，每个 worker 是完整 Node + jsdom，重交互用例（单跑 4.3s）在争用下越过预算；CI 是 4 核反而稳定。修法：`vitest.config.ts` 加 `maxWorkers: 4`（对齐 CI runner）+ `testTimeout: 15_000`（替代逐用例 20s，三处 `{ timeout: 20_000 }` 移除）。验证：`maxWorkers: 6` 时 5 次 4 过（1 次偶发），`maxWorkers: 4` 时**连续 10 次 148/148**

#### T148: 智谱 Coding 警告移除 + 预设价格目录下线 + 跨协议图片桥接（P1，用户反馈三项）

- 目标：落实 2026-12-01 用户三项反馈：① 智谱 BigModel Coding / Z.ai Coding 预设的黄色警告提示不再需要；② 内置价格目录（catalog.json + 一键写入 + 按预设查看）实际无用且无法自动获取上游价格，整体下线；③ Responses 入站发图片报 `unsupported Responses content part type "input_image"`，按用户要求排查四协议全部桥接路径的多模态支持，图片输入一并打通
- 验收标准：
  1. A：新建渠道选 bigmodel-coding / zai-coding 预设，Alert 为 neutral 且不含 warning 文案；`warningKey` 机制与两条 i18n 键全部删除；UI 测试覆盖
  2. B：`internal/usage/catalog.go` / `catalog.json` / `ApplyPreset` / `apply-preset` 路由删除；`GET /admin/api/usage/prices` 系列响应无 `catalog` 键；无覆盖无全局时 `source=""`；用量页「按预设查看」区块与「一键写入」按钮消失；历史日志 `price_source='catalog'` 仍正确显示；T142 订阅计费与 `Channel.PresetID` 不受影响
  3. C：Responses `input_image`（image_url 字符串 / file_id / detail）、Messages `image`（base64 / url）、Gemini `inlineData` / `fileData`（http(s) 直取、其余 `file_id:`）均转为 Chat `image_url` part；纯文本请求输出与改前字节级一致；`input_file` / `document` / `input_audio` / 视频 MIME 仍显式拒绝；响应侧三协议对非文本 part 忽略而非报错；端到端 mock 上游收到含 `image_url` 的 Chat 请求体
  4. 门禁：`make gofmt-check` / `make staticcheck` / `go vet ./...` / `go test -p 1 ./...` / `make build`；前端 `npm run lint` / `npm test` / `npm run build` / `make audit-web` / `make build-web` 并提交 `web/dist`
- 边界：不碰 8787；不移除 T142 订阅计费与 `Channel.PresetID`；不改写历史 `price_source` 数据；视频 / PDF / 音频桥接不在本次范围；不顺带重构桥接代码
- 阻塞项：无；类型：—；重启条件：—；复查日期：—
- 状态：done
- 进度（只追加新行，不修改旧行）：
  - 2026-12-01 计划 建卡（计划模式排查结论）：A `warningKey` 仅被两个 Coding 预设使用，删后整体成孤儿一并清理；B 价格三级回退 `覆盖 → 全局默认 → catalog.json`，catalog 为手工整理（as_of 2025-06，仅 4 家少数模型），上游 `/v1/models` 不含价格、业界无统一价格接口，「自动获取」不可行，用户决策整体下线；C 同名协议透传只替换 `model` 多模态本就正常，6 条跨协议桥接全部显式拒绝多模态——Responses `contentText` / Messages `bridgeMessagesMessage` / Gemini `bridgeGeminiContent` 只收文本，三个出站 `chatMessageText` 对非文本 part 报错而流式只读 `delta.Content` 忽略；视频无法进 Chat 中间格式、图片输出走独立接口不在四协议范围。分支 `fix/t148-preset-warning-pricing-image-bridge`
  - 2026-12-01 执行 A：删 `ChannelPreset.warningKey` 字段与 bigmodel-coding / zai-coding 两处赋值、zh / en 两条 `preset.*.coding.warning` 键；`Channels.tsx` 预设说明 Alert 固定 `tone="neutral"` 并移除 warning 行，desc + baseUrl 保留。UI 测试 `channelsAndLogsBehavior` +2（`it.each` 两个 Coding 预设：desc 所在容器为 `role=status`、对话框内无 `role=alert`、无「/api/coding/paas/v4；」警告文案）。验证：UI 该文件 5/5、`test:unit` 34/34（含 i18n zh / en 键对齐）、`tsc -b` 0 错、eslint 0 告警、prettier ✓。`a807298`
  - 2026-12-01 执行 B 后端：删 `internal/usage/catalog.go` + `catalog.json`（embed）、`Manager.ApplyPreset`、`PriceSourceCatalog`、`priceSnapshot.presets` 与 `Reload` 中的 channels 查询；`CalculateWithSource` / `Effective` 收敛为 `覆盖 → 全局默认 → 未计价`，`EffectivePrice.SourceURL` 字段删除；删 `POST /channels/:id/prices/apply-preset` 路由、handler 与 audit 映射 `price.apply_preset`；`listUsagePrices` 改调 `respondUsagePrices`（两处原本逐字重复，目录删除后完全同体），响应去掉 `catalog` 键。测试：`usage_test.go` 两个目录用例改写为 `TestPriceFallbackOverrideThenDefaultThenUnpriced`（带 preset_id 的渠道无覆盖无全局 → `0 / ""`；全局 → default；覆盖 → override；Effective 三模型）与 `TestOverrideCachePrices`（同样的 10 万×$3 + 90 万×$0.3 + 1000×$15 = 585000 算术改用覆盖价验证，缓存计价规则与来源无关）；`t75_test.go` 的 `TestPresetPriceCatalogAndApply` 改写为 `TestPresetChannelPricesWithoutCatalog`（prices 响应无 `catalog` 且 `default:null`、带 preset_id 渠道 `source:""`、设全局后 `source:"default"`、apply-preset 路由 404）。`go vet` / `go test ./internal/usage ./internal/admin` 全过，gofmt 无 diff
  - 2026-12-01 执行 B 前端：删 `useApplyPresetPrice`、`CatalogEntry` 类型、`UsagePrices.catalog`、`EffectivePrice.source_url`；Usage 页「按预设查看」区块（含 `presetChannelID` / `presetChannels` / `presetDetail` 与两处 effect）整体删除；Channels 表单 `catalogPrices` 预览拼装删除，`priceRows` 直接取 `channelDetail.data?.prices`（新建态无渠道记录不展示价格）；`PriceSourceBadge` 参数类型改为 `EffectivePrice['source'] | 'catalog'`——它同时服务实时价格表与 `Logs.tsx` 的历史 `price_source`，catalog 分支与 `usage.price.source.catalog` 文案保留（历史日志不改写）；i18n 删 `usage.price.byPreset*` ×4 / `applyPreset` / `applyDone` / `applyNone` / `asOf` 与 `error.catalog_unavailable` / `channel_not_preset` / `preset_price_write_failed`（后者映射同步从 `errors.ts` 删除）。测试：`priceTable.test.tsx` 三处 `source` 改为 default / override，新增「历史 catalog 仍标注预设价格」用例。验证：`tsc -b` 0 错、eslint 0 告警、prettier ✓、`test:unit` 34/34、UI 5 文件 31/31（priceTable / unsavedChangesAndUsageFilter / logsPage / feedbackAndNavDetails / channelsAndLogsBehavior）。`CHANGELOG.md` v0.9.0 段为已发版历史不改；README / openapi.yaml / docs/agents 无目录相关描述
  - 2026-12-01 执行 C：中间格式新增 `chatContentPart{Type, Text, ImageURL}` + `joinParts`（全文本退回 string，含图片给 content 数组），三条入站共用。Responses `contentText`：`type` 缺省 / `input_text` / `output_text` → text，`input_image` 的 `image_url` 字符串直取、`file_id` → `file_id:` 前缀、`detail` 透传，其余 type 仍报 `unsupported Responses content part type`。Messages `bridgeMessagesMessage`：`image` 块 `source.type=base64` → `data:<media_type>;base64,<data>`、`url` 直取、其他 source.type 报错，仅 user 消息接受；`texts` 改为统一 parts 数组按顺序累积。Gemini `bridgeGeminiContent`：`inlineData` → data URL、`fileData.fileUri` http(s) 直取否则 `file_id:`，仅 user content 接受，`video/*` MIME 显式拒绝；`systemInstruction` 仍只收文本。响应侧：`chatMessageText` 非文本 part 由报错改 `continue`（与流式只读 `delta.Content` 口径一致）；`convertChatCompletionToResponses` 的 `Content` 改 `json.RawMessage` 走 `chatMessageText`，数组 content 不再反序列化失败。测试新增 `t148_image_bridge_test.go`（端到端 mock Chat 上游捕获 body）：`TestImageBridgedToChatImageURL` ×4（Responses data URL+detail / file_id、Messages base64+url、Gemini inlineData+http fileData+非 http fileData）、`TestImageBridgeStillRejectsOtherMedia` ×10（input_file / input_audio / 无 url 无 file_id / document / file source / assistant 图片 / tool_result 内图片 / 视频 MIME / model role fileData / 无 fileUri，均 400 且上游零命中）、`TestBridgeResponseSkipsNonTextParts` ×4（三协议出站 + 纯字符串不变）、`TestTextOnlyBridgeKeepsStringContent` ×3（纯文本 content 仍为 string "ab"）。既有 `TestGeminiBridgeRejectsUnsupportedFields` 的 inlineData 用例改为视频 MIME + model role fileData 两条。B 遗漏修正：`usage_cache_test.go` 子测试「catalog supplies cache prices」改写为「channel override supplies cache prices」（同算术 585000，来源 override）。文档：`约束-协议与转发.md` 第 10 行删 `inlineData` / `fileData` 必须显式 400 的过时约束，新增「跨协议桥接的多模态边界」一条。验证：relay 包全过、`make coverage-relay` 语句覆盖率 83.1%（门禁 81%）；`make gofmt-check` ✓、`make staticcheck` 0、`go vet ./...` 0、`go test -p 1 ./...` 28 包全过；前端 `npm test` unit 34 + UI 35 文件 151/151、`npm run build` ✓、`make audit-web` 0 漏洞、`make build` 通过并重建 `web/dist`（51 chunk）
  - 2026-12-01 验证 三个子项分别提交 `a807298`（A）/ `227b17d`（B）/ `c528faf`（C 含重建 dist）；全部验收标准逐条满足（A：UI 测试断言 neutral + 无 alert + 无警告文案；B：路由 404、响应无 catalog、未计价来源为空、历史 catalog 徽标仍在；C：四表驱动测试 21 个子用例全过 + relay 覆盖率 83.1%）；关卡。待用户在 8787 真实环境复验：① 新建渠道选智谱 / Z.ai Coding 无黄色警告；② 用量页无「按预设查看」、渠道表单价格表只在编辑态展示服务端生效价；③ Codex 向不支持 Responses 的渠道发图片不再报 `input_image` 错误

#### T147: 发布 v0.9.0（P2）

- 目标：P8 批次（T141 / T142 / T143 / T144）与 T145 / T146 全部 done 后按发版检查清单发布 v0.9.0（新增功能 → MINOR）
- 验收标准：CHANGELOG `## v0.9.0` 与 tag 精确对应且在 main 历史；CI 全绿；Release 资产（Windows setup / Linux tar.gz / checksums）与 npm 五包版本 = 0.9.0；全新安装一次（临时目录，npm 产物）与真实旧→新升级一次（用户手动）并回写证据
- 边界：不包含 macOS 安装器；执行方不触碰 8787
- 阻塞项：无；类型：—；重启条件：—；复查日期：—
- 状态：done
- 进度（只追加新行，不修改旧行）：
  - 2026-12-01 计划 建卡：CHANGELOG `## v0.9.0`（P8 要点 + T145 / T146 加固 + 5 项依赖升级）、`openapi.yaml` 0.9.0 已写入；远程分支已清理（T146），main `3f34d38` 含全部 P8 内容
  - 2026-12-01 执行 发版前对最终 HEAD 补跑本地门禁时发现 UI 测试在冷缓存 / 后台 CI 负载下仍有偶发超时（T144 补充：根因是 12 核满核并行，`vitest.config.ts` 加 `maxWorkers: 4` 对齐 CI + 全局 15s，连续 10 次 148/148）；依赖升级后重建 `web/dist`（73 个 chunk 变化）并提交；本地门禁全过：gofmt / vet / `go test -p 1` / scripts 10 pass / relay 82.2% / scheduler 95.3% / web lint·prettier·audit(0 漏洞)·test / actionlint 1.7.12 / `make build-all` 四平台
  - 2026-12-01 验证 main `0f9f12a` CI success → annotated tag `v0.9.0` → `0f9f12a` → [Release run 46597388539](https://github.com/guol9180/evergate/actions/runs/46597388539) 全绿（quality → release → windows-installer → verify-release，macOS skipped）；GitHub Release `v0.9.0` 为 Latest（2026-12-01T07:32:43Z）：Windows setup 10,794,686B（SHA256 `EF405E26C4A250BD7A169C15207648F6A5108F636CDA62D244A6DE1FD92B2613`）、Linux tar.gz 11,935,256B（SHA256 `B4039B5F5F31A1030ABCC13B18FF8001F0F329AB191950A6CB4344E99B014E6B`）、checksums 205B；下载重算一致；npm 官方源五包 `latest=0.9.0`
  - 2026-12-01 验证 全新安装（npm `@heguoliang/evergate-win32-x64@0.9.0`，临时目录 + 端口 18788，不触碰 8787）：`version=v0.9.0` 首启 → `/setup` → 登录 → 按 Goat 预设建渠道（`billing_mode=subscription` / `messages_path=/messages` 落库）→ 导 key → 模型目录命中 mock `/provider/v1/models` + Bearer → 令牌 → `GET /v1/models` → `POST /v1/chat/completions` 200（上游 `/provider/v1/chat/completions`）→ `POST /v1/messages` 200（上游 `/provider/v1/messages`，同时带 `x-api-key` 与 `Bearer`）→ 两条日志 `cost_status=subscription`、`cost_micros=0`、usage 7/3 照记；22 项断言 `FRESH_INSTALL_V090_E2E=PASS`
  - 2026-12-01 待用户 真实旧→新升级（v0.8.0 已安装实例 → 管理台触发更新 → 四阶段 → 配置 / 数据库 / 自启动保留；升级后设置页不再闪成「渲染出错」即 T143 的真实验收）：由用户在 8787 上手动执行
  - 2026-12-02 关卡 代码已发布、仅差人工复验，按卡面约定转 done 并拆出 T147v；Release 资产 / npm / 全新安装证据见上

#### T147v: 复验 v0.8.0 → v0.9.0 真实旧→新升级（P3，待人工复验）

- 目标：补齐 T147 剩余的人工复验项
- 验收标准：在 8787 已安装的 v0.8.0 实例上通过管理台触发更新到 v0.9.0（或直接跨到后续正式版），经历下载 / 校验 / 安装 / 重启四阶段；配置、数据库、自启动选择保留；升级后设置页不再闪成「渲染出错」（T143 真实验收）
- 边界：只复验升级链路与 T143 现象；不检查新功能；发现缺陷另建修复卡
- 阻塞项：需用户在 8787 真实实例上手动操作；类型：待复验；重启条件：用户有空执行；复查日期 2026-12-15
- 状态：done
- 进度：
  - 2026-12-02 计划 由 T147 拆出
  - 2026-12-02 验证 用户 2026-12-02 确认已在 8787 完成真实升级复验，关卡

#### T149: 发布 v0.10.0（P2）

- 目标：T148 三项（智谱 Coding 警告移除 / 预设价格目录下线 / 跨协议图片桥接）按发版检查清单发布；新增功能 + 移除 `apply-preset` API 与内置目录（破坏性变更）→ MINOR → v0.10.0
- 验收标准：CHANGELOG `## v0.10.0` 与 tag 精确对应且在 main 历史；本地门禁全过；CI 全绿；Release 四阶段全绿；Release 资产（Windows setup / Linux tar.gz / checksums）与 npm 五包版本 = 0.10.0、`latest` 指向 0.10.0；下载重算 SHA-256 一致；全新安装一次并回写证据；真实旧→新升级（v0.9.0 → v0.10.0）由用户在 8787 手动执行后回写
- 边界：不包含 macOS 安装器；执行方不触碰 8787；不回改 v0.9.0 资产
- 阻塞项：无；类型：—；重启条件：—；复查日期：—
- 状态：in-progress
- 进度（只追加新行，不修改旧行）：
  - 2026-12-02 计划 建卡：T148 分支 `fix/t148-preset-warning-pricing-image-bridge`（4 提交）待快进合入 main；版本判定 MINOR（图片桥接为新增能力，`apply-preset` 路由与内置目录移除为破坏性变更）；RISK #1 `NPM_TOKEN` 2026-12-13 到期，本次仍可用，发版后在 RISK 标注下次发版前必须轮换或切 Trusted Publishing
  - 2026-12-02 执行 快进合入 main `93cb16f`；CHANGELOG `## v0.10.0`（三项：图片桥接 / 目录下线含升级提示 / 警告移除）+ `openapi.yaml` 0.10.0 已写入；T147v 经用户确认真实升级通过已关卡，RISK #3 转「中→已缓解」

#### T145: CI gitleaks-action 扫描 PR 必须传 GITHUB_TOKEN（P0，发版门禁阻塞）

- 目标：`gitleaks-action@v2` 近期破坏性更新，扫描 pull_request 事件必须显式提供 `GITHUB_TOKEN`，否则报 `🛑 GITHUB_TOKEN is now required to scan pull requests`。`ci.yml` 与 `release.yml` 两处均未传，导致所有 PR 的 Security job 必红（6 个 dependabot PR 全部命中），合并前无法以 CI 绿为准
- 验收标准：① 两处 `Scan for secrets` 步骤加 `GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}`；② 修复后任一 PR 的 Security job 真实执行 gitleaks 扫描并通过；③ actionlint 通过
- 边界：不改 gitleaks 配置与 allowlist；不动 actionlint 版本（由 dependabot #11 升级）
- 阻塞项：无；类型：—；重启条件：—；复查日期：—
- 状态：done
- 进度（只追加新行，不修改旧行）：
  - 2026-12-01 定位 用户要求发版前清理远程分支，检查 6 个 dependabot PR 的 CI 时发现 Security 全红；拉 #11 的 job 日志：`Scan for secrets` 步骤失败，原因为 gitleaks-action 要求 PR 事件显式传 token，与扫描内容无关。push 到 main 的运行不受影响（v0.8.0 发版未暴露）。本卡阻塞 T146（分支合并需以 CI 绿为准）
  - 2026-12-01 执行 `ci.yml` / `release.yml` 两处 `Scan for secrets` 加 `GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}`；本地 actionlint 1.7.7 通过；随 P8 快进合入 main（`7999680`）
  - 2026-12-01 验证 dependabot PR `@dependabot rebase` 到含修复的 main 后，#11 / #14 / #15 / #18 / #20 的 Security job **全部真实执行并 SUCCESS**（修前 6/6 FAILURE）；main 自身 CI 亦绿。`7999680`

#### T146: 远程分支清理——删已合并、合可用 PR、压制大版本 dependabot（P1，用户需求）

- 目标：远程有 10 个分支，用户要求「没用的删、有用的合并」。处置：`feat/p6-quality-hardening` 已完全合入 main → 删；`feat/p8-presets-billing-crash` 快进合并 main；dependabot PR #11 actionlint 1.7.12 / #14 @types/react 19.3.3 / #15 react-router-dom 7.18.7 为安全小版本且 Quality 绿 → 合并；#12 vite 6→8 / #13 eslint-plugin-react-hooks 5→7 / #16 lucide-react 0.468→1.81 跨大版本且 Quality 红 → 关闭 PR、删分支，并在 `dependabot.yml` 加 ignore 防止反复开
- 验收标准：① T145 修复后 #11 / #14 / #15 的 CI 全绿再合并；② 合并后 main 全量门禁通过；③ 远程只剩 `main` 与 `feat/p8-presets-billing-crash`（后者合并后也删）；④ `dependabot.yml` 对 vite 8 / eslint-plugin-react-hooks 7 / lucide-react 1 加 ignore
- 边界：三个大版本升级不在本卡做，需要时另建卡手动升；不改 dependabot 的 schedule
- 阻塞项：T145；类型：—；重启条件：—；复查日期：—
- 状态：done
- 进度（只追加新行，不修改旧行）：
  - 2026-12-01 计划 建卡：`git fetch --prune` 已清掉 3 个过期 dependabot 引用；逐分支核对 ahead/behind 与 PR 状态，处置表见目标
  - 2026-12-01 执行 ① `feat/p6-quality-hardening` 已完全合入 main（0 个未合并提交）→ 删除；② `feat/p8-presets-billing-crash` 快进合入 main（18 个提交，`84646b9..7999680`）后删除；③ 大版本 dependabot PR 关闭并删分支：vite 8（#12）、eslint-plugin-react-hooks 7（#13）、lucide-react 1.81（#16）、typescript 7（#17）、jsdom 31（#19）、@eslint/js 10（#21），`dependabot.yml` 对这 6 个加 `version-update:semver-major` ignore（推送后 dependabot 即自动关闭对应 PR）；④ 小版本 PR rebase 合并：actionlint 1.7.12（#11）、@types/react 19.3.3（#14）、react-router-dom 7.18.7（#15）、@lezer/highlight 1.2.5（#18）、@codemirror/language 6.13.1（#20），合并前 Quality / Security 均绿
  - 2026-12-01 备注 dependabot 配额腾出后会立即补开新 PR（本轮合并 5 个后它又开了 4 个 minor：eslint 10.16 / lucide 0.577 / typescript-eslint 8.74 / plugin-react 6.3）。这些不阻塞发版（发版走 tag），留待 dependabot 自然流转；收手点定为「大版本全部压制、小版本不追」。远程现存：`main` + 4 个 dependabot 小版本分支

#### T142: 计费模式——按量计费 / 订阅套餐（P1，用户需求）

- 目标：当前成本按 token × 单价计算，对订阅套餐（智谱 Coding Plan / OpenCode Go / Command Code Goat 等「付月费」的套餐）没有意义——用户主要使用此类渠道，仅 DeepSeek 官方为真实按量充值。给渠道增加「订阅套餐」标记：按量渠道保持 token × 单价记成本；套餐渠道**不算钱、不配额度、不记剩余**（各家计量口径不同，近似值不如不记），只统计 token 用量，成本报表与「未记录成本」计数均不计入
- 验收标准：① 渠道新增 `billing_mode`（`pay_as_you_go` 默认 / `subscription`），表单在自定义模式提供「订阅套餐」开关，预设模式由预设决定（`bigmodel-coding` / `zai-coding` / `opencode-go` / `command-code-goat` 默认订阅，其余默认按量）；② 套餐渠道的请求日志 `cost_status = "subscription"`、`cost_micros = 0`、`price_source = ""`；③ 用量页成本汇总（总额 / 趋势 / 按渠道 / 按模型）只算按量渠道；`unknown_cost_requests` 不计套餐请求；④ 用量页新增「订阅套餐用量」表：按套餐渠道列出区间内输入 / 输出 / 缓存读 token 与请求数，无金额；⑤ 日志详情对套餐请求显示「订阅套餐，不计成本」而非「未记录」；⑥ 配置导出 / 导入含 `billing_mode`；⑦ 现有按量路径行为零变化（`cost_status` / 金额 / 来源不变）
- 边界：不配月费 / 额度，不记剩余；不改变 usage 记录与令牌额度治理（令牌额度按 token 扣，与计费模式无关）；历史日志 `cost_status` 不迁移（旧套餐请求仍是 `unpriced`，仅新请求生效）；不发布版本
- 阻塞项：无；类型：—；重启条件：—；复查日期：—
- 状态：done
- 进度（只追加新行，不修改旧行）：
  - 2026-12-01 计划 建卡：方向已由用户确认——区分按量 / 套餐两种计费模式；月费与额度在渠道级配置（非预设内置）；与 T141 分离、预设先行。细节（字段、折算口径、报表展示）待 T141 完成后单独规划
  - 2026-12-01 计划 范围收窄（用户决策）：原计划「月费 / 额度 / 折算 / 剩余」全部砍掉——套餐额度计量口径各平台不同（Goat 按 credits `$20/5h · $50/7d · $100/月`，智谱 Coding Plan 按次数 / token 包），统一成美元等值只能是近似；用户明确「套餐类就不计还剩多少」，故套餐渠道只记 token 用量、不出金额。实现落点：`store.Channel.BillingMode` 新列 → `relay.requestCost` 对套餐渠道直接返回 `subscription` → `usage.report` 成本维度加 `billing_mode` 过滤、新增套餐用量聚合 → 前端表单 / 用量页 / 日志详情同步
  - 2026-12-01 执行 后端：`store.Channel.BillingMode`（`pay_as_you_go` 默认 / `subscription`，`IsSubscription()` 空值视为按量）+ `UsageDaily.SubscriptionRequests`；`relay.hitRecord.subscription` 由 `recordHit` 从渠道快照记录（唯一集中点，所有协议入口共用），`requestCost` 对套餐渠道在 usage 存在性判断之后直接返回 `subscription`（`no_usage` 仍优先——上游没给 usage 是更基础的事实）；聚合 SQL 的 `unknown_cost_requests` 排除 `subscription`（原 `NOT IN` 会把它算成「未记录」）并新增 `SUM(cost_status='subscription')`；`Report` 全部维度加 `SubscriptionRequests`，新增 `SubscriptionRows`（`subscription_requests > 0` 的渠道，`dimensionRows` 加 `limit` 参数、0 = 不截断，避免套餐渠道落在 Top 10 之外）；`channelReq.BillingMode` 校验 + DTO / 列级更新 / 配置导入导出同步。测试：`relay/t142_subscription_cost_test.go`（套餐渠道有默认价也不记成本、usage 照记；按量渠道 `priced` 7 micros 不变）、`usage/t142_subscription_test.go`（2 套餐 + 1 按量：`subscription=2 / priced=1 / unknown=0 / cost=9 / tokens_in=31`，`SubscriptionRows` 带渠道名）、`admin/t142_billing_mode_test.go`（非法值 400、默认值、落库、PUT 保留 / 改回）
  - 2026-12-01 执行 前端：`Channel.billing_mode` 与四个 `subscription_requests?: number`（可选，兼容旧响应）；`ChannelPreset.subscription`，`bigmodel-coding` / `zai-coding` / `opencode-go` / `command-code-goat` 为 true；表单 schema `subscription: z.boolean()`，`applyPreset` 写入，提交映射为 `billing_mode`；预设模式协议行显示「订阅套餐」徽标，自定义模式在 Messages 路径之后提供 `SettingRow` 开关；用量页成本 KPI 提示追加「不含 N 条套餐请求」且 `costKnown` 把套餐请求视为已知，新增 `SubscriptionCard`（渠道 / 请求 / 输入 / 输出 / 缓存，无金额，含说明文案）；`fmtRequestCost('subscription')` → 「订阅套餐」，日志详情 `Alert` 显示「钱已付、不按 token 计成本，用量已记录」。i18n zh / en 各 +7 键。单测 `channelPresets.test.ts` +1（仅四个套餐预设默认订阅）8/8
  - 2026-12-01 验证 门禁：`go build` / `go vet` / `gofmt` / `go test ./internal/{usage,relay,admin,store}` 全过；web `tsc -b` 0 错、eslint 0 告警、prettier ✓、unit 29 + UI 148（全量并行两次分别 3 例 / 1 例日志页用例 flaky——`logsPage` 筛选 URL、`channelsAndLogsBehavior` 区间日历、`logsPage` 状态筛选——单文件 / 组合跑 15/15 通过，与 T141 / T143 同一集合，T144 处理）、`make build-web` 通过。端到端（18787 + mock 上游 18790）：建套餐渠道 `plan-e2e`（`billing_mode=subscription` 落库）→ 打 2 条请求 `cost_status=subscription / cost_micros=0 / tokens 100/40`，按量渠道 `mock` 同请求 `priced / 390 micros`（行为不变）；聚合后 `usage/report`：`requests=5 cost=$0.00039 priced=1 unpriced=2 subscription=2 unknown=0`，`subscription_rows=[plan-e2e: 2 req, 200/80]`；内置浏览器：用量页成本 KPI `$0.020459 · 447 条未计价 · 不含 2 条套餐请求`，「订阅套餐用量」表 `plan-e2e | 2 | 200 | 80 | 0`，日志列表成本列显示「订阅套餐」；新建抽屉选 Z.ai Coding 预设协议行显示「订阅套餐」徽标，切自定义后开关默认开启并带说明。验证渠道已删除。`9c7ffb6` `e23f1e6`

#### T74v: 复验 macOS cgo CI（P0，待外部环境）

- 目标：在可用 GitHub hosted macOS runner 上执行 `CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build ./internal/desktop/ ./cmd/evergate/`
- 验收标准：CI `macOS cgo build (no release)` job 实际分配到 runner 并全绿；若失败，记录编译日志并修复
- 边界：只复验 macOS cgo 编译；不发布 DMG，不新增业务能力；编译缺陷若需改代码则另建修复卡
- 阻塞项：当前私有仓库的 `macos-14` job 在 runner 分配前被 GitHub 取消；类型：外部（hosted macOS runner/额度）；重启条件：Actions 账单或配额恢复后设置仓库变量 `ENABLE_MACOS_CI=true`；复查日期：2026-12-15
- 状态：planned
- 进度：
  - 2026-11-24 计划 由 T74 拆出；Linux race、安全与构建已通过，仅 macOS cgo 环境待复验

#### T49v: 复验 Windows 托盘 DPI 截图矩阵（P3，待人工复验）

- 目标：补齐 T49 剩余的人工复验项
- 验收标准：在 Windows 100% / 125% / 150% / 200% 缩放及两台不同 DPI 显示器间移动/重启后，托盘与 TrackPopupMenu 菜单文字、行高、圆角保持原生清晰；记录截图尺寸与实际 DPI
- 边界：只复验原生托盘菜单 DPI；不检查 Logo 资源矩阵（由 T52v 负责），发现实现缺陷另建修复卡
- 阻塞项：需实际切换系统缩放与显示器拓扑；类型：待复验；重启条件：具备多 DPI 环境；复查日期 2027-01-15
- 状态：planned
- 进度：
  - 2026-11-24 计划 由 T49 拆出

#### T52v: 复验 Windows 托盘 Logo 多 DPI 矩阵（P3，待人工复验）

- 目标：补齐 T52 剩余的人工复验项
- 验收标准：100% / 125% / 150% / 200% 与混合 DPI 下托盘 Logo 大小清晰、不模糊；右键菜单仍为原生 TrackPopupMenu；单实例与退出/重启行为不变
- 边界：只复验托盘 Logo 多 DPI 清晰度与既有行为；不调整菜单文案或业务功能，发现实现缺陷另建修复卡
- 阻塞项：需实际切换系统缩放与显示器拓扑；类型：待复验；重启条件：具备多 DPI 环境；复查日期 2027-01-15
- 状态：planned
- 进度：
  - 2026-11-24 计划 由 T52 拆出

### 受阻 / 延后

#### T48: 统一发版产物与桌面安装体验（P3，用户指令）

- 目标：统一 Windows/macOS/Linux 的公开交付形态和安装体验；Windows/macOS 各只提供一个安装器，安装后均为托盘/菜单栏桌面应用；Linux/Docker 提供一个无托盘 tar.gz；公开产物采用统一机器友好命名
- 已确认决策：
  1. 公开命名统一为 `evergate_<version>_<os>_<arch>[_setup].<ext>`；版本不带 `v`，系统使用 `windows/macos/linux`，架构使用 `amd64/arm64`；Windows 为 `evergate_X.Y.Z_windows_amd64_setup.exe`，macOS 为 `evergate_X.Y.Z_macos_arm64_setup.<pkg|dmg>`，Linux 为 `evergate_X.Y.Z_linux_amd64.tar.gz`，校验文件为 `evergate_X.Y.Z_checksums.txt`
  2. Windows/macOS 安装流程一致：欢迎/许可 → 检测新装或升级 → 可选登录自启 → 安装进度 → 可选立即启动；不提供程序目录、存储模式、配置目录或数据目录选择
  3. 程序位置固定：Windows `%LOCALAPPDATA%\Programs\EverGate`；macOS `~/Applications/EverGate.app`
  4. 配置与数据固定同一根目录：Windows `%LOCALAPPDATA%\EverGate`；macOS `~/Library/Application Support/EverGate`，内部为 `evergate.yml` 与 `data/evergate.db`
  5. 不兼容旧安装器及其自定义配置/数据路径；标准安装器只使用固定路径，安装或升级不得覆盖、删除已有配置与数据库
  6. 高级用户仍可通过 CLI `-config` 或 `EVERGATE_CONFIG` 覆盖，不进入安装器 UI
  7. 首批标准安装器之前的开发版本不作为自动更新兼容目标；允许用户手动安装一次标准版本完成迁移，不为旧更新器永久保留裸二进制资产
- 验收标准：
  1. Windows/macOS 安装器均只有上述五个用户步骤，无目录选择页；两端自启动默认关闭、完成后启动默认开启
  2. macOS 产出带原生菜单栏状态图标的 `EverGate.app`，不显示 Dock 图标；菜单提供打开管理台、打开日志、重启和退出；保持单实例
  3. Windows 安装器继续提供现有托盘功能；macOS 安装器完成后方可删除公开裸 macOS 二进制与 Windows console 的推荐下载入口
  4. Linux 只提供无托盘 `evergate_X.Y.Z_linux_amd64.tar.gz`，解压后包含可执行 `evergate`、LICENSE 与 README，可直接运行或放入 Docker 镜像
  5. 公开 GitHub Release 只提供 Windows/macOS 安装器、Linux tar.gz 与 checksums，不再发布平台裸二进制；npm 四包仍作为独立安装渠道发布，但不作为 GitHub 更新回退资产
  6. checksums 覆盖所有公开资产；发布门禁校验命名、包内版本、安装流程文档和四类公开产物，不再同时推荐旧命名
  7. macOS 安装器和 `.app` 必须完成 Developer ID 签名与 notarization；无签名/公证凭据时如实标记 blocked，不得宣称可直接分发
  8. 发布前完成 Windows/macOS 安装、升级保留数据、自启动、托盘交互、单实例、Linux tar.gz 解压运行与 Docker 使用验证
- 边界：本轮不改变业务 API/DB/schema；不回改已发布 v0.2.0 资产；不提供 Windows/macOS 便携版或跨平台二进制；macOS 首版仅支持 arm64，不含 Intel/Universal；不静默迁移旧安装器数据
- 阻塞项：macOS App/安装器签名与公证未就绪；类型：外部；重启条件：凭据可用且设置 `ENABLE_MACOS_INSTALLER=true`；复查日期：2027-01-15
- 状态：deferred
- 进度（只追加新行，不修改旧行）：
  - 2026-11-17 计划 用户确认统一公开产物与 Windows/macOS 安装流程；建卡待排期
  - 2026-11-17 决策 程序安装位置、配置位置和数据位置均固定，不在安装器提供路径选择；仅保留升级兼容和 CLI 高级覆盖
  - 2026-11-17 决策 用户确认当前仅自用，不需要兼容既有安装版本的自动更新链路；标准安装器发布后允许手动安装一次迁移，公开 Release 删除裸二进制
  - 2026-11-17 修正 用户确认忽略本机旧安装版本，按标准方案直接切换固定路径；卡面移除旧自定义路径升级保留要求，仅保留数据不覆盖
  - 2026-11-17 执行 开始实现标准产物、Windows/macOS 安装流程与 Linux tar.gz
  - 2026-11-17 执行 公开产物改为版本化 `evergate_<version>_<os>_<arch>[_setup].<ext>`；Release 只产出 Windows setup、macOS setup.dmg、Linux tar.gz 与 checksums；npm 四包继续独立发布，但不再作为 GitHub 裸二进制回退
  - 2026-11-17 执行 Windows 安装器改为固定程序/配置/数据路径，五段式流程包含安装状态、自启动、进度与完成后启动；macOS 新增菜单栏 App、自定义安装器 App、`.dmg` 打包、Developer ID/notarization 门禁与 LaunchAgent
  - 2026-11-17 验证 Windows 安装器已在临时隔离路径完成首次安装、升级保留 config/database、自启动默认关闭/按需启用、单实例、启动失败提示、静默卸载保留数据；GUI 子系统=2 且含 Per-Monitor V2 manifest
  - 2026-11-17 验证 Linux tar.gz 包含 `evergate`、`LICENSE`、`README.md`；Go 单元测试、前端构建、三平台构建、actionlint 与 shell/PowerShell 语法检查通过
  - 2026-11-17 阻塞 macOS App/安装器尚未在 macOS 主机构建、签名、公证和安装冒烟；仓库缺少 Developer ID 证书与 Apple notarization secrets，无法在本机 Windows 环境完成该验收
  - 2026-11-24 决策 转 deferred。阻塞项：macOS App/安装器签名与公证；类型：外部（需 Apple Developer Program 与 6 个签名/公证 Secrets）；重启条件：凭据可用并设置仓库变量 ENABLE_MACOS_INSTALLER=true；复查日期 2027-01-15。Windows/Linux 产物已随 v0.3.0+ 发布，不受本卡阻塞

### 最近完成 / 已取消

> 本批次已 done 的卡（T103–T116）已归档到 [docs/archive/P6.md](./docs/archive/P6.md)；主文件只保留非 done 卡。
> P7：T117 已 done，归档到 [docs/archive/P7.md](./docs/archive/P7.md)；主文件只保留非 done 卡。

## 归档索引

- [P0 归档任务卡](./docs/archive/P0.md) · [P1](./docs/archive/P1.md) · [P2](./docs/archive/P2.md) · [P3](./docs/archive/P3.md)
- [P4：T73–T80 三视角改进批次](./docs/archive/P4.md)与 [T81–T84 文档分层复审 / v0.6.0 发布收尾](./docs/archive/P4.md)（done）
- [P5：T88–T102 体验审查修复与预设/价格/目录/首启，含 T95 发布 v0.7.0](./docs/archive/P5.md)（done）
- [P6：T103–T116 代码质量审查整改与交互打磨（done）](./docs/archive/P6.md)
- [P7：T117–T137 第二次审查整改、组件化迁移、性能、抽屉 / Markdown / 侧栏 / 动效、拖拽 / CodeMirror / URL 状态、工程基建与 i18n（批次进行中，done 卡随时归档于此）](./docs/archive/P7.md)
