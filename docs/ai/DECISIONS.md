# Decisions

## D-0001: 采用 project-docs team/full 记忆布局

- 状态：ACTIVE
- 背景：仓库已有较长的计划、领域文档和跨会话上下文，单人本地记忆不适合团队协作。
- 决策：热状态、决策理由与模块地图入库到 `docs/ai/`；结构、预算、链接和活动卡状态由 `project_docs.py` 校验，旧卡只能整卡迁入归档，活动计划内进度仍只追加。
- 取舍：维护一组短记忆文件会增加一次同步成本，但避免每个新会话重新阅读 276 KB 计划和全部历史卡。
- 影响：`docs/ai/` 只存指针与当前事实，不复制 README、AGENTS 或专题正文。
- 复审：文档系统或协作模式改变时。
- 关联：T214

## D-0002: 已完成任务整卡归档

- 状态：ACTIVE
- 背景：`DEVELOP_PLAN.md` 超过 300 行且已关闭任务卡过多，默认上下文被历史证据挤占。
- 决策：已关闭卡按批次原样迁入 `docs/archive/`，主计划只留活动卡、受阻卡和索引；历史归档不参与默认加载。
- 取舍：通过稳定的归档入口保留审计线索，换取主计划可读、可校验和更低的上下文成本。
- 影响：历史卡正文不再出现在 `DEVELOP_PLAN.md` 中；归档副本保留原始正文和进度行。
- 复审：任务归档策略或计划预算变化时。
- 关联：T214

## D-0003: T48 使用 blocked 表达外部阻塞

- 状态：ACTIVE
- 背景：历史卡使用 `deferred`，最新 project-docs 状态枚举只接受 `planned/in-progress/blocked/done/canceled`。
- 决策：活动卡在主计划中以 `blocked` 保留，并明确写出签名/公证凭据和重启条件；原始 `deferred` 卡面保存在归档。
- 取舍：牺牲旧的 `deferred` 字面状态，换取统一状态机与可检查的生命周期分区。
- 影响：T48 仍在主计划可见，但不再重复历史正文。
- 复审：project-docs 支持额外状态时。
- 关联：T48、T214

## D-0004: 研究文档使用可校验 YAML 头

- 状态：ACTIVE
- 背景：旧研究/设计文档用中文行内状态，校验器无法区分开放、已结论、停止的文档。
- 决策：`docs/research/*.md` 和 `docs/design/*.md` 使用 `status` 与 `date` YAML 头；状态的唯一值来自校验器枚举。
- 取舍：旧排版变为机器可读，需在结项时更新头字段。
- 影响：文档索引可按状态过滤，结项研究可归档而不继续污染默认上下文。
- 复审：文档类型增加时。
- 关联：T214

## D-0005: 发布方案优先零经济投入

- 状态：SUPERSEDED
- 背景：项目由个人维护，用户明确不会为 Apple Developer Program、证书或签名服务付费，但 macOS 仍需要可安装、可升级的发布路径。
- 决策：以不依赖付费 Apple notarization 的 macOS 分发路线为前提重新设计发布产物；先统一命名与校验，再做免签名安装与自更新验证。
- 取舍：不购买 Apple 信任链，接受首次启动需要用户确认或按项目流程安装；项目通过可复现构建、SHA-256、签名形态与可读安全说明提供可核验证据。
- 影响：现有 `REQUIRE_MACOS_SIGNING` 默认阻塞路径需在 T215 中替换或降级为可选高级模式；macOS 不是“双击即无提示”。
- 复审：Apple 官方能力、成本或项目维护方式变化时。
- 关联：T48、T215

## D-0006: 发布资产采用短命名

- 状态：ACTIVE
- 背景：现有资产名重复写 `amd64`、`setup` 与版本前缀，且 macOS 可选状态让公开资产集合不固定。
- 决策：候选命名统一为 `evergate_<version>_<os>_<arch>.<ext>`，OS 只用 `windows/linux/macos`，架构只用 `x64/arm64`；校验文件用 `checksums.txt`。
- 取舍：扩展名和包内容承担“安装器/归档”语义，短名不重复描述类型；这不是跨生态标准，而是仓库内唯一约定。
- 影响：`release-gate`、workflow、selfupdate 与文档必须同步使用单一命名函数；旧资产不原地重命名。
- 复审：出现同一 OS/架构需要同时发布多个官方入口时。
- 关联：T215

## D-0007: 保留旧更新通道兼容别名

- 状态：SUPERSEDED
- 背景：已在 v0.18.6 及更早版本安装的用户只识别旧长资产名，新发布只保留短命名公开资产。
- 决策：selfupdate 新代码先匹配短名、找不到再匹配旧长名；`@heguoliang/evergate-updates` 包内部放旧名别名副本兼容旧更新器，GitHub Release 只保留四个公开短名资产。
- 取舍：npm 更新包体积略增、打包流程多复制三份文件，换取已安装旧用户不被命名迁移卡死。
- 影响：发布门禁继续拒绝旧名进入公开 Release；兼容逻辑只在下载/staging 路径，不改变公开产物矩阵。
- 复审：历史版本不再有活跃升级用户时。
- 关联：T215

## D-0008: 真实 macOS 环境验证记录为外部限制

- 状态：ACTIVE
- 背景：用户确认无法提供真实 macOS 环境执行下载和 Gatekeeper 验证。
- 决策：完成自动化测试、发布脚本、安装器代码和文档校验后关闭 T215；真实 macOS 下载验证作为不可执行的外部限制保留在归档卡，不宣称已验证。
- 取舍：接受未获得真机证据的残余风险，换取任务不被无法获得的环境永久阻塞。
- 影响：后续若获得 macOS 环境，可按 [verify-macos-unsigned.sh](../../scripts/verify-macos-unsigned.sh) 补做真机验证并新建修复卡。
- 复审：获得 macOS 真机或收到真实用户复现时。
- 关联：T215

## D-0009: 用 T215 取代 T48 的付费公证路线

- 状态：SUPERSEDED
- 背景：T48 原验收要求 Apple Developer ID 签名和 notarization，与个人开源维护零经济投入的新约束冲突。
- 决策：将 T48 状态改为 canceled，归档关闭记录；由 T215 的短命名、免费 macOS `.zip` 和未公证分发方案承担后续实现。
- 取舍：不再追求 Apple 官方信任链，接受首次启动 Gatekeeper 提示和未执行真机验证的残余风险。
- 影响：活动计划不再保留 T48 阻塞项；T48 原卡和关闭记录均留在 `docs/archive/`。
- 复审：用户改变付费签名策略或提供 macOS 真机环境时。
- 关联：T48、T215

## D-0010: 定位为本地运行时网关

- 状态：ACTIVE
- 背景：cc-switch 等工具解决客户端 provider 配置切换；EverGate 已有请求路径、多协议、调度、故障切换和可观测能力。
- 决策：长期定位为面向 coding agent 的本地运行时 LLM 网关；配置切换工具是互补入口，不是核心替代目标。
- 取舍：首次配置比纯配置切换器重，换取请求级可靠性、统一入口、本地数据和运行时可观测性。
- 影响：架构优化优先收敛协议/调度/存储边界和真实热路径，不以堆配置页面或删功能凑指标。
- 复审：产品定位或主要用户画像改变时。
- 关联：T216

## D-0011: macOS 只保留 npm 分发

- 状态：ACTIVE
- 背景：`v0.19.1` 的 `macos-installer` 等待 GitHub hosted runner 约 15 分钟后被取消，导致已经完成 Windows/Linux 资产与四个 npm 包的 Release 整体失败；用户明确不再发布 macOS 系统产物，后续也不再维护该系统的安装器，只提供对应的 npm 产物。
- 决策：公开 GitHub Release 只要求 `evergate_<version>_windows_x64.exe`、`evergate_<version>_linux_x64.tar.gz` 与 `checksums.txt`；删除 macOS installer job 和全部 macOS 系统资产门禁；保留 `@heguoliang/evergate` 与 `@heguoliang/evergate-darwin-arm64` npm 分发；`@heguoliang/evergate-updates` 只打包 Windows/Linux 公开资产。
- 取舍：macOS 用户失去 `.app` 安装器、桌面托盘与安装器式应用内更新，需要自行通过 npm 安装和手动升级；换来 Release 不再依赖 GitHub macOS runner，也不再把无法稳定生成的系统资产作为全量发布门禁。
- 影响：Release workflow、资产校验、更新 npm 包、发布清单与安装文档同步调整；历史 tag、历史资产与旧更新兼容命名不重写。
- 复审：项目愿意承担 macOS 系统构建和安装器维护成本，或能够提供受验证的免费构建环境时。
- 关联：T220、T216；取代 D-0005、D-0007、D-0009 中与 macOS 系统发行相关的决策部分。
