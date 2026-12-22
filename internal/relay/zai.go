package relay

import (
	"encoding/json"
	"net/url"
	"strings"
)

var zaiDisabledThinking = []byte(`{"type":"disabled"}`)

// applyKtorZAIThinkingPolicy avoids reasoning-only streams on JetBrains clients.
// Ktor waits for visible content and may cancel before ZAI emits the first
// content delta. Explicit client reasoning options always take precedence.
func applyKtorZAIThinkingPolicy(userAgent, baseURL string, stream bool, body []byte) []byte {
	if !stream ||
		!strings.Contains(strings.ToLower(userAgent), "ktor-client") ||
		!isZAICodingBaseURL(baseURL) {
		return body
	}

	members, _, err := scanTopLevelFields(body, "model", "thinking", "reasoning", "reasoning_effort")
	if err != nil {
		return body
	}
	for _, field := range []string{"thinking", "reasoning", "reasoning_effort"} {
		if raw, ok := members[field]; ok && raw.end > raw.start && string(body[raw.start:raw.end]) != "null" {
			return body
		}
	}
	modelSpan, ok := members["model"]
	if !ok {
		return body
	}
	var model string
	if json.Unmarshal(body[modelSpan.start:modelSpan.end], &model) != nil ||
		!strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "glm-") {
		return body
	}
	out, err := patchJSONFields(body, map[string][]byte{"thinking": zaiDisabledThinking})
	if err != nil {
		return body
	}
	return out
}

func isZAICodingBaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(u.Path), "/api/coding/")
}
