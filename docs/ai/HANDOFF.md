# Handoff

## 当前摘要

- 当前产品版本为 v0.18.6；P9–P19 已完成卡和 P0–P19 历史里程碑已归档。
- T215 已完成并归档，T48 已由 T215 取代并关闭：短命名事实源、macOS 未公证 `.zip`、安装器回滚和旧更新通道兼容已落地；真实 macOS 环境下载验证因外部不可用未执行，未计为已验证。
- T216 已转 blocked：顶层 JSON 无重编码、key 快照、批量 key 统计、可靠注解复用、无代理 Transport 复用、调度锁收敛、SSE 字节化、真实 HTTP 端到端基线、主题单击循环与托盘左右键分流均已提交；macOS cgo / race 环境不可用，且全局 100 倍与代码减半未达成。
- T217 已完成并关闭：查询策略、页面拆分、页面级取消集成、6 条键盘流程、四类列表规模门禁、性能预算、真实 Chrome 慢接口/CLS 审计均已落地；当前工作区改动尚未提交。
- T218 已完成并关闭：四协议真实 HTTP 成功/4xx/5xx/首 token 超时/首帧后中断矩阵、64 并发负载 smoke 与持久日志精确计数已落地，CI 已加入 runtime-contract 与 load-smoke。
- 当前执行顺序与验收见 [DEVELOP_PLAN.md](../../DEVELOP_PLAN.md)，实现约束见 [AGENTS.md](../../AGENTS.md)。

## 下一步

- 按顺序执行 T219（安装更新回滚闭环）；当前 T217/T218 变更先完成代码审查与提交。

## 阻塞

- T216：macOS 托盘左右键改动需要 cgo 编译环境，本机不可用；Windows 侧已有单测覆盖事件映射与五个菜单动作。`go test -race` 本机不可用，全局 100 倍 / 代码减半仍未达成。

## 最后验证

- v0.18.6 本地与 Release 证据见 [T213 归档](../archive/P17-P19.md)；T217 通过 `npm --prefix web run lint`、`npm --prefix web run test`（45 单元 + 50 文件/202 UI）、`npm --prefix web run audit:list-scale`（10）、`npm --prefix web run build`、`npm --prefix web run audit:performance`、`npm --prefix web run audit:layout:ci`；T218 通过 `make runtime-contract`、`make load-smoke`、`go test ./internal/relay -count=1`、`go test -p 1 ./... -count=1`、`go vet ./...`、`make gofmt-check`；本机 `-race` 与 macOS cgo 编译仍不可用。

## 工作区

- 分支 `codex/project-docs-refresh`；T217 与 T218 的源码、测试、CI、`web/dist` 重建产物尚未提交；尚未推送或发布。

## 最近日志

- 2026-12-22 交付 完成并归档 T214：71 张历史关闭卡与 T214 归档、team/full 记忆建立、状态头与文档索引同步。
- 2026-12-22 交付 T215：短命名事实源、macOS 未公证 zip、旧更新兼容与安装器回滚归档，任务状态 done。
- 2026-12-22 交付 关闭 T48：由 T215 取代并归档关闭记录，原付费公证卡面保留供追溯。
