package relay

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// T193：合成 Response 的缺省字段必须与官方 schema 一致——请求省略时 OpenAI 回显
// metadata {}、tool_choice "auto"、parallel_tool_calls true。Go SDK 的 Response.Metadata 是
// map[string]string，数组 / null 都可能让客户端反序列化失败；流式与非流式共用 responsesEnvelope，两路都覆盖。

// t193Envelope 发一次 R→CC 请求并返回合成 Response：非流式取响应体，流式取 response.completed 的 response。
func t193Envelope(t *testing.T, stream bool, request map[string]any) map[string]any {
	t.Helper()
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		if strings.Contains(body, `"stream":true`) {
			writeSSEEvents(w,
				`data: {"id":"chatcmpl-t193","choices":[{"delta":{"content":"ok"}}]}`+"\n\n",
				"data: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-t193","choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "t193-chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t193", nil)

	request["model"] = "m"
	request["stream"] = stream
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	resp, body := postWithHeaders(t, env.authGateway(t), "/v1/responses", plain, nil, string(raw))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream=%v status = %d body = %s", stream, resp.StatusCode, body)
	}
	if !stream {
		return t188Decode(t, body)
	}
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "data: {") {
			continue
		}
		var event struct {
			Type     string         `json:"type"`
			Response map[string]any `json:"response"`
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
			t.Fatalf("decode sse event: %v", err)
		}
		if event.Type == "response.completed" {
			return event.Response
		}
	}
	t.Fatalf("stream response missing response.completed:\n%s", body)
	return nil
}

func TestT193_SynthesizedEnvelopeDefaultsMatchOfficialSchema(t *testing.T) {
	lookupTool := map[string]any{"type": "function", "name": "lookup", "parameters": map[string]any{"type": "object"}}
	cases := []struct {
		name       string
		request    map[string]any
		metadata   map[string]any
		toolChoice any
		parallel   bool
	}{
		{
			name:       "omitted",
			request:    map[string]any{"input": "hi"},
			metadata:   map[string]any{},
			toolChoice: "auto",
			parallel:   true,
		},
		{
			name:       "explicit_null",
			request:    map[string]any{"input": "hi", "metadata": nil, "tool_choice": nil, "parallel_tool_calls": nil},
			metadata:   map[string]any{},
			toolChoice: "auto",
			parallel:   true,
		},
		{
			name: "populated",
			request: map[string]any{
				"input": "hi", "metadata": map[string]any{"team": "evergate"},
				"tools": []any{lookupTool}, "tool_choice": map[string]any{"type": "function", "name": "lookup"},
				"parallel_tool_calls": false,
			},
			metadata:   map[string]any{"team": "evergate"},
			toolChoice: map[string]any{"type": "function", "name": "lookup"},
			parallel:   false,
		},
	}
	for _, tc := range cases {
		for _, stream := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "/non_stream", true: "/stream"}[stream], func(t *testing.T) {
				envelope := t193Envelope(t, stream, tc.request)

				metadata, ok := envelope["metadata"].(map[string]any)
				if !ok {
					t.Fatalf("metadata = %#v, want object", envelope["metadata"])
				}
				if !reflect.DeepEqual(metadata, tc.metadata) {
					t.Fatalf("metadata = %#v, want %#v", metadata, tc.metadata)
				}
				// Go SDK 形态：必须是 string → string 的对象
				encoded, _ := json.Marshal(envelope["metadata"])
				var typed map[string]string
				if err := json.Unmarshal(encoded, &typed); err != nil {
					t.Fatalf("metadata must unmarshal into map[string]string: %v", err)
				}

				if !reflect.DeepEqual(envelope["tool_choice"], tc.toolChoice) {
					t.Fatalf("tool_choice = %#v, want %#v", envelope["tool_choice"], tc.toolChoice)
				}
				parallel, ok := envelope["parallel_tool_calls"].(bool)
				if !ok || parallel != tc.parallel {
					t.Fatalf("parallel_tool_calls = %#v, want %v", envelope["parallel_tool_calls"], tc.parallel)
				}
			})
		}
	}
}

// 缺省值只影响合成回显：Chat 上游收到的 tool_choice / parallel_tool_calls 仍按原转换语义（省略即不下发）。
func TestT193_DefaultsDoNotLeakIntoChatUpstreamRequest(t *testing.T) {
	env := newEnv(t)
	var got string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		got = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-t193","choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	})
	env.addChannel(t, "t193-chat", up.server.URL, 0, []string{"m"}, nil, "sk-1")
	_, plain := env.addToken(t, "t193-upstream", nil)
	resp, body := postWithHeaders(t, env.authGateway(t), "/v1/responses", plain, nil, `{"model":"m","input":"hi"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	var upstream map[string]any
	if err := json.Unmarshal([]byte(got), &upstream); err != nil {
		t.Fatal(err)
	}
	if _, ok := upstream["tool_choice"]; ok {
		t.Fatalf("tool_choice must stay omitted for Chat upstream when request omits it, got %s", got)
	}
	if _, ok := upstream["parallel_tool_calls"]; ok {
		t.Fatalf("parallel_tool_calls must stay omitted for Chat upstream when request omits it, got %s", got)
	}
}
