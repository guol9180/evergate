package admin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"evergate/internal/breaker"
	"evergate/internal/config"
	"evergate/internal/health"
	"evergate/internal/pool"
	"evergate/internal/settings"
	"evergate/internal/store"
)

// TestMain 把 bcrypt 开销降到最小：几乎每个用例都要建管理员、首登改密再登录，默认开销在 -race 下让整包跑 4 分钟以上。
func TestMain(m *testing.M) {
	restore := store.SetBcryptCostForTest(bcrypt.MinCost)
	code := m.Run()
	restore()
	os.Exit(code)
}

type testEnv struct {
	engine  *gin.Engine
	db      *gorm.DB
	dbPath  string
	gw      *httptest.Server
	pool    *pool.Manager
	breaker *breaker.Manager
	setting *settings.Manager
	master  string
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	return newEnvOpts(t, true)
}

// newEnvWithoutAdmin 用于首启设置流程：admins 表保持为空。
func newEnvWithoutAdmin(t *testing.T) *testEnv {
	t.Helper()
	return newEnvOpts(t, false)
}

func newEnvOpts(t testing.TB, withAdmin bool) *testEnv {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if withAdmin {
		if _, err := store.EnsureAdmin(db, store.DefaultAdminUsername, "admin123"); err != nil {
			t.Fatalf("ensure admin: %v", err)
		}
	}
	master, _ := store.GenerateRandomKey()
	settingMgr, err := settings.Load(db, config.Default(), func() time.Time { return time.Now().UTC() })
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	pl := pool.NewManager(3, pool.DefaultCooldownSchedule, func() time.Time { return time.Now().UTC() })
	breakerMgr := breaker.NewManager(3, time.Minute, 30*time.Minute, func() time.Time { return time.Now().UTC() })
	prober := health.NewProber(health.ProberOptions{
		DB: db, MasterKey: master, Pool: pl, Now: func() time.Time { return time.Now().UTC() },
	})
	api := New(Options{
		DB: db, MasterKey: master, Pool: pl, Session: NewSessionManager("test-secret", time.Hour),
		Settings: settingMgr, Health: prober, Breaker: breakerMgr,
		ConfigPath: filepath.Join(t.TempDir(), "evergate.yml"), DBPath: dbPath,
		DataDir: filepath.Join(t.TempDir(), "data"), ConfigSource: "default",
		Playground: func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true, "data": gin.H{"stub": true}}) },
	})
	gin.SetMode(gin.TestMode)
	e := gin.New()
	api.RegisterRoutes(e)
	gw := httptest.NewServer(e)
	t.Cleanup(gw.Close)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return &testEnv{engine: e, db: db, dbPath: dbPath, gw: gw, pool: pl, breaker: breakerMgr, setting: settingMgr, master: master}
}

func (e *testEnv) req(t *testing.T, method, path, cookie, body string) (int, string, *http.Response) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, e.gw.URL+path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.Header.Set("Cookie", CookieName+"="+cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, string(data), resp
}

func login(t *testing.T, e *testEnv, user, pass string) (string, string) {
	code, body, resp := e.req(t, "POST", "/admin/api/auth/login", "", fmt.Sprintf(`{"username":%q,"password":%q}`, user, pass))
	if code != 200 {
		t.Fatalf("login: %d %s", code, body)
	}
	cookie := resp.Header.Get("Set-Cookie")
	if !strings.Contains(cookie, CookieName+"=") {
		t.Fatal("login should set session cookie")
	}
	value := strings.Split(strings.Split(cookie, CookieName+"=")[1], ";")[0]
	return value, body
}

func TestLoginRejectsEmptyCredentialsWithReadableMessage(t *testing.T) {
	env := newEnv(t)
	code, body, _ := env.req(t, "POST", "/admin/api/auth/login", "", `{"username":"","password":""}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "请输入用户名和密码") {
		t.Fatalf("empty credentials: %d %s", code, body)
	}
}

func TestAuthFlowAndForcedPasswordChange(t *testing.T) {
	env := newEnv(t)
	// 错误密码
	if code, body, _ := env.req(t, "POST", "/admin/api/auth/login", "", `{"username":"admin","password":"wrong"}`); code != 401 {
		t.Fatalf("wrong password: %d %s", code, body)
	}
	// 正确登录 → 返回 must_change_password
	cookie, body := login(t, env, "admin", "admin123")
	if !strings.Contains(body, `"must_change_password":true`) {
		t.Fatalf("首次登录应要求改密: %s", body)
	}
	// me 可用
	if code, body, _ := env.req(t, "GET", "/admin/api/auth/me", cookie, ""); code != 200 || !strings.Contains(body, "admin") {
		t.Fatalf("me: %d %s", code, body)
	}
	// 未改密前其他接口 403
	if code, body, _ := env.req(t, "GET", "/admin/api/channels", cookie, ""); code != 403 || !strings.Contains(body, "must_change_password") {
		t.Fatalf("改密前应 403: %d %s", code, body)
	}
	// 旧密码错误
	if code, _, _ := env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"bad","new_password":"newpass123"}`); code != 401 {
		t.Fatal("旧密码错误应 401")
	}
	// 改密成功
	oldCookie := cookie
	code, body, resp := env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	if code != 200 {
		t.Fatalf("change password: %d %s", code, body)
	}
	// 改密会轮换会话密钥并重签当前会话：后续请求必须用新 Cookie
	cookie = sessionCookie(t, resp)
	// 改密后可访问
	if code, body, _ := env.req(t, "GET", "/admin/api/channels", cookie, ""); code != 200 {
		t.Fatalf("改密后应放行: %d %s", code, body)
	}
	if code, _, _ := env.req(t, "GET", "/admin/api/channels", oldCookie, ""); code != 401 {
		t.Fatal("改密前的会话应被吊销")
	}
	// 旧密码不能登录，新密码可以
	if code, _, _ := env.req(t, "POST", "/admin/api/auth/login", "", `{"username":"admin","password":"admin123"}`); code != 401 {
		t.Fatal("旧密码应失效")
	}
	login(t, env, "admin", "newpass123")
	// 未登录访问
	if code, _, _ := env.req(t, "GET", "/admin/api/channels", "", ""); code != 401 {
		t.Fatal("未登录应 401")
	}
}

func TestLoginRateLimitsRepeatedFailures(t *testing.T) {
	env := newEnv(t)
	for i := 0; i < loginFailureLimit; i++ {
		code, _, _ := env.req(t, "POST", "/admin/api/auth/login", "",
			`{"username":"admin","password":"wrong-password"}`)
		if code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, code)
		}
	}
	code, body, resp := env.req(t, "POST", "/admin/api/auth/login", "",
		`{"username":"admin","password":"admin123"}`)
	if code != http.StatusTooManyRequests || !strings.Contains(body, "登录尝试过多") {
		t.Fatalf("blocked login = %d %s", code, body)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("blocked login must include Retry-After")
	}
}

func TestSystemUpdateStatusRequiresAuth(t *testing.T) {
	env := newEnv(t)
	code, _, _ := env.req(t, "GET", "/admin/api/system/update", "", "")
	if code != http.StatusUnauthorized {
		t.Fatalf("update status without session = %d, want 401", code)
	}
}

func TestPlaygroundRequiresAdminSession(t *testing.T) {
	env := newEnv(t)
	if code, _, _ := env.req(t, "POST", "/admin/api/playground", "", `{"model":"m","prompt":"hi"}`); code != http.StatusUnauthorized {
		t.Fatalf("未登录调用 playground = %d, want 401", code)
	}
	// 关闭首登改密标记，验证已登录会话可进入 Playground handler。
	if err := env.db.Model(&store.Admin{}).Where("username = ?", "admin").Update("must_change_password", false).Error; err != nil {
		t.Fatalf("update admin: %v", err)
	}
	cookie, _ := login(t, env, "admin", "admin123")
	code, body, _ := env.req(t, "POST", "/admin/api/playground", cookie, `{"model":"m","prompt":"hi"}`)
	if code != http.StatusOK || !strings.Contains(body, `"stub":true`) {
		t.Fatalf("登录后 playground = %d %s", code, body)
	}
}

func TestSystemSettingsHotUpdate(t *testing.T) {
	env := newEnv(t)
	// 未登录禁止读取
	if code, _, _ := env.req(t, "GET", "/admin/api/system/settings", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("settings without session = %d, want 401", code)
	}
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "GET", "/admin/api/system/settings", cookie, "")
	if code != http.StatusOK {
		t.Fatalf("get settings: %d %s", code, body)
	}
	if strings.Contains(body, "master_key") || strings.Contains(body, "session_secret") || strings.Contains(body, "sqlite_path") {
		t.Fatalf("系统设置接口泄漏引导敏感字段: %s", body)
	}
	if !strings.Contains(body, `"source":"evergate.yml"`) || !strings.Contains(body, `"hot_update_enabled":true`) {
		t.Fatalf("设置响应缺少来源/热更新说明: %s", body)
	}
	if !strings.Contains(body, `"config_path":`) || !strings.Contains(body, `"data_dir":`) || !strings.Contains(body, `"config_source":"default"`) {
		t.Fatalf("设置响应缺少只读路径信息: %s", body)
	}

	current := env.setting.Snapshot()
	invalid := current
	invalid.ConnectTimeoutMS = 0
	payload, _ := json.Marshal(invalid)
	if code, body, _ = env.req(t, "PUT", "/admin/api/system/settings", cookie, string(payload)); code != http.StatusBadRequest {
		t.Fatalf("invalid settings = %d %s", code, body)
	}
	if env.setting.Snapshot().ConnectTimeoutMS != current.ConnectTimeoutMS {
		t.Fatal("非法配置不应产生部分更新")
	}

	next := current
	next.FirstTokenTimeoutMS = 45_000
	next.RetryChannels = 5
	next.CooldownFailThreshold = 4
	next.LogRetentionDays = 21
	payload, _ = json.Marshal(next)
	if code, body, _ = env.req(t, "PUT", "/admin/api/system/settings", cookie, string(payload)); code != http.StatusOK {
		t.Fatalf("update settings: %d %s", code, body)
	}
	got := env.setting.Snapshot()
	if got.FirstTokenTimeoutMS != 45_000 || got.RetryChannels != 5 || got.CooldownFailThreshold != 4 || got.LogRetentionDays != 21 {
		t.Fatalf("热更新快照不正确: %#v", got)
	}
	if got.Source != settings.SourceDatabase {
		t.Fatalf("更新后 source = %q, want database", got.Source)
	}
	var row store.RuntimeSetting
	if err := env.db.First(&row, "id = ?", 1).Error; err != nil {
		t.Fatalf("read settings row: %v", err)
	}
	if row.FirstTokenTimeoutMS != 45_000 || row.Source != settings.SourceDatabase {
		t.Fatalf("设置未持久化: %#v", row)
	}
}

func TestChannelAndKeyManagement(t *testing.T) {
	env := newEnv(t)
	login(t, env, "admin", "admin123")
	// 改密解锁
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	// T170：一个渠道只能绑定一个协议；同时声明多个能力必须被拒绝。
	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie, `{"name":"multi","type":"openai-compatible","base_url":"https://api.example.com/v1/","models":["gpt-x"],"supports_responses":true,"supports_anthropic":true,"supports_gemini":true}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "只能绑定一个协议") {
		t.Fatalf("multi-protocol channel must be rejected: %d %s", code, body)
	}
	// 创建单协议渠道：protocol 为唯一事实源，supports_anthropic 由它派生
	code, body, _ = env.req(t, "POST", "/admin/api/channels", cookie, `{"name":"test-ch","type":"openai-compatible","protocol":"anthropic","base_url":"https://api.example.com/v1/","models":["gpt-x","gpt-y"],"priority":1,"weight":2}`)
	if code != 200 || !strings.Contains(body, `"id":1`) || !strings.Contains(body, `"protocol":"anthropic"`) {
		t.Fatalf("create channel: %d %s", code, body)
	}
	// 预设渠道：preset_id 原样落库并回传；模型列表允许留空（保存后拉取）
	pcode, pbody, _ := env.req(t, "POST", "/admin/api/channels", cookie, `{"name":"preset-ch","type":"openai-compatible","preset_id":"bigmodel","base_url":"https://api.example.com/v1","models":[]}`)
	if pcode != 200 || !strings.Contains(pbody, `"preset_id":"bigmodel"`) || !strings.Contains(pbody, `"id":2`) {
		t.Fatalf("create preset channel without models: %d %s", pcode, pbody)
	}
	if pcode, pbody, _ = env.req(t, "PUT", "/admin/api/channels/2", cookie, `{"name":"preset-ch","type":"openai-compatible","preset_id":"","base_url":"https://api.example.com/v1","models":["m"]}`); pcode != 200 || !strings.Contains(pbody, `"preset_id":""`) {
		t.Fatalf("switch preset channel to custom: %d %s", pcode, pbody)
	}
	if !strings.Contains(body, `"supports_anthropic":true`) || strings.Contains(body, `"supports_responses":true`) || strings.Contains(body, `"supports_gemini":true`) {
		t.Fatalf("anthropic channel must only expose the Messages capability: %s", body)
	}
	// 批量导入 key（多行）
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, `{"keys":"sk-plaintext-aaa\r\nsk-plaintext-bbb\n\n  \r\nsk-plaintext-ccc"}`)
	if code != 200 || !strings.Contains(body, `"added":3`) {
		t.Fatalf("batch keys: %d %s", code, body)
	}
	// 详情：不回显密文与明文（验收 #9）
	code, body, _ = env.req(t, "GET", "/admin/api/channels/1", cookie, "")
	if code != 200 {
		t.Fatalf("get channel: %d %s", code, body)
	}
	if strings.Contains(body, "sk-plaintext") || strings.Contains(body, "key_cipher") {
		t.Fatalf("接口泄漏明文或密文: %s", body)
	}
	if !strings.Contains(body, `"key_count":3`) {
		t.Fatalf("key 计数错误: %s", body)
	}
	// key 状态字段存在
	if !strings.Contains(body, `"state":"active"`) {
		t.Fatalf("key 应含状态: %s", body)
	}
	// 更新渠道
	if code, body, _ = env.req(t, "PUT", "/admin/api/channels/1", cookie, `{"name":"test-ch","type":"openai-compatible","base_url":"https://api.example.com/v1","models":["gpt-z"],"priority":0,"weight":1,"supports_responses":false,"supports_anthropic":false,"supports_gemini":false}`); code != 200 || !strings.Contains(body, `"supports_responses":false`) || !strings.Contains(body, `"supports_anthropic":false`) || !strings.Contains(body, `"supports_gemini":false`) {
		t.Fatal("update channel failed")
	}
	// 启停
	if code, body, _ = env.req(t, "POST", "/admin/api/channels/1/toggle", cookie, `{"enabled":false}`); code != 200 || !strings.Contains(body, `"enabled":false`) {
		t.Fatalf("toggle: %d %s", code, body)
	}
	// 列表含状态与 key 计数
	if code, body, _ = env.req(t, "GET", "/admin/api/channels", cookie, ""); code != 200 || !strings.Contains(body, `"key_count":3`) {
		t.Fatalf("list channels: %d %s", code, body)
	}
	// 删除单个 key
	if code, _, _ = env.req(t, "DELETE", "/admin/api/keys/1", cookie, ""); code != 200 {
		t.Fatal("delete key failed")
	}
	// 删除渠道（级联 keys）
	if code, _, _ = env.req(t, "DELETE", "/admin/api/channels/1", cookie, ""); code != 200 {
		t.Fatal("delete channel failed")
	}
	var keyCount int64
	env.db.Model(&store.ChannelKey{}).Count(&keyCount)
	if keyCount != 0 {
		t.Fatalf("渠道删除应级联删除 key: %d", keyCount)
	}
}

func TestChannelValidationRejectsInvalidConfiguration(t *testing.T) {
	env := newEnv(t)
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	cases := []struct {
		name string
		body string
		want string
	}{
		{"unsupported scheme", `{"name":"bad","type":"openai","base_url":"file:///tmp/api","models":["m"]}`, "http(s)"},
		{"zero weight", `{"name":"bad","type":"openai","base_url":"https://api.example/v1","models":["m"],"weight":0}`, "weight"},
		{"blank model", `{"name":"bad","type":"openai","base_url":"https://api.example/v1","models":["  "]}`, "models[0]"},
		{"mapping alias missing", `{"name":"bad","type":"openai","base_url":"https://api.example/v1","models":["public"],"model_mapping":{"alias":"upstream"}}`, "不在 models"},
		{"invalid timeout", `{"name":"bad","type":"openai","base_url":"https://api.example/v1","models":["m"],"timeout_config":{"first_token_sec":30,"overall_sec":10}}`, "overall_sec"},
		{"overall below default first token", `{"name":"bad","type":"openai","base_url":"https://api.example/v1","models":["m"],"timeout_config":{"overall_sec":10}}`, "有效 connect/first_token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie, tc.body)
			if code != http.StatusBadRequest || !strings.Contains(body, tc.want) {
				t.Fatalf("status = %d body = %s, want 400 + %q", code, body, tc.want)
			}
		})
	}
	var count int64
	if err := env.db.Model(&store.Channel{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("invalid channels persisted: %d", count)
	}
}

func TestChannelManualProbePersistsHealthView(t *testing.T) {
	env := newEnv(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" || r.Header.Get("Authorization") != "Bearer sk-probe" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie, fmt.Sprintf(`{"name":"probe","type":"openai-compatible","base_url":%q,"models":["test-model"]}`, server.URL))
	if code != http.StatusOK {
		t.Fatalf("create channel: %d %s", code, body)
	}
	if code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, `{"keys":"sk-probe"}`); code != http.StatusOK {
		t.Fatalf("add key: %d %s", code, body)
	}
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/test", cookie, "")
	if code != http.StatusOK {
		t.Fatalf("manual probe: %d %s", code, body)
	}
	for _, want := range []string{`"ok":true`, `"result":"success"`, `"status":"active"`, `"status_code":200`} {
		if !strings.Contains(body, want) {
			t.Fatalf("manual probe response missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, "sk-probe") || strings.Contains(body, "key_cipher") {
		t.Fatalf("manual probe leaked key material: %s", body)
	}

	code, body, _ = env.req(t, "GET", "/admin/api/channels", cookie, "")
	if code != http.StatusOK {
		t.Fatalf("list channels: %d %s", code, body)
	}
	for _, want := range []string{`"available_key_count":1`, `"last_probe_result":"success"`, `"next_probe_at":`} {
		if !strings.Contains(body, want) {
			t.Fatalf("channel health view missing %s: %s", want, body)
		}
	}
	var ch store.Channel
	if err := env.db.First(&ch, 1).Error; err != nil {
		t.Fatalf("read channel: %v", err)
	}
	if ch.Status != store.ChannelStatusActive || ch.LastProbeStatusCode != http.StatusOK || ch.LastProbeAt == nil || ch.NextProbeAt == nil {
		t.Fatalf("channel probe row = %#v", ch)
	}

	cipher, err := store.Encrypt("sk-bad", env.master)
	if err != nil {
		t.Fatalf("encrypt bad key: %v", err)
	}
	bad := &store.Channel{
		Name: "bad", Type: "openai-compatible", BaseURL: server.URL,
		Models: []string{"test-model"}, Enabled: true, Status: store.ChannelStatusActive,
		LastProbeResult: health.ProbeResultFailure,
	}
	if err := env.db.Create(bad).Error; err != nil {
		t.Fatalf("create bad channel: %v", err)
	}
	if err := env.db.Create(&store.ChannelKey{ChannelID: bad.ID, KeyCipher: cipher, Enabled: true, State: store.KeyStateActive}).Error; err != nil {
		t.Fatalf("create bad key: %v", err)
	}
	if err := env.db.Model(bad).Updates(map[string]any{
		"last_probe_result": health.ProbeResultFailure, "last_probe_error": "upstream unavailable",
	}).Error; err != nil {
		t.Fatalf("mark bad channel: %v", err)
	}
	code, body, _ = env.req(t, "GET", "/admin/api/channels", cookie, "")
	if code != http.StatusOK || strings.Index(body, `"name":"bad"`) >= strings.Index(body, `"name":"probe"`) {
		t.Fatalf("abnormal channel should sort first: %d %s", code, body)
	}
}

func TestChannelManualProbeUsesAnthropicProtocol(t *testing.T) {
	env := newEnv(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" ||
			r.Header.Get("x-api-key") != "sk-anthropic" ||
			r.Header.Get("anthropic-version") != "2023-06-01" ||
			r.Header.Get("Authorization") != "" ||
			r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		fmt.Sprintf(`{"name":"probe-anthropic","type":"anthropic","base_url":%q,"models":["claude-test"],"supports_anthropic":true}`, server.URL))
	if code != http.StatusOK {
		t.Fatalf("create channel: %d %s", code, body)
	}
	if code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, `{"keys":"sk-anthropic"}`); code != http.StatusOK {
		t.Fatalf("add key: %d %s", code, body)
	}
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/test", cookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"result":"success"`) {
		t.Fatalf("manual probe: %d %s", code, body)
	}
	if strings.Contains(body, "sk-anthropic") || strings.Contains(body, "key_cipher") {
		t.Fatalf("manual probe leaked key material: %s", body)
	}
}

func TestChannelModelPreviewUsesPaginationAndMappingAliases(t *testing.T) {
	env := newEnv(t)
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/models" || r.Header.Get("x-api-key") != "sk-preview" ||
			r.Header.Get("anthropic-version") != "2023-06-01" {
			http.Error(w, "bad probe", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch calls {
		case 1:
			_, _ = w.Write([]byte(`{"data":[{"id":"upstream-a"}],"has_more":true,"last_id":"upstream-a"}`))
		case 2:
			if r.URL.Query().Get("after_id") != "upstream-a" {
				http.Error(w, "missing cursor", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"upstream-b"}],"has_more":false}`))
		default:
			http.Error(w, "unexpected page", http.StatusInternalServerError)
		}
	}))
	t.Cleanup(server.Close)

	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		fmt.Sprintf(`{"name":"preview","type":"anthropic","base_url":%q,"models":["alias-a","alias-b","upstream-b"],"model_mapping":{"alias-a":"upstream-a","alias-b":"upstream-a"},"supports_anthropic":true}`, server.URL))
	if code != http.StatusOK {
		t.Fatalf("create channel: %d %s", code, body)
	}
	if code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, `{"keys":"sk-preview"}`); code != http.StatusOK {
		t.Fatalf("add key: %d %s", code, body)
	}

	var before store.ChannelKey
	if err := env.db.First(&before, 1).Error; err != nil {
		t.Fatalf("read key before preview: %v", err)
	}
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/models/preview", cookie, "")
	if code != http.StatusOK {
		t.Fatalf("preview models: %d %s", code, body)
	}
	var payload struct {
		Data struct {
			Items []struct {
				PublicModel   string `json:"public_model"`
				UpstreamModel string `json:"upstream_model"`
			} `json:"items"`
			Truncated bool   `json:"truncated"`
			Pages     int    `json:"pages"`
			Protocol  string `json:"protocol"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode preview: %v (%s)", err, body)
	}
	got := make(map[string]string)
	for _, item := range payload.Data.Items {
		got[item.PublicModel] = item.UpstreamModel
	}
	want := map[string]string{
		"alias-a": "upstream-a", "alias-b": "upstream-a", "upstream-b": "upstream-b",
	}
	if !reflect.DeepEqual(got, want) || payload.Data.Pages != 2 || payload.Data.Protocol != "anthropic" || payload.Data.Truncated {
		t.Fatalf("preview = %#v, items=%v", payload.Data, got)
	}
	if strings.Contains(body, "sk-preview") || strings.Contains(body, "key_cipher") {
		t.Fatalf("preview leaked key material: %s", body)
	}

	var after store.ChannelKey
	if err := env.db.First(&after, 1).Error; err != nil {
		t.Fatalf("read key after preview: %v", err)
	}
	if after.State != before.State || after.ConsecutiveFails != before.ConsecutiveFails ||
		after.SuccessCount != before.SuccessCount || after.FailCount != before.FailCount ||
		after.CooldownUntil != nil {
		t.Fatalf("preview mutated key state: before=%#v after=%#v", before, after)
	}
}

func TestChannelModelPreviewOpenAIAndGemini(t *testing.T) {
	cases := []struct {
		name         string
		supportsJSON string
		wantPath     string
		response     string
		wantModel    string
	}{
		{
			name: "openai-compatible", wantPath: "/models",
			response:  `{"data":[{"id":"gpt-catalog"}]}`,
			wantModel: "gpt-catalog",
		},
		{
			name: "gemini", supportsJSON: `,"supports_gemini":true`, wantPath: "/v1beta/models",
			response:  `{"models":[{"name":"models/gemini-catalog"}]}`,
			wantModel: "gemini-catalog",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newEnv(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.wantPath || r.URL.Query().Get("key") != "" {
					http.Error(w, "bad path", http.StatusForbidden)
					return
				}
				if tc.name == "gemini" {
					if r.Header.Get("x-goog-api-key") != "sk-protocol" || r.Header.Get("Authorization") != "" {
						http.Error(w, "bad gemini auth", http.StatusForbidden)
						return
					}
				} else if r.Header.Get("Authorization") != "Bearer sk-protocol" {
					http.Error(w, "bad openai auth", http.StatusForbidden)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.response))
			}))
			t.Cleanup(server.Close)

			cookie, _ := login(t, env, "admin", "admin123")
			env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
			cookie, _ = login(t, env, "admin", "newpass123")
			code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
				fmt.Sprintf(`{"name":%q,"type":"openai-compatible","base_url":%q,"models":["placeholder"]%s}`,
					tc.name, server.URL, tc.supportsJSON))
			if code != http.StatusOK {
				t.Fatalf("create channel: %d %s", code, body)
			}
			if code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, `{"keys":"sk-protocol"}`); code != http.StatusOK {
				t.Fatalf("add key: %d %s", code, body)
			}
			code, body, _ = env.req(t, "POST", "/admin/api/channels/1/models/preview", cookie, "")
			if code != http.StatusOK || !strings.Contains(body, fmt.Sprintf(`"public_model":%q`, tc.wantModel)) {
				t.Fatalf("preview: %d %s", code, body)
			}
			if strings.Contains(body, "sk-protocol") || strings.Contains(body, "key_cipher") {
				t.Fatalf("preview leaked key material: %s", body)
			}
		})
	}
}

func TestChannelModelPreviewRequiresEnabledKey(t *testing.T) {
	env := newEnv(t)
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")
	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"no-key","type":"openai-compatible","base_url":"https://example.com/v1","models":["m"]}`)
	if code != http.StatusOK {
		t.Fatalf("create channel: %d %s", code, body)
	}
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/models/preview", cookie, "")
	if code != http.StatusBadRequest || !strings.Contains(body, "没有启用的 key") {
		t.Fatalf("preview without key: %d %s", code, body)
	}
}

func TestModelCatalogUsesEnabledPublicModelsAndMappingHints(t *testing.T) {
	env := newEnv(t)
	if code, _, _ := env.req(t, "GET", "/admin/api/model-catalog", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("catalog without session = %d, want 401", code)
	}
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"catalog-a","type":"openai-compatible","base_url":"https://a.example/v1","models":["public-a","public-b"],"model_mapping":{"public-a":"upstream-a"}}`)
	if code != http.StatusOK {
		t.Fatalf("create channel a: %d %s", code, body)
	}
	code, body, _ = env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"catalog-b","type":"openai-compatible","base_url":"https://b.example/v1","models":["public-b","disabled-only"],"model_mapping":{"public-b":"upstream-b"}}`)
	if code != http.StatusOK {
		t.Fatalf("create channel b: %d %s", code, body)
	}
	if code, body, _ = env.req(t, "POST", "/admin/api/channels/2/toggle", cookie, `{"enabled":false}`); code != http.StatusOK {
		t.Fatalf("disable channel b: %d %s", code, body)
	}

	code, body, _ = env.req(t, "GET", "/admin/api/model-catalog", cookie, "")
	if code != http.StatusOK {
		t.Fatalf("model catalog: %d %s", code, body)
	}
	var payload struct {
		Data struct {
			Items []struct {
				Model     string   `json:"model"`
				Protocols []string `json:"protocols"`
				Channels  []struct {
					ChannelID     int64  `json:"channel_id"`
					ChannelName   string `json:"channel_name"`
					UpstreamModel string `json:"upstream_model"`
					Enabled       bool   `json:"enabled"`
				} `json:"channels"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode catalog: %v (%s)", err, body)
	}
	// 停用的 channel b 不出现：public-b 仍来自 channel a（a 的 models 含它，无映射则上游名同名）；协议按绑定推断（chat 渠道 → chat / responses）
	if len(payload.Data.Items) != 2 ||
		payload.Data.Items[0].Model != "public-a" ||
		len(payload.Data.Items[0].Channels) != 1 ||
		payload.Data.Items[0].Channels[0].UpstreamModel != "upstream-a" ||
		!payload.Data.Items[0].Channels[0].Enabled ||
		strings.Join(payload.Data.Items[0].Protocols, ",") != "chat,responses" ||
		payload.Data.Items[1].Model != "public-b" ||
		len(payload.Data.Items[1].Channels) != 1 ||
		payload.Data.Items[1].Channels[0].ChannelName != "catalog-a" ||
		payload.Data.Items[1].Channels[0].UpstreamModel != "public-b" {
		t.Fatalf("catalog = %#v", payload.Data.Items)
	}

	// T179：启用别名在前并带绑定引用；停用别名不出现；别名与渠道同名时去重
	code, body, _ = env.req(t, "POST", "/admin/api/model-aliases", cookie, `{"name":"public-a","bindings":[{"channel_id":1,"upstream_model":"alias-upstream"}]}`)
	if code != http.StatusOK {
		t.Fatalf("create alias: %d %s", code, body)
	}
	code, body, _ = env.req(t, "POST", "/admin/api/model-aliases", cookie, `{"name":"disabled-alias","enabled":false,"bindings":[{"channel_id":1,"upstream_model":"x"}]}`)
	if code != http.StatusOK {
		t.Fatalf("create disabled alias: %d %s", code, body)
	}
	code, body, _ = env.req(t, "GET", "/admin/api/model-catalog", cookie, "")
	if code != http.StatusOK {
		t.Fatalf("model catalog with alias: %d %s", code, body)
	}
	payload.Data.Items = nil
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode catalog with alias: %v (%s)", err, body)
	}
	if len(payload.Data.Items) != 2 ||
		payload.Data.Items[0].Model != "public-a" ||
		len(payload.Data.Items[0].Channels) != 1 ||
		payload.Data.Items[0].Channels[0].UpstreamModel != "alias-upstream" ||
		strings.Join(payload.Data.Items[0].Protocols, ",") != "chat,responses" ||
		payload.Data.Items[1].Model != "public-b" {
		t.Fatalf("catalog with alias = %#v", payload.Data.Items)
	}
}

func TestTokenManagement(t *testing.T) {
	env := newEnv(t)
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "POST", "/admin/api/tokens", cookie, `{"name":"my-token"}`)
	if code != 200 {
		t.Fatalf("create token: %d %s", code, body)
	}
	var out struct {
		Data struct {
			Key string `json:"key"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || !strings.HasPrefix(out.Data.Key, "eg-") {
		t.Fatalf("create token 应返回一次明文: %s", body)
	}
	// 列表不返回明文
	code, body, _ = env.req(t, "GET", "/admin/api/tokens", cookie, "")
	if code != 200 || strings.Contains(body, out.Data.Key) || strings.Contains(body, "key_hash") {
		t.Fatalf("列表泄漏明文或哈希: %s", body)
	}
	// 更新与删除
	if code, _, _ = env.req(t, "PUT", "/admin/api/tokens/1", cookie, `{"enabled":false}`); code != 200 {
		t.Fatal("update token failed")
	}
	if code, _, _ = env.req(t, "DELETE", "/admin/api/tokens/1", cookie, ""); code != 200 {
		t.Fatal("delete token failed")
	}
}

func TestTokenGovernanceManagement(t *testing.T) {
	env := newEnv(t)
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "POST", "/admin/api/tokens", cookie,
		`{"name":"governed","quota":10,"allowed_models":["m","m",""],"allowed_ips":["127.0.0.1","10.0.0.0/8","127.0.0.1"]}`)
	if code != http.StatusOK {
		t.Fatalf("create governed token: %d %s", code, body)
	}
	for _, want := range []string{
		`"quota":10`, `"remaining_quota":10`, `"status":"active"`,
		`"allowed_models":["m"]`, `"allowed_ips":["127.0.0.1","10.0.0.0/8"]`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("governed token response missing %s: %s", want, body)
		}
	}

	if err := env.db.Model(&store.Token{}).Where("id = 1").Update("used_quota", 10).Error; err != nil {
		t.Fatalf("exhaust token: %v", err)
	}
	code, body, _ = env.req(t, "GET", "/admin/api/tokens", cookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"remaining_quota":0`) || !strings.Contains(body, `"status":"exhausted"`) {
		t.Fatalf("exhausted token view: %d %s", code, body)
	}

	if code, body, _ = env.req(t, "POST", "/admin/api/tokens", cookie, `{"name":"bad-ip","allowed_ips":["localhost"]}`); code != http.StatusBadRequest || !strings.Contains(body, "CIDR") {
		t.Fatalf("invalid ip should 400: %d %s", code, body)
	}
	if code, body, _ = env.req(t, "PUT", "/admin/api/tokens/1", cookie, `{"quota":-1}`); code != http.StatusBadRequest {
		t.Fatalf("negative quota should 400: %d %s", code, body)
	}
	if code, body, _ = env.req(t, "PUT", "/admin/api/tokens/1", cookie, `{"allowed_ips":["127.0.0.1:8080"]}`); code != http.StatusBadRequest {
		t.Fatalf("port rule should 400: %d %s", code, body)
	}
	code, body, _ = env.req(t, "PUT", "/admin/api/tokens/1", cookie, `{"allowed_models":[],"allowed_ips":[]}`)
	if code != http.StatusOK {
		t.Fatalf("clear rules: %d %s", code, body)
	}
	var token store.Token
	if err := env.db.First(&token, 1).Error; err != nil {
		t.Fatalf("read token: %v", err)
	}
	if len(token.AllowedModels) != 0 || len(token.AllowedIPs) != 0 {
		t.Fatalf("rules should be cleared: %#v", token)
	}
}

func TestLogPaginationAndFilters(t *testing.T) {
	env := newEnv(t)
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	for i := 1; i <= 25; i++ {
		log := &store.RequestLog{
			Model: fmt.Sprintf("m-%d", i%3), StatusCode: 200 + (i % 2), ChannelID: int64(i % 2),
			ChannelName: "ch", IP: "127.0.0.1", RetryTrace: []store.RetryAttempt{{ChannelID: 1, Attempt: 1}},
		}
		if err := env.db.Create(log).Error; err != nil {
			t.Fatalf("seed log: %v", err)
		}
	}
	// 分页
	code, body, _ := env.req(t, "GET", "/admin/api/logs?page=1&page_size=10", cookie, "")
	if code != 200 || !strings.Contains(body, `"total":25`) {
		t.Fatalf("分页: %d %s", code, body)
	}
	var page struct {
		Data struct {
			Items []json.RawMessage `json:"items"`
		} `json:"data"`
	}
	json.Unmarshal([]byte(body), &page)
	if len(page.Data.Items) != 10 {
		t.Fatalf("page size = %d", len(page.Data.Items))
	}
	// 筛选
	code, body, _ = env.req(t, "GET", "/admin/api/logs?model=m-0", cookie, "")
	if code != 200 {
		t.Fatalf("filter: %d", code)
	}
	if !strings.Contains(body, `"total":9`) && !strings.Contains(body, `"total":8`) {
		t.Fatalf("model 筛选计数异常: %s", body)
	}
	// 详情含 retry_trace
	code, body, _ = env.req(t, "GET", "/admin/api/logs/1", cookie, "")
	if code != 200 || !strings.Contains(body, "retry_trace") {
		t.Fatalf("log detail: %d %s", code, body)
	}
}

func TestSessionTamper(t *testing.T) {
	s := NewSessionManager("secret", time.Hour)
	now := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	tok := s.Issue("admin", now)
	if user, err := s.Verify(tok, now); err != nil || user != "admin" {
		t.Fatalf("verify: %v", err)
	}
	if _, err := s.Verify(tok+"x", now); err == nil {
		t.Fatal("篡改令牌应失效")
	}
	if _, err := s.Verify(tok, now.Add(2*time.Hour)); err == nil {
		t.Fatal("过期应失效")
	}
}

func TestBatchKeyImportDedupesAndLimits(t *testing.T) {
	env := newEnv(t)
	cookie, _ := login(t, env, "admin", "admin123")
	_, _, resp := env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie = sessionCookie(t, resp)
	if code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"dedupe-ch","type":"openai-compatible","base_url":"https://api.example.com/v1","models":["m"]}`); code != 200 {
		t.Fatalf("create channel: %d %s", code, body)
	}
	// 批内重复：三行 sk-a 只入库一次，后两行计重复
	code, body, _ := env.req(t, "POST", "/admin/api/channels/1/keys", cookie, `{"keys":"sk-a\nsk-a\n sk-b \n\nsk-a"}`)
	if code != 200 || !strings.Contains(body, `"added":2`) || !strings.Contains(body, `"duplicates":2`) {
		t.Fatalf("batch import: %d %s", code, body)
	}
	// 与存量重复：解密比对后跳过已有 key
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, `{"keys":"sk-a\nsk-c"}`)
	if code != 200 || !strings.Contains(body, `"added":1`) || !strings.Contains(body, `"duplicates":1`) {
		t.Fatalf("import existing duplicate: %d %s", code, body)
	}
	// 超长行计入非法，不进入加密与入库
	longKey := strings.Repeat("k", maxKeyChars+1)
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, fmt.Sprintf(`{"keys":%q}`, longKey))
	if code != 200 || !strings.Contains(body, `"added":0`) || !strings.Contains(body, `"invalid":1`) {
		t.Fatalf("invalid key: %d %s", code, body)
	}
	// 超过单次上限整体拒绝
	keys := make([]string, 0, maxKeyBatch+1)
	for i := 0; i <= maxKeyBatch; i++ {
		keys = append(keys, fmt.Sprintf("sk-%d", i))
	}
	payload, _ := json.Marshal(map[string]string{"keys": strings.Join(keys, "\n")})
	code, body, _ = env.req(t, "POST", "/admin/api/channels/1/keys", cookie, string(payload))
	if code != http.StatusBadRequest {
		t.Fatalf("over limit should be rejected: %d %s", code, body)
	}
	// 库内只留 2 + 1 把：非法行与超限批次都没有写入
	var count int64
	if err := env.db.Model(&store.ChannelKey{}).Where("channel_id = ?", 1).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("stored keys = %d %v, want 3", count, err)
	}
}
