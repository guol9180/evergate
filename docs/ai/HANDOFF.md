# Handoff

## 当前摘要

- 当前正式版为 `v0.19.2`，GitHub Latest 与 npm 五包 `latest` 均指向该版本；T216–T222 已关闭并归档。
- D-0011 已生效：macOS 用 `npm i -g @heguoliang/evergate` 安装、用 `npm i -g @heguoliang/evergate@latest` 升级；GitHub Release 不发布 macOS 系统包，`evergate-updates` 也只含 Windows/Linux 资产。
- 新 Release run [51490005154](https://github.com/imhgl/evergate/actions/runs/51490005154) 全绿，无 `macos-installer`；annotated tag `v0.19.2` 指向 main `7d33783`。
- GitHub Release 只有 Windows 安装器、Linux tar.gz 与 checksums；五个 npm 包均为 `0.19.2`/`latest`，含 `@heguoliang/evergate-darwin-arm64` 与 `@heguoliang/evergate-updates`。
- T221/T222 已完成并归档：Command Code 三种协议自动携带 `CommandCode-Session-Id`，Responses 兼容边界与 `x-cmd-zdr: 1` 已核对并随 `v0.19.2` 发布。
- T223 已完成并归档：托盘左键 500ms 去重；Windows 已有 EverGate 浏览器窗口优先聚焦；升级安装以 `--autostart` 启动新版本，原管理台页面版本一致后自动刷新。代码已在 main `cf6fe2e`，尚未随新版本发布。
- 当前执行顺序与验收见 [DEVELOP_PLAN.md](../../DEVELOP_PLAN.md)，实现约束见 [AGENTS.md](../../AGENTS.md)。

## 下一步

- 当前无在途任务。T223 待下一次发版带出；macOS 用户升级只执行 `npm i -g @heguoliang/evergate@latest`。

## 阻塞

- 无。T216 原 macOS cgo/真机阻塞因 macOS 系统产物退出维护范围而解除，race 证据已由 main CI 补齐。

## 最后验证

- main CI [51300344793](https://github.com/imhgl/evergate/actions/runs/51300344793) 全绿；Release [51301645617](https://github.com/imhgl/evergate/actions/runs/51301645617) 的 gate-ci、create-release、release、windows-installer、verify-release 全成功。
- `node --test scripts/*.test.mjs` 16/16、actionlint、`node scripts/check-project-docs.mjs` 通过；Release 资产 SHA-256 与 checksums 一致。
- 五 npm 包均为 `0.19.2`/`latest`；更新包 tarball 重算 integrity 与 registry 一致，清单无 macOS 文件。
- `v0.19.2` tag 已指向 main `7d33783` 且未移动；本轮没有停止、重启或覆盖生产进程。最终只读观察 `8787` 监听 PID 为 `28120`，与任务开始时的 `15088` 不同，该变化发生在本轮命令之外。
- T221 本地验证：`go test -p 1 ./... -count=1`、`go vet ./...`、`make gofmt-check`、`make staticcheck`、`make govulncheck`（No vulnerabilities）、`make build`、前端 lint、45 unit + 50 文件/202 UI、format、build、`make audit-web`（0 vulnerabilities）通过；调度语句覆盖率 93.1%，relay 语句覆盖率 85.7%。
- T221 main CI [51483511944](https://github.com/imhgl/evergate/actions/runs/51483511944) 全绿；T222 发布准备 main CI [51488976261](https://github.com/imhgl/evergate/actions/runs/51488976261) 全绿。
- `v0.19.2` Release run [51490005154](https://github.com/imhgl/evergate/actions/runs/51490005154) 的 gate-ci、create-release、release、windows-installer、verify-release 全成功；公开资产 checksum、五 npm 包与更新包无 macOS 清单均已核验。
- T223 本地门禁通过；main CI [51496251941](https://github.com/imhgl/evergate/actions/runs/51496251941) 全绿：Quality（含 `go test -race`、前端、覆盖率）与 Security 成功。浏览器窗口聚焦是 Windows 标题匹配的最佳努力，不能保证切换所有浏览器的非活动标签页。

## 工作区

- 分支 `main`，工作区 clean；T221–T223 已归档，无活动卡。

## 最近日志

- 2026-12-24 交付 T223：托盘单击去重、Windows 已有窗口聚焦、升级后原页刷新完成，main CI 全绿并归档；待随下一版本发布。
- 2026-12-24 交付 `v0.19.2`：CommandCode 会话头修复与 Responses 兼容边界正式发布，Release 全绿，五 npm 包与公开资产校验完成。
- 2026-12-24 交付 T221：CommandCode 三协议会话头、Responses 兼容边界与 ZDR 显式透传完成，main CI 全绿并归档；随后随 `v0.19.2` 发布。
- 2026-12-23 交付 `v0.19.1`：macOS 收敛为 npm-only，Release 全绿，五 npm 包与公开资产校验完成；T216/T220 归档。
- 2026-12-23 决策 macOS 只保留 npm；公开 Release 系统产物收敛为 Windows/Linux。
