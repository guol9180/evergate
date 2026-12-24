# 更新日志

发版描述自动取自本文件：工作流按 `## <tag>` 提取对应段落作为 GitHub Release 正文（T7b 约定）。

## v0.19.2

- 本版本为 `v0.19.2` 正式版（CommandCode 会话头修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **修复 CommandCode `Missing session ID`**：CommandCode 预设的 Chat Completions / Responses / Anthropic Messages 推理请求现在自动携带 `CommandCode-Session-Id`；优先复用 Claude Code、Codex、OpenCode 等客户端已发送的会话头，缺失时生成只在当前下游请求内稳定的回退值，换 key、换渠道及 Responses→Chat 同请求回退时保持不变
- 会话值只允许可打印 ASCII、最多 256 字节，不写入请求日志；非 CommandCode 渠道不会收到该头；客户端显式发送 `x-cmd-zdr: 1` 时原样转发
- **CommandCode Responses 兼容边界**：OpenAI 与开放模型支持原生 `/responses`，Claude 模型继续使用 Messages profile；工具数组原生透传，远程 MCP 工具由上游拒绝；仅无状态请求遇 `unsupported_input_item` 时对当前请求回退 Chat，有状态请求保留上游错误
- 开发链路：openapi 0.19.2（无下游契约变更）；公开资产继续只发布 Windows/Linux 安装包与 `checksums.txt`，macOS 只保留 npm 平台包

## v0.19.1

- 本版本为 `v0.19.1` 正式版（请求体边界修复 → PATCH），替代尚未完成最终校验的 v0.19.0，发布到 npm `latest` 与 GitHub Latest
- **按协议使用官方请求体上限**：OpenAI Chat Completions / Responses 为 512MB、Anthropic Messages / count_tokens 为 128MB、Gemini 为 100MB；不再用统一的 16MB 限制提前拒绝官方允许的请求
- 超限仍在上游调用前返回稳定的 `413 request_too_large` OpenAI 错误信封，并报告对应协议的实际上限
- npm 包名保持不变：主包 `@heguoliang/evergate`、平台包 `@heguoliang/evergate-win32-x64` / `-linux-amd64` / `-darwin-arm64`、更新包 `@heguoliang/evergate-updates`
- 开发链路：openapi 0.19.1（无下游契约变更）；公开资产使用短命名，只发布 Windows/Linux 安装资产；macOS 只保留 npm 平台包

## v0.19.0

- 本版本为 `v0.19.0` 正式版（运行时可靠性、管理台体验、性能门禁与更新恢复闭环 → MINOR），发布到 npm `latest` 与 GitHub Latest
- **请求热路径与可观测性**：大请求体只扫描顶层并原位补丁，未知字段字节保留；按渠道 key 快照、100-key 批量统计落库、缓存 AES-GCM 解密器、无代理 Transport 复用、调度锁收敛、SSE 字节视图与禁用态 tracing 零分配均已有可复跑基准和回归测试
- **管理台稳定性与可访问性**：查询变更会中止过期请求，配置 / 目录 / 报表 / 实时数据使用独立 staleTime；Channels / Logs 超大页面拆出表单与详情；补齐登录、首启、渠道、令牌、设置、Playground 的键盘流程、焦点归还、慢 API 与 CLS 审计
- **桌面交互**：侧栏主题改为单击循环「浅色 → 深色 → 跟随系统」；托盘左键与键盘选择直接打开管理台，右键菜单固定为「打开管理台 / 打开数据目录 / 打开配置文件 / 重启 / 退出」
- **协议与负载门禁**：CI 固化 Chat Completions / Responses / Anthropic Messages / Gemini 真实 HTTP 成功、4xx、5xx、超时、首帧后中断矩阵，并运行 64 并发本地负载 smoke 与精确日志计数
- **安装与更新恢复**：Windows 安装器冒烟改用隔离 AppId / 注册表 / 数据根与非 8787 随机端口；更新任务在下载、校验、重启各阶段终态明确，重启失败可重试并把启动参数持久化到 SQLite 以跨进程恢复
- **性能量化**：1MB 请求体改写约 0.95ms、解析约 0.74ms（387B/9 allocs）、cached 改写 27ns/0 allocs；100-key 批量落库约 5.63ms，较逐 key 快 6.05 倍且分配少 84.3%；1MB 本地 HTTP 端到端约 9.48ms。完整口径与边界见 `docs/research/T216-hotspot-review.md`
- 开发链路：openapi 0.19.0（无下游契约变更）；公开资产继续使用短命名和零付费 macOS `.zip` 分发

## v0.18.6

- 本版本为 `v0.18.6` 正式版（GitHub 账户改名迁移 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **GitHub 账户改名 `guol9180 → imhgl`（T213）**：仓库地址变为 `github.com/imhgl/evergate`。npm 五包（`@heguoliang/evergate`、三个平台子包、`evergate-updates`）的包元数据（Repository / Homepage / Bugs）、README 与启动脚本的下载提示全部指向新地址；内置更新检查的默认 GitHub API / Atom 地址改为新仓库（自定义 API 地址时的 Atom 推导同步）；macOS 安装器的兜底版权串同步。npm 侧五包的 Trusted Publisher 已重建为 `imhgl/evergate`，本版本即新连接的首次 OIDC 发布验证
- 注意：旧地址 `github.com/guol9180/evergate` 目前由 GitHub 重定向到新仓库，但不保证永久保留；书签与外部链接请改为 `imhgl/evergate`
- 开发链路：openapi 0.18.6（无下游契约变化）
## v0.18.5

- 本版本为 `v0.18.5` 正式版（修复 + 依赖 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **模型别名删除后确认弹窗未关闭（T210，用户报告）**：删除成功后「删除别名」确认框仍然打开，再点一次触发 404「模型别名不存在」——`remove` 的成功回调漏了关闭弹窗（令牌页 / 渠道页都有）。现在成功即关；目标已不存在（`alias_not_found`，别处已删 / 重复点击）时同样关闭并刷新列表，其它失败保留弹窗供重试
- **Drawer 桌面态补 `aria-modal`（T211，随 Dependabot #30 暴露的真实无障碍缺陷）**：jsdom 31.2 首次实现 `matchMedia`，测试里 Drawer 从 vaul 分支切到 Radix Sheet 分支，发现该分支的对话框没有 `aria-modal="true"`；现在显式声明，不改 shadcn 原语
- **依赖升级（Dependabot #28 / #30）**：`actions/upload-artifact` 6 → 7；web 16 个 minor/patch（`@hookform/resolvers`、`@tanstack/react-query`、`radix-ui` 1.8.4、`react-aria-components` 1.23.0、`react-hook-form` 7.93、`jsdom` 31.2、`prettier` 3.10.2、`typescript-eslint` 8.75 等）
- **Go 安全修复**：`golang.org/x/net` v0.60.0 → v0.64.0、Go 工具链 1.27.4 → 1.27.5，修复 GO-2026-7039 / 7049 / 7051 / 7052（http2），`govulncheck` 清零
- 开发链路：openapi 0.18.5（无下游契约变化）
## v0.18.4

- 本版本为 `v0.18.4` 正式版（修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **R→CC 桥接兼容严格校验的上游（T208）**：桥接把 Codex 的 Responses 请求转成 Chat Completions 时，「只带 tool_calls 的 assistant 消息」此前省略 `content`（OpenAI 接受缺省），但 command-code-goat 这类用 Zod 风格校验的上游会返回 `Invalid input` / `param: messages.N.content`。现在这类消息显式带 `content: ""`（OpenAI 同样接受），带正文的 assistant 消息不变。用途：原生 Responses 实现有缺陷的供应商（如 command-code-goat）可以通过「只绑 Chat 渠道 → 网关自动桥接」继续服务 Codex
- 开发链路：openapi 0.18.4（无下游契约变化）
## v0.18.3

- 本版本为 `v0.18.3` 正式版（修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **日志详情两处修正（T206，用户报告）**：
  - 重试轨迹里「复制错误原文」在熔断跳过 / 原生优先后移这类**只有分类、没有原文**的过程标记上复制出来是空串——现在没有原文的行不再显示复制按钮；有原文的行复制的就是完整 `error_message`
  - 2xx 成功请求上的结算标记（`usage_missing`「上游未返回 usage（未扣额度）」/ `usage_zero` / `quota_exceeded` / `client_disconnected_*`）此前渲染为红色「错误」块 + 英文原文，看起来像失败——现在改为中性「结算说明」：标题是本地化徽标文案，英文原文以等宽小字保留可复制。排查结论一并记录：这些标记只在响应送回客户端之后写入请求日志，不触发重试 / 熔断 / 会话亲和变化，不计入 Prometheus 错误，不产生告警，不影响 AI 正常使用
- 开发链路：openapi 0.18.3（无下游契约变化）
## v0.18.2

- 本版本为 `v0.18.2` 正式版（体验修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **请求日志详情按运维排障顺序重做（T204，用户报告）**：
  - 分区顺序改为 摘要 → 错误 → 重试轨迹 → 用量 → 请求上下文；上游 400 直通等场景顶层错误字段为空时，用最后一次真实尝试的错误兜底，「错误」节不再整段缺失（历史日志同样生效）
  - 错误正文与每次尝试的错误全文换行显示，超过 240 字折叠为 6 行可展开；每处都有「复制错误原文」复制全文，不再是鼠标悬停才看到的截断提示
  - 自动提取上游 `request_id` 单独展示并一键复制，便于找供应商工单
  - 失败请求 Token 一律显示「—」并提示「失败请求不结算 usage」，不再用 0 冒充已知值；熔断跳过 / 降级边界不再显示 `key #0`
  - 摘要带补「客户端」短名（如 `Codex Desktop/0.174.0-alpha.17`）；请求上下文补「发生时间」与「UTC」（可复制）便于与上游日志对时
  - 新增「复制诊断信息」：纯文本汇总编号 / UTC 时间 / 状态 / 模型链 / 渠道与 key / 令牌 / 客户端 / IP / 耗时 / Token / 错误分类与原文 / 逐次尝试，不含任何密钥，贴工单即用
- 开发链路：openapi 0.18.2（无下游契约变化）；T190 的 1 万行聚合性能预算用例改为显式开启（`EVERGATE_PERF_TESTS=1`），默认套件不再被开发机负载误红
## v0.18.1

- 本版本为 `v0.18.1` 正式版（修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **渠道表单供应商下拉修复（T202，用户报告）**：① 切换供应商后供应商下拉一直停在初始值（新建即 OpenAI、编辑自定义渠道时显示空白）——原因是切换只写了协议 profile 与地址、从不回写供应商字段，现在供应商与 profile 同步回写；② 以自定义方式（`preset_id` 为空，如用 OpenAI 兼容接入 MiniMax）建的渠道编辑时供应商显示空白——供应商下拉新增首项「自定义」，编辑时正确显示；从其它供应商切到「自定义」会同步把 profile 切为自定义并解锁名称 / 协议 / 调度字段。保存逻辑与预设数据不变
- 开发链路：openapi 0.18.1（无下游契约变化）
## v0.18.0

- 本版本为 `v0.18.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest
- **MiniMax 供应商预设（T200）**：「渠道管理」新增 MiniMax 四个供应商——国内（`api.minimax.cn`）与国际（`api.minimax.io`）两站，每站分「按量付费」与「M Plan 订阅」（订阅 key 走套餐额度，与按量付费 key 不通用）；每个供应商提供 Chat Completions / Responses / Anthropic Messages 三个单协议 profile，端点以官方文档（2026-12-07）为据并探测存在；占位模型 `MiniMax-M4` / `MiniMax-M3.1-Flash`。Anthropic 文案标注 M4 / M3.1-Flash 强制 thinking
- 开发链路：GitHub Actions 升到 Node 24 运行时（checkout v5 / setup-go v6 / upload-artifact v6 / gh-release v3 / gitleaks v3，T197）；jsdom 31 去除已弃用的 whatwg-encoding 传递依赖、audit 清零（T198）；ESLint 10 + react-hooks 7，jsx-a11y 滞后的 peer 范围用 npm overrides 定点过渡（T199），顺带清理调试台流解析里一处无用赋值；openapi 0.18.0（无下游契约变化）
## v0.17.0

- 本版本为 `v0.17.0` 正式版（修复 + 可解释性 → MINOR），发布到 npm `latest` 与 GitHub Latest
- **别名会话亲和按绑定优先级判断组边界（T194）**：别名候选的调度层级现在由绑定优先级表达（`router.Candidate.Priority`），会话亲和只在同一层级内提升候选——此前带 `X-Session-Id` 的客户端（如 OpenCode Go）在高绑定优先级渠道故障期间落到低优先级绑定后，同会话后续请求会被钉在低优先级绑定，即使高优先级已恢复；渠道路由的亲和语义不变
- **别名路由可解释性（T195）**：别名列表与弹窗的每个绑定行显示渠道协议徽标（Chat Completions / Responses / Anthropic Messages / Gemini，历史多协议渠道单独标注），页面提示「绑定按请求协议过滤、优先级数字越小越优先、Codex / Responses 客户端优先走 Responses 渠道的绑定」；Responses 请求因「原生优先」把非原生候选（如绑定优先级更高的 Chat 绑定）后移时，请求日志的重试轨迹先记一条「原生优先后移」（`native_preferred`）过程标记再记真正的尝试——不再出现「优先级 1 从未被尝试却没有任何解释」
- **根因说明**：用户报告「别名没走最高优先级」的实际原因是 Codex 发 Responses 请求、优先级 1 的绑定只挂在 Chat 协议渠道上，被原生优先后移；要让某供应商对 Codex 优先，用该供应商的 Responses 协议 profile 再建渠道并绑定（FAQ 新增问答）
- **文档修正**：FAQ「概览故障切换」段落移回错误码段落之后，并删除 v0.16.0 误带入的重复标题
- 开发链路：openapi 0.17.0（无下游契约变化）

## v0.16.0

- 本版本为 `v0.16.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest
- **客户端请求语料与协议契约自动化（T188）**：四协议「客户端请求」语料入库（Codex 0.173 真实请求 + Claude Code / OpenCode / Gemini 合成语料），同协议透传不变性与未知字段保留用例进 CI；OpenAI / Anthropic / Gemini 官方字段矩阵（附来源、版本、日期、许可证）校验合成 Response 与 usage 归一化，官方新增字段未登记时测试直接失败；新增 [客户端兼容矩阵](./docs/agents/客户端兼容矩阵.md)——只登记有证据的客户端 × 版本 × 协议 × 能力，Cursor / Cline 如实标「未验证」
- **合成 Response 缺省字段契约修复（T193）**：R→CC 回退合成的 Response 在请求省略字段时回显 `metadata: {}`、`tool_choice: "auto"`、`parallel_tool_calls: true`（此前为 `[]` / `null` / `null`，Go SDK 的 `map[string]string` 可能直接反序列化失败）；流式与非流式共用一处修复
- **令牌页按客户端复制完整配置 + 验证此令牌（T189）**：创建成功弹窗新增客户端选择器（OpenAI SDK Python / Node、Codex、Claude Code、Cursor、Cline、OpenCode、curl、环境变量），每种给出可直接粘贴的完整配置（`<model>` 替换为渠道模型名）；「验证此令牌」用这把令牌按所选客户端的协议真实调用一次下游入口，回显 HTTP 状态 / 耗时 / 命中模型 / Token 用量，失败给出可操作提示（401 / 无原生渠道 / 渠道耗尽 / 限流 / 无可见模型 / 无法连接）；验证请求在日志标为 `token_verify`（`X-EverGate-Source` 扩展头：不转发上游、不绕过令牌治理），日志列表与详情新增来源徽标
- **概览「故障切换」事实条（T190）**：切换次数 / 切换成功率 / 模型降级次数 / 上游错误类型 Top 5（今天），整卡下钻到请求日志新增的「仅看发生过切换」筛选（URL 参数 `switched=1`，导出与模型候选同口径）；口径写进 FAQ——无切换时成功率显示「—」而不是 100%
- **macOS 零签名分发路径可行性（T191，只出结论不出安装器）**：调研文档 `docs/research/2026-12-05-macOS-零签名分发可行性.md`（Homebrew formula / curl tar.gz / 浏览器下载 .app / npm 四选项 × Gatekeeper 预期）与真机验证脚本 `scripts/verify-macos-unsigned.sh`；CI macOS job（`ENABLE_MACOS_CI=true` 时）产出未签名验证 artifact（不进 Release）；实测结论待 Mac 真机回传
- **Windows 未签名文档替代**：FAQ 的 SmartScreen 条目补逐步操作与 `Get-FileHash` 校验命令
- 开发链路：openapi 0.16.0（登记 `X-EverGate-Source`；修正 Messages 描述为仅原生直连、无原生渠道返回 400 `messages_native_required`）

## v0.15.1

- 本版本为 `v0.15.1` 正式版（修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **修复新建 / 编辑别名弹窗关不掉（T184）**：表单一有改动（如选了渠道），点「取消」、Esc 或遮罩都无法关闭——确认框从未渲染，关闭动作进入「等待确认」却没有任何提示。现在有未保存改动时先弹「放弃未保存的更改？」确认，放弃后关闭、取消留在弹窗；无改动时直接关闭
- **CI 提速（T185）**：管理员密码的 bcrypt 哈希统一走 `store.HashAdminPassword`，测试包把开销降到最小——`internal/admin` 在 CI `-race` 下从 262s 降到秒级，质量门禁整体少约 4 分钟；生产默认开销不变
- **别名链路审计 P3 收口（T186）**：首启迁移跳过非法别名名时记一条 Warn 日志（之前静默跳过）；`upstream_model` 列声明与 ≤200 的校验对齐（SQLite 不强制长度，无表结构变化）；FAQ 新增「别名没有当前协议的绑定时会怎样」与「应用内更新后安装向导被取消了怎么办」

## v0.15.0

- 本版本为 `v0.15.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest；发布链路同时切换到 npm Trusted Publishing（OIDC，不再依赖长期 token）
- **日志错误码文案补全（T174）**：请求日志详情与重试轨迹里的错误类别不再出现原始代码——补齐令牌治理（`token_disabled` / `token_expired` / `rpm_limit_exceeded`…）、网关内部（`decrypt` / `responses_bridge`…）、配置与协议能力缺失（`*_native_required` / `all_channels_exhausted`…）和用量结算标记（`usage_missing`…）共 30 条中英文案；徽标按「谁来处理」配色（令牌 / 客户端 / 配置 → 警告，网关内部 → 错误，上游返回与过程标记 → 中性）。测试覆盖扩到转发层，新增未映射码会直接失败
- **用量页 URL 状态 + 概览下钻（T175）**：用量页筛选（时间范围 / 渠道 / 模型 / 令牌）写进 URL，刷新、分享、前进后退不丢；概览「今日请求 / 成功率 / 今日 Token」三张卡可点到用量页的「今天」；用量分布表每行可「查看日志」下钻到对应筛选；首启引导增加数据位置与备份提示（请勿丢失含 `master_key` 的 `evergate.yml`）
- **卸载前备份（T176）**：Windows 安装器卸载选择删除数据时，会再问一次「是否先把数据库与配置备份到桌面」；备份 `evergate.db`（含残留 WAL / SHM）与 `evergate.yml` 到 `桌面\EverGate-backup\<时间>\` 后再删除，备份失败则保留数据目录；静默卸载行为不变
- **模型别名可达性（T179）**：调试台模型候选包含启用别名，并按所选协议过滤（只绑 Messages 渠道的别名不会出现在 Chat 候选里）；令牌白名单的模型目录并入启用别名并标注绑定渠道 / 上游名与停用状态，与下游 `/v1/models` 一致
- **模型别名绑定维护（T180）**：删除渠道时级联清理该渠道的别名绑定，不再留下悬空行；编辑别名时原样保留的「渠道已停用」绑定不再阻塞保存（新增或改动的绑定仍严格校验）；修复用 `enabled:false` 创建别名、导入停用渠道 / 停用别名时被 GORM 列默认值改回启用的问题；零绑定别名的列表返回空数组
- **托盘优雅退出（T181）**：应用运行中手动运行安装器 / 卸载时，Windows Restart Manager 发来的关闭请求现在会走优雅排空退出，不再只销毁托盘图标留下占用端口与程序的孤儿进程
- **自更新兜底（T182）**：排空后启动新进程失败时先重新拉起当前版本并弹窗说明（含安装包路径），不再「应用消失、无安装器、无提示」；启动时清理系统临时目录中残留超过一天的自更新安装包
- 开发链路：`release.yml` 在 Trusted Publishing 模式下先把 npm CLI 升级到官方要求的 ≥ 11.5.1
## v0.14.0

- 本版本为 `v0.14.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest
- **别名绑定按渠道模型列表挑选上游模型（T171）**：新建或编辑模型别名时，绑定行选定渠道后，「上游模型」不再需要手填，直接从该渠道已保存的模型列表中挑选。列表项按渠道的模型映射反查为真实上游名写入绑定（有映射的项显示「对外名 → 上游名」，多个对外名映射到同一上游时只列一次）；未选渠道时该字段不可编辑并提示先选渠道；渠道尚未保存模型或已被删除时退化为手填。编辑既有别名时，当前上游名不在渠道列表中也会保留为可选项，不会被静默清空；切换渠道后若原上游模型不在新渠道的列表中则自动清空，避免把旧渠道的模型误绑到新渠道
- 修复下拉选择器在有 placeholder 但没有「全部」选项时显示为空白的问题（别名页的渠道 / 上游模型下拉此前不显示提示文字）
## v0.13.0

- 本版本为 `v0.13.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest；包含渠道×模型熔断、模型别名层、协议层收敛与单协议渠道四项
- **渠道×模型熔断（T157）**：此前网络错误与 5xx 按上游 key 记账，单模型故障会冷却整把 key、牵连同渠道其他模型。现改为按 `(渠道, 上游模型)` 维度熔断：连续失败达阈值后只开路该组合（基础 60s，半开失败翻倍、封顶 30 分钟），到期放行 1 个半开探测；`401` / `403` / `429` 仍只驱动 key 状态机，`5xx` / `model_not_found` 只驱动熔断器。系统设置新增「模型熔断阈值」「模型熔断基础时长」并热生效；渠道详情展示每模型熔断状态，重试轨迹标注 `model_breaker_open`，只有全部模型开路时渠道才降为 degraded
- **模型别名层（T158）**：把「对外模型名 → 上游模型名」从每渠道各写一份的 `model_mapping` 提升为系统级别名注册表。一个别名可绑定多个 (渠道, 上游名, 优先级, 权重)，某组合熔断时自动切下一个；令牌白名单按别名名授权；`/v1/models` 别名在前、与渠道同名模型去重；日志同时记录 `model`（对外名）与 `upstream_model`。首次启动把既有 `model_mapping` 中「上游名 ≠ 对外名」的项幂等归并为别名绑定。管理台新增「模型别名」页，渠道表单中已被别名取代的映射标灰提示「仅作兜底」。配置导入导出升到 v2 新增 `model_aliases` 段，v1 配置仍可导入
- **协议层收敛（T167）**：跨协议转换只保留 Responses → Chat Completions 的受控回退。移除 Anthropic Messages / Gemini 与 Chat Completions 之间的双向桥接（含工具配对、图片映射、流式事件转换）；`/v1/messages` 与 Gemini 入口只路由到声明了对应原生能力的渠道，没有原生渠道时返回稳定错误码 `messages_native_required` / `gemini_native_required`，不再把请求转换成 Chat。依赖 Claude Code 指向非 Claude 模型等桥接用法的用户，需改用提供 Anthropic Messages 原生端点的上游
- **一渠道一协议与协议 profile 预设（T170）**：每个渠道只绑定一个原生协议、一个协议基础地址和一套模型；供应商预设按官方原生协议拆成多个 profile（如 DeepSeek 提供 Chat Completions / Responses / Anthropic Messages 三个 profile），新建渠道时选供应商 → 选 profile → 自动填入协议、地址与推荐模型，同一供应商需要多个协议时创建多个渠道。Chat 请求只调度 Chat 渠道，Responses 优先原生渠道、无候选时才回退 Chat，别名绑定与 `/v1/models`（含 Anthropic / Gemini 形态）均按请求协议过滤。**升级兼容**：升级前创建的多协议渠道不会被删除或改写，渠道页标记「历史多协议渠道」并保留原调度行为；编辑该渠道时必须先选定一个协议再保存，其他协议请按对应 profile 另行创建独立渠道。配置导入导出带 `protocol` 字段，旧配置里的多协议渠道按历史形态原样导入
- 管理台：渠道表单改为「供应商 → 协议 profile」两级选择，自定义渠道协议四选一；渠道列表类型列显示单一协议徽标；预设说明按 profile 拆分并如实标注能力边界
## v0.12.2

- 本版本为 `v0.12.2` 正式版（修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **修复原生 Responses 部分实现导致的 `unsupported_input_item`（T165）**：部分上游（如 Command Code）声明了 Responses 能力，但其 Responses 只接受 message / function_call / function_call_output / reasoning，遇到 `custom_tool_call` / `local_shell_call` 等历史项会返回 `unsupported_input_item`。此前网关优先原生透传，T164 的 Chat 桥接修复不生效。现在仍**优先尝试原生**；仅当上游明确拒绝当前请求的 input item 时，同一渠道、同一请求改用 Chat 桥接重试一次。不做渠道级永久降级，`previous_response_id` / `store=true` / `background=true` 等需要原生状态的请求不回退，保留上游明确错误
- 发布说明：v0.12.1 的 `@heguoliang/evergate-win32-x64@0.12.1` 卡在 npm registry 异步处理（元数据未落盘、tarball 404、重发 409），本版本以新的 0.12.2 版本号重新发布全部五个 npm 包，Windows 用户请使用 0.12.2（或 GitHub 安装器）

## v0.12.1

- 本版本为 `v0.12.1` 正式版（修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- **协议层契约修复（T164，基于 T163 全量审计）**：
  - Responses 合成对象（非流式与流式 `response.created` / `completed` / `failed`）补齐官方 `Response` 全部必填字段（`instructions` / `tools` / `tool_choice` / `parallel_tool_calls` / `metadata` / `temperature` / `top_p` / `incomplete_details` / `access_programs` 等），`created_at` 不再为 0，`response.id` 在 created / completed 间保持稳定
  - R→CC：`text.format` 映射为 Chat `response_format`（json_schema / json_object）；assistant 历史里的 `refusal` 内容块保留为文本、`summary_text` 跳过；`local_shell` / `shell` / `apply_patch` 客户端工具映射为 function 并在响应侧还原为对应 item 类型；`local_shell_call` / `shell_call` / `apply_patch_call` 历史按 call_id 配对；`mcp_*` / 服务端内置工具历史记录跳过而非 400
  - M→CC：`thinking.type=disabled` 放行（`enabled` 仍 400）；`top_k` / `container` 跳过，`output_format` 映射为 `response_format`；`tool_result.is_error` 加 `[tool error]` 标记；`server_tool_use` / `web_search_tool_result` / `search_result` 映射为工具调用与 tool 消息
  - G→CC：`executableCode` / `codeExecutionResult` 映射为 `code_execution` 工具调用与结果；`responseMimeType` / `responseSchema` 映射为 `response_format`；`cachedContent` / `labels` 跳过
  - 出站：Chat `refusal` 映射为 Messages `stop_reason=refusal`、Responses `refusal` 内容块、Gemini `finishReason=SAFETY`；上游返回多 choices 时显式报错，不再静默取第一个
  - 文案：无法桥接的内置工具 / 内容块统一提示「route this model to a channel with native … support」
- **修复跨协议工具消息配对（T161）**：Codex 经 Command Code 等 Chat 上游调用工具时，历史里的 MCP 工具输出可能只有名称、没有 `call_id`；此前桥接成 `{"role":"tool"}` 时省略 `tool_call_id`，严格校验的上游会返回 400 `Invalid input: expected string, received undefined`（`param=messages.N.tool_call_id`）。现在三条入站桥接统一保证：assistant `tool_calls[].id` 非空且唯一，每条 `role=tool` 都带非空 `tool_call_id` 且能匹配前文调用；孤立工具输出按名称自动补一条配对的 assistant tool_call。Responses、Messages、Gemini 缺失工具 id 的场景均已覆盖
- **响应侧对齐**：Chat 上游 `tool_calls[].id` 缺失时生成稳定的 `call_eg_N`，`response.output_item.added` / 参数 delta / `output_item.done` 全程一致，多个同名调用不再共享 item id；Responses 流式 `response.created` 之后不再被上游 chunk id 覆盖 `response.id`，避免 created / completed 事件 id 不一致；Chat→Anthropic 的 `tool_use` id 改为按调用序号唯一

## v0.12.0

- 本版本为 `v0.12.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest；包含系统级出站代理与 Codex 适配度对齐两项
- **系统级出站代理（T156）**：系统设置新增「网络代理」卡片，支持 http / https / socks5（可带用户名密码）与例外列表，保存后所有出站请求热生效，关闭即直连；覆盖 relay 上游请求、健康探测、模型目录同步与拉取、更新检查与自更新下载、告警 Webhook、遥测导出；默认不读取 `HTTP_PROXY` / `HTTPS_PROXY` 环境变量；代理地址与凭据加密存储，管理台永不回显密码，留空保存沿用旧密码；「测试连接」以表单当前值探测并可显示状态码与耗时。管理 API：`GET/PUT /admin/api/system/proxy`、`POST /admin/api/system/proxy/test`，审计动作 `proxy.update`
- **Codex 适配度对齐（T159）**：以 Codex 0.173 真实请求为基准，Responses → Chat Completions 桥接不再因客户端新增顶层字段直接 400（改为记录 warn 后跳过），并补齐 `stream_options.include_usage` 映射、`local_shell_call` / `shell_call` 历史回传桥接、`item_reference` / 审批 / `ghost_*` 等内部 item 跳过；真实请求 fixture 入库并纳入回归测试
- 依赖：`golang.org/x/net` 由间接依赖提升为直接依赖（socks5 代理握手）

## v0.11.1

- 本版本为 `v0.11.1` 正式版（修复 → PATCH），发布到 npm `latest` 与 GitHub Latest
- 修复 Codex 调用报 `unsupported Responses tool type "tool_search"`：新版 Codex 在 Responses 请求里声明 OpenAI 内置的 `tool_search` 元工具，路由到 Chat Completions 渠道时被兜底分支拒绝。现在与「非 external 的 `web_search`」一致地跳过该元工具（被搜索的 function 工具仍逐个传给上游，模型直接调用即可），历史中的 `tool_search_call` / `tool_search_output` / `web_search_call` 记录同样跳过且不影响 `function_call` / 输出配对；`web_search` 的 `external_web_access=true` 仍显式 400
- 发版流水线提速（v0.11.0 实测 tag → 资产就绪 17m13s）：tag 对应 commit 已有绿色 `ci.yml` 运行时跳过 release 内整套重复质量门禁（查不到则回退完整门禁）；GitHub Release 提前创建，Linux 资产与 Windows 安装器并行上传；npm registry 元数据等待改为有界 120s 且超时降级为警告（`npm publish` 与 `dist-tag add` 已成功，元数据滞后属 registry 侧；v0.11.0 的两次「假失败」均源于此）
- 依赖升级：lucide-react 0.468 → 0.577、typescript-eslint 8.73 → 8.74、vite 6.4.5 → 6.4.6、actions/setup-node 4 → 6
- dependabot 治理：minor + patch 按生态分组为每周一个 PR，major 仍单独开 PR；开启仓库「合并后自动删除 head 分支」

## v0.11.0

- 本版本为 `v0.11.0` 正式版（新增功能 + 破坏性变更 → MINOR），发布到 npm `latest` 与 GitHub Latest；核心变化是**退役费用统计功能**并把用量页 / 概览页改造为「AI 调用用量账本」（T150）
- **用量统计页重构**：导航与标题从「用量成本」改为「用量统计 / Usage」；页面结构变为「筛选 → 4 个指标（请求数 · 成功率 · Token 总量 · 首 Token 平均延迟）→ 日趋势（默认 Token，可切请求数 / 首 Token 延迟）→ 单一用量分布表（按渠道 / 模型 / 令牌切换，列为名称 / 请求数 / 成功率 / 输入 / 输出 / 缓存读 / 平均每请求 Token / 首 Token 均值·P50）」。Token 总量 = 输入 + 输出；平均每请求 = Token 总量 ÷ 请求数；首 Token 均值按小时样本数加权，只统计成功请求
- **usage 完整性提示**：有成功请求但上游未返回 usage 时，页面提示「有 N 条成功请求未返回 usage，Token 总量可能不完整」；若整个区间没有任何 usage，Token 总量显示「—」而不是 0。日志详情对同类请求显示中性的「上游未返回 usage」提示。不再出现「未计价 / 订阅套餐 / 成本未知 / 历史未记录成本」等文案
- **概览页**：KPI「P95 延迟」→「今日 Token」（后端 `/logs/stats` 新增 `tokens_in / tokens_out`）
- **退役费用统计（破坏性变更）**：删除价格管理 API（`/admin/api/usage/prices` 系列、`/channels/:id/prices/apply-preset`）、`model_prices` 表的读写、渠道「订阅套餐」计费模式（`billing_mode` 字段）、relay 热路径的 token × 单价计算、聚合表成本字段、配置导入导出中的 `price_default / price_overrides`、上游模型目录的 pricing 吸收。管理台不再出现任何 `$` 金额、价格表单或成本列。**升级注意**：依赖旧价格 API 的脚本会收到 404；旧配置文件含价格字段时导入静默忽略；数据库历史列不删除
- 侧栏菜单重排：运行概览 → 渠道管理 → 令牌管理 → 调试台 → 请求日志 → 用量统计 → 系统设置（配置 → 使用 → 观测 → 设置）
- 分段控件（SegmentedControl）子项改为按内容宽度分配，长标签（如「首 token 延迟」）不再被截断
- 修复：`errorCodes` 单测在 main 上误报 `not_found`（SPA 404 用 `c.JSON` 直写 code，不在 admin `fail()` 扫描范围）

## v0.10.0

- 本版本为 `v0.10.0` 正式版（新增功能 + 破坏性变更 → MINOR），发布到 npm `latest` 与 GitHub Latest；包含 v0.9.0 发版后的三项用户反馈调整（T148）
- **跨协议桥接支持图片输入**：此前同名协议透传（Chat→Chat / Responses→Responses / Messages→Messages / Gemini→Gemini）本就完整支持多模态，但跨协议桥接遇到图片会直接报错（如 `unsupported Responses content part type "input_image"`）。现在三条入站桥接统一转为 Chat Completions 的 `image_url` part：Responses `input_image`（`image_url` 字符串 / `file_id` / `detail`）、Anthropic Messages `image`（base64 → data URL、url 直取）、Gemini `inlineData` / `fileData`（http(s) 直取、其余按 `file_id:` 引用）；文本与图片按出现顺序保留。PDF / 文件、音频、视频与 assistant 历史里的图片在 Chat 中间格式无可等价形态，仍显式 400 不静默丢弃；响应侧三协议对上游 content 数组里的非文本 part 改为只取文本（与流式口径一致），不再让整请求失败
- **移除内置价格目录（破坏性变更）**：此前价格回退链为「渠道+模型覆盖 → 全局默认 → 随二进制内置的 catalog.json」，目录为手工整理（2025-06 快照，仅 4 家厂商少数模型），且上游 `/v1/models` 不含价格、业界无统一价格接口，无法自动获取。现整体下线：删除 `POST /admin/api/channels/:id/prices/apply-preset` 接口与 `GET /admin/api/usage/prices` 响应中的 `catalog` 字段；计价回退链收敛为「渠道+模型覆盖 → 全局默认 → 未计价」；管理台移除用量页「按预设查看」区块与「一键写入」按钮。**升级前若依赖内置目录计价的渠道，升级后将标记为未计价，请在管理台为相关渠道手工填写价格或设置全局默认**；历史请求日志中已写入的「预设价格」来源标注保留不变
- 供应商预设：移除「智谱 BigModel Coding」「Z.ai Coding」预设说明框中的地址警告提示（专用地址与套餐约束仍可在说明文字中看到）

## v0.9.0

- 本版本为 `v0.9.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest；包含 v0.8.0 发版后的产品调整批次（P8）：预设去重与接入 Command Code、渠道计费模式、设置页崩溃修复、测试与 CI 加固
- 供应商预设：每个供应商只保留一条标准协议预设——移除「DeepSeek（Anthropic 兼容）」「Kimi（Anthropic 兼容）」两个重复项，新增「Kimi（国际站）」（`api.moonshot.ai/v1`，账号与国内站独立）；智谱 Coding Plan 与 Z.ai Coding Plan 因 URL 不同继续并列
- 新增 Command Code（GOAT 套餐）预设：同一 Base URL `api.commandcode.ai/provider/v1` 同时支持 Chat Completions / Responses / Anthropic Messages，模型名带厂商前缀（保存后从上游拉取）；为此渠道新增「Messages 路径」字段（`messages_path`），第三方网关把 Messages 挂在非标准路径时可指定，Anthropic 官方路径行为不变；多协议网关的模型目录统一走 OpenAI 风格 `base + /models`
- 渠道计费模式：新增「订阅套餐」开关（`billing_mode = subscription`，Coding Plan / GOAT / OpenCode Go 等预设默认开启）。套餐渠道**不按 token 记成本、不配额度、不记剩余**（钱已付、各家额度口径不同），请求日志 `cost_status = subscription`、只统计用量；用量页成本汇总与「未记录成本」均不计入套餐请求，新增「订阅套餐用量」表按渠道列出 token 用量；成本 KPI 提示「不含 N 条套餐请求」；日志详情显示「订阅套餐」而非「未记录」
- 缺陷修复：v0.7.0 → v0.8.0 升级后设置页「先正常显示再闪成『这个页面渲染出错』」——旧版本把告警配置的空事件列表持久化为 `null`，读出时归一为空数组，前端对 null 入参安全（红绿验证：撤销修复可复现与真实环境一致的 `null.length` 堆栈）
- 工程加固：gitleaks-action 扫描 PR 显式传 `GITHUB_TOKEN`（修复所有 PR 的 Security job 必红）；日志页三个重交互 UI 用例修正多实例共用地址栏的结构问题，全量并行 10/10 通过；`cross-spawn` override 7.1.2 修复 critical advisory；dependabot 对 vite / eslint-plugin-react-hooks / lucide-react / typescript / jsdom / @eslint/js 的大版本加 ignore，需人工迁移时另建卡
- 依赖升级（dependabot）：actionlint 1.7.12、@types/react 19.3.3、react-router-dom 7.18.7、@lezer/highlight 1.2.5、@codemirror/language 6.13.1

## v0.8.0

- 本版本为 `v0.8.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest；包含 2026-11-26 代码质量审查整改（P6）与 2026-11-27 第二次全量审查整改、组件化迁移、性能与国际化（P7）两个批次
- 组件体系：管理台原语迁到 shadcn/ui（Radix 变体）+ TanStack Table + cmdk + React Aria + react-day-picker + vaul + streamdown + motion + number-flow；手写表格、模型多选、数字 / 日期输入、抽屉、调试台 Markdown 输出全部替换为成熟组件；侧栏改为可折叠 shadcn Sidebar（折叠按钮 / 边缘点击 / Ctrl+⌘+B，状态持久化）；调试台输出支持 Markdown、代码高亮、代码块与消息复制
- 新能力：渠道优先级与降级链候选可拖拽排序（dnd-kit；渠道拖拽后按 10 为步长重写优先级，新增 `POST /admin/api/channels/reorder`）；模型映射 JSON 与调试台上游请求体用 CodeMirror 编辑；日志筛选写入 URL，可分享、可前进后退（nuqs）；概览 KPI 数字滚动
- 国际化迁到 i18next（zh-CN / en 两份资源文件，键集一致由编译器保证），`<html lang>` 随语言切换；Prettier、eslint-plugin-jsx-a11y、@testing-library/user-event 进入门禁，UI 测试按被测对象命名
- 性能：全部页面路由级懒加载 + vendor 拆分，首屏壳层 384KB → 118KB gzip；调试台流式输出按帧合并渲染，长输出不再逐 token 重渲染整页；额度预检改用鉴权快照，去掉每请求一次的额度回查
- 交互打磨：设置页 / 降级链 / 告警配置未保存保护（吸底保存条 + 路由与关闭页签确认）；Toast 居中压到页头下方，不再遮挡页头操作；Tooltip 根部单 Provider、禁用控件可读原因；全局进出场动效并尊重「减少动态」偏好；日志详情改为分组表达、筛选栏重做并增加重置
- 缺陷修复：操作失败重复弹出两个窗口；概览页 UpdateDialog 渲染循环导致侧栏导航失效；key RPM 静默无效；令牌规则更新写坏序列化列；用量页日期改为本地日口径；渠道表英文 1440px 溢出；列表与概览加载失败不可见；上游错误文案嵌套原始错误；「获取上游模型」只取第一把 key、首个 token 前挂起不切换；key 导入与批量导入
- 后端加固：上游响应体 64MB 上限；不跟随上游重定向（跨域不泄露 `x-api-key` / `x-goog-api-key`）；改密轮换会话密钥；反向代理 TLS 下 Cookie 加 `Secure`；渠道更新只写可编辑列；不存在的令牌落 401 日志（可关）；`/healthz` 不回显 DB 错误；告警 Webhook URL 校验 scheme
- 代码质量整改（P6）：缓存 token 计价与额度口径统一；管理 API 信封与错误码统一；全局交互动效体系；会话、错误处理与国际化收口；表单体系与 UI 细节；可维护性重构；转发热路径与服务生命周期优化；令牌 RPM / 并发限流与事件告警；一键备份与恢复；调试台增强与观测补充

## v0.7.0

- 本版本为 `v0.7.0` 正式版（新增功能 → MINOR），发布到 npm `latest` 与 GitHub Latest
- 渠道预设：供应商预设与自定义彻底分离；预设只开放模型列表、API 地址与 API 密钥，名称/协议/调度字段仅在「切换为自定义」后出现；自定义模式协议收敛为 Chat Completions、Responses、Anthropic Messages、Gemini API 四项（Chat Completions 固定开启）
- 模型价格：内置预设价格目录（OpenAI / DeepSeek / Anthropic / Gemini，含来源 URL 与日期），计价回退链「渠道+模型覆盖 → 全局默认 → 预设目录」；渠道编辑弹窗展示生效价格与来源；用量页新增「按预设查看」与「一键写入为渠道覆盖」；「从上游拉取」带 OpenRouter 风格价格时可一并写入覆盖；日志详情显示价格来源
- 下游模型目录：`GET /v1/models` 按令牌「允许模型」过滤，携带 `anthropic-version` 时返回 Anthropic 结构；新增 `GET /v1beta/models`（Gemini 结构）；令牌创建弹窗与 README 提供三协议 curl 示例
- 首启管理员：默认不再随机生成密码打印到日志，首次启动引导到 `/setup` 设置用户名与密码（仅本机可访问），设置后回到登录页登录；容器 / 自动化仍可用 `EVERGATE_INITIAL_ADMIN_PASSWORD` 自动创建（首登强制改密）；新增 `GET /admin/api/auth/setup-status`、`POST /admin/api/auth/setup`
- 管理台体验：修复文档层双滚动、侧栏两态与底部按钮同轴、页头按钮尺寸不一致、窄屏表格列被裁、1280/1440 横向溢出、弹窗嵌套滚动与入场动画、表单静默失败、探测错误解析、冷却剩余与「未探测」状态；英文界面补齐全部文案（上游原始错误文本按数据展示）；趋势图颜色跟随主题
- 反馈体系与组件原语：提示按场景三分——字段错误内联在字段下方并聚焦第一个出错项，表单与弹窗级错误固定在正文顶部，操作结果统一为右上角 Toast；弹窗、下拉、复选、气泡提示改用 Radix UI 原语（关闭后焦点归还、Esc 先关下拉再关弹窗），Toast 改用 sonner；分段控件改用 Radix RadioGroup 重做为单条轨道（凸起选中段），下拉补齐展开态、箭头旋转与长列表滚动按钮；测试全部、分页器、模型映射编辑器收敛到共用控件
- 登录与侧栏：登录空表单在浏览器端即拦截并提示「请输入用户名 / 密码」；运行概览的渠道 / 模型 / key / 令牌数量改为分段事实条，与下方指标卡片对齐；侧栏账号块图标在左且不再重复显示版本号，语言 / 主题 / 退出登录改为竖向操作行并显示当前语言与主题
- 单实例互斥按数据目录派生，允许开发实例与已安装实例并行运行

## v0.6.0

- 本版本为 `v0.6.0` 正式版，直接发布到 npm `latest` 与 GitHub Latest
- 安全：首次启动的管理员密码改为随机生成（打印到控制台与 `logs/evergate.log`，可用 `EVERGATE_INITIAL_ADMIN_PASSWORD` 预设），不再使用固定 `admin123`；新增管理台写操作审计日志（`GET /admin/api/audit-logs`）
- 可靠性：检测到应用版本变化时在数据库迁移前自动备份 `evergate.db` 到 `data/backups/`（保留 5 份）
- 管理台：颜色语义 token 与暗色模式（侧栏切换、跟随系统）、中英文切换、Dialog/Drawer 焦点管理与 Esc、骨架屏、页码分页器、危险操作确认对话框替代浏览器原生弹窗、页面标题随路由变化
- 管理台：新建渠道可内联粘贴上游 key、类型逐项说明、模型映射表格编辑、渠道级超时字段、「测试全部」并按延迟排序；日志筛选改为渠道/令牌下拉 + 日期范围并支持导出 CSV；令牌创建成功直接给出可复制的客户端环境变量片段；Dashboard 成功率/延迟改为后端全量聚合、四段引导与额度不足 20% 预警；系统设置新增配置导出/导入与审计日志
- 新接口：`GET /admin/api/logs/stats`、`GET /admin/api/logs/export`、`GET /admin/api/config/export`、`POST /admin/api/config/import`、`POST /admin/api/channels/test-all`
- CI：新增 `ci.yml` 在 main 推送与 PR 运行 `go test -race`、vet、前端 lint/test/build、调度与 relay 覆盖率门禁（relay ≥81%）、gitleaks、actionlint 与 macOS cgo 编译；npm 发布支持可选 OIDC Trusted Publishing（仓库变量 `NPM_TRUSTED_PUBLISHING`）
- 文档：README 新增七类客户端接入指南与如实描述 macOS 现状；新增 FAQ、HTTPS 与反向代理、回滚与备份、OpenAPI、发版检查清单、风险登记、贡献指南与安全策略；按 `init-project-docs` 复审三件套，专题文档迁入 `docs/agents/`，已完成卡与已结题调研原文归档至 `docs/archive/`

## v0.5.5

- 修复 Chat Completions 兼容上游流式请求未主动返回 usage 的问题：网关自动设置 `stream_options.include_usage=true`，为额度结算与成本计算取得真实输入/输出 token
- 修复成本已落库却不回显的问题：请求日志列表与详情、Playground 命中摘要即时展示单请求成本；同一下游 token 跨多个供应商时，成本按实际命中的渠道与上游模型逐笔计算后汇总
- 用量成本页明确区分已计价、未配置价格、无 usage 与历史未记录；未知成本显示为 `—`，不再用 `$0` 冒充已知成本，并提示先配置全局默认价或渠道+模型覆盖价
- UTC 日聚合新增 `no_usage_requests` 与 `unknown_cost_requests`；价格变更仍不追溯历史请求，现有 `unpriced` 记录不会被后来价格重算
- 新增 Chat、Responses、Anthropic 与 Gemini 非流式/流式成本 HTTP 边界回归测试；本版本继续发布 Windows 安装器与 Linux tar.gz，macOS 安装器仍受 Developer ID 签名与 notarization 开关约束

## v0.5.4

- 修复同优先级渠道加权随机排序错误，避免后续候选长期得不到首位机会；补强 SSE 首个语义事件判定，注释、空帧和 Messages `ping` 不再阻断首 token 前故障切换
- 修复 `server.base_path` 管理台链路：静态资源、React Router、管理 API、图标与根路径重定向统一适配子路径
- 所有下游协议增加 16MiB 请求体上限；上游错误中的当前 key、Bearer、`sk-/eg-/AIza` 凭证在响应、重试轨迹、请求日志和 Playground 元数据前脱敏
- OpenCode 自动生成的会话在同一请求重试中保持稳定；配置写回改为原子 fsync + 平台安全替换，管理登录增加限流，管理 API 默认仅允许 loopback 访问
- 渠道 URL、权重、模型映射和超时配置补齐创建/更新校验；修复首次改密、登录提交和路由守卫的前端测试门禁
- 发布流水线新增 Go 测试、vet、前端测试、lint 和调度语句覆盖率门禁；本版本继续发布 Windows 安装器与 Linux tar.gz，macOS 安装器仍受 Developer ID 签名与 notarization 开关约束

## v0.5.3

- 修复 JetBrains AI Assistant 调用 ZAI coding + GLM Chat 流时，在可见正文出现前长期只接收 `reasoning_content` 并在约 10 秒后取消的问题
- Ktor/JetBrains 请求未显式声明 `thinking`、`reasoning` 或 `reasoning_effort` 时，ZAI 上游请求自动关闭 thinking；显式思考请求、非 Ktor 客户端、非 ZAI 渠道和非 GLM 模型保持原行为
- 不把 `reasoning_content` 伪造成正文，不发送伪内容，也不改变 Responses、Messages 或 Gemini 原生事件协议
- 本版本为只包含该流式兼容修复的 PATCH 发布；继续发布 Windows 安装器与 Linux tar.gz，macOS 安装器仍受签名与 notarization 开关约束

## v0.5.2

- 修复 JetBrains AI Assistant 生成 Git Commit Message 时约 10 秒后取消请求、正文不回显的问题：Chat Completions 的空闲保活从 SSE 注释帧改为不携带正文、角色、工具调用或 usage 的协议内空增量 `data:` 帧
- 空增量帧不会伪装 `reasoning_content` 为正文，也不会改变真实上游事件、最终 usage 或额度结算；Responses、Messages 与 Gemini 的事件协议保持不变
- 新增只识别 `data:` 事件的 Ktor 超时边界回归测试，覆盖“首角色帧 → 长静默 → 正文/usage”场景；本版本为只包含该流式修复的 PATCH 发布
- 继续发布 Windows 安装器与 Linux tar.gz；macOS 安装器仍受 Developer ID 签名与 notarization 开关约束

## v0.5.1

- 修复 OpenCode Go 渠道请求缺少 `x-opencode-session` 被上游拒绝的问题：优先转发下游同名会话头，其次复用 `X-Session-Id`，均缺失时生成稳定的单请求会话 ID；Playground 在当前页面内复用同一会话
- 修复 OpenCode Go 模型目录无法获取：推理基址 `/inference/go/openai/v1` 会自动映射模型列表与健康探测到 `/inference/go/v1/models`
- 修复请求日志手动刷新按钮点击时发生布局跳动：按钮保持固定宽度和固定文案，刷新期间仅图标旋转并暂时禁用
- 本版本为只包含上述三个问题修复的 PATCH 发布；继续发布 Windows 安装器与 Linux tar.gz，macOS 安装器仍受签名开关约束

## v0.5.0

- 修复 JetBrains AI Assistant 生成 Git Commit Message 时，上游在首个角色帧后短暂没有文本增量导致客户端提前断开的问题：流式响应空闲期间改为每 5 秒发送标准 SSE 注释心跳，真实内容帧、usage 与首 token 语义保持不变
- 请求日志页新增手动刷新按钮；刷新沿用当前筛选条件与页码，并显示刷新状态
- 渠道预设新增 OpenCode Go，自动填充官方 OpenAI 兼容端点 `https://opencode.ai/inference/go/openai/v1` 与代表性模型
- 本版本按 0.x 新增功能规则提升 MINOR；继续发布 Windows 安装器与 Linux tar.gz，macOS 安装器仍因缺少 Developer ID 签名/公证凭据而不随本版本发布

## v0.4.0

- 应用内更新新增 `@heguoliang/evergate-updates` 完整资产包，优先从 npmmirror → 官方 npm registry 下载 Windows 安装器或 Linux 归档，GitHub Release 仅作为备用
- npm 更新包校验 `dist.integrity`（sha512）与包内 checksums（SHA256）；Windows 仍运行完整 setup，Linux 仍安全提取 tar.gz，不使用裸二进制替换安装形态
- checksums 与安装资产 GET 对瞬态连接错误、429 与 5xx 执行三次有界重试，404、大小超限和完整性失败不重试
- 更新弹窗恢复自动/npm/GitHub 三种通道选择，自动模式优先 npm 镜像；程序不写入任何本机代理地址，也不要求用户必须配置代理
- 本版本继续发布 Windows 安装器与 Linux tar.gz；macOS 安装器仍因缺少 Developer ID 签名/公证凭据而不随本版本发布

## v0.3.1

- 修复 Windows GUI 托盘 Logo 不显示：图标组资源实际 ID 为 2，改为按系统小图标尺寸使用 `LoadImageW` 加载，并移除静默回退系统空图标
- 托盘图标加载失败现在会明确阻止托盘初始化并写入错误日志；新增资源 ID、GUI 构建产物和图标可提取性回归门禁
- 保持 Per-Monitor V2 DPI、原生右键菜单、单实例与日志定位行为不变；console 产物不链接 GUI 图标资源
- 本补丁版继续发布 Windows 安装器与 Linux tar.gz；macOS 安装器仍因缺少 Developer ID 签名/公证凭据而不随本版本发布

## v0.3.0

- 破坏性分发调整：公开 GitHub Release 不再提供裸二进制，统一为 `evergate_<version>_<os>_<arch>[_setup].<ext>`；v0.3.0 发布 Windows 安装器与 Linux tar.gz，macOS 安装器因暂缺 Developer ID 签名凭据不随本版本发布，v0.2.0 及更早安装版本允许手动安装一次完成迁移
- Windows 安装器改为固定程序、配置与数据路径，移除目录选择；安装流程统一为许可、新装/升级状态、可选登录自启、安装进度与可选立即启动，升级保留已有数据
- macOS 安装器代码已实现 `EverGate.app` 菜单栏应用与单个 `.dmg` 流程：不显示 Dock 图标，支持打开管理台、打开日志目录、重启、退出和单实例；正式发布继续强制 Developer ID 签名与 notarization，未启用签名凭据时 Release 不包含未签名 DMG
- Linux 公开产物统一为 `evergate_<version>_linux_amd64.tar.gz`，包内含 `evergate`、`LICENSE` 与 `README.md`，保持无托盘运行并可用于 Docker
- Windows GUI 嵌入 Per-Monitor V2 DPI awareness manifest，改善高 DPI 与混合缩放显示器下的托盘原生菜单清晰度；托盘“查看日志”改为打开目录并选中当前 `evergate.log`
- 一键更新改为安装包级链路：Windows/macOS 校验后退出并启动完整安装器，Linux 校验 tar.gz 后安全提取并原子替换，macOS 额外校验 notarization 与 Developer ID
- 更新资产按版本、OS、架构和 checksums 精确匹配；npm 四包继续作为独立安装渠道，但不再作为 GitHub 更新回退资产，npm 安装用户通过 npm 更新
- 更新弹窗新增安装阶段和下载/校验取消；发布门禁校验四类公开资产命名、版本与 checksums，完整资产齐备后才移动 GitHub Latest

## v0.2.0

- Windows 分发升级：新增 Inno Setup 安装器，支持统一或分离的配置/数据目录、静默卸载保留数据、可选开机自启；配置路径统一由显式参数、环境变量、注册表、平台默认和便携目录发现
- Windows 桌面运行升级：提供无控制台 GUI 与 console 双产物，GUI 支持系统托盘、单实例、打开管理台/日志、重启与退出；日志同时写入数据目录并按大小滚动
- 渠道健康探测按协议适配 OpenAI 兼容、Anthropic 与 Gemini，不再假设所有上游都支持同一个 `/models` 路径
- 新增渠道模型目录发现与令牌模型选择器：支持 Anthropic/Gemini 分页、模型映射场景下的对外名称选择，并保持无推理副作用
- Playground 扩展为 Chat Completions / Responses / Anthropic Messages / Gemini 四协议调试，统一流式提取、停止与命中链路展示
- 管理台完成全弹性布局与间距系统重构：桌面、平板和窄屏统一卡片内滚动，修复页面级横向溢出、图表空白与操作按钮可访问性
- 发布流程加固：tag、CHANGELOG、main 历史与 npm 四包执行强一致门禁；RC/Beta 使用 npm `next` 与 GitHub prerelease，正式版才移动 `latest`；开发构建不参与更新比较
- 真实上游流式测试完成：ZAI 与 DeepSeek 在无代理环境下各完成 50 个正式样本，网关首 token 额外延迟中位数均低于 5ms，均无重试或非 200 响应

## v0.1.29

- 新增 Gemini 原生入口 `POST /v1beta/models/{model}:generateContent`、`:streamGenerateContent` 与 `:countTokens`；模型从 URL 路径解析，下游支持 `x-goog-api-key` 鉴权，`?key=` query 鉴权会被拒绝
- 渠道新增「原生支持 Gemini API」能力声明：声明渠道仅改写路径模型与鉴权，原样透传 `systemInstruction`、`safetySettings`、`tools`、`generationConfig` 与 data-only SSE
- 未声明能力的渠道自动桥接 Chat Completions，支持文本、`functionCall` / `functionResponse`、工具声明与基础生成参数；`safetySettings`、`thinkingConfig`、`inlineData` / `fileData`、`topK`、`responseSchema` 显式返回 400
- Gemini usage 按输入 `promptTokenCount + toolUsePromptTokenCount`、输出 `candidatesTokenCount + thoughtsTokenCount` 归一计价，流式与非流式一致
- 渠道预设新增 Google Gemini 官方模板；渠道列表以紧凑徽标同时展示 Responses / Messages / Gemini 能力

## v0.1.28

- 新增 Anthropic Messages 原生入口 `POST /v1/messages` 与 `POST /v1/messages/count_tokens`；下游鉴权同时接受 `Authorization: Bearer` 与 `x-api-key`，可直接承接 Claude Code 的 `ANTHROPIC_AUTH_TOKEN` / `ANTHROPIC_API_KEY`
- 渠道新增「原生支持 Anthropic Messages」能力声明：声明渠道仅改写鉴权、Base URL 与模型映射并透传 JSON/SSE；未声明渠道自动桥接 Chat Completions，支持文本、工具调用与 usage，`thinking` / `cache_control` 等无法等价表达的字段返回 400
- Messages SSE 按 Anthropic 事件序透传：无 `[DONE]`、`ping` 原样转发、以 `message_stop` + EOF 结束；首事件前可故障切换，首事件后不重试
- 渠道预设新增 Anthropic 官方、DeepSeek Anthropic 兼容、Kimi Anthropic 兼容三种模板；Base URL 按厂商填写后网关统一追加 `/v1/messages`
- 新增按预算自动模型降级：令牌剩余额度低于阈值或原模型渠道耗尽时，按可配置降级链切换低成本模型；请求日志保留原始/实际模型与降级原因，成本按实际命中模型价格快照计算
- 模型降级可在令牌级关闭，候选模型必须通过令牌模型白名单；首 chunk 写出后不再因降级重试

## v0.1.27

- 一键更新下载链改为 npmmirror → 官方 npm registry → GitHub Releases；每个源独立超时（元数据 8 秒、tarball 90 秒），镜像故障会快速切换而不是占满任务预算
- 版本检查改为 npm `dist-tags` 优先（npmmirror → 官方 registry），两源均不可用才回退 GitHub Releases；国内无代理环境也能发现新版本
- GitHub 可达时补充更新说明链接与资产列表，不可达时仍以 npm 版本为准，「立即更新」不会因缺少 GitHub 元数据而不可用
- 管理台更新弹窗新增「检查来源」，下载通道徽标显示实际命中的 registry；缺少更新说明链接时不再渲染空链接
- `EVERGATE_NPM_REGISTRY` 现在同时收窄版本检查与下载链为指定 npm registry

## v0.1.26

- 新建渠道支持供应商预设：OpenAI / DeepSeek / Kimi / 智谱 BigModel 常规 / BigModel Coding / Z.ai Coding 六种模板，选中后自动填充类型、Base URL、原生 Responses 能力与默认渠道名
- Coding 套餐（智谱 / Z.ai）显示专用地址避坑提示，避免误填常规 `/api/paas/v4` 导致 503；预设不包含任何 key 或账号信息
- 「自定义」保持原有手动填写行为；编辑已有渠道不显示预设选择器，避免覆盖用户配置
- 厂商基址知识收敛为产品内唯一维护点，README 不再维护基址清单；渠道表单提示补充 Responses 透传开关的适用场景

## v0.1.25

- 管理台新增一键更新：Dashboard 提示新版本后可直接下载、校验、替换并优雅重启，界面展示下载/校验/替换/重启四阶段进度与失败原因
- 下载优先 npm 平台子包并校验 `dist.integrity`（sha512），失败自动回退 GitHub Releases 并用 `checksums.txt` 校验 SHA256；`EVERGATE_NPM_REGISTRY` / `EVERGATE_UPDATE_API_URL` 可切换镜像与 API
- Windows 使用运行中 exe 改名交换（`<exe>.bak-<version>-<timestamp>`），Unix 同目录原子替换；失败自动恢复旧文件，启动时仅保留最近一份备份并清理 `.new-*` 残留
- 重启沿用 30 秒优雅排空，新进程以相同参数/工作目录启动；新版本健康后版本号生效，旧版本备份保留供手动回滚
- 开发版本（dev/dirty）、`go run` 临时文件或不可写安装目录会拒绝自更新并提示原因

## v0.1.24

- 新增 npm 安装渠道：`npm i -g @heguoliang/evergate` 自动按 `os`/`cpu` 选择 `@heguoliang/evergate-win32-x64` / `@heguoliang/evergate-linux-amd64` / `@heguoliang/evergate-darwin-arm64` 平台子包
- 主包仅含 KB 级启动垫片，不打包二进制；实际运行仍是原生单二进制，Node 仅用于解析平台包并转发参数
- 发版流水线在 GitHub Release 之外同步发布 4 个 npm 包：平台子包先行、主包最后，已发布版本幂等跳过；支持 npmmirror 自动同步
- 使用 npm scoped 包名避开未占用包名的垃圾包名风控；`NPM_TOKEN` 仅存 GitHub Actions secret

## v0.1.22

- 用量页日趋势从手写 div 柱状图改为 Recharts 组合图：柱=请求数、线=成功率，双 Y 轴 + 网格 + hover tooltip（请求/成功/成功率/成本）
- 图表与卡片宽高自适应：窄屏按视口高度 `clamp(224px,32vw,360px)`，桌面填满与价格卡同高的卡片，修复卡片底部大块空白；390/768/1152/1280/1600 宽度截图与 DOM 测量通过
- 补齐所选日期区间内缺失的聚合日，避免时间轴被压缩；零请求日成功率断线而非显示 0%
- Usage 路由改为懒加载，Recharts 不进入首屏 bundle（首屏 JS gzip 117.21KB，略低于改动前）；新增依赖 Recharts 3.10.1 + react-is 19

## v0.1.21

- 新增 Prometheus `/metrics`（仅 loopback 直连可抓取，非本机 403）：暴露请求/错误/并发数、首 token 延迟直方图、上游尝试与错误分类，以及渠道健康与 key 状态
- relay 成功/失败路径统一记录首 token 与上游尝试指标；渠道、模型、错误类型标签带基数上限，指标不含 key、令牌或请求正文
- 新增可选 OTLP/HTTP JSON 链路导出：设置 `OTEL_EXPORTER_OTLP_ENDPOINT`（或 `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`）后生成 `http.request` / `relay.request` / `relay.attempt` 父子 span；默认完全关闭，不创建后台 goroutine 或外部请求
- 导出失败只记录 warning 不影响请求；进程优雅退出时排空待导出 span；未引入 Prometheus/OTel SDK，保持单二进制体积约束

## v0.1.20

- 管理台全页面排版统一：Dashboard / 渠道 / 令牌 / 请求日志 / Playground / 用量成本 / 系统设置统一使用 PageHeader 与一致的标题、描述字号
- 渠道、令牌、请求日志、渠道 key 详情与用量 Top 表全部改为卡片内横向滚动并设置合理 min-width，1280 桌面不再出现无谓滚动条，390 窄屏无页面级横向溢出
- 行内操作统一为图标按钮（渠道测试/编辑/删除、令牌编辑/删除、key 删除）并补充 aria-label/title；共享 Switch 替换手写开关
- 日志详情 Drawer 窄屏占满宽度；Dialog 表单在窄屏单列；设置页来源信息移动端自动换行，折叠侧栏退出按钮只保留图标
- 表单弹窗改为固定底部操作栏（内容区独立滚动），长表单无需滚到底部才能保存；表头 nowrap、操作列右对齐，Dashboard 指标按「数值+标签」成组换行，表格与表单间距统一

## v0.1.19

- 修复侧栏品牌 logo 与菜单图标不在同一对齐线：折叠态 logo 与菜单图标统一到同一垂直中线（36px），展开态统一左边缘（24px）
- 同步收紧侧栏水平内边距，展开态品牌文字间距保持自然；Playground 页面不再受影响

## v0.1.18

- Playground 布局精修：响应正文与命中链路合并为单卡，新增协议/HTTP 状态栏、usage 指标 chips 与 Playground 日志提示，减少浮动卡片割裂感
- 流式输出增加光标与自动滚动，长内容限制在独立滚动区；表单计数器右对齐、协议切换改为紧凑分段控件，移动端徽标与控件不再拉伸换行
- 新增共享 `Select` 与 `Switch` 表单组件用于 Playground，统一焦点态、禁用态与无障碍 `role=switch`；重试时间线末项去除多余留白

## v0.1.17

- 管理台新增 Playground：选择模型与 Chat Completions / Responses 协议，编辑 system/user 消息并切换流式，直接验证渠道与协议兼容性，无需创建或复制下游令牌
- 请求复用网关调度内核（含 retry/cooldown/亲和规则），流式响应逐段渲染，可中途停止；完成后展示命中渠道、上游模型、首 token、总耗时、usage 与重试轨迹
- Playground 请求写入 request_logs 并标记 `source=playground`，不暴露任何上游或下游 key；消息长度与请求体有后端上限，前端同步限制
- 修复 Playground 包装 writer 与 admin 响应共用 header 导致 Content-Length 污染、非流式响应为空的问题

## v0.1.16

- 新增请求级 `X-EverGate-Config` 覆盖：支持超时（connect/first_token/overall）、重试预算（渠道数/每渠道 key 数/总时长）、候选渠道 id 列表与 `session_affinity` 开关，覆盖只对当前请求生效
- 严格白名单解析：未知字段、类型错误、敏感字段（api_key/model/allowed_models 等）与越界值返回 400 并给出字段路径；小于安全下限的时长自动收敛，超大值拒绝
- 覆盖在 TokenAuth 与令牌治理之后应用，不能绕过模型白名单、额度、IP 限制或上游 key 加密；候选渠道必须存在、启用且支持请求模型
- 请求日志新增 `config_override`：仅保存脱敏后的生效摘要（≤512B），不保存原始 header

## v0.1.15

- 新增 `X-Session-Id` 会话亲和：同一下游令牌 + 模型 + 会话在 10 分钟 TTL 内优先复用上次成功的渠道与 key，每次成功复用自动续期并改写记录
- 亲和只在最高优先级组内提升候选顺序，且粘性 key 仍需通过 enabled/cooldown/half-open 探测名额校验；停用、冷却、删除或失败时回退现有重试与健康调度
- 亲和表为有界 LRU（4096 条），只保存 token/model/session 的 SHA-256 指纹，不保存 session 原文；仅进程内存，不持久化、不跨实例
- 修复路由器共享 `math/rand` 在并发请求下缺少互斥的数据竞争

## v0.1.14

- 新增全局默认价与渠道+模型覆盖价（每百万 token，micro-USD 固定精度）；请求完成时按当时价格快照计算输入/输出成本，价格变更不追溯历史请求
- 请求日志新增 `cost_micros` / `cost_status`，无 usage 与无匹配价格分别标记 `no_usage` / `unpriced`，不伪造零成本
- 后台按 UTC 日从 request_logs 事务内先删后插重建 usage_daily，幂等聚合请求、成功、输入/输出 token、成本与已计价/未计价数量；启动、运行中和停机均会刷新
- 管理台新增「用量成本」页：日期范围（默认近 7 天）、渠道/模型/令牌筛选，总览、轻量日趋势、Top 渠道/模型/令牌，以及全局价格和渠道+模型覆盖维护

## v0.1.13

- 下游令牌强制停用、过期、模型白名单与 IP 白名单（精确 IP / CIDR），两条 OpenAI 协议入口均在上游调用前拒绝并返回统一错误码
- Token 额度按成功响应实际输入 + 输出 token 数原子扣减；quota=0 不限，客户端断开、上游失败或响应无 usage 不扣减，并把 usage 缺失原因写入请求日志
- 管理台令牌列表显示额度、已用、剩余与超限状态，创建/编辑支持额度、有效期、模型白名单与 IP 白名单；IP 白名单默认基于 TCP 直连地址，不信任伪造转发头

## v0.1.12

- 新增渠道健康自动探测：按系统设置周期、并发与超时调用 `GET /models`，不触发推理请求；成功恢复 half-open/cooldown key，失败记录状态码、错误分类、摘要、延迟与下次探测时间
- 404/405 探测结果标记 inconclusive 并释放 half-open 探测名额，不把“探测路径不支持”误判为渠道故障；渠道停用后不再进入探测队列，设置变更会按新间隔重建等待
- Dashboard 与渠道列表新增 active/degraded/down/inconclusive 徽标、可用 key 数、最近探测时间与错误摘要，异常渠道优先排序；手动「测试」复用公共探测路径并同步落库
- 请求转发路径持久化 key 成功/失败统计，渠道详情的健康视图可结合实时 key 状态与请求失败记录

## v0.1.11

- 新增 SQLite 运行时设置单表与管理台系统设置页：超时、重试预算、cooldown、日志保留与健康探测参数保存后热生效，无需重启
- `evergate.yml` 仅在首次启动时初始化安全运行时设置；端口、Base Path、SQLite 路径、master key 与 session secret 仍保留在 YAML，不会进入管理台 API/UI
- 请求路径通过原子配置快照读取最新值；key cooldown 状态机支持阈值与退避表热更新；日志保留任务会按最新配置即时/周期清理过期请求

## v0.1.10

- 新增渠道级“原生支持 Responses API”能力声明：`/v1/responses` 优先路由到该类渠道并原样透传 JSON/SSE，仅改写鉴权、base_url 与模型映射
- Responses 原生 SSE 支持无 `data: [DONE]` 的 EOF 结束、`response.failed` 首事件前失败切换、reasoning/内置事件与工具调用保真；chat-only 渠道继续使用 Responses→Chat 桥接
- `previous_response_id`、`background=true`、`store=true` 等无法安全桥接的状态字段在候选渠道均无 Responses 能力时显式返回 400 `responses_native_required`
- 请求日志新增 total/cached/reasoning token，并统一 Chat Completions 与 Responses 两套 usage 字段口径

## v0.1.9

- 修复流式请求首 token 计时口径：现在从发起上游请求开始计算，到首条 SSE data 为止；此前 ZAI 这类“响应头与首条 data 几乎同时到达”的渠道会被记录为 `first_token_ms=0`
- Chat Completions 与 Responses 流式路径统一使用同一首 token 口径，成功尝试的 retry trace 耗时也包含等待首 token 的时间

## v0.1.8

- 修复 Codex 多个 namespace 下同名工具（如多个 MCP 均暴露 `js`）触发 `Responses flattened tool name "js" maps to multiple declarations` 的问题：上游使用确定性唯一函数名，返回与历史回传恢复原始 namespace/name
- 请求日志重试轨迹新增每次尝试的上游 HTTP 状态码；空 error body 的上游错误会在 503 汇总与管理台中显示 `http <status> (empty error body)`，不再只有 all_channels_exhausted
- 文档补充智谱 / Z.ai Coding 正确 Base URL：国际版 `https://api.z.ai/api/coding/paas/v4`，中国版 `https://open.bigmodel.cn/api/coding/paas/v4`

## v0.1.7

- 修复 Codex `apply_patch` grammar custom tool 被误拒绝的问题：grammar 降级为上游 function 参数描述，返回时恢复原始 patch 文本
- 补齐 Responses custom 流式 `input.delta`、namespace 输出恢复、Responses Lite `additional_tools` hoist、`configuration_update.reasoning.effort` 覆盖与 `text.verbosity` 转换

## v0.1.6

- 修复新版 Codex 声明 Responses `custom` tool 时返回 `unsupported Responses tool type "custom"` 的问题；支持 custom tool 声明、调用、结果回传与 `response.custom_tool_call_input.done` 流式事件

## v0.1.5

- 新增 Codex 兼容入口 `POST /v1/responses`：支持非流式、SSE、工具调用与多轮 function_call 输出回传
- 桌面体验优化：启动后自动打开管理台，管理台 UI 层级与窄屏适配 refined
- 新增 GitHub Release 自动更新检查：显示当前/最新版本、更新说明与 Windows 下载入口；GitHub API 限流时自动降级 Releases Atom

## v0.1.4

- 统一 EverGate 品牌图标：管理台侧边栏、浏览器角标与 Windows exe 桌面图标使用同一 logo

## v0.1.3

- 修复首次登录修改密码成功后仍被旧前端缓存弹回强制改密页的问题；后端密码更新本身已确认成功

## v0.1.2

- 发版描述机制升级：Release 正文自动取自 CHANGELOG.md 对应版本段落（本条即验证）

## v0.1.1

- CI 自动发布就绪：推 v* tag 自动构建三平台二进制并附 SHA256 校验文件
- 修复：清理误提交文件；T7b 安全审计与历史清理记录补全

## v0.1.0 — P0 首个可用版本

本地 AI 网关：一个网关，所有模型，永不中断。单二进制 + SQLite，双击即用。

### 功能
- OpenAI 兼容 `/v1/chat/completions`（SSE 流式 + tool calls 透传）与 `/v1/models`
- 多渠道多 key 池调度：优先级/权重/平滑加权轮询、cooldown 状态机（30s→2m→10m→30m 退避、half_open 单飞探测）
- 错误分类驱动的无感故障切换（吸收 bifrost/gpt-load/LiteLLM 生产经验：SSE 流内错误事件、model_not_found 换渠道、quota/限流/凭据标识识别）
- SSE 零缓冲透传，首 chunk 前可重试、首 chunk 后绝不重复
- Web 管理台（登录/渠道/凭据/令牌/日志，重试轨迹可视化）已嵌入同一二进制
- 上游 key AES-GCM 加密存储；请求日志异步落库

### 快速开始
```
./evergate          # 启动 :8787，管理台 http://localhost:8787/
```
默认管理员 admin/admin123（首登强制改密）。

### 验收
P0 十项验收清单全部通过；调度内核测试覆盖率 95.6%；二进制 27MB；冷启动 <200ms。
