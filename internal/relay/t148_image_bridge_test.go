package relay

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

const chatCompletionOK = `{"id":"chatcmpl-1","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":1,"total_tokens":6}}`

type capturedChatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

// capturedChat 解析 mock 上游收到的 Chat Completions 请求体。
func capturedChat(t *testing.T, body string) capturedChatRequest {
	t.Helper()
	var req capturedChatRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("upstream body is not chat completions: %v %s", err, body)
	}
	return req
}

// contentParts 把 content（string 或数组）统一成数组；string 返回 nil。
func contentParts(content any) []chatContentPart {
	raw, err := json.Marshal(content)
	if err != nil {
		return nil
	}
	var parts []chatContentPart
	if err := json.Unmarshal(raw, &parts); err != nil {
		return nil
	}
	return parts
}

// 三条入站桥接都把图片转成 Chat image_url part；文本与图片按出现顺序保留。
func TestImageBridgedToChatImageURL(t *testing.T) {
	cases := []struct {
		name string
		path string
		body string
		// wantParts 校验最后一条 user 消息的 content 数组
		wantParts []chatContentPart
	}{
		{
			name: "responses input_image with data url and detail",
			path: "/v1/responses",
			body: `{"model":"m","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"what is this"},{"type":"input_image","image_url":"data:image/png;base64,aGk=","detail":"low"}]}]}`,
			wantParts: []chatContentPart{
				{Type: "text", Text: "what is this"},
				{Type: "image_url", ImageURL: &chatImageURL{URL: "data:image/png;base64,aGk=", Detail: "low"}},
			},
		},
		{
			name: "responses input_image with file_id",
			path: "/v1/responses",
			body: `{"model":"m","input":[{"type":"message","role":"user","content":[{"type":"input_image","file_id":"file-abc"}]}]}`,
			wantParts: []chatContentPart{
				{Type: "image_url", ImageURL: &chatImageURL{URL: "file_id:file-abc"}},
			},
		},
		{
			name: "messages image base64 then url",
			path: "/v1/messages",
			body: `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":[{"type":"text","text":"compare"},{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"QUJD"}},{"type":"image","source":{"type":"url","url":"https://example.com/b.png"}}]}]}`,
			wantParts: []chatContentPart{
				{Type: "text", Text: "compare"},
				{Type: "image_url", ImageURL: &chatImageURL{URL: "data:image/jpeg;base64,QUJD"}},
				{Type: "image_url", ImageURL: &chatImageURL{URL: "https://example.com/b.png"}},
			},
		},
		{
			name: "gemini inlineData and fileData",
			path: "/v1beta/models/m:generateContent",
			body: `{"contents":[{"role":"user","parts":[{"text":"look"},{"inlineData":{"mimeType":"image/webp","data":"aGk="}},{"fileData":{"mimeType":"image/png","fileUri":"https://example.com/c.png"}},{"fileData":{"fileUri":"files/xyz"}}]}]}`,
			wantParts: []chatContentPart{
				{Type: "text", Text: "look"},
				{Type: "image_url", ImageURL: &chatImageURL{URL: "data:image/webp;base64,aGk="}},
				{Type: "image_url", ImageURL: &chatImageURL{URL: "https://example.com/c.png"}},
				{Type: "image_url", ImageURL: &chatImageURL{URL: "file_id:files/xyz"}},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newEnv(t)
			var gotBody string
			up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
				gotBody = body
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(chatCompletionOK))
			})
			env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk")
			gateway := env.authGateway(t)
			_, plain := env.addToken(t, "img", nil)

			resp, respBody := authPost(t, gateway, tc.path, plain, tc.body)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d body = %s", resp.StatusCode, respBody)
			}
			req := capturedChat(t, gotBody)
			if len(req.Messages) != 1 || req.Messages[0].Role != "user" {
				t.Fatalf("bridged messages = %#v", req.Messages)
			}
			parts := contentParts(req.Messages[0].Content)
			if len(parts) != len(tc.wantParts) {
				t.Fatalf("content = %#v, want %d parts", req.Messages[0].Content, len(tc.wantParts))
			}
			for i, want := range tc.wantParts {
				if parts[i].Type != want.Type || parts[i].Text != want.Text {
					t.Fatalf("part[%d] = %#v, want %#v", i, parts[i], want)
				}
				if (parts[i].ImageURL == nil) != (want.ImageURL == nil) {
					t.Fatalf("part[%d].image_url = %#v, want %#v", i, parts[i].ImageURL, want.ImageURL)
				}
				if want.ImageURL != nil && *parts[i].ImageURL != *want.ImageURL {
					t.Fatalf("part[%d].image_url = %#v, want %#v", i, parts[i].ImageURL, want.ImageURL)
				}
			}
		})
	}
}

// 图片之外的媒体（PDF / 文件 / 音频 / 视频）以及 assistant 历史里的图片仍显式拒绝，不静默丢弃。
func TestImageBridgeStillRejectsOtherMedia(t *testing.T) {
	cases := []struct {
		name, path, body, want string
	}{
		{
			name: "responses input_file",
			path: "/v1/responses",
			body: `{"model":"m","input":[{"type":"message","role":"user","content":[{"type":"input_file","file_id":"f"}]}]}`,
			want: "input_file",
		},
		{
			name: "responses input_audio",
			path: "/v1/responses",
			body: `{"model":"m","input":[{"type":"message","role":"user","content":[{"type":"input_audio","input_audio":{"data":"aGk=","format":"wav"}}]}]}`,
			want: "input_audio",
		},
		{
			name: "responses input_image without url or file_id",
			path: "/v1/responses",
			body: `{"model":"m","input":[{"type":"message","role":"user","content":[{"type":"input_image"}]}]}`,
			want: "image_url or file_id",
		},
		{
			name: "messages document",
			path: "/v1/messages",
			body: `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":[{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"QUJD"}}]}]}`,
			want: "document",
		},
		{
			name: "messages image with file_id source",
			path: "/v1/messages",
			body: `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":[{"type":"image","source":{"type":"file","file_id":"f"}}]}]}`,
			want: `image block source.type \"file\" cannot be bridged`,
		},
		{
			name: "messages image in assistant history",
			path: "/v1/messages",
			body: `{"model":"m","max_tokens":16,"messages":[{"role":"assistant","content":[{"type":"image","source":{"type":"url","url":"https://example.com/a.png"}}]}]}`,
			want: "image content block can only appear in user messages",
		},
		{
			name: "messages image inside tool_result",
			path: "/v1/messages",
			body: `{"model":"m","max_tokens":16,"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"x","content":[{"type":"image","source":{"type":"url","url":"https://example.com/a.png"}}]}]}]}`,
			want: "tool_result contains an unsupported content block type",
		},
		{
			name: "gemini video inlineData",
			path: "/v1beta/models/m:generateContent",
			body: `{"contents":[{"role":"user","parts":[{"inlineData":{"mimeType":"video/mp4","data":"aGk="}}]}]}`,
			want: "video/mp4 video cannot be bridged",
		},
		{
			name: "gemini fileData in model content",
			path: "/v1beta/models/m:generateContent",
			body: `{"contents":[{"role":"model","parts":[{"fileData":{"fileUri":"https://example.com/a.png"}}]}]}`,
			want: "inlineData/fileData can only appear in user content",
		},
		{
			name: "gemini fileData without fileUri",
			path: "/v1beta/models/m:generateContent",
			body: `{"contents":[{"role":"user","parts":[{"fileData":{"mimeType":"image/png"}}]}]}`,
			want: "fileData requires fileUri",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newEnv(t)
			up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
				t.Errorf("unsupported media must not reach upstream")
			})
			env.addChannel(t, "chat", up.server.URL, 0, []string{"m"}, nil, "sk")
			gateway := env.authGateway(t)
			_, plain := env.addToken(t, "media", nil)

			resp, body := authPost(t, gateway, tc.path, plain, tc.body)
			if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, tc.want) {
				t.Fatalf("status = %d body = %s, want 400 containing %q", resp.StatusCode, body, tc.want)
			}
			if hits := up.hits.Load(); hits != 0 {
				t.Fatalf("upstream hits = %d", hits)
			}
		})
	}
}

// 上游 Chat 响应的 content 为数组且含非文本 part 时，三条出站桥接只取文本、不让整请求失败（与流式口径一致）。
func TestBridgeResponseSkipsNonTextParts(t *testing.T) {
	upstream := `{"id":"chatcmpl-1","created":1700000000,"choices":[{"index":0,"message":{"role":"assistant","content":[{"type":"text","text":"hello "},{"type":"image_url","image_url":{"url":"data:image/png;base64,aGk="}},{"type":"output_text","text":"world"}]},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":1,"total_tokens":6}}`

	t.Run("chat to responses", func(t *testing.T) {
		out, err := convertChatCompletionToResponses([]byte(upstream), "m", time.Now(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"text":"hello world"`) || strings.Contains(string(out), "image_url") {
			t.Fatalf("responses output = %s", out)
		}
	})
	t.Run("chat to messages", func(t *testing.T) {
		out, err := convertChatCompletionToMessages([]byte(upstream), "m", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"text":"hello world"`) || strings.Contains(string(out), "image_url") {
			t.Fatalf("messages output = %s", out)
		}
	})
	t.Run("chat to gemini", func(t *testing.T) {
		out, err := convertChatCompletionToGemini([]byte(upstream), "m")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"text":"hello world"`) || strings.Contains(string(out), "image_url") {
			t.Fatalf("gemini output = %s", out)
		}
	})
	t.Run("plain string content is unchanged", func(t *testing.T) {
		out, err := convertChatCompletionToResponses([]byte(chatCompletionOK), "m", time.Now(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"text":"ok"`) {
			t.Fatalf("responses output = %s", out)
		}
	})
}

// 纯文本请求经三条入站桥接后，content 仍是 string（与改前字节级一致），不因引入 content 数组而变形。
func TestTextOnlyBridgeKeepsStringContent(t *testing.T) {
	cases := []struct {
		name string
		run  func() ([]chatMessage, error)
	}{
		{"responses", func() ([]chatMessage, error) {
			msgs, _, err := responsesToChat([]byte(`{"model":"m","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"a"},{"type":"input_text","text":"b"}]}]}`))
			if err != nil {
				return nil, err
			}
			var req struct {
				Messages []chatMessage `json:"messages"`
			}
			if err := json.Unmarshal(msgs, &req); err != nil {
				return nil, err
			}
			return req.Messages, nil
		}},
		{"messages", func() ([]chatMessage, error) {
			return bridgeMessagesMessage(messagesMessage{Role: "user", Content: json.RawMessage(`[{"type":"text","text":"a"},{"type":"text","text":"b"}]`)})
		}},
		{"gemini", func() ([]chatMessage, error) {
			return bridgeGeminiContent(geminiContent{Role: "user", Parts: []geminiPart{{Text: "a"}, {Text: "b"}}}, "user", map[string][]string{}, new(int))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msgs, err := tc.run()
			if err != nil {
				t.Fatal(err)
			}
			if len(msgs) != 1 {
				t.Fatalf("messages = %#v", msgs)
			}
			if s, ok := msgs[0].Content.(string); !ok || s != "ab" {
				t.Fatalf("content = %#v, want string \"ab\"", msgs[0].Content)
			}
		})
	}
}
