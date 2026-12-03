package relay

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"evergate/internal/httpproxy"
)

// 集成：relay 注入代理注册表后，上游请求必须经过代理服务器，而不是直连上游。
// 假代理直接返回 Chat Completions 响应，省掉 CONNECT 隧道转发。
func TestRelayRoutesUpstreamThroughProxy(t *testing.T) {
	var proxyHits atomic.Int64
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","choices":[{"message":{"role":"assistant","content":"via proxy"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer proxySrv.Close()
	proxyURL, _ := url.Parse(proxySrv.URL)

	// 上游地址故意指向不可达端口：若 relay 直连而非走代理，请求必然失败
	env := newEnv(t)
	reg := httpproxy.NewRegistry()
	reg.Update(httpproxy.NewConfig(proxyURL))
	env.opt.Proxy = reg
	env.addChannel(t, "proxied", "http://127.0.0.1:9/v1", 0, []string{"m"}, nil, "sk")
	gateway := env.authGateway(t)
	_, plain := env.addToken(t, "px", nil)

	resp, body := authPost(t, gateway, "/v1/chat/completions", plain, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if proxyHits.Load() != 1 {
		t.Fatalf("proxy hits = %d, want exactly 1", proxyHits.Load())
	}

	// 关闭代理后同一上游必然不可达：证明请求确实不再经代理
	reg.Update(httpproxy.Config{})
	resp, _ = authPost(t, gateway, "/v1/chat/completions", plain, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode == http.StatusOK {
		t.Fatal("unreachable upstream must fail once the proxy is disabled")
	}
	if proxyHits.Load() != 1 {
		t.Fatalf("disabled proxy must not receive requests, hits = %d", proxyHits.Load())
	}
}
