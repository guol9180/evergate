package admin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"evergate/internal/breaker"
	"evergate/internal/settings"
	"evergate/internal/store"
)

// configExportVersion 导出文件结构版本；导入端据此拒绝未知版本。
// v2 新增 model_aliases 段；导入 v1 时该段缺省即跳过。
const configExportVersion = 2

// configChannelEntry 渠道导出项：与 channelReq 同构，便于导入时复用 normalize 校验；绝不含 key。
type configChannelEntry struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	PresetID string `json:"preset_id"`
	// Protocol 是单协议渠道绑定的协议；空串 = T170 之前的历史多协议渠道（导出保留原样，导入不强制拆分）。
	Protocol          string                `json:"protocol"`
	BaseURL           string                `json:"base_url"`
	Priority          int                   `json:"priority"`
	Weight            int                   `json:"weight"`
	Models            []string              `json:"models"`
	ModelMapping      map[string]string     `json:"model_mapping"`
	Enabled           bool                  `json:"enabled"`
	SupportsResponses bool                  `json:"supports_responses"`
	SupportsAnthropic bool                  `json:"supports_anthropic"`
	SupportsGemini    bool                  `json:"supports_gemini"`
	MessagesPath      string                `json:"messages_path"`
	ResponsesBaseURL  string                `json:"responses_base_url"`
	MessagesBaseURL   string                `json:"messages_base_url"`
	Timeouts          store.ChannelTimeouts `json:"timeout_config"`
}

type configFallbackEntry struct {
	Model           string   `json:"model"`
	BudgetThreshold int64    `json:"budget_threshold"`
	Fallbacks       []string `json:"fallbacks"`
}

// configAliasEntry 别名导出项：绑定按 (channel name, upstream model) 导出，导入时按渠道名重新解析 id。
type configAliasEntry struct {
	Name     string                  `json:"name"`
	Enabled  bool                    `json:"enabled"`
	Bindings []configAliasBindingEnt `json:"bindings"`
}

type configAliasBindingEnt struct {
	ChannelName   string `json:"channel_name"`
	UpstreamModel string `json:"upstream_model"`
	Priority      int    `json:"priority"`
	Weight        int    `json:"weight"`
}

type configTokenEntry struct {
	Name            string   `json:"name"`
	Enabled         bool     `json:"enabled"`
	Quota           int64    `json:"quota"`
	ExpiredAt       *string  `json:"expired_at,omitempty"`
	AllowedModels   []string `json:"allowed_models"`
	AllowedIPs      []string `json:"allowed_ips"`
	DisableFallback bool     `json:"disable_fallback"`
	// 0 = 不限；版本 1 早期导出文件没有这两项，导入时按 0 处理。
	RPMLimit         int `json:"rpm_limit"`
	ConcurrencyLimit int `json:"concurrency_limit"`
}

type configExport struct {
	Version        int                   `json:"version"`
	ExportedAt     string                `json:"exported_at"`
	Channels       []configChannelEntry  `json:"channels"`
	ModelFallbacks []configFallbackEntry `json:"model_fallbacks"`
	ModelAliases   []configAliasEntry    `json:"model_aliases"`
	Settings       *settings.Values      `json:"settings"`
	Tokens         []configTokenEntry    `json:"tokens"`
	Note           string                `json:"note"`
}

type configImportResult struct {
	Created int64    `json:"created"`
	Updated int64    `json:"updated"`
	Skipped int64    `json:"skipped"`
	Errors  []string `json:"errors,omitempty"`
}

// importFailure 是导入事务内可直接回给客户端的校验失败（400），与内部错误区分。
type importFailure struct {
	status  int
	code    string
	message string
}

func (e *importFailure) Error() string { return e.message }

func (a *API) exportConfig(c *gin.Context) {
	var channels []*store.Channel
	if err := a.opt.DB.Order("id asc").Find(&channels).Error; err != nil {
		fail(c, http.StatusInternalServerError, "channels_query_failed", "查询渠道失败")
		return
	}
	var fallbacks []*store.ModelFallback
	if err := a.opt.DB.Order("model asc").Find(&fallbacks).Error; err != nil {
		fail(c, http.StatusInternalServerError, "fallbacks_query_failed", "查询降级链失败")
		return
	}
	var tokens []*store.Token
	if err := a.opt.DB.Order("id asc").Find(&tokens).Error; err != nil {
		fail(c, http.StatusInternalServerError, "tokens_query_failed", "查询令牌失败")
		return
	}
	channelName := make(map[int64]string, len(channels))
	out := configExport{
		Version: configExportVersion, ExportedAt: a.now().UTC().Format("2006-01-02T15:04:05Z"),
		Channels:       make([]configChannelEntry, 0, len(channels)),
		ModelFallbacks: make([]configFallbackEntry, 0, len(fallbacks)),
		Tokens:         make([]configTokenEntry, 0, len(tokens)),
		Note:           "Upstream keys and token hashes are never exported. Import tokens to restore governance only; create new token keys afterwards.",
	}
	for _, ch := range channels {
		channelName[ch.ID] = ch.Name
		out.Channels = append(out.Channels, configChannelEntry{
			Name: ch.Name, Type: ch.Type, BaseURL: ch.BaseURL, Priority: ch.Priority, Weight: ch.Weight,
			PresetID: ch.PresetID, Protocol: ch.Protocol,
			Models: ch.Models, ModelMapping: ch.ModelMapping, Enabled: ch.Enabled,
			SupportsResponses: ch.SupportsResponses, SupportsAnthropic: ch.SupportsAnthropic, SupportsGemini: ch.SupportsGemini,
			MessagesPath: ch.MessagesPath, ResponsesBaseURL: ch.ResponsesBaseURL, MessagesBaseURL: ch.MessagesBaseURL,
			Timeouts: ch.Timeouts,
		})
	}
	for _, f := range fallbacks {
		out.ModelFallbacks = append(out.ModelFallbacks, configFallbackEntry{Model: f.Model, BudgetThreshold: f.BudgetThreshold, Fallbacks: f.Fallbacks})
	}
	var aliases []*store.ModelAlias
	if err := a.opt.DB.Order("name asc").Find(&aliases).Error; err != nil {
		fail(c, http.StatusInternalServerError, "alias_query_failed", "查询模型别名失败")
		return
	}
	var aliasBindings []*store.ModelAliasBinding
	if err := a.opt.DB.Order("priority asc, id asc").Find(&aliasBindings).Error; err != nil {
		fail(c, http.StatusInternalServerError, "alias_query_failed", "查询模型别名绑定失败")
		return
	}
	bindingsByAlias := make(map[int64][]configAliasBindingEnt, len(aliases))
	for _, b := range aliasBindings {
		name := channelName[b.ChannelID]
		if name == "" {
			continue // 渠道已删除的悬空绑定不导出
		}
		bindingsByAlias[b.AliasID] = append(bindingsByAlias[b.AliasID], configAliasBindingEnt{
			ChannelName: name, UpstreamModel: b.UpstreamModel, Priority: b.Priority, Weight: b.Weight,
		})
	}
	for _, alias := range aliases {
		out.ModelAliases = append(out.ModelAliases, configAliasEntry{
			Name: alias.Name, Enabled: alias.Enabled, Bindings: bindingsByAlias[alias.ID],
		})
	}
	if a.opt.Settings != nil {
		values := a.opt.Settings.Snapshot().Values
		out.Settings = &values
	}
	for _, t := range tokens {
		entry := configTokenEntry{
			Name: t.Name, Enabled: t.Enabled, Quota: t.Quota, AllowedModels: t.AllowedModels, AllowedIPs: t.AllowedIPs,
			DisableFallback: t.DisableFallback, RPMLimit: t.RPMLimit, ConcurrencyLimit: t.ConcurrencyLimit,
		}
		if t.ExpiredAt != nil {
			iso := t.ExpiredAt.UTC().Format("2006-01-02T15:04:05Z")
			entry.ExpiredAt = &iso
		}
		out.Tokens = append(out.Tokens, entry)
	}
	c.Header("Content-Disposition", `attachment; filename="`+fmt.Sprintf("evergate-config-%s.json", a.now().Format("20060102T150405Z"))+`"`)
	ok(c, out)
}

// importConfig 按名称幂等 upsert 渠道/令牌，整体替换降级链，upsert 设置；所有条目先校验后落库，任一条目非法则整体拒绝。
func (a *API) importConfig(c *gin.Context) {
	var in configExport
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误："+err.Error())
		return
	}
	if in.Version != 1 && in.Version != configExportVersion {
		fail(c, http.StatusBadRequest, "unsupported_config_version", fmt.Sprintf("不支持的配置版本 %d", in.Version))
		return
	}
	// 先全量校验，避免半成功。
	reqs := make([]channelReq, 0, len(in.Channels))
	for i, ch := range in.Channels {
		req := channelReq{
			Name: ch.Name, Type: ch.Type, BaseURL: ch.BaseURL,
			PresetID: &ch.PresetID, Protocol: &ch.Protocol,
			Priority: &ch.Priority, Weight: &ch.Weight, Models: ch.Models, ModelMapping: ch.ModelMapping,
			SupportsResponses: &ch.SupportsResponses, SupportsAnthropic: &ch.SupportsAnthropic, SupportsGemini: &ch.SupportsGemini,
			MessagesPath: &ch.MessagesPath, ResponsesBaseURL: &ch.ResponsesBaseURL, MessagesBaseURL: &ch.MessagesBaseURL,
			Timeouts: ch.Timeouts,
		}
		if err := req.normalize(); err != nil {
			// 旧配置的多协议渠道：保留历史形态（protocol 为空 + 原 supports_*），由渠道页引导拆分，不在导入时静默改写。
			if errors.Is(err, errProtocolAmbiguous) {
				req.resolvedProtocol = ""
			} else {
				fail(c, http.StatusBadRequest, "config_channels_invalid", fmt.Sprintf("channels[%d]: %v", i, err))
				return
			}
		}
		if err := a.validateEffectiveChannelTimeouts(req.Timeouts); err != nil {
			fail(c, http.StatusBadRequest, "config_channels_invalid", fmt.Sprintf("channels[%d]: %v", i, err))
			return
		}
		reqs = append(reqs, req)
	}
	fallbackRows, err := normalizeModelFallbacks(func() []modelFallbackReq {
		items := make([]modelFallbackReq, 0, len(in.ModelFallbacks))
		for _, f := range in.ModelFallbacks {
			items = append(items, modelFallbackReq(f))
		}
		return items
	}())
	if err != nil {
		fail(c, http.StatusBadRequest, "config_fallbacks_invalid", "model_fallbacks: "+err.Error())
		return
	}
	if in.Settings != nil && a.opt.Settings == nil {
		fail(c, http.StatusServiceUnavailable, "settings_not_ready", "系统设置未配置")
		return
	}
	// v1 导出文件没有模型熔断字段：按默认值补齐，避免导入旧配置被校验拒绝。
	if in.Settings != nil {
		if in.Settings.ModelBreakerFailThreshold == 0 {
			in.Settings.ModelBreakerFailThreshold = breaker.DefaultFailThreshold
		}
		if in.Settings.ModelBreakerBaseMS == 0 {
			in.Settings.ModelBreakerBaseMS = breaker.DefaultBaseCooldown.Milliseconds()
		}
	}
	result := configImportResult{}
	// 全量写入在单事务内完成：任一表失败整体回滚，不产生半成品。
	err = a.opt.DB.Transaction(func(tx *gorm.DB) error {
		// 渠道：按名称 upsert，保留已启用状态与已有 key。
		for i, req := range reqs {
			var existing store.Channel
			ferr := tx.Where("name = ?", req.Name).First(&existing).Error
			switch {
			case errors.Is(ferr, gorm.ErrRecordNotFound):
				ch := &store.Channel{
					Name: req.Name, Type: req.Type, Protocol: req.resolvedProtocol, BaseURL: req.BaseURL,
					PresetID: derefString(req.PresetID, ""),
					Priority: derefInt(req.Priority, 0), Weight: derefInt(req.Weight, 1),
					Models: req.Models, ModelMapping: req.ModelMapping,
					Enabled: in.Channels[i].Enabled, Status: store.ChannelStatusActive,
					SupportsResponses: derefBool(req.SupportsResponses, false), SupportsAnthropic: derefBool(req.SupportsAnthropic, false),
					SupportsGemini: derefBool(req.SupportsGemini, false), Timeouts: req.Timeouts,
					MessagesPath:     derefString(req.MessagesPath, ""),
					ResponsesBaseURL: derefString(req.ResponsesBaseURL, ""),
					MessagesBaseURL:  derefString(req.MessagesBaseURL, ""),
				}
				if err := tx.Create(ch).Error; err != nil {
					return fmt.Errorf("导入渠道失败: %w", err)
				}
				result.Created++
			case ferr != nil:
				return fmt.Errorf("查询渠道失败: %w", ferr)
			default:
				existing.Type, existing.BaseURL = req.Type, req.BaseURL
				// 导入只补齐未绑定协议的历史渠道，不改写已绑定的单协议渠道。
				if existing.Protocol == "" && req.resolvedProtocol != "" {
					existing.Protocol = req.resolvedProtocol
				}
				existing.PresetID = derefString(req.PresetID, existing.PresetID)
				existing.Priority, existing.Weight = derefInt(req.Priority, existing.Priority), derefInt(req.Weight, existing.Weight)
				existing.Models, existing.ModelMapping, existing.Timeouts = req.Models, req.ModelMapping, req.Timeouts
				existing.SupportsResponses = derefBool(req.SupportsResponses, existing.SupportsResponses)
				existing.SupportsAnthropic = derefBool(req.SupportsAnthropic, existing.SupportsAnthropic)
				existing.SupportsGemini = derefBool(req.SupportsGemini, existing.SupportsGemini)
				existing.MessagesPath = derefString(req.MessagesPath, existing.MessagesPath)
				existing.ResponsesBaseURL = derefString(req.ResponsesBaseURL, existing.ResponsesBaseURL)
				existing.MessagesBaseURL = derefString(req.MessagesBaseURL, existing.MessagesBaseURL)
				if err := tx.Save(&existing).Error; err != nil {
					return fmt.Errorf("更新渠道失败: %w", err)
				}
				result.Updated++
			}
		}
		// 旧版导出的配置只有单一 base_url：按预设补齐 Responses / Messages 端点（幂等，手改过地址的渠道不动）。
		if err := store.BackfillPresetEndpoints(tx); err != nil {
			return fmt.Errorf("补齐预设协议端点失败: %w", err)
		}
		// 降级链：整体替换（与管理台保存语义一致）。
		if in.ModelFallbacks != nil {
			if err := tx.Where("1 = 1").Delete(&store.ModelFallback{}).Error; err != nil {
				return fmt.Errorf("导入降级链失败: %w", err)
			}
			if len(fallbackRows) > 0 {
				if err := tx.Create(&fallbackRows).Error; err != nil {
					return fmt.Errorf("导入降级链失败: %w", err)
				}
			}
			result.Updated += int64(len(fallbackRows))
		}
		// 别名：v2 文件携带 model_aliases（含空数组）时整体替换；v1 文件无该段则保留现有别名。
		if in.ModelAliases != nil {
			if err := a.importModelAliasesTx(tx, in.ModelAliases, &result); err != nil {
				if failure, ok := err.(*importFailure); ok {
					return failure
				}
				return fmt.Errorf("导入模型别名失败: %w", err)
			}
		}
		// 设置：复用管理台同一校验，事务内写入，提交后再发布快照。
		if in.Settings != nil {
			if err := a.opt.Settings.SaveTx(tx, *in.Settings); err != nil {
				return &importFailure{status: http.StatusBadRequest, code: "config_settings_invalid", message: "settings: " + err.Error()}
			}
			result.Updated++
		}
		// 令牌：只恢复治理字段。导出不含明文 key，导入时以随机不可知 key 建为禁用，用户需在管理台重新创建令牌。
		for _, t := range in.Tokens {
			name := strings.TrimSpace(t.Name)
			if name == "" {
				result.Skipped++
				result.Errors = append(result.Errors, "token skipped: empty name")
				continue
			}
			var count int64
			if err := tx.Model(&store.Token{}).Where("name = ?", name).Count(&count).Error; err != nil {
				return fmt.Errorf("查询令牌失败: %w", err)
			}
			if count > 0 {
				result.Skipped++
				continue
			}
			allowedModels, allowedIPs, nerr := normalizeTokenRules(t.AllowedModels, t.AllowedIPs)
			if nerr != nil {
				return &importFailure{status: http.StatusBadRequest, code: "config_tokens_invalid", message: fmt.Sprintf("tokens[%s]: %v", name, nerr)}
			}
			if t.Quota < 0 {
				return &importFailure{status: http.StatusBadRequest, code: "negative_quota", message: fmt.Sprintf("tokens[%s]: 额度不能为负数", name)}
			}
			if t.RPMLimit < 0 || t.ConcurrencyLimit < 0 {
				return &importFailure{status: http.StatusBadRequest, code: "config_tokens_invalid", message: fmt.Sprintf("tokens[%s]: 限流值不能为负数", name)}
			}
			raw := make([]byte, 24)
			if _, rerr := rand.Read(raw); rerr != nil {
				return fmt.Errorf("生成令牌失败: %w", rerr)
			}
			sum := sha256.Sum256(raw)
			token := store.Token{
				Name: name, KeyHash: hex.EncodeToString(sum[:]), Enabled: false, Quota: t.Quota,
				AllowedModels: allowedModels, AllowedIPs: allowedIPs, DisableFallback: t.DisableFallback,
				RPMLimit: t.RPMLimit, ConcurrencyLimit: t.ConcurrencyLimit,
			}
			if t.ExpiredAt != nil {
				if parsed, perr := time.Parse(time.RFC3339, *t.ExpiredAt); perr == nil {
					utc := parsed.UTC()
					token.ExpiredAt = &utc
				}
			}
			if err := tx.Create(&token).Error; err != nil {
				return fmt.Errorf("导入令牌失败: %w", err)
			}
			// Enabled=false 是零值，GORM Create 会回退到列默认值 true；导入令牌必须以禁用态落地，单独强制写一次。
			if err := tx.Model(&token).Update("enabled", false).Error; err != nil {
				return fmt.Errorf("导入令牌失败: %w", err)
			}
			token.Enabled = false
			result.Created++
			result.Errors = append(result.Errors, "token imported disabled without key; create a new token in the console: "+name)
		}
		return nil
	})
	if err != nil {
		var f *importFailure
		if errors.As(err, &f) {
			fail(c, f.status, f.code, f.message)
			return
		}
		if a.opt.Logger != nil {
			a.opt.Logger.Warn("config import failed", slog.Any("error", err))
		}
		fail(c, http.StatusInternalServerError, "import_rolled_back", "导入失败，改动已回滚")
		return
	}
	// 事务提交后再发布缓存快照，失败不会留下半成品。
	if in.Settings != nil {
		if rerr := a.opt.Settings.Reload(); rerr != nil {
			if a.opt.Logger != nil {
				a.opt.Logger.Warn("reload settings after import failed", slog.Any("error", rerr))
			}
		} else {
			a.syncBreakerConfig(a.opt.Settings.Snapshot())
		}
	}
	ok(c, gin.H{"result": result})
}

// importModelAliasesTx 整体替换别名表：绑定按渠道名解析为 id，任一渠道不存在即整体拒绝（importFailure → 400）。
// 调用方已保证 in.ModelAliases 非 nil。
func (a *API) importModelAliasesTx(tx *gorm.DB, entries []configAliasEntry, result *configImportResult) error {
	var channels []*store.Channel
	if err := tx.Find(&channels).Error; err != nil {
		return err
	}
	channelID := make(map[string]int64, len(channels))
	for _, ch := range channels {
		channelID[ch.Name] = ch.ID
	}
	seenNames := make(map[string]bool, len(entries))
	for i, entry := range entries {
		name := strings.TrimSpace(entry.Name)
		if err := store.ValidateAliasName(name); err != nil {
			return &importFailure{status: http.StatusBadRequest, code: "config_aliases_invalid", message: fmt.Sprintf("model_aliases[%d]: %v", i, err)}
		}
		if seenNames[name] {
			return &importFailure{status: http.StatusBadRequest, code: "config_aliases_invalid", message: fmt.Sprintf("model_aliases[%d]: 别名 %q 重复", i, name)}
		}
		seenNames[name] = true
		if len(entry.Bindings) == 0 {
			return &importFailure{status: http.StatusBadRequest, code: "config_aliases_invalid", message: fmt.Sprintf("model_aliases[%d]: 别名至少需要一个绑定", i)}
		}
		seenBindings := make(map[string]bool, len(entry.Bindings))
		for j, b := range entry.Bindings {
			id, ok := channelID[b.ChannelName]
			if !ok {
				return &importFailure{status: http.StatusBadRequest, code: "config_aliases_invalid", message: fmt.Sprintf("model_aliases[%d].bindings[%d]: 渠道 %q 不存在", i, j, b.ChannelName)}
			}
			upstream := strings.TrimSpace(b.UpstreamModel)
			if upstream == "" || len(upstream) > 200 {
				return &importFailure{status: http.StatusBadRequest, code: "config_aliases_invalid", message: fmt.Sprintf("model_aliases[%d].bindings[%d]: 上游模型名不能为空且不超过 200 字符", i, j)}
			}
			key := fmt.Sprintf("%d\x00%s", id, upstream)
			if seenBindings[key] {
				return &importFailure{status: http.StatusBadRequest, code: "config_aliases_invalid", message: fmt.Sprintf("model_aliases[%d].bindings[%d]: 渠道与上游模型重复", i, j)}
			}
			seenBindings[key] = true
		}
	}
	if err := tx.Where("1 = 1").Delete(&store.ModelAliasBinding{}).Error; err != nil {
		return err
	}
	if err := tx.Where("1 = 1").Delete(&store.ModelAlias{}).Error; err != nil {
		return err
	}
	for _, entry := range entries {
		alias := store.ModelAlias{Name: strings.TrimSpace(entry.Name), Enabled: entry.Enabled}
		if err := tx.Create(&alias).Error; err != nil {
			return err
		}
		for _, b := range entry.Bindings {
			row := store.ModelAliasBinding{
				AliasID: alias.ID, ChannelID: channelID[b.ChannelName], UpstreamModel: strings.TrimSpace(b.UpstreamModel),
				Priority: b.Priority, Weight: b.Weight,
			}
			if row.Weight < 1 {
				row.Weight = 1
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		result.Created++
	}
	return nil
}
