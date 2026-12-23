---
status: concluded
date: 2026-12-23
---

# T216 剩余热点复核与最终量化结论

## 结论

本轮没有发现仍值得以协议复杂度或持久化语义换取显著收益的热点，因此 T216 不再新增生产代码改动。当前实现已经消除了大请求整包 `encoding/json` 重编码、逐 key 小事务、反复派生解密器、禁用 tracing 分配和无界 SSE 中间字符串等主要成本；剩余耗时主要是 HTTP、JSON 语法校验、单次正文扫描/复制和 SQLite 持久化这些无法省掉的边界成本。

“全局速度 100 倍 / 总代码减半”都不是本项目这一层能诚实承诺的指标：与外部模型推理时间相比，网关热路径已降到微秒到毫秒级；要求再快 100 倍等于把 1MB JSON 扫描、必要复制、HTTP 与 SQLite 全部降到亚 0.1ms，物理上不成立。另一方面，本次还新增了协议契约、可访问性、安装更新恢复和前端门禁，生产代码净增，因此总代码未减半；测试与校验代码的增加是用于替代说明文字和防止回归的必要成本。

## 测量口径

- 机器：Intel Core 5 210H，Windows amd64，Go 1.27.5。
- 固定 `GOMAXPROCS=4`，每项运行 3 次，表中为 3 次中位数。
- 命令：

```powershell
$env:GOMAXPROCS='4'
go test ./internal/relay -run '^$' -bench '^BenchmarkBodyRewrite$|^BenchmarkParseChatRequest$|^BenchmarkKeyStatsPersistence$|^BenchmarkKeyStatsBatchFlush$|^BenchmarkGatewayHTTPChat$|^BenchmarkGatewayStreamingTTFT$|^BenchmarkSSEUsageChunk$' -benchmem -count=3
go test ./internal/affinity ./internal/telemetry ./internal/store ./internal/admin ./internal/pool ./internal/router -run '^$' -bench '^BenchmarkAffinityLookup$|^BenchmarkAffinityRemember$|^BenchmarkDisabledTracerHotPath$|^BenchmarkDecryptKey$|^BenchmarkChannelKeySummary$|^BenchmarkPoolAcquirePreferred$|^BenchmarkRoute$' -benchmem -count=3
```

微基准只证明对应函数的成本，不等同于整机吞吐；真实边界另行由本地 HTTP、SSE、并发契约测试观察。

## 本轮实测

| 场景 | 中位数 | 分配 | 判读 |
|---|---:|---:|---|
| 1MB 正文 legacy 重写 | 0.95ms | 1.06MB / 16 allocs | 只扫描顶层并复制一次，约 1GB/s；已达到内存带宽主导阶段 |
| 1MB 正文 cached 重写 | 27.0ns | 0B / 0 allocs | 同一请求重复尝试不再扫描或复制 |
| 8MB 正文 legacy 重写 | 8.48ms | 8.40MB / 16 allocs | 大载荷主要成本是不可避免的输出分配与复制 |
| 1MB Chat 顶层解析 | 0.74ms | 387B / 9 allocs | 避免整包 decode；相对历史 1.18ms、1.06MB、10 allocs 进一步稳定 |
| 8MB Chat 顶层解析 | 6.21ms | 387B / 9 allocs | 分配与载荷大小基本脱钩 |
| 普通 SSE content chunk | 62ns | 0B / 0 allocs | 单次热路径已无分配 |
| SSE usage chunk 全解析 | 1.13µs | 104B / 2 allocs | 延迟与旧路径相近，但每帧分配字节从约 360B 降至 104B、次数从 4 降至 2 |
| 100-key 逐 key UPDATE | 34.07ms | 753KB / 8210 allocs | 同轮直接 A/B 基线 |
| 100-key 批量 UPDATE | 5.63ms | 207KB / 1285 allocs | 同轮快 6.05 倍，分配字节少 72.5%，分配次数少 84.3% |
| key stats 入队 | 32.1ns | 0B / 0 allocs | 请求路径只入内存队列；不把该数字冒充数据库完成时间 |
| Affinity Lookup / Remember | 214ns / 209ns | 0B / 0 allocs | 会话指纹与查找已无堆分配 |
| 禁用态 tracing | 4.83ns | 0B / 0 allocs | 关闭遥测时不再创建 span 句柄 |
| AES-GCM 每次派生 / 缓存复用 | 1.08µs / 224ns | 1408B/6 / 80B/3 | 同轮缓存路径快 4.84 倍，分配字节少 94.3% |
| Channel key summary 逐行 / 分组 | 41.37ms / 7.80ms | 5.19MB/171097 / 1.12MB/23959 | 同轮快 5.31 倍，分配字节少 78.4%，分配次数少 86.0% |
| Pool acquire 4 / 64 keys | 154ns / 3.29µs | 0B/0 / 1024B/2 | 常规规模在亚微秒到低微秒级 |
| Route 4 / 32 / 128 channels | 1.22µs / 6.20µs / 25.7µs | 376B/12 / 2968B/28 / 10904B/28 | 随候选数近似线性增长，整体仍远小于外部模型延迟 |
| 本地 HTTP Chat 256B / 64KB / 1MB | 1.73ms / 1.76ms / 9.48ms | 39KB/477 / 330KB/511 / 3.44MB/558 | 包含真实 HTTP、入口 JSON、调度、上游往返和日志收尾 |
| 本地 HTTP SSE 首 token | 1.93ms | 80.6KB / 515 allocs | 首帧在真实 HTTP 边界透传，未整段缓冲 |

## 为什么停止继续微优化

1. 1MB/8MB 正文改写已经在内存带宽附近；再减少分配需要改变请求所有权或引入不安全共享，无法消除 JSON 扫描和变更后输出的必要复制。
2. 100-key 落库从逐 key 的 34ms 降到批量 5.63ms；继续压到更低只能放弃 FULL 同步或改变“请求结束前计数可靠落盘”的语义，不能作为无风险优化。
3. affinity、telemetry、key lookup、pool 调度均已达到纳秒到低微秒级且零分配；它们不再决定用户可感知延迟。
4. 本地 1MB HTTP E2E 为 9.48ms，主要成本是 HTTP/JSON/复制/日志持久化。真实请求还包含模型推理，通常为数百毫秒到数十秒；继续拿协议代码换微秒没有相称收益。
5. 源码行数目标不能用来删除恢复、协议兼容、并发和大载荷安全边界。可靠的可维护性来自测试、类型和可执行门禁，而不是把生产代码压成不可审计的短实现。

## 验证

- `go test ./internal/relay ./internal/affinity ./internal/telemetry ./internal/store ./internal/pool ./internal/router -count=1` 通过。
- 四协议真实 HTTP 成功/4xx/5xx、首 token 超时、首帧后中断与 64 并发证据由 T218 门禁覆盖。
- 本轮 `TestT218_LocalHTTPLoadSmoke`：64 请求、33.4 req/s、P50 1.402s、P95 1.607s、P99 1.811s、错误 0、goroutine 8→29。该数字受本机同时运行的其他任务影响，只用于正确性与稳定性门禁，不作容量上限宣传。
- 前端：50 文件/202 UI、10 列表规模、性能预算与真实 Chrome 布局审计通过；入口 JS gzip 118.0KB。
