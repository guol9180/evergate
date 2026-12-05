# 官方字段矩阵

> T188：本目录**不是**官方 schema 的原件快照，而是从官方来源派生的「字段路径 + 类型 + 网关处理方式」矩阵，由 `t188_schema_matrix_test.go` 读取并断言。每个矩阵文件头部记录来源 URL、版本、抓取日期与许可证；矩阵只覆盖网关**产出**（合成 Responses 对象）或**消费**（usage）的对象。

## 为什么不入快照原件

| 对象 | 官方机器可读来源 | 不入快照的原因 | 采用方式 |
|---|---|---|---|
| OpenAI `Response` / `ResponseUsage` | [openai-openapi](https://github.com/openai/openai-openapi) `openapi.yaml`（MIT，2.3.0） | 规范是 YAML，解析需要非标准库依赖；完整校验需要 JSON Schema 校验器；1.3MB 规范绝大部分与网关无关 | 派生时用 js-yaml 解析一次（仅开发期，运行时不需要），沿 `components.schemas.Response` 的 allOf 取必填字段与类型，连同 `ResponseUsage` 必填字段写成矩阵 |
| Anthropic Messages `usage` | [anthropic-sdk-python](https://github.com/anthropics/anthropic-sdk-python) `src/anthropic/types/usage.py`（MIT） | Anthropic 不发布机器可读 schema，只有 SDK 类型定义 | 把 `Usage` 的字段逐个写成矩阵，并标注网关「已解析 / 明确忽略」及理由 |
| Gemini `usageMetadata` | [go-genai](https://github.com/googleapis/go-genai) `types.go` 的 `GenerateContentResponseUsageMetadata`（Apache-2.0）；discovery 文档 `generativelanguage.googleapis.com/$discovery/rest?version=v1beta` 在当前开发网络不可达（2026-12-05 连接超时） | 无 JSON Schema 校验器；discovery 文档许可证不明 | 取 `GenerateContentResponseUsageMetadata` 字段写成矩阵；REST JSON 同时接受 camelCase 与 proto 原名 snake_case，网关两者都解析 |

## 矩阵格式

```json
{
  "schema": "<对象名>",
  "source_url": "<官方来源>", "source_version": "<版本>", "retrieved": "<YYYY-MM-DD>", "license": "<许可证>",
  "fields": [
    {"path": "usage.input_tokens", "type": "integer", "const": null, "required": true,
     "handled": "emitted | parsed | ignored", "reason": "<ignored 必填：为什么不改变语义>"}
  ],
  "known_deviations": [
    {"path": "metadata", "actual": "array", "official": "object", "tracked_by": "<跟踪该偏差的任务卡>"}
  ],
  "samples": [
    {"name": "<样本名>", "source": "<样本出处>", "document": {...}, "expect": {"Prompt": 0, "CacheRead": 0, "CacheWrite": 0, "Completion": 0, "Total": 0, "Reasoning": 0}}
  ],
  "sample_path_prefix": "<样本是子文档时写路径前缀，如 usage；顶层文档省略>"
}
```

- `path`：点分路径；`[]` 表示对数组每个元素应用后续路径（如 `tools[].type`）
- `type`：`string | integer | number | boolean | object | array | null`，可用 `|` 组合（如 `object|null`）；`const` 断言固定取值
- `handled`：`emitted` 网关合成该字段；`parsed` 网关读取并影响 Token 口径；`ignored` 网关不读取，`reason` 必填——这是「前向兼容：未知字段无语义影响则跳过」规则的可测试形式
- `known_deviations`：当前实现与官方类型的已知偏差；偏差字段同时接受官方类型与登记的实际类型（偏差可能只在请求省略该字段时出现），修复后由修复卡删除登记条目
- `samples.document`：官方文档 / SDK 注释中的 usage 形态；测试断言样本顶层字段（加 `sample_path_prefix`）都在矩阵内、且网关归一化结果等于 `expect`

## 更新流程

客户端兼容问题出现时：重新抓取来源 → 对比矩阵字段 → 新增字段先判断语义影响（改变 Token 口径的必须 `parsed`，否则登记 `ignored` 并写原因）→ 更新 `retrieved` → `go test ./internal/relay/ -run TestT188`。
