# 风险登记

> 每次发版前更新"复查日期"；缓解完成的风险移到末尾保留一行。来源：2026-11-24 三视角审视。

| # | 风险 | 可能性 | 影响 | 缓解措施 | 复查日期 |
|---|---|---|---|---|---|
| 1 | `NPM_TOKEN`（2026-11-13 创建，30 天有效）约 2026-12-13 到期；publish 失败会连带 Release job 失败、GitHub Release 不创建 | 高→已缓解 | 高 | 2026-11-29 v0.8.0 发版前确认 Secret 仍在；2026-12-01 前轮换，或在 npmjs.com 为五个包配置 Trusted Publishing 并设仓库变量 `NPM_TRUSTED_PUBLISHING=true`（workflow 已支持 OIDC）；2026-11-26 v0.7.0 发布前确认未过期，五包发布成功；2026-12-01 v0.9.0 五包发布成功；**2026-12-02 v0.10.0 发版时 token 仍在有效期内；2026-12-04 v0.13.0 / v0.14.0 五包发布成功（token 仍有效），但下次发版（≥ 2026-12-13）前必须先轮换 token 或切换 Trusted Publishing，否则 Release job 必红**；**2026-12-04 五包 Trusted Publisher 已配置（需在 2026-12-06 13:52 UTC 前发版一次完成验证）、`release.yml` 已加 npm CLI ≥ 11.5.1 门槛、`NPM_TRUSTED_PUBLISHING=true` 已开；首次 OIDC 发版验证通过后删除 `NPM_TOKEN`**；**2026-12-05 v0.15.0 首次 OIDC 发版成功（npm CLI 11.21.3、provenance、五包 Trusted Publisher 均 Valid），`NPM_TOKEN` 已删除，不再有过期 token；2026-12-21 v0.18.6 在新仓库连接下再次成功** | 2026-12-24 |
| 2 | main 分支此前无 CI，第 38 版才进 quality job | 高→已缓解 | 中 | `ci.yml` 已覆盖 main push / PR：`go test -race`、vet、前端 lint/test/build、覆盖率门禁、gitleaks、actionlint、macOS cgo 编译；本轮增加协议契约、负载 smoke、性能预算与真实 Chrome 布局审计 | 2026-12-24 |
| 3 | 应用内自更新从未在真实历史版本上端到端成功一次 | 中→已缓解 | 高 | 发版检查清单新增"真实旧→新升级一次"；T50v 跟踪；2026-11-26 用户手动验收 v0.7.0 发布并关闭 T95（含真实旧→新升级项）；2026-12-02 用户确认 v0.8.0 → v0.9.0 真实升级复验通过（T147v 关卡）；T219 新增隔离安装器冒烟、校验失败保护、取消终态、重启失败重试与跨进程恢复 | 2026-12-24 |
| 4 | SQLite 单文件，AutoMigrate 不可逆，此前无备份 | 中 | 高 | 升级前自动备份到 `data/backups/`（保留 5 份）；更新恢复记录使用 GORM AutoMigrate；回滚步骤见 [回滚与备份](./回滚与备份.md) | 2026-12-24 |
| 5 | 单人 bus factor：GitHub / npm / 域名与签名密钥全在一人 | 中 | 高 | 加协作者或备用管理员；把发布流程写进 [发版检查清单](./发版检查清单.md) 使他人可执行 | 2027-01-15 |
| 6 | 并发 AI 会话互相覆盖 DEVELOP_PLAN（历史上出现过决策先于建卡） | 高 | 中 | 并发规则写入 AGENTS.md；主文件 ≤300 行、done 卡归档降低冲突面 | 2026-12-24 |
| 7 | 密钥泄漏史（T2 曾把含真实密钥的配置推到远程，已轮换并重写历史） | 低 | 高 | gitleaks 进 CI 扫全历史；`evergate.yml` 永不入库 | 持续 |
| 8 | AGENTS.md 膨胀到 122 行导致 AI 执行偏差（规范在、代码漂移） | 高→已缓解 | 中 | 瘦身到 ≤150 行，功能专属约束迁入 `docs/agents/`，每次改码只读相关一篇 | 2026-12-24 |
| 9 | Windows 安装器未签名，SmartScreen 拦截导致非技术用户流失 | 确定 | 中 | 文档说明绕过方式与 checksums 校验；代码签名需购买证书（有支出，待决策） | 待决策 |
| 10 | macOS 系统安装器依赖 GitHub hosted runner，无法在发布时稳定获得执行环境 | 中→已消除 | 中 | 不再构建或发布 macOS 系统包；GitHub Release 只保留 Windows/Linux，macOS 只通过 npm 平台包分发并由用户手动升级，Release 不再等待 macOS runner | 2026-12-24 |
| 11 | 无真实复现环境下连发补丁（v0.5.0–v0.5.3 三个 JetBrains 相关补丁均无真实复现手段） | 高 | 中 | 缺陷卡要求先写复现脚本或 mock SSE 用例再修；本轮协议、超时、首帧中断与压力问题均由可执行矩阵覆盖；T61 真实 IDEA 复测由用户豁免，记录在案 | 2026-12-24 |
| 12 | ESLint 9.x 整条线已被 npm 标为 deprecated（`maintenance` dist-tag），升级 ESLint 10 受 `eslint-plugin-jsx-a11y@6.10.2` peer `^3..^9` 阻塞（2026-12-05 实测 `ERESOLVE`；上游 2024-10 后未发版、无 ESLint 10 PR） | 中→已缓解 | 低 | 2026-12-07 T199 以 `package.json` `overrides` 定点覆盖 jsx-a11y 的 peer 范围升到 ESLint 10.16（不用 legacy-peer-deps；lint / tsc / 177 个 UI 用例全过）；jsx-a11y 声明 `^10` 后删除 overrides 并升级插件（开发环境.md 有删除条件） | 2027-01-15 |
