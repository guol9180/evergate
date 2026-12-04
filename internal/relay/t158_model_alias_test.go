package relay

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"evergate/internal/store"
)

func aliasOKUpstream(t *testing.T) *countingUpstream {
	t.Helper()
	return newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	})
}

// modelsGateway 是带令牌鉴权的 /v1/models 入口（authGateway 不含该路由）。
func (e *testEnv) modelsGateway(t *testing.T) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/v1/models", TokenAuth(e.db, nil, nil), e.HandleModels)
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	return server
}

// createAlias 建别名与绑定；bindings 里 ChannelID=0 时由 fill 回填。
func createAlias(t *testing.T, env *testEnv, name string, bindings []store.ModelAliasBinding) {
	t.Helper()
	alias := store.ModelAlias{Name: name, Enabled: true}
	if err := env.db.Create(&alias).Error; err != nil {
		t.Fatal(err)
	}
	for i := range bindings {
		bindings[i].AliasID = alias.ID
		if bindings[i].Weight == 0 {
			bindings[i].Weight = 1
		}
	}
	if err := env.db.Create(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	env.InvalidateConfig()
}

// 验收 3：别名命中 → 候选来自绑定；两个绑定都应被调度；渠道 1 熔断 → 全部落渠道 2。
func TestModelAliasRoutesToBindingsAndFallsOverOnBreaker(t *testing.T) {
	env := newEnv(t)
	upA, upB := aliasOKUpstream(t), aliasOKUpstream(t)
	env.addChannel(t, "alias-a", upA.server.URL, 0, []string{"vendor-a-model"}, nil, "sk-a")
	env.addChannel(t, "alias-b", upB.server.URL, 0, []string{"vendor-b-model"}, nil, "sk-b")
	createAlias(t, env, "gpt-4o", []store.ModelAliasBinding{
		{ChannelID: channelIDByName(t, env, "alias-a"), UpstreamModel: "vendor-a-model", Priority: 0},
		{ChannelID: channelIDByName(t, env, "alias-b"), UpstreamModel: "vendor-b-model", Priority: 0},
	})

	seenA, seenB := false, false
	for i := 0; i < 12; i++ {
		resp, body := env.chat(t, `{"model":"gpt-4o","messages":[]}`)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("alias request %d: %d %s", i, resp.StatusCode, body)
		}
		_, _, bodiesA := upA.snapshot()
		_, _, bodiesB := upB.snapshot()
		for _, b := range bodiesA {
			if strings.Contains(b, `"model":"vendor-a-model"`) {
				seenA = true
			}
			if strings.Contains(b, `"model":"gpt-4o"`) {
				t.Fatalf("上游不应收到别名，必须是上游模型名: %s", b)
			}
		}
		for _, b := range bodiesB {
			if strings.Contains(b, `"model":"vendor-b-model"`) {
				seenB = true
			}
		}
	}
	if !seenA || !seenB {
		t.Fatalf("同优先级两个绑定都应被调度到: a=%v b=%v (hits a=%d b=%d)", seenA, seenB, upA.hits.Load(), upB.hits.Load())
	}

	// 渠道 A 的该上游模型开路 → 请求全部落 B，且 A 不再被打
	for i := 0; i < 3; i++ {
		env.opt.Breaker.ReportFailure(channelIDByName(t, env, "alias-a"), "vendor-a-model")
	}
	hitsA, _, _ := upA.snapshot()
	for i := 0; i < 5; i++ {
		if resp, body := env.chat(t, `{"model":"gpt-4o","messages":[]}`); resp.StatusCode != http.StatusOK {
			t.Fatalf("breaker-open alias request: %d %s", resp.StatusCode, body)
		}
	}
	if after, _, _ := upA.snapshot(); after != hitsA {
		t.Fatalf("渠道 A 开路期间不应再被调度: before=%d after=%d", hitsA, after)
	}
	env.opt.Breaker.ReportSuccess(channelIDByName(t, env, "alias-a"), "vendor-a-model")
	if got := env.opt.Breaker.State(channelIDByName(t, env, "alias-a"), "vendor-a-model"); got.State != "active" {
		t.Fatalf("渠道 A 应恢复 active，得到 %#v", got)
	}
}

// 验收 3：别名与渠道同名模型并存时别名优先；未命中别名回落 channel.Models。
func TestModelAliasTakesPrecedenceOverSameNameChannelModel(t *testing.T) {
	env := newEnv(t)
	upDirect, upBound := aliasOKUpstream(t), aliasOKUpstream(t)
	env.addChannel(t, "direct", upDirect.server.URL, 0, []string{"gpt-4o"}, nil, "sk-d")
	env.addChannel(t, "bound", upBound.server.URL, 0, []string{"other"}, nil, "sk-bd")
	createAlias(t, env, "gpt-4o", []store.ModelAliasBinding{
		{ChannelID: channelIDByName(t, env, "bound"), UpstreamModel: "gpt-4o-real", Priority: 0},
	})

	if resp, body := env.chat(t, `{"model":"gpt-4o","messages":[]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("alias request: %d %s", resp.StatusCode, body)
	}
	if hits, _, _ := upDirect.snapshot(); hits != 0 {
		t.Fatalf("同名渠道模型不应被调度（别名优先），hits=%d", hits)
	}
	_, _, bodies := upBound.snapshot()
	if len(bodies) == 0 || !strings.Contains(bodies[0], `"model":"gpt-4o-real"`) {
		t.Fatalf("绑定上游应收到的 model=gpt-4o-real，got %v", bodies)
	}
	if resp, body := env.chat(t, `{"model":"other","messages":[]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("non-alias request: %d %s", resp.StatusCode, body)
	}
	if hits, _, _ := upBound.snapshot(); hits < 2 {
		t.Fatalf("未命中别名应回落渠道模型，hits=%d", hits)
	}
}

// 验收 4：/v1/models = 启用别名 ∪ 渠道模型去重排序，别名在前；令牌白名单按别名名授权。
func TestModelAliasCatalogAndTokenAllowList(t *testing.T) {
	env := newEnv(t)
	up := aliasOKUpstream(t)
	env.addChannel(t, "c", up.server.URL, 0, []string{"plain-model"}, nil, "sk-c")
	createAlias(t, env, "zeta-alias", []store.ModelAliasBinding{
		{ChannelID: channelIDByName(t, env, "c"), UpstreamModel: "plain-model", Priority: 0},
	})
	gw := env.modelsGateway(t)
	_, plain := env.addToken(t, "catalog-token", nil)
	resp, body := getWithHeaders(t, gw.URL+"/v1/models", map[string]string{"Authorization": "Bearer " + plain})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("models: %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"zeta-alias"`) || !strings.Contains(body, `"plain-model"`) {
		t.Fatalf("models 应包含别名与渠道模型: %s", body)
	}
	if idx := strings.Index(body, `"zeta-alias"`); idx < 0 || strings.Index(body, `"plain-model"`) < idx {
		t.Fatalf("别名应排在渠道模型之前: %s", body)
	}
	if strings.Count(body, `"plain-model"`) != 1 {
		t.Fatalf("渠道模型去重: %s", body)
	}
	_, aliasToken := env.addToken(t, "alias-only", func(tk *store.Token) { tk.AllowedModels = []string{"zeta-alias"} })
	chatGW := env.authGateway(t)
	if r, b := getWithHeaders(t, gw.URL+"/v1/models", map[string]string{"Authorization": "Bearer " + aliasToken}); r.StatusCode != http.StatusOK ||
		!strings.Contains(b, `"zeta-alias"`) || strings.Contains(b, `"plain-model"`) {
		t.Fatalf("白名单按别名过滤 /v1/models: %d %s", r.StatusCode, b)
	}
	if r, b := postWithHeaders(t, chatGW, "/v1/chat/completions", aliasToken, nil, `{"model":"zeta-alias","messages":[]}`); r.StatusCode != http.StatusOK {
		t.Fatalf("白名单允许别名: %d %s", r.StatusCode, b)
	}
	if r, b := postWithHeaders(t, chatGW, "/v1/chat/completions", aliasToken, nil, `{"model":"plain-model","messages":[]}`); r.StatusCode != http.StatusForbidden {
		t.Fatalf("白名单未含旧名应 403: %d %s", r.StatusCode, b)
	}
}

// 验收 5：日志三字段口径——model=别名、upstream_model=实际上游名、original_model=请求原名。
func TestModelAliasLogsUpstreamModelAndAlias(t *testing.T) {
	env := newEnv(t)
	up := aliasOKUpstream(t)
	env.addChannel(t, "c", up.server.URL, 0, []string{"real-model"}, nil, "sk-c")
	createAlias(t, env, "friendly", []store.ModelAliasBinding{
		{ChannelID: channelIDByName(t, env, "c"), UpstreamModel: "real-model", Priority: 0},
	})
	if resp, body := env.chat(t, `{"model":"friendly","messages":[]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("alias request: %d %s", resp.StatusCode, body)
	}
	env.logWriter.Close()
	var row store.RequestLog
	if err := env.db.Order("id desc").First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Model != "friendly" || row.UpstreamModel != "real-model" || row.OriginalModel != "friendly" {
		t.Fatalf("日志三字段 = model %q upstream %q original %q", row.Model, row.UpstreamModel, row.OriginalModel)
	}
}

// 别名请求带请求级渠道白名单：只保留白名单内的绑定；白名单含未绑定渠道 → 400。
func TestModelAliasRespectsRequestChannelOverride(t *testing.T) {
	env := newEnv(t)
	upA, upB := aliasOKUpstream(t), aliasOKUpstream(t)
	env.addChannel(t, "alias-a", upA.server.URL, 0, []string{"a"}, nil, "sk-a")
	env.addChannel(t, "alias-b", upB.server.URL, 0, []string{"b"}, nil, "sk-b")
	idA, idB := channelIDByName(t, env, "alias-a"), channelIDByName(t, env, "alias-b")
	createAlias(t, env, "duo", []store.ModelAliasBinding{
		{ChannelID: idA, UpstreamModel: "a", Priority: 0},
		{ChannelID: idB, UpstreamModel: "b", Priority: 0},
	})
	gw2 := env.authGateway(t)
	_, duoToken := env.addToken(t, "duo-token", nil)
	for i := 0; i < 6; i++ {
		hdr := map[string]string{"X-EverGate-Config": `{"channels":[` + strconv.FormatInt(idB, 10) + `]}`}
		if resp, b := postWithHeaders(t, gw2, "/v1/chat/completions", duoToken, hdr, `{"model":"duo","messages":[]}`); resp.StatusCode != http.StatusOK {
			t.Fatalf("override request %d: %d %s", i, resp.StatusCode, b)
		}
	}
	if hits, _, _ := upA.snapshot(); hits != 0 {
		t.Fatalf("白名单外的绑定不应被调度，hits=%d", hits)
	}
	if hits, _, _ := upB.snapshot(); hits != 6 {
		t.Fatalf("白名单内的绑定应命中 6 次，hits=%d", hits)
	}
}

// 验收 10：别名候选必须先按请求协议过滤。同一别名绑定 Chat 与 Messages 两个渠道时，
// Chat 请求只命中 Chat 绑定，Messages 请求只命中 Messages 绑定；只有 Chat 绑定的别名不得出现在 Messages 目录。
func TestModelAliasBindingsFilteredByRequestProtocol(t *testing.T) {
	env := newEnv(t)
	chatUp := aliasOKUpstream(t)
	msgUp := newUpstream(t, func(auth, body string, w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/v1/messages") {
			t.Errorf("messages upstream path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-x","content":[{"type":"text","text":"native"}],"usage":{"input_tokens":1,"output_tokens":1}}`))
	})
	env.addChannel(t, "alias-chat", chatUp.server.URL, 0, []string{"vendor-chat"}, nil, "sk-c")
	env.addAnthropicChannel(t, "alias-msg", msgUp.server.URL, 0, []string{"vendor-claude"}, nil, "sk-m")
	createAlias(t, env, "gpt-4o", []store.ModelAliasBinding{
		{ChannelID: channelIDByName(t, env, "alias-chat"), UpstreamModel: "vendor-chat", Priority: 0},
		{ChannelID: channelIDByName(t, env, "alias-msg"), UpstreamModel: "vendor-claude", Priority: 0},
	})
	_, plain := env.addToken(t, "alias-protocol", nil)
	gateway := env.authGateway(t)

	// Chat 请求：12 次全部落 Chat 绑定，Messages 渠道零命中
	for i := 0; i < 12; i++ {
		if resp, body := env.chat(t, `{"model":"gpt-4o","messages":[]}`); resp.StatusCode != http.StatusOK {
			t.Fatalf("chat alias request %d: %d %s", i, resp.StatusCode, body)
		}
	}
	if hits, _, _ := msgUp.snapshot(); hits != 0 {
		t.Fatalf("Messages channel must not receive Chat requests: hits=%d", hits)
	}
	chatHitsBefore, _, _ := chatUp.snapshot()
	if chatHitsBefore != 12 {
		t.Fatalf("chat channel hits = %d, want 12", chatHitsBefore)
	}

	// Messages 请求：只落 Messages 绑定，Chat 渠道零增量
	resp, body := postWithHeaders(t, gateway, "/v1/messages", plain, nil,
		`{"model":"gpt-4o","max_tokens":32,"messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"type":"message"`) {
		t.Fatalf("messages alias request: %d %s", resp.StatusCode, body)
	}
	if hits, _, _ := msgUp.snapshot(); hits != 1 {
		t.Fatalf("messages channel hits = %d, want 1", hits)
	}
	if hits, _, _ := chatUp.snapshot(); hits != chatHitsBefore {
		t.Fatalf("chat channel must not receive Messages requests: before=%d after=%d", chatHitsBefore, hits)
	}

	// 只有 Chat 绑定的别名不得出现在 Anthropic / Gemini 形态的目录
	env.addChannel(t, "chat-only", chatUp.server.URL, 0, []string{"chat-only-model"}, nil, "sk-x")
	createAlias(t, env, "chat-only-alias", []store.ModelAliasBinding{
		{ChannelID: channelIDByName(t, env, "chat-only"), UpstreamModel: "chat-only-model", Priority: 0},
	})
	modelsGw := env.modelsGateway(t)
	resp, body = getWithHeaders(t, modelsGw.URL+"/v1/models", map[string]string{"x-api-key": plain, "anthropic-version": "2023-06-01"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("anthropic catalog: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(body, "chat-only-alias") || !strings.Contains(body, `"gpt-4o"`) {
		t.Fatalf("anthropic catalog must only list aliases with Messages bindings: %s", body)
	}
	_, body = getWithHeaders(t, modelsGw.URL+"/v1/models", map[string]string{"x-api-key": plain})
	if !strings.Contains(body, "chat-only-alias") {
		t.Fatalf("openai catalog must keep chat-only aliases: %s", body)
	}
}
