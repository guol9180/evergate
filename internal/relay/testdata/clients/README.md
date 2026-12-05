# 客户端请求语料

> T188：四协议「客户端请求」的脱敏语料，供 `t188_client_corpus_test.go` 做透传不变性与未知字段保留断言。只增不改历史语义：修改已有语料等于改变断言基线，必须另建语料文件并在下表登记。

| 文件 | 客户端 / 版本 | 协议 | 来源 | 脱敏 |
|---|---|---|---|---|
| `codex_0173_responses_request.json` | Codex CLI 0.173.0（`codex exec`） | Responses（原生） | **真实**：隔离 `CODEX_HOME` + 本地捕获服务抓取（T159） | 去除 key / 会话标识 / 本机路径；字段结构、工具声明与提示词形态原样 |
| `claude_code_messages_request.json` | Claude Code（请求形态基线 2026-12） | Anthropic Messages（原生） | **合成**：按 Claude Code 公开请求形态构造——system 提示块 + `cache_control`、工具 `input_schema`、`metadata.user_id`、`thinking` | 无真实数据；`user_id` 为占位 |
| `opencode_chat_request.json` | OpenCode（请求形态基线 2026-12） | Chat Completions（原生） | **合成**：system + user、函数工具、`stream_options.include_usage`、`reasoning_effort` | 无真实数据 |
| `gemini_generate_content_request.json` | Gemini SDK（请求形态基线 2026-12） | Gemini（原生） | **合成**：`systemInstruction`、多轮 `contents`、`generationConfig.thinkingConfig`、`safetySettings`、`functionDeclarations`、`toolConfig` | 无真实数据 |

「合成」语料只证明网关对该形态的透传不变性，不证明对应客户端版本已验证；客户端兼容性以 [客户端兼容矩阵](../../../../docs/agents/客户端兼容矩阵.md) 为准。

## 抓取真实语料

1. 本地起一个只记录请求体的捕获服务（返回 200 + 该协议最小合法响应即可），把它作为客户端的上游 base_url
2. 用真实客户端发一次最小任务，把捕获到的请求体保存为本目录下 `<client>_<version>_<protocol>_request.json`
3. 脱敏：删除 / 替换 `Authorization`、`x-api-key`、`api_key`、`metadata.user_id`、会话 id、本机绝对路径与提示词中的私有代码；**不要改动字段名、嵌套结构与工具 schema 形状**——断言依赖它们
4. 在上表登记来源、客户端版本、抓取日期与脱敏规则；补一条对应的透传用例到 `t188_client_corpus_test.go`

## 许可证

语料随仓库以 MIT 授权；真实语料只包含客户端发往上游的协议结构，不包含客户端源码。
