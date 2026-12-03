package relay

import (
	"strings"

	"evergate/internal/store"
)

// responsesBaseURL 返回原生 Responses 的基础地址；渠道未单独配置时沿用 BaseURL。
func responsesBaseURL(ch *store.Channel) string {
	if base := strings.TrimSpace(ch.ResponsesBaseURL); base != "" {
		return strings.TrimSuffix(base, "/")
	}
	return strings.TrimSuffix(ch.BaseURL, "/")
}

// messagesBaseURL 返回原生 Messages 的基础地址；渠道未单独配置时沿用 BaseURL。
func messagesBaseURL(ch *store.Channel) string {
	if base := strings.TrimSpace(ch.MessagesBaseURL); base != "" {
		return strings.TrimSuffix(base, "/")
	}
	return strings.TrimSuffix(ch.BaseURL, "/")
}

// messagesNeedsBearer 表示 Messages 端点不是 Anthropic 官方地址，需要同时携带 Bearer 兼容第三方鉴权。
func messagesNeedsBearer(ch *store.Channel) bool {
	return strings.TrimSpace(ch.MessagesBaseURL) != "" || messagesUpstreamPath(ch) != "/v1/messages"
}
