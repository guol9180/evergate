package relay

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"evergate/internal/store"
)

// T194：别名候选按绑定优先级排序，会话亲和必须按同一个层级判断「最高优先级组」——
// 高绑定优先级渠道故障期间落到低优先级绑定后，高优先级一恢复，同会话的下一请求必须回到高优先级。

// t194Upstream 可切换失败 / 成功的 Chat 上游，统计命中次数。
func t194Upstream(t *testing.T, name string) (*countingUpstream, *atomic.Bool) {
	t.Helper()
	failing := &atomic.Bool{}
	up := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		if failing.Load() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"upstream exploded","type":"server_error","code":"server_error"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-` + name + `","choices":[{"index":0,"message":{"role":"assistant","content":"` + name + `"},"finish_reason":"stop"}]}`))
	})
	return up, failing
}

func TestT194_AliasStickyDoesNotPinLowerBindingPriority(t *testing.T) {
	env := newEnv(t)
	topUp, topFailing := t194Upstream(t, "top")
	backupUp, _ := t194Upstream(t, "backup")
	// 两条渠道自身优先级相同（0）；层级只由别名绑定优先级表达：0 vs 10
	env.addChannel(t, "top-ch", topUp.server.URL, 0, []string{"up-m"}, nil, "sk-1")
	env.addChannel(t, "backup-ch", backupUp.server.URL, 0, []string{"up-m"}, nil, "sk-2")
	createAlias(t, env, "flash", []store.ModelAliasBinding{
		{ChannelID: 1, UpstreamModel: "up-m", Priority: 0, Weight: 1},
		{ChannelID: 2, UpstreamModel: "up-m", Priority: 10, Weight: 1},
	})
	_, plain := env.addToken(t, "t194", nil)
	gateway := env.authGateway(t)
	const req = `{"model":"flash","messages":[{"role":"user","content":"hi"}]}`

	// 首请求：高优先级故障 → 落到低优先级并成功，亲和记住低优先级
	topFailing.Store(true)
	if resp, body := postWithSession(t, gateway, "/v1/chat/completions", plain, "sess-t194", req); resp.StatusCode != http.StatusOK {
		t.Fatalf("first request: status = %d body = %s", resp.StatusCode, body)
	}
	if topUp.hits.Load() != 1 || backupUp.hits.Load() != 1 {
		t.Fatalf("first request hits: top = %d backup = %d, want 1/1", topUp.hits.Load(), backupUp.hits.Load())
	}
	// 第二请求：高优先级恢复，同会话必须回到高优先级
	topFailing.Store(false)
	resp, body := postWithSession(t, gateway, "/v1/chat/completions", plain, "sess-t194", req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second request: status = %d body = %s", resp.StatusCode, body)
	}
	if topUp.hits.Load() != 2 || backupUp.hits.Load() != 1 {
		t.Fatalf("sticky pinned the lower binding priority: top = %d backup = %d, want top=2 backup=1", topUp.hits.Load(), backupUp.hits.Load())
	}
	if !strings.Contains(body, `"content":"top"`) {
		t.Fatalf("second request must be served by the top binding, body = %s", body)
	}
}

func TestT194_AliasStickyStillWorksInsideSameBindingPriority(t *testing.T) {
	env := newEnv(t)
	aUp, _ := t194Upstream(t, "a")
	bUp, _ := t194Upstream(t, "b")
	env.addChannel(t, "a-ch", aUp.server.URL, 0, []string{"up-m"}, nil, "sk-1")
	env.addChannel(t, "b-ch", bUp.server.URL, 0, []string{"up-m"}, nil, "sk-2")
	createAlias(t, env, "flash", []store.ModelAliasBinding{
		{ChannelID: 1, UpstreamModel: "up-m", Priority: 0, Weight: 1},
		{ChannelID: 2, UpstreamModel: "up-m", Priority: 0, Weight: 1},
	})
	_, plain := env.addToken(t, "t194-same", nil)
	gateway := env.authGateway(t)
	const req = `{"model":"flash","messages":[{"role":"user","content":"hi"}]}`

	resp, first := postWithSession(t, gateway, "/v1/chat/completions", plain, "sess-same", req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first: %d %s", resp.StatusCode, first)
	}
	resp, second := postWithSession(t, gateway, "/v1/chat/completions", plain, "sess-same", req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second: %d %s", resp.StatusCode, second)
	}
	// 同层内亲和：两次都落在同一渠道（加权随机在首请求已决定）
	if aUp.hits.Load() != bUp.hits.Load() && aUp.hits.Load()+bUp.hits.Load() != 2 {
		t.Fatalf("unexpected hits a=%d b=%d", aUp.hits.Load(), bUp.hits.Load())
	}
	if (aUp.hits.Load() == 2 && bUp.hits.Load() != 0) || (bUp.hits.Load() == 2 && aUp.hits.Load() != 0) {
		t.Fatalf("affinity must keep the session on the channel chosen first: a=%d b=%d", aUp.hits.Load(), bUp.hits.Load())
	}
	if first != second {
		t.Fatalf("same session should get the same channel: first=%s second=%s", first, second)
	}
}

func TestT194_AliasWithoutSessionFollowsBindingPriority(t *testing.T) {
	env := newEnv(t)
	topUp, _ := t194Upstream(t, "top")
	backupUp, _ := t194Upstream(t, "backup")
	env.addChannel(t, "top-ch", topUp.server.URL, 0, []string{"up-m"}, nil, "sk-1")
	env.addChannel(t, "backup-ch", backupUp.server.URL, 0, []string{"up-m"}, nil, "sk-2")
	createAlias(t, env, "flash", []store.ModelAliasBinding{
		{ChannelID: 1, UpstreamModel: "up-m", Priority: 0, Weight: 1},
		{ChannelID: 2, UpstreamModel: "up-m", Priority: 10, Weight: 1},
	})
	_, plain := env.addToken(t, "t194-nosession", nil)
	gateway := env.authGateway(t)
	if resp, body := postWithSession(t, gateway, "/v1/chat/completions", plain, "", `{"model":"flash","messages":[{"role":"user","content":"hi"}]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if topUp.hits.Load() != 1 || backupUp.hits.Load() != 0 {
		t.Fatalf("without session the highest binding priority must win: top = %d backup = %d", topUp.hits.Load(), backupUp.hits.Load())
	}
}
