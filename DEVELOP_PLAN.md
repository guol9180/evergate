# 开发计划与验收

> 本文件只保存活动任务、最近关闭卡和归档索引。已完成工作的正文与证据保存在 [归档目录](./docs/archive/README.md)；当前交接见 [HANDOFF.md](./docs/ai/HANDOFF.md)。

## 状态枚举

- `planned`：已建卡，未开始。
- `in-progress`：执行中。
- `blocked`：受阻，最新进度行写明原因或绕行。
- `done`：验收满足且有验证证据。
- `canceled`：取消，最新进度行写明原因。

## 里程碑

当前产品版本为 v0.19.2。P0–P19 的里程碑结论和逐任务证据保留在 [历史里程碑](./docs/archive/milestones.md)；它不再作为默认上下文。

进度行格式固定为 `YYYY-MM-DD 计划|执行|验证|交付 结果`；已有进度行不重写，新证据只追加。

## 任务清单

### 执行中

#### T223: 托盘单开、已有窗口聚焦与更新后原页刷新

- 目标：修复托盘单击重复打开两个管理台窗口；浏览器已有 EverGate 窗口时优先聚焦；应用内更新完成后让原管理台页面刷新，不再由安装器新开浏览器窗口
- 验收标准：
  - [x] 一次托盘左键只触发一次打开/聚焦；`WM_LBUTTONUP` / `NIN_SELECT` / `NIN_KEYSELECT` 连续回调在去重窗口内只执行一次，右键菜单仍可正常打开管理台
  - [x] Windows 下已存在标题匹配的 EverGate 浏览器窗口时，托盘与重复启动实例优先调用系统 API 聚焦；找不到时回退到默认浏览器打开；非 Windows 保持默认打开
  - [x] 升级安装器的 `[Run]` 只在升级场景以 `--autostart` 启动新版本，抑制新实例自动打开浏览器；首次安装仍保留立即启动并打开管理台
  - [x] 管理台更新页面在检测到当前版本等于目标版本时原页 `window.location.reload()`；补测试/静态断言并同步运维文档
  - [ ] 本地 Go/前端门禁通过，文档说明浏览器聚焦是 Windows 最佳努力，无法保证跨浏览器切换非活动标签页
- 边界：不访问生产实例、生产数据或 `8787`；不引入 WebView2/浏览器扩展；不实现跨浏览器标签页自动化；不改变 macOS npm-only 发布策略
- 阻塞项：无；类型：优化；重启条件：不适用；复查日期：2026-12-24
- 状态：in-progress
- 进度：
  - 2026-12-24 计划 先补托盘去重与窗口标题识别测试，再改浏览器打开、安装器升级启动参数和更新页刷新验证
  - 2026-12-24 执行 托盘左键增加 500ms 去重，避免同一物理点击的 `WM_LBUTTONUP` / `NIN_SELECT` / `NIN_KEYSELECT` 重复打开；右键菜单路径不受影响
  - 2026-12-24 执行 新增 `browser.OpenOrFocus`：Windows 枚举可见窗口，标题匹配 EverGate 浏览器时恢复并聚焦，否则回退默认浏览器；非 Windows 保持默认打开
  - 2026-12-24 执行 安装器在升级场景以 `--autostart` 启动新版本，抑制更新后新实例自动开浏览器；首次安装仍按原样立即启动
  - 2026-12-24 执行 抽出 `shouldReloadAfterUpdate`，更新页仅在已开始更新且当前版本等于目标版本时 `window.location.reload()`；补单元测试与安装器脚本静态断言
  - 2026-12-24 验证 `go test -p 1 ./... -count=1`、`go vet ./...`、`make gofmt-check`、`make staticcheck`、`make govulncheck`（No vulnerabilities）、`make audit-web`（0 vulnerabilities）、`make build`、`make build-all`、前端 lint、46 unit、50 文件/202 UI 通过

### 待执行（自上而下即执行顺序）

### 最近完成 / 已取消（新在上）

> 已关闭卡按批次整卡迁入 [归档目录](./docs/archive/README.md)。

## 归档索引

- [归档说明与已有批次](./docs/archive/README.md)
- [P9–P12 任务卡](./docs/archive/P9-P12.md) · [P13–P16](./docs/archive/P13-P16.md) · [P17–P19](./docs/archive/P17-P19.md) · [P3 人工复验](./docs/archive/P3-retrospectives.md)
- [P0–P19 历史里程碑原文](./docs/archive/milestones.md)
- [T48 原卡](./docs/archive/T48.md)（由 T215 取代）
- [T216 关闭卡](./docs/archive/T216.md) · [T220 发布关闭卡](./docs/archive/T220.md)
- [T221 CommandCode 会话头与 Responses 兼容关闭卡](./docs/archive/T221.md)
- [T222 发布 v0.19.2 关闭卡](./docs/archive/T222.md)

## 复核入口

- 交接状态：[HANDOFF.md](./docs/ai/HANDOFF.md)
- 决策理由：[DECISIONS.md](./docs/ai/DECISIONS.md)
- 模块与数据：[MODULE_DATA_MAP.md](./docs/ai/MODULE_DATA_MAP.md)
- 工作约定：[AGENTS.md](./AGENTS.md)
