// Package router 实现模型 → 渠道候选列表路由（任务书 4.5①）。
package router

import (
	"math"
	"math/rand"
	"sort"
	"sync"

	"evergate/internal/store"
)

// Router 模型路由器：enabled 且支持该模型的渠道，按 priority 升序分组，
// 同优先级内按 weight 加权随机排序。亲和提升由 relay 在候选列表上完成。
type Router struct {
	mu   sync.Mutex // math/rand.Rand 非并发安全；请求路径会并发调用 Route
	rand *rand.Rand
}

// New 以指定种子创建（同种子路由结果可复现，便于测试）。
func New(seed int64) *Router {
	return &Router{rand: rand.New(rand.NewSource(seed))}
}

// Candidate 单个候选渠道（含模型映射后的上游模型名）。
type Candidate struct {
	Channel       *store.Channel
	UpstreamModel string
	// Weight 是候选在所属优先级组内的权重；渠道路由取渠道 Weight，别名路由取绑定 Weight。
	Weight int
	// Priority 是候选的调度层级：渠道路由取渠道 Priority，别名路由取绑定 Priority。
	// 会话亲和只在该字段相同的最高层内提升候选，不能把流量钉到更低的备用层。
	Priority int
}

// AliasBinding 是别名解析器需要的最小绑定视图；由 store.ModelAliasBinding 投影而来，router 不依赖 DB。
type AliasBinding struct {
	ChannelID     int64
	UpstreamModel string
	Priority      int
	Weight        int
}

// AliasRegistry 是别名 → 绑定的只读快照提供者；relay 在配置变更时重建。
type AliasRegistry interface {
	Lookup(alias string) ([]AliasBinding, bool)
	Names() []string
}

type aliasSnapshot struct {
	byName map[string][]AliasBinding
	names  []string
}

// NewAliasRegistry 用给定映射构建不可变快照。
func NewAliasRegistry(bindings map[string][]AliasBinding) AliasRegistry {
	names := make([]string, 0, len(bindings))
	for name := range bindings {
		names = append(names, name)
	}
	sort.Strings(names)
	return &aliasSnapshot{byName: bindings, names: names}
}

func (s *aliasSnapshot) Lookup(alias string) ([]AliasBinding, bool) {
	b, ok := s.byName[alias]
	return b, ok
}

func (s *aliasSnapshot) Names() []string { return s.names }

// SupportsProtocol 判断渠道能否接收指定协议的请求（T170 一渠道一协议）。
// protocol 非空时精确匹配；历史多协议渠道（protocol 为空）按旧能力声明推断：
// Chat 由渠道类型排除 anthropic / gemini，其余三者按 supports_* 开关。
func SupportsProtocol(ch *store.Channel, protocol string) bool {
	if ch == nil {
		return false
	}
	if ch.Protocol != "" {
		return ch.Protocol == protocol
	}
	switch protocol {
	case store.ProtocolChat:
		return ch.Type != "anthropic" && ch.Type != "gemini"
	case store.ProtocolResponses:
		return ch.SupportsResponses
	case store.ProtocolAnthropic:
		return ch.SupportsAnthropic
	case store.ProtocolGemini:
		return ch.SupportsGemini
	}
	return false
}

// BindableProtocols 是渠道可绑定的四个原生协议，顺序即对外展示顺序。
var BindableProtocols = []string{store.ProtocolChat, store.ProtocolResponses, store.ProtocolAnthropic, store.ProtocolGemini}

// CandidateProtocols 返回渠道可作为候选的请求协议：Responses 请求在没有原生候选时可回退 Chat 渠道
// （与 relay 的 Responses 桥接规则互为对偶），因此只绑定 Chat 的渠道也服务 responses 请求。
// 管理台的模型目录与调试台候选用它判断「这个协议下能不能选这个模型」，避免前端复刻路由规则。
func CandidateProtocols(ch *store.Channel) []string {
	if ch == nil || !ch.Enabled {
		return nil
	}
	out := make([]string, 0, 2)
	for _, protocol := range BindableProtocols {
		if SupportsProtocol(ch, protocol) {
			out = append(out, protocol)
		}
	}
	if SupportsProtocol(ch, store.ProtocolChat) && !SupportsProtocol(ch, store.ProtocolResponses) {
		out = append(out, store.ProtocolResponses)
	}
	return out
}

// IsLegacyMultiprotocol 判断渠道是否为待拆分的历史多协议渠道：未绑定协议且声明了 Chat 以外的能力。
func IsLegacyMultiprotocol(ch *store.Channel) bool {
	if ch == nil || ch.Protocol != "" {
		return false
	}
	return ch.SupportsResponses || ch.SupportsAnthropic || ch.SupportsGemini
}

// Route 返回候选渠道列表（顺序即尝试顺序）。
// protocols 列出本次请求可接收的协议；Chat 只传 chat，Responses 传 responses + chat 作为回退。
func (r *Router) Route(model string, channels []*store.Channel, protocols ...string) []Candidate {
	matched := make([]*store.Channel, 0, len(channels))
	for _, ch := range channels {
		if ch.Enabled && SupportsModel(ch, model) && SupportsAnyProtocol(ch, protocols) {
			matched = append(matched, ch)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		return matched[i].Priority < matched[j].Priority
	})
	out := make([]Candidate, 0, len(matched))
	for i := 0; i < len(matched); {
		j := i + 1
		for j < len(matched) && matched[j].Priority == matched[i].Priority {
			j++
		}
		group := matched[i:j]
		r.shuffleWeighted(group)
		for _, ch := range group {
			out = append(out, Candidate{Channel: ch, UpstreamModel: UpstreamModel(ch.ModelMapping, model), Weight: ch.Weight, Priority: ch.Priority})
		}
		i = j
	}
	return out
}

// SupportsAnyProtocol 判断渠道能否接收给定协议之一；protocols 为空视为不过滤。
func SupportsAnyProtocol(ch *store.Channel, protocols []string) bool {
	if len(protocols) == 0 {
		return true
	}
	for _, protocol := range protocols {
		if SupportsProtocol(ch, protocol) {
			return true
		}
	}
	return false
}

// RouteAlias 把别名绑定解析为候选：只保留启用且存在的渠道，按绑定 priority 升序分组、组内按绑定 weight 加权。
// 调用方必须先确认该别名已启用；本函数不做别名存在性判断。
func (r *Router) RouteAlias(bindings []AliasBinding, channelsByID map[int64]*store.Channel, protocols ...string) []Candidate {
	type ranked struct {
		candidate Candidate
		priority  int
	}
	matched := make([]ranked, 0, len(bindings))
	for _, b := range bindings {
		ch := channelsByID[b.ChannelID]
		if ch == nil || !ch.Enabled || !SupportsAnyProtocol(ch, protocols) {
			continue
		}
		matched = append(matched, ranked{
			candidate: Candidate{Channel: ch, UpstreamModel: b.UpstreamModel, Weight: b.Weight, Priority: b.Priority},
			priority:  b.Priority,
		})
	}
	sort.SliceStable(matched, func(i, j int) bool { return matched[i].priority < matched[j].priority })
	out := make([]Candidate, 0, len(matched))
	for i := 0; i < len(matched); {
		j := i + 1
		for j < len(matched) && matched[j].priority == matched[i].priority {
			j++
		}
		group := make([]Candidate, 0, j-i)
		for _, item := range matched[i:j] {
			group = append(group, item.candidate)
		}
		r.shuffleCandidates(group)
		out = append(out, group...)
		i = j
	}
	return out
}

// shuffleCandidates 候选组内按 Weight 加权随机排序。
func (r *Router) shuffleCandidates(group []Candidate) {
	weights := make([]float64, len(group))
	for i := range group {
		weights[i] = float64(group[i].Weight)
	}
	reorderBy(group, r.weightedOrder(weights))
}

// shuffleWeighted 同优先级组内加权随机排序（Efraimidis–Spirakis：key = u^(1/w)，降序）。
func (r *Router) shuffleWeighted(group []*store.Channel) {
	weights := make([]float64, len(group))
	for i := range group {
		weights[i] = float64(group[i].Weight)
	}
	reorderBy(group, r.weightedOrder(weights))
}

// weightedOrder 返回按 Efraimidis–Spirakis key（u^(1/w)）降序排列的下标；同 key 保持原相对顺序。
func (r *Router) weightedOrder(weights []float64) []int {
	keys := make([]float64, len(weights))
	r.mu.Lock()
	for i := range weights {
		w := weights[i]
		if w <= 0 {
			w = 1
		}
		keys[i] = math.Pow(r.rand.Float64(), 1/w)
	}
	r.mu.Unlock()
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return keys[order[a]] > keys[order[b]] })
	return order
}

// reorderBy 按 order 给出的下标顺序原地重排 slice（order[i] = 新位置 i 应放原下标）。
func reorderBy[T any](slice []T, order []int) {
	out := make([]T, len(slice))
	for i, idx := range order {
		out[i] = slice[idx]
	}
	copy(slice, out)
}

// SupportsModel 判断渠道声明的模型列表是否包含 model。
func SupportsModel(ch *store.Channel, model string) bool {
	if ch == nil {
		return false
	}
	for _, m := range ch.Models {
		if m == model {
			return true
		}
	}
	return false
}

// UpstreamModel 将对外模型名映射为渠道上游模型名；空值保持原模型。
func UpstreamModel(mapping map[string]string, model string) string {
	if v, ok := mapping[model]; ok && v != "" {
		return v
	}
	return model
}

// PublicModelCatalog 返回启用渠道的对外模型目录，按名称排序并去重；protocols 为空时不过滤。
func PublicModelCatalog(channels []*store.Channel, protocols ...string) []string {
	seen := make(map[string]bool)
	for _, ch := range channels {
		if ch == nil || !ch.Enabled || !SupportsAnyProtocol(ch, protocols) {
			continue
		}
		for _, model := range ch.Models {
			seen[model] = true
		}
	}
	models := make([]string, 0, len(seen))
	for model := range seen {
		models = append(models, model)
	}
	sort.Strings(models)
	return models
}
