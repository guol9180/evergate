package relay

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"evergate/internal/store"
)

const e2eChatReply = `{"id":"chatcmpl-e2e","object":"chat.completion","created":1,"model":"upstream-model","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`

func e2eChatBody(n int) string {
	return `{"model":"gateway-model","messages":[{"role":"user","content":"` + strings.Repeat("x", n) + `"}]}`
}

func newBenchUpstream(t testing.TB, handler func(auth string, w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler(r.Header.Get("Authorization"), w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

// BenchmarkGatewayHTTPChat measures the full local client -> gin -> relay ->
// upstream HTTP server path, including auth lookup and upstream response read.
func BenchmarkGatewayHTTPChat(b *testing.B) {
	for _, size := range []int{256, 64 << 10, 1 << 20} {
		b.Run("payload-"+itoa(size), func(b *testing.B) {
			env := newEnv(b)
			up := newBenchUpstream(b, func(auth string, w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, e2eChatReply)
			})
			env.addChannel(b, "e2e", up.URL, 0, []string{"gateway-model"}, map[string]string{"gateway-model": "upstream-model"}, "sk-e2e")
			_, plain := env.addToken(b, "e2e", nil)
			gateway := env.authGateway(b)
			body := e2eChatBody(size)
			client := &http.Client{Transport: gateway.Client().Transport}
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				req, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/chat/completions", strings.NewReader(body))
				if err != nil {
					b.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer "+plain)
				req.Header.Set("Content-Type", "application/json")
				resp, err := client.Do(req)
				if err != nil {
					b.Fatal(err)
				}
				data, readErr := io.ReadAll(resp.Body)
				resp.Body.Close()
				if readErr != nil || resp.StatusCode != http.StatusOK || !strings.Contains(string(data), `"chatcmpl-e2e"`) {
					b.Fatalf("response: status=%d body=%s err=%v", resp.StatusCode, data, readErr)
				}
			}
		})
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [24]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// BenchmarkGatewayStreamingTTFT measures complete local HTTP delivery of an
// upstream SSE stream; it is a regression baseline rather than a production SLO.
func BenchmarkGatewayStreamingTTFT(b *testing.B) {
	env := newEnv(b)
	up := newBenchUpstream(b, func(auth string, w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		writeSSEEvents(w,
			"data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ok\"}}]}\n\n",
			"data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1,\"total_tokens\":4}}\n\n",
			"data: [DONE]\n\n",
		)
	})
	env.addChannel(b, "stream", up.URL, 0, []string{"gateway-model"}, nil, "sk-stream")
	_, plain := env.addToken(b, "stream", nil)
	gateway := env.authGateway(b)
	body := `{"model":"gateway-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	client := &http.Client{Transport: gateway.Client().Transport}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/chat/completions", strings.NewReader(body))
		if err != nil {
			b.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+plain)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			b.Fatal(err)
		}
		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil || resp.StatusCode != http.StatusOK || !strings.Contains(string(data), "data: [DONE]") {
			b.Fatalf("stream response: status=%d body=%s err=%v", resp.StatusCode, data, readErr)
		}
	}
}

// TestGatewayGzipRequestIsRejectedWithoutUpstreamCall exercises an observable
// wire-level boundary that was previously only covered below HTTP.
func TestGatewayGzipRequestIsRejectedWithoutUpstreamCall(t *testing.T) {
	env := newEnv(t)
	up := newBenchUpstream(t, func(auth string, w http.ResponseWriter, r *http.Request) {
		t.Fatal("compressed request must not reach upstream")
	})
	env.addChannel(t, "gzip", up.URL, 0, []string{"gateway-model"}, nil, "sk-gzip")
	_, plain := env.addToken(t, "gzip", nil)
	gateway := env.authGateway(t)

	var compressed strings.Builder
	zw := gzip.NewWriter(&compressed)
	if _, err := io.WriteString(zw, `{"model":"gateway-model","messages":[]}`); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/chat/completions", strings.NewReader(compressed.String()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+plain)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	resp, err := gateway.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("gzip HTTP status = %d, want 400; body=%s", resp.StatusCode, data)
	}
	var envelope struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil || envelope.Error.Message == "" || envelope.Error.Type == "" || envelope.Error.Code == "" {
		t.Fatalf("gzip error must use stable OpenAI envelope: %s", data)
	}
}

// TestGatewayStreamFlushesFirstEventBeforeUpstreamEOF protects the SSE
// zero-buffer redline at the real HTTP boundary.
func TestGatewayStreamFlushesFirstEventBeforeUpstreamEOF(t *testing.T) {
	if testing.Short() {
		t.Skip("timing probe")
	}
	release := make(chan struct{})
	env := newEnv(t)
	up := newBenchUpstream(t, func(auth string, w http.ResponseWriter, r *http.Request) {
		writeSSEEvents(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"first\"}}]}\n\n")
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		writeSSEEvents(w, "data: [DONE]\n\n")
	})
	env.addChannel(t, "flush", up.URL, 0, []string{"gateway-model"}, nil, "sk-flush")
	_, plain := env.addToken(t, "flush", nil)
	gateway := env.authGateway(t)
	body := `{"model":"gateway-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	req, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+plain)
	req.Header.Set("Content-Type", "application/json")

	type result struct {
		resp *http.Response
		err  error
	}
	started := make(chan result, 1)
	go func() {
		resp, err := gateway.Client().Do(req)
		started <- result{resp: resp, err: err}
	}()
	var resp *http.Response
	select {
	case got := <-started:
		if got.err != nil {
			t.Fatal(got.err)
		}
		resp = got.resp
		defer resp.Body.Close()
	case <-time.After(2 * time.Second):
		t.Fatal("gateway did not send response headers before upstream EOF")
	}
	first := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 4096)
		n, _ := resp.Body.Read(buf)
		first <- buf[:n]
	}()
	select {
	case data := <-first:
		if !strings.Contains(string(data), `"content":"first"`) {
			t.Fatalf("first client read = %q", data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first SSE event was buffered until upstream EOF")
	}
	close(release)
	rest, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(rest), "data: [DONE]") {
		t.Fatalf("stream ending missing: %q", rest)
	}
}

// TestGatewayConcurrentHTTPRequests commits concurrent non-stream and stream
// requests through the real HTTP boundary and verifies durable request logs.
func TestGatewayConcurrentHTTPRequests(t *testing.T) {
	if testing.Short() {
		t.Skip("concurrency probe")
	}
	env := newEnv(t)
	up := newBenchUpstream(t, func(auth string, w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"stream":true`) {
			writeSSEEvents(w,
				"data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ok\"}}]}\n\n",
				"data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1,\"total_tokens\":4}}\n\n",
				"data: [DONE]\n\n",
			)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, e2eChatReply)
	})
	env.addChannel(t, "concurrent", up.URL, 0, []string{"gateway-model"}, nil, "sk-concurrent-1", "sk-concurrent-2")
	_, plain := env.addToken(t, "concurrent", nil)
	gateway := env.authGateway(t)
	client := &http.Client{Transport: gateway.Client().Transport}

	const requests = 48
	var wg sync.WaitGroup
	errs := make(chan error, requests)
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stream := i%3 == 0
			body := `{"model":"gateway-model","messages":[{"role":"user","content":"concurrent"}]}`
			if stream {
				body = `{"model":"gateway-model","stream":true,"messages":[{"role":"user","content":"concurrent"}]}`
			}
			req, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/chat/completions", strings.NewReader(body))
			if err != nil {
				errs <- err
				return
			}
			req.Header.Set("Authorization", "Bearer "+plain)
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err != nil {
				errs <- err
				return
			}
			data, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if readErr != nil || resp.StatusCode != http.StatusOK {
				errs <- fmt.Errorf("request %d: status=%d err=%v body=%s", i, resp.StatusCode, readErr, data)
				return
			}
			if stream && !strings.Contains(string(data), "data: [DONE]") {
				errs <- fmt.Errorf("stream request %d missing terminator: %s", i, data)
			}
			if !stream && !strings.Contains(string(data), `"chatcmpl-e2e"`) {
				errs <- fmt.Errorf("non-stream request %d unexpected body: %s", i, data)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if t.Failed() {
		return
	}

	env.logWriter.Close()
	var count int64
	if err := env.db.Model(&store.RequestLog{}).Where("status_code = ?", http.StatusOK).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != requests {
		t.Fatalf("durable request logs = %d, want %d", count, requests)
	}
}

func BenchmarkHTTPUpstreamEchoBaseline(b *testing.B) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, e2eChatReply)
	}))
	defer server.Close()
	body := e2eChatBody(256)
	client := server.Client()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req, _ := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(body))
		resp, err := client.Do(req)
		if err != nil {
			b.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
}
