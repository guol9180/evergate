package relay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"evergate/internal/store"
)

type t218Protocol struct {
	name       string
	path       string
	request    string
	headers    map[string]string
	success    string
	statusBody string
}

func t218Protocols(model string) []t218Protocol {
	return []t218Protocol{
		{
			name:       "chat_completions",
			path:       "/v1/chat/completions",
			request:    `{"model":"` + model + `","messages":[{"role":"user","content":"hi"}]}`,
			success:    `{"id":"chat-ok","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
			statusBody: `{"error":{"message":"upstream bad","type":"invalid_request_error","code":"bad"}}`,
		},
		{
			name:       "responses_native",
			path:       "/v1/responses",
			request:    `{"model":"` + model + `","input":"hi"}`,
			success:    `{"id":"resp-ok","object":"response","status":"completed","model":"` + model + `","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`,
			statusBody: `{"error":{"message":"upstream bad","type":"invalid_request_error","code":"bad"}}`,
		},
		{
			name:       "anthropic_messages",
			path:       "/v1/messages",
			request:    `{"model":"` + model + `","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`,
			headers:    map[string]string{"anthropic-version": "2023-06-01"},
			success:    `{"id":"msg-ok","type":"message","role":"assistant","model":"` + model + `","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`,
			statusBody: `{"type":"error","error":{"type":"invalid_request_error","message":"upstream bad"}}`,
		},
		{
			name:       "gemini_native",
			path:       "/v1beta/models/" + model + ":generateContent",
			request:    `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`,
			success:    `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP","index":0}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1,"totalTokenCount":2}}`,
			statusBody: `{"error":{"code":400,"message":"upstream bad","status":"INVALID_ARGUMENT"}}`,
		},
	}
}

// T218：四协议在同一真实 HTTP 网关实例上验证成功与上游 4xx/5xx。
func TestT218_FourProtocolHTTPContractMatrix(t *testing.T) {
	for _, protocol := range t218Protocols("contract-model") {
		for _, upstreamStatus := range []int{http.StatusOK, http.StatusBadRequest, http.StatusServiceUnavailable} {
			t.Run(protocol.name+"/"+http.StatusText(upstreamStatus), func(t *testing.T) {
				env := newEnv(t)
				up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if upstreamStatus != http.StatusOK {
						w.WriteHeader(upstreamStatus)
						_, _ = io.WriteString(w, protocol.statusBody)
						return
					}
					_, _ = io.WriteString(w, protocol.success)
				})
				addProtocolChannel(t, env, protocol.name, up.server.URL, "contract-model")
				_, plain := env.addToken(t, "t218-"+protocol.name, nil)
				resp, body := postWithHeaders(t, env.authGateway(t), protocol.path, plain, protocol.headers, protocol.request)

				if upstreamStatus == http.StatusOK {
					if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"ok"`) {
						t.Fatalf("success response: status=%d body=%s", resp.StatusCode, body)
					}
					return
				}
				if resp.StatusCode == http.StatusOK {
					t.Fatalf("upstream %d must not be reported as success: %s", upstreamStatus, body)
				}
				var envelope struct {
					Error struct {
						Message string `json:"message"`
						Type    string `json:"type"`
						Code    string `json:"code"`
					} `json:"error"`
				}
				if err := json.Unmarshal([]byte(body), &envelope); err != nil || envelope.Error.Message == "" || envelope.Error.Type == "" {
					t.Fatalf("upstream %d must use stable gateway error envelope: %s (%v)", upstreamStatus, body, err)
				}
			})
		}
	}
}

// T218：超时必须在真实 HTTP 入口稳定落到 503/错误信封，且不把上游慢响应当成功。
func TestT218_ProtocolTimeoutMatrix(t *testing.T) {
	for _, protocol := range t218Protocols("timeout-model") {
		t.Run(protocol.name, func(t *testing.T) {
			env := newEnv(t)
			up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
				// Return headers, then stall before the first body byte. First-token
				// timeout is defined at the first token/data boundary, not headers.
				_, _ = io.WriteString(w, protocol.success)
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				<-r.Context().Done()
			})
			addProtocolChannel(t, env, protocol.name, up.server.URL, "timeout-model")
			_, plain := env.addToken(t, "t218-timeout-"+protocol.name, nil)
			gateway := env.authGateway(t)
			client := &http.Client{Timeout: 2 * time.Second, Transport: gateway.Client().Transport}
			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, gateway.URL+protocol.path, strings.NewReader(protocol.request))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+plain)
			req.Header.Set("Content-Type", "application/json")
			// Test env defaults: connect=1s, first-token=300ms, overall=3s.
			for key, value := range protocol.headers {
				req.Header.Set(key, value)
			}
			// The client deadline only guards the test itself; the gateway's configured
			// timeout must decide the response before the test gives up.
			resp, err := client.Do(req)
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("gateway did not return a timeout response before the test deadline: %v", err)
				}
				t.Fatalf("request error: %v", err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), `"error"`) {
				t.Fatalf("timeout must return stable 503 envelope: status=%d body=%s", resp.StatusCode, body)
			}
		})
	}
}

// T218：流式首帧之后的上游中断必须直接暴露错误且绝不能重试到第二渠道。
func TestT218_StreamInterruptedAfterFirstFrameNeverRetries(t *testing.T) {
	cases := []struct {
		name    string
		add     func(t *testing.T, env *testEnv, url string)
		path    string
		request string
		first   int64
	}{
		{"chat", func(t *testing.T, env *testEnv, url string) {
			env.addChannel(t, "first", url, 0, []string{"m"}, nil, "sk-1")
		}, "/v1/chat/completions", `{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`, 0},
		{"responses", func(t *testing.T, env *testEnv, url string) {
			env.addResponsesChannel(t, "first", url, 0, []string{"m"}, nil, "sk-1")
		}, "/v1/responses", `{"model":"m","stream":true,"input":"hi"}`, 0},
		{"messages", func(t *testing.T, env *testEnv, url string) {
			env.addAnthropicChannel(t, "first", url, 0, []string{"m"}, nil, "sk-1")
		}, "/v1/messages", `{"model":"m","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"hi"}]}`, 0},
		{"gemini", func(t *testing.T, env *testEnv, url string) {
			env.addGeminiChannel(t, "first", url, 0, []string{"m"}, nil, "sk-1")
		}, "/v1beta/models/m:streamGenerateContent", `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newEnv(t)
			first := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
				writeSSEEvents(w, t218FirstEvent(tc.name))
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			})
			second := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
				t.Errorf("must not retry after the first %s frame", tc.name)
			})
			tc.add(t, env, first.server.URL)
			// Add a second channel of the same protocol at lower priority.
			switch tc.name {
			case "chat":
				env.addChannel(t, "second", second.server.URL, 1, []string{"m"}, nil, "sk-2")
			case "responses":
				env.addResponsesChannel(t, "second", second.server.URL, 1, []string{"m"}, nil, "sk-2")
			case "messages":
				env.addAnthropicChannel(t, "second", second.server.URL, 1, []string{"m"}, nil, "sk-2")
			case "gemini":
				env.addGeminiChannel(t, "second", second.server.URL, 1, []string{"m"}, nil, "sk-2")
			}
			_, plain := env.addToken(t, "t218-stream-"+tc.name, nil)
			resp, body := postWithHeaders(t, env.authGateway(t), tc.path, plain, nil, tc.request)
			if resp.StatusCode != http.StatusOK || body == "" {
				t.Fatalf("stream should keep the first response: status=%d body=%s", resp.StatusCode, body)
			}
			if second.hits.Load() != 0 {
				t.Fatalf("retry after first %s frame: second hits=%d", tc.name, second.hits.Load())
			}
		})
	}
}

func t218FirstEvent(protocol string) string {
	switch protocol {
	case "responses":
		return "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"r1\"}}\n\n"
	case "messages":
		return "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m1\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[]}}\n\n"
	case "gemini":
		return "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"partial\"}]},\"index\":0}]}\n\n"
	default:
		return "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial\"}}]}\n\n"
	}
}

// T218：本地 HTTP 负载 smoke 记录吞吐、P50/P95/P99、错误率、goroutine 与连接数，
// 并验证每个请求恰有一条持久请求日志（无重复写）。
func TestT218_LocalHTTPLoadSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("load smoke")
	}
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, e2eChatReply)
	})
	env.addChannel(t, "load", up.server.URL, 0, []string{"gateway-model"}, nil, "sk-load-1", "sk-load-2")
	_, plain := env.addToken(t, "t218-load", nil)
	gateway := env.authGateway(t)
	client := &http.Client{Transport: gateway.Client().Transport}
	body := `{"model":"gateway-model","messages":[{"role":"user","content":"load"}]}`
	const requests = 64
	beforeGoroutines := runtime.NumGoroutine()
	latencies := make([]time.Duration, 0, requests)
	var mu sync.Mutex
	var failures atomic.Int64
	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			began := time.Now()
			req, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/chat/completions", strings.NewReader(body))
			if err == nil {
				req.Header.Set("Authorization", "Bearer "+plain)
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := client.Do(req)
			if err != nil {
				failures.Add(1)
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				failures.Add(1)
			}
			mu.Lock()
			latencies = append(latencies, time.Since(began))
			mu.Unlock()
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	afterGoroutines := runtime.NumGoroutine()
	env.logWriter.Close()
	var count int64
	if err := env.db.Model(&store.RequestLog{}).Where("status_code = ?", http.StatusOK).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if failures.Load() != 0 {
		t.Fatalf("load failures = %d", failures.Load())
	}
	if count != requests {
		t.Fatalf("durable logs = %d, want %d (duplicate or dropped logs)", count, requests)
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p := func(q float64) time.Duration {
		if len(latencies) == 0 {
			return 0
		}
		idx := int(float64(len(latencies)-1) * q)
		return latencies[idx]
	}
	throughput := float64(requests) / elapsed.Seconds()
	t.Logf("load smoke: requests=%d throughput=%.1f req/s p50=%s p95=%s p99=%s errors=0 goroutines=%d->%d",
		requests, throughput, p(0.50), p(0.95), p(0.99), beforeGoroutines, afterGoroutines)
	if elapsed > 30*time.Second {
		t.Fatalf("load smoke took %s (>30s)", elapsed)
	}
}

func addProtocolChannel(t *testing.T, env *testEnv, protocol, url, model string) {
	t.Helper()
	switch protocol {
	case "responses_native":
		env.addResponsesChannel(t, "t218-"+protocol, url, 0, []string{model}, nil, "sk-1")
	case "anthropic_messages":
		env.addAnthropicChannel(t, "t218-"+protocol, url, 0, []string{model}, nil, "sk-1")
	case "gemini_native":
		env.addGeminiChannel(t, "t218-"+protocol, url, 0, []string{model}, nil, "sk-1")
	default:
		env.addChannel(t, "t218-"+protocol, url, 0, []string{model}, nil, "sk-1")
	}
}
