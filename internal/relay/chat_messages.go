package relay

import "fmt"

// normalizeChatToolMessages 保证桥接后的 Chat 请求满足工具消息契约：
//   - assistant.tool_calls[].id 非空且全请求唯一；
//   - 每条 role=tool 都带非空 tool_call_id，且该 id 已在前文 assistant.tool_calls 中出现；
//   - 孤立工具输出（上游只给了 name / content）自动补一条配对的 assistant tool_call。
//
// 背景：Codex 历史里存在无 call_id 的 MCP 工具输出（如 browser_tabs）。若原样桥接成
// {"role":"tool","content":...}，严格校验的上游（Command Code）会直接 400
// messages.N.tool_call_id。该归一化在三条入站桥接共用的 Chat 中间格式上兜底。
func normalizeChatToolMessages(messages []chatMessage) []chatMessage {
	if len(messages) == 0 {
		return messages
	}
	out := make([]chatMessage, 0, len(messages)+2)
	used := make(map[string]bool, 8)
	seq := 0
	nextID := func() string {
		for {
			seq++
			id := fmt.Sprintf("call_eg_%d", seq)
			if !used[id] {
				used[id] = true
				return id
			}
		}
	}
	// pending 是最近一条 assistant 消息里尚未被工具结果回应的调用。
	var pending []chatToolCall
	takePending := func(match func(chatToolCall) bool) (chatToolCall, bool) {
		for i, call := range pending {
			if match(call) {
				pending = append(pending[:i], pending[i+1:]...)
				return call, true
			}
		}
		return chatToolCall{}, false
	}

	for _, msg := range messages {
		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			for i := range msg.ToolCalls {
				call := &msg.ToolCalls[i]
				if call.Type == "" {
					call.Type = "function"
				}
				if call.ID == "" || used[call.ID] {
					call.ID = nextID()
				} else {
					used[call.ID] = true
				}
			}
			pending = append(pending[:0], msg.ToolCalls...)
			out = append(out, msg)
			continue
		}

		if msg.Role == "tool" {
			chosen := ""
			// 1) 显式 id 命中本组未回应的调用：直接配对。
			if msg.ToolCallID != "" {
				if call, ok := takePending(func(c chatToolCall) bool { return c.ID == msg.ToolCallID }); ok {
					chosen = call.ID
				}
			}
			// 2) 显式 id 已在更早的 assistant 消息中出现：保留客户端给的 id。
			if chosen == "" && msg.ToolCallID != "" && used[msg.ToolCallID] {
				chosen = msg.ToolCallID
			}
			// 3) 按工具名匹配本组未回应的调用。
			if chosen == "" && msg.ToolName != "" {
				if call, ok := takePending(func(c chatToolCall) bool { return c.Function.Name == msg.ToolName }); ok {
					chosen = call.ID
				}
			}
			// 4) 匿名输出（如 Anthropic tool_result）按顺序取本组第一个未回应的调用；
			// 带名字但名字不匹配时不能乱配，走第 5 步合成工具调用。
			if chosen == "" && msg.ToolName == "" && len(pending) > 0 {
				chosen = pending[0].ID
				pending = pending[1:]
			}
			// 5) 仍然是孤立输出：补一条 assistant tool_call，再放工具消息。
			if chosen == "" {
				name := msg.ToolName
				if name == "" {
					name = "tool"
				}
				id := msg.ToolCallID
				if id == "" || used[id] {
					id = nextID()
				} else {
					used[id] = true
				}
				out = append(out, chatMessage{Role: "assistant", Content: "", ToolCalls: []chatToolCall{{
					ID: id, Type: "function",
					Function: chatCallFunc{Name: name, Arguments: "{}"},
				}}})
				chosen = id
				pending = nil
			}
			msg.ToolCallID = chosen
			msg.ToolName = ""
			out = append(out, msg)
			continue
		}

		// 其他消息结束当前工具组。
		pending = nil
		out = append(out, msg)
	}
	return out
}
