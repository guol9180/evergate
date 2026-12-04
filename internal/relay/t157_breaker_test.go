package relay

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"evergate/internal/reqconfig"
	"evergate/internal/retry"
	"evergate/internal/router"
	"evergate/internal/store"
)

// 单模型连续 5xx 只开路该组合：同渠道其他模型仍可调度，key 保持 active。
func TestModelBreakerIsolatesChannelModels(t *testing.T) {
	env := newEnv(t)
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		if strings.Contains(body, `"model":"a"`) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
	env.addChannel(t, "only", up.server.URL, 0, []string{"a", "b"}, nil, "sk-1")

	for i := 0; i < 3; i++ {
		if resp, _ := env.chat(t, `{"model":"a","messages":[]}`); resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("第 %d 次 model a 应 503", i+1)
		}
	}
	var ch store.Channel
	if err := env.db.First(&ch, "name = ?", "only").Error; err != nil {
		t.Fatalf("load channel: %v", err)
	}
	if got := env.opt.Breaker.State(ch.ID, "a"); got.State != "open" {
		t.Fatalf("model a 应开路，得到 %#v", got)
	}
	if state := env.pool.StateMachine().State(lookupKeyID(t, env, "sk-1")); state != store.KeyStateActive {
		t.Fatalf("5xx 不应冷却 key，state = %s", state)
	}

	if resp, body := env.chat(t, `{"model":"b","messages":[]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("同渠道 model b 应仍可用: %d %s", resp.StatusCode, body)
	}
	if got := env.opt.Breaker.State(ch.ID, "b"); got.State != "active" {
		t.Fatalf("model b 不应受影响，得到 %#v", got)
	}

	hits, _, _ := up.snapshot()
	if resp, _ := env.chat(t, `{"model":"a","messages":[]}`); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatal("开路期 model a 应 503")
	}
	if after, _, _ := up.snapshot(); after != hits {
		t.Fatalf("开路期不应再打上游: before=%d after=%d", hits, after)
	}
}

// 归因矩阵：401 / 429 驱动 key，5xx / model_not_found 只驱动 breaker。
func TestFailureAttributionMatrix(t *testing.T) {
	env := newEnv(t)
	env.addChannel(t, "attr", "http://127.0.0.1:1", 0, []string{"m"}, nil, "sk-a", "sk-b", "sk-c", "sk-d")
	var ch store.Channel
	if err := env.db.First(&ch, "name = ?", "attr").Error; err != nil {
		t.Fatalf("load channel: %v", err)
	}
	var keys []*store.ChannelKey
	if err := env.db.Where("channel_id = ?", ch.ID).Order("id asc").Find(&keys).Error; err != nil {
		t.Fatalf("load keys: %v", err)
	}
	cand := func(model string) router.Candidate {
		return router.Candidate{Channel: &ch, UpstreamModel: model}
	}

	env.reportAttemptFailure(cand("m-auth"), keys[0].ID, retry.Classification{Kind: retry.KindAuth}, "invalid_api_key")
	if state := env.pool.StateMachine().State(keys[0].ID); state != store.KeyStateDisabled {
		t.Fatalf("401 应禁用 key，state = %s", state)
	}
	if got := env.opt.Breaker.State(ch.ID, "m-auth"); got.State != "active" {
		t.Fatalf("401 不应驱动 breaker，得到 %#v", got)
	}

	env.reportAttemptFailure(cand("m-rate"), keys[1].ID,
		retry.Classification{Kind: retry.KindRateLimited, RetryAfter: 30 * time.Second}, "429")
	if state := env.pool.StateMachine().State(keys[1].ID); state != store.KeyStateCooldown {
		t.Fatalf("429 应冷却 key，state = %s", state)
	}
	if got := env.opt.Breaker.State(ch.ID, "m-rate"); got.State != "active" {
		t.Fatalf("429 不应驱动 breaker，得到 %#v", got)
	}

	env.reportAttemptFailure(cand("m-5xx"), keys[2].ID, retry.Classification{Kind: retry.KindTransient}, "http 500")
	if state := env.pool.StateMachine().State(keys[2].ID); state != store.KeyStateActive {
		t.Fatalf("5xx 不应冷却 key，state = %s", state)
	}
	if got := env.opt.Breaker.State(ch.ID, "m-5xx"); got.Failures != 1 || got.State != "active" {
		t.Fatalf("5xx 应累计 breaker 失败，得到 %#v", got)
	}

	env.reportAttemptFailure(cand("m-missing"), keys[3].ID,
		retry.Classification{Kind: retry.KindModelUnavailable}, "model_not_found")
	if state := env.pool.StateMachine().State(keys[3].ID); state != store.KeyStateActive {
		t.Fatalf("model_not_found 不应冷却 key，state = %s", state)
	}
	if got := env.opt.Breaker.State(ch.ID, "m-missing"); got.Failures != 1 || got.State != "active" {
		t.Fatalf("model_not_found 应累计 breaker 失败，得到 %#v", got)
	}
}

// 全部候选都被熔断时，重试轨迹标注 model_breaker_open，并以 503 返回。
func TestBreakerOpenProducesTraceMarker(t *testing.T) {
	env := newEnv(t)
	env.addChannel(t, "only", "http://127.0.0.1:1", 0, []string{"m"}, nil, "sk-1")
	var ch store.Channel
	if err := env.db.First(&ch, "name = ?", "only").Error; err != nil {
		t.Fatalf("load channel: %v", err)
	}
	for i := 0; i < 3; i++ {
		env.opt.Breaker.ReportFailure(ch.ID, "m")
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	trace, status, _, _ := env.dispatchWithFallbacks(c, &hitRecord{}, []byte(`{"model":"m","messages":[]}`), "m", false, &reqconfig.Config{})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", status)
	}
	if len(trace) != 1 || trace[0].ErrorType != "model_breaker_open" {
		t.Fatalf("重试轨迹应标注 model_breaker_open: %#v", trace)
	}
}
