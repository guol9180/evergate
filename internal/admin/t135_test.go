package admin

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"evergate/internal/store"
)

// 渠道拖拽排序：按给定顺序以 10 为步长重写 priority，其他列不动；id 集合不完整或重复时拒绝且不改数据。
func TestReorderChannels(t *testing.T) {
	env := newEnv(t)
	cookie := readyCookie(t, env)
	for i, priority := range []int{100, 50, 10} {
		body := `{"name":"ch` + string(rune('a'+i)) + `","type":"openai","base_url":"http://127.0.0.1:1/v1","priority":` + strconv.Itoa(priority) + `,"models":[]}`
		if code, resp, _ := env.req(t, "POST", "/admin/api/channels", cookie, body); code != http.StatusOK {
			t.Fatalf("create %d: %d %s", i, code, resp)
		}
	}
	for _, bad := range []string{`{"ids":[3,1]}`, `{"ids":[3,1,1]}`, `{"ids":[3,1,2,99]}`} {
		if code, resp, _ := env.req(t, "POST", "/admin/api/channels/reorder", cookie, bad); code != http.StatusBadRequest || !strings.Contains(resp, `"invalid_param"`) {
			t.Fatalf("reorder %s should be rejected: %d %s", bad, code, resp)
		}
	}
	if code, resp, _ := env.req(t, "POST", "/admin/api/channels/reorder", cookie, `{"ids":[3,1,2]}`); code != http.StatusOK {
		t.Fatalf("reorder: %d %s", code, resp)
	}
	var channels []store.Channel
	if err := env.db.Order("id asc").Find(&channels).Error; err != nil {
		t.Fatal(err)
	}
	wantPriority := map[int64]int{1: 20, 2: 30, 3: 10}
	for _, ch := range channels {
		if ch.Priority != wantPriority[ch.ID] {
			t.Errorf("channel %d priority = %d, want %d", ch.ID, ch.Priority, wantPriority[ch.ID])
		}
		if !strings.HasPrefix(ch.Name, "ch") || ch.BaseURL != "http://127.0.0.1:1/v1" || !ch.Enabled {
			t.Errorf("channel %d other columns changed: %+v", ch.ID, ch)
		}
	}
}
