# Handoff

## 当前摘要

- 当前版本为 `v0.19.1`；CI run `51293313784` 全绿，T216–T219 的代码与性能、UI、协议契约、更新恢复证据均已进入该版本。
- `v0.19.1` Release run `51294675392` 因 `macos-installer` 等待 runner 约 15 分钟后取消而失败；Windows/Linux 资产与主包、win32、linux、darwin 四个 npm 包已发布，`@heguoliang/evergate-updates` 尚未发布。
- D-0011 已生效：macOS 只保留 npm 分发，GitHub Release 不再发布或要求 macOS 系统包，更新 npm 包也只含 Windows/Linux 资产。
- T220 仍在执行：新发布门禁、workflow、测试与现行文档已在 `fix/release-macos-npm-only` 完成本地验证，待提交、合并、重放 `v0.19.1` 并回写发布证据。
- 当前执行顺序与验收见 [DEVELOP_PLAN.md](../../DEVELOP_PLAN.md)，实现约束见 [AGENTS.md](../../AGENTS.md)。

## 下一步

- 提交并推送 macOS npm-only 发布改造，等待 main CI 全绿。
- 用 `workflow_dispatch` 在 main 上重放既有 tag `v0.19.1`，禁止移动 tag；确认 Release 只含 Windows/Linux/checksums、npm 五包均为 0.19.1。
- 回写 T220 的 Action、资产 SHA-256 与 npm 证据，更新最终交接后归档 T220。

## 阻塞

- 无；T220 等本地改造提交与 GitHub 重放结果。

## 最后验证

- `node --test scripts/*.test.mjs`：16/16；actionlint：`ci.yml` 与 `release.yml` 通过；`node scripts/check-project-docs.mjs` 通过。
- 公开资产单测验证 macOS ZIP 必须被拒绝，更新 npm 包单测验证只含 Windows、Linux、checksums。

## 工作区

- 分支 `fix/release-macos-npm-only`，基于 `main` `e314e76`；发布 workflow、门禁脚本、测试与文档改动尚未提交。

## 最近日志

- 2026-12-23 决策 macOS 只保留 npm；公开 Release 系统产物收敛为 Windows/Linux。
- 2026-12-22 交付 完成并归档 T214：71 张历史关闭卡与 T214 归档、team/full 记忆建立、状态头与文档索引同步。
- 2026-12-22 交付 T215：短命名事实源、macOS 未公证 zip、旧更新兼容与安装器回滚归档，任务状态 done。
- 2026-12-22 交付 关闭 T48：由 T215 取代并归档关闭记录，原付费公证卡面保留供追溯。
