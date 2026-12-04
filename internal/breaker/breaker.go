// Package breaker 实现渠道 × 模型的进程内熔断器。
// 网络错误与 5xx 只影响具体模型的健康度，不再累计到 key 上；
// 熔断状态只存内存，进程重启即清零。
package breaker

import (
	"sync"
	"time"
)

const (
	// DefaultFailThreshold 连续失败多少次后开路。
	DefaultFailThreshold = 3
	// DefaultBaseCooldown 首次开路时长。
	DefaultBaseCooldown = 60 * time.Second
	// DefaultMaxCooldown 指数退避上限。
	DefaultMaxCooldown = 30 * time.Minute
)

// 状态名与管理台展示、重试轨迹共用。
const (
	StateActive   = "active"
	StateOpen     = "open"
	StateHalfOpen = "half_open"
)

// Snapshot 是单个 (渠道, 模型) 组合的只读状态。
type Snapshot struct {
	ChannelID    int64      `json:"channel_id"`
	Model        string     `json:"model"`
	State        string     `json:"state"`
	Failures     int        `json:"consecutive_fails"`
	Level        int        `json:"level"`
	OpenUntil    *time.Time `json:"open_until"`
	RemainingSec int64      `json:"remaining_sec"`
}

type key struct {
	channelID int64
	model     string
}

type entry struct {
	failures  int
	level     int
	openUntil time.Time
	probing   bool
}

// Manager 维护全部组合的熔断状态；按需创建，成功即清除。
type Manager struct {
	mu        sync.Mutex
	threshold int
	base      time.Duration
	max       time.Duration
	now       func() time.Time
	states    map[key]*entry
}

// NewManager 创建熔断器；非法参数回退默认值，便于配置热更新时容错。
func NewManager(threshold int, base, max time.Duration, now func() time.Time) *Manager {
	if now == nil {
		now = time.Now
	}
	m := &Manager{now: now, states: make(map[key]*entry)}
	m.UpdateConfig(threshold, base, max)
	return m
}

// UpdateConfig 热更新阈值与退避参数；已开路的组合保持原到期时间。
func (m *Manager) UpdateConfig(threshold int, base, max time.Duration) {
	if m == nil {
		return
	}
	if threshold < 1 {
		threshold = DefaultFailThreshold
	}
	if base <= 0 {
		base = DefaultBaseCooldown
	}
	if max < base {
		max = DefaultMaxCooldown
		if max < base {
			max = base
		}
	}
	m.mu.Lock()
	m.threshold, m.base, m.max = threshold, base, max
	m.mu.Unlock()
}

// Allow 只读判断组合当前是否可能被调度：闭路或已到期的开路都返回 true，
// 真正的半开探测名额由 Acquire 抢占。
func (m *Manager) Allow(channelID int64, model string) bool {
	if m == nil {
		return true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.states[key{channelID, model}]
	if s == nil || s.openUntil.IsZero() {
		return true
	}
	return !m.now().Before(s.openUntil)
}

// Acquire 在真正发起上游请求前抢占调度资格。闭路组合直接放行；
// 开路未到期拒绝；到期后只允许一个探测请求，其余并发继续等待。
// 调用方必须在本次尝试结束时调用 release（即使未真正发出请求）。
func (m *Manager) Acquire(channelID int64, model string) (release func(), ok bool) {
	if m == nil {
		return func() {}, true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key{channelID, model}
	s := m.states[k]
	if s == nil || s.openUntil.IsZero() {
		return func() {}, true
	}
	if m.now().Before(s.openUntil) || s.probing {
		return nil, false
	}
	s.probing = true
	return func() {
		m.mu.Lock()
		if cur := m.states[k]; cur != nil {
			cur.probing = false
		}
		m.mu.Unlock()
	}, true
}

// ReportSuccess 上游成功：清除该组合的失败计数与退避档位。
func (m *Manager) ReportSuccess(channelID int64, model string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	delete(m.states, key{channelID, model})
	m.mu.Unlock()
}

// ReportFailure 上游失败：闭路累计到阈值后开路（首次为基础时长）；
// 半开探测失败则升档，退避时长翻倍并封顶。
func (m *Manager) ReportFailure(channelID int64, model string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key{channelID, model}
	s := m.states[k]
	if s == nil {
		s = &entry{}
		m.states[k] = s
	}
	now := m.now()
	if !s.openUntil.IsZero() {
		if now.Before(s.openUntil) {
			return // 已开路：并发中的失败不延长冷却
		}
		s.level++
		s.failures = 0
		s.openUntil = now.Add(m.backoff(s.level))
		s.probing = false
		return
	}
	s.failures++
	if s.failures >= m.threshold {
		s.failures = 0
		s.level = 0
		s.openUntil = now.Add(m.backoff(0))
		s.probing = false
	}
}

// State 返回组合的实时状态；未知组合视为 active。
func (m *Manager) State(channelID int64, model string) Snapshot {
	if m == nil {
		return Snapshot{ChannelID: channelID, Model: model, State: StateActive}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked(channelID, model)
}

// SnapshotChannel 返回该渠道下已有记录的全部模型状态。
func (m *Manager) SnapshotChannel(channelID int64) []Snapshot {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Snapshot, 0, len(m.states))
	for k := range m.states {
		if k.channelID == channelID {
			out = append(out, m.snapshotLocked(channelID, k.model))
		}
	}
	return out
}

// AllOpen 判断给定模型是否全部处于开路（不含半开）；用于渠道健康度降级。
func (m *Manager) AllOpen(channelID int64, models []string) bool {
	if m == nil || len(models) == 0 {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, model := range models {
		s := m.states[key{channelID, model}]
		if s == nil || s.openUntil.IsZero() || !m.now().Before(s.openUntil) {
			return false
		}
	}
	return true
}

// ForgetChannel 在渠道删除后回收其内存状态。
func (m *Manager) ForgetChannel(channelID int64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	for k := range m.states {
		if k.channelID == channelID {
			delete(m.states, k)
		}
	}
	m.mu.Unlock()
}

func (m *Manager) snapshotLocked(channelID int64, model string) Snapshot {
	s := m.states[key{channelID, model}]
	if s == nil {
		return Snapshot{ChannelID: channelID, Model: model, State: StateActive}
	}
	snap := Snapshot{ChannelID: channelID, Model: model, Failures: s.failures, Level: s.level}
	if s.openUntil.IsZero() {
		snap.State = StateActive
		return snap
	}
	openUntil := s.openUntil
	snap.OpenUntil = &openUntil
	remaining := openUntil.Sub(m.now())
	if remaining > 0 {
		snap.State = StateOpen
		snap.RemainingSec = int64((remaining + time.Second - 1) / time.Second)
		return snap
	}
	snap.State = StateHalfOpen
	return snap
}

func (m *Manager) backoff(level int) time.Duration {
	d := m.base
	for i := 0; i < level && d < m.max; i++ {
		if d > m.max/2 {
			return m.max
		}
		d *= 2
	}
	if d > m.max {
		return m.max
	}
	return d
}
