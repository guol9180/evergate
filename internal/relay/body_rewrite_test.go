package relay

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type rewrittenBody struct {
	Model         string `json:"model"`
	StreamOptions struct {
		IncludeUsage *bool `json:"include_usage"`
	} `json:"stream_options"`
	Messages []struct {
		Content string `json:"content"`
	} `json:"messages"`
}

func decodeRewritten(t *testing.T, body []byte) rewrittenBody {
	t.Helper()
	var out rewrittenBody
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode rewritten body: %v (%s)", err, body)
	}
	return out
}

func TestBodyRewriterCachesPerUpstreamModel(t *testing.T) {
	original := []byte(`{"model":"public","stream":true,"messages":[{"content":"hi"}],"stream_options":{"include_usage":false}}`)
	rw := newBodyRewriter(original)

	first, err := rw.rewrite(original, "upstream-1", true)
	if err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	got := decodeRewritten(t, first)
	if got.Model != "upstream-1" || got.StreamOptions.IncludeUsage == nil || !*got.StreamOptions.IncludeUsage {
		t.Fatalf("rewritten body = %+v", got)
	}
	if len(got.Messages) != 1 || got.Messages[0].Content != "hi" {
		t.Fatalf("payload changed: %+v", got.Messages)
	}
	if !strings.Contains(string(original), `"model":"public"`) {
		t.Fatal("original body must not be mutated")
	}

	second, err := rw.rewrite(original, "upstream-1", true)
	if err != nil || &second[0] != &first[0] {
		t.Fatalf("second rewrite should hit the cache (err=%v)", err)
	}
	other, err := rw.rewrite(original, "upstream-2", true)
	if err != nil || decodeRewritten(t, other).Model != "upstream-2" {
		t.Fatalf("per-model cache miss: %v %s", err, other)
	}

	plain, err := rw.rewrite(original, "upstream-1", false)
	if err != nil {
		t.Fatalf("rewrite without usage: %v", err)
	}
	if usage := decodeRewritten(t, plain).StreamOptions.IncludeUsage; usage == nil || *usage {
		t.Fatalf("injectUsage=false should restore the original stream_options, got %v", usage)
	}
}

func TestBodyRewriterFallsBackForBridgeBodies(t *testing.T) {
	original := []byte(`{"model":"public","messages":[]}`)
	rw := newBodyRewriter(original)
	bridge := []byte(`{"model":"public","messages":[{"content":"bridged"}]}`)

	out, err := rw.rewrite(bridge, "upstream", true)
	if err != nil {
		t.Fatalf("rewrite bridge: %v", err)
	}
	got := decodeRewritten(t, out)
	if got.Model != "upstream" || got.Messages[0].Content != "bridged" {
		t.Fatalf("bridge rewrite = %+v", got)
	}
	if again, _ := rw.rewrite(bridge, "upstream", true); &again[0] == &out[0] {
		t.Fatal("bridge bodies must not be cached across attempts")
	}
}

func TestRewriteUpstreamBodyPreservesUnknownTopLevelBytes(t *testing.T) {
	body := []byte(` { "vendor_ext": {"nested":[1,2,3]}, "model": "public", "messages": [ {"content":"x"} ], "stream_options": {"vendor":true} } `)
	out, err := rewriteUpstreamBody(body, `upstream/"x"`, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeRewritten(t, out); got.Model != `upstream/"x"` || got.StreamOptions.IncludeUsage == nil || !*got.StreamOptions.IncludeUsage {
		t.Fatalf("rewritten body = %+v", got)
	}
	if !strings.Contains(string(out), `"nested":[1,2,3]`) || !strings.Contains(string(out), `"vendor":true`) {
		t.Fatalf("unknown bytes were not preserved: %s", out)
	}
}

func TestRewriteUpstreamBodyRejectsInvalidJSON(t *testing.T) {
	for name, body := range map[string][]byte{
		"trailing comma": []byte(`{"model":"public",}`),
		"bad escape":     []byte(`{"model":"pub\qlic"}`),
		"bad number":     []byte(`{"model":"public","n":01}`),
		"mismatched":     []byte(`{"model":"public","messages":[1,2}`),
		"tail garbage":   []byte(`{"model":"public"} trailing`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := rewriteUpstreamBody(body, "upstream", true); err == nil {
				t.Fatalf("invalid JSON accepted: %s", body)
			}
			if _, _, ok := parseChatRequest(body); ok {
				t.Fatalf("parseChatRequest accepted invalid JSON: %s", body)
			}
		})
	}
}

// 对比每次尝试重建（旧路径）与一次解析 + 缓存命中（新路径）在 1MB / 8MB 请求体下的成本。
func BenchmarkBodyRewrite(b *testing.B) {
	for _, size := range []int{1 << 20, 8 << 20} {
		body := bigChatBody(size)
		b.Run(sizeName(size)+"/legacy", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for i := 0; i < b.N; i++ {
				if _, err := rewriteUpstreamBody(body, "upstream", true); err != nil {
					b.Fatalf("legacy rewrite: %v", err)
				}
			}
		})
		b.Run(sizeName(size)+"/cached", func(b *testing.B) {
			rw := newBodyRewriter(body)
			if _, err := rw.rewrite(body, "upstream", true); err != nil {
				b.Fatalf("warm cache: %v", err)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := rw.rewrite(body, "upstream", true); err != nil {
					b.Fatalf("cached rewrite: %v", err)
				}
			}
		})
		b.Run(sizeName(size)+"/first-attempt", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for i := 0; i < b.N; i++ {
				rw := newBodyRewriter(body)
				if _, err := rw.rewrite(body, "upstream", true); err != nil {
					b.Fatalf("first attempt: %v", err)
				}
			}
		})
	}
}

func BenchmarkParseChatRequest(b *testing.B) {
	for _, size := range []int{1 << 20, 8 << 20} {
		body := bigChatBody(size)
		b.Run(sizeName(size), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, _, ok := parseChatRequest(body); !ok {
					b.Fatal("parse failed")
				}
			}
		})
	}
}

func BenchmarkParseUsageChunks(b *testing.B) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"plain-content", []byte(`{"id":"c","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"hello"}}]}`)},
		{"usage", []byte(`{"id":"c","object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var hit hitRecord
				parseUsage(tc.data, &hit)
			}
		})
	}
}

func TestPatchJSONFieldsPreservesUnknownData(t *testing.T) {
	body := []byte(` { "vendor_ext": {"nested":[1,2,3]}, "model": "public", "contents": [ {"parts":[ {"text":"hi"} ]} ] } `)
	out, err := patchJSONFields(body, map[string][]byte{
		"model":  []byte(`"upstream"`),
		"stream": []byte(`true`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"nested":[1,2,3]`) || !strings.Contains(string(out), `"parts":[ {"text":"hi"} ]`) {
		t.Fatalf("unknown payload changed: %s", out)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(out, &wire); err != nil {
		t.Fatalf("patched JSON invalid: %v (%s)", err, out)
	}
	var model string
	var stream bool
	if json.Unmarshal(wire["model"], &model) != nil || model != "upstream" || json.Unmarshal(wire["stream"], &stream) != nil || !stream {
		t.Fatalf("patched fields = %s", out)
	}
}

func TestPatchJSONFieldsHandlesEmptyAndMixedObjects(t *testing.T) {
	for name, body := range map[string][]byte{
		"empty": []byte(`{}`),
		"mixed": []byte(`{"model":"old","vendor":{"x":[1,2]}}`),
	} {
		t.Run(name, func(t *testing.T) {
			out, err := patchJSONFields(body, map[string][]byte{"model": []byte(`"new"`), "stream": []byte(`true`)})
			if err != nil {
				t.Fatal(err)
			}
			var wire map[string]json.RawMessage
			if err := json.Unmarshal(out, &wire); err != nil {
				t.Fatalf("invalid patched JSON: %v (%s)", err, out)
			}
			if string(wire["model"]) != `"new"` || string(wire["stream"]) != `true` {
				t.Fatalf("patched fields = %s", out)
			}
		})
	}
}

func bigChatBody(size int) []byte {
	content := strings.Repeat("x", size)
	return []byte(`{"model":"public","stream":true,"messages":[{"role":"user","content":"` + content + `"}]}`)
}

func sizeName(size int) string {
	return fmt.Sprintf("%dMB", size>>20)
}
