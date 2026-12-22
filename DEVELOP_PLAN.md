# 开发计划与验收

> 本文件只保存活动任务、最近关闭卡和归档索引。已完成工作的正文与证据保存在 [归档目录](./docs/archive/README.md)；当前交接见 [HANDOFF.md](./docs/ai/HANDOFF.md)。

## 状态枚举

- `planned`：已建卡，未开始。
- `in-progress`：执行中。
- `blocked`：受阻，最新进度行写明原因或绕行。
- `done`：验收满足且有验证证据。
- `canceled`：取消，最新进度行写明原因。

## 里程碑

当前产品版本为 v0.18.6。P0–P19 的里程碑结论和逐任务证据保留在 [历史里程碑](./docs/archive/milestones.md)；它不再作为默认上下文。

进度行格式固定为 `YYYY-MM-DD 计划|执行|验证|交付 结果`；已有进度行不重写，新证据只追加。

## 任务清单

### 执行中

### 待执行（自上而下即执行顺序）

### 受阻

#### T48: 统一发版产物与桌面安装体验（P3，用户指令）

- 目标：统一 Windows/macOS/Linux 的公开交付形态和安装体验；Windows/macOS 各只提供一个安装器，安装后均为托盘/菜单栏桌面应用；Linux/Docker 提供一个无托盘 tar.gz；公开产物采用统一机器友好命名
- 验收标准：Windows/macOS 安装器只含五步流程、固定路径且不覆盖已有数据；macOS 产物经 Developer ID 签名与 notarization；公开 Release 只有 Windows/macOS 安装器、Linux tar.gz 和 checksums；无签名安装器不得发布；完整原始验收见 [T48 原卡](./docs/archive/T48.md)
- 边界：不改变业务 API/DB/schema；不回改已发布资产；不提供 Windows/macOS 便携版；macOS 首版仅 arm64；完整原始边界见 [T48 原卡](./docs/archive/T48.md)
- 阻塞项：原卡的 Apple Developer ID/notarization 路线与用户零经济投入的新约束冲突；改以 T215 的免公证分发设计收敛；类型：技术 / 产品决策；重启条件：T215 方案确认后合并或替换 T48；复查日期：2026-12-22
- 状态：blocked
- 进度：
  - 2026-12-22 执行 为符合 project-docs 状态枚举，将原 deferred 卡规范化为 blocked；原卡完整正文、已确认决策与全部进度行见 [T48 原卡](./docs/archive/T48.md)

### 最近完成 / 已取消（新在上）

> 已关闭卡按批次整卡迁入 [归档目录](./docs/archive/README.md)。

## 归档索引

- [归档说明与已有批次](./docs/archive/README.md)
- [P9–P12 任务卡](./docs/archive/P9-P12.md) · [P13–P16](./docs/archive/P13-P16.md) · [P17–P19](./docs/archive/P17-P19.md) · [P3 人工复验](./docs/archive/P3-retrospectives.md)
- [P0–P19 历史里程碑原文](./docs/archive/milestones.md)

## 复核入口

- 交接状态：[HANDOFF.md](./docs/ai/HANDOFF.md)
- 决策理由：[DECISIONS.md](./docs/ai/DECISIONS.md)
- 模块与数据：[MODULE_DATA_MAP.md](./docs/ai/MODULE_DATA_MAP.md)
- 工作约定：[AGENTS.md](./AGENTS.md)
