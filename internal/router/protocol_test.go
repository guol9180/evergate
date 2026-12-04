package router

import (
	"testing"

	"evergate/internal/store"
)

func proto(id int64, protocol, typ string, responses, anthropic, gemini bool, models ...string) *store.Channel {
	return &store.Channel{
		ID: id, Name: "ch" + string(rune('0'+id)), Enabled: true, Priority: 0, Weight: 1,
		Type: typ, Protocol: protocol, Models: models,
		SupportsResponses: responses, SupportsAnthropic: anthropic, SupportsGemini: gemini,
	}
}

// T170 路由矩阵：四协议 × 单协议渠道 / 历史多协议渠道 / 纯 Chat 历史渠道。
func TestSupportsProtocolMatrix(t *testing.T) {
	cases := []struct {
		name     string
		ch       *store.Channel
		protocol string
		want     bool
	}{
		{"chat → chat", proto(1, store.ProtocolChat, "openai-compatible", false, false, false), store.ProtocolChat, true},
		{"chat → responses", proto(1, store.ProtocolResponses, "openai-compatible", true, false, false), store.ProtocolChat, false},
		{"chat → anthropic", proto(1, store.ProtocolAnthropic, "anthropic", false, true, false), store.ProtocolChat, false},
		{"chat → gemini", proto(1, store.ProtocolGemini, "gemini", false, false, true), store.ProtocolChat, false},
		{"responses → responses", proto(1, store.ProtocolResponses, "openai-compatible", true, false, false), store.ProtocolResponses, true},
		{"responses → chat (R→CC fallback)", proto(1, store.ProtocolChat, "openai-compatible", false, false, false), store.ProtocolResponses, false},
		{"responses → anthropic", proto(1, store.ProtocolAnthropic, "anthropic", false, true, false), store.ProtocolResponses, false},
		{"anthropic → anthropic", proto(1, store.ProtocolAnthropic, "anthropic", false, true, false), store.ProtocolAnthropic, true},
		{"anthropic → chat", proto(1, store.ProtocolChat, "openai-compatible", false, false, false), store.ProtocolAnthropic, false},
		{"gemini → gemini", proto(1, store.ProtocolGemini, "gemini", false, false, true), store.ProtocolGemini, true},
		{"gemini → anthropic", proto(1, store.ProtocolAnthropic, "anthropic", false, true, false), store.ProtocolGemini, false},
		// 历史多协议渠道（protocol 为空）按旧声明推断
		{"legacy deepseek chat", proto(1, "", "deepseek", true, true, false), store.ProtocolChat, true},
		{"legacy deepseek responses", proto(1, "", "deepseek", true, true, false), store.ProtocolResponses, true},
		{"legacy deepseek anthropic", proto(1, "", "deepseek", true, true, false), store.ProtocolAnthropic, true},
		{"legacy deepseek gemini", proto(1, "", "deepseek", true, true, false), store.ProtocolGemini, false},
		{"legacy anthropic preset chat", proto(1, "", "anthropic", false, true, false), store.ProtocolChat, false},
		{"legacy gemini preset chat", proto(1, "", "gemini", false, false, true), store.ProtocolChat, false},
		{"legacy pure chat responses", proto(1, "", "openai-compatible", false, false, false), store.ProtocolResponses, false},
		{"legacy pure chat chat", proto(1, "", "openai-compatible", false, false, false), store.ProtocolChat, true},
		{"nil channel", nil, store.ProtocolChat, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SupportsProtocol(tc.ch, tc.protocol); got != tc.want {
				t.Fatalf("SupportsProtocol = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsLegacyMultiprotocol(t *testing.T) {
	if IsLegacyMultiprotocol(proto(1, store.ProtocolChat, "openai-compatible", false, false, false)) {
		t.Fatalf("bound chat channel is not legacy")
	}
	if !IsLegacyMultiprotocol(proto(1, "", "deepseek", true, true, false)) {
		t.Fatalf("unbound channel with extra protocols is legacy")
	}
	if IsLegacyMultiprotocol(proto(1, "", "openai-compatible", false, false, false)) {
		t.Fatalf("unbound pure chat channel is a plain chat channel, not legacy multiprotocol")
	}
}

// Chat 只选 chat 候选；Responses 先 responses 再 chat 回退；别名绑定同样按协议过滤。
func TestRouteAndRouteAliasFilterByProtocol(t *testing.T) {
	r := New(1)
	channels := []*store.Channel{
		proto(1, store.ProtocolChat, "openai-compatible", false, false, false, "m"),
		proto(2, store.ProtocolResponses, "openai-compatible", true, false, false, "m"),
		proto(3, store.ProtocolAnthropic, "anthropic", false, true, false, "m"),
		proto(4, store.ProtocolGemini, "gemini", false, false, true, "m"),
	}
	ids := func(cands []Candidate) []int64 {
		out := make([]int64, 0, len(cands))
		for _, c := range cands {
			out = append(out, c.Channel.ID)
		}
		return out
	}
	if got := ids(r.Route("m", channels, store.ProtocolChat)); len(got) != 1 || got[0] != 1 {
		t.Fatalf("chat route = %v, want [1]", got)
	}
	if got := ids(r.Route("m", channels, store.ProtocolResponses, store.ProtocolChat)); len(got) != 2 {
		t.Fatalf("responses route = %v, want [2 1] in some order", got)
	}
	if got := ids(r.Route("m", channels, store.ProtocolAnthropic)); len(got) != 1 || got[0] != 3 {
		t.Fatalf("anthropic route = %v, want [3]", got)
	}
	if got := ids(r.Route("m", channels, store.ProtocolGemini)); len(got) != 1 || got[0] != 4 {
		t.Fatalf("gemini route = %v, want [4]", got)
	}
	if got := ids(r.Route("m", channels)); len(got) != 4 {
		t.Fatalf("route without protocol filter = %v, want all 4", got)
	}

	byID := map[int64]*store.Channel{1: channels[0], 2: channels[1], 3: channels[2], 4: channels[3]}
	bindings := []AliasBinding{{ChannelID: 1}, {ChannelID: 2}, {ChannelID: 3}, {ChannelID: 4}}
	if got := ids(r.RouteAlias(bindings, byID, store.ProtocolChat)); len(got) != 1 || got[0] != 1 {
		t.Fatalf("chat alias route = %v, want [1]", got)
	}
	if got := ids(r.RouteAlias(bindings, byID, store.ProtocolAnthropic)); len(got) != 1 || got[0] != 3 {
		t.Fatalf("anthropic alias route = %v, want [3]", got)
	}
	if got := ids(r.RouteAlias(bindings, byID, store.ProtocolGemini)); len(got) != 1 || got[0] != 4 {
		t.Fatalf("gemini alias route = %v, want [4]", got)
	}
}

func TestPublicModelCatalogFiltersByProtocol(t *testing.T) {
	channels := []*store.Channel{
		proto(1, store.ProtocolChat, "openai-compatible", false, false, false, "gpt"),
		proto(2, store.ProtocolAnthropic, "anthropic", false, true, false, "claude"),
		proto(3, store.ProtocolGemini, "gemini", false, false, true, "gem"),
	}
	if got := PublicModelCatalog(channels, store.ProtocolAnthropic); len(got) != 1 || got[0] != "claude" {
		t.Fatalf("anthropic catalog = %v, want [claude]", got)
	}
	if got := PublicModelCatalog(channels, store.ProtocolGemini); len(got) != 1 || got[0] != "gem" {
		t.Fatalf("gemini catalog = %v, want [gem]", got)
	}
	if got := PublicModelCatalog(channels, store.ProtocolChat, store.ProtocolResponses); len(got) != 1 || got[0] != "gpt" {
		t.Fatalf("openai catalog = %v, want [gpt]", got)
	}
}

// T179：渠道可作为候选的请求协议——只绑定 Chat 的渠道也服务 responses 请求（R→CC 回退），其余按绑定协议。
func TestCandidateProtocols(t *testing.T) {
	cases := []struct {
		name string
		ch   *store.Channel
		want []string
	}{
		{"chat channel serves chat and responses", proto(1, store.ProtocolChat, "openai-compatible", false, false, false), []string{"chat", "responses"}},
		{"responses channel", proto(1, store.ProtocolResponses, "openai-compatible", true, false, false), []string{"responses"}},
		{"anthropic channel", proto(1, store.ProtocolAnthropic, "anthropic", false, true, false), []string{"anthropic"}},
		{"gemini channel", proto(1, store.ProtocolGemini, "gemini", false, false, true), []string{"gemini"}},
		{"legacy deepseek (chat + responses + anthropic)", proto(1, "", "deepseek", true, true, false), []string{"chat", "responses", "anthropic"}},
		{"disabled channel", &store.Channel{Enabled: false, Protocol: store.ProtocolChat}, nil},
		{"nil channel", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CandidateProtocols(tc.ch); len(got) != len(tc.want) {
				t.Fatalf("CandidateProtocols = %v, want %v", got, tc.want)
			} else {
				for i := range got {
					if got[i] != tc.want[i] {
						t.Fatalf("CandidateProtocols = %v, want %v", got, tc.want)
					}
				}
			}
		})
	}
	if len(BindableProtocols) != 4 {
		t.Fatalf("BindableProtocols = %v", BindableProtocols)
	}
}
