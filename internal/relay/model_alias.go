package relay

import (
	"github.com/gin-gonic/gin"

	"evergate/internal/router"
	"evergate/internal/store"
)

// aliasSnapshot 是启用的别名 → 绑定快照；与 channels / fallbacks 一样懒加载，配置变更时整体失效。
type aliasSnapshot struct {
	registry router.AliasRegistry
	loaded   bool
}

// loadAliases 返回别名注册表快照（只含启用别名）。
func (r *Relay) loadAliases() (router.AliasRegistry, error) {
	r.cfgMu.RLock()
	loaded, registry := r.aliases.loaded, r.aliases.registry
	r.cfgMu.RUnlock()
	if loaded {
		return registry, nil
	}
	if r.opt.DB == nil {
		return router.NewAliasRegistry(nil), nil
	}
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	if r.aliases.loaded {
		return r.aliases.registry, nil
	}
	var aliases []*store.ModelAlias
	if err := r.opt.DB.Where("enabled = ?", true).Order("name asc").Find(&aliases).Error; err != nil {
		return nil, err
	}
	var bindings []*store.ModelAliasBinding
	if err := r.opt.DB.Find(&bindings).Error; err != nil {
		return nil, err
	}
	byAlias := make(map[int64][]router.AliasBinding, len(aliases))
	for _, b := range bindings {
		byAlias[b.AliasID] = append(byAlias[b.AliasID], router.AliasBinding{
			ChannelID: b.ChannelID, UpstreamModel: b.UpstreamModel, Priority: b.Priority, Weight: b.Weight,
		})
	}
	byName := make(map[string][]router.AliasBinding, len(aliases))
	for _, alias := range aliases {
		if len(byAlias[alias.ID]) > 0 {
			byName[alias.Name] = byAlias[alias.ID]
		}
	}
	r.aliases.registry, r.aliases.loaded = router.NewAliasRegistry(byName), true
	return r.aliases.registry, nil
}

// resolveAliasCandidates 命中启用别名时返回绑定候选（先按请求协议过滤）；未命中返回 nil（调用方回落到渠道路由）。
func (r *Relay) resolveAliasCandidates(c *gin.Context, model string, channels []*store.Channel) ([]router.Candidate, error) {
	registry, err := r.loadAliases()
	if err != nil {
		return nil, err
	}
	bindings, ok := registry.Lookup(model)
	if !ok {
		return nil, nil
	}
	protocols := requestProtocols(c)
	byID := make(map[int64]*store.Channel, len(channels))
	for _, ch := range channels {
		if router.SupportsAnyProtocol(ch, protocols) {
			byID[ch.ID] = ch
		}
	}
	return r.opt.Router.RouteAlias(bindings, byID, protocols...), nil
}

// aliasCatalog 返回启用别名列表，供 /v1/models 与白名单判断使用。
// 传入 protocols 时只保留至少一个绑定渠道能服务该协议的别名（Messages / Gemini 目录不得列出只有 Chat 绑定的别名）。
func (r *Relay) aliasCatalog(protocols []string, channels []*store.Channel) ([]string, error) {
	registry, err := r.loadAliases()
	if err != nil {
		return nil, err
	}
	names := registry.Names()
	if len(protocols) == 0 {
		return names, nil
	}
	byID := make(map[int64]*store.Channel, len(channels))
	for _, ch := range channels {
		byID[ch.ID] = ch
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		bindings, _ := registry.Lookup(name)
		for _, b := range bindings {
			if ch := byID[b.ChannelID]; ch != nil && ch.Enabled && router.SupportsAnyProtocol(ch, protocols) {
				out = append(out, name)
				break
			}
		}
	}
	return out, nil
}
