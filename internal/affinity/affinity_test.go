package affinity

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestRememberLookupAndTokenIsolation(t *testing.T) {
	table := New(8, time.Minute, nil)
	table.Remember(1, "gpt-x", "sess-1", 10, 20)

	entry, ok := table.Lookup(1, "gpt-x", "sess-1")
	if !ok || entry.ChannelID != 10 || entry.KeyID != 20 {
		t.Fatalf("lookup = %+v, %v; want channel 10 key 20", entry, ok)
	}
	if _, ok := table.Lookup(2, "gpt-x", "sess-1"); ok {
		t.Fatal("不同下游令牌不得复用同一 session 的亲和记录")
	}
	if _, ok := table.Lookup(1, "gpt-y", "sess-1"); ok {
		t.Fatal("不同模型不得复用同一 session 的亲和记录")
	}
	if _, ok := table.Lookup(1, "gpt-x", "sess-2"); ok {
		t.Fatal("不同 session 不得命中")
	}
}

func TestExpiryFallsBackAndCanRebuild(t *testing.T) {
	clock := &testClock{t: time.Unix(1_000_000, 0)}
	table := New(8, 10*time.Minute, clock.Now)
	table.Remember(1, "m", "s", 1, 2)

	clock.Advance(9*time.Minute + 59*time.Second)
	if _, ok := table.Lookup(1, "m", "s"); !ok {
		t.Fatal("TTL 内应命中")
	}
	clock.Advance(2 * time.Second)
	if _, ok := table.Lookup(1, "m", "s"); ok {
		t.Fatal("TTL 过期后应回退普通调度")
	}
	if tableLen(table) != 0 {
		t.Fatalf("过期记录应在查询时清理, len = %d", tableLen(table))
	}

	table.Remember(1, "m", "s", 3, 4)
	entry, ok := table.Lookup(1, "m", "s")
	if !ok || entry.ChannelID != 3 || entry.KeyID != 4 {
		t.Fatalf("重建后应命中新记录, got %+v %v", entry, ok)
	}
}

func TestLRUCapacityBound(t *testing.T) {
	table := New(2, time.Hour, nil)
	table.Remember(1, "m", "a", 1, 1)
	table.Remember(1, "m", "b", 2, 2)
	if _, ok := table.Lookup(1, "m", "a"); !ok {
		t.Fatal("a 应存在")
	}
	table.Remember(1, "m", "c", 3, 3) // 容量满 → 淘汰最久未用的 b
	if tableLen(table) != 2 {
		t.Fatalf("len = %d, want 2（LRU 有界）", tableLen(table))
	}
	if _, ok := table.Lookup(1, "m", "b"); ok {
		t.Fatal("b 应被 LRU 淘汰")
	}
	if _, ok := table.Lookup(1, "m", "a"); !ok {
		t.Fatal("a 刚被访问，不应被淘汰")
	}
	if _, ok := table.Lookup(1, "m", "c"); !ok {
		t.Fatal("c 应存在")
	}
}

func TestNormalizeSession(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"   ", ""},
		{"  sess-1\t", "sess-1"},
		{"会话-中文", "会话-中文"},
		{strings.Repeat("x", MaxSessionLen), strings.Repeat("x", MaxSessionLen)},
		{strings.Repeat("x", MaxSessionLen+1), ""},
	}
	for _, c := range cases {
		if got := NormalizeSession(c.in); got != c.want {
			t.Fatalf("NormalizeSession(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTableStoresOnlyFingerprint(t *testing.T) {
	table := New(4, time.Minute, nil)
	const session = "raw-session-secret-value"
	table.Remember(7, "m", session, 1, 2)

	table.mu.Lock()
	defer table.mu.Unlock()
	for key, el := range table.entries {
		if strings.Contains(fmt.Sprint(key), session) {
			t.Fatalf("表键包含 session 原文: %v", key)
		}
		rec := el.Value.(*record)
		if strings.Contains(fmt.Sprint(rec), session) {
			t.Fatalf("记录包含 session 原文: %+v", rec)
		}
	}
}

func TestConcurrentAccess(t *testing.T) {
	table := New(64, time.Minute, nil)
	var wg sync.WaitGroup
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			session := fmt.Sprintf("sess-%d", g%4) // 相同 session 并发读写
			for i := 0; i < 200; i++ {
				table.Remember(1, "m", session, int64(g+1), int64(i+1))
				_, _ = table.Lookup(1, "m", session)
				if i%17 == 0 {
					table.Forget(1, "m", session)
				}
			}
		}(g)
	}
	wg.Wait()
	if tableLen(table) > 64 {
		t.Fatalf("并发后容量越界: %d", tableLen(table))
	}
}

// tableLen 读取条目数；生产代码不再为诊断暴露 Len()，测试直接在同一包内取 LRU 长度。
func tableLen(table *Table) int {
	table.mu.Lock()
	defer table.mu.Unlock()
	return table.lru.Len()
}

// 指纹编码必须与历史逐段写入版本逐字节一致，避免版本内升级丢失粘性。
func TestFingerprintMatchesLengthPrefixedSHA256(t *testing.T) {
	got := fingerprint(42, "gpt-4o-mini", "conversation-0123456789abcdef")
	const wantHex = "6511eea8dd79f399eacd0fe5bf34d0073ff3efe7c5a350bb1f865f798a35e4ca"
	want, err := hex.DecodeString(wantHex)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got[:], want) {
		t.Fatalf("fingerprint = %x, want %x", got, want)
	}
}

func BenchmarkAffinityLookup(b *testing.B) {
	table := New(64, time.Hour, func() time.Time { return time.Unix(1_700_000_000, 0) })
	const model = "gpt-4o-mini"
	const session = "conversation-0123456789abcdef"
	table.Remember(42, model, session, 7, 9)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := table.Lookup(42, model, session); !ok {
			b.Fatal("lookup miss")
		}
	}
}

func BenchmarkAffinityRemember(b *testing.B) {
	table := New(64, time.Hour, func() time.Time { return time.Unix(1_700_000_000, 0) })
	const model = "gpt-4o-mini"
	const session = "conversation-0123456789abcdef"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		table.Remember(42, model, session, 7, 9)
	}
}
