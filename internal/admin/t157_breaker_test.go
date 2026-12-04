package admin

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestChannelDetailExposesModelBreakers(t *testing.T) {
	env := newEnv(t)
	cookie, _ := login(t, env, "admin", "admin123")
	env.req(t, "PUT", "/admin/api/auth/password", cookie, `{"old_password":"admin123","new_password":"newpass123"}`)
	cookie, _ = login(t, env, "admin", "newpass123")

	code, body, _ := env.req(t, "POST", "/admin/api/channels", cookie,
		`{"name":"bk","type":"openai","base_url":"http://127.0.0.1:1/v1","models":["a","b"]}`)
	if code != http.StatusOK {
		t.Fatalf("create channel: %d %s", code, body)
	}
	var created struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.Data.ID == 0 {
		t.Fatalf("parse channel id: %v %s", err, body)
	}
	channelPath := "/admin/api/channels/" + strconv.FormatInt(created.Data.ID, 10)
	if code, body, _ = env.req(t, "POST", channelPath+"/keys", cookie, `{"keys":"sk-1"}`); code != http.StatusOK {
		t.Fatalf("add key: %d %s", code, body)
	}

	for i := 0; i < 3; i++ {
		env.breaker.ReportFailure(created.Data.ID, "a")
	}
	code, body, _ = env.req(t, "GET", channelPath, cookie, "")
	if code != http.StatusOK {
		t.Fatalf("get channel: %d %s", code, body)
	}
	if !strings.Contains(body, `"model":"a"`) || !strings.Contains(body, `"state":"open"`) ||
		!strings.Contains(body, `"model":"b"`) || strings.Count(body, `"state":"active"`) == 0 {
		t.Fatalf("详情应包含每模型熔断状态: %s", body)
	}

	code, body, _ = env.req(t, "GET", "/admin/api/channels", cookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"status":"active"`) {
		t.Fatalf("单模型熔断不应把渠道标为降级: %d %s", code, body)
	}

	env.breaker.ReportFailure(created.Data.ID, "b")
	env.breaker.ReportFailure(created.Data.ID, "b")
	env.breaker.ReportFailure(created.Data.ID, "b")
	code, body, _ = env.req(t, "GET", "/admin/api/channels", cookie, "")
	if code != http.StatusOK || !strings.Contains(body, `"status":"degraded"`) {
		t.Fatalf("全部模型熔断时渠道应降级: %d %s", code, body)
	}
}
