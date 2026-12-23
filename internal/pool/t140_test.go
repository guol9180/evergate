package pool

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"evergate/internal/retry"
	"evergate/internal/store"
)

// Candidates 供目录拉取逐把尝试：按权重降序、id 升序，跳过禁用 key；
// 冷却到期的 key 作为探测候选参与并占用名额，release 后释放，再次调用又能成为候选。
func TestCandidatesOrdersAndProbesExpiredCooldown(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	mgr := NewManager(3, DefaultCooldownSchedule, clock.Now)
	keys := []*store.ChannelKey{
		{ID: 3, Weight: 1, Enabled: true},
		{ID: 1, Weight: 5, Enabled: true},
		{ID: 2, Weight: 5, Enabled: true},
		{ID: 4, Weight: 9, Enabled: false},
	}
	cands, release := mgr.Candidates(keys)
	if len(cands) != 3 {
		t.Fatalf("candidates = %d, want 3 (disabled key excluded)", len(cands))
	}
	for i, want := range []int64{1, 2, 3} {
		if cands[i].ID != want {
			t.Fatalf("candidates[%d] = %d, want %d (weight desc, id asc)", i, cands[i].ID, want)
		}
	}
	release()
	release()

	// 空 / nil 列表
	if cands, release := mgr.Candidates(nil); len(cands) != 0 {
		t.Fatalf("nil keys yielded %d candidates", len(cands))
	} else {
		release()
	}

	// key 3 冷却且到期：作为探测候选占名额，release 后名额释放
	for i := 0; i < 3; i++ {
		mgr.ReportFailure(3, retry.Classification{Kind: retry.KindTransient})
	}
	if mgr.StateMachine().State(3) != store.KeyStateCooldown {
		t.Fatalf("state = %s, want cooldown", mgr.StateMachine().State(3))
	}
	clock.Advance(30 * time.Second)
	cands, release = mgr.Candidates(keys)
	if len(cands) != 3 || cands[2].ID != 3 {
		t.Fatalf("expired cooldown key should be a candidate, got %v", ids(cands))
	}
	if mgr.StateMachine().State(3) != store.KeyStateHalfOpen || !mgr.StateMachine().probeOccupied(3) {
		t.Fatalf("candidate probe must occupy the half_open slot, state=%s", mgr.StateMachine().State(3))
	}
	// 名额被占时再次取候选：key 3 不再出现
	if again, releaseAgain := mgr.Candidates(keys); len(again) != 2 {
		t.Fatalf("occupied probe should be excluded, got %v", ids(again))
	} else {
		releaseAgain()
	}
	release()
	if mgr.StateMachine().probeOccupied(3) {
		t.Fatal("release must free the probe slot")
	}
	if again, releaseAgain := mgr.Candidates(keys); len(again) != 3 {
		t.Fatalf("released probe should be a candidate again, got %v", ids(again))
	} else {
		releaseAgain()
	}
}

// ForgetKey 在 key / 渠道删除后回收内存状态，之后该 key 不再出现在候选里也不会残留状态。
func TestForgetKeyRemovesStateMachineEntry(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	mgr := NewManager(3, DefaultCooldownSchedule, clock.Now)
	for i := 0; i < 3; i++ {
		mgr.ReportFailure(7, retry.Classification{Kind: retry.KindTransient})
	}
	if mgr.StateMachine().State(7) != store.KeyStateCooldown {
		t.Fatalf("state = %s, want cooldown", mgr.StateMachine().State(7))
	}
	mgr.ForgetKey(7)
	if mgr.StateMachine().State(7) != store.KeyStateActive || mgr.StateMachine().CooldownRemaining(7) != 0 {
		t.Fatalf("forgotten key must not keep state, state=%s remaining=%s", mgr.StateMachine().State(7), mgr.StateMachine().CooldownRemaining(7))
	}
	cands, release := mgr.Candidates([]*store.ChannelKey{{ID: 7, Enabled: true}})
	if len(cands) != 1 {
		t.Fatalf("forgotten key is a plain active candidate, got %v", ids(cands))
	}
	release()
}

func ids(keys []*store.ChannelKey) []int64 {
	out := make([]int64, 0, len(keys))
	for _, k := range keys {
		out = append(out, k.ID)
	}
	return out
}

func TestManagerConcurrentAcquireAndReport(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	mgr := NewManager(3, DefaultCooldownSchedule, clock.Now)
	keys := make([]*store.ChannelKey, 0, 64)
	for i := 1; i <= 64; i++ {
		keys = append(keys, &store.ChannelKey{ID: int64(i), ChannelID: 1, Enabled: true, Weight: i%7 + 1})
	}
	var wg sync.WaitGroup
	for worker := 0; worker < 12; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				key := mgr.AcquirePreferred(1, keys, int64((worker+i)%64+1))
				if key != nil {
					if i%13 == 0 {
						mgr.ReportFailure(key.ID, retry.Classification{Kind: retry.KindTransient})
					} else {
						mgr.ReportSuccess(key.ID)
					}
				}
			}
		}(worker)
	}
	wg.Wait()
	for _, key := range keys {
		if state := mgr.StateMachine().State(key.ID); state == "" {
			t.Fatal("concurrent scheduling left an empty key state")
		}
	}
}

func BenchmarkPoolAcquirePreferred(b *testing.B) {
	for _, count := range []int{4, 64} {
		b.Run(fmt.Sprintf("keys-%d", count), func(b *testing.B) {
			clock := &fakeClock{t: time.Unix(0, 0)}
			mgr := NewManager(3, DefaultCooldownSchedule, clock.Now)
			keys := make([]*store.ChannelKey, 0, count)
			for i := 1; i <= count; i++ {
				keys = append(keys, &store.ChannelKey{ID: int64(i), ChannelID: 1, Enabled: true, Weight: 1})
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if mgr.AcquirePreferred(1, keys, 0) == nil {
					b.Fatal("no key picked")
				}
			}
		})
	}
}
