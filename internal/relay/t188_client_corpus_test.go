package relay

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// T188：客户端语料透传不变性。同协议（C→C / R→R / M→M / G→G）请求到达上游时只允许改写鉴权、协议根地址、
// 模型映射（Chat 流式另加官方 stream_options.include_usage）；语料里的每个字段——包括网关不认识的扩展字段——
// 都必须原样到达上游。每条语料跑两遍：原文、注入未知顶层 / 嵌套字段。

const t188UpstreamModel = "upstream-model"

func t188LoadCorpus(t *testing.T, file string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "clients", file))
	if err != nil {
		t.Fatalf("read corpus %s: %v", file, err)
	}
	return body
}

// t188Decode 用 UseNumber 解码，比较时数字按字面量相等，不受 int / float 类型转换影响。
func t188Decode(t *testing.T, body string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, body)
	}
	return doc
}

func t188Clone(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return t188Decode(t, string(raw))
}

// t188Flatten 把嵌套文档压成「路径 → 字面量」，失败时打印差异而不是整包 JSON。
func t188Flatten(prefix string, v any, out map[string]string) {
	switch value := v.(type) {
	case map[string]any:
		if len(value) == 0 && prefix != "" {
			out[prefix] = "{}"
		}
		for key, child := range value {
			next := key
			if prefix != "" {
				next = prefix + "." + key
			}
			t188Flatten(next, child, out)
		}
	case []any:
		if len(value) == 0 {
			out[prefix] = "[]"
		}
		for i, child := range value {
			t188Flatten(prefix+"["+strconv.Itoa(i)+"]", child, out)
		}
	default:
		out[prefix] = fmt.Sprintf("%v", value)
	}
}

func t188AssertEqual(t *testing.T, want, got map[string]any) {
	t.Helper()
	if reflect.DeepEqual(want, got) {
		return
	}
	wantFlat, gotFlat := map[string]string{}, map[string]string{}
	t188Flatten("", want, wantFlat)
	t188Flatten("", got, gotFlat)
	keys := map[string]bool{}
	for key := range wantFlat {
		keys[key] = true
	}
	for key := range gotFlat {
		keys[key] = true
	}
	ordered := make([]string, 0, len(keys))
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Strings(ordered)
	var diff []string
	for _, key := range ordered {
		if wantFlat[key] != gotFlat[key] {
			diff = append(diff, fmt.Sprintf("  %s: want %q, got %q", key, wantFlat[key], gotFlat[key]))
		}
		if len(diff) == 12 {
			break
		}
	}
	t.Fatalf("upstream request body diverged from corpus (allowed rewrites only):\n%s", strings.Join(diff, "\n"))
}

func t188InjectTopLevel(doc map[string]any) {
	doc["x_evergate_probe"] = map[string]any{"nested": []any{json.Number("1"), "two", map[string]any{"three": true}}}
}

func t188NestedMap(t *testing.T, v any, path ...string) map[string]any {
	t.Helper()
	for _, key := range path {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("corpus shape changed: %v is not an object at %s", v, strings.Join(path, "."))
		}
		v = m[key]
	}
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("corpus shape changed: %v is not an object", v)
	}
	return m
}

func t188FirstMap(t *testing.T, items any) map[string]any {
	t.Helper()
	list, ok := items.([]any)
	if !ok {
		t.Fatalf("corpus shape changed: %v is not an array", items)
	}
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			return m
		}
	}
	t.Fatal("corpus shape changed: no object item in array")
	return nil
}

func TestT188_ClientCorpusPassthroughInvariance(t *testing.T) {
	const chatModel = "gpt-5"
	const messagesModel = "claude-sonnet-4-5"
	const geminiModel = "gemini-2.5-pro"
	cases := []struct {
		name       string
		file       string
		public     string
		addChannel func(t *testing.T, env *testEnv, up *countingUpstream)
		path       func(public string) string
		headers    map[string]string
		respond    func(w http.ResponseWriter)
		inject     func(t *testing.T, doc map[string]any)
		expect     func(t *testing.T, sent map[string]any) map[string]any
		byteExact  bool
	}{
		{
			name:   "chat_completions",
			file:   "opencode_chat_request.json",
			public: chatModel,
			addChannel: func(t *testing.T, env *testEnv, up *countingUpstream) {
				env.addChannel(t, "t188-chat", up.server.URL, 0, []string{chatModel}, map[string]string{chatModel: t188UpstreamModel}, "sk-chat")
			},
			path: func(string) string { return "/v1/chat/completions" },
			respond: func(w http.ResponseWriter) {
				writeSSEEvents(w,
					`data: {"id":"chatcmpl-t188","object":"chat.completion.chunk","created":1,"model":"upstream-model","choices":[{"index":0,"delta":{"role":"assistant","content":"ok"}}]}`+"\n\n",
					`data: {"id":"chatcmpl-t188","object":"chat.completion.chunk","created":1,"model":"upstream-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`+"\n\n",
					"data: [DONE]\n\n")
			},
			inject: func(t *testing.T, doc map[string]any) {
				t188InjectTopLevel(doc)
				t188FirstMap(t, doc["messages"])["x_evergate_probe"] = "message-keep"
				firstTool := t188FirstMap(t, doc["tools"])
				firstTool["x_evergate_probe"] = "tool-keep"
				t188NestedMap(t, t188FirstMap(t, doc["tools"]), "function")["x_evergate_probe"] = json.Number("1")
			},
			// Chat 流式：官方 stream_options.include_usage 必须为 true（用量只在最后一个 chunk 给出）。
			expect: func(t *testing.T, sent map[string]any) map[string]any {
				out := t188Clone(t, sent)
				out["model"] = t188UpstreamModel
				if stream, _ := out["stream"].(bool); stream {
					options, _ := out["stream_options"].(map[string]any)
					if options == nil {
						options = map[string]any{}
					}
					options["include_usage"] = true
					out["stream_options"] = options
				}
				return out
			},
		},
		{
			name: "responses_native",
			file: "codex_0173_responses_request.json",
			addChannel: func(t *testing.T, env *testEnv, up *countingUpstream) {
				env.addResponsesChannel(t, "t188-responses", up.server.URL, 0, []string{"gpt-5"}, map[string]string{"gpt-5": t188UpstreamModel}, "sk-responses")
			},
			path: func(string) string { return "/v1/responses" },
			respond: func(w http.ResponseWriter) {
				writeSSEEvents(w,
					"event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_t188\"}}\n\n",
					"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n",
					"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_t188\",\"usage\":{\"input_tokens\":3,\"output_tokens\":1,\"total_tokens\":4}}}\n\n")
			},
			inject: func(t *testing.T, doc map[string]any) {
				t188InjectTopLevel(doc)
				t188FirstMap(t, doc["input"])["x_evergate_probe"] = "input-keep"
				t188FirstMap(t, doc["tools"])["x_evergate_probe"] = json.Number("7")
			},
			expect: func(t *testing.T, sent map[string]any) map[string]any {
				out := t188Clone(t, sent)
				out["model"] = t188UpstreamModel
				return out
			},
		},
		{
			name:    "anthropic_messages",
			file:    "claude_code_messages_request.json",
			public:  messagesModel,
			headers: map[string]string{"anthropic-version": "2023-06-01"},
			addChannel: func(t *testing.T, env *testEnv, up *countingUpstream) {
				env.addAnthropicChannel(t, "t188-anthropic", up.server.URL, 0, []string{messagesModel}, map[string]string{messagesModel: t188UpstreamModel}, "sk-ant")
			},
			path: func(string) string { return "/v1/messages" },
			respond: func(w http.ResponseWriter) {
				writeSSEEvents(w,
					"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_t188\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"upstream-model\",\"content\":[],\"stop_reason\":null,\"stop_sequence\":null,\"usage\":{\"input_tokens\":3,\"output_tokens\":1}}}\n\n",
					"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n",
					"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"ok\"}}\n\n",
					"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n",
					"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\",\"stop_sequence\":null},\"usage\":{\"output_tokens\":1}}\n\n",
					"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
			},
			inject: func(t *testing.T, doc map[string]any) {
				t188InjectTopLevel(doc)
				firstMessage := t188FirstMap(t, doc["messages"])
				firstMessage["x_evergate_probe"] = "message-keep"
				t188FirstMap(t, firstMessage["content"])["x_evergate_probe"] = json.Number("2")
				t188FirstMap(t, doc["tools"])["x_evergate_probe"] = "tool-keep"
			},
			expect: func(t *testing.T, sent map[string]any) map[string]any {
				out := t188Clone(t, sent)
				out["model"] = t188UpstreamModel
				return out
			},
		},
		{
			name:      "gemini",
			file:      "gemini_generate_content_request.json",
			public:    geminiModel,
			byteExact: true,
			addChannel: func(t *testing.T, env *testEnv, up *countingUpstream) {
				env.addGeminiChannel(t, "t188-gemini", up.server.URL, 0, []string{geminiModel}, map[string]string{geminiModel: t188UpstreamModel}, "sk-goog")
			},
			path: func(public string) string { return "/v1beta/models/" + public + ":generateContent" },
			respond: func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP","index":0}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":1,"totalTokenCount":4},"modelVersion":"upstream-model"}`))
			},
			inject: func(t *testing.T, doc map[string]any) {
				t188InjectTopLevel(doc)
				firstContent := t188FirstMap(t, doc["contents"])
				firstContent["x_evergate_probe"] = "content-keep"
				t188FirstMap(t, firstContent["parts"])["x_evergate_probe"] = json.Number("3")
				tools := t188FirstMap(t, doc["tools"])
				t188FirstMap(t, tools["functionDeclarations"])["x_evergate_probe"] = "tool-keep"
			},
			expect: func(t *testing.T, sent map[string]any) map[string]any { return t188Clone(t, sent) },
		},
	}

	for _, tc := range cases {
		for _, variant := range []string{"corpus", "unknown_fields"} {
			t.Run(tc.name+"/"+variant, func(t *testing.T) {
				env := newEnv(t)
				var gotPath string
				up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
					gotPath = r.URL.Path
					tc.respond(w)
				})
				tc.addChannel(t, env, up)
				_, plain := env.addToken(t, "t188-"+tc.name, nil)
				gateway := env.authGateway(t)

				sent := t188Decode(t, string(t188LoadCorpus(t, tc.file)))
				if variant == "unknown_fields" {
					tc.inject(t, sent)
				}
				sentBody, err := json.Marshal(sent)
				if err != nil {
					t.Fatal(err)
				}
				public := tc.public
				if public == "" {
					public, _ = sent["model"].(string)
				}
				resp, body := postWithHeaders(t, gateway, tc.path(public), plain, tc.headers, string(sentBody))
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("status = %d body = %s", resp.StatusCode, body)
				}

				hits, _, bodies := up.snapshot()
				if hits != 1 {
					t.Fatalf("upstream hits = %d, want exactly 1 (no failover expected)", hits)
				}
				if tc.byteExact {
					if bodies[0] != string(sentBody) {
						t.Fatalf("native Gemini request body must be byte-identical:\n sent: %s\n  got: %s", sentBody, bodies[0])
					}
					if want := "/v1beta/models/" + t188UpstreamModel + ":generateContent"; gotPath != want {
						t.Fatalf("upstream path = %q, want %q", gotPath, want)
					}
				}
				want := tc.expect(t, sent)
				if !tc.byteExact && want["model"] != t188UpstreamModel {
					t.Fatalf("test bug: expectation must rewrite model for %s", tc.name)
				}
				t188AssertEqual(t, want, t188Decode(t, bodies[0]))
			})
		}
	}
}
