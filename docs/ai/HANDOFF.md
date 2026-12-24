# Handoff

## 当前摘要

- 当前正式版为 `v0.19.1`，GitHub Latest 与 npm 五包 `latest` 均指向该版本；T216–T220 已关闭并归档。
- D-0011 已生效：macOS 用 `npm i -g @heguoliang/evergate` 安装、用 `npm i -g @heguoliang/evergate@latest` 升级；GitHub Release 不发布 macOS 系统包，`evergate-updates` 也只含 Windows/Linux 资产。
- 新 Release run [51301645617](https://github.com/imhgl/evergate/actions/runs/51301645617) 全绿，且不再包含 `macos-installer`；原 `v0.19.1` tag 仍指向 `e314e76`，发布逻辑提交为 main `83ccf0c`。
- GitHub Release 只有 Windows 安装器、Linux tar.gz 与 checksums；五个 npm 包均为 `0.19.1`/`latest`，含 `@heguoliang/evergate-darwin-arm64` 与 `@heguoliang/evergate-updates`。
- T221 已完成并归档：Command Code 三种协议自动携带 `CommandCode-Session-Id`，Responses 兼容边界与 `x-cmd-zdr: 1` 已按官方文档核对，main CI 全绿。
- 当前执行顺序与验收见 [DEVELOP_PLAN.md](../../DEVELOP_PLAN.md)，实现约束见 [AGENTS.md](../../AGENTS.md)。

## 下一步

- 当前无在途任务。T221 是 v0.19.1 之后的未发布修复；如需上线应按 PATCH 规则新建发版卡并发布 `v0.19.2`。macOS 用户升级只执行 npm 命令。

## 阻塞

- 无。T216 原 macOS cgo/真机阻塞因 macOS 系统产物退出维护范围而解除，race 证据已由 main CI 补齐。

## 最后验证

- main CI [51300344793](https://github.com/imhgl/evergate/actions/runs/51300344793) 全绿；Release [51301645617](https://github.com/imhgl/evergate/actions/runs/51301645617) 的 gate-ci、create-release、release、windows-installer、verify-release 全成功。
- `node --test scripts/*.test.mjs` 16/16、actionlint、`node scripts/check-project-docs.mjs` 通过；Release 资产 SHA-256 与 checksums 一致。
- 五 npm 包均为 `0.19.1`/`latest`；更新包 tarball 重算 integrity 与发布日志一致，清单无 macOS 文件。
- `v0.19.1` tag 未移动；本轮没有停止、重启或覆盖生产进程。最终只读观察 `8787` 监听 PID 为 `28120`，与任务开始时的 `15088` 不同，该变化发生在本轮命令之外。
- T221 本地验证：`go test -p 1 ./... -count=1`、`go vet ./...`、`make gofmt-check`、`make staticcheck`、`make govulncheck`（No vulnerabilities）、`make build`、前端 lint、45 unit + 50 文件/202 UI、format、build、`make audit-web`（0 vulnerabilities）通过；调度语句覆盖率 93.1%，relay 语句覆盖率 85.7%。
- T221 main CI [51483511944](https://github.com/imhgl/evergate/actions/runs/51483511944) 全绿：Quality（含 `go test -race`、前端、覆盖率）与 Security 成功。

## 工作区

- 分支 `main`，工作区 clean；T221 已归档，无活动卡。

## 最近日志

- 2026-12-24 交付 T221：CommandCode 三协议会话头、Responses 兼容边界与 ZDR 显式透传完成，main CI 全绿并归档；尚未发布新版本。
- 2026-12-23 交付 `v0.19.1`：macOS 收敛为 npm-only，Release 全绿，五 npm 包与公开资产校验完成；T216/T220 归档。
- 2026-12-23 决策 macOS 只保留 npm；公开 Release 系统产物收敛为 Windows/Linux。
- 2026-12-22 交付 完成并归档 T214：71 张历史关闭卡与 T214 归档、team/full 记忆建立、状态头与文档索引同步。
- 2026-12-22 交付 T215：短命名事实源、macOS 未公证 zip、旧更新兼容与安装器回滚归档，任务状态 done。
