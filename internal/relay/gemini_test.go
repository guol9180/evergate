package relay

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGeminiNativePassthroughNonStream(t *testing.T) {
	env := newEnv(t)
	var gotPath, gotAPIKey, gotAuthorization, gotBody string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("x-goog-api-key")
		gotAuthorization = r.Header.Get("Authorization")
		gotBody = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[{"text":"hi"}]},"finishReason":"STOP","index":0}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2,"thoughtsTokenCount":1,"totalTokenCount":8},"modelVersion":"gemini-2.5-pro"}`))
	})
	env.addGeminiChannel(t, "gemini", up.server.URL, 0, []string{"gemini-alias"}, map[string]string{"gemini-alias": "gemini-2.5-pro"}, "sk-gemini")
	token, plain := env.addToken(t, "gemini-native", nil)
	gateway := env.authGateway(t)

	request := `{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"systemInstruction":{"parts":[{"text":"be nice"}]},"safetySettings":[{"category":"HARM_CATEGORY_HATE_SPEECH","threshold":"BLOCK_NONE"}],"generationConfig":{"temperature":0.2},"tools":[{"functionDeclarations":[{"name":"lookup","description":"d","parameters":{"type":"object","properties":{}}}]}]}`
	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:generateContent", plain, nil, request)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"gemini-2.5-pro"`) {
		t.Fatalf("native response: %d %s", resp.StatusCode, body)
	}
	if gotPath != "/v1beta/models/gemini-2.5-pro:generateContent" || gotAPIKey != "sk-gemini" || gotAuthorization != "" {
		t.Fatalf("upstream path/auth = %s / %q / %q", gotPath, gotAPIKey, gotAuthorization)
	}
	for _, want := range []string{`"systemInstruction"`, `"safetySettings"`, `"generationConfig"`, `"functionDeclarations"`} {
		if !strings.Contains(gotBody, want) {
			t.Fatalf("native body missing %q: %s", want, gotBody)
		}
	}
	if strings.Contains(gotBody, `"model":`) || strings.Contains(gotBody, `"stream":`) {
		t.Fatalf("native body must not be injected with dispatch fields: %s", gotBody)
	}
	logs := logsForToken(t, env, token.ID)
	if len(logs) != 1 || logs[0].PromptTokens != 5 || logs[0].CompletionTokens != 3 {
		t.Fatalf("gemini usage log = %#v", logs)
	}
}

func TestGeminiNativeStreamPassthrough(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w,
			"data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"hel\"}]},\"index\":0}]}\n\n",
			"data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"lo\"}]},\"finishReason\":\"STOP\",\"index\":0}],\"usageMetadata\":{\"promptTokenCount\":7,\"candidatesTokenCount\":2,\"thoughtsTokenCount\":1,\"totalTokenCount\":10}}\n\n",
		)
	})
	env.addGeminiChannel(t, "gemini", up.server.URL, 0, []string{"gemini-alias"}, nil, "sk-gemini")
	token, plain := env.addToken(t, "gemini-stream", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:streamGenerateContent", plain, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"text":"hel"`) || !strings.Contains(body, `"finishReason":"STOP"`) {
		t.Fatalf("native stream missing frames: %s", body)
	}
	if strings.Contains(body, "[DONE]") {
		t.Fatalf("gemini stream must not contain [DONE]: %s", body)
	}
	logs := logsForToken(t, env, token.ID)
	if len(logs) != 1 || logs[0].PromptTokens != 7 || logs[0].CompletionTokens != 3 {
		t.Fatalf("gemini stream usage log = %#v", logs)
	}
}

func TestGeminiNativeStreamFailoverBeforeFirstFrame(t *testing.T) {
	env := newEnv(t)
	failing := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w, "data: {\"error\":{\"code\":503,\"message\":\"busy\",\"status\":\"UNAVAILABLE\"}}\n\n")
	})
	healthy := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\",\"index\":0}]}\n\n")
	})
	env.addGeminiChannel(t, "primary", failing.server.URL, 0, []string{"gemini-alias"}, nil, "sk-a")
	env.addGeminiChannel(t, "backup", healthy.server.URL, 1, []string{"gemini-alias"}, nil, "sk-b")
	token, plain := env.addToken(t, "gemini-failover", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:streamGenerateContent", plain, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"text":"ok"`) {
		t.Fatalf("failover response: %d %s", resp.StatusCode, body)
	}
	if failing.hits.Load() != 1 || healthy.hits.Load() != 1 {
		t.Fatalf("hits = %d/%d", failing.hits.Load(), healthy.hits.Load())
	}
	logs := logsForToken(t, env, token.ID)
	if len(logs) != 1 || len(logs[0].RetryTrace) != 2 || logs[0].RetryTrace[0].ErrorType != "transient" {
		t.Fatalf("failover trace = %#v", logs)
	}
}

func TestGeminiNativeStreamDoesNotRetryAfterFirstFrame(t *testing.T) {
	env := newEnv(t)
	first := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"partial\"}]},\"index\":0}]}\n\n")
	})
	second := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		t.Errorf("must not retry after first Gemini frame")
	})
	env.addGeminiChannel(t, "primary", first.server.URL, 0, []string{"gemini-alias"}, nil, "sk-a")
	env.addGeminiChannel(t, "backup", second.server.URL, 1, []string{"gemini-alias"}, nil, "sk-b")
	_, plain := env.addToken(t, "gemini-no-retry", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:streamGenerateContent", plain, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"text":"partial"`) {
		t.Fatalf("stream response: %d %s", resp.StatusCode, body)
	}
	if first.hits.Load() != 1 || second.hits.Load() != 0 {
		t.Fatalf("hits = %d/%d", first.hits.Load(), second.hits.Load())
	}
}

// T167：Gemini 只做原生直连。只有 Chat 渠道时不桥接，返回稳定错误码且不打上游。
func TestGeminiRequiresNativeChannel(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		t.Errorf("Gemini request must not be bridged to a Chat channel")
	})
	env.addChannel(t, "chat", up.server.URL, 0, []string{"gemini-alias"}, nil, "sk-chat")
	_, plain := env.addToken(t, "gemini-native-required", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:generateContent", plain, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"code":"gemini_native_required"`) {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	resp, body = postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:streamGenerateContent", plain, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"code":"gemini_native_required"`) {
		t.Fatalf("stream status = %d body = %s", resp.StatusCode, body)
	}
	if hits := up.hits.Load(); hits != 0 {
		t.Fatalf("upstream hits = %d, want 0", hits)
	}
}

func TestGeminiAuthAndQueryKey(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"role":"model","parts":[]},"finishReason":"STOP","index":0}]}`))
	})
	env.addGeminiChannel(t, "gemini", up.server.URL, 0, []string{"gemini-alias"}, nil, "sk-gemini")
	_, plain := env.addToken(t, "gemini-auth", nil)
	gateway := env.authGateway(t)

	req, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1beta/models/gemini-alias:generateContent",
		strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("x-goog-api-key", plain)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("x-goog-api-key auth: %d %s", resp.StatusCode, data)
	}
	resp.Body.Close()

	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:generateContent?key=abc", plain, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"code":"api_key_in_query"`) {
		t.Fatalf("query key response: %d %s", resp.StatusCode, body)
	}
}

func TestGeminiCountTokensNativeOnly(t *testing.T) {
	env := newEnv(t)
	var gotPath string
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"totalTokens":42}`))
	})
	env.addGeminiChannel(t, "gemini", up.server.URL, 0, []string{"gemini-alias"}, nil, "sk-gemini")
	_, plain := env.addToken(t, "gemini-count", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:countTokens", plain, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"totalTokens":42`) {
		t.Fatalf("countTokens response: %d %s", resp.StatusCode, body)
	}
	if gotPath != "/v1beta/models/gemini-alias:countTokens" {
		t.Fatalf("countTokens path = %s", gotPath)
	}

	env2 := newEnv(t)
	env2.addChannel(t, "chat", up.server.URL, 0, []string{"gemini-alias"}, nil, "sk-chat")
	_, plain2 := env2.addToken(t, "gemini-count-bridge", nil)
	gateway2 := env2.authGateway(t)
	resp, body = postWithHeaders(t, gateway2, "/v1beta/models/gemini-alias:countTokens", plain2, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"code":"gemini_native_required"`) {
		t.Fatalf("bridge countTokens response: %d %s", resp.StatusCode, body)
	}
}

func TestGeminiUpstreamErrorUsesOpenAIEnvelope(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"contents is required","status":"INVALID_ARGUMENT"}}`))
	})
	env.addGeminiChannel(t, "gemini", up.server.URL, 0, []string{"gemini-alias"}, nil, "sk-gemini")
	_, plain := env.addToken(t, "gemini-error", nil)
	gateway := env.authGateway(t)

	resp, body := postWithHeaders(t, gateway, "/v1beta/models/gemini-alias:generateContent", plain, nil,
		`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"code":"INVALID_ARGUMENT"`) || !strings.Contains(body, `"message":"contents is required"`) {
		t.Fatalf("gemini error envelope = %s", body)
	}
}

func TestGeminiUsageNormalization(t *testing.T) {
	usage := geminiUsage{
		PromptTokenCount: 10, ToolUsePromptTokenCount: 2,
		CandidatesTokenCount: 4, ThoughtsTokenCount: 3, TotalTokenCount: 19,
	}
	n := usage.normalize().withTotal()
	if n.Prompt != 12 || n.Completion != 7 || n.Total != 19 || n.CacheRead != 0 {
		t.Fatalf("gemini usage = %+v", n)
	}
	// Gemini 的 cachedContentTokenCount 是 promptTokenCount 的子集：只拆出缓存读，不重复累加输入。
	cached := (geminiUsage{PromptTokenCount: 12, CandidatesTokenCount: 4, CachedContentTokenCount: 5}).normalize().withTotal()
	if cached.Prompt != 12 || cached.CacheRead != 5 || cached.regularInput() != 7 || cached.Total != 16 {
		t.Fatalf("gemini cached usage = %+v", cached)
	}
}
