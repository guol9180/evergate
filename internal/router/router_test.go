package router

import (
	"fmt"
	"testing"

	"evergate/internal/store"
)

func ch(id int64, priority, weight int, models ...string) *store.Channel {
	return &store.Channel{ID: id, Name: string(rune('A' - 1 + id)), Enabled: true, Priority: priority, Weight: weight, Models: models}
}

func TestRouteFiltersAndPriorityOrder(t *testing.T) {
	r := New(42)
	channels := []*store.Channel{
		ch(1, 1, 1, "m1"), // 命中 p1
		ch(2, 0, 1, "m1"), // 命中 p0（最优先）
		ch(3, 2, 1, "m1"), // 命中 p2
		ch(4, 0, 1, "m2"), // 模型不符
		{ID: 5, Name: "E", Enabled: false, Priority: 0, Weight: 1, Models: []string{"m1"}}, // 禁用
	}
	got := r.Route("m1", channels)
	if len(got) != 3 {
		t.Fatalf("候选数 = %d, want 3", len(got))
	}
	wantOrder := []int64{2, 1, 3}
	for i, c := range got {
		if c.Channel.ID != wantOrder[i] {
			t.Fatalf("候选[%d] = 渠道%d, want 渠道%d", i, c.Channel.ID, wantOrder[i])
		}
	}
}

func TestRouteNoMatch(t *testing.T) {
	r := New(1)
	got := r.Route("none", []*store.Channel{ch(1, 0, 1, "m1")})
	if len(got) != 0 {
		t.Fatalf("无匹配应返回空, got %d", len(got))
	}
}

func TestRouteWeightedShufflePrefersHeavy(t *testing.T) {
	r := New(7)
	heavy := ch(1, 0, 1000, "m")
	light := ch(2, 0, 1, "m")
	heavyFirst := 0
	rounds := 1000
	for i := 0; i < rounds; i++ {
		got := r.Route("m", []*store.Channel{heavy, light})
		if got[0].Channel.ID == 1 {
			heavyFirst++
		}
	}
	if ratio := float64(heavyFirst) / float64(rounds); ratio < 0.9 {
		t.Fatalf("高权重渠道排前比例 = %.2f, want >= 0.9", ratio)
	}
}

func TestRouteWeightedShuffleDoesNotStarveLaterChannels(t *testing.T) {
	r := New(11)
	channels := []*store.Channel{
		ch(1, 0, 100, "m"),
		ch(2, 0, 1, "m"),
		ch(3, 0, 1, "m"),
	}
	const rounds = 30000
	first := map[int64]int{}
	for i := 0; i < rounds; i++ {
		got := r.Route("m", channels)
		first[got[0].Channel.ID]++
	}
	if first[1] < rounds*4/5 {
		t.Fatalf("heavy candidate was not preferred: %#v", first)
	}
	for _, id := range []int64{2, 3} {
		if first[id] < rounds/200 {
			t.Fatalf("weighted shuffle starved candidate %d: %#v", id, first)
		}
	}
}

func TestRouteModelMapping(t *testing.T) {
	r := New(1)
	withMapping := ch(1, 0, 1, "gpt")
	withMapping.ModelMapping = map[string]string{"gpt": "upstream-gpt"}
	cases := []struct {
		name string
		ch   *store.Channel
		want string
	}{
		{"映射命中", withMapping, "upstream-gpt"},
		{"无映射同名透传", ch(2, 0, 1, "gpt"), "gpt"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.Route("gpt", []*store.Channel{c.ch})
			if len(got) != 1 || got[0].UpstreamModel != c.want {
				t.Fatalf("UpstreamModel = %v, want %s", got, c.want)
			}
		})
	}
	t.Run("空映射值透传", func(t *testing.T) {
		empty := ch(3, 0, 1, "gpt")
		empty.ModelMapping = map[string]string{"gpt": ""}
		got := r.Route("gpt", []*store.Channel{empty})
		if got[0].UpstreamModel != "gpt" {
			t.Fatalf("空映射值应透传, got %s", got[0].UpstreamModel)
		}
	})
}

func TestPublicModelCatalog(t *testing.T) {
	channels := []*store.Channel{
		ch(1, 0, 1, "z", "a", "z"),
		ch(2, 0, 1, "b", "a"),
		{ID: 3, Name: "disabled", Enabled: false, Models: []string{"hidden"}},
		nil,
	}
	got := PublicModelCatalog(channels)
	want := []string{"a", "b", "z"}
	if len(got) != len(want) {
		t.Fatalf("catalog = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("catalog = %#v, want %#v", got, want)
		}
	}
}

func BenchmarkRoute(b *testing.B) {
	for _, count := range []int{4, 32, 128} {
		b.Run(fmt.Sprintf("channels-%d", count), func(b *testing.B) {
			r := New(42)
			channels := make([]*store.Channel, 0, count)
			for i := 1; i <= count; i++ {
				channels = append(channels, ch(int64(i), i%4, i%7+1, "gpt-4o-mini"))
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if got := r.Route("gpt-4o-mini", channels); len(got) != count {
					b.Fatalf("candidates = %d, want %d", len(got), count)
				}
			}
		})
	}
}
