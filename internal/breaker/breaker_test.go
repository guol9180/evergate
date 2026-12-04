package breaker

import (
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestManager() (*Manager, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)}
	return NewManager(3, time.Minute, 30*time.Minute, clock.now), clock
}

func TestOpensAfterThreshold(t *testing.T) {
	m, clock := newTestManager()
	for i := 0; i < 2; i++ {
		m.ReportFailure(1, "gpt-x")
	}
	if got := m.State(1, "gpt-x"); got.State != StateActive || got.Failures != 2 {
		t.Fatalf("两次失败应保持 active，得到 %#v", got)
	}
	if !m.Allow(1, "gpt-x") {
		t.Fatal("active 组合应允许调度")
	}
	m.ReportFailure(1, "gpt-x")
	got := m.State(1, "gpt-x")
	if got.State != StateOpen || got.Level != 0 || got.RemainingSec != 60 {
		t.Fatalf("第三次失败应开路 60s，得到 %#v", got)
	}
	if m.Allow(1, "gpt-x") {
		t.Fatal("开路组合不应允许调度")
	}
	clock.advance(59 * time.Second)
	if m.Allow(1, "gpt-x") {
		t.Fatal("未到期前不应允许调度")
	}
	clock.advance(time.Second)
	if !m.Allow(1, "gpt-x") {
		t.Fatal("到期后应允许半开探测")
	}
}

func TestHalfOpenAllowsSingleProbe(t *testing.T) {
	m, clock := newTestManager()
	for i := 0; i < 3; i++ {
		m.ReportFailure(1, "gpt-x")
	}
	clock.advance(time.Minute)
	release, ok := m.Acquire(1, "gpt-x")
	if !ok {
		t.Fatal("到期后第一个请求应获得探测名额")
	}
	if _, second := m.Acquire(1, "gpt-x"); second {
		t.Fatal("同一半开组合只允许一个并发探测")
	}
	release()
	if _, again := m.Acquire(1, "gpt-x"); !again {
		t.Fatal("释放探测名额后应可再次探测")
	}
}

func TestHalfOpenSuccessResets(t *testing.T) {
	m, clock := newTestManager()
	for i := 0; i < 3; i++ {
		m.ReportFailure(1, "gpt-x")
	}
	clock.advance(time.Minute)
	release, ok := m.Acquire(1, "gpt-x")
	if !ok {
		t.Fatal("应获得探测名额")
	}
	defer release()
	m.ReportSuccess(1, "gpt-x")
	if got := m.State(1, "gpt-x"); got.State != StateActive || got.Failures != 0 || got.Level != 0 {
		t.Fatalf("半开成功应复位，得到 %#v", got)
	}
	if !m.Allow(1, "gpt-x") {
		t.Fatal("复位后应允许调度")
	}
}

func TestHalfOpenFailureBacksOffAndCaps(t *testing.T) {
	m, clock := newTestManager()
	for i := 0; i < 3; i++ {
		m.ReportFailure(1, "gpt-x")
	}
	want := time.Minute
	for level := 1; level <= 8; level++ {
		clock.advance(want)
		release, ok := m.Acquire(1, "gpt-x")
		if !ok {
			t.Fatalf("第 %d 档到期后应可探测", level)
		}
		m.ReportFailure(1, "gpt-x")
		release()
		want *= 2
		if want > 30*time.Minute {
			want = 30 * time.Minute
		}
		got := m.State(1, "gpt-x")
		if got.Level != level || got.State != StateOpen || got.RemainingSec != int64(want/time.Second) {
			t.Fatalf("第 %d 档退避不正确: %#v (want %s)", level, got, want)
		}
	}
}

func TestAllOpenAndForgetChannel(t *testing.T) {
	m, _ := newTestManager()
	for i := 0; i < 3; i++ {
		m.ReportFailure(1, "a")
		m.ReportFailure(2, "a")
	}
	if !m.AllOpen(1, []string{"a"}) {
		t.Fatal("单模型开路应判定全部开路")
	}
	if m.AllOpen(1, []string{"a", "b"}) {
		t.Fatal("存在未开路模型时不应判定全部开路")
	}
	m.ForgetChannel(1)
	if m.AllOpen(1, []string{"a"}) {
		t.Fatal("清理后不应保留开路状态")
	}
	if !m.AllOpen(2, []string{"a"}) {
		t.Fatal("清理渠道 1 不应影响渠道 2")
	}
}

func TestUpdateConfigTakesEffect(t *testing.T) {
	m, _ := newTestManager()
	m.UpdateConfig(1, 30*time.Second, 10*time.Minute)
	m.ReportFailure(1, "a")
	got := m.State(1, "a")
	if got.State != StateOpen || got.RemainingSec != 30 {
		t.Fatalf("阈值 1 应立即开路 30s，得到 %#v", got)
	}
}

func TestFailureWhileOpenDoesNotExtend(t *testing.T) {
	m, clock := newTestManager()
	for i := 0; i < 3; i++ {
		m.ReportFailure(1, "a")
	}
	before := m.State(1, "a")
	clock.advance(10 * time.Second)
	m.ReportFailure(1, "a")
	after := m.State(1, "a")
	if after.RemainingSec != before.RemainingSec-10 {
		t.Fatalf("开路期间的失败不应延长冷却: before=%#v after=%#v", before, after)
	}
}
